package main

// ---------- v1.4.66：目标 agent 版本卡片自动显示最新版本＋发布页链接 ----------
//
// 起因（用户 2026-12-01 18:26 截图提）：设置页 → 系统选项卡 → 检查更新区
// 下方“目标 agent 版本”卡片现在只有“目标版本：”输入框＋“保存目标版本”
// 按钮＋一段说明；用户要它能自动显示最新版本和发布项目的链接地址，防止
// 面板没拉取到版本的时候，可以点击链接直接过去查看版本。
//
// 修法（只加显示与链接，不动升级流程）：
// ①后端新增 fetchLatestAgentVersion（走 GitHub API 取 agent 最新 Release
//   的 tag，去 v 前缀；10 秒超时，与 fetchMainCommitSHA 同款 ctxTimeout），
//   1 小时缓存（与 latestVersion 同款 versionCache），随 settings GET 一
//   起返回 latest_agent_version 字段——打开设置页时拉一次，不新增后台任务
//   与轮询，只复用已有调用链；
// ②卡片里新增一行“最新版本：”＋常驻链接“查看 agent 发布页”（新窗口打开），
//   链接任何时候都在；
// ③拉取失败时（API 不通、超时、无 Release、tag 格式不对）该行显示“拉取失
//   败，点链接查看”，不弹窗、不阻塞设置页其他内容、不改目标版本输入框的值；
// ④“目标版本：”输入框、“保存目标版本”按钮、说明文字、agent 升级流程本身
//   一律不动；
// ⑤仓库名以实测为准：任务单上写的 nbbk/zhexuexi-agent 查 GitHub API 是
//   404（不存在），agent 真正的发版仓库是 nbbk/zhexuexi-node-backend（目标
//   版本保存时验 SHA 用的 agentReleaseBaseURL 也指这里），取数与链接都按
//   这个仓库走。
//
// VERSION 与全部写死版本断言升到 1.4.66。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestVersion1466 版本号与 VERSION 文件都是 1.4.70。
func TestVersion1466(t *testing.T) {
	if Version != "1.4.102" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.102" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1466 CHANGELOG 有 v1.4.66 一节，写明最新版本显示与发布页链接。
func TestChangelog1466(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.66") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.66 一节")
	}
	// 只查 v1.4.66 这一节（之后是 v1.4.65），免得旧节里的词蒙混过关。
	sec := s[strings.Index(s, "### v1.4.66"):]
	if i := strings.Index(sec[10:], "### v1.4.65"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"最新版本", "agent 发布页", "拉取失败", "zhexuexi-node-backend"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.66 一节应提到：%s", want)
		}
	}
}

// TestTutorialVersion1466 仓库教程的版本现状句是 1.4.70。
func TestTutorialVersion1466(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.102** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.70")
	}
}

// newMockAgentRelease1466 返回一个可变响应体的 mock GitHub API 服务：
// body 指针改内容、status 指针改状态码，fetchLatestAgentVersion 每次都重拉。
func newMockAgentRelease1466(t *testing.T, body *string, status *int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(*status)
		_, _ = w.Write([]byte(*body))
	}))
	t.Cleanup(srv.Close)
	oldURL := agentLatestReleaseURL
	agentLatestReleaseURL = srv.URL + "/repos/nbbk/zhexuexi-node-backend/releases/latest"
	t.Cleanup(func() { agentLatestReleaseURL = oldURL })
	return srv
}

// TestFetchLatestAgentVersion1466 取 agent 最新 Release 的 tag：去 v 前缀；
// API 不通、无 Release、tag 格式不对都算拉取失败（返回 error，不冒充版本号）。
func TestFetchLatestAgentVersion1466(t *testing.T) {
	body := `{"tag_name":"v0.1.14"}`
	status := 200
	newMockAgentRelease1466(t, &body, &status)

	cases := []struct {
		name   string
		body   string
		status int
		want   string
		wantOK bool
	}{
		{"v 前缀的 tag 去掉 v", `{"tag_name":"v0.1.14"}`, 200, "0.1.14", true},
		{"不带 v 的 tag 原样返回", `{"tag_name":"0.1.15"}`, 200, "0.1.15", true},
		{"无 Release（404）算失败", `{"message":"Not Found"}`, 404, "", false},
		{"服务端错误算失败", `{"message":"boom"}`, 500, "", false},
		{"tag 为空算失败", `{"tag_name":""}`, 200, "", false},
		{"tag 不是版本号算失败", `{"tag_name":"not-a-version"}`, 200, "", false},
		{"tag 只有两段算失败", `{"tag_name":"v0.1"}`, 200, "", false},
		{"坏 JSON 算失败", `{oops`, 200, "", false},
		{"缺 tag 字段算失败", `{}`, 200, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, status = tc.body, tc.status
			got, err := fetchLatestAgentVersion()
			if tc.wantOK {
				if err != nil {
					t.Fatalf("应取到 %q，实际报错：%v", tc.want, err)
				}
				if got != tc.want {
					t.Fatalf("应取到 %q，实际 %q", tc.want, got)
				}
			} else {
				if err == nil {
					t.Fatalf("应报错，实际取到 %q", got)
				}
			}
		})
	}
}

// TestLatestAgentVersionCache1466 1 小时缓存：缓存里有值时不拉网；
// 缓存为空时拉一次并写缓存（第二次走缓存，不再拉网）。
func TestLatestAgentVersionCache1466(t *testing.T) {
	body := `{"tag_name":"v0.1.14"}`
	status := 200
	srv := newMockAgentRelease1466(t, &body, &status)
	_ = srv
	latestAgentVersionCache.set("")
	t.Cleanup(func() { latestAgentVersionCache.set("") })

	// 缓存里有值：即使 API 已挂（500），也返回缓存、不拉网。
	latestAgentVersionCache.set("0.1.14")
	status = 500
	if got := (&Server{}).latestAgentVersion(); got != "0.1.14" {
		t.Fatalf("缓存里有值时应返回缓存 0.1.14，实际 %q", got)
	}

	// 缓存为空：拉一次成功并写缓存；随后 API 挂了，第二次仍返回缓存值。
	latestAgentVersionCache.set("")
	status = 200
	body = `{"tag_name":"v0.1.14"}`
	if got := (&Server{}).latestAgentVersion(); got != "0.1.14" {
		t.Fatalf("第一次应拉到 0.1.14，实际 %q", got)
	}
	status = 500
	if got := (&Server{}).latestAgentVersion(); got != "0.1.14" {
		t.Fatalf("第二次应走缓存 0.1.14，实际 %q", got)
	}

	// 缓存为空且拉取失败：返回 ""、不缓存（下次再试）。
	latestAgentVersionCache.set("")
	if got := (&Server{}).latestAgentVersion(); got != "" {
		t.Fatalf("拉取失败时应返回空，实际 %q", got)
	}
	if v, ok := latestAgentVersionCache.get(); ok {
		t.Fatalf("拉取失败不应写缓存，实际缓存了 %q", v)
	}
}

func getSettings1466(t *testing.T, h http.Handler, cookie string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/v1/settings", nil)
	req.Header.Set("Cookie", cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body
}

// TestSettingsLatestAgentVersion1466 打开设置页时 settings 一起返回
// latest_agent_version（mock 的 agent API 回 v0.1.14）。
func TestSettingsLatestAgentVersion1466(t *testing.T) {
	body := `{"tag_name":"v0.1.14"}`
	status := 200
	newMockAgentRelease1466(t, &body, &status)
	latestAgentVersionCache.set("")
	t.Cleanup(func() { latestAgentVersionCache.set("") })
	// 面板自己的最新版走缓存，不拉真网（否则测试又慢又不 hermetic）。
	latestVersionCache.set("1.4.76")
	t.Cleanup(func() { latestVersionCache.set("") })

	s := newTestAddLandingServer(t, t.TempDir(), t.TempDir())
	h := s.routes()
	cookie := loginCookie144(t, h)

	code, settings := getSettings1466(t, h, cookie)
	if code != 200 {
		t.Fatalf("settings 状态=%d want 200：%v", code, settings)
	}
	if settings["latest_agent_version"] != "0.1.14" {
		t.Fatalf("settings latest_agent_version 应为 0.1.14，实际：%v", settings["latest_agent_version"])
	}
	if _, ok := settings["target_agent_version"]; !ok {
		t.Fatal("settings 里 target_agent_version 字段应还在")
	}
}

// TestSettingsLatestAgentVersionFailed1466 agent API 拉不到时，settings 照常
// 200，latest_agent_version 是 ""（前端显示“拉取失败，点链接查看”），
// 其他字段不受影响——拉取失败不阻塞设置页。
func TestSettingsLatestAgentVersionFailed1466(t *testing.T) {
	body := `{"message":"boom"}`
	status := 500
	newMockAgentRelease1466(t, &body, &status)
	latestAgentVersionCache.set("")
	t.Cleanup(func() { latestAgentVersionCache.set("") })
	latestVersionCache.set("1.4.76")
	t.Cleanup(func() { latestVersionCache.set("") })

	s := newTestAddLandingServer(t, t.TempDir(), t.TempDir())
	h := s.routes()
	cookie := loginCookie144(t, h)

	code, settings := getSettings1466(t, h, cookie)
	if code != 200 {
		t.Fatalf("settings 状态=%d want 200：%v", code, settings)
	}
	if settings["latest_agent_version"] != "" {
		t.Fatalf("拉不到时 latest_agent_version 应为空，实际：%v", settings["latest_agent_version"])
	}
	if settings["version"] != "1.4.102" {
		t.Fatalf("settings version 应仍为 1.4.70，实际：%v", settings["version"])
	}
}

// TestAgentTargetCardHTML1466 卡片结构：有“最新版本：”行（#agent-latest-version，
// 默认“—”）＋常驻的发布页链接（新窗口打开，指向 zhexuexi-node-backend 的
// releases 页）；链接不在任何 hidden 块里；目标版本输入框与保存按钮原样。
func TestAgentTargetCardHTML1466(t *testing.T) {
	html, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	s := string(html)
	cardStart := strings.Index(s, "目标 agent 版本</h3>")
	if cardStart < 0 {
		t.Fatal("index.html 里没有“目标 agent 版本”卡片")
	}
	cardEnd := strings.Index(s[cardStart:], "</div>\n          </div>")
	if cardEnd < 0 {
		t.Fatal("目标 agent 版本卡片没有找到结尾")
	}
	card := s[cardStart : cardStart+cardEnd]
	if !strings.Contains(card, `id="agent-latest-version"`) {
		t.Fatal("卡片里应有 #agent-latest-version")
	}
	if !strings.Contains(card, "最新版本：") {
		t.Fatal("卡片里应有“最新版本：”这一行")
	}
	link := `<a href="https://github.com/nbbk/zhexuexi-node-backend/releases" target="_blank" rel="noopener" class="btn secondary sm">查看 agent 发布页</a>`
	if !strings.Contains(card, link) {
		t.Fatal("卡片里应有常驻的发布页链接（新窗口打开，指向 zhexuexi-node-backend/releases）")
	}
	if strings.Contains(card, "hidden") {
		t.Fatalf("最新版本行与发布页链接不该放在 hidden 块里：%q", card)
	}
	if !strings.Contains(card, `id="agent-target-version"`) || !strings.Contains(card, `id="agent-target-save"`) {
		t.Fatal("目标版本输入框与保存按钮应原样保留")
	}
}

// TestAgentTargetCardJS1466 app.js 回填逻辑：有值显示版本号，没值（拉不到）
// 显示“拉取失败，点链接查看”；保存逻辑仍走原来的接口，输入框的值不被改掉。
func TestAgentTargetCardJS1466(t *testing.T) {
	js, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	s := string(js)
	if !strings.Contains(s, "st.latest_agent_version || '拉取失败，点链接查看'") {
		t.Fatal("app.js 里最新版本回填应是：有值显示版本号，没值显示“拉取失败，点链接查看”")
	}
	if !strings.Contains(s, "apiPost('/api/v1/settings/target-agent-version'") {
		t.Fatal("保存目标版本仍应走原来的 /api/v1/settings/target-agent-version 接口")
	}
	if !strings.Contains(s, "atv.value = st.target_agent_version || ''") {
		t.Fatal("目标版本输入框仍应按 settings 回显填值")
	}
	// 回填那行只写 #agent-latest-version 的 textContent，绝不能碰输入框的值。
	fillStart := strings.Index(s, "latest_agent_version")
	if fillStart < 0 {
		t.Fatal("app.js 里没有 latest_agent_version 回填")
	}
	fillEnd := strings.Index(s[fillStart:], "\n")
	fill := s[fillStart : fillStart+fillEnd]
	if strings.Contains(fill, "agent-target-version") {
		t.Fatalf("最新版本回填不应碰目标版本输入框：%q", fill)
	}
}
