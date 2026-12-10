package main

// ---------- v1.4.56：复制／二维码重显链接时账号区残留 ----------
//
// 症状（香港 plus 1.4.55 真机复现）：订阅页顶部一次性展示条
// #sub-user-once 有链接 #sub-user-url-value 与登录账号区
// #sub-user-account 两部分。新建用户时两部分一起填，是对的；但操作菜单
// “复制订阅链接”与“二维码”只更新链接文本和 lastShownSubUserId，从不碰
// 账号区，账号区就一直留着上一个新建用户的账号。新建 C（展示条是 C 的
// 链接＋C 的账号），再对 B 点“复制订阅链接”重新显示 B 的链接，展示条就
// 变成 B 的链接＋C 的账号，链接和账号对不上。
//
// 根因：4 个填充点里只有新建（填账号）和轮换（藏账号）处理了账号区，
// 复制／二维码两路漏了。轮换 1.4.31 早就按正确做法处理了——只换链接时
// 把账号区藏起来，注释写明“免得显示成上一个新建用户的账号”。
//
// 修法（panel/web/app.js）：复制与二维码两路重显链接时，沿用轮换的做
// 法把 #sub-user-account 藏起来（class hidden＋hidden 属性都设，与
// rotateSubUser／clearShownSubUserLink 同款写法）。不走“显示该用户的
// 正确账号”那条路：fetchSubLink 的回包里没有用户名（后端
// handleSubLink 只回 url／legacy／id／name／mode／expires_at，见
// TestSubLinkNoUsername1456），而账号区里的说明文字（#sub-user-account-note）
// 是新建时写的“密码是你刚填的”，重显时照原样亮出来也是错的。藏起来是
// 唯一不会显示错账号的做法；账号本身在用户列表名字列小字与编辑弹窗里
// 都能看到。新建成功那一刻仍同时显示链接与账号，不动。
//
// 独立合并订阅查过：用 openSubLinkModal 弹窗，不共用 #sub-user-once，
// 弹窗里只有链接＋归属名（合并订阅的名字，不是登录账号）＋模式＋到期，
// 没有账号区；复制／二维码／轮换三路都不碰 #sub-user-account，没有
// 同类问题，不动。
//
// VERSION 与全部写死版本断言升到 1.4.56。

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestVersion1456 版本号与 VERSION 文件都是 1.4.59。
func TestVersion1456(t *testing.T) {
	if Version != "1.4.102" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.102" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1456 CHANGELOG 有 v1.4.56 一节，写明展示条与账号区修复。
func TestChangelog1456(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.56") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.56 一节")
	}
	for _, want := range []string{"展示条", "账号"} {
		if !strings.Contains(s, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.56 一节应提到：%s", want)
		}
	}
}

// blockOf1456 切出 js 里从 start 标记到 end 标记之间的一段（不含 end）。
func blockOf1456(js, start, end string) string {
	i := strings.Index(js, start)
	if i < 0 {
		return ""
	}
	j := strings.Index(js[i:], end)
	if j < 0 {
		return js[i:]
	}
	return js[i : i+j]
}

// TestCopyQrHideAccount1456 复制／二维码两路重显链接时把账号区藏起来：
// 各自的块里都有 v1.4.56 注释＋藏账号区的两行（与轮换同款写法）；轮换
// 仍藏账号区；新建成功仍同时显示链接与账号。前端行为（复制 B 的链接后
// 展示条是 B 的链接、账号区藏起）由 jsdom test-1456.js 真跑。
func TestCopyQrHideAccount1456(t *testing.T) {
	b, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(b)
	copyBlock := blockOf1456(js, "act('[data-sub-user-copy]'", "act('[data-sub-user-qr]'")
	qrBlock := blockOf1456(js, "act('[data-sub-user-qr]'", "act('[data-sub-user-rotate]'")
	if copyBlock == "" {
		t.Fatal("app.js 里找不到复制订阅链接的处理器块")
	}
	if qrBlock == "" {
		t.Fatal("app.js 里找不到二维码的处理器块")
	}
	for name, block := range map[string]string{"复制": copyBlock, "二维码": qrBlock} {
		if !strings.Contains(block, "v1.4.56") {
			t.Fatalf("%s处理器块应有 v1.4.56 注释", name)
		}
		if !strings.Contains(block, "$('#sub-user-account')") {
			t.Fatalf("%s处理器块应处理 #sub-user-account", name)
		}
		if !strings.Contains(block, "accBox.classList.add('hidden'); accBox.hidden = true;") {
			t.Fatalf("%s处理器块应把账号区藏起来（与轮换同款写法）", name)
		}
		if !strings.Contains(block, "lastShownSubUserId = id;") {
			t.Fatalf("%s处理器块仍应设 lastShownSubUserId", name)
		}
	}
	// 轮换仍藏账号区（1.4.31 的做法，本版不改它）。
	rotateBlock := blockOf1456(js, "async function rotateSubUser(id) {", "function clearShownSubUserLink() {")
	if !strings.Contains(rotateBlock, "accBox.classList.add('hidden'); accBox.hidden = true;") {
		t.Fatal("rotateSubUser 仍应把账号区藏起来")
	}
	// 新建成功仍同时显示链接与账号（本版不动新建那路）。
	if !strings.Contains(js, "accBox.classList.remove('hidden'); accBox.hidden = false;") {
		t.Fatal("新建成功仍应把账号区显示出来")
	}
	// 全站只有新建一处是“显示账号区”，其余碰账号区的都是藏起来。
	if n := strings.Count(js, "accBox.classList.remove('hidden')"); n != 1 {
		t.Fatalf("显示账号区应只有新建一处，实际 %d 处", n)
	}
}

// TestSubLinkNoUsername1456 fetchSubLink 的回包里没有 username：
// handleSubLink（kind=user）只回 url／legacy／id／name／mode／
// expires_at。复制／二维码两路拿不到该用户的账号，所以修法只能是藏起
// 账号区（与轮换同款），而不是显示正确账号。
func TestSubLinkNoUsername1456(t *testing.T) {
	s := newTestServer144(t)
	tok := generateSubToken()
	enc, err := s.encryptSubTokenNow(tok)
	if err != nil {
		t.Fatal(err)
	}
	s.cfg.SubUsers = []SubUser{{ID: "su-a", Name: "000", Username: "u-aaa", TokenEnc: enc, Mode: "both"}}
	req := httptest.NewRequest("GET", "/api/v1/subscriptions/link?kind=user&id=su-a", nil)
	rec := httptest.NewRecorder()
	s.handleSubLink(rec, req)
	if rec.Code != 200 {
		t.Fatalf("取订阅用户链接应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("回包应为 JSON：%v", err)
	}
	if _, ok := resp["username"]; ok {
		t.Fatal("link 回包不应带 username，复制／二维码两路拿不到账号")
	}
	if resp["url"] == "" {
		t.Fatal("link 回包应带 url")
	}
	if resp["legacy"] != false {
		t.Fatalf("有密文时 legacy 应为 false，实际 %v", resp["legacy"])
	}
}
