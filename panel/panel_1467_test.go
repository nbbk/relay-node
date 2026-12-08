package main

// ---------- v1.4.70：侧栏底部仓库链接改成四条＋“查看 agent 发布页”改按钮 ----------

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1467 版本号与 VERSION 文件都是 1.4.70。
func TestVersion1467(t *testing.T) {
	if Version != "1.4.93" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.93" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1467 CHANGELOG 有 v1.4.70 一节，写明侧栏仓库链接与发布页按钮。
func TestChangelog1467(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.70") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.70 一节")
	}
	// 只查 v1.4.70 这一节（之后是 v1.4.66），免得旧节里的词蒙混过关。
	sec := s[strings.Index(s, "### v1.4.70"):]
	if i := strings.Index(sec[10:], "### v1.4.66"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"仓库链接", "zhexuexi-node-backend", "zhexuexi-client", "早期停更", "发布页", "按钮"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.70 一节应提到：%s", want)
		}
	}
}

// TestTutorialVersion1467 仓库教程的版本现状句是 1.4.70。
func TestTutorialVersion1467(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.93** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.70")
	}
}

// TestRepoLinksHTML1467 侧栏底部 .repo-links 是四条链接，顺序与文字、地址都
// 对：zhexuexi-panel（中转 + 面板）→ node-backend（后端节点）→
// zhexuexi-client（客户端）→ landing-node（落地节点，早期停更，在最下面）。
// 入站预设下拉与教程里的 landing-node 说的是节点类型预设，不归这里管。
func TestRepoLinksHTML1467(t *testing.T) {
	html, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	s := string(html)
	start := strings.Index(s, `<div class="repo-links">`)
	if start < 0 {
		t.Fatal("index.html 里没有 .repo-links 块")
	}
	end := strings.Index(s[start:], "</div>")
	if end < 0 {
		t.Fatal(".repo-links 块没有找到结尾")
	}
	block := s[start : start+end]
	want := []string{
		`<a href="https://github.com/nbbk/zhexuexi-panel" target="_blank" rel="noopener">zhexuexi-panel（中转 + 面板）</a>`,
		`<a href="https://github.com/nbbk/zhexuexi-node-backend" target="_blank" rel="noopener">nbbk/zhexuexi-node-backend（后端节点）</a>`,
		`<a href="https://github.com/nbbk/zhexuexi-client" target="_blank" rel="noopener">zhexuexi-client（客户端）</a>`,
		`<a href="https://github.com/nbbk/landing-node" target="_blank" rel="noopener">landing-node（落地节点，早期停更）</a>`,
	}
	last := -1
	for _, w := range want {
		i := strings.Index(block, w)
		if i < 0 {
			t.Fatalf(".repo-links 里应有：%s", w)
		}
		if i <= last {
			t.Fatalf(".repo-links 链接顺序不对：%s 应在前一条之后", w)
		}
		last = i
	}
	if strings.Count(block, "<a ") != 4 {
		t.Fatalf(".repo-links 里应正好 4 条链接，实际 %d", strings.Count(block, "<a "))
	}
	if strings.Contains(block, "二选一") {
		t.Fatal(".repo-links 里不应再有“二选一”备注（已改成“早期停更”）")
	}
}

// TestAgentReleaseButtonHTML1467 “查看 agent 发布页”是按钮样式
// （btn secondary sm，与侧栏“收起导航”“退出登录”同款），文字、地址、
// 新窗口打开都不变；目标版本输入框与保存按钮原样保留。
func TestAgentReleaseButtonHTML1467(t *testing.T) {
	html, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	s := string(html)
	cardStart := strings.Index(s, "目标 agent 版本</h3>")
	if cardStart < 0 {
		t.Fatal("index.html 里没有“目标 agent 版本”卡片")
	}
	cardEnd := strings.Index(s[cardStart:], "</div>\n          </div>")
	if cardEnd < 0 {
		t.Fatal("目标 agent 版本卡片没有找到结尾")
	}
	card := s[cardStart : cardStart+cardEnd]
	link := `<a href="https://github.com/nbbk/zhexuexi-node-backend/releases" target="_blank" rel="noopener" class="btn secondary sm">查看 agent 发布页</a>`
	if !strings.Contains(card, link) {
		t.Fatal("卡片里“查看 agent 发布页”应是按钮样式（btn secondary sm），文字、地址、新窗口打开不变")
	}
	if strings.Contains(card, `class="small">查看 agent 发布页`) {
		t.Fatal("“查看 agent 发布页”不应再是纯文字链接（class=\"small\"）")
	}
	if !strings.Contains(card, `id="agent-latest-version"`) || !strings.Contains(card, "最新版本：") {
		t.Fatal("“最新版本：”行与 #agent-latest-version 应原样保留")
	}
	if !strings.Contains(card, `id="agent-target-version"`) || !strings.Contains(card, `id="agent-target-save"`) {
		t.Fatal("目标版本输入框与保存按钮应原样保留")
	}
}
