package main

// ---------- v1.4.55：两处小问题 ----------
//
// ① 订阅页顶部“订阅链接”展示条（#sub-user-once）残留：撤销订阅用户后，
// 展示条仍显示最后一次操作的链接——那条链接属于已被撤销的用户，已失效。
// 根因：4 个填充点（新建用户成功／操作菜单“复制订阅链接”／“二维码”／
// 轮换）都只往展示条里写链接，从不记写的是谁；撤销处理器只做 DELETE＋
// toast＋loadSubUsers()，从不碰展示条。修法：模块级变量 lastShownSubUserId
// 跟踪展示条当前显示的是哪个用户的链接（4 个填充点都设值），撤销成功后
// 如果展示的正是被撤销用户的链接就清掉（链接文本、登录账号区与整个展示
// 条一起藏起来）；显示的是别人的链接时不动；不改成显示别的用户。独立合
// 并订阅用 openSubLinkModal 弹窗，不共用这条展示逻辑，不动它。
//
// ② 后端节点卡片标题换行（完整面板，香港 plus 实测）：卡片标题里的 IP 在
// 数字中间断成“154.37.217.13/5）”，“在线”徽标拆成两行。根因：
// .mini-card h3 是 word-break:break-all，.mini-top 是 flex、右侧裸
// <span> 会被挤压。修法：只改不断词不断行的属性，不改卡片结构与内容，作
// 用域只限节点卡片（.mini-card[data-node-card]）——.mini-top 共 5 处复
// 用（落地／节点／证书／集中管理远程面板／本机卡片），不要全站扫荡。
//
// VERSION 与全部写死版本断言升到 1.4.55。

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1455 版本号与 VERSION 文件都是 1.4.59。
func TestVersion1455(t *testing.T) {
	if Version != "1.4.101" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.101" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1455 CHANGELOG 有 v1.4.55 一节，写明两处修复。
func TestChangelog1455(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.55") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.55 一节")
	}
	for _, want := range []string{"展示条", "节点卡片"} {
		if !strings.Contains(s, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.55 一节应提到：%s", want)
		}
	}
}

// TestRevokeClearsShownSubLink1455 撤销清展示条的接线：跟踪变量存在、4
// 个填充点都设值、撤销成功后条件清条、helper 把链接／账号区／展示条一
// 起藏掉。前端行为（撤销后展示条为空、撤销别人时保留）由 jsdom
// test-1455.js 真跑。
func TestRevokeClearsShownSubLink1455(t *testing.T) {
	b, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(b)
	if !strings.Contains(js, "let lastShownSubUserId = '';") {
		t.Fatal("app.js 应有 lastShownSubUserId 跟踪变量")
	}
	// 4 个填充点（新建／复制／二维码／轮换）都要设值，加上 helper 里的
	// 清零，共 5 处赋值；声明那行（let … = ''）也含同一子串，总共 6 处。
	if n := strings.Count(js, "lastShownSubUserId = "); n != 6 {
		t.Fatalf("lastShownSubUserId 赋值应有 5 处（新建／复制／二维码／轮换／清零）＋声明 1 处，实际 %d 处", n)
	}
	if !strings.Contains(js, "if (lastShownSubUserId && lastShownSubUserId === id) clearShownSubUserLink();") {
		t.Fatal("撤销成功后应条件清条：展示的正是被撤销用户才清")
	}
	if !strings.Contains(js, "function clearShownSubUserLink() {") {
		t.Fatal("app.js 应有 clearShownSubUserLink helper")
	}
	for _, want := range []string{
		"urlEl.textContent = '';",
		"$('#sub-user-account')",
		"$('#sub-user-once')",
		"lastShownSubUserId = '';",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("clearShownSubUserLink 应包含：%s", want)
		}
	}
}

// TestNodeCardNoWrap1455 节点卡片标题完整显示：作用域只限
// .mini-card[data-node-card]，1.4.55 的 nowrap＋ellipsis 已由 1.4.63 改成
// 允许换行（标题在自然断点处换行，只有 IP 本身一行放不下时才在数字中间断），
// 徽标仍不收缩不断行；通用 .mini-card h3 仍是 word-break:break-all
//（落地／证书卡片不动）。
func TestNodeCardNoWrap1455(t *testing.T) {
	b, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	css := string(b)
	h3 := ".mini-card[data-node-card] .mini-top h3{white-space:normal; overflow:visible; text-overflow:clip; overflow-wrap:break-word; min-width:0}"
	if !strings.Contains(css, h3) {
		t.Fatalf("style.css 应有节点卡片标题可换行规则（1.4.63）：%s", h3)
	}
	badge := ".mini-card[data-node-card] .mini-top>span{flex-shrink:0; white-space:nowrap}"
	if !strings.Contains(css, badge) {
		t.Fatalf("style.css 应有节点卡片徽标不收缩不断行规则：%s", badge)
	}
	if !strings.Contains(css, ".mini-card h3{margin:0 0 6px; font-size:16px; word-break:break-all}") {
		t.Fatal("通用 .mini-card h3 仍应是 word-break:break-all（落地／证书卡片不动）")
	}
}
