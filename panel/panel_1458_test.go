package main

// ---------- v1.4.58：彻底移除通用订阅 ----------
//
// 用户 2026-11-30 14:16 点选 B“记录也清掉”，14:17 再定开发阶段不用的旧
// 链接直接移除、不用考虑兼容。删：config 的 SubToken* 五个字段（启动时
// 探到旧 config 残留就落盘清掉，照 1.4.40 清 merged_subs 的做法）、退场
// 分支（retiredSubMsg、handleRetiredSub、isRetiredSubToken）、通用订阅
// 四个管理接口与路由、备份/恢复里 sub_token 那项、网关检测的 generic
// 那类、handlers2 subscription 状态 map 里的五个通用字段、前端与教程
// 里的通用订阅入口与文案。旧通用令牌以后走正常流程（令牌不对 → 404，
// 不再 410）；订阅拉取汇总改成两类全通才通。
//
// VERSION 与全部写死版本断言升到 1.4.58。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVersion1458 版本号与 VERSION 文件都是 1.4.59。
func TestVersion1458(t *testing.T) {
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

// TestChangelog1458 CHANGELOG 有 v1.4.58 一节，写明彻底移除通用订阅、
// 网关检测只剩两类、旧令牌 404。
func TestChangelog1458(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.58") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.58 一节")
	}
	for _, want := range []string{"通用订阅", "移除", "两类", "404"} {
		if !strings.Contains(s, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.58 一节应提到：%s", want)
		}
	}
}

// TestGatewaySubKindsOnlyTwo1458 网关检测只剩两类：独立合并订阅、每人订阅。
// gatewaySubKinds 恰好两项、没有 generic；gatewayCheckTokens 两类各取一个、
// 不再有 generic 键。
func TestGatewaySubKindsOnlyTwo1458(t *testing.T) {
	if len(gatewaySubKinds) != 2 {
		t.Fatalf("网关检测应只剩两类，实际 %d 类：%v", len(gatewaySubKinds), gatewaySubKinds)
	}
	if gatewaySubKinds[0].kind != "indmerged" || gatewaySubKinds[0].label != "独立合并订阅" {
		t.Fatalf("第一类应是独立合并订阅，实际 %+v", gatewaySubKinds[0])
	}
	if gatewaySubKinds[1].kind != "subuser" || gatewaySubKinds[1].label != "每人订阅" {
		t.Fatalf("第二类应是每人订阅，实际 %+v", gatewaySubKinds[1])
	}
	s := newTestServer1350(t)
	s.cfg.IndependentMergedSubs = []IndependentMergedSub{{ID: "ims-1", TokenEnc: mustEnc1351(t, s, "sub_"+strings.Repeat("m", 64))}}
	s.cfg.SubUsers = []SubUser{{ID: "u1", Name: "甲", TokenEnc: mustEnc1351(t, s, "sub_"+strings.Repeat("u", 64))}}
	toks := s.gatewayCheckTokens()
	if len(toks) != 2 || toks["indmerged"] == "" || toks["subuser"] == "" {
		t.Fatalf("两类令牌应各取一个，实际 %v", toks)
	}
	if _, ok := toks["generic"]; ok {
		t.Fatalf("检测令牌里不应再有 generic，实际 %v", toks)
	}
}

// TestGatewaySubscriptionSummaryTwoKinds1458 订阅拉取汇总两类全通才通：
// 一类 404 时汇总不通；两类都通时汇总才通。分行恰好两行，没有通用订阅那行。
func TestGatewaySubscriptionSummaryTwoKinds1458(t *testing.T) {
	s := newTestServer1350(t)
	setGatewayCfg1350(s, true, "ccpanel.example.com", "gw.example.com")
	s.cfg.IndependentMergedSubs = []IndependentMergedSub{{ID: "ims-1", TokenEnc: mustEnc1351(t, s, "sub_"+strings.Repeat("m", 64))}}
	s.cfg.SubUsers = []SubUser{{ID: "u1", Name: "甲", TokenEnc: mustEnc1351(t, s, "sub_"+strings.Repeat("u", 64))}}
	indmergedOK := false
	gw := &stubHTTP1351{handler: func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/public-info" || r.URL.Path == "/client-config.json" {
			w.WriteHeader(200)
			fmt.Fprint(w, `{}`)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/m/") {
			if !indmergedOK {
				w.WriteHeader(404)
				fmt.Fprint(w, "Not Found")
				return
			}
			w.WriteHeader(200)
			fmt.Fprint(w, singboxBody1350(1))
			return
		}
		w.WriteHeader(200)
		fmt.Fprint(w, singboxBody1350(2))
	}}
	srv := httptest.NewServer(gw)
	defer srv.Close()

	// 独立合并订阅 404、每人订阅通：汇总不通，分行两行。
	items := s.runGatewayChecks(srv.URL, "", checkClient1350())
	sub := items[2]
	if sub.OK {
		t.Fatalf("一类不通时订阅拉取汇总应不通，实际 ok=%v reason=%q", sub.OK, sub.Reason)
	}
	if len(sub.Subs) != 2 {
		t.Fatalf("订阅项下应分两行，实际 %d 行", len(sub.Subs))
	}
	if sub.Subs[0].Kind != "indmerged" || sub.Subs[0].OK {
		t.Fatalf("独立合并订阅行应不通，实际 %+v", sub.Subs[0])
	}
	if sub.Subs[1].Kind != "subuser" || !sub.Subs[1].OK || sub.Subs[1].Nodes != 2 {
		t.Fatalf("每人订阅行应通、2 个节点，实际 %+v", sub.Subs[1])
	}
	// 两类都通：汇总通，总数 3 个。
	indmergedOK = true
	items = s.runGatewayChecks(srv.URL, "", checkClient1350())
	sub = items[2]
	if !sub.OK || sub.Nodes != 3 {
		t.Fatalf("两类都通时订阅拉取汇总应通、总数 3 个，实际 ok=%v nodes=%d reason=%q", sub.OK, sub.Nodes, sub.Reason)
	}
}

// TestOldGenericToken4041458 旧通用令牌拉取 /sub/ 与 /m/ 都走 404，
// 不再 410；响应里不再有“已退场”文案。
func TestOldGenericToken4041458(t *testing.T) {
	s := newTestServer144(t)
	h := s.routes()
	oldTok := generateSubToken()
	if rec := callSub(t, s, oldTok, "/sub/"+oldTok, ""); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "已退场") {
		t.Fatalf("旧通用令牌 /sub/ 应 404 且无退场文案，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if rec := fetchIndMerged1434(t, h, "/m/"+oldTok); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "已退场") {
		t.Fatalf("旧通用令牌 /m/ 应 404 且无退场文案，实际 %d：%s", rec.Code, rec.Body.String())
	}
}

// TestConfigStartupCleansSubTokenKeys1458 带 SubToken* 残留键的旧 config.json
// 加载后，文件里五个旧键被清掉（落盘重写），其他字段原样保留。
func TestConfigStartupCleansSubTokenKeys1458(t *testing.T) {
	t.Setenv("PANEL_INITIAL_PASSWORD", "test-password-123")
	home := t.TempDir()
	raw := `{"username":"admin","password_hash":"x","port":11111,` +
		`"sub_token_hash":"hash-old","sub_token_enc":"enc-old","sub_token_mode":"both",` +
		`"sub_token_expires_at":"2027-02-17T00:00:00Z","sub_token_created_at":"2026-11-21T00:00:00Z"}`
	if err := os.WriteFile(filepath.Join(home, "config.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := newServer(Env{PanelHome: home, RealmDir: t.TempDir(), KitDir: t.TempDir(), Port: 11111})
	if err != nil {
		t.Fatalf("带 SubToken* 残留键的旧配置应能启动：%v", err)
	}
	_ = s
	after, err := os.ReadFile(filepath.Join(home, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"sub_token_hash", "sub_token_enc", "sub_token_mode", "sub_token_expires_at", "sub_token_created_at"} {
		if strings.Contains(string(after), k) {
			t.Fatalf("迁移后 config.json 里不应再有 %s 键：%s", k, string(after))
		}
	}
	var cfg map[string]any
	if err := json.Unmarshal(after, &cfg); err != nil {
		t.Fatalf("迁移后 config.json 应仍是合法 JSON：%v", err)
	}
	if cfg["username"] != "admin" {
		t.Fatalf("迁移不应动其他字段，username 实际 %v", cfg["username"])
	}
}
