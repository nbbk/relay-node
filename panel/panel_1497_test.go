package main

// ---------- v1.4.97：普通 VLESS+REALITY 入站 Flow 回填 ----------
//
// 背景（1.4.96 的遗留问题，用户 2026-12-09 定下一版修）：
// 手工新建的普通 VLESS+REALITY 入站同样 Flow 为空——添加入站表单
// 不发 flow 字段，applyInboundRequest 的补 vision 只针对中转专用，
// 普通入站存值仍为空；但订阅链接生成器空 Flow 默认补
// xtls-rprx-vision，agent 按存值渲染、空就不带 flow，拿 A 链接原样
// 连会失败。1.4.95 之前就存在，不是 1.4.95 回归。
// 修法：backfillRelayVisionFlow 去掉 RelayOnly 条件，任何 VLESS＋
// transport=reality＋security=reality＋Flow 为空的入站都补 vision
// （函数名沿用 1.4.96）；新建／改勾／启动回填都走同一条路；XHTTP、
// HY2、VLESS+TCP 不碰；已有非空 Flow 保持不动。
// 回归用例：①静态（版本／CHANGELOG／教程）；② 新建普通 VLESS+
// REALITY 入站 Flow 为 vision，新建 HY2／XHTTP 的 Flow 仍为空；
// ③ 改勾（编辑一次、不发 flow）补 vision；④ 启动回填五种情形；
// ⑤ A／B 链接 flow 参数与服务端存值一致。
// 用法：go test -run Test.*1497 .

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVersion1497 版本号与 VERSION 文件都是 1.4.103。
func TestVersion1497(t *testing.T) {
	if Version != "1.4.103" {
		t.Fatalf("Version 应为 1.4.103，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.103" {
		t.Fatalf("VERSION 文件应为 1.4.103，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1497 CHANGELOG 有 v1.4.103 一节（置顶，在 v1.4.102 之上），
// 写明 1.4.103 的内容（弹窗选、新建、radio）；v1.4.102 一节仍在下面，仍提七套主题、布局、液态玻璃（历史不动）；v1.4.101 一节仍在下面，仍提 液态玻璃、置顶栏、弹簧（历史不动）；v1.4.98 一节仍在下面，仍提
// 感叹号、说明弹窗、入站编辑（历史不动）；v1.4.97 一节仍在下面，仍提
// 普通、Flow、回填（历史不动）；v1.4.96 一节仍在下面，仍提
// 确认框、下拉、Flow（历史不动）。
func TestChangelog1497(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.103") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.103 一节")
	}
	if strings.Index(s, "### v1.4.103") > strings.Index(s, "### v1.4.102") {
		t.Fatal("CHANGELOG.md 里 v1.4.103 一节应在 v1.4.102 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.103"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"弹窗选", "新建", "radio"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.103 一节应提到：%s", want)
		}
	}
	// v1.4.102 一节仍在下面，历史内容不动：仍提 七套主题、布局、液态玻璃。
	sec102 := s[strings.Index(s, "### v1.4.102"):]
	if i := strings.Index(sec102[10:], "\n### v"); i >= 0 {
		sec102 = sec102[:10+i]
	}
	for _, want := range []string{"七套主题", "布局", "液态玻璃"} {
		if !strings.Contains(sec102, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.102 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.102") > strings.Index(s, "### v1.4.101") {
		t.Fatal("CHANGELOG.md 里 v1.4.102 一节应在 v1.4.101 之上（历史）")
	}
	// v1.4.101 一节仍在下面，历史内容不动：仍提 液态玻璃、置顶栏、弹簧。
	sec101 := s[strings.Index(s, "### v1.4.101"):]
	if i := strings.Index(sec101[10:], "\n### v"); i >= 0 {
		sec101 = sec101[:10+i]
	}
	for _, want := range []string{"液态玻璃", "置顶栏", "弹簧"} {
		if !strings.Contains(sec101, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.101 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.101") > strings.Index(s, "### v1.4.100") {
		t.Fatal("CHANGELOG.md 里 v1.4.101 一节应在 v1.4.100 之上（历史）")
	}
	// v1.4.100 一节仍在下面，历史内容不动：仍提 C 链接、上游孪生、upstream_twin_of。
	sec100 := s[strings.Index(s, "### v1.4.100"):]
	if i := strings.Index(sec100[10:], "\n### v"); i >= 0 {
		sec100 = sec100[:10+i]
	}
	for _, want := range []string{"C 链接", "上游孪生", "upstream_twin_of"} {
		if !strings.Contains(sec100, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.100 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.100") > strings.Index(s, "### v1.4.99") {
		t.Fatal("CHANGELOG.md 里 v1.4.100 一节应在 v1.4.99 之上（历史）")
	}
	// v1.4.99 一节仍在下面，历史内容不动：仍提 出口 IP 版本、上游能力探测、egress_ip_version。
	sec99 := s[strings.Index(s, "### v1.4.99"):]
	if i := strings.Index(sec99[10:], "\n### v"); i >= 0 {
		sec99 = sec99[:10+i]
	}
	for _, want := range []string{"出口 IP 版本", "上游能力探测", "egress_ip_version"} {
		if !strings.Contains(sec99, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.99 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.99") > strings.Index(s, "### v1.4.98") {
		t.Fatal("CHANGELOG.md 里 v1.4.99 一节应在 v1.4.98 之上（历史）")
	}
	// v1.4.98 一节仍在下面，历史内容不动：仍提 感叹号、说明弹窗、入站编辑。
	sec98 := s[strings.Index(s, "### v1.4.98"):]
	if i := strings.Index(sec98[10:], "\n### v"); i >= 0 {
		sec98 = sec98[:10+i]
	}
	for _, want := range []string{"感叹号", "说明弹窗", "入站编辑"} {
		if !strings.Contains(sec98, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.98 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.98") > strings.Index(s, "### v1.4.97") {
		t.Fatal("CHANGELOG.md 里 v1.4.98 一节应在 v1.4.97 之上（历史）")
	}

	// v1.4.97 一节仍在下面，历史内容不动：仍提 普通、Flow、回填。
	sec97 := s[strings.Index(s, "### v1.4.97"):]
	if i := strings.Index(sec97[10:], "\n### v"); i >= 0 {
		sec97 = sec97[:10+i]
	}
	for _, want := range []string{"普通", "Flow", "回填"} {
		if !strings.Contains(sec97, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.97 一节应仍提到：%s", want)
		}
	}
	sec96 := s[strings.Index(s, "### v1.4.96"):]
	if i := strings.Index(sec96[10:], "\n### v"); i >= 0 {
		sec96 = sec96[:10+i]
	}
	for _, want := range []string{"确认框", "下拉", "Flow"} {
		if !strings.Contains(sec96, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.96 一节应仍提到：%s", want)
		}
	}
}

// TestTutorialVersion1497 仓库教程的版本现状句是 1.4.103，并提到普通
// VLESS 入站的 Flow（普通 VLESS+REALITY 入站的 Flow 同样是
// xtls-rprx-vision，与订阅链接里的 flow 参数一致）。
func TestTutorialVersion1497(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.103")
	}
	if !strings.Contains(string(tut), "普通 VLESS+REALITY 入站的 Flow 同样是 xtls-rprx-vision") {
		t.Fatal("TUTORIAL.md 应提到普通 VLESS 入站的 Flow（xtls-rprx-vision）")
	}
}

// TestOrdinaryVisionFlowCreate1497 新建接口：普通 VLESS+REALITY 入站
// Flow 为 xtls-rprx-vision（v1.4.97 起普通入站也补）；普通 HY2 与
// 普通 XHTTP 的 Flow 仍为空。
func TestOrdinaryVisionFlowCreate1497(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, ck, "node-flow-1497", "203.0.113.31")
	// 普通 VLESS+REALITY：Flow 应为 vision。
	_, ordinary := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.microsoft.com","multiplier":1}`)
	if flow, _ := ordinary["flow"].(string); flow != "xtls-rprx-vision" {
		t.Fatalf("新建普通 VLESS+REALITY 入站 Flow 应为 xtls-rprx-vision，实际 %q：%v", flow, ordinary)
	}
	// 普通 HY2：Flow 仍为空（普通入站端口不自动分配，填 443；与
	// TCP 443 的 VLESS 入站不冲突，端口冲突按 TCP/UDP 分开算）。
	_, hy2 := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"hy2-443","protocol":"hysteria2","transport":"quic","security":"tls","port":443,"sni":"hy2.example.com"}`)
	if flow, _ := hy2["flow"].(string); flow != "" {
		t.Fatalf("新建普通 HY2 入站 Flow 应为空，实际 %q", flow)
	}
	// 普通 XHTTP（VLESS+REALITY+XHTTP）：Flow 仍为空（Vision 在 Xray 里非法）。
	_, xhttp := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"xhttp-443","protocol":"vless","transport":"xhttp","security":"reality","port":8443,"sni":"www.microsoft.com"}`)
	if flow, _ := xhttp["flow"].(string); flow != "" {
		t.Fatalf("新建普通 XHTTP 入站 Flow 应为空，实际 %q", flow)
	}
}

// TestOrdinaryVisionFlowEdit1497 编辑接口：把 Flow 为空的普通
// VLESS+REALITY 入站编辑一次（不改 relay_only、不发 flow），Flow 补
// 成 vision。空 Flow 靠直接在 store 里清空来模拟（1.4.96 及之前攒
// 下的存量；新建接口在 1.4.97 已直接补 vision，API 路上造不出空
// Flow 的普通入站）。
func TestOrdinaryVisionFlowEdit1497(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, ck, "node-flow-edit-1497", "203.0.113.32")
	ibID, _ := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.microsoft.com","multiplier":1}`)
	s.nodes.mu.Lock()
	for _, n := range s.nodes.data.Nodes {
		if n.ID == id {
			for i := range n.Inbounds {
				if n.Inbounds[i].InboundID == ibID {
					n.Inbounds[i].Flow = ""
				}
			}
		}
	}
	s.nodes.mu.Unlock()
	base := "/api/v1/nodes/" + itoa1400(id) + "/inbounds/" + itoa1400(ibID)
	code, body := authed1400(t, h, ck, "PUT", base, `{"multiplier":1}`)
	if code != 200 {
		t.Fatalf("编辑普通入站应 200，实际 %d：%s", code, body)
	}
	edited := respMap1400(t, body)["inbound"].(map[string]any)
	if flow, _ := edited["flow"].(string); flow != "xtls-rprx-vision" {
		t.Fatalf("编辑一次后普通 VLESS+REALITY 入站 Flow 应补成 xtls-rprx-vision，实际 %q：%v", flow, edited)
	}
	if v, _ := edited["relay_only"].(bool); v {
		t.Fatalf("没改 relay_only，编辑后仍应是普通入站，实际 %v", edited["relay_only"])
	}
}

// TestOrdinaryVisionFlowBackfill1497 启动回填：nodes.json 里攒下的空
// Flow 入站，load() 后——普通 VLESS+REALITY 补成 vision（v1.4.97 起
// 扩到普通入站）；中转专用 VLESS+REALITY 也补 vision（1.4.96 行为
// 仍在）；普通 XHTTP、HY2 的空 Flow 不动；已有 vision 的保持。
func TestOrdinaryVisionFlowBackfill1497(t *testing.T) {
	dir := t.TempDir()
	inbounds := []NodeInbound{
		{InboundID: 1, NodeID: 1, InboundTag: "reality-443", Protocol: "vless", Transport: "reality", Security: "reality", Port: 443, Flow: "", RelayOnly: false, Enabled: true},
		{InboundID: 2, NodeID: 1, InboundTag: "reality-relay", Protocol: "vless", Transport: "reality", Security: "reality", Port: 18000, Flow: "", RelayOnly: true, Enabled: true},
		{InboundID: 3, NodeID: 1, InboundTag: "xhttp-443", Protocol: "vless", Transport: "xhttp", Security: "reality", Port: 8443, Flow: "", RelayOnly: false, Enabled: true},
		{InboundID: 4, NodeID: 1, InboundTag: "hy2-443", Protocol: "hysteria2", Transport: "quic", Security: "tls", Port: 443, Flow: "", RelayOnly: false, Enabled: true},
		{InboundID: 5, NodeID: 1, InboundTag: "reality-8443", Protocol: "vless", Transport: "reality", Security: "reality", Port: 8443, Flow: "xtls-rprx-vision", RelayOnly: false, Enabled: true},
	}
	data := nodeBackendStoreData{
		NextID: 2, NextInboundID: 6,
		Nodes: []*BackendNode{{ID: 1, Name: "backfill-node-1497", Address: "203.0.113.1", Inbounds: inbounds}},
	}
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("marshal nodes.json 失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nodes.json"), b, 0o600); err != nil {
		t.Fatalf("写 nodes.json 失败：%v", err)
	}
	st := newNodeBackendStore(dir)
	st.load()
	if len(st.data.Nodes) != 1 || len(st.data.Nodes[0].Inbounds) != 5 {
		t.Fatalf("load 后应有 1 节点 5 入站，实际 %+v", st.data.Nodes)
	}
	got := st.data.Nodes[0].Inbounds
	if got[0].Flow != "xtls-rprx-vision" {
		t.Fatalf("回填后普通 VLESS+REALITY 的 Flow 应为 xtls-rprx-vision，实际 %q", got[0].Flow)
	}
	if got[1].Flow != "xtls-rprx-vision" {
		t.Fatalf("回填后中转专用 VLESS+REALITY 的 Flow 应为 xtls-rprx-vision，实际 %q", got[1].Flow)
	}
	if got[2].Flow != "" {
		t.Fatalf("回填不应碰普通 XHTTP 的 Flow（Vision 在 Xray 里非法），实际 %q", got[2].Flow)
	}
	if got[3].Flow != "" {
		t.Fatalf("回填不应碰普通 HY2 的 Flow（HY2 没有 flow 概念），实际 %q", got[3].Flow)
	}
	if got[4].Flow != "xtls-rprx-vision" {
		t.Fatalf("已有 vision 的普通入站 Flow 应保持 vision，实际 %q", got[4].Flow)
	}
}

// TestOrdinaryVisionFlowLinkConsistent1497 一致性：1.4.97 之前普通入站
// 的 bug 现场——A 链接带 flow=xtls-rprx-vision（生成器默认补），与
// 服务端存值（空）不一致；回填后存值也是 vision，A 链接 flow 参数与
// 服务端一致；中转专用入站的 B 链接同样一致（1.4.96 行为仍在）。
func TestOrdinaryVisionFlowLinkConsistent1497(t *testing.T) {
	node := BackendNode{ID: 1, Name: "link-node-1497", Address: "203.0.113.1"}
	uuid := "11111111-2222-3333-4444-555555555555"
	// 普通入站：回填前 A 链接带 vision、存值为空——不一致。
	ordinary := hopInbound1476("reality-443", "vless", 443)
	ordinary.Flow = "" // 模拟 1.4.97 之前存下来的空 Flow
	before, ok := backendInboundLink(node, ordinary, uuid, "")
	if !ok {
		t.Fatal("回填前 A 链接应能生成")
	}
	if !strings.Contains(before.Link, "flow=xtls-rprx-vision") {
		t.Fatalf("A 链接应带 flow=xtls-rprx-vision，实际 %s", before.Link)
	}
	if ordinary.Flow != "" {
		t.Fatalf("回填前存值 Flow 应为空，实际 %q", ordinary.Flow)
	}
	// 回填后：存值也是 vision，与 A 链接参数一致。
	backfillRelayVisionFlow(&ordinary)
	if ordinary.Flow != "xtls-rprx-vision" {
		t.Fatalf("回填后存值 Flow 应为 xtls-rprx-vision，实际 %q", ordinary.Flow)
	}
	after, ok := backendInboundLink(node, ordinary, uuid, "")
	if !ok {
		t.Fatal("回填后 A 链接应能生成")
	}
	if !strings.Contains(after.Link, "flow="+ordinary.Flow) {
		t.Fatalf("回填后 A 链接 flow 参数应与服务端存值一致（%q），实际 %s", ordinary.Flow, after.Link)
	}
	// 中转专用入站：回填后 B 链接 flow 参数与服务端存值一致。
	relay := hopInbound1476("reality-relay", "vless", 18000)
	relay.RelayOnly = true
	relay.Multiplier = 2
	relay.Flow = ""
	backfillRelayVisionFlow(&relay)
	if relay.Flow != "xtls-rprx-vision" {
		t.Fatalf("回填后中转专用存值 Flow 应为 xtls-rprx-vision，实际 %q", relay.Flow)
	}
	blink, ok := backendInboundRelayLink(node, relay, uuid, "203.0.113.200", 30004)
	if !ok {
		t.Fatal("回填后 B 链接应能生成")
	}
	if !strings.Contains(blink.Link, "flow="+relay.Flow) {
		t.Fatalf("回填后 B 链接 flow 参数应与服务端存值一致（%q），实际 %s", relay.Flow, blink.Link)
	}
}
