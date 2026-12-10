package main

// ---------- v1.4.73：客户端更新同步到阿里云 OSS ----------

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

// TestVersion1473 版本号与 VERSION 文件都是 1.4.73（1.4.74 起断言同步到
// 1.4.74；CHANGELOG 的 v1.4.73 一节仍由 TestChangelog1473 覆盖）。
func TestVersion1473(t *testing.T) {
	if Version != "1.4.102" {
		t.Fatalf("Version 应为 1.4.102，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.102" {
		t.Fatalf("VERSION 文件应为 1.4.102，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1473 CHANGELOG 有 v1.4.73 一节（置顶，在 v1.4.72 之上），
// 写明 OSS 同步、更新文件搬离面板机、443 托管代码全删、签名信封约束与
// config_version 3、真实桶未验。
func TestChangelog1473(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.73") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.73 一节")
	}
	if strings.Index(s, "### v1.4.73") > strings.Index(s, "### v1.4.72") {
		t.Fatal("CHANGELOG.md 里 v1.4.73 一节应在 v1.4.72 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.73"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"OSS", "同步", "更新域名", "不建桶", "签名", "config_version 3", "443", "未验"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.73 一节应提到：%s", want)
		}
	}
}

// TestTutorialVersion1473 仓库教程的版本现状句是 1.4.73（1.4.74 起同步到 1.4.74）。
func TestTutorialVersion1473(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.102** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.102")
	}
}

// TestVersionAssertions1473 旧版写死版本断言已同步到 1.4.73：
// panel/*_test.go 里不应再有旧版号的写死版本比较（Version !=／==），
// 也不应再有旧版号的教程版本现状句断言。
// 旧版号字面量拆开写，免得本文件自己含旧版号；报错信息里的旧版号
// （历史注释／旧测试的失败文案）不算没同步，只查断言本身。
func TestVersionAssertions1473(t *testing.T) {
	old := "1.4." + "72"
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读 panel 目录失败：%v", err)
	}
	n := 0
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(e.Name())
		if err != nil {
			t.Fatalf("读 %s 失败：%v", e.Name(), err)
		}
		n++
		for _, ln := range strings.Split(string(b), "\n") {
			if (strings.Contains(ln, "\""+old+"\"") || strings.Contains(ln, "'"+old+"'")) && (strings.Contains(ln, "!=") || strings.Contains(ln, "==")) {
				t.Fatalf("%s 里还有旧版号 %s 的写死版本比较，没同步到 1.4.73：%s", e.Name(), old, strings.TrimSpace(ln))
			}
			if strings.Contains(ln, "面板版本现状以 **"+old+"** 为准") {
				t.Fatalf("%s 里还有旧版号 %s 的教程版本断言，没同步到 1.4.73：%s", e.Name(), old, strings.TrimSpace(ln))
			}
		}
	}
	if n == 0 {
		t.Fatal("panel 目录下应有 *_test.go")
	}
}

// ---------- OSS 同步（假更新源＋假桶） ----------

// ossRequest1473 假桶收到的一次请求。
type ossRequest1473 struct {
	method      string
	path        string
	cacheCtl    string
	acl         string
	contentType string
	body        []byte
}

// fakeOSSBucket1473 假 OSS 桶：只记请求、不验签名（SigV4 由客户端算，
// 假桶不校验）。headCode 是 HEAD 探桶时回的状态码（200=桶存在，
// 404=桶不存在）。
type fakeOSSBucket1473 struct {
	mu       sync.Mutex
	requests []ossRequest1473
	headCode int
}

func (f *fakeOSSBucket1473) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.requests = append(f.requests, ossRequest1473{
		method: r.Method, path: r.URL.Path,
		cacheCtl: r.Header.Get("Cache-Control"), acl: r.Header.Get("x-amz-acl"),
		contentType: r.Header.Get("Content-Type"), body: body,
	})
	f.mu.Unlock()
	if r.Method == http.MethodHead {
		w.WriteHeader(f.headCode)
		return
	}
	if r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2" {
		// 列桶：空桶（清理旧版时列不到任何对象）。
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><IsTruncated>false</IsTruncated></ListBucketResult>`)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (f *fakeOSSBucket1473) puts() []ossRequest1473 {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []ossRequest1473
	for _, r := range f.requests {
		if r.method == http.MethodPut {
			out = append(out, r)
		}
	}
	return out
}

// fakeUpdateSource1473 假更新域名：/version.json＋两个安装包，
// 下载地址都指回自己（与来源同域名，http 仅限回环测试）。
func fakeUpdateSource1473(t *testing.T) *httptest.Server {
	t.Helper()
	var src *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/version.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"version":"0.1.39","download_url":%q,"android":{"download_url":%q},"windows":{"download_url":%q}}`,
			src.URL+"/zhexuexi-android-arm64-0.1.39.apk",
			src.URL+"/zhexuexi-android-arm64-0.1.39.apk",
			src.URL+"/zhexuexi-windows-0.1.39.zip")
	})
	mux.HandleFunc("/zhexuexi-android-arm64-0.1.39.apk", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("FAKE-APK-0.1.39"))
	})
	mux.HandleFunc("/zhexuexi-windows-0.1.39.zip", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("FAKE-ZIP-0.1.39"))
	})
	src = httptest.NewServer(mux)
	t.Cleanup(src.Close)
	return src
}

// ossTestServer1473 配好 OSS 同步的测试面板（端点替身指向假桶）。
func ossTestServer1473(t *testing.T, src *httptest.Server, bucket *fakeOSSBucket1473) *Server {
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

// TestSyncUpdateToOSS1473 成功路径：假更新源拉 manifest、下载两个安装包、
// 推到假桶；version.json 在首位、设 no-cache、公开读；安装包按后缀给
// Content-Type、公开读。
func TestSyncUpdateToOSS1473(t *testing.T) {
	src := fakeUpdateSource1473(t)
	bucket := &fakeOSSBucket1473{headCode: http.StatusOK}
	s := ossTestServer1473(t, src, bucket)
	res, err := s.syncUpdateToOSS(context.Background())
	if err != nil {
		t.Fatalf("同步失败：%v", err)
	}
	names := res.synced
	if res.pruneErr != nil {
		t.Fatalf("空桶同步后清理不应报错：%v", res.pruneErr)
	}
	if len(res.pruned) != 0 {
		t.Fatalf("空桶同步后不应删任何旧版，实际删了 %v", res.pruned)
	}
	want := []string{"version.json", "zhexuexi-android-arm64-0.1.39.apk", "zhexuexi-windows-0.1.39.zip"}
	if len(names) != len(want) {
		t.Fatalf("同步文件名应为 %v，实际 %v", want, names)
	}
	for i, w := range want {
		if names[i] != w {
			t.Fatalf("同步文件名[%d]应为 %s，实际 %s", i, w, names[i])
		}
	}
	puts := bucket.puts()
	if len(puts) != 3 {
		t.Fatalf("假桶应收到 3 次 PUT，实际 %d 次", len(puts))
	}
	if puts[0].path != "/zhexuexi-update/version.json" || puts[0].cacheCtl != "no-cache" || puts[0].acl != "public-read" {
		t.Fatalf("version.json 的 PUT 应是 no-cache＋public-read：%+v", puts[0])
	}
	if !strings.Contains(string(puts[0].body), `"version":"0.1.39"`) {
		t.Fatalf("version.json 传的应是 manifest 原文：%s", puts[0].body)
	}
	if puts[1].path != "/zhexuexi-update/zhexuexi-android-arm64-0.1.39.apk" || puts[1].contentType != "application/vnd.android.package-archive" || puts[1].acl != "public-read" || string(puts[1].body) != "FAKE-APK-0.1.39" {
		t.Fatalf("APK 的 PUT 不对：%+v", puts[1])
	}
	if puts[2].path != "/zhexuexi-update/zhexuexi-windows-0.1.39.zip" || puts[2].contentType != "application/zip" || puts[2].acl != "public-read" || string(puts[2].body) != "FAKE-ZIP-0.1.39" {
		t.Fatalf("ZIP 的 PUT 不对：%+v", puts[2])
	}
}

// TestSyncUpdateToOSSBucketMissing1473 桶不存在（HEAD 404）：直白报错，
// 说清面板不建桶。
func TestSyncUpdateToOSSBucketMissing1473(t *testing.T) {
	src := fakeUpdateSource1473(t)
	bucket := &fakeOSSBucket1473{headCode: http.StatusNotFound}
	s := ossTestServer1473(t, src, bucket)
	s.cfg.UpdateOSS.Bucket = "no-such-bucket"
	_, err := s.syncUpdateToOSS(context.Background())
	if err == nil {
		t.Fatal("桶不存在时应报错")
	}
	if !strings.Contains(err.Error(), "不存在") || !strings.Contains(err.Error(), "面板不建桶") {
		t.Fatalf("桶不存在时应直白说“不存在、面板不建桶”，实际：%v", err)
	}
}

// TestSyncUpdateToOSSNotConfigured1473 未配置（未开启）：同步函数与
// 同步接口都 400 明说，不报错、不影响其他功能。
func TestSyncUpdateToOSSNotConfigured1473(t *testing.T) {
	s := newTestServer144(t)
	if _, err := s.syncUpdateToOSS(context.Background()); err == nil || !strings.Contains(err.Error(), "还没开启") {
		t.Fatalf("未开启时同步应报“还没开启”，实际：%v", err)
	}
	h := s.routes()
	cookie := loginCookie144(t, h)
	code, body := postJSON144(t, h, cookie, "/api/v1/settings/update-oss/sync", `{}`)
	if code != 400 {
		t.Fatalf("未开启时同步接口应 400，实际 %d：%v", code, body)
	}
	if !strings.Contains(fmt.Sprint(body["error"]), "还没开启") {
		t.Fatalf("未开启时同步接口应明说“还没开启”，实际：%v", body)
	}
}

// TestCheckUpdateDownloadURLCrossDomain1473 下载地址跨域／非 https 时拒收，
// 免得面板被当成任意下载器。
func TestCheckUpdateDownloadURLCrossDomain1473(t *testing.T) {
	if _, err := checkUpdateDownloadURL("https://update.jiankong.cf", "https://evil.example.com/x.apk"); err == nil || !strings.Contains(err.Error(), "不是同一域名") {
		t.Fatalf("跨域下载地址应拒收，实际：%v", err)
	}
	if _, err := checkUpdateDownloadURL("https://update.jiankong.cf", "http://update.jiankong.cf/x.apk"); err == nil || !strings.Contains(err.Error(), "须是 https") {
		t.Fatalf("非 https 下载地址应拒收，实际：%v", err)
	}
	if _, err := checkUpdateDownloadURL("https://update.jiankong.cf", "https://update.jiankong.cf/x.txt"); err == nil || !strings.Contains(err.Error(), "不是安装包") {
		t.Fatalf("非安装包后缀应拒收，实际：%v", err)
	}
}

// TestUpdateOSSSetSecretNotReturned1473 SecretKey 不进接口与备份：
// 保存接口的响应、settings 接口的 update_oss、备份导出里都不出现密钥值；
// settings 只回 has_secret；备份导出只有非敏感字段。
func TestUpdateOSSSetSecretNotReturned1473(t *testing.T) {
	s := newTestServer144(t)
	h := s.routes()
	cookie := loginCookie144(t, h)
	code, body := postJSON144(t, h, cookie, "/api/v1/settings/update-oss",
		`{"enabled":true,"region":"oss-cn-guangzhou","bucket":"zhexuexi-update","access_key":"AKIDTEST","secret_key":"SECRET-VALUE-123","source_url":""}`)
	if code != 200 {
		t.Fatalf("保存 OSS 设置应 200，实际 %d：%v", code, body)
	}
	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), "SECRET-VALUE-123") {
		t.Fatalf("保存接口返回了 SecretKey：%s", raw)
	}
	if s.cfg.UpdateOSS.SecretKey != "SECRET-VALUE-123" {
		t.Fatal("SecretKey 应已存进配置")
	}
	code, settings := getSettings1466(t, h, cookie)
	if code != 200 {
		t.Fatalf("settings 应 200，实际 %d", code)
	}
	uo, ok := settings["update_oss"].(map[string]any)
	if !ok {
		t.Fatalf("settings 里应有 update_oss：%v", settings)
	}
	if _, bad := uo["secret_key"]; bad {
		t.Fatal("settings 的 update_oss 里不应有 secret_key")
	}
	if uo["has_secret"] != true {
		t.Fatalf("settings 的 update_oss 应回 has_secret=true：%v", uo)
	}
	if uo["base_url"] != "https://zhexuexi-update.oss-cn-guangzhou.aliyuncs.com" {
		t.Fatalf("桶地址应为 https://zhexuexi-update.oss-cn-guangzhou.aliyuncs.com，实际：%v", uo["base_url"])
	}
	exp := s.exportData()
	raw, _ = json.Marshal(exp)
	if strings.Contains(string(raw), "SECRET-VALUE-123") {
		t.Fatal("备份导出里出现了 SecretKey")
	}
	pc, ok := exp["panel_config"].(map[string]any)
	if !ok {
		t.Fatalf("备份导出里应有 panel_config：%v", exp["panel_config"])
	}
	uoExp, ok := pc["update_oss"].(map[string]any)
	if !ok {
		t.Fatalf("备份导出的 panel_config 里应有 update_oss：%v", pc["update_oss"])
	}
	for _, k := range []string{"enabled", "region", "bucket", "access_key", "source_url"} {
		if _, ok := uoExp[k]; !ok {
			t.Fatalf("备份导出的 update_oss 应保留非敏感字段 %s：%v", k, uoExp)
		}
	}
	if _, bad := uoExp["secret_key"]; bad {
		t.Fatal("备份导出的 update_oss 里不应有 secret_key")
	}
}

// TestValidOSSRegionBucket1473 地域与桶名校验：表内地域过、表外不过；
// 桶名 3–63 字符、小写／数字／短横线、首尾须是字母或数字。
func TestValidOSSRegionBucket1473(t *testing.T) {
	if !validOSSRegion("oss-cn-guangzhou") {
		t.Fatal("oss-cn-guangzhou 应是合法地域")
	}
	if validOSSRegion("oss-cn-foo") {
		t.Fatal("oss-cn-foo 不应是合法地域")
	}
	// 1.4.94：地域表补全到官方公共云 30 个（大陆 13＋香港＋亚太其他 8＋
	// 欧洲美洲 7＋中东 1）。
	if len(ossRegions()) != 30 {
		t.Fatalf("地域表应是 30 个，实际 %d", len(ossRegions()))
	}
	for _, id := range []string{"oss-cn-hongkong", "oss-ap-southeast-1", "oss-us-east-1", "oss-me-east-1", "oss-cn-wuhan-lr"} {
		if !validOSSRegion(id) {
			t.Fatalf("%s 应是合法地域", id)
		}
	}
	// 旧 ID 已不在官方现表里：武汉 oss-cn-wuhan 改为 oss-cn-wuhan-lr，
	// 南京 oss-cn-nanjing 直接移除。
	for _, id := range []string{"oss-cn-wuhan", "oss-cn-nanjing"} {
		if validOSSRegion(id) {
			t.Fatalf("%s 不应再是合法地域", id)
		}
	}
	if !validOSSBucket("zhexuexi-update") {
		t.Fatal("zhexuexi-update 应是合法桶名")
	}
	for _, bad := range []string{"ab", "Bad_Bucket", "-abc", "abc-", "a b", "UPPER"} {
		if validOSSBucket(bad) {
			t.Fatalf("桶名 %q 应不合法", bad)
		}
	}
}

// TestUpdateManifestDownloadURLs1473 version.json 的下载地址去重：
// android 优先取 android 节，缺了才回落顶层；windows 另外一条。
func TestUpdateManifestDownloadURLs1473(t *testing.T) {
	var m updateManifest
	m.Version = "0.1.39"
	m.DownloadURL = "https://update.jiankong.cf/a.apk"
	m.Android.DownloadURL = "https://update.jiankong.cf/a.apk"
	m.Windows.DownloadURL = "https://update.jiankong.cf/w.zip"
	urls := m.downloadURLs()
	if len(urls) != 2 || urls[0] != "https://update.jiankong.cf/a.apk" || urls[1] != "https://update.jiankong.cf/w.zip" {
		t.Fatalf("下载地址应去重为 [a.apk w.zip]，实际 %v", urls)
	}
	m.Android.DownloadURL = ""
	urls = m.downloadURLs()
	if len(urls) != 2 || urls[0] != "https://update.jiankong.cf/a.apk" {
		t.Fatalf("android 节缺失时应回落顶层 download_url，实际 %v", urls)
	}
}
