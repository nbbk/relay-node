package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// ---------- 1.4.54：检查更新要点两次的根因回归 ----------
//
// 根因（2026-11-29 实测）：fetchLatestVersion 里自以为能破缓存的 ?t= 秒级
// 时间戳，被 raw.githubusercontent.com 的 Fastly 边缘缓存完全忽略——不同
// t 值命中同一份缓存副本（max-age=300）。推版后 300 秒内第一次检查拿到旧版，
// 第二次只有跨过过期点才拿到新版。修法：先取 main 的 commit SHA，再用 SHA
// 钉死的 raw 地址拉 VERSION（内容不可变，缓存无害）；另：latestVersionFresh
// 只在取到的值比缓存新时才写缓存，不让一次旧值“投毒”再锁 1 小时。
//
// 下面 mock 的语义就是 CDN 的真实语义：分支地址恒返旧版（与查询串无关），
// ref API 与 SHA 钉死的地址给真值。修前（分支 URL + ?t=）第一个测试必挂。

func shaForVersion1453(v string) string {
	switch v {
	case "1.1.3":
		return "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	case "1.1.4":
		return "cccccccccccccccccccccccccccccccccccccccc"
	default:
		return "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	}
}

// newMockVersionCDN1453：ref 按 *remote 给 SHA；SHA 钉死的 VERSION 地址按
// SHA 给版本；分支地址（/main/panel/VERSION）恒返 staleBranch（CDN 旧条目）。
func newMockVersionCDN1453(t *testing.T, remote *string, staleBranch string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/git/ref/heads/main" {
			_, _ = w.Write([]byte(`{"object":{"sha":"` + shaForVersion1453(*remote) + `"}}`))
			return
		}
		if r.URL.Path == "/"+shaForVersion1453(*remote)+"/panel/VERSION" {
			_, _ = w.Write([]byte(*remote + "\n"))
			return
		}
		_, _ = w.Write([]byte(staleBranch + "\n"))
	}))
}

func useMockVersionCDN1453(t *testing.T, srv *httptest.Server) {
	t.Helper()
	oldURL := latestVersionURL
	latestVersionURL = srv.URL + "/main/panel/VERSION"
	t.Cleanup(func() { latestVersionURL = oldURL })
	oldRefURL := latestVersionRefURL
	latestVersionRefURL = srv.URL + "/git/ref/heads/main"
	t.Cleanup(func() { latestVersionRefURL = oldRefURL })
	latestVersionCache.set("")
	t.Cleanup(func() { latestVersionCache.set("") })
}

func checkUpdate1453(t *testing.T, h http.Handler, cookie string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/v1/update/check", nil)
	req.Header.Set("Cookie", cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body
}

func TestUpdateCheckCDNStale1453(t *testing.T) {
	// 推新版后、CDN 旧条目未过期时，第一次手动检查就必须拿到新版。
	remote := "1.1.2"
	srv := newMockVersionCDN1453(t, &remote, "1.1.2")
	defer srv.Close()
	useMockVersionCDN1453(t, srv)
	oldVersion := Version
	Version = "1.1.2"
	defer func() { Version = oldVersion }()

	s := newTestAddLandingServer(t, t.TempDir(), t.TempDir())
	h := s.routes()
	cookie := loginTestCookie(t, h)

	if code, body := checkUpdate1453(t, h, cookie); code != 200 || body["latest_version"] != "1.1.2" || body["update_available"] != false {
		t.Fatalf("同版本检查：code=%d body=%v want 200/1.1.2/false", code, body)
	}
	// 推 1.1.3：分支地址仍是 CDN 旧条目 1.1.2，但 ref 与 SHA 地址已是新版。
	// 第一次检查就必须返回 1.1.3（修前走分支 URL + ?t= 会返回 1.1.2）。
	remote = "1.1.3"
	if code, body := checkUpdate1453(t, h, cookie); code != 200 {
		t.Fatalf("推新版后第一次检查状态=%d want 200：%v", code, body)
	} else if body["latest_version"] != "1.1.3" || body["update_available"] != true {
		t.Fatalf("CDN 旧条目未过期时第一次检查应拿到 1.1.3 且报更新，实际：%v", body)
	}
	// 随后打开设置页（走 1 小时缓存）也应是新版，不再是旧值。
	req := httptest.NewRequest("GET", "/api/v1/settings", nil)
	req.Header.Set("Cookie", cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var settings map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &settings)
	if settings["latest_version"] != "1.1.3" {
		t.Fatalf("检查后设置页 latest_version 应为 1.1.3，实际：%v", settings["latest_version"])
	}
}

func TestLatestVersionFreshNoPoison1453(t *testing.T) {
	// 缓存里已有 1.1.3 时，即使某次取到的值是旧的 1.1.2，也不许把它写回
	// 缓存（否则旧值重新盖戳、再锁 1 小时）。
	remote := "1.1.2"
	srv := newMockVersionCDN1453(t, &remote, "1.1.2")
	defer srv.Close()
	useMockVersionCDN1453(t, srv)
	oldVersion := Version
	Version = "1.1.2"
	defer func() { Version = oldVersion }()

	s := newTestAddLandingServer(t, t.TempDir(), t.TempDir())
	h := s.routes()
	cookie := loginTestCookie(t, h)

	latestVersionCache.set("1.1.3")
	code, body := checkUpdate1453(t, h, cookie)
	if code != 200 {
		t.Fatalf("检查状态=%d want 200：%v", code, body)
	}
	if body["latest_version"] != "1.1.2" {
		t.Fatalf("ref 指向旧版时检查应如实返回 1.1.2，实际：%v", body)
	}
	if cached, ok := latestVersionCache.get(); !ok || cached != "1.1.3" {
		t.Fatalf("旧值不应覆盖缓存，缓存应仍为 1.1.3，实际：%q ok=%v", cached, ok)
	}
}

func TestFetchMainCommitSHA1453(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		body     string
		wantSHA  string
		wantFail bool
	}{
		{"正常 ref", 200, `{"object":{"sha":"0123456789abcdef0123456789abcdef01234567"}}`, "0123456789abcdef0123456789abcdef01234567", false},
		{"404", 404, ``, "", true},
		{"非 JSON", 200, `not json`, "", true},
		{"缺 sha", 200, `{"object":{}}`, "", true},
		{"短 sha", 200, `{"object":{"sha":"abc"}}`, "", true},
		{"非法字符", 200, `{"object":{"sha":"zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"}}`, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			}))
			defer srv.Close()
			oldRefURL := latestVersionRefURL
			latestVersionRefURL = srv.URL
			defer func() { latestVersionRefURL = oldRefURL }()
			sha, err := fetchMainCommitSHA()
			if c.wantFail {
				if err == nil {
					t.Fatalf("应失败，实际拿到 sha=%q", sha)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应失败：%v", err)
			}
			if sha != c.wantSHA {
				t.Fatalf("sha=%q want %q", sha, c.wantSHA)
			}
		})
	}
}

func TestVersion1453(t *testing.T) {
	if Version != "1.4.103" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.103" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

func TestSettingsDisplayVsCheckTiming1453(t *testing.T) {
	// 时间差模型（2026-11-29 23:17 的新线索：要点两次是间歇性的，取决于
	// 两个时间差，不是“每次都旧”）：
	//   差 A（上次取数 → 打开设置页）：<1 小时 → 显示上次取到的值（可能是推版
	//        前的旧版，这是 1 小时缓存的设计）；>1 小时或缓存为空 → 打开时现取。
	//   差 B（推版 → 第一次点检查）：修前走分支 URL + ?t=，CDN 300 秒窗口内
	//        返回旧版，跨过窗口才返回新版——所以 1.4.44/1.4.45/1.4.50（推完
	//        几分钟内就点检查）第一次旧、第二次新；而 1.4.52（推完 5 分钟以上
	//        才打开，缓存也已过期）第一次打开就直接显示新版。
	// 修后：检查不再走分支 URL，差 B 不再影响结果——推完立刻点第一次检查
	// 就必须拿到新版；差 A 的显示行为仍按 1 小时缓存的设计走。
	remote := "1.1.2"
	srv := newMockVersionCDN1453(t, &remote, "1.1.2")
	defer srv.Close()
	useMockVersionCDN1453(t, srv)
	oldVersion := Version
	Version = "1.1.2"
	defer func() { Version = oldVersion }()

	s := newTestAddLandingServer(t, t.TempDir(), t.TempDir())
	h := s.routes()
	cookie := loginTestCookie(t, h)
	getSettings := func() map[string]any {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/v1/settings", nil)
		req.Header.Set("Cookie", cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return body
	}

	// 1. 打开设置页：取到 1.1.2，缓存盖戳（此刻）。
	if got := getSettings()["latest_version"]; got != "1.1.2" {
		t.Fatalf("推版前打开设置页应显示 1.1.2，实际：%v", got)
	}
	// 2. 推 1.1.3，立刻再打开设置页（差 A < 1 小时）：按设计仍显示缓存的 1.1.2。
	remote = "1.1.3"
	if got := getSettings()["latest_version"]; got != "1.1.2" {
		t.Fatalf("差 A < 1 小时时打开设置页应仍显示缓存的 1.1.2，实际：%v", got)
	}
	// 3. 立刻点第一次检查（差 B ~ 0，CDN 分支地址仍是旧条目）：修后必须直接
	//    拿到 1.1.3，不再取决于推版与点击之间的时间差。
	if code, body := checkUpdate1453(t, h, cookie); code != 200 {
		t.Fatalf("推版后第一次检查状态=%d want 200：%v", code, body)
	} else if body["latest_version"] != "1.1.3" || body["update_available"] != true {
		t.Fatalf("推版后第一次检查应直接拿到 1.1.3 且报更新，实际：%v", body)
	}
	// 4. 检查完再打开设置页：缓存已被检查的新值刷新，显示 1.1.3。
	if got := getSettings()["latest_version"]; got != "1.1.3" {
		t.Fatalf("检查后打开设置页应显示 1.1.3，实际：%v", got)
	}
	// 5. 差 A > 1 小时（把缓存时间戳拨回 61 分钟前）：打开设置页应现取新版
	//    （1.4.52 那次第一次打开就直接显示新版，就是这条路）。
	latestVersionCache.set("1.1.2")
	latestVersionCache.at = time.Now().Add(-61 * time.Minute)
	if got := getSettings()["latest_version"]; got != "1.1.3" {
		t.Fatalf("缓存过期后打开设置页应现取 1.1.3，实际：%v", got)
	}
}

// ---------- 1.4.54：agent 一键升级（面板侧） ----------

func TestTargetAgentVersionSet1453(t *testing.T) {
	// mock GitHub Release：按版本给两个 .sha256（sha256sum 格式）。
	shaAMD := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	shaARM := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v0.1.14/node-backend-amd64.sha256":
			_, _ = w.Write([]byte(shaAMD + "  node-backend-amd64\n"))
		case "/v0.1.14/node-backend-arm64.sha256":
			_, _ = w.Write([]byte(shaARM + "  node-backend-arm64\n"))
		case "/v0.1.15/node-backend-amd64.sha256":
			_, _ = w.Write([]byte(shaAMD + "  node-backend-amd64\n"))
		case "/v0.1.15/node-backend-arm64.sha256":
			_, _ = w.Write([]byte(shaARM + "  node-backend-arm64\n"))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	oldBase := agentReleaseBaseURL
	agentReleaseBaseURL = srv.URL
	defer func() { agentReleaseBaseURL = oldBase }()

	s := newTestAddLandingServer(t, t.TempDir(), t.TempDir())
	h := s.routes()
	cookie := loginTestCookie(t, h)
	post := func(body string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/settings/target-agent-version", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m
	}

	// 格式不对的都 400，且不改配置。
	for _, bad := range []string{"abc", "1.2", "1.2.3.4", "0.1.14-rc1", "0.1.x"} {
		if code, _ := post(`{"version":"` + bad + `"}`); code != 400 {
			t.Fatalf("目标版本 %q 应 400，实际 %d", bad, code)
		}
	}
	if s.cfg.TargetAgentVersion != "" {
		t.Fatalf("格式不对时配置不应变，实际 %q", s.cfg.TargetAgentVersion)
	}
	// 有效版本：200，配置落盘（版本＋两个架构的 URL 与 SHA）。
	if code, body := post(`{"version":"0.1.14"}`); code != 200 {
		t.Fatalf("设置 0.1.14 应 200，实际 %d：%v", code, body)
	} else if body["target_agent_version"] != "0.1.14" {
		t.Fatalf("返回的 target_agent_version 不对：%v", body)
	}
	if s.cfg.TargetAgentVersion != "0.1.14" {
		t.Fatalf("配置里目标版本应为 0.1.14，实际 %q", s.cfg.TargetAgentVersion)
	}
	for arch, wantSHA := range map[string]string{"amd64": shaAMD, "arm64": shaARM} {
		a, ok := s.cfg.TargetAgentAssets[arch]
		if !ok {
			t.Fatalf("配置里缺 %s 的资产", arch)
		}
		if a.SHA256 != wantSHA {
			t.Fatalf("%s 的 SHA 应为 %q，实际 %q", arch, wantSHA, a.SHA256)
		}
		if wantURL := srv.URL + "/v0.1.14/node-backend-" + arch; a.URL != wantURL {
			t.Fatalf("%s 的 URL 应为 %q，实际 %q", arch, wantURL, a.URL)
		}
	}
	// v 前缀容错：存成不带 v 的 0.1.15。
	if code, _ := post(`{"version":"v0.1.15"}`); code != 200 {
		t.Fatalf("设置 v0.1.15 应 200，实际 %d", code)
	}
	if s.cfg.TargetAgentVersion != "0.1.15" {
		t.Fatalf("v 前缀应去掉存成 0.1.15，实际 %q", s.cfg.TargetAgentVersion)
	}
	// SHA 拉不到（mock 没给 0.1.16）→ 400，配置保持 0.1.15 不动。
	if code, _ := post(`{"version":"0.1.16"}`); code != 400 {
		t.Fatalf("SHA 拉不到时应 400，实际 %d", code)
	}
	if s.cfg.TargetAgentVersion != "0.1.15" {
		t.Fatalf("SHA 拉不到时配置不应变，实际 %q", s.cfg.TargetAgentVersion)
	}
	// 清除：空串 → 200，配置清空。
	if code, body := post(`{"version":""}`); code != 200 {
		t.Fatalf("清除目标版本应 200，实际 %d：%v", code, body)
	}
	if s.cfg.TargetAgentVersion != "" || len(s.cfg.TargetAgentAssets) != 0 {
		t.Fatalf("清除后配置应为空，实际 %q / %v", s.cfg.TargetAgentVersion, s.cfg.TargetAgentAssets)
	}
	// settings 回显里有 target_agent_version 字段。
	req := httptest.NewRequest("GET", "/api/v1/settings", nil)
	req.Header.Set("Cookie", cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var settings map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &settings)
	if _, ok := settings["target_agent_version"]; !ok {
		t.Fatalf("settings 回显里缺 target_agent_version 字段：%v", settings["target_agent_version"])
	}
}

func TestNodeConfigIncludesUpstreamAndUpgrade1453(t *testing.T) {
	// 回归：handleNodeBackendConfig 手拼响应体 1.4.54 之前漏发 upstream，
	// agent 的 doc.Upstream 恒为 nil，跟随节点模式的入站实际一直在走直连
	// （1.4.46 起的旧 bug）。本版同时补发 upstream 与 agent_upgrade。
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	id, tok := createNode1400(t, h, cookie, "新落地-01", "203.0.113.1")
	certPEM, _ := joinNode1400(t, h, id, tok)
	cert := parseCert1400(t, certPEM)
	// 配节点级上游。
	if code, body := authed1400(t, h, cookie, "PUT", "/api/v1/nodes/1/upstream", `{"upstream_host":"203.0.113.9","upstream_port":1080,"upstream_username":"u","upstream_password":"p"}`); code != 200 {
		t.Fatalf("配上游应 200，实际 %d：%s", code, body)
	}
	// 设目标版本（直接写配置，隔离 endpoint 测试）。
	s.cfg.TargetAgentVersion = "0.1.14"
	s.cfg.TargetAgentAssets = map[string]TargetAgentAsset{
		"amd64": {URL: "https://example.com/node-backend-amd64", SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		"arm64": {URL: "https://example.com/node-backend-arm64", SHA256: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
	}
	pull := func() map[string]any {
		t.Helper()
		req := configReq1400(cert)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("拉配置应 200，实际 %d：%s", rec.Code, rec.Body.String())
		}
		var m map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("拉配置响应不是 JSON：%v", err)
		}
		return m
	}
	m := pull()
	up, _ := m["upstream"].(map[string]any)
	if up == nil {
		t.Fatalf("响应体里缺 upstream（旧 bug 重现）：%v", m)
	}
	if up["host"] != "203.0.113.9" || up["port"] != float64(1080) || up["username"] != "u" || up["password"] != "p" {
		t.Fatalf("upstream 内容不对：%v", up)
	}
	ag, _ := m["agent_upgrade"].(map[string]any)
	if ag == nil {
		t.Fatalf("响应体里缺 agent_upgrade：%v", m)
	}
	if ag["target_version"] != "0.1.14" {
		t.Fatalf("agent_upgrade.target_version 应为 0.1.14，实际：%v", ag)
	}
	assets, _ := ag["assets"].(map[string]any)
	amd, _ := assets["amd64"].(map[string]any)
	if amd == nil || amd["sha256"] != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("agent_upgrade.assets.amd64 不对：%v", assets)
	}
	// ETag 带一次性 -u1 标记（旧 ETag 全部失效一次，补发上游）。
	etag, _ := m["etag"].(string)
	if !strings.HasSuffix(etag, `-u1"`) {
		t.Fatalf("ETag 应带 -u1 一次性标记，实际 %q", etag)
	}
	// 目标清空且上游清空后，两个字段都不再出现。
	s.cfg.TargetAgentVersion = ""
	s.cfg.TargetAgentAssets = nil
	if code, body := authed1400(t, h, cookie, "PUT", "/api/v1/nodes/1/upstream", `{"upstream_host":"","upstream_port":0}`); code != 200 {
		t.Fatalf("清上游应 200，实际 %d：%s", code, body)
	}
	m = pull()
	if _, ok := m["upstream"].(map[string]any); ok {
		t.Fatalf("上游清空后响应体里不应再有 upstream 对象：%v", m["upstream"])
	}
	if _, ok := m["agent_upgrade"].(map[string]any); ok {
		t.Fatalf("目标清空后响应体里不应再有 agent_upgrade 对象：%v", m["agent_upgrade"])
	}
}

func TestNodeRowTargetVersion1453(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	createNode1400(t, h, cookie, "新落地-01", "203.0.113.1")
	s.cfg.TargetAgentVersion = "0.1.14"
	// 列表行带目标版本。
	code, body := authed1400(t, h, cookie, "GET", "/api/v1/nodes", "")
	if code != 200 {
		t.Fatalf("节点列表应 200，实际 %d：%s", code, body)
	}
	var list map[string]any
	_ = json.Unmarshal([]byte(body), &list)
	rows, _ := list["nodes"].([]any)
	if len(rows) != 1 {
		t.Fatalf("节点列表应有 1 行，实际 %v", rows)
	}
	row, _ := rows[0].(map[string]any)
	if row["target_agent_version"] != "0.1.14" {
		t.Fatalf("列表行 target_agent_version 应为 0.1.14，实际：%v", row["target_agent_version"])
	}
	// 详情也带目标版本。
	code, body = authed1400(t, h, cookie, "GET", "/api/v1/nodes/1", "")
	if code != 200 {
		t.Fatalf("节点详情应 200，实际 %d：%s", code, body)
	}
	var detail map[string]any
	_ = json.Unmarshal([]byte(body), &detail)
	node, _ := detail["node"].(map[string]any)
	if node == nil || node["target_agent_version"] != "0.1.14" {
		t.Fatalf("详情 target_agent_version 应为 0.1.14，实际：%v", node)
	}
}

func TestFetchVersionFileBadVersion1453(t *testing.T) {
	// VERSION 文件内容不是版本号（如错误页）时当拉取失败，不接受。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>error</html>\n"))
	}))
	defer srv.Close()
	if _, err := fetchVersionFile(srv.URL); err == nil {
		t.Fatal("错误页内容应被拒绝")
	} else if !strings.Contains(err.Error(), "格式不对") {
		t.Fatalf("错误信息应提格式不对，实际：%v", err)
	}
}
