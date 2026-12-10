package main

// 面板 1.4.94：VMess 解码补标准 base64 兜底。背景：1.4.93 实测发现
// /sc/ 返回的 Clash YAML 只有 68 个节点，订阅本身 82 条链接，丢的
// 14 条全是标准 base64（含 + /）编码的 VMess 链接——decodeVmessLink
// 只认 RawURLEncoding，解码失败就静默跳过；/sub/ 的 Clash 输出走
// 同一条 clashProxyFromLink，同样受影响。本版两处一起修：
// ① decodeVmessLink（subscription.go）；② parseNodeLink 的 vmess
// 分支（validate.go，同函数 ss 分支早已有 RawURL→Std 兜底）。
// 修法：先试 RawURLEncoding，失败再补齐 padding 用 StdEncoding。
// 回归用例：①静态（版本／CHANGELOG）；②两种解码路径；③ 端到端
// 渲染；④ parseNodeLink。测试用合成链接（TEST-NET 地址）。
// 用法：go test -run Test.*1494 .

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestVersion1494 CHANGELOG v1.4.94 一节置顶，在 v1.4.93 之上，提到
// VMess 与解码；VERSION 文件是 1.4.94；TUTORIAL.md 版本现状句是 1.4.94。
func TestVersion1494(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.94") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.94 一节")
	}
	if strings.Index(s, "### v1.4.94") > strings.Index(s, "### v1.4.93") {
		t.Fatal("CHANGELOG.md 里 v1.4.94 一节应在 v1.4.93 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.94"):]
	for _, want := range []string{"VMess", "解码"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.94 一节应提到：%s", want)
		}
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.102" {
		t.Fatalf("VERSION 文件应为 1.4.102，实际是 %s", strings.TrimSpace(string(vb)))
	}
	tut, err := os.ReadFile(filepath.Join("..", "TUTORIAL.md"))
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.102** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.102")
	}
}

// stdVmessLink1494 造一条标准 base64 编码的 VMess 链接：编码后必须
// 含 + 或 /（否则跟 RawURL 编码没区别，测不到兜底）。注意 ASCII
// JSON 里 6 位组几乎凑不出 62/63，ps 里放一个 ~（0x7E）供出连续
// 的 1，再换长度调对齐；padded 为真保留末尾 =，为假去掉。
func stdVmessLink1494(t *testing.T, padded bool) string {
	t.Helper()
	for i := 0; i < 50; i++ {
		ps := "VMess~" + strings.Repeat("z", i)
		j := `{"v":"2","ps":"` + ps + `","add":"203.0.113.12","port":"443","id":"550e8400-e29b-41d4-a716-446655440000","aid":"0","net":"ws","type":"none","host":"","path":"","tls":""}`
		enc := base64.StdEncoding.EncodeToString([]byte(j))
		if !strings.ContainsAny(enc, "+/") {
			continue
		}
		if !padded {
			enc = strings.TrimRight(enc, "=")
		}
		return "vmess://" + enc
	}
	t.Fatal("50 次都没造出含 + 或 / 的标准 base64 VMess 链接")
	return ""
}

// TestDecodeVmessLinkStd1494 decodeVmessLink 的两条路都通：
// ①标准 base64（含 + /，带 padding）；②标准 base64 去 padding；
// ③旧的 RawURL 无 padding（回归）；④非法 base64 仍报错；
// ⑤带 #名字 后缀的标准 base64 也能解。
func TestDecodeVmessLinkStd1494(t *testing.T) {
	padded := stdVmessLink1494(t, true)
	m, err := decodeVmessLink(padded)
	if err != nil {
		t.Fatalf("带 padding 的标准 base64 VMess 应解开，实际报错：%v", err)
	}
	if m["add"] != "203.0.113.12" || m["port"] != "443" || !strings.HasPrefix(m["ps"], "VMess") {
		t.Fatalf("解出的字段不对：%v", m)
	}
	unpadded := stdVmessLink1494(t, false)
	if _, err := decodeVmessLink(unpadded); err != nil {
		t.Fatalf("去 padding 的标准 base64 VMess 应解开，实际报错：%v", err)
	}
	// 带 #名字 后缀：截断逻辑不动，仍能解。
	if _, err := decodeVmessLink(unpadded + "#MyNode"); err != nil {
		t.Fatalf("带 #名字 的标准 base64 VMess 应解开，实际报错：%v", err)
	}
	// 旧路回归：RawURL 无 padding。
	rawURL := "vmess://" + base64.RawURLEncoding.EncodeToString([]byte(`{"v":"2","ps":"RawVMess","add":"203.0.113.13","port":"443","id":"550e8400-e29b-41d4-a716-446655440001","aid":"0","net":"tcp","type":"none","host":"","path":"","tls":""}`))
	if m, err := decodeVmessLink(rawURL); err != nil || m["add"] != "203.0.113.13" {
		t.Fatalf("RawURL VMess 应照旧解开，实际：%v / %v", m, err)
	}
	// 非法 base64 仍报错，不放过。
	if _, err := decodeVmessLink("vmess://!!!not-base64!!!"); err == nil {
		t.Fatal("非法 base64 的 VMess 应报错")
	}
}

// TestClashProxyStdVmess1494 端到端：一条标准 base64 VMess 链接
// 必须渲染进 Clash YAML（1.4.93 的真 bug：82 条进、68 条出）；
// 再加一条 vless，确认两者都在，不互相挤掉。
func TestClashProxyStdVmess1494(t *testing.T) {
	std := stdVmessLink1494(t, true)
	out := renderClashYAML([]subLink{
		{Name: "VLESS-1", Link: "vless://550e8400-e29b-41d4-a716-446655440000@203.0.113.10:443?encryption=none"},
		{Name: "StdVMess-1", Link: std},
	}, "standard")
	for _, want := range []string{
		"- name: \"VLESS-1\"", "- name: \"StdVMess-1\"", "type: vmess",
		"server: \"203.0.113.12\"", "port: 443",
		"uuid: \"550e8400-e29b-41d4-a716-446655440000\"",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("标准 base64 VMess 应渲染进 Clash YAML，缺 %q，实际：\n%s", want, out)
		}
	}
	// 去 padding 的标准 base64 同样进 YAML。
	out2 := renderClashYAML([]subLink{{Name: "StdVMess-2", Link: stdVmessLink1494(t, false)}}, "standard")
	if !strings.Contains(out2, "- name: \"StdVMess-2\"") {
		t.Fatalf("去 padding 的标准 base64 VMess 应渲染进 Clash YAML，实际：\n%s", out2)
	}
}

// TestParseNodeLinkStdVmess1494 parseNodeLink 的 vmess 分支：
// 标准 base64（含 + /，带 padding）应解析成功，host/port/名字都对；
// RawURL 照旧能解；非法 base64 仍报错。
func TestParseNodeLinkStdVmess1494(t *testing.T) {
	std := stdVmessLink1494(t, true)
	pl, err := parseNodeLink(std)
	if err != nil {
		t.Fatalf("parseNodeLink 解析标准 base64 VMess 应成功，实际报错：%v", err)
	}
	if pl.Host != "203.0.113.12" || pl.Port != 443 || !strings.HasPrefix(pl.Name, "VMess") {
		t.Fatalf("parseNodeLink 解析出的字段不对：host=%q port=%d name=%q", pl.Host, pl.Port, pl.Name)
	}
	// 去 padding 的标准 base64 同样能解。
	if _, err := parseNodeLink(stdVmessLink1494(t, false)); err != nil {
		t.Fatalf("parseNodeLink 解析去 padding 的标准 base64 VMess 应成功，实际报错：%v", err)
	}
	// 旧路回归：RawURL 无 padding。
	rawURL := "vmess://" + base64.RawURLEncoding.EncodeToString([]byte(`{"v":"2","ps":"RawVMess","add":"203.0.113.13","port":"443","id":"550e8400-e29b-41d4-a716-446655440001","aid":"0","net":"tcp","type":"none","host":"","path":"","tls":""}`))
	if pl, err := parseNodeLink(rawURL); err != nil || pl.Host != "203.0.113.13" {
		t.Fatalf("parseNodeLink 解析 RawURL VMess 应照旧成功，实际：%v / %+v", err, pl)
	}
	// 非法 base64 仍报错。
	if _, err := parseNodeLink("vmess://!!!not-base64!!!"); err == nil {
		t.Fatal("parseNodeLink 解析非法 base64 的 VMess 应报错")
	}
}

// TestScServeDisposition1494 /sc/ 拉取带 Content-Disposition 文件名
// （1.4.94；与 /sub/ 同一个 helper，格式是 Clash YAML）：默认配置
// 回落面板名（非 ASCII 走 filename* + 通用名兜底）；填了订阅文件
// 名称设置就用设置的 ASCII 名；410 过期那条路不发这个头。
func TestScServeDisposition1494(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	tok := scSeed1493(t, s, scTestLinks1493(t), tomorrow)
	mux := scMux1485(s)
	code, h, _ := scServeFull1493(t, mux, tok)
	if code != 200 {
		t.Fatalf("公开拉取应回 200，实际 %d", code)
	}
	// 默认：订阅文件名称没填，回落面板名“哲学系面板”（非 ASCII）。
	want := s.subContentDisposition("clash")
	if got := h.Get("Content-Disposition"); got != want {
		t.Fatalf("Content-Disposition 应与 /sub/ 同款 helper 一致，实际 %q，期望 %q", got, want)
	}
	if !strings.Contains(want, `filename="subscription.yaml"`) || !strings.Contains(want, "filename*=UTF-8''") || !strings.Contains(want, ".yaml") {
		t.Fatalf("默认文件名应是面板名（filename*）＋通用名兜底，实际 %q", want)
	}
	// 填了订阅文件名称：直接用 ASCII 名。
	s.cfg.SubFileName = "test-sub"
	if code, h, _ := scServeFull1493(t, mux, tok); code != 200 {
		t.Fatalf("填名后公开拉取应回 200，实际 %d", code)
	} else if got := h.Get("Content-Disposition"); got != `attachment; filename="test-sub.yaml"` {
		t.Fatalf("填名后 Content-Disposition 应是 test-sub.yaml，实际 %q", got)
	}
	// 410 过期：不发这个头。
	s2 := newTestServer1349(t, t.TempDir())
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	tok2 := scSeed1493(t, s2, scTestLinks1493(t), yesterday)
	code2, h2, _ := scServeFull1493(t, scMux1485(s2), tok2)
	if code2 != 410 {
		t.Fatalf("过期拉取应回 410，实际 %d", code2)
	}
	if got := h2.Get("Content-Disposition"); got != "" {
		t.Fatalf("410 过期不应发 Content-Disposition，实际 %q", got)
	}
}

// ---------- OSS 同步自动清理旧版（只留最新 2 版） ----------

// fakeOSSBucket1494 带状态的假 OSS 桶：PUT 进 store、DELETE 出 store
// 并记下来、GET list-type=2 按前缀回 ListBucketResult XML；HEAD 回
// headCode。store 是同步前桶里已有的对象。
type fakeOSSBucket1494 struct {
	mu       sync.Mutex
	keys     map[string]bool
	deletes  []string
	headCode int
}

func (f *fakeOSSBucket1494) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := strings.TrimPrefix(r.URL.Path, "/zhexuexi-update/")
	if r.Method == http.MethodHead {
		w.WriteHeader(f.headCode)
		return
	}
	if r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2" {
		prefix := r.URL.Query().Get("prefix")
		w.Header().Set("Content-Type", "application/xml")
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><IsTruncated>false</IsTruncated>`)
		for k := range f.keys {
			if strings.HasPrefix(k, prefix) {
				fmt.Fprintf(&b, `<Contents><Key>%s</Key><LastModified>2026-12-09T00:00:00.000Z</LastModified><Size>1</Size></Contents>`, k)
			}
		}
		b.WriteString(`</ListBucketResult>`)
		fmt.Fprint(w, b.String())
		return
	}
	if r.Method == http.MethodPut {
		f.keys[key] = true
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method == http.MethodDelete {
		delete(f.keys, key)
		f.deletes = append(f.deletes, key)
		w.WriteHeader(http.StatusOK)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (f *fakeOSSBucket1494) has(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.keys[key]
}

// ossTestServer1494 配好 OSS 同步的测试面板（端点替身指向带状态的假桶）。
func ossTestServer1494(t *testing.T, src *httptest.Server, bucket *fakeOSSBucket1494) *Server {
	t.Helper()
	bsrv := httptest.NewServer(bucket)
	t.Cleanup(bsrv.Close)
	ossEndpointOverride = bsrv.URL
	t.Cleanup(func() { ossEndpointOverride = "" })
	s := newTestServer144(t)
	s.cfg.UpdateOSS = UpdateOSSConfig{
		Enabled: true, Region: "oss-cn-guangzhou", Bucket: "zhexuexi-update",
		AccessKey: "test-ak", SecretKey: "test-sk", SourceURL: src.URL,
	}
	return s
}

// fakeUpdateSource1494 假更新域名（真实文件名：APK 不带版本号、
// Windows zip 带版本号 0.1.59）。
func fakeUpdateSource1494(t *testing.T) *httptest.Server {
	t.Helper()
	var src *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/version.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"version":"0.1.59","download_url":%q,"android":{"download_url":%q},"windows":{"download_url":%q}}`,
			src.URL+"/app-arm64-v8a-release.apk",
			src.URL+"/app-arm64-v8a-release.apk",
			src.URL+"/zhexuexi-windows-0.1.59.zip")
	})
	mux.HandleFunc("/app-arm64-v8a-release.apk", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("FAKE-APK-0.1.59"))
	})
	mux.HandleFunc("/zhexuexi-windows-0.1.59.zip", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("FAKE-ZIP-0.1.59"))
	})
	src = httptest.NewServer(mux)
	t.Cleanup(src.Close)
	return src
}

// TestParseUpdateObjectVersion1494 版本化对象名只认 X.Y.Z 三段数字：
// 两段、latest、带 -beta、.sha256 sidecar、APK、version.json 都不认。
func TestParseUpdateObjectVersion1494(t *testing.T) {
	cases := []struct {
		key string
		ok  bool
		ver string
	}{
		{"zhexuexi-windows-0.1.59.zip", true, "0.1.59"},
		{"zhexuexi-windows-0.1.9.zip", true, "0.1.9"},
		{"zhexuexi-windows-0.1.10.zip", true, "0.1.10"},
		{"zhexuexi-windows-0.1.zip", false, ""},
		{"zhexuexi-windows-latest.zip", false, ""},
		{"zhexuexi-windows-0.1.59-beta.zip", false, ""},
		{"zhexuexi-windows-0.1.59.zip.sha256", false, ""},
		{"zhexuexi-windows-.zip", false, ""},
		{"zhexuexi-android-arm64-0.1.39.apk", false, ""},
		{"app-arm64-v8a-release.apk", false, ""},
		{"version.json", false, ""},
	}
	for _, c := range cases {
		nums, ok := parseUpdateObjectVersion("zhexuexi-windows-", ".zip", c.key)
		if ok != c.ok {
			t.Fatalf("%s 应认出=%v，实际 %v", c.key, c.ok, ok)
		}
		if c.ok && fmt.Sprintf("%d.%d.%d", nums[0], nums[1], nums[2]) != c.ver {
			t.Fatalf("%s 版本应为 %s，实际 %v", c.key, c.ver, nums)
		}
	}
	if got := compareVersionNums([]int{0, 1, 10}, []int{0, 1, 9}); got <= 0 {
		t.Fatalf("0.1.10 应比 0.1.9 新，实际比较结果 %d", got)
	}
	if got := compareVersionNums([]int{0, 1, 9}, []int{0, 1, 9}); got != 0 {
		t.Fatalf("相同版本比较结果应为 0，实际 %d", got)
	}
}

// TestPruneOldUpdateObjects1494 直接测清理：桶里 0.1.8／0.1.9／0.1.10／
// 0.1.11 四个 zip，只留最新 2 个（0.1.11、0.1.10）；删的是 0.1.9 与
// 0.1.8——字典序会把 0.1.9 排在 0.1.10 前面，semver 数值比才不会删错。
// 不匹配家族的对象（APK、version.json、latest、两段版本号）一律留下来。
func TestPruneOldUpdateObjects1494(t *testing.T) {
	bucket := &fakeOSSBucket1494{headCode: http.StatusOK, keys: map[string]bool{
		"zhexuexi-windows-0.1.8.zip":  true,
		"zhexuexi-windows-0.1.9.zip":  true,
		"zhexuexi-windows-0.1.10.zip": true,
		"zhexuexi-windows-0.1.11.zip": true,
		"app-arm64-v8a-release.apk":   true,
		"version.json":                true,
		"zhexuexi-windows-latest.zip": true,
		"zhexuexi-windows-0.1.zip":    true,
	}}
	bsrv := httptest.NewServer(bucket)
	defer bsrv.Close()
	ossEndpointOverride = bsrv.URL
	defer func() { ossEndpointOverride = "" }()
	client := newOSSClient(UpdateOSSConfig{Region: "oss-cn-guangzhou", Bucket: "zhexuexi-update", AccessKey: "test-ak", SecretKey: "test-sk"})
	deleted, err := pruneOldUpdateObjects(context.Background(), client)
	if err != nil {
		t.Fatalf("清理失败：%v", err)
	}
	wantDel := []string{"zhexuexi-windows-0.1.9.zip", "zhexuexi-windows-0.1.8.zip"}
	if len(deleted) != len(wantDel) {
		t.Fatalf("应删 %v，实际删了 %v", wantDel, deleted)
	}
	for i, w := range wantDel {
		if deleted[i] != w {
			t.Fatalf("删的[%d]应为 %s，实际 %s", i, w, deleted[i])
		}
	}
	for _, keep := range []string{"zhexuexi-windows-0.1.11.zip", "zhexuexi-windows-0.1.10.zip", "app-arm64-v8a-release.apk", "version.json", "zhexuexi-windows-latest.zip", "zhexuexi-windows-0.1.zip"} {
		if !bucket.has(keep) {
			t.Fatalf("%s 应留下来，实际没了", keep)
		}
	}
	if len(bucket.deletes) != 2 {
		t.Fatalf("假桶应收到 2 次 DELETE，实际 %d 次：%v", len(bucket.deletes), bucket.deletes)
	}
}

// TestSyncUpdateToOSSPrunesOldVersions1494 端到端：同步 0.1.59（传
// version.json＋APK＋0.1.59 zip）后，桶里旧 zip 只留 0.1.58 与新传的
// 0.1.59，0.1.57 与 0.1.56 被删；APK、version.json、带版本号的旧 APK
// 名、.sha256 sidecar、两段版本号 zip 都不受影响。
func TestSyncUpdateToOSSPrunesOldVersions1494(t *testing.T) {
	src := fakeUpdateSource1494(t)
	bucket := &fakeOSSBucket1494{headCode: http.StatusOK, keys: map[string]bool{
		"zhexuexi-windows-0.1.56.zip":        true,
		"zhexuexi-windows-0.1.57.zip":        true,
		"zhexuexi-windows-0.1.58.zip":        true,
		"app-arm64-v8a-release.apk":          true,
		"version.json":                       true,
		"zhexuexi-android-arm64-0.1.39.apk":  true,
		"zhexuexi-windows-0.1.58.zip.sha256": true,
		"zhexuexi-windows-0.1.zip":           true,
	}}
	s := ossTestServer1494(t, src, bucket)
	res, err := s.syncUpdateToOSS(context.Background())
	if err != nil {
		t.Fatalf("同步失败：%v", err)
	}
	if res.pruneErr != nil {
		t.Fatalf("清理不应报错：%v", res.pruneErr)
	}
	wantSynced := []string{"version.json", "app-arm64-v8a-release.apk", "zhexuexi-windows-0.1.59.zip"}
	if len(res.synced) != len(wantSynced) {
		t.Fatalf("同步文件名应为 %v，实际 %v", wantSynced, res.synced)
	}
	for i, w := range wantSynced {
		if res.synced[i] != w {
			t.Fatalf("同步文件名[%d]应为 %s，实际 %s", i, w, res.synced[i])
		}
	}
	wantPruned := []string{"zhexuexi-windows-0.1.57.zip", "zhexuexi-windows-0.1.56.zip"}
	if len(res.pruned) != len(wantPruned) {
		t.Fatalf("应清理 %v，实际清理了 %v", wantPruned, res.pruned)
	}
	for i, w := range wantPruned {
		if res.pruned[i] != w {
			t.Fatalf("清理[%d]应为 %s，实际 %s", i, w, res.pruned[i])
		}
	}
	for _, keep := range []string{"zhexuexi-windows-0.1.59.zip", "zhexuexi-windows-0.1.58.zip", "app-arm64-v8a-release.apk", "version.json", "zhexuexi-android-arm64-0.1.39.apk", "zhexuexi-windows-0.1.58.zip.sha256", "zhexuexi-windows-0.1.zip"} {
		if !bucket.has(keep) {
			t.Fatalf("%s 同步后应还在桶里，实际没了", keep)
		}
	}
}
