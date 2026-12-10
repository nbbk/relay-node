package main

// ---------- v1.4.59：两处节点统计做成 A/B/C 三种样式可切换 ----------
//
// ① 集中管理页“节点统计”卡：A 大数字卡片／B 对比表格／C 环形图＋清单，
// 卡片头右上角三段式切换，默认卡片；选择记 localStorage（zhexuexi-panel-
// central-stats-view，与 1.4.43 导航收起、1.4.14 列表视图同款 zhexuexi-panel-*
// 前缀），下次打开还是上次选的。只改排版，不动计数口径（只算登记面板的
// 落地节点：全部／本机／各登记面板 × 中转／直连／其它，后端节点不算进来；
// 口径仍是 node_stats.go 的 computeNodeStats，本版没动它）。
// ② 节点页新增第 4 个子选项卡“节点统计”（排最后，管理面板与完整面板都
// 有），同样三种样式可切换，统计后端节点＋入站：总数 → 每个节点（入站数、
// 按协议分解）→ 每个入站明细（名称／协议／端口／启用状态）。数据只读已有
// 加载链（节点列表 nodesCache＋已有的 GET /api/v1/nodes/{id}/inbounds），
// 不新加接口、不新加轮询。
//
// VERSION 与全部写死版本断言升到 1.4.59。

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1459 版本号与 VERSION 文件都是 1.4.59。
func TestVersion1459(t *testing.T) {
	if Version != "1.4.101" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.101" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1459 CHANGELOG 有 v1.4.59 一节，写明两处改动（集中管理
// 节点统计卡与节点页节点统计子选项卡）与三种样式。
func TestChangelog1459(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.59") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.59 一节")
	}
	// 只查 v1.4.59 这一节（之后是 v1.4.58），免得旧节里的词蒙混过关。
	sec := s[strings.Index(s, "### v1.4.59"):]
	if i := strings.Index(sec[10:], "### v1.4.58"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"节点统计", "集中管理", "卡片", "表格", "图表", "后端节点", "入站"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.59 一节应提到：%s", want)
		}
	}
}

func readWeb1459(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("web/" + name)
	if err != nil {
		t.Fatalf("读 web/%s 失败：%v", name, err)
	}
	return string(b)
}

// TestNodesStatsTab1459 节点页第 4 个子选项卡“节点统计”：index.html 里
// 有按钮与面板（排在节点证书之后）；app.js 的 NODES_TABS 末尾是 stats，
// 切到 stats 时调 loadNodeStats；入站只读已有接口，不新加后端接口。
func TestNodesStatsTab1459(t *testing.T) {
	html := readWeb1459(t, "index.html")
	for _, want := range []string{
		`id="nodes-tab-stats"`, `data-nodes-tab="stats"`, `>节点统计</button>`,
		`id="nodes-panel-stats"`, `aria-labelledby="nodes-tab-stats"`, `id="nodes-stats-body"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html 里应有节点统计子选项卡：%s", want)
		}
	}
	if strings.Index(html, `id="nodes-tab-stats"`) < strings.Index(html, `id="nodes-tab-certs"`) {
		t.Fatalf("节点统计选项卡应排在节点证书之后")
	}
	js := readWeb1459(t, "app.js")
	for _, want := range []string{
		`const NODES_TABS = ['backend', 'relay', 'certs', 'stats'];`,
		`if (id === 'stats') loadNodeStats();`,
		`function loadNodeStats() {`,
		`function renderNodeStats() {`,
		`function nodeStatsSummarize(nodes) {`,
		// 入站只读已有接口（入站模板弹窗同一条），不新加 /stats 之类接口。
		`api('/api/v1/nodes/' + encodeURIComponent(n.id) + '/inbounds')`,
		`const NODES_STATS_VIEW_KEY = 'zhexuexi-panel-nodes-stats-view';`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 里应有节点统计子选项卡的接线：%s", want)
		}
	}
	if strings.Contains(js, "/api/v1/nodes/stats") {
		t.Fatalf("节点统计不应新加 /api/v1/nodes/stats 这类后端接口")
	}
}

// TestCentralStatsSwitcher1459 集中管理“节点统计”卡 A/B/C 三种样式可切换：
// 切换控件与三种渲染函数都在，样式选择记 localStorage（zhexuexi-panel-*
// 前缀，默认卡片），渲染仍读 centralNodeStats（口径不动）。
func TestCentralStatsSwitcher1459(t *testing.T) {
	js := readWeb1459(t, "app.js")
	for _, want := range []string{
		`const STATS_VIEWS = ['card', 'table', 'chart'];`,
		`const CENTRAL_STATS_VIEW_KEY = 'zhexuexi-panel-central-stats-view';`,
		`function loadStatsView(key) {`,
		`function saveStatsView(key, v) {`,
		`function statsSwitcherHtml(key, current) {`,
		`function statsDonutHtml(segments, total, centerLabel) {`,
		`function centralStatsTilesHtml(st) {`,
		`function centralStatsTableHtml(st) {`,
		`function centralStatsChartHtml(st) {`,
		`const st = centralNodeStats;`,
		`落地节点按中转／直连／其它分；后端节点另见下面一行`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 里应有集中管理统计三样式切换的接线：%s", want)
		}
	}
	if strings.Contains(js, "function centralNodeStatsRowHtml") || strings.Contains(js, "function centralNodeCountText") {
		t.Fatalf("旧的纯文字逐行排版（centralNodeStatsRowHtml／centralNodeCountText）应已随三样式改版删掉")
	}
	html := readWeb1459(t, "index.html")
	if !strings.Contains(html, `id="central-node-stats"`) {
		t.Fatalf("index.html 里应仍有集中管理统计的挂载点 #central-node-stats")
	}
}

// TestNodeStatsProtoGroup1459 入站协议分组与明细表：vless→VLESS、
// hysteria2→HY2、shadowsocks→SS；明细表有节点／入站／协议／端口／状态五列。
func TestNodeStatsProtoGroup1459(t *testing.T) {
	js := readWeb1459(t, "app.js")
	for _, want := range []string{
		`case 'vless': return 'VLESS';`,
		`case 'hysteria2': return 'HY2';`,
		`case 'shadowsocks': return 'SS';`,
		`function nodeStatsDetailTableHtml(s) {`,
		`<th>节点</th><th>入站</th><th>协议</th><th>端口</th><th>状态</th>`,
		`启用入站`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 里应有入站协议分组与明细表：%s", want)
		}
	}
}

// TestNodeStatsStyles1459 三种样式的 CSS 类都在 style.css 里（切换控件、
// 大数字卡片、对比表格、环形图＋清单、明细表标题）。
func TestNodeStatsStyles1459(t *testing.T) {
	css := readWeb1459(t, "style.css")
	for _, want := range []string{
		`.stats-switcher`, `.stats-tiles`, `.stats-tile`, `.t-num`,
		`table.stats-table`, `.stats-donut-wrap`, `.stats-donut-center`,
		`.stats-rows`, `.stats-row`, `.stats-detail-title`,
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("style.css 里应有节点统计样式：%s", want)
		}
	}
}
