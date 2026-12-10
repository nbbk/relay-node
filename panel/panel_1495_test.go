package main

// ---------- v1.4.95：中转专用入站（B 链接单独计倍率） ----------

import (
	"net/http"
	"os"
	"strings"
	"testing"
)

// TestVersion1495 版本号与 VERSION 文件都是 1.4.99（断言随版本走；
// 本文件是 1.4.95 功能的回归用例，CHANGELOG 一节仍锚 1.4.95）。
func TestVersion1495(t *testing.T) {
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

// TestChangelog1495 CHANGELOG 有 v1.4.95 一节（在 v1.4.94 之上），
// 写明 1.4.95 的内容（中转专用、倍率）；v1.4.94 一节仍在下面，仍提
// VMess、Content-Disposition（历史不动）。
func TestChangelog1495(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.95") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.95 一节")
	}
	if strings.Index(s, "### v1.4.95") > strings.Index(s, "### v1.4.94") {
		t.Fatal("CHANGELOG.md 里 v1.4.95 一节应在 v1.4.94 之上")
	}
	sec := s[strings.Index(s, "### v1.4.95"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"中转专用", "倍率"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.95 一节应提到：%s", want)
		}
	}
	sec94 := s[strings.Index(s, "### v1.4.94"):]
	if i := strings.Index(sec94[10:], "\n### v"); i >= 0 {
		sec94 = sec94[:10+i]
	}
	for _, want := range []string{"VMess", "Content-Disposition"} {
		if !strings.Contains(sec94, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.94 一节应仍提到：%s", want)
		}
	}
}

// TestTutorialVersion1495 仓库教程的版本现状句是 1.4.101，并提到中转专用入站。
func TestTutorialVersion1495(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.101** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.101")
	}
	if !strings.Contains(string(tut), "中转专用入站") {
		t.Fatal("TUTORIAL.md 应提到中转专用入站")
	}
}

// relayInbound1495 拼一条中转专用入站夹具（倍率 2）。
func relayInbound1495(tag, protocol string, port int) NodeInbound {
	ib := hopInbound1476(tag, protocol, port)
	ib.RelayOnly = true
	ib.Multiplier = 2
	return ib
}

// TestRelayOnlyValidate1495 中转专用入站的单条与整表校验。
func TestRelayOnlyValidate1495(t *testing.T) {
	// XHTTP 不能勾中转专用。
	xhttp := hopInbound1476("xhttp-relay", "vless", 18000)
	xhttp.Transport = "xhttp"
	xhttp.RelayOnly = true
	if msg := validateInbound(xhttp); msg == "" || !strings.Contains(msg, "不支持 XHTTP") {
		t.Fatalf("XHTTP 中转专用应报不支持 XHTTP，实际 %q", msg)
	}
	// 端口须在 10000–60000 之间。
	for _, p := range []int{443, 9999, 60001} {
		ib := relayInbound1495("reality-relay", "vless", p)
		if msg := validateInbound(ib); msg == "" || !strings.Contains(msg, "10000–60000") {
			t.Fatalf("中转专用端口 %d 应报 10000–60000，实际 %q", p, msg)
		}
	}
	// 段内端口通过单条校验。
	if msg := validateInbound(relayInbound1495("reality-relay", "vless", 18000)); msg != "" {
		t.Fatalf("中转专用端口 18000 应通过，实际 %q", msg)
	}
	// 中转专用端口不能与同传输类型的已启用入站同端口。
	ordinary := hopInbound1476("reality-443", "vless", 443)
	ordinary.Multiplier = 1
	dup := relayInbound1495("reality-relay", "vless", 18000)
	other := hopInbound1476("reality-18000", "vless", 18000)
	if msg := validateInboundList([]NodeInbound{ordinary, dup, other}, "21000-30000"); msg == "" || !strings.Contains(msg, "已被") {
		t.Fatalf("中转专用端口撞普通入站应报已被占用，实际 %q", msg)
	}
	// TCP 443 与 QUIC 443 不算同传输类型：UDP 443 的 HY2 与 TCP 18000
	// 的中转专用 REALITY 不冲突（端口不同，类型也不同）。
	hy2 := hopInbound1476("hy2-443", "hysteria2", 443)
	if msg := validateInboundList([]NodeInbound{ordinary, hy2, relayInbound1495("reality-relay", "vless", 18000)}, "21000-30000"); msg != "" {
		t.Fatalf("TCP 专用入站与 UDP 443 入站不应冲突，实际 %q", msg)
	}
	// 中转专用端口落在全局默认跳跃段里：整表校验拦住（自己的段也算）。
	// 节点上没有 HY2 入站也拦——全局默认段照样生效。
	inRange := relayInbound1495("reality-relay", "vless", 25000)
	if msg := validateInboundList([]NodeInbound{ordinary, inRange}, "21000-30000"); msg == "" || !strings.Contains(msg, "落在端口跳跃段") {
		t.Fatalf("中转专用端口 25000 落在跳跃段里应报错，实际 %q", msg)
	}
	// 旧缺口：普通入站端口落在全局默认跳跃段里也拦（以前只看入站自填段）。
	ss := hopInbound1476("ss-25000", "shadowsocks", 25000)
	if msg := validateInboundList([]NodeInbound{ordinary, hy2, ss}, "21000-30000"); msg == "" || !strings.Contains(msg, "端口跳跃段冲突") {
		t.Fatalf("普通入站端口 25000 落在全局默认跳跃段里应报端口跳跃段冲突，实际 %q", msg)
	}
	// 全局段留空时只看自填段：SS 25000 通过（没有生效的段）。
	if msg := validateInboundList([]NodeInbound{ordinary, hy2, ss}, ""); msg != "" {
		t.Fatalf("全局段留空且没人自填段时 SS 25000 应通过，实际 %q", msg)
	}
}

// TestRelayMultiplierDefault1495 中转专用入站默认倍率：2×同协议普通入站。
func TestRelayMultiplierDefault1495(t *testing.T) {
	ordinary2 := hopInbound1476("reality-443", "vless", 443)
	ordinary2.Multiplier = 2
	// 9929 口径：普通入站倍率 2 → 专用默认 4。
	if got := defaultRelayMultiplier([]NodeInbound{ordinary2}, "vless"); got != 4 {
		t.Fatalf("普通入站倍率 2 时专用默认应为 4，实际 %v", got)
	}
	ordinary1 := hopInbound1476("reality-443", "vless", 443)
	ordinary1.Multiplier = 1
	// 美国01／测试机口径：普通入站倍率 1 → 专用默认 2。
	if got := defaultRelayMultiplier([]NodeInbound{ordinary1}, "vless"); got != 2 {
		t.Fatalf("普通入站倍率 1 时专用默认应为 2，实际 %v", got)
	}
	// 没有同协议普通入站时默认 2（不同协议的不算）。
	hy2 := hopInbound1476("hy2-443", "hysteria2", 443)
	hy2.Multiplier = 2
	if got := defaultRelayMultiplier([]NodeInbound{hy2}, "vless"); got != 2 {
		t.Fatalf("没有同协议普通入站时专用默认应为 2，实际 %v", got)
	}
	// 普通入站倍率 0／未填按 1 → 专用默认 2。
	ordinary0 := hopInbound1476("reality-443", "vless", 443)
	ordinary0.Multiplier = 0
	if got := defaultRelayMultiplier([]NodeInbound{ordinary0}, "vless"); got != 2 {
		t.Fatalf("普通入站倍率 0 时专用默认应为 2，实际 %v", got)
	}
	// 钳制：普通入站倍率 100 → 2×100＝200 钳到 100。
	ordinary100 := hopInbound1476("reality-443", "vless", 443)
	ordinary100.Multiplier = 100
	if got := defaultRelayMultiplier([]NodeInbound{ordinary100}, "vless"); got != 100 {
		t.Fatalf("普通入站倍率 100 时专用默认应钳到 100，实际 %v", got)
	}
	// 已停用的普通入站不算。
	ordinary1.Enabled = false
	if got := defaultRelayMultiplier([]NodeInbound{ordinary1}, "vless"); got != 2 {
		t.Fatalf("同协议普通入站停用时专用默认应为 2，实际 %v", got)
	}
}

// TestRelayPortAllocator1495 中转专用端口分配器：段内、避开已占端口与跳跃段。
func TestRelayPortAllocator1495(t *testing.T) {
	ordinary := hopInbound1476("reality-443", "vless", 443)
	hy2 := hopInbound1476("hy2-443", "hysteria2", 443)
	list := []NodeInbound{ordinary, hy2}
	for i := 0; i < 20; i++ {
		p, err := randomFreeRelayPort(list, 0, "21000-30000")
		if err != nil {
			t.Fatalf("分配端口应成功，实际 %v", err)
		}
		if p < 10000 || p > 60000 || (p >= 21000 && p <= 30000) {
			t.Fatalf("分配的端口应在 10000–60000 且在跳跃段外，实际 %d", p)
		}
	}
	// 自填的跳跃段也避开。
	hy2.HopPorts = "15000-16000"
	for i := 0; i < 20; i++ {
		p, err := randomFreeRelayPort([]NodeInbound{ordinary, hy2}, 0, "21000-30000")
		if err != nil {
			t.Fatalf("分配端口应成功，实际 %v", err)
		}
		if p >= 15000 && p <= 16000 {
			t.Fatalf("分配的端口应避开自填跳跃段 15000-16000，实际 %d", p)
		}
	}
}

// seedRelayNode1495 登记一台带中转专用入站的节点：普通 reality-443／
// hy2-443（倍率 1）＋专用 reality-relay（18000，倍率 2）＋专用
// hy2-relay（18001，倍率 2）；用户 su-1495 能上它。
func seedRelayNode1495(t *testing.T, s *Server, h http.Handler, cookie string) int64 {
	t.Helper()
	id, _ := createNode1400(t, h, cookie, "relay-node", "203.0.113.1")
	s.nodes.mu.Lock()
	n := s.nodes.getNode(id)
	reality := hopInbound1476("reality-443", "vless", 443)
	reality.Multiplier = 1
	hy2 := hopInbound1476("hy2-443", "hysteria2", 443)
	hy2.Multiplier = 1
	n.Inbounds = []NodeInbound{reality, hy2, relayInbound1495("reality-relay", "vless", 18000), relayInbound1495("hy2-relay", "hysteria2", 18001)}
	for i := range n.Inbounds {
		n.Inbounds[i].NodeID = id
		n.Inbounds[i].InboundID = int64(i + 1)
	}
	n.UserIDs = nil
	s.nodes.mu.Unlock()
	s.cfg.SubUsers = append(s.cfg.SubUsers, SubUser{
		ID: "su-1495", Name: "中转专用用户",
		NodeUUIDs: map[string]string{"203.0.113.1": "11111111-2222-3333-4444-555555555555"},
	})
	return id
}

// TestRelayOnlySubLinks1495 订阅：A 链接不含中转专用入站；路由指到
// 专用端口时 B 链接从专用入站出（带专用端口与倍率的入站配置）。
func TestRelayOnlySubLinks1495(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	seedRelayNode1495(t, s, h, ck)
	// 没建路由时：A 链接只有两条普通的，没有专用入站的 A 链接。
	links := s.backendSubLinksForUser("subuser", "su-1495")
	byName := linksByName1476(links)
	for _, name := range []string{"relay-node-reality-443-A", "relay-node-hy2-443-A"} {
		if _, ok := byName[name]; !ok {
			t.Fatalf("应有普通入站 A 链接 %s，实际 %v", name, links)
		}
	}
	for _, name := range []string{"relay-node-reality-relay-A", "relay-node-hy2-relay-A"} {
		if _, ok := byName[name]; ok {
			t.Fatalf("中转专用入站不应出 A 链接 %s，实际 %v", name, links)
		}
	}
	// 路由指到专用端口：TCP 30004 → 18000、UDP 30005 → 18001。
	seedRemoteRelay1425(t, s, "rm-1", "203.0.113.200", []centralRelayRoute{
		{ListenAddr: "0.0.0.0:30004", RemoteAddr: "203.0.113.1", RemotePort: 18000, Proto: "tcp"},
		{ListenAddr: "0.0.0.0:30005", RemoteAddr: "203.0.113.1", RemotePort: 18001, Proto: "udp"},
	})
	links = s.backendSubLinksForUser("subuser", "su-1495")
	byName = linksByName1476(links)
	rb, ok := byName["relay-node-reality-relay-B"]
	if !ok {
		t.Fatalf("路由指到专用端口时应有 reality-relay 的 -B 链接，实际 %v", links)
	}
	if !strings.Contains(rb.Link, "203.0.113.200:30004") {
		t.Fatalf("-B 链接 host 应是中转监听地址 203.0.113.200:30004，实际 %s", rb.Link)
	}
	hb, ok := byName["relay-node-hy2-relay-B"]
	if !ok {
		t.Fatalf("路由指到专用端口时应有 hy2-relay 的 -B 链接，实际 %v", links)
	}
	if !strings.Contains(hb.Link, "203.0.113.200:30005") {
		t.Fatalf("-B 链接 host 应是中转监听地址 203.0.113.200:30005，实际 %s", hb.Link)
	}
	if strings.Contains(hb.Link, "hop_ports") {
		t.Fatalf("HY2 中转 -B 链接不应带 hop_ports，实际 %s", hb.Link)
	}
	// 路由指到专用端口时，普通入站不再出 -B 链接（目标端口变了）。
	for _, name := range []string{"relay-node-reality-443-B", "relay-node-hy2-443-B"} {
		if _, ok := byName[name]; ok {
			t.Fatalf("路由改指专用端口后普通入站不应再出 -B 链接 %s，实际 %v", name, links)
		}
	}
}

// TestRelayOnlySingleLink1495 单条链接接口：中转专用入站拒绝（400），
// 普通入站照常出链接。
func TestRelayOnlySingleLink1495(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id := seedRelayNode1495(t, s, h, ck)
	base := "/api/v1/nodes/" + itoa1400(id) + "/inbounds"
	code, body := authed1400(t, h, ck, "GET", base+"/3/link?user_id=subuser:su-1495", "")
	if code != 400 || !strings.Contains(body, "中转专用入站不出直连链接") {
		t.Fatalf("中转专用入站单条链接应 400 提示不出直连链接，实际 %d：%s", code, body)
	}
	code, body = authed1400(t, h, ck, "GET", base+"/1/link?user_id=subuser:su-1495", "")
	if code != 200 || !strings.Contains(body, "vless://") {
		t.Fatalf("普通入站单条链接应 200 出 vless 链接，实际 %d：%s", code, body)
	}
}

// TestRelayOnlyListLinkable1495 入站列表：中转专用入站 linkable=false
// 并附原因（卡片按钮随之置灰），普通入站 linkable=true。
func TestRelayOnlyListLinkable1495(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id := seedRelayNode1495(t, s, h, ck)
	list := listInbounds1401(t, h, ck, id)
	relay := inboundByTag1401(list, "reality-relay")
	if relay == nil {
		t.Fatalf("入站列表应有 reality-relay：%v", list)
	}
	if relay["linkable"] != false {
		t.Fatalf("中转专用入站 linkable 应为 false，实际 %v", relay["linkable"])
	}
	reason, _ := relay["link_reason"].(string)
	if !strings.Contains(reason, "中转专用") {
		t.Fatalf("中转专用入站 link_reason 应写明中转专用，实际 %q", reason)
	}
	ordinary := inboundByTag1401(list, "reality-443")
	if ordinary == nil {
		t.Fatalf("入站列表应有 reality-443：%v", list)
	}
	if ordinary["linkable"] != true {
		t.Fatalf("普通入站 linkable 应为 true，实际 %v", ordinary["linkable"])
	}
}

// TestRelayOnlyCreate1495 新建接口：端口留空自动分配、倍率默认 2×普通
// 入站、显式倍率保留、XHTTP 与非法端口拒绝。
func TestRelayOnlyCreate1495(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	// 节点 A：普通 reality 倍率 2（9929 口径）→ 专用默认 4。
	idA, _ := createNode1400(t, h, ck, "node-a", "203.0.113.11")
	_, _ = createInbound1401(t, h, ck, idA,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.microsoft.com","multiplier":2}`)
	_, relayA := createInbound1401(t, h, ck, idA,
		`{"inbound_tag":"reality-relay","protocol":"vless","transport":"reality","security":"reality","port":0,"sni":"www.microsoft.com","relay_only":true}`)
	portA, _ := relayA["port"].(float64)
	if portA < 10000 || portA > 60000 || (portA >= 21000 && portA <= 30000) {
		t.Fatalf("端口留空应自动分配 10000–60000 且在跳跃段外，实际 %v", portA)
	}
	if relayA["multiplier"] != float64(4) {
		t.Fatalf("普通入站倍率 2 时专用默认倍率应为 4，实际 %v", relayA["multiplier"])
	}
	if relayA["relay_only"] != true {
		t.Fatalf("新建的中转专用入站 relay_only 应为 true，实际 %v", relayA["relay_only"])
	}
	// 节点 B：普通 reality 倍率 1 → 专用默认 2；显式填 3 保留 3。
	idB, _ := createNode1400(t, h, ck, "node-b", "203.0.113.12")
	_, _ = createInbound1401(t, h, ck, idB,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.microsoft.com"}`)
	_, relayB := createInbound1401(t, h, ck, idB,
		`{"inbound_tag":"reality-relay","protocol":"vless","transport":"reality","security":"reality","port":0,"sni":"www.microsoft.com","relay_only":true}`)
	if relayB["multiplier"] != float64(2) {
		t.Fatalf("普通入站倍率 1 时专用默认倍率应为 2，实际 %v", relayB["multiplier"])
	}
	_, relayB3 := createInbound1401(t, h, ck, idB,
		`{"inbound_tag":"reality-relay2","protocol":"vless","transport":"reality","security":"reality","port":0,"sni":"www.microsoft.com","relay_only":true,"multiplier":3}`)
	if relayB3["multiplier"] != float64(3) {
		t.Fatalf("显式填倍率 3 应保留 3，实际 %v", relayB3["multiplier"])
	}
	// XHTTP 中转专用：400。
	code, body := authed1400(t, h, ck, "POST", "/api/v1/nodes/"+itoa1400(idB)+"/inbounds",
		`{"inbound_tag":"xhttp-relay","protocol":"vless","transport":"xhttp","security":"reality","port":18000,"sni":"www.microsoft.com","relay_only":true}`)
	if code != 400 || !strings.Contains(body, "不支持 XHTTP") {
		t.Fatalf("XHTTP 中转专用应 400 提示不支持 XHTTP，实际 %d：%s", code, body)
	}
	// 端口 443：400（不在 10000–60000 段里）。
	code, body = authed1400(t, h, ck, "POST", "/api/v1/nodes/"+itoa1400(idB)+"/inbounds",
		`{"inbound_tag":"reality-relay3","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.microsoft.com","relay_only":true}`)
	if code != 400 || !strings.Contains(body, "10000–60000") {
		t.Fatalf("中转专用端口 443 应 400 提示 10000–60000，实际 %d：%s", code, body)
	}
	// 端口 25000（跳跃段内）：400。
	code, body = authed1400(t, h, ck, "POST", "/api/v1/nodes/"+itoa1400(idB)+"/inbounds",
		`{"inbound_tag":"reality-relay4","protocol":"vless","transport":"reality","security":"reality","port":25000,"sni":"www.microsoft.com","relay_only":true}`)
	if code != 400 || !strings.Contains(body, "端口跳跃段") {
		t.Fatalf("中转专用端口 25000 落在跳跃段里应 400，实际 %d：%s", code, body)
	}
}

// TestRelayOnlyEdit1495 编辑接口：把已存在入站改勾为中转专用、端口
// 留空时自动分配；显式填段内端口保留；倍率只认提交值、不自动改。
func TestRelayOnlyEdit1495(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, ck, "node-edit", "203.0.113.13")
	ibID, _ := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.microsoft.com","multiplier":1}`)
	base := "/api/v1/nodes/" + itoa1400(id) + "/inbounds/" + itoa1400(ibID)
	// 只发 relay_only：端口 443 不在段内，自动分配；倍率仍是提交前的 1。
	code, body := authed1400(t, h, ck, "PUT", base, `{"relay_only":true}`)
	if code != 200 {
		t.Fatalf("改勾中转专用应 200，实际 %d：%s", code, body)
	}
	edited := respMap1400(t, body)["inbound"].(map[string]any)
	port, _ := edited["port"].(float64)
	if port < 10000 || port > 60000 || (port >= 21000 && port <= 30000) {
		t.Fatalf("改勾后端口留空应自动分配段内段外端口，实际 %v", port)
	}
	if edited["multiplier"] != float64(1) {
		t.Fatalf("编辑不自动改倍率，提交前是 1 仍应是 1，实际 %v", edited["multiplier"])
	}
	// 再建一个普通入站，显式填段内端口改勾：保留填的值。
	ibID2, _ := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-8443","protocol":"vless","transport":"reality","security":"reality","port":8443,"sni":"www.microsoft.com","multiplier":1}`)
	code, body = authed1400(t, h, ck, "PUT", "/api/v1/nodes/"+itoa1400(id)+"/inbounds/"+itoa1400(ibID2), `{"relay_only":true,"port":18005,"multiplier":2}`)
	if code != 200 {
		t.Fatalf("显式填端口改勾应 200，实际 %d：%s", code, body)
	}
	edited2 := respMap1400(t, body)["inbound"].(map[string]any)
	if edited2["port"] != float64(18005) || edited2["multiplier"] != float64(2) {
		t.Fatalf("显式填的端口 18005 与倍率 2 应保留，实际 port=%v mult=%v", edited2["port"], edited2["multiplier"])
	}
}

// TestRelayOnlyChangePort1495 换端口：中转专用入站换到段内、跳跃段外的端口。
func TestRelayOnlyChangePort1495(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id := seedRelayNode1495(t, s, h, ck)
	code, body := authed1400(t, h, ck, "POST", "/api/v1/nodes/"+itoa1400(id)+"/inbounds/3/change-port", `{}`)
	if code != 200 {
		t.Fatalf("中转专用入站换端口应 200，实际 %d：%s", code, body)
	}
	m := respMap1400(t, body)
	newPort, _ := m["new_port"].(float64)
	if newPort < 10000 || newPort > 60000 || (newPort >= 21000 && newPort <= 30000) || newPort == 18000 {
		t.Fatalf("换端口应在 10000–60000 且在跳跃段外、与旧端口不同，实际 %v", newPort)
	}
}

// TestRelayHopOverlap1495 HY2 专用入站与普通 hy2-443 共存：生效跳跃段
// 只有全局默认一段；专用入站端口不在段里，整表校验通过；专用入站
// 自填段与普通入站端口重叠时仍报冲突（生效段口径）。
func TestRelayHopOverlap1495(t *testing.T) {
	ordinary := hopInbound1476("reality-443", "vless", 443)
	hy2 := hopInbound1476("hy2-443", "hysteria2", 443)
	relayHY2 := relayInbound1495("hy2-relay", "hysteria2", 18001)
	if msg := validateInboundList([]NodeInbound{ordinary, hy2, relayHY2}, "21000-30000"); msg != "" {
		t.Fatalf("HY2 专用入站与普通 hy2-443 共存应通过，实际 %q", msg)
	}
	// 专用 HY2 自填段 22000-23000、普通 SS 端口 22500 在段里：冲突。
	relayHY2.HopPorts = "22000-23000"
	ss := hopInbound1476("ss-22500", "shadowsocks", 22500)
	if msg := validateInboundList([]NodeInbound{ordinary, hy2, relayHY2, ss}, "21000-30000"); msg == "" || !strings.Contains(msg, "端口跳跃段冲突") {
		t.Fatalf("专用 HY2 自填段里含 SS 端口应报端口跳跃段冲突，实际 %q", msg)
	}
}
