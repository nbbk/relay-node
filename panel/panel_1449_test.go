package main

// v1.4.49：面板内教程页＋节点详情弹窗叠加滚动条真修＋仓库教程扩写。
//
// 覆盖：
//   - 教程页静态：index.html 有教程页（10 个子选项卡，1.4.61 加中转配置，
//     部署与落地标 data-manager="0"，每面板末尾有仓库章节指针）；app.js
//     导航有教程、管理面板页里有教程、loadPage 分发教程、TUT_TABS 10 项、
//     管理模式只留 8 项、showTutorialTab／loadTutorialPage／initTutorialTabs
//     齐全；index.html 的选项卡顺序与 app.js 的 TUT_TABS 一致，
//     data-manager="0" 的选项卡正好是 TUT_TABS 里不在
//     TUT_MANAGER_TABS 里的两项（部署、落地）。
//   - 叠加滚动条真修静态（v1.4.50 改）：1.4.49 的探针已删，style.css
//     的 .modal-body 常驻右内边距 18px（不再依赖探针挂类）；app.js
//     里不应再有 detectOverlayScrollbars 与 overlay-scrollbars。
//   - README 教程链接：不再链 relay-TUTORIAL.md，链 TUTORIAL.md；
//     仓库根目录 TUTORIAL.md 有 2.9／2.10／2.11／4.15／4.16／4.17
//     六节、版本戳 1.4.50、无 relay-README.md。
//   - 版本断言 1.4.50。

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestVersion1449(t *testing.T) {
	if Version != "1.4.100" {
		t.Fatalf("Version 应为 1.4.50，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.100" {
		t.Fatalf("VERSION 文件应为 1.4.50，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestTutorialPageFrontend1449：教程页前端静态齐全。
func TestTutorialPageFrontend1449(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`id: 'tutorial', title: '教程'`,
		`const MANAGER_PAGES = ['trafficdash', 'central', 'subscription', 'nodes', 'subconvert', 'tutorial', 'settings']`,
		`else if (page === 'tutorial') return loadTutorialPage();`,
		`const TUT_TABS = ['start', 'deploy', 'landing', 'nodes', 'subscription', 'brand', 'upstream', 'relay', 'traffic', 'backup', 'troubleshoot', 'client', 'monitor', 'gateway']`,
		`const TUT_MANAGER_TABS = ['start', 'nodes', 'subscription', 'brand', 'upstream', 'relay', 'traffic', 'backup', 'troubleshoot', 'client', 'monitor', 'gateway']`,
		`const TUT_TAB_KEY = 'zhexuexi-panel-tutorial-tab'`,
		`function showTutorialTab(id)`,
		`function loadTutorialPage()`,
		`function initTutorialTabs()`,
		`safeInit(initTutorialTabs)`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺 1.4.49 教程页前端：%s", want)
		}
	}
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	for _, want := range []string{
		`id="page-tutorial"`,
		`id="tut-tab-start"`,
		`id="tut-tab-deploy"`,
		`id="tut-tab-landing"`,
		`id="tut-tab-nodes"`,
		`id="tut-tab-subscription"`,
		`id="tut-tab-upstream"`,
		`id="tut-tab-relay"`,
		`id="tut-tab-traffic"`,
		`id="tut-tab-backup"`,
		`id="tut-tab-troubleshoot"`,
		`id="tut-panel-start"`,
		`id="tut-panel-relay"`,
		`id="tut-panel-troubleshoot"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html 缺 1.4.49 教程页：%s", want)
		}
	}
	// 教程节必须是 main 的直接子节点：之前它曾嵌在订阅节里面，订阅节
	// display:none 时整页教程都被祖先藏住（jsdom 只看 class 看不出来，
	// 沙箱截图才暴露）。静态断言：订阅节的 id 到教程节的 id 之间必须有
	// 一个 </section>（订阅节先闭合）。
	subIdx := strings.Index(html, `id="page-subscription"`)
	tutIdx := strings.Index(html, `id="page-tutorial"`)
	if subIdx < 0 || tutIdx < 0 || tutIdx < subIdx {
		t.Fatalf("index.html 里订阅节与教程节的顺序不对（订阅应在教程之前）")
	}
	if !strings.Contains(html[subIdx:tutIdx], "</section>") {
		t.Fatalf("index.html 里教程节嵌在订阅节里面：订阅节应在教程节之前闭合（</section>）")
	}
	if strings.Count(html, `data-manager="0"`) != 2 {
		t.Fatalf("index.html 里 data-manager=\"0\" 应正好 2 处（部署、落地），实际 %d 处", strings.Count(html, `data-manager="0"`))
	}
	if strings.Count(html, "详见仓库 TUTORIAL.md") < 9 {
		t.Fatalf("index.html 里教程面板的仓库章节指针应至少 9 处，实际 %d 处", strings.Count(html, "详见仓库 TUTORIAL.md"))
	}
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	c := string(css)
	// v1.4.50：右缘留位改成常驻（不再依赖探针挂类）：.modal-body 常驻
	// padding-right:18px，叠加滚动条浮在内边距区里，盖不到任何内容。
	if !strings.Contains(c, ".modal-body{overflow-y:auto; min-height:0; scrollbar-gutter:stable; padding-right:18px}") {
		t.Fatalf("style.css 里 .modal-body 应有常驻右内边距规则（.modal-body{overflow-y:auto; min-height:0; scrollbar-gutter:stable; padding-right:18px}）")
	}
	if strings.Contains(c, ".overlay-scrollbars .modal-body .kv b{padding-right:18px}") {
		t.Fatalf("style.css 里 1.4.49 的叠加模式值列规则应已随探针一起删掉")
	}
}

// TestTutorialTabsConsistent1449：index.html 的选项卡顺序与 app.js
// 的 TUT_TABS 一致；标 data-manager="0" 的选项卡正好是 TUT_TABS 里
// 不在 TUT_MANAGER_TABS 里的两项（部署、落地）。
func TestTutorialTabsConsistent1449(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	tabRe := regexp.MustCompile(`id="tut-tab-([a-z]+)"`)
	matches := tabRe.FindAllStringSubmatch(html, -1)
	var tabs []string
	for _, m := range matches {
		tabs = append(tabs, m[1])
	}
	want := []string{"start", "deploy", "landing", "nodes", "subscription", "brand", "upstream", "relay", "traffic", "backup", "troubleshoot", "client", "monitor", "gateway"}
	if len(tabs) != len(want) {
		t.Fatalf("index.html 教程选项卡应为 %d 个，实际 %d 个：%v", len(want), len(tabs), tabs)
	}
	for i := range want {
		if tabs[i] != want[i] {
			t.Fatalf("index.html 教程选项卡顺序应为 %v，实际 %v", want, tabs)
		}
	}
	// data-manager="0" 的选项卡：部署、落地。
	mgrRe := regexp.MustCompile(`id="tut-tab-([a-z]+)"[^>]*data-manager="0"`)
	mgrMatches := mgrRe.FindAllStringSubmatch(html, -1)
	if len(mgrMatches) != 2 {
		t.Fatalf("标 data-manager=\"0\" 的教程选项卡应为 2 个（部署、落地），实际 %d 个", len(mgrMatches))
	}
	hidden := map[string]bool{}
	for _, m := range mgrMatches {
		hidden[m[1]] = true
	}
	if !hidden["deploy"] || !hidden["landing"] {
		t.Fatalf("标 data-manager=\"0\" 的应是 deploy 与 landing，实际 %v", hidden)
	}
}

// TestOverlayProbeRemoved1449：v1.4.50 删掉了 1.4.49 的启动探针
// detectOverlayScrollbars（真机 Windows Chrome 上探针量出经典值、
// 类根本没挂上，修法没生效）与 safeInit 里的调用；app.js 里不应再有
// 探针函数与 overlay-scrollbars 挂类逻辑。
func TestOverlayProbeRemoved1449(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, gone := range []string{
		`function detectOverlayScrollbars()`,
		`safeInit(detectOverlayScrollbars)`,
		`overlay-scrollbars`,
		`detectOverlayScrollbars`,
	} {
		if strings.Contains(js, gone) {
			t.Fatalf("app.js 里 1.4.49 的叠加探针应已删掉：%s", gone)
		}
	}
}

// TestReadmeTutorialLink1449：README 不再链 relay-TUTORIAL.md；
// 仓库根目录 TUTORIAL.md 有 1.4.49 新增的六节与版本戳。
func TestReadmeTutorialLink1449(t *testing.T) {
	rb, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatalf("读 README.md 失败：%v", err)
	}
	readme := string(rb)
	if strings.Contains(readme, "relay-TUTORIAL.md") {
		t.Fatalf("README.md 里不应再有 relay-TUTORIAL.md（实际文件是 TUTORIAL.md）")
	}
	if !strings.Contains(readme, "[TUTORIAL.md](TUTORIAL.md)") {
		t.Fatalf("README.md 里应链 [TUTORIAL.md](TUTORIAL.md)")
	}
	tb, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	md := string(tb)
	for _, want := range []string{
		"## 4 节点与入站",
		"## 7 上游代理",
		"建套餐档位（Plan）",
		"分组勾了节点，订阅还出别的节点",
		"连不上：UDP 不通（HY2／TUIC／SS 连不上，但 VLESS 能连）",
		"面板内教程与仓库教程说法不一样",
		"面板版本现状以 **1.4.100** 为准",
		"勾入站时父节点自动勾上",
		"组里有节点条目时，订阅只出有条目的节点",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("TUTORIAL.md 缺 1.4.49 内容：%s", want)
		}
	}
	if strings.Contains(md, "relay-README.md") {
		t.Fatalf("TUTORIAL.md 里不应再有 relay-README.md")
	}
}
