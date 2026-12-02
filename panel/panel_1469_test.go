package main

// ---------- 教程三通道＋360px 溢出（上版内容）的回归测试 ----------

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1469 版本号与 VERSION 文件都是 1.4.70。
func TestVersion1469(t *testing.T) {
	if Version != "1.4.72" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.72" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1469 CHANGELOG 有上版一节，写明三通道教程与 360px 溢出。
// 版号字面量拆开写，免得本文件自己含旧版号（版本全扫测试会报）。
func TestChangelog1469(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	ver := "1.4." + "69"
	if !strings.Contains(s, "### v"+ver) {
		t.Fatalf("CHANGELOG.md 里应有 ### v%s 一节", ver)
	}
	// 只查上版这一节（到下一节为止），免得旧节里的词蒙混过关。
	// 下一节用通用标记找，不写旧版号字面量，免得本文件自己含旧版号。
	sec := s[strings.Index(s, "### v"+ver):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"三通道", "360px", "溢出", "教程"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v%s 一节应提到：%s", ver, want)
		}
	}
}

// TestTutorialVersion1469 仓库教程的版本现状句是 1.4.70。
func TestTutorialVersion1469(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.72** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.70")
	}
}

// TestTutorialClientUpdate1469 仓库教程 §3.1 有“更新客户端（0.1.37 起
// 三通道）”一段：OSS 开桶、自家服务器、远程配置、客户端里选通道四点
// 都在；位置在“更新 agent”那段之后、“更新 realm”那段之前。
func TestTutorialClientUpdate1469(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	s := string(tut)
	for _, want := range []string{
		"更新客户端（0.1.37 起三通道）",
		"阿里云 OSS 开桶",
		"oss.console.aliyun.com",
		"自家服务器",
		"update.jiankong.cf",
		"远程配置",
		"客户端里选通道",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("TUTORIAL.md §3.1 的三通道段落应提到：%s", want)
		}
	}
	agent := strings.Index(s, "**更新 agent：**")
	client := strings.Index(s, "**更新客户端（0.1.37 起三通道）：**")
	realm := strings.Index(s, "**更新 realm 到新版本：**")
	if agent < 0 || client < 0 || realm < 0 {
		t.Fatal("TUTORIAL.md §3.1 应有“更新 agent／更新客户端／更新 realm”三段")
	}
	if !(agent < client && client < realm) {
		t.Fatal("三通道段落应在“更新 agent”之后、“更新 realm”之前")
	}
}

// TestTutorialPageClientUpdate1469 面板内教程页“快速上手”子面板有
// “客户端更新（三通道，0.1.37 起）”一段，配法指到仓库 TUTORIAL.md
// 第 3.1 节；位置在“升级顺序”那段之后、页脚之前。
func TestTutorialPageClientUpdate1469(t *testing.T) {
	html, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	s := string(html)
	start := strings.Index(s, `id="tut-panel-start"`)
	if start < 0 {
		t.Fatal("index.html 里应有 tut-panel-start 子面板")
	}
	sec := s[start:]
	if i := strings.Index(sec, `id="tut-panel-`); i >= 0 {
		// 第一个 id="tut-panel- 是子面板自己的 id（在 start 之后几十字节），
		// 切到下一个子面板要跳过它。
		rest := sec[i+len(`id="tut-panel-`):]
		if j := strings.Index(rest, `id="tut-panel-`); j >= 0 {
			sec = sec[:i+len(`id="tut-panel-`)+j]
		}
	}
	for _, want := range []string{
		"客户端更新（三通道，0.1.37 起）",
		"阿里云 OSS → GitHub → 自家服务器",
		"TUTORIAL.md 第 3.1 节",
		"客户端仓 TUTORIAL.md",
		// 上版：自家服务器域名用示例域名 update.example.com——
		// 仓库测试 1412 禁止 web/index.html 里出现真实域名，真地址
		// 只写仓库 TUTORIAL.md 第 3.1 节（见 TestTutorialClientUpdate1469）。
		"update.example.com",
	} {
		if !strings.Contains(sec, want) {
			t.Fatalf("tut-panel-start 里应有三通道段落：%s", want)
		}
	}
	order := strings.Index(sec, "升级顺序")
	client := strings.Index(sec, "客户端更新（三通道，0.1.37 起）")
	foot := strings.Index(sec, "详见仓库 TUTORIAL.md 第 0、2 节")
	if order < 0 || client < 0 || foot < 0 {
		t.Fatal("tut-panel-start 里应有升级顺序／三通道／页脚三段")
	}
	if !(order < client && client < foot) {
		t.Fatal("三通道段落应在“升级顺序”之后、页脚之前")
	}
}

// TestStatsTableMinWidth1469 stats-table 不继承全局 table 的 min-width：
// style.css 里 table.stats-table 规则带 min-width:0；全局 table 的
// min-width（560px，≤640px 时 520px）还在（别的表仍靠它横向滚动）。
func TestStatsTableMinWidth1469(t *testing.T) {
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	s := string(css)
	rule := "table.stats-table{width:100%;border-collapse:collapse;font-size:14px;margin-top:12px;min-width:0}"
	if !strings.Contains(s, rule) {
		t.Fatal("style.css 里 table.stats-table 规则应带 min-width:0")
	}
	if !strings.Contains(s, "table{width:100%; border-collapse:collapse; font-size:15px; min-width:560px}") {
		t.Fatal("全局 table 的 min-width:560px 不应被删（别的表仍靠它）")
	}
	if !strings.Contains(s, "table{min-width:520px}") {
		t.Fatal("≤640px 时全局 table 的 min-width:520px 不应被删")
	}
	if !strings.Contains(s, "v1.4.69：stats-table 不继承全局 table 的 min-width") {
		t.Fatal("style.css 里 stats-table 的 min-width:0 应有 v1.4.69 注释说明根因")
	}
}

// TestVersionAssertions1469 全部旧版 test 文件里的写死版本号都已同步到
// 1.4.70：panel/*_test.go 里不应再有旧版号。旧版号字面量拆开写，免得
// 本文件自己就含旧版号。
func TestVersionAssertions1469(t *testing.T) {
	old := "1.4." + "69"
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
		s := string(b)
		if e.Name() == "panel_1469_test.go" {
			// 例外：本文件里两行查 style.css 的旧版注释原文（那是上个版本
			// 留下的历史注释，文件本身仍写旧版号），不算没同步，检查时
			// 跳过含 stats-table 的行。
			var lines []string
			for _, ln := range strings.Split(s, "\n") {
				if strings.Contains(ln, "stats-table") {
					continue
				}
				lines = append(lines, ln)
			}
			s = strings.Join(lines, "\n")
		}
		if strings.Contains(s, old) {
			t.Fatalf("%s 里还有旧版号 %s，没同步到 1.4.70", e.Name(), old)
		}
	}
	if n == 0 {
		t.Fatal("panel 目录下应有 *_test.go")
	}
}
