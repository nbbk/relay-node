package main

// ---------- v1.4.76：端口跳跃面板侧（②）＋IPv6 入站面板侧（③） ----------

import (
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
)

// TestVersion1476 版本号与 VERSION 文件都是 1.4.76（1.4.77 起断言同步到
// 1.4.77；CHANGELOG 的 v1.4.76 一节仍由 TestChangelog1476 覆盖）。
func TestVersion1476(t *testing.T) {
	if Version != "1.4.101" {
		t.Fatalf("Version 应为 1.4.101，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.101" {
		t.Fatalf("VERSION 文件应为 1.4.101，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1476 CHANGELOG 有 v1.4.76 一节（置顶，在 v1.4.75 之上），
// 写明端口跳跃、IPv6、hop_ports、syncWatchdogInputs、节点统计、TUTORIAL。
func TestChangelog1476(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.76") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.76 一节")
	}
	if strings.Index(s, "### v1.4.76") > strings.Index(s, "### v1.4.75") {
		t.Fatal("CHANGELOG.md 里 v1.4.76 一节应在 v1.4.75 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.76"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"端口跳跃", "IPv6", "hop_ports", "syncWatchdogInputs", "节点统计", "TUTORIAL"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.76 一节应提到：%s", want)
		}
	}
}

// TestTutorialVersion1476 仓库教程的版本现状句是 1.4.76（1.4.77 起同步到 1.4.77）。
func TestTutorialVersion1476(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.101** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.101")
	}
}

// TestVersionAssertions1476 旧版写死版本断言已同步到 1.4.76：
// panel/*_test.go 里不应再有旧版号的写死版本比较（Version !=／==），
// 也不应再有旧版号的教程版本现状句断言。
// 旧版号字面量拆开写，免得本文件自己含旧版号；报错信息里的旧版号
// （历史注释／旧测试的失败文案）不算没同步，只查断言本身。
// 例外：panel_1475_test.go 的 TestChangelog1475 仍在断言 v1.4.75 一节
// 存在（那是上一版的 CHANGELOG 测试，不是版本断言），不算。
func TestVersionAssertions1476(t *testing.T) {
	old := "1.4." + "75"
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读 panel 目录失败：%v", err)
	}
	n := 0
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(e.Name())
		if err != nil {
			t.Fatalf("读 %s 失败：%v", e.Name(), err)
		}
		n++
		for _, ln := range strings.Split(string(b), "\n") {
			if (strings.Contains(ln, "\""+old+"\"") || strings.Contains(ln, "'"+old+"'")) && (strings.Contains(ln, "!=") || strings.Contains(ln, "==")) {
				t.Fatalf("%s 里还有旧版号 %s 的写死版本比较，没同步到 1.4.76：%s", e.Name(), old, strings.TrimSpace(ln))
			}
			if strings.Contains(ln, "面板版本现状以 **"+old+"** 为准") {
				t.Fatalf("%s 里还有旧版号 %s 的教程版本断言，没同步到 1.4.76：%s", e.Name(), old, strings.TrimSpace(ln))
			}
		}
	}
	if n == 0 {
		t.Fatal("panel 目录下应有 *_test.go")
	}
}

// ---------- ② 端口跳跃：解析与校验 ----------

// TestParseHopPorts1476 端口段解析：格式、范围、起止、跨度。
func TestParseHopPorts1476(t *testing.T) {
	lo, hi, msg := parseHopPorts("20000-30000")
	if msg != "" || lo != 20000 || hi != 30000 {
		t.Fatalf("20000-30000 应通过（20000／30000），实际 lo=%d hi=%d msg=%q", lo, hi, msg)
	}
	lo, hi, msg = parseHopPorts(" 20000-30000 ")
	if msg != "" || lo != 20000 || hi != 30000 {
		t.Fatalf("两端空格应容忍，实际 lo=%d hi=%d msg=%q", lo, hi, msg)
	}
	for _, bad := range []string{
		"", "20000", "20000-", "-30000", "20000-30000-40000",
		"abc-def", "20000-def", "30000-20000", "20000-20000",
		"0-100", "1-65536", "20000-30001", "1-10002",
	} {
		if _, _, msg := parseHopPorts(bad); msg == "" {
			t.Fatalf("端口段 %q 应报错", bad)
		}
	}
	// 跨度恰好 10000 通过（②设计约束：段长度 10000 个端口以内）。
	if _, _, msg := parseHopPorts("20000-30000"); msg != "" {
		t.Fatalf("跨度 10000 应通过，实际 %q", msg)
	}
	if _, _, msg := parseHopPorts("1-10001"); msg != "" {
		t.Fatalf("跨度 10000（1-10001）应通过，实际 %q", msg)
	}
}

// hopInbound1476 拼一条能过 validateInbound 的入站夹具。
func hopInbound1476(tag, protocol string, port int) NodeInbound {
	ib := NodeInbound{InboundTag: tag, Protocol: protocol, Port: port, Listen: "0.0.0.0", Enabled: true}
	switch protocol {
	case "hysteria2", "tuic":
		ib.Transport = "quic"
		ib.SNI = "hy2.example.com"
	case "vless":
		ib.Transport = "reality"
		ib.Security = "reality"
		ib.SNI = "www.microsoft.com"
		ib.RealityPublicKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		ib.RealityShortID = "abcdef01"
		ib.RealityDest = "www.microsoft.com:443"
		ib.RealityServerName = "www.microsoft.com"
		ib.RealityFingerprint = "chrome"
		ib.Flow = "xtls-rprx-vision"
	case "shadowsocks":
		ib.Transport = "tcp"
		ib.Security = "none"
		ib.SSMethod = "aes-256-gcm"
		ib.SSPassword = "0123456789abcdef"
	}
	return ib
}

// TestValidateInboundHopPorts1476 入站校验：端口段只对 HY2/TUIC 有效，
// 格式与跨度走 parseHopPorts；空 = 用全局默认，不校验。
func TestValidateInboundHopPorts1476(t *testing.T) {
	hy2 := hopInbound1476("hy2-443", "hysteria2", 443)
	hy2.HopPorts = "20000-30000"
	if msg := validateInbound(hy2); msg != "" {
		t.Fatalf("HY2 带合法端口段应通过，实际 %q", msg)
	}
	hy2.HopPorts = ""
	if msg := validateInbound(hy2); msg != "" {
		t.Fatalf("HY2 端口段留空（用全局默认）应通过，实际 %q", msg)
	}
	tuic := hopInbound1476("tuic-8443", "tuic", 8443)
	tuic.HopPorts = "21000-22000"
	if msg := validateInbound(tuic); msg != "" {
		t.Fatalf("TUIC 带合法端口段应通过，实际 %q", msg)
	}
	for _, bad := range []string{"20000", "30000-20000", "20000-30001", "0-100"} {
		hy2.HopPorts = bad
		if msg := validateInbound(hy2); msg == "" {
			t.Fatalf("HY2 端口段 %q 应报错", bad)
		}
	}
	// 非 HY2/TUIC 填了端口段就报错。
	vl := hopInbound1476("reality-443", "vless", 443)
	vl.HopPorts = "20000-30000"
	if msg := validateInbound(vl); msg == "" || !strings.Contains(msg, "只对 HY2/TUIC") {
		t.Fatalf("VLESS 填端口段应报“只对 HY2/TUIC 入站有效”，实际 %q", msg)
	}
	ss := hopInbound1476("ss-8388", "shadowsocks", 8388)
	ss.HopPorts = "20000-30000"
	if msg := validateInbound(ss); msg == "" || !strings.Contains(msg, "只对 HY2/TUIC") {
		t.Fatalf("SS 填端口段应报“只对 HY2/TUIC 入站有效”，实际 %q", msg)
	}
}

// TestValidateHopPortsConflict1476 整表校验：启用的 HY2/TUIC 入站的
// 跳跃段里不能含其它已启用入站的端口；停用的不占端口；自己的端口
// 在自己段里不算冲突。
func TestValidateHopPortsConflict1476(t *testing.T) {
	hy2 := hopInbound1476("hy2-443", "hysteria2", 443)
	hy2.HopPorts = "20000-30000"
	ss := hopInbound1476("ss-8388", "shadowsocks", 8388)
	// SS 端口 8388 不在段里：通过。
	if msg := validateInboundList([]NodeInbound{hy2, ss}, ""); msg != "" {
		t.Fatalf("段内无其他入站端口应通过，实际 %q", msg)
	}
	// SS 改到段内端口 25000：冲突。
	ss.Port = 25000
	if msg := validateInboundList([]NodeInbound{hy2, ss}, ""); msg == "" || !strings.Contains(msg, "端口跳跃段冲突") {
		t.Fatalf("段内含 SS 端口 25000 应报端口跳跃段冲突，实际 %q", msg)
	}
	// SS 停用：不占端口，通过。
	ss.Enabled = false
	if msg := validateInboundList([]NodeInbound{hy2, ss}, ""); msg != "" {
		t.Fatalf("段内端口的入站停用后应通过，实际 %q", msg)
	}
	// HY2 自己的端口在自己段里：不算冲突（DNAT 到自己是空操作）。
	hy2.Port = 25000
	hy2.HopPorts = "20000-30000"
	ss.Port = 8388
	ss.Enabled = true
	if msg := validateInboundList([]NodeInbound{hy2, ss}, ""); msg != "" {
		t.Fatalf("自己的端口在自己段里不应算冲突，实际 %q", msg)
	}
}

// ---------- ②＋③ 订阅渲染 ----------

// seedHopNode1476 登记一台带 HY2／TUIC／REALITY／SS 入站的节点，
// 契约用户 su-1476 能上它（UserIDs nil＝全部用户）。
func seedHopNode1476(t *testing.T, s *Server, h http.Handler, cookie string) int64 {
	t.Helper()
	id, _ := createNode1400(t, h, cookie, "hop-node", "203.0.113.1")
	s.nodes.mu.Lock()
	n := s.nodes.getNode(id)
	n.Inbounds = []NodeInbound{
		hopInbound1476("hy2-443", "hysteria2", 443),
		hopInbound1476("tuic-8443", "tuic", 8443),
		hopInbound1476("reality-443", "vless", 443),
		hopInbound1476("ss-8388", "shadowsocks", 8388),
	}
	for i := range n.Inbounds {
		n.Inbounds[i].NodeID = id
		n.Inbounds[i].InboundID = int64(i + 1)
	}
	n.UserIDs = nil
	s.nodes.mu.Unlock()
	s.cfg.SubUsers = append(s.cfg.SubUsers, SubUser{
		ID: "su-1476", Name: "跳跃用户",
		NodeUUIDs: map[string]string{"203.0.113.1": "11111111-2222-3333-4444-555555555555"},
	})
	return id
}

// linksByName1476 按名字查订阅链接。
func linksByName1476(links []subLink) map[string]subLink {
	m := map[string]subLink{}
	for _, l := range links {
		m[l.Name] = l
	}
	return m
}

// TestHopPortsSubLinks1476 订阅渲染：HY2/TUIC 直连链接带 hop_ports
// 参数（入站单独填的用入站的，没填的用全局默认）；REALITY 与 SS
// 的链接不带；名字后缀仍是 -A。
func TestHopPortsSubLinks1476(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	seedHopNode1476(t, s, h, ck)
	// HY2 入站单独填一段 21000-22000。
	s.nodes.mu.Lock()
	n := s.nodes.getNode(1)
	n.Inbounds[0].HopPorts = "21000-22000"
	s.nodes.mu.Unlock()

	links := s.backendSubLinksForUser("subuser", "su-1476")
	byName := linksByName1476(links)
	hy2, ok := byName["hop-node-hy2-443-A"]
	if !ok {
		t.Fatalf("应有 HY2 直连链接 hop-node-hy2-443-A，实际 %v", links)
	}
	if !strings.Contains(hy2.Link, "hop_ports=21000-22000") {
		t.Fatalf("HY2 直连链接应用入站单独填的段 21000-22000，实际 %s", hy2.Link)
	}
	tuic, ok := byName["hop-node-tuic-8443-A"]
	if !ok {
		t.Fatalf("应有 TUIC 直连链接 hop-node-tuic-8443-A，实际 %v", links)
	}
	if !strings.Contains(tuic.Link, "hop_ports=21000-30000") {
		t.Fatalf("TUIC 没单独填段，直连链接应用全局默认 21000-30000，实际 %s", tuic.Link)
	}
	for _, name := range []string{"hop-node-reality-443-A", "hop-node-ss-8388-A"} {
		l, ok := byName[name]
		if !ok {
			t.Fatalf("应有链接 %s，实际 %v", name, links)
		}
		if strings.Contains(l.Link, "hop_ports") {
			t.Fatalf("%s 不应带 hop_ports 参数，实际 %s", name, l.Link)
		}
	}
}

// TestHopPortsRelayNoHop1476 中转 -B 链接不带 hop_ports（跳跃段的
// DNAT 建在落地节点上，中转机没法跟着跳，B 链接只走 443 主力）。
func TestHopPortsRelayNoHop1476(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	seedHopNode1476(t, s, h, ck)
	// 中转机 203.0.113.200:30004 转节点 203.0.113.1:443（UDP，HY2 用）。
	seedRemoteRelay1425(t, s, "rm-1", "203.0.113.200", []centralRelayRoute{
		{ListenAddr: "0.0.0.0:30004", RemoteAddr: "203.0.113.1", RemotePort: 443, Proto: "udp"},
	})
	links := s.backendSubLinksForUser("subuser", "su-1476")
	byName := linksByName1476(links)
	b, ok := byName["hop-node-hy2-443-B"]
	if !ok {
		t.Fatalf("有匹配 UDP 路由时 HY2 应出 -B 链接，实际 %v", links)
	}
	if strings.Contains(b.Link, "hop_ports") {
		t.Fatalf("中转 -B 链接不应带 hop_ports，实际 %s", b.Link)
	}
	if !strings.Contains(b.Link, "203.0.113.200:30004") {
		t.Fatalf("-B 链接 host 应是中转监听地址，实际 %s", b.Link)
	}
	// 直连 -A 仍带（全局默认）。
	a, ok := byName["hop-node-hy2-443-A"]
	if !ok || !strings.Contains(a.Link, "hop_ports=21000-30000") {
		t.Fatalf("HY2 直连 -A 应带全局默认段，实际 %v", links)
	}
}

// TestV6SubLinks1476 v6 订阅链接：上报过 IPv6 的节点，HY2 多一条
// -v6-A（名字后缀 -v6 放 A 之前，host 用域名、不用字面量 IPv6，
// 同样带 hop_ports）；REALITY（SNI 是伪装目标）与 SS 不出 v6 链接；
// 没上报 IPv6 的节点不出 v6 链接；名字尾巴不许是 -v6。
func TestV6SubLinks1476(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id := seedHopNode1476(t, s, h, ck)
	// 先不报 v6：HY2 只有 -A。
	links := s.backendSubLinksForUser("subuser", "su-1476")
	for _, l := range links {
		if strings.Contains(l.Name, "-v6") {
			t.Fatalf("没上报 IPv6 时不应出 v6 链接，实际 %v", links)
		}
	}
	// 上报 v6（美国01 的地址）。
	s.nodes.mu.Lock()
	n := s.nodes.getNode(id)
	n.IPv6 = "2602:f988:211:4ad::766"
	s.nodes.mu.Unlock()
	links = s.backendSubLinksForUser("subuser", "su-1476")
	byName := linksByName1476(links)
	v6, ok := byName["hop-node-hy2-443-v6-A"]
	if !ok {
		t.Fatalf("上报 IPv6 后 HY2 应多一条 v6 链接 hop-node-hy2-443-v6-A，实际 %v", links)
	}
	u, err := url.Parse(v6.Link)
	if err != nil {
		t.Fatalf("v6 链接解析失败：%v：%s", err, v6.Link)
	}
	if !strings.Contains(u.Host, "hy2.example.com") {
		t.Fatalf("v6 链接 host 应用入站域名（域名＋AAAA 路线），实际 %s", v6.Link)
	}
	if strings.Contains(v6.Link, "2602:") {
		t.Fatalf("v6 链接不应含字面量 IPv6 地址，实际 %s", v6.Link)
	}
	if !strings.Contains(v6.Link, "hop_ports=21000-30000") {
		t.Fatalf("HY2 的 v6 链接同样应带 hop_ports，实际 %s", v6.Link)
	}
	if strings.HasSuffix(v6.Name, "-v6") {
		t.Fatalf("v6 链接名字尾巴不许是 -v6，实际 %q", v6.Name)
	}
	// REALITY 与 SS 不出 v6 链接（REALITY 的 SNI 是伪装目标、SS 无证书域名）。
	for _, l := range links {
		if strings.Contains(l.Name, "reality-443-v6") || strings.Contains(l.Name, "ss-8388-v6") {
			t.Fatalf("REALITY／SS 不应出 v6 链接，实际 %v", links)
		}
	}
	// TUIC 同样出 v6（8443 端口，域名走 SNI）。
	tuicV6, ok := byName["hop-node-tuic-8443-v6-A"]
	if !ok {
		t.Fatalf("TUIC 也应出 v6 链接 hop-node-tuic-8443-v6-A，实际 %v", links)
	}
	if !strings.Contains(tuicV6.Link, "hy2.example.com:8443") {
		t.Fatalf("TUIC v6 链接 host 应是域名:8443，实际 %s", tuicV6.Link)
	}
}

// TestSingboxHopPorts1476 sing-box JSON 出站：链接上带 hop_ports 参数
// 时进出站字段，不带就不填（旧订阅照常）。
func TestSingboxHopPorts1476(t *testing.T) {
	hy2With := subLink{Name: "hop-node-hy2-443-A", Link: "hysteria2://11111111-2222-3333-4444-555555555555@203.0.113.1:443?sni=hy2.example.com&alpn=h3&hop_ports=20000-30000"}
	ob, ok := singboxOutboundFromLink(hy2With)
	if !ok {
		t.Fatalf("带 hop_ports 的 HY2 链接应生成出站")
	}
	if ob["hop_ports"] != "20000-30000" {
		t.Fatalf("HY2 出站应带 hop_ports=20000-30000，实际 %v", ob)
	}
	hy2Plain := subLink{Name: "hop-node-hy2-443-A", Link: "hysteria2://11111111-2222-3333-4444-555555555555@203.0.113.1:443?sni=hy2.example.com&alpn=h3"}
	ob, ok = singboxOutboundFromLink(hy2Plain)
	if !ok {
		t.Fatalf("不带 hop_ports 的 HY2 链接应生成出站")
	}
	if _, has := ob["hop_ports"]; has {
		t.Fatalf("不带 hop_ports 的链接，出站不应有 hop_ports 字段，实际 %v", ob)
	}
	tuicWith := subLink{Name: "hop-node-tuic-8443-A", Link: "tuic://11111111-2222-3333-4444-555555555555:11111111-2222-3333-4444-555555555555@203.0.113.1:8443?congestion_control=bbr&alpn=h3&sni=hy2.example.com&hop_ports=21000-22000"}
	ob, ok = singboxOutboundFromLink(tuicWith)
	if !ok || ob["hop_ports"] != "21000-22000" {
		t.Fatalf("TUIC 出站应带 hop_ports=21000-22000，实际 ok=%v %v", ok, ob)
	}
}

// ---------- ② 全局默认设置接口 ----------

// hopPortsSettings1476 读设置接口里的 hop_ports。
func hopPortsSettings1476(t *testing.T, h http.Handler, cookie string) string {
	t.Helper()
	code, body := authed1400(t, h, cookie, "GET", "/api/v1/settings", "")
	if code != 200 {
		t.Fatalf("设置接口应 200，实际 %d：%s", code, body)
	}
	v, ok := respMap1400(t, body)["hop_ports"]
	if !ok {
		t.Fatalf("设置接口应回 hop_ports：%s", body)
	}
	s, _ := v.(string)
	return s
}

// TestHopPortsSettingsAPI1476 设置接口：新装默认 21000-30000；保存
// 成功记审计；格式不对（不是 起-止、越界、跨度 >10000、空）回 400，
// 失败后存量值不动。
func TestHopPortsSettingsAPI1476(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	if got := hopPortsSettings1476(t, h, ck); got != "21000-30000" {
		t.Fatalf("新装面板端口跳跃默认应为 21000-30000，实际 %q", got)
	}
	code, body := authed1400(t, h, ck, "POST", "/api/v1/settings/hop-ports", `{"hop_ports":"21000-22000"}`)
	if code != 200 {
		t.Fatalf("保存端口跳跃默认段应 200，实际 %d：%s", code, body)
	}
	if got := hopPortsSettings1476(t, h, ck); got != "21000-22000" {
		t.Fatalf("保存后应回显 21000-22000，实际 %q", got)
	}
	ents := auditEntries1474(t, s, "改端口跳跃全局默认")
	if len(ents) != 1 || ents[0].Result != "成功" {
		t.Fatalf("应记 1 条“改端口跳跃全局默认／成功”审计，实际 %+v", ents)
	}
	for _, bad := range []string{
		`{"hop_ports":""}`, `{"hop_ports":"20000"}`, `{"hop_ports":"30000-20000"}`,
		`{"hop_ports":"0-100"}`, `{"hop_ports":"20000-30001"}`, `{"hop_ports":"abc-def"}`,
	} {
		if code, body := authed1400(t, h, ck, "POST", "/api/v1/settings/hop-ports", bad); code != 400 {
			t.Fatalf("非法端口段 %s 应 400，实际 %d：%s", bad, code, body)
		}
	}
	if got := hopPortsSettings1476(t, h, ck); got != "21000-22000" {
		t.Fatalf("非法保存失败后值应保留 21000-22000，实际 %q", got)
	}
}

// ---------- ②＋③ 配置文档下发 ----------

// TestHopPortsConfigDoc1476 配置文档下发含全局 hop_ports（结构字段与
// 手拼响应 map 两处——configDocWatchdog1475 读的是手拼 map）；改完
// 设置后下次拉取即变；有 v6 的节点，监听默认走双栈 "::"（只动没显式
// 填过的，管理员手填了指定 IP 的不动）；无 v6 的节点原样不动。
func TestHopPortsConfigDoc1476(t *testing.T) {
	s, h, cookie, cert := setupTrafficNode1404(t)
	// 节点 1 挂三条入站：监听空、监听 0.0.0.0、监听指定 IP。
	s.nodes.mu.Lock()
	n := s.nodes.getNode(1)
	n.Inbounds = []NodeInbound{
		hopInbound1476("reality-443", "vless", 443),
		hopInbound1476("ss-8388", "shadowsocks", 8388),
		hopInbound1476("ss-9399", "shadowsocks", 9399),
	}
	n.Inbounds[0].Listen = ""
	n.Inbounds[1].Listen = "0.0.0.0"
	n.Inbounds[2].Listen = "203.0.113.9"
	s.nodes.mu.Unlock()

	// 无 v6：hop_ports 下发默认，监听原样不动。
	doc := configDocWatchdog1475(t, h, cert)
	if doc["hop_ports"] != "21000-30000" {
		t.Fatalf("配置文档默认应下发 hop_ports=21000-30000，实际 %v", doc["hop_ports"])
	}
	inbs, _ := doc["inbounds"].([]any)
	if len(inbs) != 3 {
		t.Fatalf("配置文档应下发 3 条入站，实际 %v", doc["inbounds"])
	}
	// 空 listen 在配置文档里被 omitempty 省掉（nil），0.0.0.0 原样在。
	l0 := inbs[0].(map[string]any)["listen"]
	if (l0 != nil && l0 != "") || inbs[1].(map[string]any)["listen"] != "0.0.0.0" {
		t.Fatalf("无 v6 的节点监听应原样（空／0.0.0.0），实际 %v", inbs)
	}
	// 改全局默认：下次拉取即变。
	if code, body := authed1400(t, h, cookie, "POST", "/api/v1/settings/hop-ports", `{"hop_ports":"21000-22000"}`); code != 200 {
		t.Fatalf("保存端口跳跃默认段应 200，实际 %d：%s", code, body)
	}
	doc = configDocWatchdog1475(t, h, cert)
	if doc["hop_ports"] != "21000-22000" {
		t.Fatalf("改完设置后配置文档应下发 hop_ports=21000-22000，实际 %v", doc["hop_ports"])
	}
	// 上报 v6：监听空与 0.0.0.0 的改走 "::"，指定 IP 的不动。
	s.nodes.mu.Lock()
	n = s.nodes.getNode(1)
	n.IPv6 = "2602:f988:211:4ad::766"
	s.nodes.mu.Unlock()
	doc = configDocWatchdog1475(t, h, cert)
	inbs, _ = doc["inbounds"].([]any)
	if len(inbs) != 3 {
		t.Fatalf("配置文档应下发 3 条入站，实际 %v", doc["inbounds"])
	}
	if inbs[0].(map[string]any)["listen"] != "::" || inbs[1].(map[string]any)["listen"] != "::" {
		t.Fatalf("有 v6 的节点，监听空／0.0.0.0 应下发 \"::\"，实际 %v", inbs)
	}
	if inbs[2].(map[string]any)["listen"] != "203.0.113.9" {
		t.Fatalf("显式填过的监听地址不应动，实际 %v", inbs[2])
	}
}

// ---------- ③ IPv6 上报 ----------

// trafficBodyIPv61476 拼一发带（或不带）ipv6 的上报：health 里带
// agent_version 与可选的 ipv6 字段。
func trafficBodyIPv61476(windowStart, windowEnd int, ipv6 string) string {
	health := `"agent_version":"0.1.16","xray_version":"26.11.9","xray_running":true,"xray_restarts":0,"singbox_running":true,"singbox_restarts":0,"config_version":3,"last_error":"","cpu_percent":3.2,"mem_mb":210`
	if ipv6 != "" {
		health += `,"ipv6":"` + ipv6 + `"`
	}
	return `{"node_id":1,"window_start":` + itoa1400(int64(windowStart)) + `,"window_end":` + itoa1400(int64(windowEnd)) + `,"users":[],"inbounds":[],"online":[],"health":{` + health + `}}`
}

// TestTrafficIPv61476 带 ipv6 的上报不再 400（decodeJSON 须认这个新
// 字段，1.4.75 的 6 字段同款教训），且落盘、详情里能读到；老 agent
// 不发 ipv6 时不清空存量。
func TestTrafficIPv61476(t *testing.T) {
	s, h, cookie, cert := setupTrafficNode1404(t)
	if code, body := postTraffic1404(t, h, cert, trafficBodyIPv61476(1000, 1060, "2602:f988:211:4ad::766")); code != 200 {
		t.Fatalf("带 ipv6 的上报应 200（不再 400），实际 %d：%s", code, body)
	}
	bh := backendHealth1475(t, h, cookie)
	if bh["ipv6"] != "2602:f988:211:4ad::766" {
		t.Fatalf("详情里 ipv6 应为 2602:f988:211:4ad::766：%v", bh)
	}
	n := s.nodes.getNode(1)
	if n.IPv6 != "2602:f988:211:4ad::766" {
		t.Fatalf("store 里 IPv6 不对：%+v", n)
	}
	// 老 agent 上报（无 ipv6 字段）：照常通过，存量不清空。
	if code, body := postTraffic1404(t, h, cert, trafficBodyIPv61476(1060, 1120, "")); code != 200 {
		t.Fatalf("不带 ipv6 的上报应 200，实际 %d：%s", code, body)
	}
	if n := s.nodes.getNode(1); n.IPv6 != "2602:f988:211:4ad::766" {
		t.Fatalf("老 agent 上报后存量 IPv6 不应被清空，实际 %+v", n)
	}
	// 带空串 ipv6 的上报（本机无 v6 的 agent）：同样不清空存量。
	emptyBody := strings.Replace(trafficBodyIPv61476(1120, 1180, ""), `"agent_version":"0.1.16"`, `"agent_version":"0.1.16","ipv6":""`, 1)
	if code, body := postTraffic1404(t, h, cert, emptyBody); code != 200 {
		t.Fatalf("带空 ipv6 的上报应 200，实际 %d：%s", code, body)
	}
	if n := s.nodes.getNode(1); n.IPv6 != "2602:f988:211:4ad::766" {
		t.Fatalf("空串 ipv6 上报后存量 IPv6 不应被清空，实际 %+v", n)
	}
}
