// ---------- v1.4.101：苹果液态玻璃 UI（历史口径，1.4.102 起已改） ----------
//
// 背景（用户 2026-12-10 拍板）：样图「液态玻璃 UI 样图」即规格，目标效果就是
// 样图里置顶栏（底色切换栏）的折射效果——常驻玻璃＋吸顶，模糊与透明度不随
// 滚动变，内容从栏下滚过时被糊成柔和色块；不用管以前的玻璃效果，怎么做由
// 助手定、要最终效果。
//
// 1.4.101 的做法（只改视觉与交互，不改任何现有功能与业务逻辑）：
//   - 置顶栏改常驻玻璃悬浮胶囊（白面渐变 .62/.22/.12＋blur 22px saturate 185%，
//     圆角 32px、吸顶 top 12px、margin 12px 16px 0）；旧 .scrolled 滚动切换
//     机制（平时透明、滚动后变 0.92 磨砂条）废止，app.js 的 updateTopbarScrolled
//     与 CSS 的 .scrolled 规则一并删掉；
//   - 卡片／列表行／表格包／统计小卡／登录卡／二维码框换同一套玻璃面；
//   - 弹窗／行内提示框／「新建」菜单／手机抽屉用更实的玻璃面（白面 .94/.90
//     下限＋blur 48px），一律 body 级 fixed 顶层浮层，绝不嵌进带模糊的祖先容器；
//   - 右上新增「新建」菜单（.lg-menu，弹簧弹出：添加落地、入网新节点、
//     新建订阅用户、生成分发订阅，点一项跳到对应页）；
//   - 搜索框聚焦时弹簧展开（420px→560px）；统计三段式切换加滑动滑块
//     （.stats-thumb 按选中按钮定位）；选项卡选中态改圆角胶囊；按钮按压回弹；
//   - 通知（toast）改深色玻璃＋弹簧滑入；玻璃参数按明暗底色走变量适配，
//     深色主题用弱白面＋深色实面；底色沿用现有三主题，不新增壁纸切换器。
//
// 1.4.102 起（用户 2026-12-10 23:41–23:51 真机差评：布局变了、玻璃效果没
// 出来、七套主题没做）：保持原来布局不变，只改主题 UI 设计与交互——顶栏
// 恢复 1.4.100 的满宽布局（悬浮胶囊已撤），「新建」菜单已撤（不在原来布局
// 里，以后另立一件事再做），搜索框恢复原尺寸（聚焦展开会推开旁边元素），
// 导航选中态去掉 translateX(2px)；七套主题（湖光／落日／深夜／云白／雾蓝／
// 深蓝／石墨）做进主题切换体系，默认主题不动、原有三套保留。本文件是
// 1.4.101 的历史断言，随 1.4.102 改口径：版本号跟到 1.4.102，CHANGELOG／
// 教程跟到新版，CSS／JS／HTML 断言改成“旧布局件已撤、新主题在”。
//
// 覆盖：静态（版本／CHANGELOG／教程）＋ CSS 玻璃参数／结构／动效断言 ＋
// JS 分段滑块锚点（新建菜单已撤，断言其不存在）＋ index.html 顶栏与面板内教程。
// 用法：go test -run Test.*1501 .
package main

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1501 版本号与 VERSION 文件都是 1.4.102（1.4.101 的历史断言
// 已随 1.4.102 改口径，锁当前版本）。
func TestVersion1501(t *testing.T) {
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

// TestChangelog1501 CHANGELOG 有 v1.4.103 一节（置顶，在 v1.4.102 之上），
// 写明 1.4.103 的内容（弹窗选、新建、radio）；
// v1.4.102 一节仍在下面，仍提七套主题、布局、液态玻璃（历史不动）；v1.4.101 一节仍在下面，仍提液态玻璃、置顶栏、弹簧（历史不动）。
func TestChangelog1501(t *testing.T) {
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
	// v1.4.101 一节仍在下面，历史内容不动：仍提液态玻璃、置顶栏、弹簧。
	sec101 := s[strings.Index(s, "### v1.4.101"):]
	if i := strings.Index(sec101[10:], "\n### v"); i >= 0 {
		sec101 = sec101[:10+i]
	}
	for _, want := range []string{"液态玻璃", "置顶栏", "弹簧"} {
		if !strings.Contains(sec101, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.101 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.101") > strings.Index(s, "### v1.4.100") {
		t.Fatal("CHANGELOG.md 里 v1.4.101 一节应在 v1.4.100 之上（历史）")
	}
	sec100 := s[strings.Index(s, "### v1.4.100"):]
	if i := strings.Index(sec100[10:], "\n### v"); i >= 0 {
		sec100 = sec100[:10+i]
	}
	for _, want := range []string{"C 链接", "上游孪生", "upstream_twin_of"} {
		if !strings.Contains(sec100, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.100 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.100") > strings.Index(s, "### v1.4.99") {
		t.Fatal("CHANGELOG.md 里 v1.4.100 一节应在 v1.4.99 之上（历史）")
	}
	sec99 := s[strings.Index(s, "### v1.4.99"):]
	if i := strings.Index(sec99[10:], "\n### v"); i >= 0 {
		sec99 = sec99[:10+i]
	}
	for _, want := range []string{"出口 IP 版本", "上游能力探测", "egress_ip_version"} {
		if !strings.Contains(sec99, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.99 一节应仍提到：%s", want)
		}
	}
}

// TestTutorialVersion1501 仓库教程的版本现状句是 1.4.103，并提到液态玻璃、
// 七套主题与置顶栏（TUTORIAL.md §1）；1.4.101 的“新建」菜单”说法已撤，
// 教程里不应再拿它当界面说明。
func TestTutorialVersion1501(t *testing.T) {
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

// TestLiquidGlassCSS1501 液态玻璃 CSS（1.4.102 口径）：两套玻璃原语＋弹簧
// 曲线＋满宽常驻玻璃顶栏＋弹窗实面＋toast＋分段滑块＋选项卡胶囊＋按压回弹＋
// reduced-motion＋七套主题变量块与底色规则；旧布局件已撤：悬浮胶囊、
// 「新建」菜单、搜索展开、手机胶囊、导航 translateX；旧 .scrolled 机制仍不在。
func TestLiquidGlassCSS1501(t *testing.T) {
	cssB, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	css := string(cssB)
	for _, want := range []string{
		"--spring:cubic-bezier(.34,1.56,.64,1)",
		"--lg-glass-bg:linear-gradient(135deg, rgba(255,255,255,.62), rgba(255,255,255,.22) 42%, rgba(255,255,255,.12))",
		"--lg-blur:blur(22px) saturate(185%)",
		"--lg-solid-bg:linear-gradient(180deg, rgba(255,255,255,.94), rgba(246,250,254,.90))",
		"--lg-solid-blur:blur(48px) saturate(190%) brightness(1.05)",
		"background:rgba(17,24,39,.78)",
		".stats-thumb{",
		"background:linear-gradient(135deg,#2b7de9,#0b4da2)",
		".btn:active,.icon-btn:active{transform:scale(.92)}",
		"@media (prefers-reduced-motion: reduce)",
		"--lg-glass-bg:linear-gradient(135deg, rgba(255,255,255,.20)",
		"--lg-solid-bg:linear-gradient(180deg, rgba(30,41,59,.94)",
		`html[data-theme="lake"]{`,
		`html[data-theme="sunset"]{`,
		`html[data-theme="night"]{`,
		`html[data-theme="pure-white"]{`,
		`html[data-theme="pure-mist"]{`,
		`html[data-theme="pure-navy"]{`,
		`html[data-theme="pure-graphite"]{`,
		`html[data-theme="lake"] body{background:radial-gradient(600px 260px at 18% 8%`,
		`html[data-theme="sunset"] body{background:radial-gradient(420px 220px at 70% 38%`,
		`html[data-theme="night"] body{background:radial-gradient(500px 240px at 80% 6%`,
		`html[data-theme="pure-white"] body{background:#eef1f4`,
		`html[data-theme="pure-mist"] body{background:#aec6db`,
		`html[data-theme="pure-navy"] body{background:#082e63`,
		`html[data-theme="pure-graphite"] body{background:#232a32`,
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("style.css 的液态玻璃一节里缺：%s", want)
		}
	}
	// 1.4.102 已撤的布局件：悬浮胶囊、搜索展开、手机胶囊、
	// 导航 translateX；旧 .scrolled 机制仍不在。
	// 注意：「新建」菜单不在此列——1.4.103 已把它加回来（见下面）。
	for _, gone := range []string{
		"margin:12px 16px 0; border-radius:32px; top:12px;",
		".list-search:focus{max-width:560px}",
		"border-radius:22px; margin:8px 10px 0",
		".nav-item.active{transform:translateX(2px)",
		".topbar.scrolled",
		"updateTopbarScrolled",
	} {
		if strings.Contains(css, gone) {
			t.Fatalf("style.css 里不应再有：%s（1.4.102 已撤）", gone)
		}
	}
	// 1.4.103：「新建」菜单加回来（从 1.4.101 原样恢复）：菜单规则、
	// 悬停变量与手机端隐藏规则都在。
	for _, want := range []string{
		".lg-menu{",
		".lg-menu-item",
		"--lg-menu-hover",
		"#lg-new-btn{display:none}",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("style.css 里应有（1.4.103 已恢复「新建」菜单）：%s", want)
		}
	}
}

// TestLiquidGlassJS1501 液态玻璃 JS（1.4.103 口径）：分段滑块
// （stats-thumb／positionStatsThumb）仍在；新建菜单组件（LG_MENU_ITEMS／
// open／close／定位／Esc／启动绑定）已加回来（1.4.103 从 1.4.101 恢复）；
// 旧 updateTopbarScrolled 仍不在。
func TestLiquidGlassJS1501(t *testing.T) {
	jsB, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	js := string(jsB)
	for _, want := range []string{
		"<span class=\"stats-thumb\" aria-hidden=\"true\"></span>",
		"function positionStatsThumb(root)",
		"statsThumbResizeWired",
		"thumb.style.left = act.offsetLeft + 'px'",
		"thumb.style.width = act.offsetWidth + 'px'",
		"'lake', 'sunset', 'night', 'pure-white', 'pure-mist', 'pure-navy', 'pure-graphite'",
		"const LG_MENU_ITEMS = [",
		"function lgMenuEl()",
		"function lgMenuPosition()",
		"function openLgMenu()",
		"function closeLgMenu()",
		"function initLgMenu()",
		"safeInit(initLgMenu)",
		"data-lg-goto",
		"className = 'lg-menu'",
		"lg-new-btn",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 的液态玻璃一节里缺：%s", want)
		}
	}
	for _, gone := range []string{
		"updateTopbarScrolled",
		"classList.toggle('scrolled'",
	} {
		if strings.Contains(js, gone) {
			t.Fatalf("app.js 里不应再有：%s（1.4.102 已撤）", gone)
		}
	}
}

// TestLiquidGlassHTML1501 index.html（1.4.103 口径）：顶栏有「新建」按钮
// （1.4.103 从 1.4.101 恢复）；面板内教程页快速上手一节讲清液态玻璃
// （1.4.102 起）与七套主题，顶栏是满宽常驻玻璃条；设置页主题选项已改成
// 弹窗选（radio 卡片的 data-theme 不在静态 HTML 里，选项在 app.js 的
// THEME_DESCS 里）。
func TestLiquidGlassHTML1501(t *testing.T) {
	htmlB, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	html := string(htmlB)
	for _, want := range []string{
		`液态玻璃（1.4.102 起）`,
		`满宽常驻玻璃条`,
		`十套主题可选`,
		`id="lg-new-btn"`,
		`＋ 新建`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("web/index.html 里缺：%s", want)
		}
	}
	for _, gone := range []string{
		`新建」菜单（弹簧弹出`,
		`常驻玻璃悬浮 pill`,
		`搜索框点一下会弹簧展开`,
		`顶栏滚动后变磨砂悬浮条`,
	} {
		if strings.Contains(html, gone) {
			t.Fatalf("web/index.html 里不应再有：%s（1.4.102 已撤）", gone)
		}
	}
}
