package main

// ---------- 订阅转换（v1.4.85，独立工具页） ----------
//
// 面板里一个独立的订阅转换工具：贴别家机场的订阅，读进来，挑一个或
// 多个节点单独导出节点链接（＋二维码）分发给别人。只做转换和读取提取，
// 不把节点写进面板的节点库和订阅，也不碰现有数据流、不新增后台任务。
//
// 分工（与样图 ding-yue-zhuan-huan-yang-tu 同款）：
//   - 解析只在浏览器里做（JS，见 web/app.js 的 scParse*）：粘贴内容与
//     导入文件从不上传——文件只在页面里用 FileReader 读、就地解析；
//     订阅链接由服务端代拉（浏览器直接拉会被跨域拦住），内容只在内存
//     里过一遍，服务端原样把正文交回浏览器再解析。
//   - 服务端只做四件事：安全拉取（SSRF 防护）、连通性检测（TCP 拨号）、
//     二维码生成、生成订阅的分发记录与公开拉取（/sc/<token>）。
//
// 生成的订阅链接（现生成）：生成时立即落盘一个 blob（base64 订阅正文，
// 存在 subconvert_records.json 的 Blobs 里），链接在记录删掉前一直
// 有效；删记录时链接跟着删（与“清记录时链接一起删”同款）。没有被任何
// 记录引用的 blob 超过 30 天就清掉（保存时顺手清）。“现生成、不保存”
// 的意思是：不写进面板节点库、不进订阅——blob 只活在分发记录的生命
// 周期里。
//
// 拉取保护：只接受公开 http(s) 链接；解析出的地址只拨公网 IP（内网、
// 回环、链路本地一律拒绝，含重定向后的地址）；15 秒超时、2MB 上限、
// 最多 3 次重定向；拉回来是 HTML（登录页／验证页）时明报错
// “拉取到的不是订阅内容”，不静默失败。

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// subConvertFetchTimeout 拉取订阅的整体超时。
	subConvertFetchTimeout = 15 * time.Second
	// subConvertFetchMaxBytes 订阅正文上限（2MB）。
	subConvertFetchMaxBytes = 2 << 20
	// subConvertCheckTimeout 单个节点连通性检测的拨号超时。
	subConvertCheckTimeout = 3 * time.Second
	// subConvertOrphanBlobTTL 无记录引用的 blob 保留天数。
	subConvertOrphanBlobTTL = 30 * 24 * time.Hour
)

// scRecordNode 分发记录里一个节点的摘要（只记分发时选中的那几个）。
type scRecordNode struct {
	Name  string `json:"name"`
	Proto string `json:"proto"`
	Host  string `json:"host"`
	Port  int    `json:"port"`
	Link  string `json:"link"`
}

// scRecord 一条分发记录：分给了谁、哪个机场、哪几个节点、到期时间、
// 生成的订阅链接（SubLink，删记录时跟着删）。
type scRecord struct {
	ID        string         `json:"id"`
	Token     string         `json:"token"`
	To        string         `json:"to"`
	Source    string         `json:"source"`
	ExpiresAt string         `json:"expires_at"`
	Nodes     []scRecordNode `json:"nodes"`
	SubLink   string         `json:"sub_link"`
	CreatedAt string         `json:"created_at"`
}

// scBlob 一个已生成的订阅 blob（base64 订阅正文）。
type scBlob struct {
	Content   string `json:"content"`
	CreatedAt string `json:"created_at"`
}

type scStoreData struct {
	Records []scRecord         `json:"records"`
	Blobs   map[string]scBlob  `json:"blobs"`
}

type subConvertStore struct {
	mu   sync.Mutex
	path string
	data *scStoreData
}

func newSubConvertStore(path string) *subConvertStore {
	return &subConvertStore{path: path, data: &scStoreData{Blobs: map[string]scBlob{}}}
}

func (s *subConvertStore) load() {
	b, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var data scStoreData
	if json.Unmarshal(b, &data) != nil {
		return
	}
	if data.Blobs == nil {
		data.Blobs = map[string]scBlob{}
	}
	s.data = &data
}

// saveLocked 写盘（0600，原子写；顺手清掉超过 30 天没被记录引用的 blob）。
func (s *subConvertStore) saveLocked() {
	if s.data.Blobs == nil {
		s.data.Blobs = map[string]scBlob{}
	}
	referenced := map[string]bool{}
	for _, r := range s.data.Records {
		if r.Token != "" {
			referenced[r.Token] = true
		}
	}
	cutoff := time.Now().Add(-subConvertOrphanBlobTTL)
	for tok, b := range s.data.Blobs {
		if referenced[tok] {
			continue
		}
		if t, err := time.Parse(time.RFC3339, b.CreatedAt); err == nil && t.Before(cutoff) {
			delete(s.data.Blobs, tok)
		}
	}
	b, _ := json.MarshalIndent(s.data, "", "  ")
	_ = writeFileAtomic(s.path, b, 0o600)
}

// scToken 生成一个 24 位随机 token（生成订阅链接用，URL 安全字符）。
func scToken() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		// crypto/rand 极少失败；退回时间戳拼法，不阻塞。
		return fmt.Sprintf("sc%d", time.Now().UnixNano())
	}
	var sb strings.Builder
	for _, b := range raw {
		sb.WriteByte(alphabet[int(b)%len(alphabet)])
	}
	return sb.String()
}

// scRecordID 分发记录 ID（scr-＋12 位十六进制，与 su-/ims- 同款前缀做法）。
func scRecordID() string {
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("scr-%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("scr-%x", raw)
}

// ---------- 拉取保护 ----------

// scIsPublicIP 只认公网 IP（内网、回环、链路本地、组播、未指定一律不要）。
func scIsPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	return true
}

// scCheckPublicURL 校验订阅链接本身：只接受公开 http(s)，不带 userinfo。
func scCheckPublicURL(u *url.URL) error {
	if u == nil {
		return fmt.Errorf("链接不对")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("只接受 http(s) 订阅链接")
	}
	if u.User != nil {
		return fmt.Errorf("链接里不能带账号密码")
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("链接里没有地址")
	}
	if ip := net.ParseIP(host); ip != nil && !scIsPublicIP(ip) {
		return fmt.Errorf("不拉取内网地址")
	}
	return nil
}

// scDialPublic 解析地址、只拨公网 IP（DNS 重绑定也拦在拨号前：
// 解析出的每个 IP 都要过公网检查，有一个不通过就拒绝）。
func scDialPublic(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	var first error
	for _, ip := range ips {
		if !scIsPublicIP(ip.IP) {
			if first == nil {
				first = fmt.Errorf("解析出的地址不是公网 IP")
			}
			continue
		}
		d := &net.Dialer{Timeout: 10 * time.Second}
		conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if err == nil {
			return conn, nil
		}
		if first == nil {
			first = err
		}
	}
	if first != nil {
		return nil, first
	}
	return nil, fmt.Errorf("没有可拨的公网地址")
}

// subConvertHTTPClient 只拨公网地址的 HTTP 客户端（TLS 时 SNI 用原域名）。
func subConvertHTTPClient() *http.Client {
	transport := &http.Transport{
		DialContext: scDialPublic,
		DialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := scDialPublic(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			host, _, _ := net.SplitHostPort(addr)
			tlsConn := tls.Client(conn, &tls.Config{ServerName: host})
			if err := tlsConn.HandshakeContext(ctx); err != nil {
				conn.Close()
				return nil, err
			}
			return tlsConn, nil
		},
		TLSHandshakeTimeout: 10 * time.Second,
	}
	return &http.Client{
		Timeout:   subConvertFetchTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("重定向次数过多")
			}
			return scCheckPublicURL(req.URL)
		},
	}
}

// scLooksLikeHTML 拉回来的正文是不是 HTML（登录页／验证页）。
func scLooksLikeHTML(body string) bool {
	t := strings.ToLower(strings.TrimSpace(body))
	return strings.HasPrefix(t, "<!doctype") || strings.HasPrefix(t, "<html")
}

// parseSubUserinfo 解析 subscription-userinfo 头：
// upload=…; download=…; total=…; expire=…（expire 是 Unix 秒）。
func parseSubUserinfo(h string) map[string]int64 {
	out := map[string]int64{}
	for _, part := range strings.Split(h, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch strings.TrimSpace(kv[0]) {
		case "upload", "download", "total", "expire":
			if v, err := strconv.ParseInt(strings.TrimSpace(kv[1]), 10, 64); err == nil {
				out[strings.TrimSpace(kv[0])] = v
			}
		}
	}
	return out
}

// ---------- 接口 ----------

func (s *Server) handleSubConvertFetch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	u, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil {
		writeJSON(w, 400, errResp("链接格式不对"))
		return
	}
	if err := scCheckPublicURL(u); err != nil {
		writeJSON(w, 400, errResp(err.Error()))
		return
	}
	httpReq, err := http.NewRequestWithContext(r.Context(), "GET", u.String(), nil)
	if err != nil {
		writeJSON(w, 400, errResp("链接格式不对"))
		return
	}
	httpReq.Header.Set("User-Agent", "Mozilla/5.0 (compatible; zhexuexi-panel/"+Version+")")
	httpReq.Header.Set("Accept", "*/*")
	resp, err := subConvertHTTPClient().Do(httpReq)
	if err != nil {
		writeJSON(w, 400, errResp("拉取失败："+err.Error()))
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		writeJSON(w, 400, errResp(fmt.Sprintf("拉取失败（HTTP %d）", resp.StatusCode)))
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, subConvertFetchMaxBytes+1))
	if err != nil {
		writeJSON(w, 400, errResp("读取订阅内容失败"))
		return
	}
	if len(body) > subConvertFetchMaxBytes {
		writeJSON(w, 400, errResp("订阅内容过大（超过 2MB）"))
		return
	}
	content := string(body)
	if scLooksLikeHTML(content) {
		writeJSON(w, 400, errResp("拉取到的不是订阅内容"))
		return
	}
	writeJSON(w, 200, okResp(map[string]any{
		"content":  content,
		"userinfo": parseSubUserinfo(resp.Header.Get("subscription-userinfo")),
	}))
}

// handleSubConvertCheck 批量连通性检测：TCP 拨号，只证明端口开着、
// 服务器在，不能证明账号密码对（与客户端直连探测一个口径）。
func (s *Server) handleSubConvertCheck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Nodes []struct {
			Host string `json:"host"`
			Port int    `json:"port"`
		} `json:"nodes"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	if len(req.Nodes) == 0 || len(req.Nodes) > 50 {
		writeJSON(w, 400, errResp("一次最多检测 50 个节点"))
		return
	}
	type result struct {
		OK bool  `json:"ok"`
		MS int64 `json:"ms"`
	}
	results := make([]result, len(req.Nodes))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 10)
	for i, n := range req.Nodes {
		if strings.TrimSpace(n.Host) == "" || n.Port < 1 || n.Port > 65535 {
			results[i] = result{OK: false}
			continue
		}
		wg.Add(1)
		go func(i int, host string, port int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			start := time.Now()
			conn, err := probeDial("tcp", net.JoinHostPort(host, strconv.Itoa(port)), subConvertCheckTimeout)
			if err != nil {
				results[i] = result{OK: false}
				return
			}
			conn.Close()
			results[i] = result{OK: true, MS: time.Since(start).Milliseconds()}
		}(i, n.Host, n.Port)
	}
	wg.Wait()
	writeJSON(w, 200, okResp(map[string]any{"results": results}))
}

// handleSubConvertQR 给任意一条节点链接生成二维码（复用 qrDataURI，
// 与订阅二维码同一套 Go 原生 qrcode；只认 ≤2048 字符的链接）。
func (s *Server) handleSubConvertQR(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	u := strings.TrimSpace(req.URL)
	if u == "" || len(u) > 2048 {
		writeJSON(w, 400, errResp("链接不对"))
		return
	}
	qr, err := qrDataURI(u)
	if err != nil {
		writeJSON(w, 400, errResp("二维码生成失败"))
		return
	}
	writeJSON(w, 200, okResp(map[string]any{"qr": qr}))
}

// scAbsSubLink 生成订阅链接的绝对地址：配了订阅对外域名
// （SubPublicDomain）就走对外域名（/sub/ 的 subURL 同款逻辑，1.4.93；
// 生成链接与记录里存的链接都走这里）；没配按本次请求的协议与 Host 拼。
func (s *Server) scAbsSubLink(r *http.Request, token string, n int) string {
	if d := strings.TrimSpace(s.cfg.SubPublicDomain); d != "" {
		return fmt.Sprintf("https://%s/sc/%s?n=%d", d, token, n)
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if h := r.Header.Get("X-Forwarded-Proto"); h == "https" || h == "http" {
		scheme = h
	}
	return fmt.Sprintf("%s://%s/sc/%s?n=%d", scheme, r.Host, token, n)
}

// handleSubConvertGenerate 生成只含选中节点的订阅链接（现生成）：
// 入参是前端拼好的最终链接（已加名字前缀）；服务端只负责拼 base64
// 正文、落盘 blob、返回链接＋二维码。blob 随分发记录的生命周期走。
func (s *Server) handleSubConvertGenerate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Links []string `json:"links"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	if len(req.Links) == 0 || len(req.Links) > 500 {
		writeJSON(w, 400, errResp("一次最多生成 500 个节点的订阅"))
		return
	}
	for _, l := range req.Links {
		if strings.TrimSpace(l) == "" || len(l) > 8192 {
			writeJSON(w, 400, errResp("节点链接不对"))
			return
		}
	}
	token := scToken()
	content := base64.StdEncoding.EncodeToString([]byte(strings.Join(req.Links, "\n")))
	now := time.Now().Format(time.RFC3339)
	s.subConvert.mu.Lock()
	if s.subConvert.data.Blobs == nil {
		s.subConvert.data.Blobs = map[string]scBlob{}
	}
	s.subConvert.data.Blobs[token] = scBlob{Content: content, CreatedAt: now}
	s.subConvert.saveLocked()
	s.subConvert.mu.Unlock()
	subLink := s.scAbsSubLink(r, token, len(req.Links))
	qr, _ := qrDataURI(subLink) // 二维码失败时只返回链接，前端显示提示
	s.audit("订阅转换", "生成订阅链接", clientIP(r), "成功", fmt.Sprintf("%d 个节点", len(req.Links)))
	writeJSON(w, 200, okResp(map[string]any{
		"token": token, "sub_link": subLink, "sub_qr": qr, "n": len(req.Links),
	}))
}

// handleSubConvertRecordsList 列出全部分发记录（不含 blob 正文）。
func (s *Server) handleSubConvertRecordsList(w http.ResponseWriter, r *http.Request) {
	s.subConvert.mu.Lock()
	defer s.subConvert.mu.Unlock()
	records := s.subConvert.data.Records
	if records == nil {
		records = []scRecord{}
	}
	writeJSON(w, 200, okResp(map[string]any{"records": records}))
}

// handleSubConvertRecordsCreate 记一条分发记录（token 必须已生成过；
// 生成的订阅链接保留在记录里，删记录时跟着删）。
func (s *Server) handleSubConvertRecordsCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token     string         `json:"token"`
		To        string         `json:"to"`
		Source    string         `json:"source"`
		ExpiresAt string         `json:"expires_at"`
		Nodes     []scRecordNode `json:"nodes"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	to := strings.TrimSpace(req.To)
	if to == "" || len(to) > 64 {
		writeJSON(w, 400, errResp("分发给谁必填，最多 64 个字"))
		return
	}
	source := strings.TrimSpace(req.Source)
	if len(source) > 128 {
		writeJSON(w, 400, errResp("机场名太长"))
		return
	}
	if req.ExpiresAt != "" {
		if _, err := time.Parse("2006-01-02", req.ExpiresAt); err != nil {
			writeJSON(w, 400, errResp("到期时间格式不对，用 2027-01-15 这种"))
			return
		}
	}
	if len(req.Nodes) == 0 || len(req.Nodes) > 500 {
		writeJSON(w, 400, errResp("分发记录至少要含 1 个节点"))
		return
	}
	for _, n := range req.Nodes {
		if strings.TrimSpace(n.Link) == "" || len(n.Link) > 8192 || n.Port < 1 || n.Port > 65535 {
			writeJSON(w, 400, errResp("节点不对"))
			return
		}
	}
	s.subConvert.mu.Lock()
	defer s.subConvert.mu.Unlock()
	if _, ok := s.subConvert.data.Blobs[req.Token]; !ok {
		writeJSON(w, 400, errResp("订阅链接已失效，请重新生成一次"))
		return
	}
	rec := scRecord{
		ID:        scRecordID(),
		Token:     req.Token,
		To:        to,
		Source:    source,
		ExpiresAt: req.ExpiresAt,
		Nodes:     req.Nodes,
		SubLink:   s.scAbsSubLink(r, req.Token, len(req.Nodes)),
		CreatedAt: time.Now().Format(time.RFC3339),
	}
	s.subConvert.data.Records = append([]scRecord{rec}, s.subConvert.data.Records...)
	s.subConvert.saveLocked()
	s.audit("订阅转换", "记录分发", clientIP(r), "成功", fmt.Sprintf("分给「%s」%d 个节点", to, len(req.Nodes)))
	writeJSON(w, 200, okResp(map[string]any{"record": rec}))
}

// handleSubConvertRecordsUpdate 改一条分发记录的到期时间（1.4.90）：
// 只改 ExpiresAt，不动节点/链接/token；空串表示清空（永不过期）。
func (s *Server) handleSubConvertRecordsUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		ExpiresAt string `json:"expires_at"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	if req.ExpiresAt != "" {
		if _, err := time.Parse("2006-01-02", req.ExpiresAt); err != nil {
			writeJSON(w, 400, errResp("到期时间格式不对，用 2027-01-15 这种"))
			return
		}
	}
	s.subConvert.mu.Lock()
	defer s.subConvert.mu.Unlock()
	var rec *scRecord
	for i := range s.subConvert.data.Records {
		if s.subConvert.data.Records[i].ID == id {
			rec = &s.subConvert.data.Records[i]
			break
		}
	}
	if rec == nil {
		writeJSON(w, 404, errResp("记录不存在"))
		return
	}
	rec.ExpiresAt = req.ExpiresAt
	s.subConvert.saveLocked()
	detail := "清空到期时间（永不过期）"
	if req.ExpiresAt != "" {
		detail = fmt.Sprintf("到期时间改成 %s", req.ExpiresAt)
	}
	s.audit("订阅转换", "修改分发记录到期时间", clientIP(r), "成功", fmt.Sprintf("分给「%s」%s", rec.To, detail))
	writeJSON(w, 200, okResp(map[string]any{"record": rec}))
}

// handleSubConvertRecordsDelete 删一条分发记录，生成的订阅链接跟着删。
func (s *Server) handleSubConvertRecordsDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.subConvert.mu.Lock()
	defer s.subConvert.mu.Unlock()
	found := false
	var kept []scRecord
	for _, rec := range s.subConvert.data.Records {
		if rec.ID == id {
			found = true
			delete(s.subConvert.data.Blobs, rec.Token)
			continue
		}
		kept = append(kept, rec)
	}
	if !found {
		writeJSON(w, 404, errResp("记录不存在"))
		return
	}
	s.subConvert.data.Records = kept
	s.subConvert.saveLocked()
	s.audit("订阅转换", "删除分发记录", clientIP(r), "成功", id)
	writeJSON(w, 200, okResp(nil))
}

// handleSubConvertRecordsClear 一键清空全部记录与全部生成的链接。
func (s *Server) handleSubConvertRecordsClear(w http.ResponseWriter, r *http.Request) {
	s.subConvert.mu.Lock()
	defer s.subConvert.mu.Unlock()
	s.subConvert.data.Records = nil
	s.subConvert.data.Blobs = map[string]scBlob{}
	s.subConvert.saveLocked()
	s.audit("订阅转换", "清空分发记录", clientIP(r), "成功", "全部记录与生成的链接已清除")
	writeJSON(w, 200, okResp(nil))
}

// scLinksToSubLinks 把 /sc/ blob 解出来的链接列表转成 renderClashYAML
// 要的 subLink：名字从链接本身取（vmess 的 ps、其余协议的 #fragment，
// 见 parseNodeLink）；没名字的回落 host:port，再没有回落“节点 N”
// （renderClashYAML 会对重名加 (2) 后缀；NodeName 留空，/sc/ 节点
// 没有后端节点名，不出每节点 fallback 组）。
func scLinksToSubLinks(raw string) []subLink {
	var out []subLink
	for _, ln := range strings.Split(raw, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		name := ""
		if pl, err := parseNodeLink(ln); err == nil {
			name = strings.TrimSpace(pl.Name)
			if name == "" && pl.Host != "" {
				name = pl.Host
				if pl.Port > 0 {
					name += ":" + strconv.Itoa(pl.Port)
				}
			}
		}
		if name == "" {
			if u, err := url.Parse(ln); err == nil && u.Host != "" {
				name = u.Host
			}
		}
		if name == "" {
			name = fmt.Sprintf("节点 %d", len(out)+1)
		}
		out = append(out, subLink{Name: name, Link: ln})
	}
	return out
}

// scExpireUnix 分发记录到期日（YYYY-MM-DD）转 subscription-userinfo 头
// 的 expire Unix 秒：到期日当天 23:59:59（与 410 判定同一边界——
// 到期日当天仍可用、次日失效）；没填或写坏的日期回 0（永不过期，
// 沿用 v1.4.24 的做法：头非空但无到期时补 expire=0）。
func scExpireUnix(exp string) int64 {
	d, err := time.Parse("2006-01-02", strings.TrimSpace(exp))
	if err != nil {
		return 0
	}
	return time.Date(d.Year(), d.Month(), d.Day(), 23, 59, 59, 0, time.Local).Unix()
}

// handleSubConvertServe 公开拉取生成的订阅（GET /sc/<token>，不要认证：
// 这就是分发出去给客户端粘贴／扫码的订阅链接；token 不可猜，删记录即失效）。
// v1.4.93：返回 Clash YAML（分组复用 renderClashYAML，规则改市面通用）：
// FlClash 导入 base64 链接列表是空的（只有 proxies、没有 proxy-groups，
// 核心自动建的 GLOBAL 组是隐藏的，规则模式下被过滤掉，显示 0 节点）。
// blob.Content 本来就是 base64 存的，拉取时解码成链接列表再转 YAML；
// 存储内容非法（解不开 base64）仍回 500。Content-Type 改 text/yaml。
// 1.4.90：到期自动失效——按 token 找分发记录，读它的 ExpiresAt；到期日
// 当天仍可用，次日失效（按面板本地日期比）；没填到期永不过期；有 blob
// 但无记录（孤儿）不过期，照常出；过期返回 410“订阅已过期”。
// 1.4.93：带 subscription-userinfo 头，只带 expire（流量未知，不编流量数）。
func (s *Server) handleSubConvertServe(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	s.subConvert.mu.Lock()
	blob, ok := s.subConvert.data.Blobs[token]
	exp := ""
	for _, rec := range s.subConvert.data.Records {
		if rec.Token == token {
			exp = rec.ExpiresAt
			break
		}
	}
	s.subConvert.mu.Unlock()
	if !ok {
		http.Error(w, "链接不存在或已被清除", http.StatusNotFound)
		return
	}
	if exp != "" {
		// 存的日期本身就是 YYYY-MM-DD，写坏的忽略、按不过期处理，
		// 不把以前能用的链接打坏。
		if d, err := time.Parse("2006-01-02", exp); err == nil {
			if time.Now().Format("2006-01-02") > d.Format("2006-01-02") {
				http.Error(w, "订阅已过期", http.StatusGone)
				return
			}
		}
	}
	raw, err := base64.StdEncoding.DecodeString(blob.Content)
	if err != nil {
		http.Error(w, "链接已损坏", http.StatusInternalServerError)
		return
	}
	body := renderClashYAML(scLinksToSubLinks(string(raw)), "standard")
	w.Header().Set("subscription-userinfo", "expire="+strconv.FormatInt(scExpireUnix(exp), 10))
	w.Header().Set("Content-Type", "text/yaml; charset=utf-8")
	// 下载文件名（1.4.94）：与 /sub/ 同一个 helper，格式是 Clash YAML；
	// 第三方客户端按文件名给导入的订阅起名，没这个头只能回落域名。
	// 410 过期那条路不发 body，在上面就返回了，不经过这里。
	w.Header().Set("Content-Disposition", s.subContentDisposition("clash"))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}
