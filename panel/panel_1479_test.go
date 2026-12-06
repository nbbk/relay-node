package main

// 面板 1.4.79：IPv6 开关与状态显示。
//
// 覆盖：节点级 IPv6 开关接口（缺字段 400、未知节点 404、未登录 401、
// 保存落盘、不 bump ConfigVersion）；开关门控 -v6 链接（开／默认／
// 关／无 v6）；v6 探活三项（AAAA 有无、地址对不对得上、握手通不通，
// 含三种不过的 Detail）；Clash 头 ipv6 跟随；列表行数据带 ipv6；
// 前端开关／状态／无 v6 文案／角标在场。
//
// 版本四件套（Version/Changelog/TutorialVersion/VersionAssertions）
// 在 panel_1477_test.go 里，bump-1479.py 已抬升到 1.4.79；本文件只
// 测 1.4.79 的新行为。

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func boolPtr1479(b bool) *bool { return &b }

// v6 测试节点：HY2 入站（SNI＋Domain 齐全，可出 v6 链接）。
func v6TestNode1479(enabled *bool, ipv6 string) BackendNode {
	return BackendNode{
		ID: 1, Name: "美国01", Address: "203.0.113.1", IPv6: ipv6,
		IPv6Enabled: enabled,
		Inbounds: []NodeInbound{
			{InboundTag: "hy2-443", Protocol: "hysteria2", Transport: "udp",
				Port: 443, Domain: "hy2.example.com", SNI: "hy2.example.com", Enabled: true},
		},
	}
}

func TestIPv6SwitchEndpoint1479(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, cookie, "美国01", "203.0.113.1")
	// 给节点补上报的 IPv6（走 store 直写，agent 上报同款字段）。
	s.nodes.mu.Lock()
	node := s.nodes.getNode(id)
	node.IPv6 = "2602:f7a3:0:900::a"
	cvBefore := node.ConfigVersion
	_ = s.nodes.saveLocked()
	s.nodes.mu.Unlock()

	// 缺字段 → 400。
	if code, _ := authed1400(t, h, cookie, "PUT", fmt.Sprintf("/api/v1/nodes/%d/ipv6-enabled", id), `{}`); code != 400 {
		t.Fatalf("缺 ipv6_enabled 应 400，实际 %d", code)
	}
	// 未知节点 → 404。
	if code, _ := authed1400(t, h, cookie, "PUT", "/api/v1/nodes/999/ipv6-enabled", `{"ipv6_enabled":false}`); code != 404 {
		t.Fatalf("未知节点应 404，实际 %d", code)
	}
	// 未登录 → 401。
	if code, _ := authed1400(t, h, "", "PUT", fmt.Sprintf("/api/v1/nodes/%d/ipv6-enabled", id), `{"ipv6_enabled":false}`); code != 401 {
		t.Fatalf("未登录应 401，实际 %d", code)
	}
	// 关掉 → 200，落盘，ConfigVersion 不变（纯面板侧，不 bump）。
	code, body := authed1400(t, h, cookie, "PUT", fmt.Sprintf("/api/v1/nodes/%d/ipv6-enabled", id), `{"ipv6_enabled":false}`)
	if code != 200 {
		t.Fatalf("关开关应 200，实际 %d：%s", code, body)
	}
	m := respMap1400(t, body)
	if m["ipv6_enabled"] != false {
		t.Fatalf("响应 ipv6_enabled 应为 false：%v", m)
	}
	s.nodes.mu.Lock()
	node = s.nodes.getNode(id)
	if node.IPv6Enabled == nil || *node.IPv6Enabled {
		t.Fatalf("落盘后开关应为 false")
	}
	if node.ConfigVersion != cvBefore {
		t.Fatalf("IPv6 开关不应 bump ConfigVersion：改前 %d 改后 %d", cvBefore, node.ConfigVersion)
	}
	s.nodes.mu.Unlock()
	// nodes.json 里真有该字段（重启后还在）。
	raw, _ := os.ReadFile(filepath.Join(s.env.PanelHome, "nodes.json"))
	if !strings.Contains(string(raw), `"ipv6_enabled"`) {
		t.Fatalf("nodes.json 里应有 ipv6_enabled 字段")
	}
	// 再打开 → 200。
	if code, _ := authed1400(t, h, cookie, "PUT", fmt.Sprintf("/api/v1/nodes/%d/ipv6-enabled", id), `{"ipv6_enabled":true}`); code != 200 {
		t.Fatalf("开开关应 200，实际 %d", code)
	}
	// 详情接口带回 ipv6 与 ipv6_enabled（前端开关与角标的来源）。
	code, body = authed1400(t, h, cookie, "GET", fmt.Sprintf("/api/v1/nodes/%d", id), "")
	if code != 200 {
		t.Fatalf("详情应 200，实际 %d：%s", code, body)
	}
	var detail map[string]any
	if err := json.Unmarshal([]byte(body), &detail); err != nil {
		t.Fatalf("详情不是 JSON：%v", err)
	}
	nr, _ := detail["node"].(map[string]any)
	if nr == nil || nr["ipv6"] != "2602:f7a3:0:900::a" {
		t.Fatalf("详情 node.ipv6 应为上报地址：%v", nr)
	}
	if nr["ipv6_enabled"] != true {
		t.Fatalf("详情 node.ipv6_enabled 应为 true：%v", nr)
	}
}

func TestIPv6V6LinkGate1479(t *testing.T) {
	uuid := "11111111-2222-3333-4444-555555555555"
	// 默认（nil）→ 出 v6 链接。
	if l, ok := backendInboundV6Link(v6TestNode1479(nil, "2602:f7a3:0:900::a"), v6TestNode1479(nil, "").Inbounds[0], uuid, ""); !ok || !strings.Contains(l.Name, "-v6-") {
		t.Fatalf("默认开时应出 -v6 链接：ok=%v name=%q", ok, l.Name)
	}
	// 显式开 → 出。
	if _, ok := backendInboundV6Link(v6TestNode1479(boolPtr1479(true), "2602:f7a3:0:900::a"), v6TestNode1479(nil, "").Inbounds[0], uuid, ""); !ok {
		t.Fatalf("显式开时应出 -v6 链接")
	}
	// 关掉 → 不出。
	if _, ok := backendInboundV6Link(v6TestNode1479(boolPtr1479(false), "2602:f7a3:0:900::a"), v6TestNode1479(nil, "").Inbounds[0], uuid, ""); ok {
		t.Fatalf("关掉后不应出 -v6 链接")
	}
	// 没 v6 → 不出。
	if _, ok := backendInboundV6Link(v6TestNode1479(nil, ""), v6TestNode1479(nil, "").Inbounds[0], uuid, ""); ok {
		t.Fatalf("没上报 IPv6 时不应出 -v6 链接")
	}
	// 整条订阅：开关关掉后 -v6 链接全没了、v4 还在。
	s := newTestServer1400(t)
	off := v6TestNode1479(boolPtr1479(false), "2602:f7a3:0:900::a")
	links := s.backendNodeLinks(off, uuid, nil, "", nil)
	for _, l := range links {
		if strings.Contains(l.Name, "-v6-") {
			t.Fatalf("开关关掉后订阅里不应有 -v6 链接：%q", l.Name)
		}
	}
	if len(links) == 0 {
		t.Fatalf("开关关掉后 v4 链接应还在")
	}
	on := v6TestNode1479(nil, "2602:f7a3:0:900::a")
	links = s.backendNodeLinks(on, uuid, nil, "", nil)
	hasV6 := false
	for _, l := range links {
		if strings.Contains(l.Name, "-v6-") {
			hasV6 = true
		}
	}
	if !hasV6 {
		t.Fatalf("开关开时订阅里应有 -v6 链接")
	}
}

func TestIPv6Probe1479(t *testing.T) {
	origLookup := backendIPv6Lookup
	origDial := backendTLSDial
	defer func() { backendIPv6Lookup = origLookup; backendTLSDial = origDial }()

	// 探活节点：hy2-443（证书域名，走 DNS 两项）＋reality-443（TCP＋TLS，
	// 走节点级握手）。v1.4.80 起 QUIC 入站不再拿 TCP 握手，握手只走
	// 首条 TCP＋TLS 入站，SNI 用那条入站的。
	node := BackendNode{
		ID: 1, Name: "美国01", Address: "203.0.113.1", IPv6: "2602:f7a3:0:900::a",
		Inbounds: []NodeInbound{
			{InboundTag: "hy2-443", Protocol: "hysteria2", Transport: "udp",
				Port: 443, Domain: "hy2.example.com", SNI: "hy2.example.com", Enabled: true},
			{InboundTag: "reality-443", Protocol: "vless", Transport: "reality",
				Port: 443, SNI: "reality.example.com", Enabled: true},
		},
	}
	// 三项全过 → ok；握手应拨 reality 的口＋SNI，不是 hy2 的。
	backendIPv6Lookup = func(ctx context.Context, domain string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("2602:f7a3:0:900::a")}, nil
	}
	backendTLSDial = func(addr, sni string) error {
		if addr != "[2602:f7a3:0:900::a]:443" || sni != "reality.example.com" {
			t.Errorf("握手目标不对：addr=%q sni=%q", addr, sni)
		}
		return nil
	}
	r := probeBackendIPv6One(&node, true)
	if r == nil || r.Status != "ok" {
		t.Fatalf("三项全过应 ok：%+v", r)
	}
	if len(r.Checks) != 1 || !r.Checks[0].HasAAAA || !r.Checks[0].AddrMatch || !r.Checks[0].HandshakeOK {
		t.Fatalf("三项都应为真：%+v", r.Checks)
	}
	if r.Checks[0].Tag != "hy2-443" || r.Checks[0].Domain != "hy2.example.com" {
		t.Fatalf("DNS 检查应是 hy2 那条：%+v", r.Checks[0])
	}
	// ① 没 AAAA → fail，Detail 点名。
	backendIPv6Lookup = func(ctx context.Context, domain string) ([]net.IP, error) {
		return nil, nil
	}
	r = probeBackendIPv6One(&node, true)
	if r == nil || r.Status != "fail" || !strings.Contains(r.Detail, "没有 AAAA 记录") {
		t.Fatalf("没 AAAA 应 fail 并点名：%+v", r)
	}
	// ② AAAA 对不上 → fail，Detail 点名。
	backendIPv6Lookup = func(ctx context.Context, domain string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("2602:f7a3:0:900::b")}, nil
	}
	r = probeBackendIPv6One(&node, true)
	if r == nil || r.Status != "fail" || !strings.Contains(r.Detail, "不一致") {
		t.Fatalf("AAAA 对不上应 fail 并点名：%+v", r)
	}
	// ③ 握手不通 → fail，Detail 点名实际拨的那条入站（reality-443）。
	backendIPv6Lookup = func(ctx context.Context, domain string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("2602:f7a3:0:900::a")}, nil
	}
	backendTLSDial = func(addr, sni string) error { return fmt.Errorf("connection refused") }
	r = probeBackendIPv6One(&node, true)
	if r == nil || r.Status != "fail" || !strings.Contains(r.Detail, "reality-443") || !strings.Contains(r.Detail, "握手不通") {
		t.Fatalf("握手不通应 fail 并点名 reality-443：%+v", r)
	}
	// 没上报 IPv6 → nil（前端按“本节点机没有ipv6”走）。
	if r := probeBackendIPv6One(&BackendNode{ID: 2, Name: "9929", Address: "203.0.113.2"}, true); r != nil {
		t.Fatalf("没上报 IPv6 时应返回 nil：%+v", r)
	}
	// 入站没证书域名 → nil（前端显示“未检测”）。
	noCert := BackendNode{ID: 3, Name: "ss", Address: "203.0.113.3", IPv6: "2602:f7a3:0:900::a",
		Inbounds: []NodeInbound{{InboundTag: "ss-8388", Protocol: "shadowsocks", Transport: "tcp", Port: 8388, Enabled: true}}}
	if r := probeBackendIPv6One(&noCert, true); r != nil {
		t.Fatalf("入站没证书域名时应返回 nil：%+v", r)
	}
	// 只有 QUIC 入站（hy2 一条）→ 不握手，unchecked“没有可握手的 TCP 入站”。
	hy2Only := v6TestNode1479(nil, "2602:f7a3:0:900::a")
	backendTLSDial = func(addr, sni string) error {
		t.Error("只有 QUIC 入站时不应调握手")
		return nil
	}
	r = probeBackendIPv6One(&hy2Only, true)
	if r == nil || r.Status != "unchecked" || !strings.Contains(r.Detail, "没有可握手的 TCP 入站") {
		t.Fatalf("只有 QUIC 入站时应 unchecked 并说明：%+v", r)
	}
	// 面板本机没 v6 → unchecked“面板本机无 IPv6，无法探测”，且不查
	// DNS、不握手（绝不标“不通”）。
	backendIPv6Lookup = func(ctx context.Context, domain string) ([]net.IP, error) {
		t.Error("面板没 v6 时不应查 DNS")
		return nil, nil
	}
	backendTLSDial = func(addr, sni string) error {
		t.Error("面板没 v6 时不应握手")
		return nil
	}
	r = probeBackendIPv6One(&node, false)
	if r == nil || r.Status != "unchecked" || !strings.Contains(r.Detail, "面板本机无 IPv6，无法探测") {
		t.Fatalf("面板没 v6 时应 unchecked 并说明：%+v", r)
	}
}

func TestClashIPv6Follow1479(t *testing.T) {
	// 有 v6 节点时两处 ipv6 都是 true。
	h := renderClashHeader([]string{"sub.example.com"}, true)
	if !strings.Contains(h, "  ipv6: true\n") || !strings.Contains(h, "\nipv6: true\n") {
		t.Fatalf("有 v6 节点时两处 ipv6 都应是 true：\n%s", h)
	}
	// 无 v6 节点时保持 false。
	h = renderClashHeader([]string{"sub.example.com"}, false)
	if !strings.Contains(h, "  ipv6: false\n") || !strings.Contains(h, "\nipv6: false\n") {
		t.Fatalf("无 v6 节点时两处 ipv6 都应是 false：\n%s", h)
	}
	// 整条 Clash YAML：含 -v6- 链接 → true；不含 → false。
	v6links := []subLink{
		{Name: "美国01-hy2-443-A", Link: "hysteria2://u@hy2.example.com:443?sni=hy2.example.com&alpn=h3"},
		{Name: "美国01-hy2-443-v6-A", Link: "hysteria2://u@hy2.example.com:443?sni=hy2.example.com&alpn=h3"},
	}
	y := renderClashYAML(v6links, "")
	if !strings.Contains(y, "\nipv6: true\n") {
		t.Fatalf("含 -v6- 链接的 Clash YAML 头应是 ipv6: true：\n%s", y)
	}
	v4links := []subLink{
		{Name: "美国01-hy2-443-A", Link: "hysteria2://u@hy2.example.com:443?sni=hy2.example.com&alpn=h3"},
	}
	y = renderClashYAML(v4links, "")
	if !strings.Contains(y, "\nipv6: false\n") {
		t.Fatalf("只有 v4 链接的 Clash YAML 头应是 ipv6: false：\n%s", y)
	}
}

func TestIPv6Frontend1479(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	html, err := os.ReadFile(filepath.Join("web", "index.html"))
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	s := string(js)
	// INFO_NOTES h188 在场（开关说明，带去教程页链接）。
	if !strings.Contains(s, `"h188": {"title": "IPv6 开关"`) {
		t.Fatalf("INFO_NOTES 里应有 h188 IPv6 开关")
	}
	// 详情行恒渲染：无 v6 文案在场。
	if !strings.Contains(s, "本节点机没有ipv6") {
		t.Fatalf("app.js 里应有“本节点机没有ipv6”文案")
	}
	// 开关 checkbox 与接口 wiring 在场。
	if !strings.Contains(s, `id="node-ipv6-enabled"`) || !strings.Contains(s, "/ipv6-enabled") {
		t.Fatalf("app.js 里应有 IPv6 开关 checkbox 与 /ipv6-enabled 接口调用")
	}
	// 状态文案三态在场。
	for _, w := range []string{"未检测", "不通（"} {
		if !strings.Contains(s, w) {
			t.Fatalf("app.js 里应有状态文案 %q", w)
		}
	}
	// 列表角标：卡片与行都挂 IPv6 badge。
	if !strings.Contains(s, `class="badge blue">IPv6</span>`) {
		t.Fatalf("app.js 里应有 IPv6 角标（badge blue）")
	}
	if strings.Count(s, "nodeV6Badge(n)") < 2 {
		t.Fatalf("卡片与列表行都应调 nodeV6Badge")
	}
	// 教程页节点面板有 IPv6 开关一段（与 TUTORIAL.md 同源）。
	if !strings.Contains(string(html), "IPv6 开关与状态") {
		t.Fatalf("教程页节点面板里应有“IPv6 开关与状态”一段")
	}
}

func TestVersion1479(t *testing.T) {
	// 版本四件套由 panel_1477_test.go 覆盖；这里只钉本版新增的
	// CHANGELOG 一节（置顶，在 1.4.78 之上，提到 IPv6 开关）。
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.79") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.79 一节")
	}
	if strings.Index(s, "### v1.4.79") > strings.Index(s, "### v1.4.78") {
		t.Fatal("CHANGELOG.md 里 v1.4.79 一节应在 v1.4.78 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.79"):]
	for _, want := range []string{"IPv6 开关", "Clash"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.79 一节应提到：%s", want)
		}
	}
}
