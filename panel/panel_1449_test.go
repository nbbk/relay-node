package main

// v1.4.49：面板内教程页＋节点详情弹窗叠加滚动条真修＋仓库教程扩写。
//
// 覆盖：
//   - 教程页静态：index.html 有教程页（9 个子选项卡，部署与落地标
//     data-manager="0"，每面板末尾有仓库章节指针）；app.js 导航有教程、
//     管理面板页里有教程、loadPage 分发教程、TUT_TABS 9 项、管理模式
//     只留 7 项、showTutorialTab／loadTutorialPage／initTutorialTabs
//     齐全；index.html 的选项卡顺序与 app.js 的 TUT_TABS 一致，
//     data-manager="0" 的选项卡正好是 TUT_TABS 里不在
//     TUT_MANAGER_TABS 里的两项（部署、落地）。
//   - 叠加滚动条真修静态：style.css 有 .overlay-scrollbars 值列右
//     内边距规则（1.4.48 的 scrollbar-gutter:stable 仍在，给经典
//     滚动条留位）；app.js 有 detectOverlayScrollbars（探针 div
//     量 offsetWidth-clientWidth）＋启动调用＋挂类。
//   - README 教程链接：不再链 relay-TUTORIAL.md，链 TUTORIAL.md；
//     仓库根目录 TUTORIAL.md 有 2.9／2.10／2.11／4.15／4.16／4.17
//     六节、版本戳 1.4.49、无 relay-README.md。
//   - 版本断言 1.4.49。

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestVersion1449(t *testing.T) {
	if Version != "1.4.49" {
		t.Fatalf("Version 应为 1.4.49，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.49" {
		t.Fatalf("VERSION 文件应为 1.4.49，实际 %q", strings.TrimSpace(string(vb)))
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
		`const MANAGER_PAGES = ['central', 'subscription', 'nodes', 'tutorial', 'settings']`,
		`else if (page === 'tutorial') return loadTutorialPage();`,
		`const TUT_TABS = ['start', 'deploy', 'landing', 'nodes', 'subscription', 'upstream', 'traffic', 'backup', 'troubleshoot']`,
		`const TUT_MANAGER_TABS = ['start', 'nodes', 'subscription', 'upstream', 'traffic', 'backup', 'troubleshoot']`,
		`const TUT_TAB_KEY = 'relay-panel-tutorial-tab'`,
		`function showTutorialTab(id)`,
		`function loadTutorialPage()`,
		`function initTutorialTabs()`,
		`function detectOverlayScrollbars()`,
		`document.documentElement.classList.toggle('overlay-scrollbars', overlay)`,
		`safeInit(detectOverlayScrollbars)`,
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
		`id="tut-tab-traffic"`,
		`id="tut-tab-backup"`,
		`id="tut-tab-troubleshoot"`,
		`id="tut-panel-start"`,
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
	if !strings.Contains(c, ".overlay-scrollbars .modal-body .kv b{padding-right:18px}") {
		t.Fatalf("style.css 里应有叠加滚动条的值列右内边距规则（.overlay-scrollbars .modal-body .kv b）")
	}
	if !strings.Contains(c, ".modal-body{overflow-y:auto; min-height:0; scrollbar-gutter:stable}") {
		t.Fatalf("style.css 里 1.4.48 的 .modal-body 恒留滚动条位规则（scrollbar-gutter:stable）不应丢")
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
	want := []string{"start", "deploy", "landing", "nodes", "subscription", "upstream", "traffic", "backup", "troubleshoot"}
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

// TestOverlayScrollbarsDetect1449：detectOverlayScrollbars 用探针
// div 量 offsetWidth 与 clientWidth 之差判叠加滚动条，差为 0 挂类。
func TestOverlayScrollbarsDetect1449(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`d.style.cssText = 'width:100px;height:100px;overflow:scroll;`,
		`const overlay = (d.offsetWidth - d.clientWidth) === 0;`,
		`return overlay;`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 的 detectOverlayScrollbars 缺探针逻辑：%s", want)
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
		"### 2.9 后端节点与入站",
		"### 2.10 上游 SOCKS5",
		"### 2.11 套餐档位",
		"### 4.15 分组勾了节点",
		"### 4.16 入站连不上",
		"### 4.17 面板内教程",
		"面板版本现状以 **1.4.49** 为准",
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
