package main

// ---------- v1.4.70：集中管理卡加一行后端节点数＋网关 vercel/netlify 补 /m/ ----------

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestVersion1468 版本号与 VERSION 文件都是 1.4.70。
func TestVersion1468(t *testing.T) {
	if Version != "1.4.100" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.100" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1468 CHANGELOG 有 v1.4.70 一节，写明后端节点行与网关 /m/。
func TestChangelog1468(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.70") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.70 一节")
	}
	// 只查 v1.4.70 这一节（之后是 v1.4.67），免得旧节里的词蒙混过关。
	sec := s[strings.Index(s, "### v1.4.70"):]
	if i := strings.Index(sec[10:], "### v1.4.67"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"后端节点", "入站", "/m/", "Vercel", "Netlify"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.70 一节应提到：%s", want)
		}
	}
}

// TestTutorialVersion1468 仓库教程的版本现状句是 1.4.70。
func TestTutorialVersion1468(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.100** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.70")
	}
}

// TestCentralStatsBackend1468 computeNodeStats 原样带上后端数，且不混进
// 落地三类数字（Total 只加总 relay／direct／other）。
func TestCentralStatsBackend1468(t *testing.T) {
	st := computeNodeStats(nodeCount{Relay: 1, Direct: 1, Other: 1}, backendCount{Nodes: 3, Inbounds: 11}, nil)
	if st.Backend != (backendCount{Nodes: 3, Inbounds: 11}) {
		t.Fatalf("backend 应原样带进：%+v", st.Backend)
	}
	if st.Total != (nodeCount{Relay: 1, Direct: 1, Other: 1}) || st.Total.Total() != 3 {
		t.Fatalf("后端数不应混进落地总数：%+v", st.Total)
	}
	empty := computeNodeStats(nodeCount{}, backendCount{}, nil)
	if empty.Backend != (backendCount{}) {
		t.Fatalf("空后端应为 0 值：%+v", empty.Backend)
	}
}

// TestCentralRemotesBackend1468 端到端：建 2 个后端节点、加 3 条入站，
// GET /api/v1/central/remotes 回的 node_stats.backend 是 2 个节点、3 条
// 入站；落地总数仍是 0（后端数不混进去）。
func TestCentralRemotesBackend1468(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	id1, _ := createNode1400(t, h, cookie, "节点甲", "203.0.113.1")
	id2, _ := createNode1400(t, h, cookie, "节点乙", "203.0.113.2")
	createInbound1401(t, h, cookie, id1, `{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"example.com"}`)
	createInbound1401(t, h, cookie, id1, `{"inbound_tag":"hy2-443","protocol":"hysteria2","transport":"quic","port":443,"sni":"example.com"}`)
	createInbound1401(t, h, cookie, id2, `{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"example.com"}`)
	code, body := authed1400(t, h, cookie, "GET", "/api/v1/central/remotes", "")
	if code != 200 {
		t.Fatalf("拉集中管理应 200，实际 %d：%s", code, body)
	}
	var resp struct {
		OK        bool `json:"ok"`
		NodeStats struct {
			Total   nodeCount    `json:"total"`
			Backend backendCount `json:"backend"`
		} `json:"node_stats"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("响应不是 JSON：%v：%s", err, body)
	}
	if !resp.OK {
		t.Fatalf("ok 应为 true：%s", body)
	}
	if resp.NodeStats.Backend != (backendCount{Nodes: 2, Inbounds: 3}) {
		t.Fatalf("backend 应为 2 个节点、3 条入站，实际 %+v", resp.NodeStats.Backend)
	}
	if resp.NodeStats.Total != (nodeCount{}) {
		t.Fatalf("落地总数应仍是 0（无落地登记），实际 %+v", resp.NodeStats.Total)
	}
}

// TestCentralBackendLineHTML1468 集中管理卡的后端行：app.js 里有
// centralBackendLineHtml、renderCentralNodeStats 调它、副标题已改成新文案，
// 旧副标题“后端节点不计入内”已删掉（1.4.70 起后端节点另起一行显示）。
func TestCentralBackendLineHTML1468(t *testing.T) {
	js, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	s := string(js)
	for _, want := range []string{
		`function centralBackendLineHtml(b) {`,
		`centralBackendLineHtml(st.backend)`,
		`落地节点按中转／直连／其它分；后端节点另见下面一行`,
		`后端节点 ' + n + ' 个 · 入站 ' + m + ' 个`,
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 里应有集中管理卡后端行的接线：%s", want)
		}
	}
	if strings.Contains(s, "后端节点不计入内") {
		t.Fatal("app.js 里不应再有旧副标题“后端节点不计入内”（后端节点已另起一行）")
	}
}

// TestGatewayServerlessMRoute1468 网关 vercel.json 与 netlify.toml 各有
// 四条转发，其中 /m/* 指到面板的 /m/（与 /sub/* 同款写法）；serverless
// README 写明四条路与 /sub/ 同步规则；网关自测脚本断言改成 4 条。
func TestGatewayServerlessMRoute1468(t *testing.T) {
	vb, err := os.ReadFile("../subscription-gateway/serverless/vercel.json")
	if err != nil {
		t.Fatalf("读 vercel.json 失败：%v", err)
	}
	var v struct {
		Rewrites []struct {
			Source      string `json:"source"`
			Destination string `json:"destination"`
		} `json:"rewrites"`
	}
	if err := json.Unmarshal(vb, &v); err != nil {
		t.Fatalf("vercel.json 不是合法 JSON：%v", err)
	}
	if len(v.Rewrites) != 4 {
		t.Fatalf("vercel.json 应有 4 条 rewrites，实际 %d", len(v.Rewrites))
	}
	found := false
	for _, r := range v.Rewrites {
		if r.Source == "/m/:path*" && r.Destination == "https://ccpanel.example.com:11111/m/:path*" {
			found = true
		}
	}
	if !found {
		t.Fatal("vercel.json 里应有 /m/:path* → 面板 /m/:path* 的转发")
	}

	nb, err := os.ReadFile("../subscription-gateway/serverless/netlify.toml")
	if err != nil {
		t.Fatalf("读 netlify.toml 失败：%v", err)
	}
	// netlify.toml 是 TOML 不是 JSON：只做文本级核对。
	ns := string(nb)
	if strings.Count(ns, "[[redirects]]") != 4 {
		t.Fatalf("netlify.toml 应有 4 个 [[redirects]]，实际 %d", strings.Count(ns, "[[redirects]]"))
	}
	if !strings.Contains(ns, "from = \"/m/*\"") || !strings.Contains(ns, "to = \"https://ccpanel.example.com:11111/m/:splat\"") {
		t.Fatal("netlify.toml 里应有 /m/* → 面板 /m/:splat 的跳转")
	}
	if !strings.Contains(ns, "status = 200") {
		t.Fatal("netlify.toml 的跳转应是 status = 200（反代，不是 301）")
	}

	readme, err := os.ReadFile("../subscription-gateway/serverless/README.md")
	if err != nil {
		t.Fatalf("读 serverless README 失败：%v", err)
	}
	rs := string(readme)
	if !strings.Contains(rs, "各四条跳转规则") || !strings.Contains(rs, "四条路") {
		t.Fatal("serverless README 应写明四条跳转规则／四条路")
	}
	if !strings.Contains(rs, "/sub/") || !strings.Contains(rs, "/m/") {
		t.Fatal("serverless README 应写明 /sub/ 同步规则与 /m/ 固定路径")
	}

	runTests, err := os.ReadFile("../subscription-gateway/tests/run-tests.sh")
	if err != nil {
		t.Fatalf("读网关自测脚本失败：%v", err)
	}
	ts := string(runTests)
	if !strings.Contains(ts, "len(d['rewrites'])==4") || !strings.Contains(ts, "len(d['redirects'])==4") {
		t.Fatal("网关自测脚本里 vercel／netlify 的条数断言应改成 4")
	}
}
