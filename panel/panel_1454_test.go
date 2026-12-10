package main

// ---------- v1.4.54：订阅健康检查 ----------
//
// 2026-11-26 用户 nianba 的订阅链接扫码导入失败、客户端报「订阅已失效」：
// 根因是线上数据问题——该用户的 TokenHash 与 TokenEnc 解密后对不上（最
// 可疑是备份恢复时哈希与密文分开混配）；1.4.28 的 checkSubTokenPairs 只写
// 服务端日志、不在界面上标出，也没有一键修复的入口。本版把判定摆到界面
// 上：订阅用户列表与独立合并订阅列表各行多一个 token_broken 字段，失配
// 的行状态格标红“令牌异常”，编辑弹窗顶上挂说明；轮换接口与前端按钮本来
// 就有（POST .../rotate＋操作菜单“轮换链接”，二次确认也在），轮换后失配
// 消失、新链接能用、旧链接 404、其他人照常。
//
// 另外两件顺手事：install-node-backend.sh 的 VERSION 提到 0.1.14（agent
// Release v0.1.14 已有 8 个资产，不会 404；新装节点直接装上会自升级的
// 版本——0.1.13 及更早的 agent 没有升级代码，面板目标设了也收不到）；
// VERSION 与全部写死版本断言升到 1.4.54。

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// tokenBrokenUsers1454 从订阅用户列表 JSON 里按 ID 取 token_broken。
func tokenBrokenUsers1454(t *testing.T, rec *httptest.ResponseRecorder) map[string]bool {
	t.Helper()
	var body struct {
		Users []struct {
			ID          string `json:"id"`
			TokenBroken bool   `json:"token_broken"`
		} `json:"users"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析订阅用户列表失败：%v：%s", err, rec.Body.String())
	}
	out := map[string]bool{}
	for _, u := range body.Users {
		out[u.ID] = u.TokenBroken
	}
	return out
}

// tokenBrokenSubs1454 从独立合并订阅列表 JSON 里按 ID 取 token_broken。
func tokenBrokenSubs1454(t *testing.T, rec *httptest.ResponseRecorder) map[string]bool {
	t.Helper()
	var body struct {
		Subs []struct {
			ID          string `json:"id"`
			TokenBroken bool   `json:"token_broken"`
		} `json:"subs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析独立合并订阅列表失败：%v：%s", err, rec.Body.String())
	}
	out := map[string]bool{}
	for _, s := range body.Subs {
		out[s.ID] = s.TokenBroken
	}
	return out
}

// TestTokenPairBroken1454 tokenPairBroken 与 checkSubTokenPairs 同一个
// 判定：成对 false；哈希与密文错配 true；空字段 false；密文解不开 false。
func TestTokenPairBroken1454(t *testing.T) {
	s := newTestSubServer(t)
	tokA := generateSubToken()
	encA, err := s.encryptSubTokenNow(tokA)
	if err != nil {
		t.Fatal(err)
	}
	tokB := generateSubToken()
	if s.tokenPairBroken(hashSubToken(tokA), encA) {
		t.Fatal("成对的哈希与密文不应判失配")
	}
	if !s.tokenPairBroken(hashSubToken(tokB), encA) {
		t.Fatal("哈希是另一条令牌的、密文是这条的，应判失配")
	}
	if s.tokenPairBroken("", encA) || s.tokenPairBroken(hashSubToken(tokA), "") {
		t.Fatal("哈希或密文为空（没链接/老记录）不应判失配")
	}
	if s.tokenPairBroken(hashSubToken(tokA), "not-valid-ciphertext!!!") {
		t.Fatal("密文解不开时应跳过、不判失配")
	}
}

// TestCheckSubTokenPairs1454 自检返回失配的用户 ID（订阅用户＋独立合并
// 订阅都算），成对的不在里面；不记令牌明文。
func TestCheckSubTokenPairs1454(t *testing.T) {
	s := newTestSubServer(t)
	goodTok := generateSubToken()
	goodEnc, err := s.encryptSubTokenNow(goodTok)
	if err != nil {
		t.Fatal(err)
	}
	s.cfg.SubUsers = append(s.cfg.SubUsers, SubUser{ID: "su-good", Name: "好的", TokenHash: hashSubToken(goodTok), TokenEnc: goodEnc, CreatedAt: "2026-11-25T00:00:00Z"})
	badTok := generateSubToken()
	badEnc, err := s.encryptSubTokenNow(badTok)
	if err != nil {
		t.Fatal(err)
	}
	otherTok := generateSubToken()
	s.cfg.SubUsers = append(s.cfg.SubUsers, SubUser{ID: "su-bad", Name: "坏的", TokenHash: hashSubToken(otherTok), TokenEnc: badEnc, CreatedAt: "2026-11-25T00:00:00Z"})
	imsTok := generateIndMergedToken()
	imsEnc, err := s.encryptSubTokenNow(imsTok)
	if err != nil {
		t.Fatal(err)
	}
	imsOther := generateIndMergedToken()
	s.cfg.IndependentMergedSubs = append(s.cfg.IndependentMergedSubs, IndependentMergedSub{ID: "ims-bad", Name: "坏的合并", TokenHash: hashSubToken(imsOther), TokenEnc: imsEnc, CreatedAt: "2026-11-25T00:00:00Z"})
	bad := s.checkSubTokenPairs()
	if len(bad) != 2 || bad[0] != "su-bad" || bad[1] != "ims-bad" {
		t.Fatalf("自检应返回 [su-bad ims-bad]，实际 %v", bad)
	}
}

// TestSubUsersListTokenBroken1454 订阅用户列表带 token_broken：失配的
// true、成对的 false；列表不泄露令牌明文与哈希。
func TestSubUsersListTokenBroken1454(t *testing.T) {
	s := newTestSubServer(t)
	goodTok := generateSubToken()
	goodEnc, err := s.encryptSubTokenNow(goodTok)
	if err != nil {
		t.Fatal(err)
	}
	s.cfg.SubUsers = append(s.cfg.SubUsers, SubUser{ID: "su-good", Name: "好的", TokenHash: hashSubToken(goodTok), TokenEnc: goodEnc, CreatedAt: "2026-11-25T00:00:00Z"})
	badTok := generateSubToken()
	badEnc, err := s.encryptSubTokenNow(badTok)
	if err != nil {
		t.Fatal(err)
	}
	otherTok := generateSubToken()
	s.cfg.SubUsers = append(s.cfg.SubUsers, SubUser{ID: "su-bad", Name: "坏的", TokenHash: hashSubToken(otherTok), TokenEnc: badEnc, CreatedAt: "2026-11-25T00:00:00Z"})
	rec := callJSON130(t, s.handleSubUsersList, "GET", "/api/v1/subscriptions/users", "")
	if rec.Code != 200 {
		t.Fatalf("列订阅用户应 200，实际 %d", rec.Code)
	}
	flags := tokenBrokenUsers1454(t, rec)
	if flags["su-good"] {
		t.Fatal("成对的用户 token_broken 应为 false")
	}
	if !flags["su-bad"] {
		t.Fatal("失配的用户 token_broken 应为 true")
	}
	if strings.Contains(rec.Body.String(), badTok) || strings.Contains(rec.Body.String(), "token_hash") {
		t.Fatalf("列表不应泄露令牌明文与哈希：%s", rec.Body.String())
	}
	// 失配用户的卡片链接确实拉不到订阅（nianba 当时的症状）。
	if r := callSub(t, s, badTok, "/sub/"+badTok, ""); r.Code != 404 {
		t.Fatalf("失配用户的链接应 404，实际 %d", r.Code)
	}
}

// TestIndMergedListTokenBroken1454 独立合并订阅列表同样带 token_broken。
func TestIndMergedListTokenBroken1454(t *testing.T) {
	s := newTestSubServer(t)
	imsTok := generateIndMergedToken()
	imsEnc, err := s.encryptSubTokenNow(imsTok)
	if err != nil {
		t.Fatal(err)
	}
	imsOther := generateIndMergedToken()
	s.cfg.IndependentMergedSubs = append(s.cfg.IndependentMergedSubs, IndependentMergedSub{ID: "ims-bad", Name: "坏的合并", TokenHash: hashSubToken(imsOther), TokenEnc: imsEnc, CreatedAt: "2026-11-25T00:00:00Z"})
	rec := callJSON130(t, s.handleIndMergedSubsList, "GET", "/api/v1/subscriptions/independent-merged", "")
	if rec.Code != 200 {
		t.Fatalf("列独立合并订阅应 200，实际 %d", rec.Code)
	}
	if !tokenBrokenSubs1454(t, rec)["ims-bad"] {
		t.Fatal("失配的独立合并订阅 token_broken 应为 true")
	}
}

// TestRotateFixesBrokenToken1454 轮换修好失配用户：新链接能用、旧链接
// 404、列表里 token_broken 变 false、其他人照常。
func TestRotateFixesBrokenToken1454(t *testing.T) {
	s := newTestSubServer(t)
	badTok := generateSubToken()
	badEnc, err := s.encryptSubTokenNow(badTok)
	if err != nil {
		t.Fatal(err)
	}
	otherTok := generateSubToken()
	s.cfg.SubUsers = append(s.cfg.SubUsers, SubUser{ID: "su-bad", Name: "坏的", TokenHash: hashSubToken(otherTok), TokenEnc: badEnc, CreatedAt: "2026-11-25T00:00:00Z"})
	goodTok := generateSubToken()
	goodEnc, err := s.encryptSubTokenNow(goodTok)
	if err != nil {
		t.Fatal(err)
	}
	s.cfg.SubUsers = append(s.cfg.SubUsers, SubUser{ID: "su-good", Name: "好的", TokenHash: hashSubToken(goodTok), TokenEnc: goodEnc, CreatedAt: "2026-11-25T00:00:00Z"})
	req := httptest.NewRequest("POST", "/api/v1/subscriptions/users/su-bad/rotate", nil)
	req.SetPathValue("id", "su-bad")
	reqRec := httptest.NewRecorder()
	s.handleSubUsersRotate(reqRec, req)
	if reqRec.Code != 200 {
		t.Fatalf("轮换应 200，实际 %d：%s", reqRec.Code, reqRec.Body.String())
	}
	var rot struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(reqRec.Body.Bytes(), &rot); err != nil {
		t.Fatalf("解析轮换回包失败：%v：%s", err, reqRec.Body.String())
	}
	parts := strings.Split(strings.TrimSuffix(rot.URL, "/"), "/")
	newTok := parts[len(parts)-1]
	if newTok == "" || newTok == badTok {
		t.Fatalf("轮换应返回一条新链接，实际 %q", rot.URL)
	}
	if r := callSub(t, s, badTok, "/sub/"+badTok, ""); r.Code != 404 {
		t.Fatalf("轮换后旧链接应 404，实际 %d", r.Code)
	}
	if r := callSub(t, s, newTok, "/sub/"+newTok, ""); r.Code != 200 {
		t.Fatalf("轮换后新链接应 200，实际 %d", r.Code)
	}
	if r := callSub(t, s, goodTok, "/sub/"+goodTok, ""); r.Code != 200 {
		t.Fatalf("轮换别人不应影响好用户，实际 %d", r.Code)
	}
	rec := callJSON130(t, s.handleSubUsersList, "GET", "/api/v1/subscriptions/users", "")
	flags := tokenBrokenUsers1454(t, rec)
	if flags["su-bad"] {
		t.Fatal("轮换后该用户的 token_broken 应变回 false")
	}
	if flags["su-good"] {
		t.Fatal("好用户轮换后 token_broken 仍应为 false")
	}
}

// TestVersion1454 版本号与 VERSION 文件都是 1.4.59。
func TestVersion1454(t *testing.T) {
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

// TestChangelog1454 CHANGELOG 有 v1.4.54 一节，写明令牌异常与轮换。
func TestChangelog1454(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.54") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.54 一节")
	}
	for _, want := range []string{"令牌异常", "轮换"} {
		if !strings.Contains(s, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.54 一节应提到：%s", want)
		}
	}
}
