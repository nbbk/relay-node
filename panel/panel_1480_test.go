// 面板 1.4.80：IPv6 探活修两处——①面板先查自己能不能走 v6，没 v6 时
// 节点 v6 记“未检测（面板本机无 IPv6，无法探测）”，绝不标“不通”；
// ②v6 握手与 v4 探活保持一致，QUIC 入站（HY2／TUIC）不再拿 TCP 握手，
// 改走节点级可达性（首条 TCP＋TLS 入站）。
// 根因（2026-12-06 真机实报）：管理面板节点详情里测试机 IPv6 显示
// “不通（hy2-443：IPv6 握手不通）”，且所有节点都显示不通；但同样的
// 握手在美国01（有 v6）上一次就通——探活跑在面板自己身上，面板那台
// 机器（129.146.27.163）没有 IPv6 出口，所以永远握不通。
package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPanelIPv6Egress1480(t *testing.T) {
	origTargets := backendPanelIPv6EgressTargets
	defer func() { backendPanelIPv6EgressTargets = origTargets }()

	// 本机 ::1 上起一个 TCP 监听当“有 v6”的目标：能连上即判有 v6。
	ln, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Fatalf("起 ::1 监听失败：%v", err)
	}
	addr := ln.Addr().String() // 如 [::1]:xxxxx
	backendPanelIPv6EgressTargets = []string{addr}
	if !backendPanelIPv6Egress() {
		t.Fatalf("目标 %s 能连上时应判有 v6", addr)
	}
	// 监听关掉后再测：连不上即判没 v6。
	ln.Close()
	// 关掉后端口可能仍在 TIME_WAIT？Dial 一个已关的监听端口应直接
	// 拒绝；为稳妥等一小会儿再测（拒绝是立即的，不走超时）。
	time.Sleep(100 * time.Millisecond)
	if backendPanelIPv6Egress() {
		t.Fatalf("目标 %s 连不上时应判没 v6", addr)
	}
	// 两个目标一死一活：活的在后也应判有 v6（按顺序试，失败换下一个）。
	ln2, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Fatalf("起第二个 ::1 监听失败：%v", err)
	}
	defer ln2.Close()
	backendPanelIPv6EgressTargets = []string{addr, ln2.Addr().String()}
	if !backendPanelIPv6Egress() {
		t.Fatalf("第二个目标能连上时应判有 v6")
	}
}

func TestIPv6ProbeRoundPanelNoV61480(t *testing.T) {
	origEgress := backendPanelIPv6Egress
	origLookup := backendIPv6Lookup
	origDial := backendTLSDial
	defer func() {
		backendPanelIPv6Egress = origEgress
		backendIPv6Lookup = origLookup
		backendTLSDial = origDial
	}()

	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, cookie, "美国01", "203.0.113.1")
	// 节点补上报的 IPv6 与两条入站：hy2（证书域名）＋reality（TCP＋TLS）。
	s.nodes.mu.Lock()
	node := s.nodes.getNode(id)
	node.IPv6 = "2602:f7a3:0:900::a"
	node.Inbounds = []NodeInbound{
		{InboundTag: "hy2-443", Protocol: "hysteria2", Transport: "udp",
			Port: 443, Domain: "hy2.example.com", SNI: "hy2.example.com", Enabled: true},
		{InboundTag: "reality-443", Protocol: "vless", Transport: "reality",
			Port: 443, SNI: "reality.example.com", Enabled: true},
	}
	s.nodes.mu.Unlock()

	// 面板没 v6：一轮探活后节点 v6 应是 unchecked（带原因），不是 fail；
	// 且 DNS 不应被调到；握手只应调一次（v4 探活那次），v6 握手不应调。
	backendPanelIPv6Egress = func() bool { return false }
	backendIPv6Lookup = func(ctx context.Context, domain string) ([]net.IP, error) {
		t.Error("面板没 v6 时不应查 DNS")
		return nil, nil
	}
	dialCalls := 0
	v6Calls := 0
	backendTLSDial = func(addr, sni string) error {
		dialCalls++
		if addr == "[2602:f7a3:0:900::a]:443" {
			v6Calls++
		}
		return nil
	}
	s.probeBackendTLSRound()
	if dialCalls != 1 || v6Calls != 0 {
		t.Fatalf("面板没 v6 时握手只应调 1 次（v4 探活），且 v6 握手 0 次，实际共 %d 次、v6 %d 次", dialCalls, v6Calls)
	}
	r := s.backendTLS.get(fmt.Sprintf("%d", id))
	if r == nil || r.IPv6 == nil {
		t.Fatalf("面板没 v6 时也应存一份 v6 结果：%+v", r)
	}
	if r.IPv6.Status != "unchecked" || !strings.Contains(r.IPv6.Detail, "面板本机无 IPv6，无法探测") {
		t.Fatalf("面板没 v6 时 v6 应 unchecked 并说明：%+v", r.IPv6)
	}

	// 面板有 v6：同一轮应正常探，三项全过 → ok；握手走 reality，
	// v4 探活一次＋v6 握手一次，共 2 次。
	backendPanelIPv6Egress = func() bool { return true }
	backendIPv6Lookup = func(ctx context.Context, domain string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("2602:f7a3:0:900::a")}, nil
	}
	dialCalls = 0
	v6Calls = 0
	backendTLSDial = func(addr, sni string) error {
		dialCalls++
		// v4 探活用节点 IPv4 地址，v6 握手用节点 v6 地址；SNI 都是 reality 那条。
		if addr == "[2602:f7a3:0:900::a]:443" {
			v6Calls++
		} else if addr != "203.0.113.1:443" {
			t.Errorf("握手目标不对：addr=%q sni=%q", addr, sni)
		}
		if sni != "reality.example.com" {
			t.Errorf("握手 SNI 不对：addr=%q sni=%q", addr, sni)
		}
		return nil
	}
	s.probeBackendTLSRound()
	if dialCalls != 2 || v6Calls != 1 {
		t.Fatalf("面板有 v6 时握手应调 2 次（v4＋v6），其中 v6 1 次，实际共 %d 次、v6 %d 次", dialCalls, v6Calls)
	}
	r = s.backendTLS.get(fmt.Sprintf("%d", id))
	if r == nil || r.IPv6 == nil || r.IPv6.Status != "ok" {
		t.Fatalf("面板有 v6 且三项全过时 v6 应 ok：%+v", r)
	}
}

func TestIPv6Frontend1480(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	s := string(js)
	// unchecked 也带原因显示（如“未检测（面板本机无 IPv6，无法探测）”）。
	if !strings.Contains(s, `if (p.status === 'unchecked')`) {
		t.Fatalf("app.js 里应有 unchecked 分支")
	}
	if !strings.Contains(s, `'未检测' + (p.detail ?`) {
		t.Fatalf("app.js 里 unchecked 应带上 detail 显示")
	}
	if !strings.Contains(s, "面板本机无 IPv6") {
		t.Fatalf("app.js 注释里应提到面板本机无 IPv6 的情形")
	}
}

func TestVersion1480(t *testing.T) {
	// 版本四件套由 panel_1477_test.go 覆盖；这里只钉本版新增的
	// CHANGELOG 一节（置顶，在 v1.4.79 之上，提到面板本机无 IPv6／QUIC）。
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.80") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.80 一节")
	}
	if strings.Index(s, "### v1.4.80") > strings.Index(s, "### v1.4.79") {
		t.Fatal("CHANGELOG.md 里 v1.4.80 一节应在 v1.4.79 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.80"):]
	for _, want := range []string{"面板本机无 IPv6", "QUIC"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.80 一节应提到：%s", want)
		}
	}
}
