package main

// ---------- v1.4.72：手机版设置页“基础”选项卡横向溢出（公告表撑开 grid） ----------

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1472 版本号与 VERSION 文件都是 1.4.72。
func TestVersion1472(t *testing.T) {
	if Version != "1.4.103" {
		t.Fatalf("Version 应为 1.4.72，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.103" {
		t.Fatalf("VERSION 文件应为 1.4.72，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1472 CHANGELOG 有 v1.4.72 一节（置顶，在 v1.4.71 之上），
// 写明症状、成因、修法与“mock 回空数组漏掉”的教训。
func TestChangelog1472(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.72") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.72 一节")
	}
	if strings.Index(s, "### v1.4.72") > strings.Index(s, "### v1.4.71") {
		t.Fatal("CHANGELOG.md 里 v1.4.72 一节应在 v1.4.71 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.72"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"横向溢出", "公告", "grid", "min-width:0", "空数组", "桌面端", "行高"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.72 一节应提到：%s", want)
		}
	}
}

// TestTutorialVersion1472 仓库教程的版本现状句是 1.4.72。
func TestTutorialVersion1472(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.72")
	}
}

// mobileCSS1472 取 style.css 里 v1.4.72 的手机媒体查询块（文件末尾，
// 从 v1.4.72 注释后的 @media (max-width:640px) 起到文件尾）。
func mobileCSS1472(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	s := string(b)
	i := strings.Index(s, "v1.4.72")
	if i < 0 {
		t.Fatal("style.css 里应有 v1.4.72 注释")
	}
	j := strings.Index(s[i:], "@media (max-width:640px)")
	if j < 0 {
		t.Fatal("style.css 里 v1.4.72 注释后应有 @media (max-width:640px)")
	}
	return s[i+j:]
}

// desktopCSS1472 取 style.css 里 v1.4.71 注释之前的部分（真正的桌面端规则；
// v1.4.71 与 v1.4.72 的两个手机块都在它之后）。
func desktopCSS1472(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	s := string(b)
	i := strings.Index(s, "v1.4.71")
	if i < 0 {
		t.Fatal("style.css 里应有 v1.4.71 注释")
	}
	return s[:i]
}

// TestMobileGridMinWidth1472 手机上 grid 子项 min-width:0，卡片能缩到轨道宽，
// 公告表在 .table-wrap 里横滑；公告表放宽到 680px、预览列给 180px，行高回到两行左右。
func TestMobileGridMinWidth1472(t *testing.T) {
	m := mobileCSS1472(t)
	for _, want := range []string{
		".grid > *{min-width:0}",
		".ann-table-wrap table{min-width:680px}",
		".ann-table-wrap td:nth-child(3){min-width:180px}",
	} {
		if !strings.Contains(m, want) {
			t.Fatalf("style.css 的 v1.4.72 媒体查询块里应有：%s", want)
		}
	}
}

// TestDesktopUnchanged1472 桌面端规则不动：真正的桌面端部分（v1.4.71 注释之前）
// 里不应有 v1.4.72 的手机规则（.grid > *{min-width:0}、公告表 680px），
// 且桌面基线还在（stats-table min-width:0、合并订阅表 900px、.topbar-ip display:flex）。
// v1.4.101 例外：玻璃顶栏平时透明的旧规则已撤（改常驻玻璃条）；v1.4.102
// 顶栏恢复 1.4.100 的满宽布局（悬浮胶囊已撤），桌面端部分不应再有它。
func TestDesktopUnchanged1472(t *testing.T) {
	d := desktopCSS1472(t)
	for _, bad := range []string{
		".grid > *{min-width:0}",
		".ann-table-wrap table{min-width:680px}",
		".ann-table-wrap td:nth-child(3){min-width:180px}",
	} {
		if strings.Contains(d, bad) {
			t.Fatalf("style.css 的桌面端部分不应有 %s（只许在手机媒体查询里）", bad)
		}
	}
	for _, want := range []string{
		"table.stats-table{width:100%;border-collapse:collapse;font-size:14px;margin-top:12px;min-width:0}",
		".indmerged-table-wrap table{min-width:900px}",
		".topbar-ip{display:flex",
	} {
		if !strings.Contains(d, want) {
			t.Fatalf("style.css 的桌面端部分（v1.4.71 注释之前）应仍有：%s", want)
		}
	}
	if strings.Contains(d, "html[data-theme=\"glass\"] .topbar{background:transparent") {
		t.Fatal("1.4.101 已撤玻璃顶栏平时透明规则（改常驻玻璃条，1.4.102 起满宽）")
	}
}

// TestVersionAssertions1472 旧版写死版本断言已同步到 1.4.72：
// panel/*_test.go 里不应再有旧版号的写死版本比较（Version !=／==），
// 也不应再有旧版号的教程版本现状句断言。
// 旧版号字面量拆开写，免得本文件自己含旧版号；报错信息里的旧版号
// （历史注释／旧测试的失败文案）不算没同步，只查断言本身。
func TestVersionAssertions1472(t *testing.T) {
	old := "1.4." + "71"
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读 panel 目录失败：%v", err)
	}
	n := 0
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(e.Name())
		if err != nil {
			t.Fatalf("读 %s 失败：%v", e.Name(), err)
		}
		n++
		for _, ln := range strings.Split(string(b), "\n") {
			if (strings.Contains(ln, "\""+old+"\"") || strings.Contains(ln, "'"+old+"'")) && (strings.Contains(ln, "!=") || strings.Contains(ln, "==")) {
				t.Fatalf("%s 里还有旧版号 %s 的写死版本比较，没同步到 1.4.72：%s", e.Name(), old, strings.TrimSpace(ln))
			}
			if strings.Contains(ln, "面板版本现状以 **"+old+"** 为准") {
				t.Fatalf("%s 里还有旧版号 %s 的教程版本断言，没同步到 1.4.72：%s", e.Name(), old, strings.TrimSpace(ln))
			}
		}
	}
	if n == 0 {
		t.Fatal("panel 目录下应有 *_test.go")
	}
}
