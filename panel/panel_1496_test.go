package main

// ---------- v1.4.96：中转专用入站两处前端回归＋VLESS Flow 回填 ----------
//
// 背景（1.4.95 实测定位，2026-12-09）：
// ① 建完中转专用入站不弹路由改指确认框；② 路由表单“目标入站”下拉
// 恒空。同根因：app.js 里两处调了不存在的 apiGet（全仓只有 api），
// try/catch 把 ReferenceError 吞了。确认框还缺中转机编号回退：管理
// 面板登记两台远程面板时，后端 resolveRelayProxyRemote("") 回 nil、
// 列表为空，须照抄 loadRelayRoutes 的默认选机逻辑。
// ③ 中转专用 VLESS 入站 Flow 为空导致 B 链接连不上：面板存的
// reality-443-中转专用 Flow 为空，订阅链接生成器空 Flow 默认补
// xtls-rprx-vision，agent 按存值渲染、空就不带 flow，带 vision 的
// 客户端对上没 flow 的服务端用户 0.5 秒失败、无 flow 的客户端正常。
// 修法全在面板：新建／改勾为中转专用时 VLESS+REALITY 的 Flow 写死
// vision；启动时回填已建的空 Flow 专用入站；XHTTP 与 HY2 不碰。
// 回归用例：①静态（版本／CHANGELOG／教程）；② app.js 守卫（全仓
// 无 apiGet，确认框与下拉的 fetch 真走 api 且带中转机编号回退）；
// ③ 新建中转专用 VLESS 入站 Flow 为 vision；④ 改勾为中转专用也
// 补 vision；⑤ 启动回填（只补中转专用 VLESS+REALITY 的空 Flow，
// XHTTP／HY2／普通入站不动）；⑥ B 链接 flow 参数与服务端存值一致。
// 用法：go test -run Test.*1496 .

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVersion1496 版本号与 VERSION 文件都是 1.4.100。
func TestVersion1496(t *testing.T) {
	if Version != "1.4.100" {
		t.Fatalf("Version 应为 1.4.100，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.100" {
		t.Fatalf("VERSION 文件应为 1.4.100，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1496 CHANGELOG 有 v1.4.96 一节（在 v1.4.95 之上，历史），
// 写明 1.4.96 的内容（确认框、下拉、Flow）；v1.4.95 一节仍在下面，仍提
// 中转专用、倍率（历史不动）。
func TestChangelog1496(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.96") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.96 一节")
	}
	if strings.Index(s, "### v1.4.96") > strings.Index(s, "### v1.4.95") {
		t.Fatal("CHANGELOG.md 里 v1.4.96 一节应在 v1.4.95 之上（历史）")
	}
	sec := s[strings.Index(s, "### v1.4.96"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"确认框", "下拉", "Flow"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.96 一节应提到：%s", want)
		}
	}
	sec95 := s[strings.Index(s, "### v1.4.95"):]
	if i := strings.Index(sec95[10:], "\n### v"); i >= 0 {
		sec95 = sec95[:10+i]
	}
	for _, want := range []string{"中转专用", "倍率"} {
		if !strings.Contains(sec95, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.95 一节应仍提到：%s", want)
		}
	}
}

// TestTutorialVersion1496 仓库教程的版本现状句是 1.4.100，并提到中转专用
// 入站与 Flow（VLESS+REALITY 的 Flow 是 xtls-rprx-vision）。
func TestTutorialVersion1496(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.100** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.100")
	}
	if !strings.Contains(string(tut), "中转专用入站") {
		t.Fatal("TUTORIAL.md 应提到中转专用入站")
	}
	if !strings.Contains(string(tut), "xtls-rprx-vision") {
		t.Fatal("TUTORIAL.md 应提到中转专用 VLESS 入站的 Flow（xtls-rprx-vision）")
	}
}

// TestNoApiGet1496 守卫：app.js 里不许再出现 apiGet（1.4.95 的两处
// 调用调了不存在的函数、报错又被 try/catch 吞掉，下拉恒空、确认框
// 恒不弹）；确认框的拉路由须带 zhexuexi_panel_id 并有 loadRelayRoutes
// 同款的回退（realm 在跑的那台重拉），下拉须走 api 拉入站列表。
func TestNoApiGet1496(t *testing.T) {
	b, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	s := string(b)
	if strings.Contains(s, "apiGet") {
		t.Fatal("web/app.js 里不应再有 apiGet（不存在的函数；1.4.95 回归）")
	}
	if !strings.Contains(s, "await api('/api/v1/nodes/' + encodeURIComponent(nodeId) + '/inbounds')") {
		t.Fatal("目标入站下拉应走 api 拉 /api/v1/nodes/{id}/inbounds")
	}
	// maybeOfferRelayRetarget 一节：带编号拉路由＋未 proxied 时回退重拉。
	i := strings.Index(s, "function maybeOfferRelayRetarget(")
	if i < 0 {
		t.Fatal("app.js 里应有 maybeOfferRelayRetarget")
	}
	j := strings.Index(s[i:], "\nasync function deleteRelayRoute(")
	if j < 0 {
		t.Fatal("maybeOfferRelayRetarget 后应有 deleteRelayRoute（取函数体边界失败）")
	}
	fn := s[i : i+j]
	for _, want := range []string{
		"zhexuexi_panel_id=",
		"relayRemotesCache",
		"local_relay === false && !r.proxied",
		"find((x) => x.realm)",
	} {
		if !strings.Contains(fn, want) {
			t.Fatalf("maybeOfferRelayRetarget 应含 %q（中转机编号回退）", want)
		}
	}
}

// TestRelayVisionFlowCreate1496 新建接口：中转专用 VLESS+REALITY 入站
// Flow 写死 xtls-rprx-vision；中转专用 HY2 的 Flow 仍为空（HY2 没有
// flow 概念）；普通 VLESS+REALITY 入站 Flow 也为 vision（v1.4.97 起
// 普通入站也补，与中转专用同款）。
func TestRelayVisionFlowCreate1496(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, ck, "node-flow", "203.0.113.21")
	_, _ = createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.microsoft.com","multiplier":1}`)
	// 中转专用 VLESS+REALITY：端口留空自动分配，Flow 应为 vision。
	_, relay := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-relay","protocol":"vless","transport":"reality","security":"reality","port":0,"sni":"www.microsoft.com","relay_only":true}`)
	flow, _ := relay["flow"].(string)
	if flow != "xtls-rprx-vision" {
		t.Fatalf("新建中转专用 VLESS+REALITY 入站 Flow 应为 xtls-rprx-vision，实际 %q：%v", flow, relay)
	}
	// 中转专用 HY2：Flow 仍为空。
	_, hy2relay := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"hy2-relay","protocol":"hysteria2","transport":"quic","security":"tls","port":0,"sni":"hy2.example.com","relay_only":true}`)
	if flow, _ := hy2relay["flow"].(string); flow != "" {
		t.Fatalf("新建中转专用 HY2 入站 Flow 应为空，实际 %q", flow)
	}
	// 普通 VLESS+REALITY：Flow 也为 vision（v1.4.97 起普通入站也补）。
	_, ordinary := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-8443","protocol":"vless","transport":"reality","security":"reality","port":8443,"sni":"www.microsoft.com"}`)
	if flow, _ := ordinary["flow"].(string); flow != "xtls-rprx-vision" {
		t.Fatalf("新建普通 VLESS+REALITY 入站 Flow 应为 xtls-rprx-vision（v1.4.97 起普通入站也补），实际 %q", flow)
	}
}

// TestRelayVisionFlowEdit1496 编辑接口：把普通 VLESS+REALITY 入站改勾
// 为中转专用，Flow 保持 vision（v1.4.97 起新建普通入站已带 vision，
// 改勾不改 Flow；端口 443 不在段内，照旧自动分配）。
func TestRelayVisionFlowEdit1496(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, ck, "node-flow-edit", "203.0.113.22")
	ibID, _ := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.microsoft.com","multiplier":1}`)
	base := "/api/v1/nodes/" + itoa1400(id) + "/inbounds/" + itoa1400(ibID)
	code, body := authed1400(t, h, ck, "PUT", base, `{"relay_only":true}`)
	if code != 200 {
		t.Fatalf("改勾中转专用应 200，实际 %d：%s", code, body)
	}
	edited := respMap1400(t, body)["inbound"].(map[string]any)
	flow, _ := edited["flow"].(string)
	if flow != "xtls-rprx-vision" {
		t.Fatalf("改勾为中转专用后 Flow 应补成 xtls-rprx-vision，实际 %q：%v", flow, edited)
	}
	if edited["relay_only"] != true {
		t.Fatalf("改勾后 relay_only 应为 true，实际 %v", edited["relay_only"])
	}
}

// TestRelayVisionFlowBackfill1496 启动回填：nodes.json 里 1.4.95 攒下的
// 空 Flow 中转专用 VLESS+REALITY 入站，load() 后 Flow 为 vision；
// 中转专用 XHTTP、HY2 的空 Flow 不动；普通 VLESS+REALITY 的空 Flow
// 也补成 vision（v1.4.97 起扩到普通入站）。
func TestRelayVisionFlowBackfill1496(t *testing.T) {
	dir := t.TempDir()
	inbounds := []NodeInbound{
		{InboundID: 1, NodeID: 1, InboundTag: "reality-relay", Protocol: "vless", Transport: "reality", Security: "reality", Port: 18000, Flow: "", RelayOnly: true, Enabled: true},
		{InboundID: 2, NodeID: 1, InboundTag: "xhttp-relay", Protocol: "vless", Transport: "xhttp", Security: "reality", Port: 18001, Flow: "", RelayOnly: true, Enabled: true},
		{InboundID: 3, NodeID: 1, InboundTag: "hy2-relay", Protocol: "hysteria2", Transport: "quic", Security: "tls", Port: 18002, Flow: "", RelayOnly: true, Enabled: true},
		{InboundID: 4, NodeID: 1, InboundTag: "reality-443", Protocol: "vless", Transport: "reality", Security: "reality", Port: 443, Flow: "", RelayOnly: false, Enabled: true},
		{InboundID: 5, NodeID: 1, InboundTag: "reality-relay2", Protocol: "vless", Transport: "reality", Security: "reality", Port: 18003, Flow: "xtls-rprx-vision", RelayOnly: true, Enabled: true},
	}
	data := nodeBackendStoreData{
		NextID: 2, NextInboundID: 6,
		Nodes: []*BackendNode{{ID: 1, Name: "backfill-node", Address: "203.0.113.1", Inbounds: inbounds}},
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
		t.Fatalf("回填后中转专用 VLESS+REALITY 的 Flow 应为 xtls-rprx-vision，实际 %q", got[0].Flow)
	}
	if got[1].Flow != "" {
		t.Fatalf("回填不应碰中转专用 XHTTP 的 Flow（Vision 在 Xray 里非法），实际 %q", got[1].Flow)
	}
	if got[2].Flow != "" {
		t.Fatalf("回填不应碰中转专用 HY2 的 Flow（HY2 没有 flow 概念），实际 %q", got[2].Flow)
	}
	if got[3].Flow != "xtls-rprx-vision" {
		t.Fatalf("回填应补普通 VLESS+REALITY 的 Flow（v1.4.97 起扩到普通入站），实际 %q", got[3].Flow)
	}
	if got[4].Flow != "xtls-rprx-vision" {
		t.Fatalf("已有 vision 的中转专用入站 Flow 应保持 vision，实际 %q", got[4].Flow)
	}
}

// TestRelayVisionFlowLinkConsistent1496 一致性：1.4.95 的空 Flow 专用入站
// 生成的 B 链接带 flow=xtls-rprx-vision（生成器默认补），与服务端存值
// （空）不一致——这就是 B 链接 0.5 秒失败的根因；回填后存值也是 vision，
// 链接参数与服务端一致。
func TestRelayVisionFlowLinkConsistent1496(t *testing.T) {
	node := BackendNode{ID: 1, Name: "relay-node", Address: "203.0.113.1"}
	in := hopInbound1476("reality-relay", "vless", 18000)
	in.RelayOnly = true
	in.Multiplier = 2
	in.Flow = "" // 模拟 1.4.95 存下来的空 Flow
	uuid := "11111111-2222-3333-4444-555555555555"
	// 回填前：链接带 vision，存值为空——不一致（1.4.95 的 bug 现场）。
	before, ok := backendInboundRelayLink(node, in, uuid, "203.0.113.200", 30004)
	if !ok {
		t.Fatal("回填前 B 链接应能生成")
	}
	if !strings.Contains(before.Link, "flow=xtls-rprx-vision") {
		t.Fatalf("B 链接应带 flow=xtls-rprx-vision，实际 %s", before.Link)
	}
	if in.Flow != "" {
		t.Fatalf("回填前存值 Flow 应为空，实际 %q", in.Flow)
	}
	// 回填后：存值也是 vision，与链接参数一致。
	backfillRelayVisionFlow(&in)
	if in.Flow != "xtls-rprx-vision" {
		t.Fatalf("回填后存值 Flow 应为 xtls-rprx-vision，实际 %q", in.Flow)
	}
	after, ok := backendInboundRelayLink(node, in, uuid, "203.0.113.200", 30004)
	if !ok {
		t.Fatal("回填后 B 链接应能生成")
	}
	if !strings.Contains(after.Link, "flow="+in.Flow) {
		t.Fatalf("回填后 B 链接 flow 参数应与服务端存值一致（%q），实际 %s", in.Flow, after.Link)
	}
}
