package main

// ---------- v1.4.60：修节点页“节点统计”子选项卡点开全是空白 ----------
//
// 根因（1.4.59 真机验出、主代理用 Python HTML 解析核实）：index.html 里
// #nodes-panel-stats 嵌套在 #nodes-panel-certs 里面——证书面板的 div
// （第 313 行打开）在统计面板打开之前没有闭合。showNodesTab('stats')
// 把证书父面板藏起来时，统计子面板跟着一起不可见，内容区全是空白，
// 连“加载中…”都看不见。JS 逻辑本身没错（loadNodeStats、renderNodeStats、
// showNodesTab 都在），纯粹是 HTML 嵌套错（同 1.4.41 那类 </div> 问题）。
//
// 修法：证书面板的 </div> 补在统计面板打开之前（#node-certs-card 闭合后
// 立即闭合 #nodes-panel-certs），并去掉尾部多余的一处 </div>，div 总数
// 不变；四个 #nodes-panel-*（backend／relay／certs／stats）成为同级
// 兄弟节点，共用父级 div.card.nodes-shell。解析器核实见 160-changes.md。
//
// 教训：1.4.59 的 jsdom 只测了 innerHTML 有内容、没测可见性，嵌套的
// 面板 innerHTML 照样有内容，所以漏过去了。本版补 jsdom 可见性回归
// 测试 test-1460.js（加载真 index.html＋app.js，点选项卡，断言统计
// 面板真的可见、祖先里没有隐藏的 .nodes-panel、切走切回仍正常），
// Go 侧补 TestNodesPanelsSiblings1460（行级 div 深度计数，四面板
// 两两之间深度归零，即前一个面板在后一个打开前已闭合）。
//
// VERSION 与全部写死版本断言升到 1.4.60。

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1460 版本号与 VERSION 文件都是 1.4.60。
func TestVersion1460(t *testing.T) {
	if Version != "1.4.100" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.100" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1460 CHANGELOG 有 v1.4.60 一节，写明修的是节点统计子选项卡
// 点开空白、根因是证书面板里嵌套、修法是补闭合让四面板同级。
func TestChangelog1460(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.60") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.60 一节")
	}
	// 只查 v1.4.60 这一节（之后是 v1.4.59），免得旧节里的词蒙混过关。
	sec := s[strings.Index(s, "### v1.4.60"):]
	if i := strings.Index(sec[10:], "### v1.4.59"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"节点统计", "空白", "嵌套", "闭合", "同级"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.60 一节应提到：%s", want)
		}
	}
}

// TestNodesPanelsSiblings1460 四个节点子面板必须是同级兄弟节点：对每对
// 相邻面板（backend→relay→certs→stats），从前一个面板打开行数到后一个
// 面板打开行，<div 减 </div> 的深度必须归零——即前一个面板在后一个打开
// 之前已经闭合。1.4.59 的旧结构里 certs→stats 深度是 1（stats 嵌套在
// certs 里面），切到 stats 时父面板一藏、子面板跟着不可见，内容区空白。
func TestNodesPanelsSiblings1460(t *testing.T) {
	b, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	lines := strings.Split(string(b), "\n")
	panels := []string{"nodes-panel-backend", "nodes-panel-relay", "nodes-panel-certs", "nodes-panel-stats"}
	openLine := make(map[string]int, len(panels))
	for i, ln := range lines {
		for _, p := range panels {
			if strings.Contains(ln, `id="`+p+`"`) {
				if _, dup := openLine[p]; dup {
					t.Fatalf("index.html 里 %s 出现了两次", p)
				}
				openLine[p] = i
			}
		}
	}
	for _, p := range panels {
		if _, ok := openLine[p]; !ok {
			t.Fatalf("index.html 里找不到 #%s", p)
		}
	}
	for k := 0; k+1 < len(panels); k++ {
		a, c := panels[k], panels[k+1]
		depth := 0
		for _, ln := range lines[openLine[a]:openLine[c]] {
			depth += strings.Count(ln, "<div") - strings.Count(ln, "</div>")
		}
		if depth != 0 {
			t.Fatalf("#%s 打开后、#%s 打开前 div 深度应归零（%s 已闭合），实际 %d：%s 仍嵌套在 %s 里面", a, c, a, depth, c, a)
		}
	}
}
