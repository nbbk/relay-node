package main

// 面板 1.4.91：订阅用户到期自动停用。
//
// 背景（用户 2026-12-08）：订阅用户到期以前只拦拉订阅（410）与登录，
// 节点上的账号没人收回，第三方客户端里已导入的节点过期后一直能用。
// 本版让到期跟流量用完一样自动停用：每分钟巡检发现已过期就停用
// （原因 "expired"），带远程落地的走 disableCentralUser；停用原因
// 支持 "traffic"／"expired"／"both" 双原因流转；续期恢复、续流量恢复、
// 周期翻转都要看原因，不能互相误恢复。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestVersion1491 CHANGELOG v1.4.91 一节置顶，在 v1.4.90 之上，提到到期
// 自动停用；VERSION 文件是 1.4.91；TUTORIAL.md 版本现状句是 1.4.91；
// TUTORIAL.md 订阅用户一节提到到期自动停用与续期恢复；面板内教程也同步。
func TestVersion1491(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.91") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.91 一节")
	}
	if strings.Index(s, "### v1.4.91") > strings.Index(s, "### v1.4.90") {
		t.Fatal("CHANGELOG.md 里 v1.4.91 一节应在 v1.4.90 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.91"):]
	for _, want := range []string{"到期自动停用", "续期"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.91 一节应提到：%s", want)
		}
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.101" {
		t.Fatalf("VERSION 文件应为 1.4.101，实际是 %s", strings.TrimSpace(string(vb)))
	}
	tut, err := os.ReadFile(filepath.Join("..", "TUTORIAL.md"))
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	tuts := string(tut)
	if !strings.Contains(tuts, "面板版本现状以 **1.4.101** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.101")
	}
	if !strings.Contains(tuts, "到期自动停用") || !strings.Contains(tuts, "续期后恢复") {
		t.Fatal("TUTORIAL.md 订阅用户一节应提到到期自动停用与续期后恢复")
	}
	ih, err := os.ReadFile(filepath.Join("web", "index.html"))
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	if !strings.Contains(string(ih), "到期自动停用") {
		t.Fatal("面板内教程订阅用户一节应提到到期自动停用")
	}
}

// now1491 巡检测试用的固定“现在”：2026-12-08 12:00 UTC。
func now1491() time.Time {
	return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
}

// seedExpiryUsers1491 造一批到期状态各异的合成用户（绝不用真实用户 000）。
// expiredSub/expiredIms：昨天到期；futureSub：本月底到期；emptySub：永不过期；
// todaySub：到期日就是今天（当天仍可用）。
func seedExpiryUsers1491(s *Server) {
	s.cfg.SubUsers = []SubUser{
		{ID: "su-1491-exp", Name: "已到期用户", ExpiresAt: "2026-12-07T23:59:59Z"},
		{ID: "su-1491-future", Name: "未到期用户", ExpiresAt: "2026-12-31T23:59:59Z"},
		{ID: "su-1491-empty", Name: "永不过期用户", ExpiresAt: ""},
		{ID: "su-1491-today", Name: "今天到期用户", ExpiresAt: "2026-12-08T23:59:59Z"},
		{ID: "su-1491-bad", Name: "到期写坏用户", ExpiresAt: "not-a-date"},
	}
	s.cfg.IndependentMergedSubs = []IndependentMergedSub{
		{ID: "ims-1491-exp", Name: "已到期合并订阅", ExpiresAt: "2026-12-07T23:59:59Z"},
	}
}

// TestExpirySweepDisablesExpired1491 巡检停用已过期的 subuser 与 indmerged，
// 未到期的不动；停用后节点不再下发该用户、其它用户不受影响。
func TestExpirySweepDisablesExpired1491(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	writeRealmStubs1403(t, s)
	createNode1400(t, h, cookie, "新落地-01", "203.0.113.1")
	seedExpiryUsers1491(s)
	if code, body := authed1400(t, h, cookie, "PUT", "/api/v1/nodes/1/users", `{"user_ids":null}`); code != 200 {
		t.Fatalf("节点指派全部应 200，实际 %d：%s", code, body)
	}
	vBefore := nodeVersion1402(t, s, 1)
	s.enforceUserExpiry(now1491())
	u := findSubUserByID(s.cfg.SubUsers, "su-1491-exp")
	if u == nil || !u.Disabled || u.DisabledReason != "expired" {
		t.Fatalf("已到期用户应停用且原因 expired，实际 %+v", u)
	}
	ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, "ims-1491-exp")
	if ims == nil || !ims.Disabled || ims.DisabledReason != "expired" {
		t.Fatalf("已到期合并订阅应停用且原因 expired，实际 %+v", ims)
	}
	for _, id := range []string{"su-1491-future", "su-1491-empty", "su-1491-today", "su-1491-bad"} {
		if uu := findSubUserByID(s.cfg.SubUsers, id); uu == nil || uu.Disabled {
			t.Fatalf("未到期用户 %s 不应停用，实际 %+v", id, uu)
		}
	}
	if got := nodeVersion1402(t, s, 1); got != vBefore+2 {
		t.Fatalf("停用两个已过期用户后节点 ConfigVersion 应＋2，实际 %d→%d", vBefore, got)
	}
	m := nodeUsers1402(t, h, cookie, 1)
	ids := nodeUserIDs1402(m)
	if ids["subuser:su-1491-exp"] || ids["indmerged:ims-1491-exp"] {
		t.Fatalf("停用后节点不应再下发已到期用户：%v", m)
	}
	if !ids["subuser:su-1491-future"] || !ids["subuser:su-1491-empty"] || !ids["subuser:su-1491-today"] {
		t.Fatalf("停用后节点应继续下发其它用户：%v", m)
	}
	// 审计应记一条“自动停用订阅”，原因写 expired。
	audit, err := os.ReadFile(filepath.Join(s.env.PanelHome, "audit.log"))
	if err != nil {
		t.Fatalf("读 audit.log 失败：%v", err)
	}
	if !strings.Contains(string(audit), "自动停用订阅") || !strings.Contains(string(audit), "expired") {
		t.Fatalf("审计应记自动停用订阅且原因 expired：%s", string(audit))
	}
	// 幂等：再扫一次不重复 bump、不重复记审计（只多一条也不应有）。
	v2 := nodeVersion1402(t, s, 1)
	s.enforceUserExpiry(now1491())
	if got := nodeVersion1402(t, s, 1); got != v2 {
		t.Fatalf("重复巡检不应再 bump，实际 %d→%d", v2, got)
	}
	audit2, _ := os.ReadFile(filepath.Join(s.env.PanelHome, "audit.log"))
	if strings.Count(string(audit2), "自动停用订阅") != strings.Count(string(audit), "自动停用订阅") {
		t.Fatalf("重复巡检不应重复记审计：%s", string(audit2))
	}
}

// TestExpiryBoundary1491 到期日当天仍可用、次日才停；写坏的到期按不过期处理。
func TestExpiryBoundary1491(t *testing.T) {
	s := newTestServer1400(t)
	seedExpiryUsers1491(s)
	// 今天 12:00，到期日当天（23:59:59）还没过。
	s.enforceUserExpiry(now1491())
	if u := findSubUserByID(s.cfg.SubUsers, "su-1491-today"); u == nil || u.Disabled {
		t.Fatalf("到期日当天不应停用，实际 %+v", u)
	}
	// 次日 00:00 已过。
	s.enforceUserExpiry(time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
	if u := findSubUserByID(s.cfg.SubUsers, "su-1491-today"); u == nil || !u.Disabled || u.DisabledReason != "expired" {
		t.Fatalf("次日应停用且原因 expired，实际 %+v", u)
	}
	// 写坏的到期：怎么扫都不停。
	if u := findSubUserByID(s.cfg.SubUsers, "su-1491-bad"); u == nil || u.Disabled {
		t.Fatalf("到期写坏的用户按不过期处理，实际 %+v", u)
	}
}

// TestExpiryUpgradesTrafficToBoth1491 已因流量停用的用户又到期 → "both"，
// 保持停用；纯原因升级不 bump 节点。
func TestExpiryUpgradesTrafficToBoth1491(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	writeRealmStubs1403(t, s)
	createNode1400(t, h, cookie, "新落地-01", "203.0.113.1")
	// 只造一个已到期用户（避免 seed 里的 ims 也被巡检停用、干扰 bump 计数）。
	s.cfg.SubUsers = []SubUser{{ID: "su-1491-exp", Name: "已到期用户", ExpiresAt: "2026-12-07T23:59:59Z"}}
	if code, body := authed1400(t, h, cookie, "PUT", "/api/v1/nodes/1/users", `{"user_ids":null}`); code != 200 {
		t.Fatalf("节点指派全部应 200，实际 %d：%s", code, body)
	}
	if changed, err := s.applyDisableUserForwardsLocked(userSubKey("subuser", "su-1491-exp"), "traffic"); !changed || err != nil {
		t.Fatalf("先因流量停用应成功：changed=%v err=%v", changed, err)
	}
	vBefore := nodeVersion1402(t, s, 1)
	s.enforceUserExpiry(now1491())
	u := findSubUserByID(s.cfg.SubUsers, "su-1491-exp")
	if u == nil || !u.Disabled || u.DisabledReason != "both" {
		t.Fatalf("流量停用＋到期后原因应为 both，实际 %+v", u)
	}
	if got := nodeVersion1402(t, s, 1); got != vBefore {
		t.Fatalf("纯原因升级不应 bump 节点，实际 %d→%d", vBefore, got)
	}
}

// TestTrafficDisableUpgradesExpiredToBoth1491 已因到期停用的用户流量又到
// 100% → "both"（反方向升级也走同一条路）。
func TestTrafficDisableUpgradesExpiredToBoth1491(t *testing.T) {
	s := newTestServer1400(t)
	seedExpiryUsers1491(s)
	s.enforceUserExpiry(now1491())
	u := findSubUserByID(s.cfg.SubUsers, "su-1491-exp")
	if u == nil || u.DisabledReason != "expired" {
		t.Fatalf("先到期停用，原因应为 expired，实际 %+v", u)
	}
	if changed, err := s.applyDisableUserForwardsLocked(userSubKey("subuser", "su-1491-exp"), "traffic"); !changed || err != nil {
		t.Fatalf("再因流量停用应返回 changed：changed=%v err=%v", changed, err)
	}
	if u.DisabledReason != "both" {
		t.Fatalf("到期停用＋流量到 100%% 后原因应为 both，实际 %q", u.DisabledReason)
	}
}

// TestManualDisableNotUpgraded1491 手动停用的用户又到期 → 原因保持
// "手动停用"，自动原因不改写它。
func TestManualDisableNotUpgraded1491(t *testing.T) {
	s := newTestServer1400(t)
	seedExpiryUsers1491(s)
	if changed, err := s.applyDisableUserForwardsLocked(userSubKey("subuser", "su-1491-exp"), "手动停用"); !changed || err != nil {
		t.Fatalf("先手动停用应成功：changed=%v err=%v", changed, err)
	}
	s.enforceUserExpiry(now1491())
	u := findSubUserByID(s.cfg.SubUsers, "su-1491-exp")
	if u == nil || !u.Disabled || u.DisabledReason != "手动停用" {
		t.Fatalf("手动停用＋到期后原因应保持“手动停用”，实际 %+v", u)
	}
}

// setExpiry1491 给合成用户改到期（模拟编辑处理器里 ExpiresAt 赋值之后）。
func setExpiry1491(s *Server, key, expiresAt string) {
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return
	}
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil {
			u.ExpiresAt = expiresAt
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil {
			ims.ExpiresAt = expiresAt
		}
	}
}

// TestRenewalResume1491 续期恢复三态：expired→恢复、both→traffic、
// traffic→不动；没续期（仍过期）→不动。
func TestRenewalResume1491(t *testing.T) {
	s := newTestServer1400(t)
	seedExpiryUsers1491(s)
	key := userSubKey("subuser", "su-1491-exp")
	// 1. expired → 续期到未来 → 恢复。
	s.enforceUserExpiry(now1491())
	setExpiry1491(s, key, "2027-01-31T23:59:59Z")
	if !s.maybeResumeExpiredUser(key) {
		t.Fatal("expired 用户续期后应完全恢复")
	}
	u := findSubUserByID(s.cfg.SubUsers, "su-1491-exp")
	if u == nil || u.Disabled || u.DisabledReason != "" {
		t.Fatalf("恢复后停用标志与原因应清掉，实际 %+v", u)
	}
	// 2. both → 续期到未来 → 降级成 traffic、保持停用。
	if _, err := s.applyDisableUserForwardsLocked(key, "traffic"); err != nil {
		t.Fatalf("再因流量停用失败：%v", err)
	}
	setExpiry1491(s, key, "2026-12-07T23:59:59Z")
	s.enforceUserExpiry(now1491())
	if u.DisabledReason != "both" {
		t.Fatalf("流量停用＋到期后原因应为 both，实际 %q", u.DisabledReason)
	}
	setExpiry1491(s, key, "2027-01-31T23:59:59Z")
	if s.maybeResumeExpiredUser(key) {
		t.Fatal("both 用户续期后不应完全恢复（流量原因还在）")
	}
	if u == nil || !u.Disabled || u.DisabledReason != "traffic" {
		t.Fatalf("both 用户续期后应降级成 traffic、保持停用，实际 %+v", u)
	}
	// 3. traffic → 续期 → 不动。
	setExpiry1491(s, key, "2026-12-07T23:59:59Z")
	if s.maybeResumeExpiredUser(key) {
		t.Fatal("traffic 用户续期不应恢复（流量原因还在）")
	}
	if u == nil || !u.Disabled || u.DisabledReason != "traffic" {
		t.Fatalf("traffic 用户续期后应保持 traffic 停用，实际 %+v", u)
	}
	// 4. expired 但没续期（仍过期）→ 不动。
	u.Disabled = true
	u.DisabledReason = "expired"
	setExpiry1491(s, key, "2026-12-07T23:59:59Z")
	if s.maybeResumeExpiredUser(key) {
		t.Fatal("仍过期的用户续期恢复应不动")
	}
	if u == nil || !u.Disabled || u.DisabledReason != "expired" {
		t.Fatalf("仍过期的用户应保持 expired 停用，实际 %+v", u)
	}
}

// TestResumeSubRefusesExpired1491 手动启用已到期用户应拒绝并指路续期，
// 而不是先恢复、1 分钟后又被巡检重新停用（还多发一条 Telegram）。
// 未到期用户手动停用后仍能恢复（回归：到期门不挡正常恢复）。
func TestResumeSubRefusesExpired1491(t *testing.T) {
	s := newTestServer1400(t)
	seedExpiryUsers1491(s)
	// 给已到期用户一个上限且用量为 0：没有到期门时 resumeSub 会直接恢复。
	u := findSubUserByID(s.cfg.SubUsers, "su-1491-exp")
	if u == nil {
		t.Fatal("应找到 su-1491-exp")
	}
	u.TrafficLimitBytes = 100 * 1024 * 1024
	s.enforceUserExpiry(now1491())
	if !u.Disabled || u.DisabledReason != "expired" {
		t.Fatalf("巡检后应为 expired 停用，实际 %+v", u)
	}
	if err := s.resumeSub("subuser", "su-1491-exp"); err == nil {
		t.Fatal("手动启用已到期用户应拒绝")
	} else if !strings.Contains(err.Error(), "续期") {
		t.Fatalf("拒绝原因应指路续期，实际 %q", err.Error())
	}
	if !u.Disabled || u.DisabledReason != "expired" {
		t.Fatalf("拒绝后应保持 expired 停用，实际 %+v", u)
	}
	// 未到期用户手动停用后仍能恢复。
	fu := findSubUserByID(s.cfg.SubUsers, "su-1491-future")
	if fu == nil {
		t.Fatal("应找到 su-1491-future")
	}
	fu.Disabled = true
	fu.DisabledReason = "手动停用"
	if err := s.resumeSub("subuser", "su-1491-future"); err != nil {
		t.Fatalf("未到期用户手动恢复应成功：%v", err)
	}
	if fu.Disabled || fu.DisabledReason != "" {
		t.Fatalf("恢复后停用标志与原因应清掉，实际 %+v", fu)
	}
}

// TestTopUpDoesNotResumeExpired1491 续流量不恢复已过期用户：
// expired 与 both 的用户，调高上限后 maybeResumeUser 都应不动。
func TestTopUpDoesNotResumeExpired1491(t *testing.T) {
	s := newTestServer1400(t)
	seedExpiryUsers1491(s)
	key := userSubKey("subuser", "su-1491-exp")
	u := findSubUserByID(s.cfg.SubUsers, "su-1491-exp")
	u.TrafficLimitBytes = 10 * 1024 * 1024
	u.TrafficLimitMode = "monthly"
	s.enforceUserExpiry(now1491())
	if u.DisabledReason != "expired" {
		t.Fatalf("应先到期停用，实际 %+v", u)
	}
	if s.maybeResumeUser(key, 20*1024*1024, "monthly") {
		t.Fatal("续流量不应恢复 expired 用户")
	}
	if !u.Disabled || u.DisabledReason != "expired" {
		t.Fatalf("续流量后 expired 用户应保持停用，实际 %+v", u)
	}
	// both 也一样。
	if _, err := s.applyDisableUserForwardsLocked(key, "traffic"); err != nil {
		t.Fatalf("补流量停用失败：%v", err)
	}
	if u.DisabledReason != "both" {
		t.Fatalf("应为 both，实际 %q", u.DisabledReason)
	}
	if s.maybeResumeUser(key, 30*1024*1024, "monthly") {
		t.Fatal("续流量不应恢复 both 用户")
	}
	if !u.Disabled || u.DisabledReason != "both" {
		t.Fatalf("续流量后 both 用户应保持停用，实际 %+v", u)
	}
}

// TestRenewalDoesNotResumeTraffic1491 续期不恢复流量用完用户。
func TestRenewalDoesNotResumeTraffic1491(t *testing.T) {
	s := newTestServer1400(t)
	seedExpiryUsers1491(s)
	key := userSubKey("subuser", "su-1491-future")
	u := findSubUserByID(s.cfg.SubUsers, "su-1491-future")
	if _, err := s.applyDisableUserForwardsLocked(key, "traffic"); err != nil {
		t.Fatalf("先因流量停用失败：%v", err)
	}
	setExpiry1491(s, key, "2027-01-31T23:59:59Z")
	if s.maybeResumeExpiredUser(key) {
		t.Fatal("续期不应恢复 traffic 用户")
	}
	if !u.Disabled || u.DisabledReason != "traffic" {
		t.Fatalf("续期后 traffic 用户应保持停用，实际 %+v", u)
	}
}

// seedMonthlyUser1491 造一个开了月度限流的合成用户（周期翻转测试用）。
func seedMonthlyUser1491(s *Server, id, reason string, disabled bool) *SubUser {
	u := SubUser{
		ID: id, Name: "月度用户 " + id,
		TrafficLimitBytes: 10 * 1024 * 1024, TrafficLimitMode: "monthly",
		ResetMode: "monthly", ResetDay: 1, NextResetAt: "2026-12-01T00:00:00Z",
		Disabled: disabled, DisabledReason: reason,
		ExpiresAt: "2027-01-31T23:59:59Z",
	}
	s.cfg.SubUsers = append(s.cfg.SubUsers, u)
	return findSubUserByID(s.cfg.SubUsers, id)
}

// TestRolloverDowngradesBoth1491 周期翻转：both → expired、保持停用，
// 转发保持停用（不跟着放开）。
func TestRolloverDowngradesBoth1491(t *testing.T) {
	s := newTestServer1400(t)
	u := seedMonthlyUser1491(s, "su-1491-both", "both", true)
	s.cfg.UserForwards = append(s.cfg.UserForwards, UserForward{
		Key: userSubKey("subuser", "su-1491-both"), SubKind: "subuser", SubID: "su-1491-both",
		Disabled: true, LimitBytes: 10 * 1024 * 1024, LimitMode: "monthly",
		ResetMode: "monthly", ResetDay: 1, NextResetAt: "2026-12-01T00:00:00Z",
	})
	if !s.rollUserPeriods(now1491()) {
		t.Fatal("周期应翻转")
	}
	if !u.Disabled || u.DisabledReason != "expired" {
		t.Fatalf("both 用户翻周期后应降级成 expired、保持停用，实际 %+v", u)
	}
	fwd := s.cfg.UserForwards[0]
	if !fwd.Disabled {
		t.Fatal("both 用户翻周期后转发应保持停用")
	}
}

// TestRolloverResumesTrafficOnly1491 周期翻转：traffic → 完全恢复，转发也恢复。
func TestRolloverResumesTrafficOnly1491(t *testing.T) {
	s := newTestServer1400(t)
	u := seedMonthlyUser1491(s, "su-1491-tr", "traffic", true)
	s.cfg.UserForwards = append(s.cfg.UserForwards, UserForward{
		Key: userSubKey("subuser", "su-1491-tr"), SubKind: "subuser", SubID: "su-1491-tr",
		Disabled: true, LimitBytes: 10 * 1024 * 1024, LimitMode: "monthly",
		ResetMode: "monthly", ResetDay: 1, NextResetAt: "2026-12-01T00:00:00Z",
	})
	if !s.rollUserPeriods(now1491()) {
		t.Fatal("周期应翻转")
	}
	if u.Disabled || u.DisabledReason != "" {
		t.Fatalf("traffic 用户翻周期后应完全恢复，实际 %+v", u)
	}
	if s.cfg.UserForwards[0].Disabled {
		t.Fatal("traffic 用户翻周期后转发应恢复")
	}
}

// TestRolloverKeepsManualDisabled1491 周期翻转：手动停用的用户保持停用，
// 转发也保持停用（旧行为会把转发偷偷放开，1.4.91 修掉）。
func TestRolloverKeepsManualDisabled1491(t *testing.T) {
	s := newTestServer1400(t)
	u := seedMonthlyUser1491(s, "su-1491-man", "手动停用", true)
	s.cfg.UserForwards = append(s.cfg.UserForwards, UserForward{
		Key: userSubKey("subuser", "su-1491-man"), SubKind: "subuser", SubID: "su-1491-man",
		Disabled: true, LimitBytes: 10 * 1024 * 1024, LimitMode: "monthly",
		ResetMode: "monthly", ResetDay: 1, NextResetAt: "2026-12-01T00:00:00Z",
	})
	if !s.rollUserPeriods(now1491()) {
		t.Fatal("周期应翻转")
	}
	if !u.Disabled || u.DisabledReason != "手动停用" {
		t.Fatalf("手动停用用户翻周期后应保持停用，实际 %+v", u)
	}
	if !s.cfg.UserForwards[0].Disabled {
		t.Fatal("手动停用用户翻周期后转发应保持停用")
	}
}

// TestExpirySweepCentralUser1491 带远程落地的过期用户走 disableCentralUser：
// 本地停用且原因 expired；远程下发失败（127.0.0.1:1 拒绝连接）不阻塞、不挂起。
func TestExpirySweepCentralUser1491(t *testing.T) {
	s := newTestServer1400(t)
	s.cfg.Remotes = append(s.cfg.Remotes, RemotePanel{ID: "rm-1491", Name: "远程测试", BaseURL: "http://127.0.0.1:1"})
	s.cfg.SubUsers = append(s.cfg.SubUsers, SubUser{
		ID: "su-1491-central", Name: "带远程落地的过期用户",
		ExpiresAt: "2026-12-07T23:59:59Z",
		Selection: []SubSelection{{Panel: "rm-1491"}, {Panel: "local"}},
	})
	if tgt, ok := s.centralUserTargetForKey(userSubKey("subuser", "su-1491-central")); !ok || tgt.key != "subuser:su-1491-central" || len(tgt.sel) != 2 {
		t.Fatalf("centralUserTargetForKey 应拼出该用户的 target：%+v ok=%v", tgt, ok)
	}
	s.enforceUserExpiry(now1491())
	u := findSubUserByID(s.cfg.SubUsers, "su-1491-central")
	if u == nil || !u.Disabled || u.DisabledReason != "expired" {
		t.Fatalf("带远程落地的过期用户应停用且原因 expired，实际 %+v", u)
	}
}

// TestCentralResumeSkipsExpired1491 central 自动恢复分支挡到期用户：
// expired／both 的不恢复；traffic 的恢复。
func TestCentralResumeSkipsExpired1491(t *testing.T) {
	s := newTestServer1400(t)
	s.cfg.Remotes = append(s.cfg.Remotes, RemotePanel{ID: "rm-1491", Name: "远程测试", BaseURL: "http://127.0.0.1:1"})
	seedExpiryUsers1491(s)
	u := findSubUserByID(s.cfg.SubUsers, "su-1491-exp")
	u.Selection = []SubSelection{{Panel: "rm-1491"}}
	s.enforceUserExpiry(now1491())
	tgt, ok := s.centralUserTargetForKey(userSubKey("subuser", "su-1491-exp"))
	if !ok {
		t.Fatal("应拼出 central target")
	}
	s.resumeCentralUser(tgt)
	if !u.Disabled || u.DisabledReason != "expired" {
		t.Fatalf("central 自动恢复不应恢复 expired 用户，实际 %+v", u)
	}
	// both 也不恢复。
	if _, err := s.applyDisableUserForwardsLocked(userSubKey("subuser", "su-1491-exp"), "traffic"); err != nil {
		t.Fatalf("补流量停用失败：%v", err)
	}
	if u.DisabledReason != "both" {
		t.Fatalf("应为 both，实际 %q", u.DisabledReason)
	}
	s.resumeCentralUser(tgt)
	if !u.Disabled || u.DisabledReason != "both" {
		t.Fatalf("central 自动恢复不应恢复 both 用户，实际 %+v", u)
	}
	// traffic 的恢复。
	u2 := findSubUserByID(s.cfg.SubUsers, "su-1491-future")
	u2.Selection = []SubSelection{{Panel: "rm-1491"}}
	if _, err := s.applyDisableUserForwardsLocked(userSubKey("subuser", "su-1491-future"), "traffic"); err != nil {
		t.Fatalf("先因流量停用失败：%v", err)
	}
	tgt2, _ := s.centralUserTargetForKey(userSubKey("subuser", "su-1491-future"))
	s.resumeCentralUser(tgt2)
	if u2.Disabled || u2.DisabledReason != "" {
		t.Fatalf("central 自动恢复应恢复 traffic 用户，实际 %+v", u2)
	}
}

// TestExpirySweepViaHTTP1491 走一遍编辑接口续期：过期停用后，把到期改到
// 未来日期，编辑应恢复启用（列表 traffic_disabled 清掉）。
func TestExpirySweepViaHTTP1491(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	writeRealmStubs1403(t, s)
	seedExpiryUsers1491(s)
	s.enforceUserExpiry(now1491())
	u := findSubUserByID(s.cfg.SubUsers, "su-1491-exp")
	if u == nil || !u.Disabled {
		t.Fatalf("应先到期停用，实际 %+v", u)
	}
	code, body := authed1400(t, h, cookie, "PUT", "/api/v1/subscriptions/users/su-1491-exp", `{"name":"已到期用户","expires_at":"2027-01-31"}`)
	if code != 200 {
		t.Fatalf("续期编辑应 200，实际 %d：%s", code, body)
	}
	if u.Disabled || u.DisabledReason != "" {
		t.Fatalf("续期编辑后应恢复启用，实际 %+v", u)
	}
	item := findItem1403(t, subUsers1403(t, h, cookie), "su-1491-exp")
	if item["traffic_disabled"] == true {
		t.Fatalf("续期后列表 traffic_disabled 应清除：%v", item)
	}
}

// TestUpgradeReasonHelper1491 原因升级小函数的真值表。
func TestUpgradeReasonHelper1491(t *testing.T) {
	cases := []struct {
		cur, next, want string
		changed         bool
	}{
		{"traffic", "expired", "both", true},
		{"expired", "traffic", "both", true},
		{"traffic", "traffic", "traffic", false},
		{"expired", "expired", "expired", false},
		{"both", "traffic", "both", false},
		{"both", "expired", "both", false},
		{"手动停用", "expired", "手动停用", false},
		{"手动停用", "traffic", "手动停用", false},
		{"", "traffic", "", false},
	}
	for _, c := range cases {
		cur := c.cur
		if got := upgradeDisabledReason(&cur, c.next); got != c.changed || cur != c.want {
			t.Fatalf("upgradeDisabledReason(%q, %q) 应为 (%v, %q)，实际 (%v, %q)", c.cur, c.next, c.changed, c.want, got, cur)
		}
	}
}

// TestClearDisabledCause1491 原因清除小函数的真值表。
func TestClearDisabledCause1491(t *testing.T) {
	cases := []struct {
		disabled bool
		reason   string
		cause    string
		resumed  bool
		wantR    string
	}{
		{true, "traffic", "traffic", true, ""},
		{true, "expired", "expired", true, ""},
		{true, "both", "traffic", false, "expired"},
		{true, "both", "expired", false, "traffic"},
		{true, "traffic", "expired", false, "traffic"},
		{true, "expired", "traffic", false, "expired"},
		{true, "手动停用", "traffic", false, "手动停用"},
		{true, "手动停用", "expired", false, "手动停用"},
		{false, "traffic", "traffic", false, "traffic"},
		{false, "", "traffic", false, ""},
	}
	for _, c := range cases {
		disabled, reason, warned := c.disabled, c.reason, true
		if got := clearDisabledCauseOnRecord(&disabled, &reason, &warned, c.cause, otherReason1491(c.cause)); got != c.resumed || reason != c.wantR {
			t.Fatalf("clear(%v, %q, %q) 应为 resumed=%v reason=%q，实际 resumed=%v reason=%q", c.disabled, c.reason, c.cause, c.resumed, c.wantR, got, reason)
		}
	}
}

func otherReason1491(cause string) string {
	if cause == "traffic" {
		return "expired"
	}
	return "traffic"
}

// TestDisabledReasonDisplay1491 列表行停用原因的后端字段：expired／both
// 原样下发，前端 disabledReasonText 已有映射（jsdom test-1491.js 覆盖显示）。
func TestDisabledReasonDisplay1491(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	seedExpiryUsers1491(s)
	s.enforceUserExpiry(now1491())
	if _, err := s.applyDisableUserForwardsLocked(userSubKey("subuser", "su-1491-future"), "traffic"); err != nil {
		t.Fatalf("停用失败：%v", err)
	}
	items := subUsers1403(t, h, cookie)
	exp := findItem1403(t, items, "su-1491-exp")
	if exp["disabled_reason"] != "expired" {
		t.Fatalf("已到期用户列表 disabled_reason 应为 expired：%v", exp)
	}
	// future 用户先 traffic 停用、再到期：both。
	setExpiry1491(s, userSubKey("subuser", "su-1491-future"), "2026-12-07T23:59:59Z")
	s.enforceUserExpiry(now1491())
	items = subUsers1403(t, h, cookie)
	fut := findItem1403(t, items, "su-1491-future")
	if fut["disabled_reason"] != "both" {
		t.Fatalf("traffic＋到期用户列表 disabled_reason 应为 both：%v", fut)
	}
	if fut["traffic_disabled"] != true {
		t.Fatalf("both 用户列表 traffic_disabled 应为 true：%v", fut)
	}
}
