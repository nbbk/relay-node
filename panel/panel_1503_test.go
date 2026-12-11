// ---------- v1.4.103：主题选择改弹窗＋右上「新建」按钮加回来 ----------
//
// 背景（用户 2026-12-11 09:11、09:13 两句话）：①设置页“界面主题”十张
// radio 卡太占地方，改成点击弹窗选主题；②右上「新建」按钮要留着
// （1.4.102 按“保持原来布局”撤掉它，用户明确说要留着，以最新指令为准
// 恢复，1.4.101 的实现原样拿回）。
//
// 修法（只改主题选择这一处交互与新建入口，不动主题本身、不动其他设置项、
// 不动布局）：
//   - 设置页“界面主题”卡片改成当前主题一行（当前主题名＋一句话描述）＋
//     “点击选择主题”按钮；点按钮用统一 openModal 弹出主题选择弹窗，十个
//     主题选项沿用原来每项的 emoji 标题＋描述（app.js 新增 THEME_DESCS），
//     当前主题标 selected；点一项立即生效（applyTheme＋localStorage，与
//     顶栏循环按钮同一键），同步顶栏按钮文案，然后 closeModal 回到设置页；
//     弹窗走统一规矩（body 级 fixed 顶层浮层、实面玻璃，×／点遮罩／Esc 关
//     闭；关闭只关弹窗，不跳页面）；设置页的 radio 输入全部撤掉，不留两套；
//     顶栏循环切换按钮不动；
//   - 右上「新建」按钮加回顶栏（主题按钮与刷新按钮旁边）：从 1.4.101 原样
//     拿回 #lg-new-btn、LG_MENU_ITEMS 与菜单创建／定位／打开／关闭／初始
//     化函数、.lg-menu／.lg-menu-item 规则与 --lg-menu-hover 变量（浅色档
//     与深色档各一份，深色底新主题夜／深蓝／石墨各补一份）；菜单四项不变
//     （添加落地、入网新节点、新建订阅用户、生成分发订阅，全是现有页面入
//     口，点一项跳对应页面）；定位按按钮自身 rect 锚到按钮下方，1.4.101
//     悬浮胶囊顶栏与 1.4.102 满宽顶栏都适用，定位逻辑不用改；手机端
//     （≤640px）按钮隐藏（1.4.101 原样，顶栏只留汉堡／标题／主题／刷新）；
//   - 教程同步：CHANGELOG.md 置顶 v1.4.103 一节；TUTORIAL.md 版本现状句
//     改 1.4.103、主题段改弹窗口径；面板内教程页同口径。
//
// 覆盖：静态（版本／CHANGELOG／教程）＋ 主题弹窗（HTML／JS／CSS 锚点）＋
// 新建菜单（HTML／JS／CSS 锚点）。
// 用法：go test -run Test.*1503 .
package main

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1503 版本号与 VERSION 文件都是 1.4.103。
func TestVersion1503(t *testing.T) {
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

// TestChangelog1503 CHANGELOG 有 v1.4.103 一节（置顶，在 v1.4.102 之上），
// 写明 1.4.103 的内容（主题弹窗、新建按钮）；v1.4.102 一节仍在下面，仍提
// 七套主题、布局、液态玻璃（历史不动）；v1.4.101 一节仍在下面，仍提
// 液态玻璃、置顶栏、弹簧（历史不动）。
func TestChangelog1503(t *testing.T) {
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
	// v1.4.102 一节仍在下面，历史内容不动：仍提七套主题、布局、液态玻璃。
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
}

// TestTutorialVersion1503 仓库教程的版本现状句是 1.4.103，并提到液态玻璃、
// 七套主题与置顶栏（TUTORIAL.md §1）；版本现状句写清 1.4.103 的两件事
// （主题弹窗选、新建按钮加回来）。
func TestTutorialVersion1503(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.103")
	}
	for _, want := range []string{"液态玻璃", "七套主题", "置顶栏", "点开弹窗选", "新建」按钮加回来"} {
		if !strings.Contains(string(tut), want) {
			t.Fatalf("TUTORIAL.md 应提到：%s", want)
		}
	}
}

// TestThemePicker1503 主题选择改弹窗：设置页卡片只有当前主题一行＋
// “点击选择主题”按钮，没有 radio 输入；十个主题选项在 app.js 的
// THEME_DESCS 里（沿用原来每项的描述），openThemePicker 用统一 openModal
// 弹出来，syncThemeCard 同步当前主题行；CSS 有当前主题行与弹窗选项样式。
func TestThemePicker1503(t *testing.T) {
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
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("web/index.html 里缺：%s", want)
		}
	}
	jsB, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	js := string(jsB)
	for _, want := range []string{"openThemePicker", "THEME_DESCS", "syncThemeCard", "openModal"} {
		if !strings.Contains(js, want) {
			t.Fatalf("web/app.js 里缺：%s", want)
		}
	}
	if strings.Contains(js, "syncThemeRadios") || strings.Contains(js, `input[name="ui-theme"]`) {
		t.Fatalf("web/app.js 里不应再有 syncThemeRadios／ui-theme radio（1.4.103 已撤）")
	}
	for _, v := range []string{"glass", "light", "dark", "lake", "sunset", "night", "pure-white", "pure-mist", "pure-navy", "pure-graphite"} {
		if !strings.Contains(js, v+": '") && !strings.Contains(js, v+"': '") {
			t.Fatalf("THEME_DESCS 里缺 %s 主题", v)
		}
	}
	cssB, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	css := string(cssB)
	for _, want := range []string{".theme-current{", ".theme-opt{"} {
		if !strings.Contains(css, want) {
			t.Fatalf("web/style.css 里缺：%s", want)
		}
	}
}

// TestNewMenu1503 右上「新建」按钮加回来：顶栏主题按钮前面有 #lg-new-btn；
// app.js 有菜单项数组与创建／定位／打开／关闭／初始化函数及启动绑定；
// style.css 有菜单规则、悬停变量与手机端隐藏规则。
func TestNewMenu1503(t *testing.T) {
	htmlB, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	html := string(htmlB)
	if !strings.Contains(html, `id="lg-new-btn"`) || !strings.Contains(html, `＋ 新建`) {
		t.Fatalf("顶栏应有「＋ 新建」按钮（id=lg-new-btn）")
	}
	if strings.Index(html, `id="lg-new-btn"`) > strings.Index(html, `id="theme-btn"`) {
		t.Fatalf("「新建」按钮应在顶栏主题按钮前面")
	}
	jsB, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	js := string(jsB)
	for _, want := range []string{
		"LG_MENU_ITEMS", "lgMenuEl", "lgMenuPosition", "lgMenuEsc",
		"openLgMenu", "closeLgMenu", "initLgMenu", "safeInit(initLgMenu)",
		"添加落地", "入网新节点", "新建订阅用户", "生成分发订阅",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("web/app.js 里缺：%s", want)
		}
	}
	cssB, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	css := string(cssB)
	for _, want := range []string{
		".lg-menu{", ".lg-menu-item{", ".lg-menu-item:hover",
		"--lg-menu-hover:rgba(11,77,162,.09);",
		"--lg-menu-hover:rgba(255,255,255,.10);",
		"#lg-new-btn{display:none}",
		".topbar,.card,.modal,.lg-menu,",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("web/style.css 里缺：%s", want)
		}
	}
}
