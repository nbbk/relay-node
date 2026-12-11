// ---------- v1.4.99：出口 IP 版本三档＋上游能力探测显示 ----------
//
// 背景（用户 2026-12-10 拍板）：美国01 的 reality-443 与 hy2-443 入站
// 配了逐入站自定义上游 SOCKS5；实测该上游 TCP 到 IPv4 通、IPv6 CONNECT
// 不通、UDP ASSOCIATE 返回的中继地址是回环／未指定地址，而 Xray 与
// sing-box 都不会把这类中继地址换成代理公网 IP，所以经上游的 UDP 全灭；
// 客户端优先走 IPv6，所以打不开。底线：配了上游的入站，出口 IP 必须是
// 上游的 IP，任何情况都不能漏节点自己的 IP；失败宁可不通，也不回落直连。
// 修法：入站加“出口 IP 版本”三档（自动／只用 IPv4／只用 IPv6），只在
// follow／custom 时显示；agent 随 60 秒上报带 upstream_caps，面板按
// host:port 匹配到入站的上游，入站卡片与节点详情上显示探测结果
// （IPv6、UDP 各一项），不支持的选项置灰并写明原因，未探测到按不支持处理。
// 契约（与 agent、客户端两路共用）：面板→agent 的节点配置 JSON 里入站
// 对象带 egress_ip_version（auto／v4／v6，缺失按 auto）；订阅链接里同
// 名字段只在 v4／v6 档时带 egress_ip_version 参数；agent→面板的上报带
// upstream_caps 列表，元素 {host, port, ipv6, udp}。
//
// 覆盖：
//   - 静态（版本／CHANGELOG／教程）；
//   - normalizeEgressIPVersion：follow／custom 缺字段→auto，非法值→auto，
//     direct 上清掉；
//   - validateInbound：非法档位／direct 上 v4／v6 报错；
//   - applyInboundRequest＋入站增改接口：保存／回显、切 direct 清掉；
//   - 配置文档下发：follow 入站带 egress_ip_version，direct 入站不带；
//   - 订阅链接：v4／v6 档带参数，auto 不带，SS 不带，-v6 孪生链接不带；
//   - 上报接收：带 upstream_caps 的 60 秒上报 200 且存下来（DisallowUnknownFields
//     不应把它整单 400，见 1.4.75 教训），不带时不清空存量，非法条目丢掉；
//   - upstreamCapFor 按 host:port 匹配（follow 用节点上游、custom 用自己的、
//     direct 没有）；egressV6Selectable 的可选条件与原因文案；
//   - 前端静态：三档 select、置灰逻辑、探测行、详情汇总行。
// 用法：go test -run Test.*1499 .

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVersion1499 版本号与 VERSION 文件都是 1.4.103。
func TestVersion1499(t *testing.T) {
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

// TestChangelog1499 CHANGELOG 有 v1.4.103 一节（置顶，在 v1.4.102 之上），
// 写明 1.4.103 的内容（弹窗选、新建、radio）；
// v1.4.102 一节仍在下面，仍提七套主题、布局、液态玻璃（历史不动）；v1.4.101 一节仍在下面，仍提 液态玻璃、置顶栏、弹簧（历史不动）。
func TestChangelog1499(t *testing.T) {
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
	sec98 := s[strings.Index(s, "### v1.4.98"):]
	if i := strings.Index(sec98[10:], "\n### v"); i >= 0 {
		sec98 = sec98[:10+i]
	}
	for _, want := range []string{"感叹号", "说明弹窗", "入站编辑"} {
		if !strings.Contains(sec98, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.98 一节应仍提到：%s", want)
		}
	}
}

// TestTutorialVersion1499 仓库教程的版本现状句是 1.4.103，并提到出口
// IP 版本三档与上游能力探测（TUTORIAL.md §7）。
func TestTutorialVersion1499(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.103")
	}
	for _, want := range []string{"出口 IP 版本", "上游能力探测", "只用 IPv6"} {
		if !strings.Contains(string(tut), want) {
			t.Fatalf("TUTORIAL.md 应提到：%s", want)
		}
	}
}

// TestEgressNormalize1499：normalizeEgressIPVersion 的归一化口径。
func TestEgressNormalize1499(t *testing.T) {
	cases := []struct {
		name string
		in   NodeInbound
		want string
	}{
		{"follow 缺字段→auto", NodeInbound{UpstreamMode: "follow"}, "auto"},
		{"custom 缺字段→auto", NodeInbound{UpstreamMode: "custom"}, "auto"},
		{"follow v4 保持", NodeInbound{UpstreamMode: "follow", EgressIPVersion: "v4"}, "v4"},
		{"follow v6 保持", NodeInbound{UpstreamMode: "follow", EgressIPVersion: "v6"}, "v6"},
		{"follow 非法值→auto", NodeInbound{UpstreamMode: "follow", EgressIPVersion: "bogus"}, "auto"},
		{"follow 空白→auto", NodeInbound{UpstreamMode: "follow", EgressIPVersion: "  "}, "auto"},
		{"direct v6 清掉", NodeInbound{UpstreamMode: "direct", EgressIPVersion: "v6"}, ""},
		{"direct v4 清掉", NodeInbound{UpstreamMode: "direct", EgressIPVersion: "v4"}, ""},
		{"direct auto 清掉", NodeInbound{UpstreamMode: "direct", EgressIPVersion: "auto"}, ""},
		{"老数据没档位（空→follow）→auto", NodeInbound{EgressIPVersion: "v6"}, "v6"},
	}
	for _, c := range cases {
		in := c.in
		normalizeUpstreamMode(&in)
		if in.EgressIPVersion != c.want {
			t.Fatalf("%s：应为 %q，实际 %q", c.name, c.want, in.EgressIPVersion)
		}
	}
	// 老数据没档位时 normalizeUpstreamMode 先把档位补成 follow，
	// 再归一化出口版本：v6 应保留（上面最后一组走的就是这条路）。
}

// TestEgressValidate1499：validateInbound 的出口版本校验。
func TestEgressValidate1499(t *testing.T) {
	base := NodeInbound{Protocol: "shadowsocks", Transport: "tcp", Security: "none",
		Port: 8388, InboundTag: "ss-8388", SSMethod: "aes-256-gcm", SSPassword: "0123456789abcdef", Enabled: true}
	cases := []struct {
		name string
		in   NodeInbound
		want string // 期望的报错子串，空＝通过
	}{
		{"follow auto 通过", func() NodeInbound { in := base; in.UpstreamMode = "follow"; in.EgressIPVersion = "auto"; return in }(), ""},
		{"follow v4 通过", func() NodeInbound { in := base; in.UpstreamMode = "follow"; in.EgressIPVersion = "v4"; return in }(), ""},
		{"follow v6 通过", func() NodeInbound { in := base; in.UpstreamMode = "follow"; in.EgressIPVersion = "v6"; return in }(), ""},
		{"follow 空着通过", func() NodeInbound { in := base; in.UpstreamMode = "follow"; return in }(), ""},
		{"follow 非法值报错", func() NodeInbound { in := base; in.UpstreamMode = "follow"; in.EgressIPVersion = "bogus"; return in }(), "出口 IP 版本不对"},
		{"direct v4 报错", func() NodeInbound { in := base; in.UpstreamMode = "direct"; in.EgressIPVersion = "v4"; return in }(), "只对走上游的入站有效"},
		{"direct v6 报错", func() NodeInbound { in := base; in.UpstreamMode = "direct"; in.EgressIPVersion = "v6"; return in }(), "只对走上游的入站有效"},
		{"direct auto 通过", func() NodeInbound { in := base; in.UpstreamMode = "direct"; in.EgressIPVersion = "auto"; return in }(), ""},
		{"direct 空着通过", func() NodeInbound { in := base; in.UpstreamMode = "direct"; return in }(), ""},
		{"custom v6 通过", func() NodeInbound { in := base; in.UpstreamMode = "custom"; in.UpstreamHost = "203.0.113.10"; in.UpstreamPort = 1080; in.EgressIPVersion = "v6"; return in }(), ""},
	}
	for _, c := range cases {
		if msg := validateInbound(c.in); c.want == "" {
			if msg != "" {
				t.Fatalf("%s 应通过，实际 %q", c.name, msg)
			}
		} else if !strings.Contains(msg, c.want) {
			t.Fatalf("%s 应报 %q，实际 %q", c.name, c.want, msg)
		}
	}
}

// TestEgressApplyAPI1499：入站增改接口的保存／回显——新建带 v4 回包
// 里看得到，不带默认 auto；改成 direct 后出口版本清掉。
func TestEgressApplyAPI1499(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, ck, "node-egress-1499", "203.0.113.41")
	// 新建：follow＋v4。
	ibID, created := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"ss-8388","protocol":"shadowsocks","transport":"tcp","security":"none","port":8388,"ss_method":"aes-256-gcm","upstream_mode":"follow","egress_ip_version":"v4"}`)
	if created["egress_ip_version"] != "v4" {
		t.Fatalf("新建 follow＋v4 的入站回包 egress_ip_version 应为 v4，实际 %v：%v", created["egress_ip_version"], created)
	}
	// 新建：不带 egress_ip_version，默认 auto。
	_, created2 := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"ss-8389","protocol":"shadowsocks","transport":"tcp","security":"none","port":8389,"ss_method":"aes-256-gcm","upstream_mode":"follow"}`)
	if created2["egress_ip_version"] != "auto" {
		t.Fatalf("新建不带出口版本的入站回包应为 auto，实际 %v：%v", created2["egress_ip_version"], created2)
	}
	// 编辑：改成 v6，再改成 direct（出口版本清掉）。
	base := "/api/v1/nodes/" + itoa1400(id) + "/inbounds/" + itoa1400(ibID)
	if code, body := authed1400(t, h, ck, "PUT", base, `{"egress_ip_version":"v6"}`); code != 200 {
		t.Fatalf("PUT 改 v6 应 200，实际 %d：%s", code, body)
	} else if in, _ := respMap1400(t, body)["inbound"].(map[string]any); in["egress_ip_version"] != "v6" {
		t.Fatalf("PUT 改 v6 后回包应为 v6，实际 %v", in)
	}
	if code, body := authed1400(t, h, ck, "PUT", base, `{"upstream_mode":"direct"}`); code != 200 {
		t.Fatalf("PUT 改 direct 应 200，实际 %d：%s", code, body)
	} else if in, _ := respMap1400(t, body)["inbound"].(map[string]any); in["egress_ip_version"] != nil && in["egress_ip_version"] != "" {
		t.Fatalf("PUT 改 direct 后出口版本应清掉，实际 %v", in)
	}
	// 注意：接口上 direct＋v4 不会 400——apply 先归一化清掉（见
	// TestEgressValidate1499 的直调口径，validateInbound 才拦）。
}

// TestEgressConfigDoc1499：配置文档下发——follow 入站带
// egress_ip_version，direct 入站不带（omitempty，老 agent 忽略未知字段）。
func TestEgressConfigDoc1499(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, ck, "node-egress-doc-1499", "203.0.113.42")
	_, _ = createInbound1401(t, h, ck, id,
		`{"inbound_tag":"ss-8388","protocol":"shadowsocks","transport":"tcp","security":"none","port":8388,"ss_method":"aes-256-gcm","upstream_mode":"follow","egress_ip_version":"v4"}`)
	_, _ = createInbound1401(t, h, ck, id,
		`{"inbound_tag":"ss-8389","protocol":"shadowsocks","transport":"tcp","security":"none","port":8389,"ss_method":"aes-256-gcm","upstream_mode":"direct"}`)
	s.nodes.mu.Lock()
	doc := s.nodes.configDocOf(s.nodes.getNode(id), nil)
	s.nodes.mu.Unlock()
	b, _ := json.Marshal(doc)
	var docMap map[string]any
	if err := json.Unmarshal(b, &docMap); err != nil {
		t.Fatal(err)
	}
	inbounds, _ := docMap["inbounds"].([]any)
	if len(inbounds) != 2 {
		t.Fatalf("下发文档应有 2 条入站，实际 %s", b)
	}
	egress := map[string]any{}
	for _, raw := range inbounds {
		if m, ok := raw.(map[string]any); ok {
			egress[m["inbound_tag"].(string)] = m["egress_ip_version"]
		}
	}
	if egress["ss-8388"] != "v4" {
		t.Fatalf("下发文档里 follow 入站的 egress_ip_version 应为 v4，实际 %v", egress)
	}
	if _, ok := egress["ss-8389"]; ok && egress["ss-8389"] != nil && egress["ss-8389"] != "" {
		t.Fatalf("下发文档里 direct 入站不应带 egress_ip_version，实际 %v", egress)
	}
}

// egressLinkNode1499 订阅链接测试用的节点与入站（VLESS+REALITY）。
func egressLinkNode1499() (BackendNode, NodeInbound) {
	node := BackendNode{ID: 1, Name: "link-node-1499", Address: "203.0.113.1",
		UpstreamHost: "203.0.113.10", UpstreamPort: 1080}
	in := NodeInbound{InboundID: 1, InboundTag: "reality-443", Protocol: "vless",
		Transport: "reality", Security: "reality", Port: 443,
		SNI: "www.example.com", RealityPublicKey: "pubkey-1499", RealityShortID: "abcd1234",
		RealityFingerprint: "chrome", Enabled: true, UpstreamMode: "follow"}
	return node, in
}

// TestEgressSubLink1499：订阅链接里的 egress_ip_version 参数——
// v4／v6 档带参数，auto 不带；SS 链接不带（无 query 参数）；
// -v6 孪生链接不带；direct 入站不带。
func TestEgressSubLink1499(t *testing.T) {
	uuid := "11111111-2222-3333-4444-555555555555"
	node, in := egressLinkNode1499()
	// follow＋v4：A 链接带参数。
	in.EgressIPVersion = "v4"
	l, ok := backendInboundLink(node, in, uuid, "")
	if !ok {
		t.Fatal("follow＋v4 的 VLESS+REALITY 入站应出 A 链接")
	}
	if !strings.Contains(l.Link, "egress_ip_version=v4") {
		t.Fatalf("v4 档的 A 链接应带 egress_ip_version=v4，实际 %s", l.Link)
	}
	// follow＋v6：带 v6。
	in.EgressIPVersion = "v6"
	l, ok = backendInboundLink(node, in, uuid, "")
	if !ok || !strings.Contains(l.Link, "egress_ip_version=v6") {
		t.Fatalf("v6 档的 A 链接应带 egress_ip_version=v6，实际 %s", l.Link)
	}
	// follow＋auto：不带。
	in.EgressIPVersion = "auto"
	l, ok = backendInboundLink(node, in, uuid, "")
	if !ok || strings.Contains(l.Link, "egress_ip_version") {
		t.Fatalf("auto 档的 A 链接不应带 egress_ip_version，实际 %s", l.Link)
	}
	// direct＋v4：不带（direct 入站上这个字段没意义）。
	in.UpstreamMode = "direct"
	in.EgressIPVersion = "v4"
	l, ok = backendInboundLink(node, in, uuid, "")
	if !ok || strings.Contains(l.Link, "egress_ip_version") {
		t.Fatalf("direct 入站的 A 链接不应带 egress_ip_version，实际 %s", l.Link)
	}
	// -v6 孪生链接：不带（那条链接本身就是 v6 地址族）。用 HY2 入站
	// （REALITY 入站不要证书、不出 -v6 链接，见 inboundCertDomain）。
	node.IPv6 = "2602:f7a3:0:900::a"
	hy2 := NodeInbound{InboundID: 3, InboundTag: "hy2-443", Protocol: "hysteria2",
		Transport: "quic", Security: "tls", Port: 443, SNI: "hy2.example.com",
		Enabled: true, UpstreamMode: "follow", EgressIPVersion: "v4"}
	l6, ok := backendInboundV6Link(node, hy2, uuid, "")
	if !ok {
		t.Fatal("有 v6 的节点应出 HY2 的 -v6 链接")
	}
	if strings.Contains(l6.Link, "egress_ip_version") {
		t.Fatalf("-v6 孪生链接不应带 egress_ip_version，实际 %s", l6.Link)
	}
	if !strings.Contains(l6.Link, "-v6-A") {
		t.Fatalf("-v6 链接名字应带 -v6-A 后缀，实际 %s", l6.Link)
	}
	// SS 链接：不带（SIP002 不带任何 query 参数）。
	ss := NodeInbound{InboundID: 2, InboundTag: "ss-8388", Protocol: "shadowsocks",
		Transport: "tcp", Security: "none", Port: 8388,
		SSMethod: "aes-256-gcm", SSPassword: "0123456789abcdef",
		Enabled: true, UpstreamMode: "follow", EgressIPVersion: "v4"}
	ls, ok := backendInboundLink(node, ss, uuid, "")
	if !ok || strings.Contains(ls.Link, "egress_ip_version") {
		t.Fatalf("SS 链接不应带 egress_ip_version，实际 %s", ls.Link)
	}
	// 中转 B 链接：与 A 同款，v4 档也带参数。
	in.UpstreamMode = "follow"
	in.EgressIPVersion = "v4"
	lb, ok := backendInboundRelayLink(node, in, uuid, "203.0.113.99", 30004)
	if !ok || !strings.Contains(lb.Link, "egress_ip_version=v4") {
		t.Fatalf("v4 档的 B 链接应带 egress_ip_version=v4，实际 %s", lb.Link)
	}
}

// TestUpstreamCapsReport1499：带 upstream_caps 的 60 秒上报——
// 应 200（decodeJSON 的 DisallowUnknownFields 不应把它整单 400，
// 见 1.4.75 教训），探测结果存下来；不带时不清空存量；非法条目丢掉。
func TestUpstreamCapsReport1499(t *testing.T) {
	s, h, _, cert := setupTrafficNode1404(t)
	_ = s
	body := func(windowStart, windowEnd int64, caps string) string {
		return `{"node_id":1,"window_start":` + itoa1400(windowStart) + `,"window_end":` + itoa1400(windowEnd) + `,"users":[],"inbounds":[],"online":[],"health":{"agent_version":"0.1.18","xray_version":"26.11.9","xray_running":true,"xray_restarts":0,"config_version":3,"last_error":"","cpu_percent":3.2,"mem_mb":210}` + caps + `}`
	}
	// 带 caps 上报：200，存下来（IPv6 不支持、UDP 不支持——与实测的上游一致）。
	caps := `,"upstream_caps":[{"host":"203.0.113.10","port":1080,"ipv6":false,"udp":false},{"host":"203.0.113.20","port":1080,"ipv6":true,"udp":true}]`
	if code, m := postTraffic1404(t, h, cert, body(1000, 1060, caps)); code != 200 {
		t.Fatalf("带 upstream_caps 的上报应 200，实际 %d：%v", code, m)
	}
	s.nodes.mu.Lock()
	n := s.nodes.getNode(1)
	var got []UpstreamCap
	var at int64
	if n != nil {
		got = n.UpstreamCaps
		at = n.UpstreamCapsAt
	}
	s.nodes.mu.Unlock()
	if len(got) != 2 || at == 0 {
		t.Fatalf("上报后节点应存 2 条探测结果且有时间戳，实际 %+v at=%d", got, at)
	}
	if got[0].Host != "203.0.113.10" || got[0].Port != 1080 || got[0].IPv6 || got[0].UDP {
		t.Fatalf("第一条探测结果不对：%+v", got[0])
	}
	if !got[1].IPv6 || !got[1].UDP {
		t.Fatalf("第二条探测结果不对：%+v", got[1])
	}
	// 不带 caps 的上报（老 agent）：200，存量不清空。
	if code, _ := postTraffic1404(t, h, cert, body(2000, 2060, "")); code != 200 {
		t.Fatalf("不带 upstream_caps 的上报应 200，实际 %d", code)
	}
	s.nodes.mu.Lock()
	n = s.nodes.getNode(1)
	kept := len(n.UpstreamCaps)
	s.nodes.mu.Unlock()
	if kept != 2 {
		t.Fatalf("老 agent 上报后探测结果存量应保留 2 条，实际 %d", kept)
	}
	// 非法条目（空地址、端口越界）丢掉，合法的留下。
	bad := `,"upstream_caps":[{"host":"","port":1080,"ipv6":true,"udp":true},{"host":"203.0.113.30","port":70000,"ipv6":true,"udp":true},{"host":"203.0.113.30","port":1080,"ipv6":true,"udp":false}]`
	if code, _ := postTraffic1404(t, h, cert, body(3000, 3060, bad)); code != 200 {
		t.Fatalf("带非法条目的上报应 200，实际 %d", code)
	}
	s.nodes.mu.Lock()
	n = s.nodes.getNode(1)
	got = n.UpstreamCaps
	s.nodes.mu.Unlock()
	if len(got) != 1 || got[0].Host != "203.0.113.30" || !got[0].IPv6 || got[0].UDP {
		t.Fatalf("非法条目应丢掉、只留合法那条，实际 %+v", got)
	}
}

// TestUpstreamCapFor1499：upstreamCapFor 按 host:port 匹配——
// follow 用节点上游、custom 用自己的、direct 没有；地址忽略大小写。
func TestUpstreamCapFor1499(t *testing.T) {
	node := &BackendNode{UpstreamHost: "203.0.113.10", UpstreamPort: 1080,
		UpstreamCaps: []UpstreamCap{{Host: "203.0.113.10", Port: 1080, IPv6: false, UDP: false}}}
	follow := &NodeInbound{UpstreamMode: "follow"}
	if c := upstreamCapFor(node, follow); c == nil || c.IPv6 || c.UDP {
		t.Fatalf("follow 应匹配到节点上游那条（v6／UDP 都不支持），实际 %+v", c)
	}
	custom := &NodeInbound{UpstreamMode: "custom", UpstreamHost: "203.0.113.20", UpstreamPort: 1080}
	if c := upstreamCapFor(node, custom); c != nil {
		t.Fatalf("custom 的地址不在探测表里，应返回 nil，实际 %+v", c)
	}
	node.UpstreamCaps = append(node.UpstreamCaps, UpstreamCap{Host: "proxy.example.com", Port: 1080, IPv6: true, UDP: true})
	custom2 := &NodeInbound{UpstreamMode: "custom", UpstreamHost: "PROXY.EXAMPLE.COM", UpstreamPort: 1080}
	if c := upstreamCapFor(node, custom2); c == nil || !c.IPv6 || !c.UDP {
		t.Fatalf("custom 地址匹配应忽略大小写，实际 %+v", c)
	}
	direct := &NodeInbound{UpstreamMode: "direct"}
	if c := upstreamCapFor(node, direct); c != nil {
		t.Fatalf("direct 入站没有上游，应返回 nil，实际 %+v", c)
	}
	if c := upstreamCapFor(node, nil); c != nil {
		t.Fatalf("入站为 nil 应返回 nil，实际 %+v", c)
	}
	if c := upstreamCapFor(nil, follow); c != nil {
		t.Fatalf("节点为 nil 应返回 nil，实际 %+v", c)
	}
}

// TestEgressV6Selectable1499：“只用 IPv6”能不能选——节点与上游
// 都有 v6 才能选，否则返回 false 与一句原因（前端据此置灰选项）。
func TestEgressV6Selectable1499(t *testing.T) {
	withCap := func(nodeIPv6 string, caps []UpstreamCap) *BackendNode {
		return &BackendNode{IPv6: nodeIPv6, UpstreamHost: "203.0.113.10", UpstreamPort: 1080, UpstreamCaps: caps}
	}
	cases := []struct {
		name string
		node *BackendNode
		in   *NodeInbound
		ok   bool
		want string // 期望的原因子串，ok 时为空
	}{
		{"direct 不用选", withCap("2602:f7a3:0:900::a", nil), &NodeInbound{UpstreamMode: "direct"}, false, "直连入站不用选"},
		{"节点没 v6", withCap("", []UpstreamCap{{Host: "203.0.113.10", Port: 1080, IPv6: true, UDP: true}}), &NodeInbound{UpstreamMode: "follow"}, false, "节点没有 IPv6"},
		{"节点没配上游", &BackendNode{IPv6: "2602:f7a3:0:900::a"}, &NodeInbound{UpstreamMode: "follow"}, false, "节点没配上游"},
		{"没上报探测结果", &BackendNode{IPv6: "2602:f7a3:0:900::a", UpstreamHost: "203.0.113.10", UpstreamPort: 1080}, &NodeInbound{UpstreamMode: "follow"}, false, "还没上报探测结果"},
		{"上游不支持 v6", withCap("2602:f7a3:0:900::a", []UpstreamCap{{Host: "203.0.113.10", Port: 1080, IPv6: false, UDP: false}}), &NodeInbound{UpstreamMode: "follow"}, false, "上游不支持 IPv6"},
		{"节点与上游都有 v6", withCap("2602:f7a3:0:900::a", []UpstreamCap{{Host: "203.0.113.10", Port: 1080, IPv6: true, UDP: false}}), &NodeInbound{UpstreamMode: "follow"}, true, ""},
		{"custom 有 v6", withCap("2602:f7a3:0:900::a", []UpstreamCap{{Host: "203.0.113.20", Port: 1080, IPv6: true, UDP: true}}), &NodeInbound{UpstreamMode: "custom", UpstreamHost: "203.0.113.20", UpstreamPort: 1080}, true, ""},
		{"custom 没填地址", withCap("2602:f7a3:0:900::a", nil), &NodeInbound{UpstreamMode: "custom"}, false, "先填自定义上游地址与端口"},
	}
	for _, c := range cases {
		ok, reason := egressV6Selectable(c.node, c.in)
		if ok != c.ok {
			t.Fatalf("%s：可选应为 %v，实际 %v（原因 %q）", c.name, c.ok, ok, reason)
		}
		if !c.ok && !strings.Contains(reason, c.want) {
			t.Fatalf("%s：原因应含 %q，实际 %q", c.name, c.want, reason)
		}
	}
}

// TestEgressLoadMigration1499：启动迁移——nodes.json 里攒下的老入站
// 没有 egress_ip_version，load() 后 follow 的补成 auto、direct 的
// 保持空（不清不补）；非法值归一化成 auto。
func TestEgressLoadMigration1499(t *testing.T) {
	dir := t.TempDir()
	inbounds := []NodeInbound{
		{InboundID: 1, NodeID: 1, InboundTag: "reality-443", Protocol: "vless", Transport: "reality", Security: "reality", Port: 443, Enabled: true, UpstreamMode: "follow"},
		{InboundID: 2, NodeID: 1, InboundTag: "ss-8388", Protocol: "shadowsocks", Transport: "tcp", Security: "none", Port: 8388, SSMethod: "aes-256-gcm", Enabled: true, UpstreamMode: "direct", EgressIPVersion: "v6"},
		{InboundID: 3, NodeID: 1, InboundTag: "hy2-443", Protocol: "hysteria2", Transport: "quic", Security: "tls", Port: 443, Enabled: true, UpstreamMode: "follow", EgressIPVersion: "bogus"},
	}
	data := nodeBackendStoreData{
		NextID: 2, NextInboundID: 4,
		Nodes: []*BackendNode{{ID: 1, Name: "egress-mig-1499", Address: "203.0.113.1", Inbounds: inbounds}},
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
	got := st.data.Nodes[0].Inbounds
	if got[0].EgressIPVersion != "auto" {
		t.Fatalf("load 后 follow 老入站的出口版本应补成 auto，实际 %q", got[0].EgressIPVersion)
	}
	if got[1].EgressIPVersion != "" {
		t.Fatalf("load 后 direct 老入站的出口版本应保持空，实际 %q", got[1].EgressIPVersion)
	}
	if got[2].EgressIPVersion != "auto" {
		t.Fatalf("load 后 follow 非法出口版本应归一化成 auto，实际 %q", got[2].EgressIPVersion)
	}
}

// TestEgressFrontend1499：前端静态断言——三档 select（添加表单＋
// 编辑弹窗）、置灰逻辑、探测行、详情汇总行、提交字段。
func TestEgressFrontend1499(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`#nodes-ib-egress-version`,
		`#nodes-ib-edit-egress-version`,
		`inboundEgressVersion`,
		`egressVersionLabel`,
		`egressV6Check`,
		`upstreamCapLookup`,
		`upstreamCapLabel`,
		`upstreamCapsLabel`,
		`只用 IPv6 暂不可选`,
		`上游还没上报探测结果`,
		`上游不支持 IPv6`,
		`节点没有 IPv6 地址`,
		`<span>出口 IP 版本</span>`,
		`<span>上游能力探测</span>`,
		`id="node-upstream-caps"`,
		`body.egress_ip_version = egressSel.value`,
		`body.egress_ip_version = editEgressSel.value`,
		`"h203"`,
		`syncEgressVersion`,
		`syncEditEgressVersion`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺 1.4.103 前端：%s", want)
		}
	}
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	for _, want := range []string{
		`id="nodes-ib-egress-version"`,
		`id="nodes-ib-egress-version-wrap"`,
		`出口 IP 版本`,
		`上游能力探测`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html 缺 1.4.103：%s", want)
		}
	}
}
