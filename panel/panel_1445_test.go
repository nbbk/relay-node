package main

// ---------- 1.4.45：浏览器自动填充真修 ----------
//
// 1.4.44 只给两个文本框加 autocomplete="off"，真机验证没过：Chrome 根本不认
// off——密码栏仍按 current-password 配对填已保存凭据（登记表单里地址栏被填
// nianba、令牌栏被填保存的密码；备份搜索框也被当成用户名填了 nianba）。
// 根因：Chrome 在表单里遇到 type="password" 就按登录表单配对，文本框（地址栏）
// 是“用户名”、密码框（令牌栏）是“密码”；备份搜索框是无表单页里离旧口令框
// （rb-old-passphrase，current-password）最近的可见文本框，同样被配对。
// 修法：全站非登录密码栏一律 autocomplete="new-password"（Chrome 认的“不要填
// 已保存密码”信号），配对随之断开；登录表单与改密表单不动。

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestVersion1445(t *testing.T) {
	if Version != "1.4.103" {
		t.Fatalf("Version 应为 1.4.50，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.103" {
		t.Fatalf("VERSION 文件应为 1.4.50，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// inputTag 返回 html 里包含 id="<id>" 的那个 <input ...> 标签原文，找不到返回 ""。
func inputTag1445(html, id string) string {
	needle := `id="` + id + `"`
	i := strings.Index(html, needle)
	if i < 0 {
		return ""
	}
	start := strings.LastIndex(html[:i], "<input")
	if start < 0 {
		return ""
	}
	end := strings.Index(html[i:], ">")
	if end < 0 {
		return ""
	}
	return html[start : i+end+1]
}

// TestAutofillNewPassword1445：全站非登录密码栏都是 new-password；登录／改密不动；
// 两个文本框仍是 off；全站再没有密码栏带 off、再没有多余的 current-password。
func TestAutofillNewPassword1445(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)

	// 1. index.html 里 19 个令牌／密钥栏＋旧口令框：都是 type="password"＋new-password。
	newPwIDs := []string{
		"dns-cf-token", "dns-aliyun-secret", "dns-dnspod-token", "dns-route53-secret",
		"dns-godaddy-pat", "dns-namecheap-key", "dns-do-token", "dns-linode-token",
		"dns-vultr-key", "dns-bunny-key", "dns-hetzner-token", "dns-spaceship-secret",
		"dns-gandi-token", "dns-namesilo-key", "dns-desec-token", "dns-porkbun-secret",
		"dns-cloudns-password", "tg-token", "central-token", "rb-old-passphrase",
	}
	for _, id := range newPwIDs {
		tag := inputTag1445(html, id)
		if tag == "" {
			t.Fatalf("index.html 找不到 input#%s", id)
		}
		if !strings.Contains(tag, `type="password"`) {
			t.Fatalf("input#%s 应是 type=password：%s", id, tag)
		}
		if !strings.Contains(tag, `autocomplete="new-password"`) {
			t.Fatalf("input#%s 应是 autocomplete=new-password：%s", id, tag)
		}
	}

	// 2. app.js 里 5 处动态密码栏：都是 new-password。
	for _, want := range []string{
		`id="rb-restore-pass" type="password" autocomplete="new-password"`,
		`id="central-token-new" type="password" placeholder="rpt_…" autocomplete="new-password"`,
		`id="new-user-password" type="password" autocomplete="new-password"`,
		`id="reset-pw" type="password" autocomplete="new-password"`,
		`type="password" autocomplete="new-password" data-uf-password`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺 new-password：%s", want)
		}
	}

	// 3. 登录表单与改密表单不动：用户名仍 username、三个登录密码仍 current-password。
	for _, want := range []string{
		`id="login-user" name="username" autocomplete="username"`,
		`id="login-pass" name="password" type="password" autocomplete="current-password"`,
		`id="pw-old" type="password" required autocomplete="current-password"`,
		`id="totp-disable-pass" type="password" required autocomplete="current-password"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("登录／改密表单不应动：%s", want)
		}
	}

	// 4. 两个文本框仍是 autocomplete="off"（不动，只作弱提示；真正防填靠密码栏）。
	for _, want := range []string{
		`id="sched-backup-search" class="list-search" type="search" autocomplete="off"`,
		`id="central-url" placeholder="http://203.0.113.1:11111" autocomplete="off"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html 缺 autocomplete=\"off\"：%s", want)
		}
	}

	// 5. 全站 invariant：没有任何密码栏还带 autocomplete="off"。
	pwOffHTML := regexp.MustCompile(`<input[^>]*type="password"[^>]*autocomplete="off"[^>]*>`)
	if m := pwOffHTML.FindString(html); m != "" {
		t.Fatalf("index.html 仍有密码栏带 autocomplete=off：%s", m)
	}
	pwOffHTML2 := regexp.MustCompile(`<input[^>]*autocomplete="off"[^>]*type="password"[^>]*>`)
	if m := pwOffHTML2.FindString(html); m != "" {
		t.Fatalf("index.html 仍有密码栏带 autocomplete=off：%s", m)
	}
	pwOffJS := regexp.MustCompile(`type="password"[^>]*autocomplete="off"`)
	if m := pwOffJS.FindString(js); m != "" {
		t.Fatalf("app.js 仍有密码栏带 autocomplete=off：%s", m)
	}
	pwOffJS2 := regexp.MustCompile(`autocomplete="off"[^>]*type="password"`)
	if m := pwOffJS2.FindString(js); m != "" {
		t.Fatalf("app.js 仍有密码栏带 autocomplete=off：%s", m)
	}

	// 6. 全站 current-password 只剩 3 处：登录密码、改密旧密码、关二次验证密码。
	if n := strings.Count(html, `autocomplete="current-password"`); n != 3 {
		t.Fatalf("index.html 的 current-password 应只剩 3 处（登录／改密／关二次验证），实际 %d 处", n)
	}
	if n := strings.Count(js, `autocomplete="current-password"`); n != 0 {
		t.Fatalf("app.js 不应再有 current-password，实际 %d 处", n)
	}
}
