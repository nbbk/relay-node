// ---------- v1.4.102：布局恢复＋七套液态玻璃主题 ----------
//
// 背景（用户 2026-12-10 23:41–23:51 真机差评 1.4.101）：布局变了、玻璃
// 效果没出来、七套主题没做。原则：保持原来布局不变，只改主题 UI 设计与
// 交互；要的是最终效果——苹果风格液态玻璃的效果与交互，交互目前可以，
// 但布局变了、玻璃效果还没出来。另：样图里的七套主题要做进面板。
//
// 修法（只改视觉与交互，不改任何现有功能与业务逻辑）：
//   - 顶栏恢复 1.4.100 的满宽布局（position:sticky; top:0、高度 60px、
//     padding 0 20px，见 style.css 基础规则），只做玻璃蒙皮（常驻玻璃，
//     模糊与透明度不随滚动变）；1.4.101 的悬浮胶囊（margin 12px 16px 0、
//     圆角 32px、吸顶 top 12px）已撤；旧 .scrolled 滚动切换机制仍废止；
//   - 右上「新建」菜单已撤（不在原来布局里，是 1.4.101 顺带加的新功能、
//     不是主题的一部分；以后如需这个入口，另立一件事再做，不随主题版走）：
//     index.html 的 #lg-new-btn、app.js 的 LG_MENU_ITEMS／lgMenuEl／
//     lgMenuPosition／lgMenuEsc／openLgMenu／closeLgMenu／initLgMenu 与
//     safeInit(initLgMenu) 调用、style.css 的 .lg-menu／.lg-menu-item 规则
//     与三处 --lg-menu-hover 变量、面板内教程与仓库教程里的新建菜单说明，
//     一并删掉；
//   - 搜索框恢复原尺寸（1.4.101 的聚焦展开 420px→560px 会推开旁边元素、
//     回流布局）；导航选中态去掉 translateX(2px)（不在样图里）；
//   - 保留下来的只有玻璃蒙皮与弹簧交互：分段控件滑动滑块（控件内滑动，
//     不回流）、选项卡胶囊选中态（只改背景与圆角，不改尺寸位置）、按钮按压
//     回弹（transform，不回流）、深色玻璃通知（transient 提示）、实面玻璃
//     弹窗与手机抽屉（只换蒙皮，不改位置尺寸）；
//   - 七套主题做进主题切换体系（湖光／落日／深夜／云白／雾蓝／深蓝／石墨，
//     样图「液态玻璃 UI 样图」原值，inspection 36f1447f）：THEMES 扩到十档，
//     顶栏按钮循环＋设置页 radio 卡片直接选，localStorage 键不变
//     （zhexuexi-panel-theme），默认主题仍是玻璃，原有三套保留可切回；
//     每个新主题在 style.css 顶部有完整变量块（浅色底抄玻璃块、深色底抄
//     深色块，只改 --bg 与玻璃变量），另有 body 背景规则（渐变三套是
//     radial 光斑＋linear 渐变，纯色四套直接单色）；玻璃参数全主题共用
//     同一套数值，切换时不变。
//
// 覆盖：静态（版本／CHANGELOG／教程）＋ CSS 七套主题变量块与底色规则／
// 顶栏满宽无胶囊／旧布局件已撤 ＋ JS 十档切换与新建菜单已撤 ＋
// index.html 顶栏与主题 radio 卡片。
// 用法：go test -run Test.*1502 .
package main

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1502 版本号与 VERSION 文件都是 1.4.103。
func TestVersion1502(t *testing.T) {
	if Version != "1.4.103" {
		t.Fatalf("Version 应为 1.4.103，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.103" {
		t.Fatalf("VERSION 文件应为 1.4.103，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1502 CHANGELOG 有 v1.4.103 一节（置顶，在 v1.4.102 之上），
// 写明 1.4.103 的内容（弹窗选、新建、radio）；
// v1.4.102 一节仍在下面，仍提七套主题、布局、液态玻璃（历史不动）；v1.4.101 一节仍在下面，仍提液态玻璃、置顶栏、弹簧（历史不动）。
func TestChangelog1502(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.103") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.103 一节")
	}
	if strings.Index(s, "### v1.4.103") > strings.Index(s, "### v1.4.102") {
		t.Fatal("CHANGELOG.md 里 v1.4.103 一节应在 v1.4.102 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.103"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"弹窗选", "新建", "radio"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.103 一节应提到：%s", want)
		}
	}
	// v1.4.102 一节仍在下面，历史内容不动：仍提 七套主题、布局、液态玻璃。
	sec102 := s[strings.Index(s, "### v1.4.102"):]
	if i := strings.Index(sec102[10:], "\n### v"); i >= 0 {
		sec102 = sec102[:10+i]
	}
	for _, want := range []string{"七套主题", "布局", "液态玻璃"} {
		if !strings.Contains(sec102, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.102 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.102") > strings.Index(s, "### v1.4.101") {
		t.Fatal("CHANGELOG.md 里 v1.4.102 一节应在 v1.4.101 之上（历史）")
	}
	sec101 := s[strings.Index(s, "### v1.4.101"):]
	if i := strings.Index(sec101[10:], "\n### v"); i >= 0 {
		sec101 = sec101[:10+i]
	}
	for _, want := range []string{"液态玻璃", "置顶栏", "弹簧"} {
		if !strings.Contains(sec101, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.101 一节应仍提到：%s", want)
		}
	}
}

// TestTutorialVersion1502 仓库教程的版本现状句是 1.4.103，并提到液态玻璃、
// 七套主题与置顶栏（TUTORIAL.md §1）；“新建」菜单”说法已撤。
func TestTutorialVersion1502(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.103")
	}
	for _, want := range []string{"液态玻璃", "七套主题", "置顶栏"} {
		if !strings.Contains(string(tut), want) {
			t.Fatalf("TUTORIAL.md 应提到：%s", want)
		}
	}
	if strings.Contains(string(tut), "新建」菜单") {
		t.Fatal("TUTORIAL.md 里不应再有“新建」菜单”（1.4.102 已撤该入口）")
	}
}

// TestSevenThemesCSS1502 七套主题的 CSS：每个主题都有完整变量块与 body
// 背景规则；渐变三套的色标与光斑取自样图原值；纯色四套直接单色；
// 深色底主题（深夜／深蓝／石墨）有深色玻璃变量覆写；浅色底主题继承
// :root 的浅色玻璃值。
func TestSevenThemesCSS1502(t *testing.T) {
	cssB, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	css := string(cssB)
	for _, want := range []string{
		`html[data-theme="lake"]{`,
		`--bg:#5aa9e6;`,
		`html[data-theme="sunset"]{`,
		`--bg:#7a3b7a;`,
		`html[data-theme="night"]{`,
		`--bg:#082e63;`,
		`html[data-theme="pure-white"]{`,
		`--bg:#eef1f4;`,
		`html[data-theme="pure-mist"]{`,
		`--bg:#aec6db;`,
		`html[data-theme="pure-navy"]{`,
		`html[data-theme="pure-graphite"]{`,
		`--bg:#232a32;`,
		// 渐变色标（样图舞台原值）。
		`linear-gradient(180deg,#7ec8f7 0%,#a8dcff 28%,#5aa9e6 52%,#2f7fc4 72%,#7fb069 100%)`,
		`linear-gradient(180deg,#2b2350 0%,#7a3b7a 30%,#e2603f 58%,#f2a541 78%,#7a2e4d 100%)`,
		`linear-gradient(180deg,#040a18 0%,#082e63 42%,#0b3d84 68%,#071426 100%)`,
		// 深夜星点与底部金光。
		`radial-gradient(2px 2px at 20% 20%`,
		`rgba(238,195,98,.22)`,
		// 纯色四套直接单色背景。
		`html[data-theme="pure-white"] body{background:#eef1f4`,
		`html[data-theme="pure-mist"] body{background:#aec6db`,
		`html[data-theme="pure-navy"] body{background:#082e63`,
		`html[data-theme="pure-graphite"] body{background:#232a32`,
		// 深色底主题的玻璃变量覆写（与深色主题同款弱白面＋深色实面）。
		`--lg-glass-bg:linear-gradient(135deg, rgba(255,255,255,.20)`,
		`--lg-solid-bg:linear-gradient(180deg, rgba(30,41,59,.94)`,
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("style.css 的七套主题里缺：%s", want)
		}
	}
	// 七个主题块都应出现恰好一次（变量块一次；body 规则另算）。
	for _, th := range []string{"lake", "sunset", "night", "pure-white", "pure-mist", "pure-navy", "pure-graphite"} {
		if n := strings.Count(css, `html[data-theme="`+th+`"]{`); n != 1 {
			t.Fatalf("style.css 里 html[data-theme=%q]{ 应恰好出现 1 次，实际 %d 次", th, n)
		}
	}
}

// TestTopbarFullWidth1502 顶栏恢复 1.4.100 的满宽布局：基础规则仍是
// sticky top:0、高度 60px、padding 0 20px；1.4.102 的覆写只换玻璃蒙皮，
// 不改位置尺寸；悬浮胶囊（margin／圆角 32px／top 12px）与手机胶囊已撤；
// 导航选中态 translateX 已撤；旧 .scrolled 机制仍不在。
func TestTopbarFullWidth1502(t *testing.T) {
	cssB, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	css := string(cssB)
	for _, want := range []string{
		".topbar{\n  height:var(--topbar-h); display:flex; align-items:center; gap:10px; padding:0 20px;",
		"position:sticky; top:0; z-index:20;",
		"background:var(--lg-glass-bg);",
		"backdrop-filter:var(--lg-blur); -webkit-backdrop-filter:var(--lg-blur);",
		"border-bottom:1px solid var(--lg-border);",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("style.css 的顶栏满宽布局里缺：%s", want)
		}
	}
	for _, gone := range []string{
		"margin:12px 16px 0; border-radius:32px; top:12px;",
		"border-radius:22px; margin:8px 10px 0",
		".nav-item.active{transform:translateX(2px)",
		".topbar.scrolled",
		"updateTopbarScrolled",
	} {
		if strings.Contains(css, gone) {
			t.Fatalf("style.css 里不应再有：%s（1.4.102 已撤）", gone)
		}
	}
}

// TestNewMenuRestored1502 「新建」菜单加回来了（1.4.103 从 1.4.101 原样
// 恢复，用户明确要留着）：CSS／JS／HTML 里应有菜单组件、按钮与悬停变量；
// app.js 的 THEMES 是十档。
func TestNewMenuRestored1502(t *testing.T) {
	cssB, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	jsB, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	htmlB, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	for _, want := range []string{
		".lg-menu", ".lg-menu-item", "--lg-menu-hover", "#lg-new-btn",
		"LG_MENU_ITEMS", "lgMenuEl", "lgMenuPosition", "openLgMenu",
		"closeLgMenu", "initLgMenu", "data-lg-goto",
	} {
		if !strings.Contains(string(cssB), want) && !strings.Contains(string(jsB), want) && !strings.Contains(string(htmlB), want) {
			t.Fatalf("CSS／JS／HTML 里应有：%s（1.4.103 已恢复「新建」菜单）", want)
		}
	}
	js := string(jsB)
	if !strings.Contains(js, "const THEMES = ['glass', 'light', 'dark', 'lake', 'sunset', 'night', 'pure-white', 'pure-mist', 'pure-navy', 'pure-graphite']") {
		t.Fatal("app.js 的 THEMES 应是十档（含七套新主题）")
	}
	if !strings.Contains(js, "applyTheme(saved || 'glass')") {
		t.Fatal("initTheme 无保存值时应默认玻璃")
	}
}

// TestSearchSizeRestored1502 搜索框恢复原尺寸：聚焦展开已撤，基础的
// 边框／阴影过渡保留；分段滑块与选项卡胶囊仍在（只改蒙皮与控件内滑动，
// 不回流布局）。
func TestSearchSizeRestored1502(t *testing.T) {
	cssB, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	css := string(cssB)
	if strings.Contains(css, ".list-search:focus{max-width:560px}") {
		t.Fatal("style.css 里不应再有搜索框聚焦展开（1.4.102 已撤）")
	}
	for _, want := range []string{
		".list-search{\n  flex:1; max-width:420px;",
		".stats-thumb{",
		".btn:active,.icon-btn:active{transform:scale(.92)}",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("style.css 里缺：%s", want)
		}
	}
}

// TestThemePicker1502 index.html：顶栏有「新建」按钮（1.4.103 从 1.4.101
// 恢复）；设置页“界面主题”卡片改成当前主题一行＋“点击选择主题”按钮
// （1.4.103：十张 radio 卡已撤，点开弹窗选）；面板内教程页讲清
// 液态玻璃（1.4.102 起）与十套主题、满宽常驻玻璃条。
func TestThemePicker1502(t *testing.T) {
	htmlB, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	html := string(htmlB)
	if strings.Contains(html, `name="ui-theme"`) {
		t.Fatalf("界面主题卡片里不应再有 radio 输入（1.4.103 已改成弹窗选）")
	}
	for _, want := range []string{
		`id="theme-pick-btn"`,
		`点击选择主题`,
		`id="theme-current-label"`,
		`id="theme-current-desc"`,
		`id="lg-new-btn"`,
		`＋ 新建`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("web/index.html 里缺：%s", want)
		}
	}
	if strings.Index(html, `id="lg-new-btn"`) > strings.Index(html, `id="theme-btn"`) {
		t.Fatalf("「新建」按钮应在顶栏主题按钮前面")
	}
	for _, want := range []string{
		`液态玻璃（1.4.102 起）`,
		`满宽常驻玻璃条`,
		`十套主题可选`,
		`换底色不换布局`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("web/index.html 里缺：%s", want)
		}
	}
	for _, gone := range []string{
		`新建」菜单`,
		`常驻玻璃悬浮 pill`,
		`搜索框点一下会弹簧展开`,
		`顶栏滚动后变磨砂悬浮条`,
	} {
		if strings.Contains(html, gone) {
			t.Fatalf("web/index.html 里不应再有：%s（1.4.102 已撤）", gone)
		}
	}
}
