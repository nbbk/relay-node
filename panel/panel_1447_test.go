package main

// v1.4.47：订阅分组到入站＋入站倍率显示与生效。
//
// 覆盖：
//   - 入站倍率计费：ingest 时按（用户，入站）乘 入站倍率×节点倍率×
//     中转倍率（归一化、上限 100）；tag 为空／查不到按节点倍率算；
//     入站总量不乘；之前已记的用量不追溯（只乘增量）。
//   - SubSelection 入站维度：canonicalSelection 规范化（去重／排序／
//     键含 #tag）、落地条目上的 Inbounds 丢掉、老数据（无 Inbounds）
//     = 全部入站；validateMergedSelectionEntries 放行本机节点条目并
//     校验入站 tag，远程节点条目在分组／用户那路仍拒绝。
//   - 勾选过滤：entryAllowedInbounds／selectionInboundsForNode／
//     intersectAllowed；backendSubLinksForUser 与 agent 文档
//     （nodeBackendUsersForNode）按勾选收窄；分组的节点条目跟组走，
//     落地回落仍按自己的勾选。
//   - 版本断言 1.4.47。

import (
	"os"
	"strings"
	"testing"
)

// ---------- 1. 入站倍率：ingest 三层相乘 ----------

func TestInboundMultiplierIngest1447(t *testing.T) {
	s, h, _, cert := setupTrafficNode1404(t)
	u1, _, _ := seedUsers1402(s)
	// 节点 1 的 reality-443 入站倍率 2（节点倍率 1、中转倍率 1）。
	s.nodes.mu.Lock()
	n := s.nodes.getNode(1)
	n.Inbounds = []NodeInbound{{InboundTag: "reality-443", Multiplier: 2}}
	_ = s.nodes.saveLocked()
	s.nodes.mu.Unlock()
	body := trafficBody1404(1, `[{"user_key":"`+u1+`","up":100,"down":200,"inbound_tag":"reality-443"}]`)
	if code, _ := postTraffic1404(t, h, cert, body); code != 200 {
		t.Fatalf("上报应 200，实际 %d", code)
	}
	up, down, _, _, _ := s.userTraffic.totals(u1)
	if up+down != 600 {
		t.Fatalf("入站倍率 2 时 300 应记成 600，实际 %d", up+down)
	}
	// 入站总量不乘倍率。
	s.nodes.mu.Lock()
	ib := s.nodes.getNode(1).InboundTraffic["reality-443"]
	s.nodes.mu.Unlock()
	if ib[0]+ib[1] != 1500 {
		t.Fatalf("入站总量不应乘倍率，应为 1500，实际 %v", ib)
	}
	// 入站倍率 60 × 节点倍率 2 = 120 → 钳到 100。
	s.nodes.mu.Lock()
	s.nodes.getNode(1).Multiplier = 2
	s.nodes.getNode(1).Inbounds[0].Multiplier = 60
	_ = s.nodes.saveLocked()
	s.nodes.mu.Unlock()
	body2 := strings.Replace(body, `"window_start":1000,"window_end":1060`, `"window_start":2000,"window_end":2060`, 1)
	if code, _ := postTraffic1404(t, h, cert, body2); code != 200 {
		t.Fatalf("上报应 200，实际 %d", code)
	}
	up, down, _, _, _ = s.userTraffic.totals(u1)
	if up+down != 600+300*100 {
		t.Fatalf("倍率乘积 120 应钳到 100，总量应为 %d，实际 %d", 600+300*100, up+down)
	}
	// tag 为空：只按节点倍率算（2 倍）。
	s.nodes.mu.Lock()
	s.nodes.getNode(1).Multiplier = 2
	s.nodes.getNode(1).Inbounds[0].Multiplier = 60
	_ = s.nodes.saveLocked()
	s.nodes.mu.Unlock()
	body3 := strings.Replace(body, `"window_start":1000,"window_end":1060`, `"window_start":3000,"window_end":3060`, 1)
	body3 = strings.Replace(body3, `"inbound_tag":"reality-443"`, `"inbound_tag":""`, 1)
	if code, _ := postTraffic1404(t, h, cert, body3); code != 200 {
		t.Fatalf("上报应 200，实际 %d", code)
	}
	up, down, _, _, _ = s.userTraffic.totals(u1)
	if up+down != 600+300*100+300*2 {
		t.Fatalf("空 tag 应只按节点倍率 2 算，总量应为 %d，实际 %d", 600+300*100+300*2, up+down)
	}
	// 查不到的 tag：同样只按节点倍率算。
	body4 := strings.Replace(body, `"window_start":1000,"window_end":1060`, `"window_start":4000,"window_end":4060`, 1)
	body4 = strings.Replace(body4, `"inbound_tag":"reality-443"`, `"inbound_tag":"no-such-tag"`, 1)
	if code, _ := postTraffic1404(t, h, cert, body4); code != 200 {
		t.Fatalf("上报应 200，实际 %d", code)
	}
	up, down, _, _, _ = s.userTraffic.totals(u1)
	if up+down != 600+300*100+300*2+300*2 {
		t.Fatalf("未知 tag 应只按节点倍率 2 算，总量应为 %d，实际 %d", 600+300*100+300*2+300*2, up+down)
	}
	// 入站倍率 0（老入站没填过）：按 1 算，不能把节点倍率拖掉。
	s.nodes.mu.Lock()
	s.nodes.getNode(1).Multiplier = 2
	s.nodes.getNode(1).Inbounds[0].Multiplier = 0
	_ = s.nodes.saveLocked()
	s.nodes.mu.Unlock()
	body5 := strings.Replace(body, `"window_start":1000,"window_end":1060`, `"window_start":5000,"window_end":5060`, 1)
	if code, _ := postTraffic1404(t, h, cert, body5); code != 200 {
		t.Fatalf("上报应 200，实际 %d", code)
	}
	up, down, _, _, _ = s.userTraffic.totals(u1)
	if up+down != 600+300*100+300*2+300*2+300*2 {
		t.Fatalf("入站倍率 0 应按 1 算、节点倍率 2 保留，总量应为 %d，实际 %d", 600+300*100+300*2+300*2+300*2, up+down)
	}
}

// effectiveInboundMultiplier 的单元口径：三层相乘、归一化、兜底。
func TestEffectiveInboundMultiplier1447(t *testing.T) {
	s := newTestServer1400(t)
	node := &BackendNode{ID: 1, Multiplier: 2, Inbounds: []NodeInbound{
		{InboundTag: "reality-443", Multiplier: 2},
		{InboundTag: "xhttp-443", Multiplier: 0.5},
	}}
	if got := s.effectiveInboundMultiplier(node, "reality-443"); got != 4 {
		t.Fatalf("reality 有效倍率 = %v, want 4（节点 2×入站 2）", got)
	}
	if got := s.effectiveInboundMultiplier(node, "xhttp-443"); got != 1 {
		t.Fatalf("xhttp 有效倍率 = %v, want 1（节点 2×入站 0.5）", got)
	}
	if got := s.effectiveInboundMultiplier(node, ""); got != 2 {
		t.Fatalf("空 tag 有效倍率 = %v, want 2（只按节点倍率）", got)
	}
	if got := s.effectiveInboundMultiplier(node, "no-such-tag"); got != 2 {
		t.Fatalf("未知 tag 有效倍率 = %v, want 2（只按节点倍率）", got)
	}
	if got := s.effectiveInboundMultiplier(nil, "reality-443"); got != 1 {
		t.Fatalf("空节点有效倍率 = %v, want 1", got)
	}
	// 0 值陷阱回归：入站倍率 0（老入站没填过）按 1 算，节点×中转倍率保留。
	zeroIn := &BackendNode{ID: 1, Multiplier: 2, Inbounds: []NodeInbound{
		{InboundTag: "reality-443", Multiplier: 0},
	}}
	if got := s.effectiveInboundMultiplier(zeroIn, "reality-443"); got != 2 {
		t.Fatalf("入站倍率 0 时有效倍率 = %v, want 2（节点 2×入站 1），不能掉到 1", got)
	}
	s.cfg.RelayMultiplier = 2
	if got := s.effectiveInboundMultiplier(zeroIn, "reality-443"); got != 4 {
		t.Fatalf("入站倍率 0、中转 2 时有效倍率 = %v, want 4（节点 2×中转 2×入站 1）", got)
	}
	// 同类陷阱（节点层）：节点倍率 0（老节点没填过）× 中转 2 应为 2，不是 1。
	if got := s.effectiveBackendMultiplier(&BackendNode{ID: 1, Multiplier: 0}); got != 2 {
		t.Fatalf("节点倍率 0、中转 2 时有效倍率 = %v, want 2", got)
	}
	s.cfg.RelayMultiplier = 0
	if got := s.effectiveBackendMultiplier(&BackendNode{ID: 1, Multiplier: 0}); got != 1 {
		t.Fatalf("节点倍率 0、中转 0 时有效倍率 = %v, want 1", got)
	}
}

// ---------- 2. SubSelection 规范化 ----------

func TestCanonicalSelectionInbounds1447(t *testing.T) {
	// 入站去重／去空／排序；同一节点不同入站是不同条目。
	sel, key := canonicalSelection([]SubSelection{
		{Panel: "local", Node: 1, Inbounds: []string{"xhttp-443", "reality-443", "reality-443", " ", ""}},
		{Panel: "local", Node: 1, Inbounds: []string{"reality-443"}},
		{Panel: "local", Node: 1},
		{Panel: "local", Landing: 2, Inbounds: []string{"reality-443"}},
	})
	if len(sel) != 4 {
		t.Fatalf("规范化后应为 4 条，实际 %d：%v", len(sel), sel)
	}
	// 排序：节点条目在前（按键）、落地条目在后；落地条目上的 Inbounds 丢掉。
	if sel[3].Landing != 2 || sel[3].Inbounds != nil {
		t.Fatalf("落地条目上的 Inbounds 应丢掉：%v", sel[3])
	}
	if len(sel[0].Inbounds) != 0 {
		t.Fatalf("节点条目（不勾入站）应无 Inbounds：%v", sel[0])
	}
	if len(sel[1].Inbounds) != 1 || sel[1].Inbounds[0] != "reality-443" {
		t.Fatalf("节点条目（单入站）不对：%v", sel[1])
	}
	if len(sel[2].Inbounds) != 2 || sel[2].Inbounds[0] != "reality-443" || sel[2].Inbounds[1] != "xhttp-443" {
		t.Fatalf("节点条目（多入站）应去重排序：%v", sel[2])
	}
	if key != "local:node:1,local:node:1#reality-443,local:node:1#reality-443,xhttp-443,local:2" {
		t.Fatalf("规范化键不对：%q", key)
	}
	// 顺序不同、同一份选择：键相同。
	_, key2 := canonicalSelection([]SubSelection{
		{Panel: "local", Node: 1},
		{Panel: "local", Landing: 2},
		{Panel: "local", Node: 1, Inbounds: []string{"xhttp-443", "reality-443"}},
		{Panel: "local", Node: 1, Inbounds: []string{"reality-443"}},
	})
	if key2 != key {
		t.Fatalf("顺序不同应是同一份选择：%q vs %q", key2, key)
	}
	// 老数据（无 Inbounds）= 全部入站：键里不带 #。
	_, keyOld := canonicalSelection([]SubSelection{{Panel: "local", Node: 1}})
	if keyOld != "local:node:1" {
		t.Fatalf("老数据键不对：%q", keyOld)
	}
}

func TestSelectionLandingHelpers1447(t *testing.T) {
	sel := []SubSelection{
		{Panel: "local", Node: 1, Inbounds: []string{"reality-443"}},
		{Panel: "local", Landing: 2},
	}
	if !selectionHasLanding(sel) {
		t.Fatalf("有落地条目时 selectionHasLanding 应为真")
	}
	if selectionHasLanding(sel[:1]) {
		t.Fatalf("只有节点条目时 selectionHasLanding 应为假")
	}
	if got := selectionLandingEntries(sel); len(got) != 1 || got[0].Landing != 2 {
		t.Fatalf("selectionLandingEntries 不对：%v", got)
	}
	if got := selectionNodeEntries(sel); len(got) != 1 || got[0].Node != 1 {
		t.Fatalf("selectionNodeEntries 不对：%v", got)
	}
	if !equalSelectionNodeEntries(sel, []SubSelection{{Panel: "local", Node: 1, Inbounds: []string{"reality-443"}}}) {
		t.Fatalf("节点条目相同应判相等")
	}
	if equalSelectionNodeEntries(sel, []SubSelection{{Panel: "local", Node: 1}}) {
		t.Fatalf("入站不同应判不相等（收窄 vs 全部）")
	}
	if !equalSelectionNodeEntries(nil, nil) || !equalSelectionNodeEntries([]SubSelection{}, nil) {
		t.Fatalf("空集合应判相等")
	}
}

// ---------- 3. 勾选过滤 helper ----------

func TestSelectionInboundFilter1447(t *testing.T) {
	node := &BackendNode{ID: 1, Inbounds: []NodeInbound{
		{InboundTag: "reality-443"}, {InboundTag: "xhttp-443"}, {InboundTag: "hy2-443"},
	}}
	// 没勾入站 = 不收窄。
	if got := entryAllowedInbounds(SubSelection{Panel: "local", Node: 1}, node); got != nil {
		t.Fatalf("没勾入站应返回 nil，实际 %v", got)
	}
	// 勾了 = 只留节点上真实存在的，按节点顺序。
	if got := entryAllowedInbounds(SubSelection{Panel: "local", Node: 1, Inbounds: []string{"hy2-443", "reality-443", "no-such"}}, node); len(got) != 2 || got[0] != "reality-443" || got[1] != "hy2-443" {
		t.Fatalf("entryAllowedInbounds 不对：%v", got)
	}
	// 全是未知 tag = 空切片（非 nil）：该节点一个入站都不出。
	if got := entryAllowedInbounds(SubSelection{Panel: "local", Node: 1, Inbounds: []string{"no-such"}}, node); got == nil || len(got) != 0 {
		t.Fatalf("全未知 tag 应返回空切片，实际 %v（nil=%v）", got, got == nil)
	}
	// selectionInboundsForNode：只认本机条目。
	sel := []SubSelection{
		{Panel: "remote-1", Node: 1, Inbounds: []string{"reality-443"}},
		{Panel: "local", Node: 1, Inbounds: []string{"xhttp-443"}},
	}
	if got := selectionInboundsForNode(sel, node); len(got) != 1 || got[0] != "xhttp-443" {
		t.Fatalf("selectionInboundsForNode 不对：%v", got)
	}
	if got := selectionInboundsForNode(sel, &BackendNode{ID: 2, Inbounds: node.Inbounds}); got != nil {
		t.Fatalf("没有该节点的条目应返回 nil，实际 %v", got)
	}
	// intersectAllowed：四种组合。
	if got := intersectAllowed(nil, nil); got != nil {
		t.Fatalf("nil/nil 应为 nil，实际 %v", got)
	}
	if got := intersectAllowed(nil, []string{"a"}); len(got) != 1 || got[0] != "a" {
		t.Fatalf("nil/收窄应取收窄：%v", got)
	}
	if got := intersectAllowed([]string{"a", "b"}, nil); len(got) != 2 {
		t.Fatalf("指派/nil 应取指派：%v", got)
	}
	if got := intersectAllowed([]string{"a", "b", "c"}, []string{"c", "a"}); len(got) != 2 || got[0] != "a" || got[1] != "c" {
		t.Fatalf("交集应按指派顺序：%v", got)
	}
	if got := intersectAllowed([]string{"a"}, []string{}); got == nil || len(got) != 0 {
		t.Fatalf("收窄为空切片时交集应为空切片，实际 %v", got)
	}
}

// ---------- 4. 校验：节点条目放行与入站 tag 校验 ----------

func TestValidateMergedSelectionNodeEntries1447(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	id := seedContractNode1420(t, s, h, cookie)
	// 本机节点＋存在的 tag：放行。
	if _, _, err := s.validateMergedSelectionEntries([]SubSelection{{Panel: "local", Node: id, Inbounds: []string{"reality-443"}}}, "k"); err != nil {
		t.Fatalf("本机节点＋合法 tag 应放行，实际 %v", err)
	}
	// 本机节点＋不勾入站：放行（= 全部入站）。
	if _, _, err := s.validateMergedSelectionEntries([]SubSelection{{Panel: "local", Node: id}}, "k"); err != nil {
		t.Fatalf("本机节点不勾入站应放行，实际 %v", err)
	}
	// 不存在的 tag：400 点名。
	if _, _, err := s.validateMergedSelectionEntries([]SubSelection{{Panel: "local", Node: id, Inbounds: []string{"no-such"}}}, "k"); err == nil || !strings.Contains(err.Error(), "no-such") {
		t.Fatalf("不存在的 tag 应 400 并点名，实际 %v", err)
	}
	// 不存在的节点：400。
	if _, _, err := s.validateMergedSelectionEntries([]SubSelection{{Panel: "local", Node: 9999}}, "k"); err == nil {
		t.Fatalf("不存在的节点应 400")
	}
	// 远程节点条目：分组／用户那路仍拒绝。
	if _, _, err := s.validateMergedSelectionEntries([]SubSelection{{Panel: "remote-1", Node: 3}}, "k"); err == nil || !strings.Contains(err.Error(), "本面板") {
		t.Fatalf("远程节点条目应拒绝并说明只认本面板，实际 %v", err)
	}
}

// ---------- 5. 订阅链接与 agent 文档按勾选收窄 ----------

func TestBackendSubLinksSelectionFilter1447(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	id := seedContractNode1420(t, s, h, cookie)
	u := findSubUserByID(s.cfg.SubUsers, "su-1420")
	if u == nil {
		t.Fatalf("契约用户没建起来")
	}
	// 不勾入站：3 条（reality、anytls、socks，契约）。
	if links := s.backendSubLinksForUser("subuser", "su-1420"); len(links) != 3 {
		t.Fatalf("不勾入站应有 3 条，实际 %d：%v", len(links), links)
	}
	// 只勾 reality-443：1 条。
	u.Selection = []SubSelection{{Panel: "local", Node: id, Inbounds: []string{"reality-443"}}}
	links := s.backendSubLinksForUser("subuser", "su-1420")
	if len(links) != 1 || !strings.Contains(links[0].Name, "reality-443") {
		t.Fatalf("只勾 reality 应有 1 条 reality 链接，实际 %v", links)
	}
	// 勾 anytls＋socks：2 条。
	u.Selection = []SubSelection{{Panel: "local", Node: id, Inbounds: []string{"anytls-443", "socks-1080"}}}
	links = s.backendSubLinksForUser("subuser", "su-1420")
	if len(links) != 2 {
		t.Fatalf("勾 anytls＋socks 应有 2 条，实际 %d：%v", len(links), links)
	}
	// agent 文档同口径收窄。
	node := s.nodes.getNode(id)
	users, _ := s.nodeBackendUsersForNode(node)
	found := false
	for _, cu := range users {
		if cu.UserID == "subuser:su-1420" {
			found = true
			if len(cu.Inbounds) != 2 || cu.Inbounds[0] != "anytls-443" || cu.Inbounds[1] != "socks-1080" {
				t.Fatalf("文档 inbounds 应为 [anytls-443 socks-1080]，实际 %v", cu.Inbounds)
			}
		}
	}
	if !found {
		t.Fatalf("文档里找不到契约用户")
	}
	// 清掉勾选：恢复 3 条，文档恢复全部（nil）。
	u.Selection = nil
	if links := s.backendSubLinksForUser("subuser", "su-1420"); len(links) != 3 {
		t.Fatalf("清掉勾选应恢复 3 条，实际 %d", len(links))
	}
	users, _ = s.nodeBackendUsersForNode(node)
	for _, cu := range users {
		if cu.UserID == "subuser:su-1420" && cu.Inbounds != nil {
			t.Fatalf("清掉勾选后文档 inbounds 应为 nil（全部），实际 %v", cu.Inbounds)
		}
	}
}

// ---------- 6. 分组：节点条目跟组走，落地回落自己的 ----------

func TestGroupNodeSelection1447(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	id := seedContractNode1420(t, s, h, cookie)
	u := findSubUserByID(s.cfg.SubUsers, "su-1420")
	if u == nil {
		t.Fatalf("契约用户没建起来")
	}
	// 组只勾了节点（没落地）：成员的落地回落自己的勾选，节点收窄跟组走。
	g := SubGroup{ID: "sg-1447", Name: "测试组", Selection: []SubSelection{
		{Panel: "local", Node: id, Inbounds: []string{"reality-443"}},
	}}
	s.cfg.SubGroups = append(s.cfg.SubGroups, g)
	u.GroupID = "sg-1447"
	u.Selection = []SubSelection{{Panel: "local", Landing: 2}}
	if got := s.effectiveSelectionForSubUser(u); len(got) != 1 || got[0].Landing != 2 {
		t.Fatalf("组没落地时生效落地集合应回落自己的，实际 %v", got)
	}
	if got := s.effectiveNodeSelectionForSubUser(u); len(got) != 1 || got[0].Node != id || len(got[0].Inbounds) != 1 || got[0].Inbounds[0] != "reality-443" {
		t.Fatalf("生效节点勾选应跟组走，实际 %v", got)
	}
	// 成员订阅只出 reality。
	if links := s.backendSubLinksForUser("subuser", "su-1420"); len(links) != 1 || !strings.Contains(links[0].Name, "reality-443") {
		t.Fatalf("组成员订阅应只出 reality，实际 %v", links)
	}
	// 组里有了落地条目：生效落地集合改用组的。
	s.cfg.SubGroups[0].Selection = append(s.cfg.SubGroups[0].Selection, SubSelection{Panel: "local", Landing: 5})
	if got := s.effectiveSelectionForSubUser(u); len(got) != 2 {
		t.Fatalf("组有落地时生效集合应用组的，实际 %v", got)
	}
	// 出组：恢复自己的。
	u.GroupID = ""
	if got := s.effectiveNodeSelectionForSubUser(u); len(got) != 0 {
		t.Fatalf("出组后生效节点勾选应用自己的（空），实际 %v", got)
	}
	if links := s.backendSubLinksForUser("subuser", "su-1420"); len(links) != 3 {
		t.Fatalf("出组后应恢复 3 条，实际 %d", len(links))
	}
}

// localNodeIDsFromSelection：只取本机节点 id，去重升序。
func TestLocalNodeIDsFromSelection1447(t *testing.T) {
	sel := []SubSelection{
		{Panel: "local", Node: 3},
		{Panel: "remote-1", Node: 2},
		{Panel: "local", Node: 1, Inbounds: []string{"reality-443"}},
		{Panel: "local", Node: 3},
		{Panel: "local", Landing: 2},
	}
	got := localNodeIDsFromSelection(sel)
	if len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("localNodeIDsFromSelection = %v, want [1 3]", got)
	}
}

// ---------- 7. 版本断言 ----------

func TestVersion1447(t *testing.T) {
	if Version != "1.4.100" {
		t.Fatalf("Version 应为 1.4.50，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.100" {
		t.Fatalf("VERSION 文件应为 1.4.50，实际 %q", strings.TrimSpace(string(vb)))
	}
}
