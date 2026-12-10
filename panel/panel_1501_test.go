// ---------- v1.4.101：苹果液态玻璃 UI ----------
//
// 背景（用户 2026-12-10 拍板）：样图「液态玻璃 UI 样图」即规格，目标效果就是
// 样图里置顶栏（底色切换栏）的折射效果——常驻玻璃＋吸顶，模糊与透明度不随
// 滚动变，内容从栏下滚过时被糊成柔和色块；不用管以前的玻璃效果，怎么做由
// 助手定、要最终效果。
//
// 修法（只改视觉与交互，不改任何现有功能与业务逻辑）：
//   - 置顶栏改常驻玻璃悬浮胶囊（白面渐变 .62/.22/.12＋blur 22px saturate 185%，
//     圆角 32px、吸顶 top 12px、margin 12px 16px 0）；旧 .scrolled 滚动切换
//     机制（平时透明、滚动后变 0.92 磨砂条）废止，app.js 的 updateTopbarScrolled
//     与 CSS 的 .scrolled 规则一并删掉；锁旧值的 panel_1437／1438／1471 测试
//     已随本版改断言；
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
// 覆盖：静态（版本／CHANGELOG／教程）＋ CSS 玻璃参数／结构／动效断言 ＋
// JS 菜单组件／分段滑块／搜索展开锚点 ＋ index.html 顶栏按钮与面板内教程。
// 用法：go test -run Test.*1501 .
package main

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1501 版本号与 VERSION 文件都是 1.4.101。
func TestVersion1501(t *testing.T) {
	if Version != "1.4.101" {
		t.Fatalf("Version 应为 1.4.101，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.101" {
		t.Fatalf("VERSION 文件应为 1.4.101，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1501 CHANGELOG 有 v1.4.101 一节（置顶，在 v1.4.100 之上），
// 写明 1.4.101 的内容（液态玻璃、置顶栏、弹簧）；
// v1.4.100 一节仍在下面，仍提 C 链接、上游孪生、upstream_twin_of（历史不动）。
func TestChangelog1501(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.101") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.101 一节")
	}
	if strings.Index(s, "### v1.4.101") > strings.Index(s, "### v1.4.100") {
		t.Fatal("CHANGELOG.md 里 v1.4.101 一节应在 v1.4.100 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.101"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"液态玻璃", "置顶栏", "弹簧"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.101 一节应提到：%s", want)
		}
	}
	// v1.4.100 一节仍在下面，历史内容不动：仍提 C 链接、上游孪生、upstream_twin_of。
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

// TestTutorialVersion1501 仓库教程的版本现状句是 1.4.101，并提到液态玻璃
// 与右上「新建」菜单（TUTORIAL.md §1）。
func TestTutorialVersion1501(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.101** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.101")
	}
	for _, want := range []string{"液态玻璃", "新建」菜单", "置顶栏"} {
		if !strings.Contains(string(tut), want) {
			t.Fatalf("TUTORIAL.md 应提到：%s", want)
		}
	}
}

// TestLiquidGlassCSS1501 液态玻璃 CSS：两套玻璃原语＋弹簧曲线＋置顶栏胶囊＋
// 弹窗／菜单实面＋toast＋搜索展开＋分段滑块＋选项卡胶囊＋按压回弹＋
// reduced-motion＋手机档；旧 .scrolled 机制已不在。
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
		"margin:12px 16px 0; border-radius:32px; top:12px;",
		".lg-menu{",
		"position:fixed; z-index:200; width:218px; border-radius:20px;",
		".lg-menu.open{opacity:1; transform:none; pointer-events:auto}",
		".lg-menu-item:hover{background:var(--lg-menu-hover)}",
		"background:rgba(17,24,39,.78)",
		".list-search:focus{max-width:560px}",
		".stats-thumb{",
		"background:linear-gradient(135deg,#2b7de9,#0b4da2)",
		".btn:active,.icon-btn:active{transform:scale(.92)}",
		"@media (prefers-reduced-motion: reduce)",
		"border-radius:22px; margin:8px 10px 0",
		"#lg-new-btn{display:none}",
		"--lg-glass-bg:linear-gradient(135deg, rgba(255,255,255,.20)",
		"--lg-solid-bg:linear-gradient(180deg, rgba(30,41,59,.94)",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("style.css 的液态玻璃一节里缺：%s", want)
		}
	}
	// 旧机制已撤：CSS 里不应再有 .scrolled 规则与 updateTopbarScrolled。
	if strings.Contains(css, ".topbar.scrolled") {
		t.Fatal("style.css 里不应再有 .topbar.scrolled（1.4.101 已废止 .scrolled 机制）")
	}
	if strings.Contains(css, "updateTopbarScrolled") {
		t.Fatal("style.css 的注释里不应再提 updateTopbarScrolled（机制已删，注释应改口径）")
	}
}

// TestLiquidGlassJS1501 液态玻璃 JS：新建菜单组件（LG_MENU_ITEMS／open／close／
// 定位／Esc／外部关闭／启动绑定）与分段滑块（stats-thumb／positionStatsThumb）；
// 旧 updateTopbarScrolled 已不在。
func TestLiquidGlassJS1501(t *testing.T) {
	jsB, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	js := string(jsB)
	for _, want := range []string{
		"const LG_MENU_ITEMS = [",
		"function lgMenuEl()",
		"function lgMenuPosition()",
		"function openLgMenu()",
		"function closeLgMenu()",
		"function initLgMenu()",
		"safeInit(initLgMenu)",
		"data-lg-goto",
		"m.className = 'lg-menu'",
		"classList.add('open')",
		"<span class=\"stats-thumb\" aria-hidden=\"true\"></span>",
		"function positionStatsThumb(root)",
		"statsThumbResizeWired",
		"thumb.style.left = act.offsetLeft + 'px'",
		"thumb.style.width = act.offsetWidth + 'px'",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 的液态玻璃一节里缺：%s", want)
		}
	}
	if strings.Contains(js, "updateTopbarScrolled") || strings.Contains(js, "classList.toggle('scrolled'") {
		t.Fatal("app.js 里不应再有 updateTopbarScrolled（1.4.101 已废止 .scrolled 机制）")
	}
}

// TestLiquidGlassHTML1501 index.html：顶栏有「新建」按钮（桌面端显示、带
// aria-haspopup），面板内教程页快速上手一节讲清液态玻璃与新建菜单。
func TestLiquidGlassHTML1501(t *testing.T) {
	htmlB, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	html := string(htmlB)
	for _, want := range []string{
		`id="lg-new-btn"`,
		`aria-haspopup="true"`,
		`＋ 新建`,
		`液态玻璃（1.4.101 起）`,
		`新建」菜单（弹簧弹出`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("web/index.html 里缺：%s", want)
		}
	}
}
