package main

// ---------- 阿里云 OSS 更新同步（v1.4.73） ----------
//
// 同步源是更新域名（默认 https://update.jiankong.cf）：面板拉
// version.json 解析出安装包下载地址，下载后推到配好的 OSS 桶里。桶只
// 在阿里云控制台建一次，面板不建桶；桶不存在时直白报错。同步只传文件，
// 不动远程配置：远程配置是 Ed25519 签名信封，私钥绝不进面板，
// update.oss_base_url 由主代理离线重签发布。
//
// 复用 remote_backup.go 的 S3 兼容客户端（SigV4，标准库）；OSS 的 S3
// 端点是 https://oss-cn-<地域>.aliyuncs.com，SigV4 区域即地域 ID。

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// UpdateOSSConfig 阿里云 OSS 更新同步配置（PanelConfig 的一部分）。
// SecretKey 只写不读：任何接口都不返回，前端留空 = 保持原值；
// 备份导出不含 SecretKey（与 R2／七牛云同款口径）。
type UpdateOSSConfig struct {
	Enabled    bool   `json:"enabled"`
	Region     string `json:"region,omitempty"` // 如 oss-cn-guangzhou
	Bucket     string `json:"bucket,omitempty"`
	AccessKey  string `json:"access_key,omitempty"`
	SecretKey  string `json:"secret_key,omitempty"`
	SourceURL  string `json:"source_url,omitempty"`  // 更新文件来源基地址，空 = 默认更新域名
	LastSync   string `json:"last_sync,omitempty"`   // 上次同步成功时间 RFC3339
	LastStatus string `json:"last_status,omitempty"` // 上次同步结果一句话
}

// defaultUpdateSourceURL 更新文件来源（自家服务器更新域名）。
const defaultUpdateSourceURL = "https://update.jiankong.cf"

// updateSourceURL 本次同步用的来源基地址（空 = 默认更新域名）。
func (o UpdateOSSConfig) updateSourceURL() string {
	u := strings.TrimSpace(o.SourceURL)
	if u == "" {
		return defaultUpdateSourceURL
	}
	return strings.TrimRight(u, "/")
}

// defaultOSSRegion OSS 默认地域：华南 3（广州），离用户最近。
const defaultOSSRegion = "oss-cn-guangzhou"

// ossRegions 阿里云 OSS 地域表（中国区，控制台“地域”一栏的 ID）。
// ossRegions 阿里云 OSS 公共云地域表（1.4.94 补全到官方现表 30 个；
// 分组顺序：大陆、香港、亚太其他、欧洲美洲、中东；中文名按官方写法。
// 两处变化注意：① oss-cn-wuhan 按官方现表改为 oss-cn-wuhan-lr
// （华中 1 武汉-本地地域）；② oss-cn-nanjing（华东 5 南京）不在
// 官方现表里，已移除。金融云／政务云／无地域属性不加（要特殊账号
// 或特殊桶类型）；悉尼 oss-ap-southeast-2 与孟买 oss-ap-south-1
// 不在官方现表里，不加。
func ossRegions() []struct{ ID, Name string } {
	return []struct{ ID, Name string }{
		// 中国大陆
		{"oss-cn-hangzhou", "华东 1（杭州）"},
		{"oss-cn-shanghai", "华东 2（上海）"},
		{"oss-cn-qingdao", "华北 1（青岛）"},
		{"oss-cn-beijing", "华北 2（北京）"},
		{"oss-cn-zhangjiakou", "华北 3（张家口）"},
		{"oss-cn-huhehaote", "华北 5（呼和浩特）"},
		{"oss-cn-wulanchabu", "华北 6（乌兰察布）"},
		{"oss-cn-shenzhen", "华南 1（深圳）"},
		{"oss-cn-heyuan", "华南 2（河源）"},
		{"oss-cn-guangzhou", "华南 3（广州）"},
		{"oss-cn-chengdu", "西南 1（成都）"},
		{"oss-cn-zhongwei", "西北 2（中卫）"},
		{"oss-cn-wuhan-lr", "华中 1（武汉-本地地域）"},
		// 中国香港
		{"oss-cn-hongkong", "中国香港"},
		// 亚太其他
		{"oss-ap-northeast-1", "日本（东京）"},
		{"oss-ap-northeast-2", "韩国（首尔）"},
		{"oss-ap-southeast-1", "新加坡"},
		{"oss-ap-southeast-3", "马来西亚（吉隆坡）"},
		{"oss-ap-southeast-5", "印度尼西亚（雅加达）"},
		{"oss-ap-southeast-6", "菲律宾（马尼拉）"},
		{"oss-ap-southeast-7", "泰国（曼谷）"},
		{"oss-ap-southeast-8", "马来西亚（柔佛州）"},
		// 欧洲与美洲
		{"oss-sa-east-1", "巴西（圣保罗）"},
		{"oss-eu-central-1", "德国（法兰克福）"},
		{"oss-eu-west-1", "英国（伦敦）"},
		{"oss-us-west-1", "美国（硅谷）"},
		{"oss-us-east-1", "美国（弗吉尼亚）"},
		{"oss-na-south-1", "墨西哥"},
		{"oss-eu-west-2", "法国（巴黎）"},
		// 中东
		{"oss-me-east-1", "阿联酋（迪拜）"},
	}
}

// validOSSRegion 判断地域 ID 是否在表里。
func validOSSRegion(id string) bool {
	for _, r := range ossRegions() {
		if r.ID == id {
			return true
		}
	}
	return false
}

// validOSSBucket 校验桶名（阿里云规则精简版）：3–63 字符，小写字母／
// 数字／短横线，首尾须是字母或数字。
func validOSSBucket(name string) bool {
	if len(name) < 3 || len(name) > 63 {
		return false
	}
	for i, c := range name {
		ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
		if !ok {
			return false
		}
		if (i == 0 || i == len(name)-1) && c == '-' {
			return false
		}
	}
	return true
}

// ossEndpoint OSS 的 S3 端点（path-style，见 s3Client）。
func ossEndpoint(region string) string {
	return "https://" + strings.TrimSpace(region) + ".aliyuncs.com"
}

// ossBaseURL 桶对应的公开地址（供填远程配置 update.oss_base_url 用）。
func ossBaseURL(bucket, region string) string {
	return "https://" + strings.TrimSpace(bucket) + "." + strings.TrimSpace(region) + ".aliyuncs.com"
}

// ossEndpointOverride OSS 端点覆盖（包级变量，测试用假桶时指向本地
// httptest 服务；默认空 = 按地域拼真实端点）。
var ossEndpointOverride = ""

// newOSSClient 按配置建 S3 客户端（测试可替身端点）。
func newOSSClient(cfg UpdateOSSConfig) *s3Client {
	ep := ossEndpointOverride
	if ep == "" {
		ep = ossEndpoint(cfg.Region)
	}
	return newS3Client(ep, cfg.Region, cfg.AccessKey, cfg.SecretKey, cfg.Bucket)
}

// updateOSSStatus OSS 同步状态（设置接口用，脱敏：密钥只回有没有）。
func (s *Server) updateOSSStatus() map[string]any {
	o := s.cfg.UpdateOSS
	baseURL := ""
	if o.Bucket != "" && o.Region != "" {
		baseURL = ossBaseURL(o.Bucket, o.Region)
	}
	return map[string]any{
		"enabled": o.Enabled, "region": o.Region, "bucket": o.Bucket,
		"access_key": o.AccessKey, "has_secret": o.SecretKey != "",
		"source_url": o.updateSourceURL(),
		"base_url":   baseURL, "last_sync": o.LastSync, "last_status": o.LastStatus,
	}
}

// updateManifest version.json 的内容（客户端三通道自托管契约：
// 顶层 download_url 是安卓默认，android／windows 对象按平台覆盖）。
type updateManifest struct {
	Version     string `json:"version"`
	DownloadURL string `json:"download_url"`
	Android     struct {
		DownloadURL string `json:"download_url"`
	} `json:"android"`
	Windows struct {
		DownloadURL string `json:"download_url"`
	} `json:"windows"`
}

// downloadURLs version.json 里要同步的安装包下载地址（去重；android
// 优先取 android 节，缺了才回落顶层）。
func (m *updateManifest) downloadURLs() []string {
	seen := map[string]bool{}
	var out []string
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		out = append(out, u)
	}
	if m.Android.DownloadURL != "" {
		add(m.Android.DownloadURL)
	} else {
		add(m.DownloadURL)
	}
	add(m.Windows.DownloadURL)
	return out
}

// maxUpdateFileBytes 单个更新文件上限（arm64 APK 约 112MB、Windows zip
// 约 61MB，512MB 足够；超了就拒收，不把面板内存撑爆）。
const maxUpdateFileBytes = 512 << 20

// fetchUpdateManifest 从更新域名拉 version.json（30 秒超时），返回解析
// 结果与原文（原文原样传 OSS，不重编码）。
func fetchUpdateManifest(ctx context.Context, source string) (*updateManifest, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	rawURL := strings.TrimRight(source, "/") + "/version.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("更新域名地址不对（%s）：%v", source, err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("拉 version.json 失败（%s）：%v", rawURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("拉 version.json 失败：%s 回 HTTP %d", rawURL, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, nil, fmt.Errorf("读 version.json 失败：%v", err)
	}
	var m updateManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, nil, fmt.Errorf("version.json 解析失败（%s）：%v", rawURL, err)
	}
	if strings.TrimSpace(m.Version) == "" {
		return nil, nil, fmt.Errorf("version.json 里没有 version 字段：%s", rawURL)
	}
	return &m, raw, nil
}

// checkUpdateDownloadURL 下载地址只认与来源同域名的 https（本地测试
// 127.0.0.1／::1／localhost 允许 http）；不跟来源走的地址不下，免得面
// 板被当成任意下载器。返回对象名（URL 路径最后一段）。
func checkUpdateDownloadURL(source, raw string) (string, error) {
	src, err := url.Parse(source)
	if err != nil {
		return "", fmt.Errorf("更新域名地址不对（%s）：%v", source, err)
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("下载地址解析失败（%s）：%v", raw, err)
	}
	if u.Host != src.Host {
		return "", fmt.Errorf("下载地址 %s 与更新域名 %s 不是同一域名，不下", raw, src.Host)
	}
	host := src.Hostname()
	loopback := host == "127.0.0.1" || host == "::1" || host == "localhost"
	if u.Scheme == "https" || (loopback && u.Scheme == "http") {
		// 允许。
	} else {
		return "", fmt.Errorf("下载地址 %s 须是 https", raw)
	}
	name := path.Base(u.Path)
	if name == "" || name == "." || name == "/" || strings.Contains(name, "\\") {
		return "", fmt.Errorf("下载地址 %s 里取不到文件名", raw)
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".apk", ".zip", ".exe":
	default:
		return "", fmt.Errorf("下载地址 %s 不是安装包（只认 .apk／.zip／.exe）", raw)
	}
	return name, nil
}

// downloadUpdateFile 下载一个安装包（单个 10 分钟超时，超 512MB 拒收）。
func downloadUpdateFile(ctx context.Context, source, raw string) (string, []byte, error) {
	name, err := checkUpdateDownloadURL(source, raw)
	if err != nil {
		return "", nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", nil, fmt.Errorf("下载 %s 失败：%v", name, err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("下载 %s 失败：%v", name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("下载 %s 失败：回 HTTP %d", name, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxUpdateFileBytes+1))
	if err != nil {
		return "", nil, fmt.Errorf("下载 %s 失败：%v", name, err)
	}
	if len(data) == 0 {
		return "", nil, fmt.Errorf("下载 %s 得到空文件", name)
	}
	if len(data) > maxUpdateFileBytes {
		return "", nil, fmt.Errorf("下载 %s 超过 512MB 上限，不收", name)
	}
	return name, data, nil
}

// updateFileContentType 安装包的 Content-Type（按后缀）。
func updateFileContentType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".json":
		return "application/json"
	case ".apk":
		return "application/vnd.android.package-archive"
	case ".zip":
		return "application/zip"
	case ".exe":
		return "application/octet-stream"
	default:
		return "application/octet-stream"
	}
}

// ossSyncResult OSS 同步结果：synced 是传了的文件名（version.json 在
// 首位），pruned 是清理掉的旧版对象名，pruneErr 是清理失败时的错误——
// 清理失败不判同步失败（文件已传上去、version.json 已指向新版），只
// 记进同步状态，让管理员看到。
type ossSyncResult struct {
	synced   []string
	pruned   []string
	pruneErr error
}

// syncUpdateToOSS 从更新域名拉 version.json，下载安装包后同步到 OSS
// （调用方须已校验配置配齐）。先探桶再拉文件：桶不存在直白报错（面
// 板不建桶）；拉不到 version.json、下载地址不对、下载失败都直白报错。
// version.json 设 Cache-Control: no-cache；全部对象公开读。传完再清
// 理旧的版本化对象（只留最新 2 版，见 pruneOldUpdateObjects）。
func (s *Server) syncUpdateToOSS(ctx context.Context) (ossSyncResult, error) {
	o := s.cfg.UpdateOSS
	if !o.Enabled {
		return ossSyncResult{}, fmt.Errorf("OSS 同步还没开启：先在设置页填好地域、Bucket 与密钥并保存")
	}
	if !validOSSRegion(o.Region) {
		return ossSyncResult{}, fmt.Errorf("OSS 地域不对：%q", o.Region)
	}
	if !validOSSBucket(o.Bucket) {
		return ossSyncResult{}, fmt.Errorf("OSS 桶名不对：%q（3–63 字符，小写字母／数字／短横线，首尾须是字母或数字）", o.Bucket)
	}
	if o.AccessKey == "" || o.SecretKey == "" {
		return ossSyncResult{}, fmt.Errorf("OSS 密钥没填全：AccessKey 与 SecretKey 都要填")
	}
	source := o.updateSourceURL()
	if _, err := url.ParseRequestURI(source); err != nil || !(strings.HasPrefix(source, "https://") || strings.HasPrefix(source, "http://")) {
		return ossSyncResult{}, fmt.Errorf("更新域名地址不对：%q（须是 http(s) 地址）", source)
	}
	client := newOSSClient(o)
	if err := client.HeadBucket(ctx); err != nil {
		if se, ok := err.(*s3Error); ok && (se.Code == "NoSuchBucket" || se.StatusCode == http.StatusNotFound) {
			return ossSyncResult{}, fmt.Errorf("桶 %s 不存在（地域 %s）：请先在阿里云 OSS 控制台创建，面板不建桶", o.Bucket, o.Region)
		}
		if se, ok := err.(*s3Error); ok && se.StatusCode == http.StatusForbidden {
			return ossSyncResult{}, fmt.Errorf("桶 %s 探不到（HTTP 403）：AccessKey 没有该桶权限，请检查密钥与桶归属", o.Bucket)
		}
		return ossSyncResult{}, fmt.Errorf("探桶失败：%v", err)
	}
	manifest, manifestRaw, err := fetchUpdateManifest(ctx, source)
	if err != nil {
		return ossSyncResult{}, err
	}
	urls := manifest.downloadURLs()
	if len(urls) == 0 {
		return ossSyncResult{}, fmt.Errorf("version.json（%s）里没有安装包下载地址：先确认自家服务器上发版文件齐了", source)
	}
	if err := client.PutObjectWithHeaders(ctx, "version.json", manifestRaw, "application/json", map[string]string{"x-amz-acl": "public-read", "Cache-Control": "no-cache"}); err != nil {
		return ossSyncResult{}, fmt.Errorf("传 version.json 失败：%v", err)
	}
	names := []string{"version.json"}
	for _, u := range urls {
		name, data, err := downloadUpdateFile(ctx, source, u)
		if err != nil {
			return ossSyncResult{}, err
		}
		if err := client.PutObjectWithHeaders(ctx, name, data, updateFileContentType(name), map[string]string{"x-amz-acl": "public-read"}); err != nil {
			return ossSyncResult{}, fmt.Errorf("传 %s 失败：%v", name, err)
		}
		names = append(names, name)
	}
	res := ossSyncResult{synced: names}
	// 传完再清理旧版：失败只记状态，不判同步失败（新版文件已在桶里）。
	res.pruned, res.pruneErr = pruneOldUpdateObjects(ctx, client)
	return res, nil
}

// keepUpdateVersions OSS 同步清理后每个版本化对象家族留的版本数
// （当前版＋上一个版；回滚只用得上上一个，更多是白占存储）。
const keepUpdateVersions = 2

// versionedUpdateObjectFamilies OSS 桶里带版本号的更新对象家族：
// 只有 Windows zip（zhexuexi-windows-<版本号>.zip）。APK
// （app-arm64-v8a-release.apk）与 version.json 不带版本号、每次
// 覆盖，绝不删；安装包 exe 不在更新通道里（version.json 只有
// android／windows 两个下载地址，windows 只指 zip），不列入。
// 以后更新通道真上了带版本号的 exe，再往这里加一行。
var versionedUpdateObjectFamilies = []struct{ Prefix, Suffix string }{
	{"zhexuexi-windows-", ".zip"},
}

// parseUpdateObjectVersion 从对象名里取版本号：只认前缀＋X.Y.Z 三段
// 数字＋后缀，别的（如 zhexuexi-windows-latest.zip、0.1 两段）一律
// 不认、不删。
func parseUpdateObjectVersion(prefix, suffix, key string) ([]int, bool) {
	if !strings.HasPrefix(key, prefix) || !strings.HasSuffix(key, suffix) {
		return nil, false
	}
	v := key[len(prefix) : len(key)-len(suffix)]
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return nil, false
	}
	nums := make([]int, 0, 3)
	for _, p := range parts {
		if p == "" {
			return nil, false
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		nums = append(nums, n)
	}
	return nums, true
}

// compareVersionNums 按版本号比较（缺段按 0；返回 -1／0／1）。
func compareVersionNums(a, b []int) int {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		var av, bv int
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}
	return 0
}

// pruneOldUpdateObjects 清理 OSS 桶里旧的版本化更新对象：每个家族按
// 版本号排（semver 数值比，不是字典序——0.1.10 比 0.1.9 新），只留
// 最新 keepUpdateVersions 个版本，其余的走 S3 DeleteObject 删掉，
// 返回删掉的对象名（按版本号从新到旧）。只删匹配家族且版本号是 X.Y.Z
// 的对象；version.json 与 APK 不在家族里，不会被删。列桶失败或中途
// 删失败时返回已删的与错误（调用方不因此判同步失败）。
func pruneOldUpdateObjects(ctx context.Context, client *s3Client) ([]string, error) {
	var deleted []string
	for _, fam := range versionedUpdateObjectFamilies {
		objs, err := client.ListObjects(ctx, fam.Prefix)
		if err != nil {
			return deleted, fmt.Errorf("列桶清理旧版失败：%v", err)
		}
		type verObj struct {
			key string
			ver []int
		}
		var vers []verObj
		for _, o := range objs {
			if v, ok := parseUpdateObjectVersion(fam.Prefix, fam.Suffix, o.Key); ok {
				vers = append(vers, verObj{key: o.Key, ver: v})
			}
		}
		sort.Slice(vers, func(i, j int) bool { return compareVersionNums(vers[i].ver, vers[j].ver) > 0 })
		if len(vers) <= keepUpdateVersions {
			continue
		}
		for _, vo := range vers[keepUpdateVersions:] {
			if err := client.DeleteObject(ctx, vo.key); err != nil {
				return deleted, fmt.Errorf("删旧版 %s 失败：%v", vo.key, err)
			}
			deleted = append(deleted, vo.key)
		}
	}
	return deleted, nil
}

// ---------- 设置接口 ----------

// handleUpdateOSSSet 保存 OSS 同步配置。SecretKey 留空 = 保持原值；
// 开启时逐项校验（地域／桶名／密钥缺一不可）。密钥绝不经接口返回，
// 审计明细里也不出现。
func (s *Server) handleUpdateOSSSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled   bool   `json:"enabled"`
		Region    string `json:"region"`
		Bucket    string `json:"bucket"`
		AccessKey string `json:"access_key"`
		SecretKey string `json:"secret_key"`
		SourceURL string `json:"source_url"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	n := s.cfg.UpdateOSS
	n.Enabled = req.Enabled
	n.Region = strings.TrimSpace(req.Region)
	if n.Region == "" {
		n.Region = defaultOSSRegion
	}
	n.Bucket = strings.TrimSpace(req.Bucket)
	n.AccessKey = strings.TrimSpace(req.AccessKey)
	if strings.TrimSpace(req.SecretKey) != "" {
		n.SecretKey = req.SecretKey
	}
	n.SourceURL = strings.TrimSpace(req.SourceURL)
	if n.SourceURL != "" {
		if _, err := url.ParseRequestURI(n.SourceURL); err != nil || !(strings.HasPrefix(n.SourceURL, "https://") || strings.HasPrefix(n.SourceURL, "http://")) {
			writeJSON(w, 400, errResp("更新域名地址不对：须是 http(s) 地址"))
			return
		}
	}
	if n.Enabled {
		if !validOSSRegion(n.Region) {
			writeJSON(w, 400, errResp("OSS 地域不对：请从下拉框里选"))
			return
		}
		if !validOSSBucket(n.Bucket) {
			writeJSON(w, 400, errResp("OSS 桶名不对：3–63 字符，小写字母／数字／短横线，首尾须是字母或数字"))
			return
		}
		if n.AccessKey == "" {
			writeJSON(w, 400, errResp("OSS：AccessKey 没填"))
			return
		}
		if n.SecretKey == "" {
			writeJSON(w, 400, errResp("OSS：SecretKey 没填"))
			return
		}
	}
	old := s.cfg.UpdateOSS
	s.cfg.UpdateOSS = n
	if err := s.saveConfig(); err != nil {
		s.cfg.UpdateOSS = old
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "设置 OSS 同步", fmt.Sprintf("启用=%v 桶=%s 地域=%s", n.Enabled, n.Bucket, n.Region), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{"update_oss": s.updateOSSStatus()}))
}

// handleUpdateOSSSync 立即同步一次：更新域名 → OSS 桶。
// 未配置时 400 明说；同步是同步请求（文件约 170MB，面板机上行一般
// 几秒到一分钟）；成功回传了的文件名与桶地址，失败回哪一步卡住了。
func (s *Server) handleUpdateOSSSync(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.UpdateOSS.Enabled {
		writeJSON(w, 400, errResp("OSS 同步还没开启：先在设置页填好地域、Bucket 与密钥并保存"))
		return
	}
	res, err := s.syncUpdateToOSS(r.Context())
	if err != nil {
		s.audit(s.currentUser(r), "同步到 OSS", s.cfg.UpdateOSS.Bucket, "失败", err.Error())
		writeJSON(w, 400, errResp(err.Error()))
		return
	}
	now := time.Now().Format(time.RFC3339)
	s.cfg.UpdateOSS.LastSync = now
	status := fmt.Sprintf("成功：同步了 %d 个文件（%s）", len(res.synced), strings.Join(res.synced, "、"))
	if len(res.pruned) > 0 {
		status += fmt.Sprintf("，清理旧版 %d 个（%s）", len(res.pruned), strings.Join(res.pruned, "、"))
	}
	if res.pruneErr != nil {
		status += "；旧版清理失败：" + res.pruneErr.Error()
	}
	s.cfg.UpdateOSS.LastStatus = status
	_ = s.saveConfig()
	s.audit(s.currentUser(r), "同步到 OSS", s.cfg.UpdateOSS.Bucket, "成功", status)
	writeJSON(w, 200, okResp(map[string]any{
		"update_oss": s.updateOSSStatus(),
		"synced":     res.synced,
		"pruned":     res.pruned,
		"base_url":   ossBaseURL(s.cfg.UpdateOSS.Bucket, s.cfg.UpdateOSS.Region),
		"msg":        fmt.Sprintf("已同步 %d 个文件到 OSS 桶 %s", len(res.synced), s.cfg.UpdateOSS.Bucket),
	}))
}
