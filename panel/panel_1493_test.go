package main

// 面板 1.4.93：/sc/ 返回 Clash YAML（分组面板的、规则市面通用）＋
// 生成链接走对外域名＋/sc/ 带 userinfo 头＋Caddy 补 /sc/ 转发与自检
// 探针＋更新脚本最后一步容错/重试。背景见 1493-changes.md。
//
// 回归用例：①静态（版本／CHANGELOG／教程）；② /sc/ 转 YAML 的分组与
// 通用规则、userinfo 头、生成链接域名；③ 网关 /sc/ 探针（跳过／通／
// 410／非 YAML）；④ 更新脚本重试函数（失败重试路径）。
// 用法：go test -run Test.*1493 .

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestVersion1493 CHANGELOG v1.4.93 一节仍在 v1.4.92 之上，提到订阅
// 转换、Clash；VERSION 文件是 1.4.94；TUTORIAL.md 版本现状句是 1.4.94；
// TUTORIAL.md 与面板内教程的订阅转换一节提到 Clash YAML，不再说
// base64 编码通用订阅格式。
func TestVersion1493(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.93") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.93 一节")
	}
	if strings.Index(s, "### v1.4.93") > strings.Index(s, "### v1.4.92") {
		t.Fatal("CHANGELOG.md 里 v1.4.93 一节应在 v1.4.92 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.93"):]
	for _, want := range []string{"订阅转换", "Clash"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.93 一节应提到：%s", want)
		}
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.103" {
		t.Fatalf("VERSION 文件应为 1.4.103，实际是 %s", strings.TrimSpace(string(vb)))
	}
	tut, err := os.ReadFile(filepath.Join("..", "TUTORIAL.md"))
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	tuts := string(tut)
	if !strings.Contains(tuts, "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.103")
	}
	if !strings.Contains(tuts, "Clash YAML") {
		t.Fatal("TUTORIAL.md 订阅转换一节应提到 Clash YAML")
	}
	if strings.Contains(tuts, "生成的订阅链接内容是 base64 编码，通用订阅格式") {
		t.Fatal("TUTORIAL.md 不应再说生成的订阅链接内容是 base64（1.4.93 已改 Clash YAML）")
	}
	ih, err := os.ReadFile(filepath.Join("web", "index.html"))
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	if !strings.Contains(string(ih), "Clash YAML") {
		t.Fatal("面板内教程订阅转换一节应提到 Clash YAML")
	}
}

// scTestLinks1493 /sc/ 转 YAML 用的合成链接（TEST-NET 地址，绝不用
// 真实节点）：一条 vless、一条 trojan、一条带名字的 vmess。
func scTestLinks1493(t *testing.T) []string {
	t.Helper()
	vmessJSON := `{"v":"2","ps":"VMess-1","add":"203.0.113.12","port":"443","id":"550e8400-e29b-41d4-a716-446655440000","aid":"0","net":"ws","type":"none","host":"","path":"","tls":""}`
	// vmess 链接用 RawURLEncoding（无填充），与 decodeVmessLink 一致；
	// StdEncoding 的 +/= 会让解码失败、节点被跳过。
	return []string{
		"vless://550e8400-e29b-41d4-a716-446655440000@203.0.113.10:443?encryption=none#Test-1",
		"trojan://pass@203.0.113.11:443#Test-2",
		"vmess://" + base64.RawURLEncoding.EncodeToString([]byte(vmessJSON)),
	}
}

// TestRenderClashStandard1493 renderClashYAML 的 standard 模式（/sc/
// 用）：分组与自家订阅一样（自动选择／GLOBAL／手动选择／社交／流媒体），
// 规则是市面通用三行，不含面板自家的白名单规则；split 模式仍是
// MATCH,DIRECT（没被新模式带坏）。
func TestRenderClashStandard1493(t *testing.T) {
	links := []subLink{
		{Name: "Test-1", Link: "vless://550e8400-e29b-41d4-a716-446655440000@203.0.113.10:443?encryption=none"},
		{Name: "Test-2", Link: "trojan://pass@203.0.113.11:443"},
	}
	out := renderClashYAML(links, "standard")
	for _, want := range []string{
		"proxy-groups:", "name: \"自动选择\"", "name: \"GLOBAL\"",
		"name: \"手动选择\"", "name: \"社交\"", "name: \"流媒体\"",
		"  - GEOIP,CN,DIRECT", "  - GEOSITE,CN,DIRECT", "  - MATCH,手动选择",
		"Test-1", "Test-2",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("standard 模式应含 %q，实际：\n%s", want, out)
		}
	}
	for _, no := range []string{
		"DOMAIN-SUFFIX,tiktok.com", "DOMAIN-SUFFIX,facebook.com",
		"DOMAIN-SUFFIX,youtube.com", "MATCH,DIRECT",
		"name: \"中转节点\"", "name: \"直连节点\"",
	} {
		if strings.Contains(out, no) {
			t.Fatalf("standard 模式不应含 %q，实际：\n%s", no, out)
		}
	}
	split := renderClashYAML(links, "split")
	if !strings.Contains(split, "  - MATCH,DIRECT") {
		t.Fatalf("split 模式仍应是 MATCH,DIRECT，实际：\n%s", split)
	}
	if strings.Contains(split, "GEOIP,CN,DIRECT") {
		t.Fatalf("split 模式不应含通用规则，实际：\n%s", split)
	}
}

// TestClashProxyVmess1493 vmess 节点能进 Clash YAML（1.4.93 修：
// clashProxyFromLink 以前先拦 host/port，vmess:// 后是 base64、
// 没有端口，整条会被静默丢掉；/sub/ 的 Clash 输出同样受影响）。
func TestClashProxyVmess1493(t *testing.T) {
	links := scTestLinks1493(t)
	out := renderClashYAML([]subLink{{Name: "VMess-1", Link: links[2]}}, "standard")
	for _, want := range []string{
		"- name: \"VMess-1\"", "type: vmess",
		"server: \"203.0.113.12\"", "port: 443",
		"uuid: \"550e8400-e29b-41d4-a716-446655440000\"",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("vmess 节点应渲染进 Clash YAML，缺 %q，实际：\n%s", want, out)
		}
	}
	// 坏的 vmess（解不开 base64）仍跳过，不把整份 YAML 弄坏。
	bad := renderClashYAML([]subLink{{Name: "Bad", Link: "vmess://!!!not-base64!!!"}}, "standard")
	if strings.Contains(bad, "Bad") {
		t.Fatalf("解不开的 vmess 应被跳过，实际：\n%s", bad)
	}
}

// TestScLinksToSubLinks1493 /sc/ 链接列表转 subLink：名字从链接本身取
// （vmess 的 ps、其余协议的 #fragment）；没名字的回落 host:port。
func TestScLinksToSubLinks1493(t *testing.T) {
	links := scTestLinks1493(t)
	raw := strings.Join(links, "\n") + "\n"
	got := scLinksToSubLinks(raw)
	if len(got) != 3 {
		t.Fatalf("应转出 3 条 subLink，实际 %d 条", len(got))
	}
	if got[0].Name != "Test-1" {
		t.Fatalf("vless 名字应取 #fragment Test-1，实际 %q", got[0].Name)
	}
	if got[1].Name != "Test-2" {
		t.Fatalf("trojan 名字应取 #fragment Test-2，实际 %q", got[1].Name)
	}
	if got[2].Name != "VMess-1" {
		t.Fatalf("vmess 名字应取 ps VMess-1，实际 %q", got[2].Name)
	}
	// 没名字的链接回落 host:port。
	got2 := scLinksToSubLinks("vless://550e8400-e29b-41d4-a716-446655440000@203.0.113.13:8443?encryption=none\n")
	if len(got2) != 1 || got2[0].Name != "203.0.113.13:8443" {
		t.Fatalf("没名字的链接应回落 host:port，实际 %+v", got2)
	}
}

// scServeFull1493 公开拉取 /sc/，返回状态码、全部响应头、正文。
func scServeFull1493(t *testing.T, mux *http.ServeMux, token string) (int, http.Header, string) {
	t.Helper()
	req := httptest.NewRequest("GET", "/sc/"+token, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec.Code, rec.Header(), rec.Body.String()
}

// scSeed1493 直接往分发记录里放一条 blob＋记录（不走生成接口，
// 种子数据与生成逻辑解耦）；返回 token。
func scSeed1493(t *testing.T, s *Server, links []string, expiresAt string) string {
	t.Helper()
	tok := "tok1493test"
	content := base64.StdEncoding.EncodeToString([]byte(strings.Join(links, "\n")))
	s.subConvert.mu.Lock()
	defer s.subConvert.mu.Unlock()
	if s.subConvert.data.Blobs == nil {
		s.subConvert.data.Blobs = map[string]scBlob{}
	}
	s.subConvert.data.Blobs[tok] = scBlob{Content: content, CreatedAt: "2026-12-08T14:00:00Z"}
	s.subConvert.data.Records = append(s.subConvert.data.Records, scRecord{
		ID: "r1493", Token: tok, To: "测试", Source: "example.com",
		ExpiresAt: expiresAt, SubLink: "https://example.com/sc/" + tok,
		CreatedAt: "2026-12-08T14:00:00Z",
	})
	return tok
}

// TestScServeClashYAML1493 公开拉取 /sc/：200、Content-Type 是
// text/yaml、正文是带分组与通用规则的 Clash YAML、userinfo 头只有
// expire（到期日当天 23:59:59 的 Unix 秒）。
func TestScServeClashYAML1493(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	tok := scSeed1493(t, s, scTestLinks1493(t), tomorrow)
	mux := scMux1485(s)
	code, h, body := scServeFull1493(t, mux, tok)
	if code != 200 {
		t.Fatalf("公开拉取应回 200，实际 %d：%s", code, body)
	}
	if ct := h.Get("Content-Type"); !strings.HasPrefix(ct, "text/yaml") {
		t.Fatalf("Content-Type 应是 text/yaml，实际 %q", ct)
	}
	for _, want := range []string{
		"proxy-groups:", "name: \"自动选择\"", "name: \"GLOBAL\"",
		"name: \"手动选择\"", "  - GEOIP,CN,DIRECT",
		"  - GEOSITE,CN,DIRECT", "  - MATCH,手动选择",
		"Test-1", "Test-2", "VMess-1",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("正文应含 %q，实际：\n%s", want, body)
		}
	}
	for _, proto := range []string{"vless://", "trojan://", "vmess://"} {
		if strings.Contains(body, proto) {
			t.Fatalf("正文不应含明文 %s 链接，实际：\n%s", proto, body)
		}
	}
	d, _ := time.Parse("2006-01-02", tomorrow)
	wantExpire := time.Date(d.Year(), d.Month(), d.Day(), 23, 59, 59, 0, time.Local).Unix()
	if got := h.Get("subscription-userinfo"); got != "expire="+strconv.FormatInt(wantExpire, 10) {
		t.Fatalf("userinfo 头应只有 expire=%d，实际 %q", wantExpire, got)
	}
}

// TestScServeUserinfoNoExpiry1493 没填到期与孤儿订阅：userinfo 头是
// expire=0（永不过期），不编流量数。
func TestScServeUserinfoNoExpiry1493(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	tok := scSeed1493(t, s, scTestLinks1493(t), "")
	mux := scMux1485(s)
	if code, h, _ := scServeFull1493(t, mux, tok); code != 200 {
		t.Fatalf("没填到期公开拉取应回 200，实际 %d", code)
	} else if got := h.Get("subscription-userinfo"); got != "expire=0" {
		t.Fatalf("没填到期 userinfo 头应是 expire=0，实际 %q", got)
	}
	// 孤儿订阅（有 blob、无记录）：同样 200 + expire=0。
	s2 := newTestServer1349(t, t.TempDir())
	content := base64.StdEncoding.EncodeToString([]byte(strings.Join(scTestLinks1493(t), "\n")))
	s2.subConvert.mu.Lock()
	if s2.subConvert.data.Blobs == nil {
		s2.subConvert.data.Blobs = map[string]scBlob{}
	}
	s2.subConvert.data.Blobs["orphan1493"] = scBlob{Content: content, CreatedAt: "2026-12-08T14:00:00Z"}
	s2.subConvert.mu.Unlock()
	if code, h, _ := scServeFull1493(t, scMux1485(s2), "orphan1493"); code != 200 {
		t.Fatalf("孤儿订阅公开拉取应回 200，实际 %d", code)
	} else if got := h.Get("subscription-userinfo"); got != "expire=0" {
		t.Fatalf("孤儿订阅 userinfo 头应是 expire=0，实际 %q", got)
	}
}

// TestScAbsSubLink1493 生成链接：配了订阅对外域名走对外域名，没配
// 走本次请求的协议与 Host。
func TestScAbsSubLink1493(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	s.cfg.SubPublicDomain = "cc.example.com"
	req := httptest.NewRequest("GET", "http://panel.example.com:11111/api/v1/subconvert/generate", nil)
	if got := s.scAbsSubLink(req, "tok123", 2); got != "https://cc.example.com/sc/tok123?n=2" {
		t.Fatalf("配了对外域名应走对外域名，实际 %q", got)
	}
	s.cfg.SubPublicDomain = ""
	if got := s.scAbsSubLink(req, "tok123", 2); got != "http://panel.example.com:11111/sc/tok123?n=2" {
		t.Fatalf("没配对外域名应走请求 Host，实际 %q", got)
	}
	req.Header.Set("X-Forwarded-Proto", "https")
	if got := s.scAbsSubLink(req, "tok123", 2); got != "https://panel.example.com:11111/sc/tok123?n=2" {
		t.Fatalf("X-Forwarded-Proto https 时应用 https，实际 %q", got)
	}
}

// stubGateway1493 网关自检用的桩：老三路按字段回，/sc/ 按字段回。
type stubGateway1493 struct {
	scStatus      int
	scContentType string
	scBody        string
}

func (g *stubGateway1493) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/api/v1/public-info":
		w.WriteHeader(200)
		fmt.Fprint(w, `{"ok":true}`)
	case r.URL.Path == "/client-config.json":
		w.WriteHeader(200)
		fmt.Fprint(w, `{"version":1}`)
	case strings.HasPrefix(r.URL.Path, "/sub/"):
		w.WriteHeader(200)
		fmt.Fprint(w, singboxBody1350(2))
	case strings.HasPrefix(r.URL.Path, "/sc/"):
		w.Header().Set("Content-Type", g.scContentType)
		w.WriteHeader(g.scStatus)
		fmt.Fprint(w, g.scBody)
	default:
		w.WriteHeader(404)
		fmt.Fprint(w, "Not Found")
	}
}

// TestGatewaySubConvertSkipped1493 没有分发记录时 /sc/ 探针跳过：
// OK=true、Skipped=true，不算失败；四条检测都在。
func TestGatewaySubConvertSkipped1493(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	setGatewayCfg1350(s, true, "ccpanel.example.com", "gw.example.com")
	tok := "sub_" + strings.Repeat("b", 64)
	enc, err := s.encryptSubTokenNow(tok)
	if err != nil {
		t.Fatalf("encryptSubTokenNow: %v", err)
	}
	s.cfg.SubUsers = []SubUser{{ID: "u1", Name: "甲", TokenEnc: enc}}
	stub := &stubGateway1493{scStatus: 404, scContentType: "text/plain; charset=utf-8"}
	srv := httptest.NewServer(stub)
	defer srv.Close()
	items := s.runGatewayChecks(srv.URL, "", checkClient1350())
	if len(items) != 4 {
		t.Fatalf("应返回 4 条检测，实际 %d 条", len(items))
	}
	it := items[3]
	if it.Name != "subconvert" {
		t.Fatalf("第 4 条应是 subconvert，实际 %q", it.Name)
	}
	if !it.OK || !it.Skipped {
		t.Fatalf("无分发记录时 /sc/ 探针应 OK 且跳过，实际 ok=%v skipped=%v reason=%q", it.OK, it.Skipped, it.Reason)
	}
	if !strings.Contains(it.Reason, "跳过") {
		t.Fatalf("跳过时理由应写明跳过，实际 %q", it.Reason)
	}
	if gatewayCheckLabel("subconvert") != "订阅转换" {
		t.Fatalf("网关检测项中文名 subconvert 应是“订阅转换”，实际 %q", gatewayCheckLabel("subconvert"))
	}
}

// TestGatewaySubConvertOK1493 有未到期的分发记录、网关回 200 + YAML：
// /sc/ 探针通，不跳过。
func TestGatewaySubConvertOK1493(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	setGatewayCfg1350(s, true, "ccpanel.example.com", "gw.example.com")
	tok := "sub_" + strings.Repeat("b", 64)
	enc, err := s.encryptSubTokenNow(tok)
	if err != nil {
		t.Fatalf("encryptSubTokenNow: %v", err)
	}
	s.cfg.SubUsers = []SubUser{{ID: "u1", Name: "甲", TokenEnc: enc}}
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	scSeed1493(t, s, scTestLinks1493(t), tomorrow)
	stub := &stubGateway1493{scStatus: 200, scContentType: "text/yaml; charset=utf-8", scBody: "proxies: []\n"}
	srv := httptest.NewServer(stub)
	defer srv.Close()
	items := s.runGatewayChecks(srv.URL, "", checkClient1350())
	it := items[3]
	if !it.OK || it.Skipped {
		t.Fatalf("/sc/ 回 200 + YAML 时探针应通且不跳过，实际 ok=%v skipped=%v reason=%q", it.OK, it.Skipped, it.Reason)
	}
}

// TestGatewaySubConvert4101493 网关回 410（记录恰好过期）：路由通，
// 探针算通。
func TestGatewaySubConvert4101493(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	setGatewayCfg1350(s, true, "ccpanel.example.com", "gw.example.com")
	tok := "sub_" + strings.Repeat("b", 64)
	enc, err := s.encryptSubTokenNow(tok)
	if err != nil {
		t.Fatalf("encryptSubTokenNow: %v", err)
	}
	s.cfg.SubUsers = []SubUser{{ID: "u1", Name: "甲", TokenEnc: enc}}
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	scSeed1493(t, s, scTestLinks1493(t), yesterday)
	stub := &stubGateway1493{scStatus: 410, scContentType: "text/plain; charset=utf-8", scBody: "订阅已过期"}
	srv := httptest.NewServer(stub)
	defer srv.Close()
	items := s.runGatewayChecks(srv.URL, "", checkClient1350())
	it := items[3]
	if !it.OK {
		t.Fatalf("/sc/ 回 410 时探针应算通（路由通、记录过期），实际 reason=%q", it.Reason)
	}
}

// TestGatewaySubConvertNotYAML1493 网关回 200 但不是 YAML（面板还没
// 升到 1.4.93）：探针不通，理由写明。
func TestGatewaySubConvertNotYAML1493(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	setGatewayCfg1350(s, true, "ccpanel.example.com", "gw.example.com")
	tok := "sub_" + strings.Repeat("b", 64)
	enc, err := s.encryptSubTokenNow(tok)
	if err != nil {
		t.Fatalf("encryptSubTokenNow: %v", err)
	}
	s.cfg.SubUsers = []SubUser{{ID: "u1", Name: "甲", TokenEnc: enc}}
	scSeed1493(t, s, scTestLinks1493(t), "")
	stub := &stubGateway1493{scStatus: 200, scContentType: "text/plain; charset=utf-8", scBody: "dGVzdA=="}
	srv := httptest.NewServer(stub)
	defer srv.Close()
	items := s.runGatewayChecks(srv.URL, "", checkClient1350())
	it := items[3]
	if it.OK {
		t.Fatalf("/sc/ 回 200 但不是 YAML 时探针应不通")
	}
	if !strings.Contains(it.Reason, "Clash YAML") {
		t.Fatalf("理由应写明不是 Clash YAML，实际 %q", it.Reason)
	}
}

// ---------- 更新脚本重试函数（panel-install.sh 的 start_panel_with_retry） ----------

// extractStartRetry1493 从 ../panel-install.sh 里把 start_panel_with_retry
// 那段（BEGIN/END 标记之间）抽出来，返回内容。
func extractStartRetry1493(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "panel-install.sh"))
	if err != nil {
		t.Fatalf("读 panel-install.sh 失败：%v", err)
	}
	s := string(b)
	start := strings.Index(s, "# start_panel_with_retry BEGIN")
	if start < 0 {
		t.Fatal("panel-install.sh 里找不到 start_panel_with_retry BEGIN 标记")
	}
	start = strings.Index(s[start:], "\n") + start + 1
	end := strings.Index(s, "# start_panel_with_retry END")
	if end < 0 || end <= start {
		t.Fatal("panel-install.sh 里找不到 start_panel_with_retry END 标记")
	}
	return s[start:end]
}

// writeStub1493 写一个桩命令（systemctl/curl/sleep）到 dir，返回路径。
func writeStub1493(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatalf("写桩 %s 失败：%v", name, err)
	}
	return p
}

// runStartRetry1493 在桩环境下跑一次 start_panel_with_retry，返回
// 退出码、合并输出、调用记录、临时目录（读 BIN 与错误日志用）。
// restartFails/curlFails 是桩一开始的失败次数。
func runStartRetry1493(t *testing.T, restartFails, curlFails int, withBackup bool) (int, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatalf("建 PANEL_HOME 失败：%v", err)
	}
	bin := filepath.Join(dir, "zhexuexi-panel")
	if err := os.WriteFile(bin, []byte("new-binary"), 0o755); err != nil {
		t.Fatalf("写 BIN 失败：%v", err)
	}
	if withBackup {
		if err := os.WriteFile(bin+".bak", []byte("old-binary"), 0o755); err != nil {
			t.Fatalf("写 BIN.bak 失败：%v", err)
		}
	}
	log := filepath.Join(dir, "calls.log")
	restartFailsFile := filepath.Join(dir, "restart_fails")
	curlFailsFile := filepath.Join(dir, "curl_fails")
	restartedFile := filepath.Join(dir, "restarted")
	_ = os.WriteFile(restartFailsFile, []byte(strconv.Itoa(restartFails)), 0o644)
	_ = os.WriteFile(curlFailsFile, []byte(strconv.Itoa(curlFails)), 0o644)
	sysctl := writeStub1493(t, dir, "systemctl", `#!/usr/bin/env bash
echo "systemctl $*" >> "$STUB_LOG"
case "$1" in
  stop|enable) exit 0 ;;
  restart)
    n=$(cat "$STUB_RESTART_FAILS" 2>/dev/null || echo 0)
    if [ "$n" -gt 0 ]; then echo $((n-1)) > "$STUB_RESTART_FAILS"; exit 1; fi
    touch "$STUB_RESTARTED"
    exit 0 ;;
  is-active)
    [ -f "$STUB_RESTARTED" ] && exit 0 || exit 1 ;;
  *) exit 0 ;;
esac
`)
	curlStub := writeStub1493(t, dir, "curl", `#!/usr/bin/env bash
echo "curl $*" >> "$STUB_LOG"
n=$(cat "$STUB_CURL_FAILS" 2>/dev/null || echo 0)
if [ "$n" -gt 0 ]; then echo $((n-1)) > "$STUB_CURL_FAILS"; exit 22; fi
exit 0
`)
	sleepStub := writeStub1493(t, dir, "sleep", "#!/usr/bin/env bash\nexit 0\n")
	extracted := filepath.Join(dir, "start_retry.sh")
	if err := os.WriteFile(extracted, []byte(extractStartRetry1493(t)), 0o644); err != nil {
		t.Fatalf("写抽出的函数失败：%v", err)
	}
	runner := filepath.Join(dir, "run.sh")
	if err := os.WriteFile(runner, []byte("#!/usr/bin/env bash\nsource \"$1\"\nstart_panel_with_retry\n"), 0o755); err != nil {
		t.Fatalf("写 runner 失败：%v", err)
	}
	cmd := exec.Command("bash", runner, extracted)
	cmd.Env = append(os.Environ(),
		"BIN="+bin, "PANEL_HOME="+home, "PANEL_PORT_NOW=11111",
		"_START_SYSTEMCTL="+sysctl, "_START_CURL="+curlStub, "_START_SLEEP="+sleepStub,
		"STUB_LOG="+log, "STUB_RESTART_FAILS="+restartFailsFile,
		"STUB_CURL_FAILS="+curlFailsFile, "STUB_RESTARTED="+restartedFile,
	)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("跑 runner 失败：%v", err)
		}
	}
	calls, _ := os.ReadFile(log)
	return code, string(out), string(calls), dir
}

// TestStartPanelRetry1493 更新脚本重试函数：restart 失败两次、第 3 次
// 成功且健康检查通 → 退出 0，restart 正好调了 3 次。
func TestStartPanelRetry1493(t *testing.T) {
	code, out, calls, _ := runStartRetry1493(t, 2, 0, false)
	if code != 0 {
		t.Fatalf("restart 失败两次后成功应退出 0，实际 %d，输出：%s", code, out)
	}
	if n := strings.Count(calls, "restart zhexuexi-panel"); n != 3 {
		t.Fatalf("restart 应调 3 次，实际 %d 次，调用记录：\n%s", n, calls)
	}
	if !strings.Contains(out, "面板服务已启动") {
		t.Fatalf("成功时应打印已启动，实际：%s", out)
	}
}

// TestStartPanelRetryHealth1493 restart 成功但健康检查先失败一次、
// 再成功 → 退出 0，restart 调了 2 次（curl 桩失败 2 次＝一次健康
// 检查里 https 与 http 各失败一次）。
func TestStartPanelRetryHealth1493(t *testing.T) {
	code, out, calls, _ := runStartRetry1493(t, 0, 2, false)
	if code != 0 {
		t.Fatalf("健康检查失败一次后成功应退出 0，实际 %d，输出：%s", code, out)
	}
	if n := strings.Count(calls, "restart zhexuexi-panel"); n != 2 {
		t.Fatalf("restart 应调 2 次，实际 %d 次，调用记录：\n%s", n, calls)
	}
}

// TestStartPanelRetryRollback1493 restart 失败 3 次、有旧二进制备份 →
// 第 4 次 restart（回滚）成功：退出 1（更新失败），但 BIN 内容变回
// 旧版，错误日志写了已回滚旧版。
func TestStartPanelRetryRollback1493(t *testing.T) {
	code, out, calls, dir := runStartRetry1493(t, 3, 0, true)
	if code != 1 {
		t.Fatalf("restart 失败 3 次后回滚成功应退出 1（更新失败），实际 %d，输出：%s", code, out)
	}
	if n := strings.Count(calls, "restart zhexuexi-panel"); n != 4 {
		t.Fatalf("restart 应调 4 次（3 次重试＋1 次回滚），实际 %d 次，调用记录：\n%s", n, calls)
	}
	if !strings.Contains(out, "回滚") {
		t.Fatalf("应打印回滚，实际：%s", out)
	}
	binContent, err := os.ReadFile(filepath.Join(dir, "zhexuexi-panel"))
	if err != nil {
		t.Fatalf("读回滚后的 BIN 失败：%v", err)
	}
	if string(binContent) != "old-binary" {
		t.Fatalf("回滚后 BIN 应是旧版内容，实际 %q", string(binContent))
	}
	errLog, err := os.ReadFile(filepath.Join(dir, "home", "last-update-error.log"))
	if err != nil {
		t.Fatalf("回滚后应写错误日志，实际读失败：%v", err)
	}
	if !strings.Contains(string(errLog), "新版启动失败，已回滚旧版") {
		t.Fatalf("错误日志应写明已回滚旧版，实际：%s", string(errLog))
	}
}

// TestStartPanelRetryRollbackFail1493 restart 一直失败、回滚也失败 →
// 退出 1，错误日志写“回滚旧版也失败”，不是“未回滚”（二进制已拷回）。
func TestStartPanelRetryRollbackFail1493(t *testing.T) {
	code, out, calls, dir := runStartRetry1493(t, 99, 0, true)
	if code != 1 {
		t.Fatalf("回滚也失败应退出 1，实际 %d，输出：%s", code, out)
	}
	if n := strings.Count(calls, "restart zhexuexi-panel"); n != 4 {
		t.Fatalf("restart 应调 4 次（3 次重试＋1 次回滚），实际 %d 次，调用记录：\n%s", n, calls)
	}
	errLog, err := os.ReadFile(filepath.Join(dir, "home", "last-update-error.log"))
	if err != nil {
		t.Fatalf("回滚失败后应写错误日志，实际读失败：%v", err)
	}
	if !strings.Contains(string(errLog), "回滚旧版也失败") {
		t.Fatalf("错误日志应写明回滚旧版也失败，实际：%s", string(errLog))
	}
}

// TestStartPanelRetryNoBackup1493 restart 与健康检查一直失败、无备份 →
// 退出 1，错误日志写了“未回滚”。
func TestStartPanelRetryNoBackup1493(t *testing.T) {
	code, out, _, dir := runStartRetry1493(t, 99, 99, false)
	if code != 1 {
		t.Fatalf("一直失败且无备份应退出 1，实际 %d，输出：%s", code, out)
	}
	if !strings.Contains(out, "启动失败") {
		t.Fatalf("应打印启动失败，实际：%s", out)
	}
	errLog, err := os.ReadFile(filepath.Join(dir, "home", "last-update-error.log"))
	if err != nil {
		t.Fatalf("无备份失败后应写错误日志，实际读失败：%v", err)
	}
	if !strings.Contains(string(errLog), "未回滚") {
		t.Fatalf("错误日志应写明未回滚，实际：%s", string(errLog))
	}
}
