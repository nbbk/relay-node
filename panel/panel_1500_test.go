// ---------- v1.4.100：C 链接／上游孪生入站 ----------
//
// 背景（用户 2026-12-10 拍板）：上游直接改到原入站上，安卓上游入站
// 浏览没网（测延迟能出数字、浏览没网，自动和只用 IPv4 两档都试过不行，
// Windows 正常、直连 SS 正常）；用户亲测撤掉上游后入站立刻恢复，实锤
// 是上游这条路在安卓客户端上不通。底线：配了上游的入站任何情况不能漏
// 节点 IP，失败宁可不通、绝不回落直连。新设计：原节点不动，另出一条走
// 上游的链接——原 A 链接保持直连，再单独出一套 C 链接，指向一个只走
// SOCKS5 的孪生入站。客户端里就是两个节点，想用住宅 IP 选上游那条，
// 想稳用原来那条，互不影响。命名：A=直连、B=中转、C=走上游 SOCKS5 出口。
//
// 修法：入站有生效上游（custom，或 follow 且节点级配了上游）时，面板
// 建一个孪生入站（tag＝原 tag＋"-C"，如 reality-443-C）：协议、SNI、
// 证书与原入站一致（REALITY 密钥对共用同一套），端口单独分配
// （10000–60000，避开跳跃段与已占端口，不抢 443）；上游配到孪生上；
// 出口档位孪生自己带，默认 auto；倍率与原入站一致。原入站的上游撤掉、
// 回直连（A 链接一点不动）。孪生只出 C 链接，不出 A／v6／B；原入站只出
// A／v6，不出 C。孪生的增删跟上游走：设上游就建、撤上游就删，不留孤儿。
// LinkMode 为仅中转（relay）时不出 C 链接。指派／勾选了原入站就自动带
// 上它的孪生。agent 不用动（0.1.19 原样渲染：孪生只是配置里多一条带
// 上游的入站）。已知缺口：follow 模式下节点级上游撤掉后孪生被删、重配
// 上游不会自动重建，须在原入站上重设一次上游。
//
// 覆盖：
//   - 静态（版本／CHANGELOG／教程）；
//   - syncUpstreamTwins 直调：建孪生／清原入站、孤儿清理、没上游的孪生
//     删除、follow 随节点上游、XHTTP 不能当孪生、端口分配；
//   - 入站增改删接口：建带上游的入站出孪生、原入站回直连；改回直连删
//     孪生（deleted_twin）；删原入站连孪生一起删；换端口走孪生分配器；
//   - 节点级上游接口：配上游后 follow 入站出孪生、撤上游后孪生消失；
//   - 订阅：A＋C 两条链接名字分清、C 链接带档位参数、指派收窄自动带
//     孪生、LinkMode 仅中转不出 C、单条链接接口孪生出 C 链接；
//   - 启动迁移：老数据（原入站带上游）启动后挪到孪生；
//   - 前端静态：卡片“上游孪生”用途行、h204 说明、编辑弹窗孪生提示。
// 用法：go test -run Test.*1500 .

package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestVersion1500 版本号与 VERSION 文件都是 1.4.103。
func TestVersion1500(t *testing.T) {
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

// TestChangelog1500 CHANGELOG 有 v1.4.103 一节（置顶，在 v1.4.102 之上），
// 写明 1.4.103 的内容（弹窗选、新建、radio）；
// v1.4.102 一节仍在下面，仍提七套主题、布局、液态玻璃（历史不动）；v1.4.101 一节仍在下面，仍提 液态玻璃、置顶栏、弹簧（历史不动）。
func TestChangelog1500(t *testing.T) {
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
	sec99 := s[strings.Index(s, "### v1.4.99"):]
	if i := strings.Index(sec99[10:], "\n### v"); i >= 0 {
		sec99 = sec99[:10+i]
	}
	for _, want := range []string{"出口 IP 版本", "上游能力探测", "egress_ip_version"} {
		if !strings.Contains(sec99, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.99 一节应仍提到：%s", want)
		}
	}
}

// TestTutorialVersion1500 仓库教程的版本现状句是 1.4.103，并提到 C 链接
// 与上游孪生（TUTORIAL.md §7）。
func TestTutorialVersion1500(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.103")
	}
	for _, want := range []string{"C 链接", "上游孪生", "孪生入站"} {
		if !strings.Contains(string(tut), want) {
			t.Fatalf("TUTORIAL.md 应提到：%s", want)
		}
	}
}

// ---------- syncUpstreamTwins 直调 ----------

// twinNode1500 同步测试用的节点：一条 VLESS+REALITY 原入站（带 custom
// 上游）与一条 HY2 原入站（直连），都不带孪生。
func twinNode1500() BackendNode {
	node := BackendNode{ID: 1, Name: "twin-node", Address: "203.0.113.1"}
	node.Inbounds = []NodeInbound{
		{InboundID: 1, InboundTag: "reality-443", Protocol: "vless", Transport: "reality",
			Security: "reality", Port: 443, SNI: "www.example.com",
			RealityPublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", RealityShortID: "abcdef01",
			RealityFingerprint: "chrome", Flow: "xtls-rprx-vision", Enabled: true,
			UpstreamMode: "custom", UpstreamHost: "203.0.113.10", UpstreamPort: 1080,
			UpstreamUsername: "u1", UpstreamPassword: "p1", EgressIPVersion: "v4"},
		{InboundID: 2, InboundTag: "hy2-443", Protocol: "hysteria2", Transport: "quic",
			Security: "tls", Port: 443, SNI: "hy2.example.com", Enabled: true,
			UpstreamMode: "direct"},
	}
	return node
}

func nextID1500() func() int64 {
	var n int64 = 100
	return func() int64 { n++; return n }
}

// TestTwinSyncCreate1500：原入站带 custom 上游 → 建孪生、原入站回直连。
func TestTwinSyncCreate1500(t *testing.T) {
	node := twinNode1500()
	changed, err := syncUpstreamTwins(&node, "21000-30000", nextID1500())
	if err != nil {
		t.Fatalf("同步不应失败：%v", err)
	}
	if !changed {
		t.Fatal("建孪生时 changed 应为 true")
	}
	if len(node.Inbounds) != 3 {
		t.Fatalf("同步后应有 3 条入站（原 reality＋孪生＋hy2），实际 %d", len(node.Inbounds))
	}
	orig := node.Inbounds[0]
	if orig.InboundTag != "reality-443" || orig.UpstreamMode != "direct" {
		t.Fatalf("原入站应回到直连，实际 mode=%q", orig.UpstreamMode)
	}
	if orig.UpstreamHost != "" || orig.UpstreamPort != 0 {
		t.Fatalf("原入站的自定义上游字段应清掉，实际 host=%q port=%d", orig.UpstreamHost, orig.UpstreamPort)
	}
	// 新孪生追加在末尾（index 2），按 tag 找。
	var twin NodeInbound
	for _, in := range node.Inbounds {
		if in.InboundTag == "reality-443-C" {
			twin = in
		}
	}
	if twin.InboundTag != "reality-443-C" {
		t.Fatalf("应有孪生 reality-443-C，实际 %v", node.Inbounds)
	}
	if twin.UpstreamTwinOf != "reality-443" {
		t.Fatalf("孪生 UpstreamTwinOf 应为 reality-443，实际 %q", twin.UpstreamTwinOf)
	}
	if twin.UpstreamMode != "custom" || twin.UpstreamHost != "203.0.113.10" ||
		twin.UpstreamPort != 1080 || twin.UpstreamUsername != "u1" || twin.UpstreamPassword != "p1" {
		t.Fatalf("孪生应接管原入站的 custom 上游，实际 %+v", twin)
	}
	if twin.EgressIPVersion != "v4" {
		t.Fatalf("孪生出口档位应跟着原入站（v4），实际 %q", twin.EgressIPVersion)
	}
	if twin.Port < 10000 || twin.Port > 60000 {
		t.Fatalf("孪生端口应在 10000–60000 之间，实际 %d", twin.Port)
	}
	if twin.Port >= 21000 && twin.Port <= 30000 {
		t.Fatalf("孪生端口不应落在跳跃段 21000–30000 里，实际 %d", twin.Port)
	}
	if twin.Port == 443 {
		t.Fatal("孪生端口不应抢 443")
	}
	if twin.Protocol != "vless" || twin.Transport != "reality" || twin.SNI != "www.example.com" ||
		twin.RealityPublicKey != orig.RealityPublicKey || twin.RealityShortID != orig.RealityShortID {
		t.Fatalf("孪生协议／SNI／REALITY 密钥应与原入站一致，实际 %+v", twin)
	}
	if twin.Flow != "xtls-rprx-vision" {
		t.Fatalf("孪生 Flow 应与原入站一致（vision），实际 %q", twin.Flow)
	}
	if !twin.Enabled {
		t.Fatal("孪生应为启用状态")
	}
	// hy2 直连入站不动，不出孪生。
	foundHy2 := false
	for _, in := range node.Inbounds {
		if in.InboundTag == "hy2-443" {
			foundHy2 = true
			if in.UpstreamMode != "direct" {
				t.Fatalf("直连入站不应动，实际 %+v", in)
			}
		}
	}
	if !foundHy2 {
		t.Fatalf("hy2-443 应还在，实际 %v", node.Inbounds)
	}
	// 再跑一次同步应是 no-op（幂等）。
	changed, err = syncUpstreamTwins(&node, "21000-30000", nextID1500())
	if err != nil || changed {
		t.Fatalf("第二次同步应是 no-op，changed=%v err=%v", changed, err)
	}
	if len(node.Inbounds) != 3 {
		t.Fatalf("第二次同步后仍应是 3 条入站，实际 %d", len(node.Inbounds))
	}
}

// TestTwinSyncOrphan1500：孤儿孪生（没了原入站）与没上游的孪生都被删掉。
func TestTwinSyncOrphan1500(t *testing.T) {
	// 孤儿：孪生指着不存在的原入站。
	node := BackendNode{ID: 1, Name: "orphan-node", Address: "203.0.113.1"}
	node.Inbounds = []NodeInbound{
		{InboundID: 1, InboundTag: "reality-443-C", Protocol: "vless", Transport: "reality",
			Security: "reality", Port: 18000, SNI: "www.example.com", Enabled: true,
			UpstreamMode: "custom", UpstreamHost: "203.0.113.10", UpstreamPort: 1080,
			UpstreamTwinOf: "reality-443"},
	}
	changed, err := syncUpstreamTwins(&node, "21000-30000", nextID1500())
	if err != nil {
		t.Fatalf("同步不应失败：%v", err)
	}
	if !changed || len(node.Inbounds) != 0 {
		t.Fatalf("孤儿孪生应被删掉，changed=%v 剩余 %d 条", changed, len(node.Inbounds))
	}
	// 孪生自己没上游了（被改成直连）→ 删掉。注意：原入站经第一次
	// 同步后已是直连，孪生去留认孪生自己身上的生效上游，不认原入站。
	node = twinNode1500()
	changed, _ = syncUpstreamTwins(&node, "21000-30000", nextID1500())
	if len(node.Inbounds) != 3 {
		t.Fatalf("前置：同步后应有 3 条入站，实际 %d", len(node.Inbounds))
	}
	for i := range node.Inbounds {
		if node.Inbounds[i].InboundTag == "reality-443-C" {
			node.Inbounds[i].UpstreamMode = "direct"
			node.Inbounds[i].UpstreamHost = ""
			node.Inbounds[i].UpstreamPort = 0
		}
	}
	changed, err = syncUpstreamTwins(&node, "21000-30000", nextID1500())
	if err != nil {
		t.Fatalf("同步不应失败：%v", err)
	}
	if !changed || len(node.Inbounds) != 2 {
		t.Fatalf("孪生自己没上游时应被删，changed=%v 剩余 %d 条", changed, len(node.Inbounds))
	}
	if node.Inbounds[0].InboundTag != "reality-443" || node.Inbounds[1].InboundTag != "hy2-443" {
		t.Fatalf("删掉孪生后只剩两条原入站，实际 %v", node.Inbounds)
	}
	// 反向：原入站有上游、孪生被改成直连 → 第一遍按原入站恢复孪生
	// （镜像），孪生留下来、上游回到 custom。
	node = twinNode1500()
	// 先让孪生存在，再把孪生改成直连、原入站恢复上游（模拟用户
	// 在原入站上重设上游的同时孪生还是直连态）。
	changed, _ = syncUpstreamTwins(&node, "21000-30000", nextID1500())
	for i := range node.Inbounds {
		if node.Inbounds[i].InboundTag == "reality-443-C" {
			node.Inbounds[i].UpstreamMode = "direct"
			node.Inbounds[i].UpstreamHost = ""
			node.Inbounds[i].UpstreamPort = 0
		}
		if node.Inbounds[i].InboundTag == "reality-443" {
			node.Inbounds[i].UpstreamMode = "custom"
			node.Inbounds[i].UpstreamHost = "203.0.113.10"
			node.Inbounds[i].UpstreamPort = 1080
		}
	}
	changed, err = syncUpstreamTwins(&node, "21000-30000", nextID1500())
	if err != nil || len(node.Inbounds) != 3 {
		t.Fatalf("原入站有上游时孪生应被恢复、共 3 条，changed=%v err=%v 入站数=%d", changed, err, len(node.Inbounds))
	}
	for _, in := range node.Inbounds {
		if in.InboundTag == "reality-443-C" && in.UpstreamMode != "custom" {
			t.Fatalf("恢复后的孪生上游应为 custom，实际 %+v", in)
		}
	}
}

// TestTwinSyncFollow1500：follow 模式随节点级上游走——节点配了上游就建
// 孪生（follow），节点上游撤掉孪生跟着删。
func TestTwinSyncFollow1500(t *testing.T) {
	node := BackendNode{ID: 1, Name: "follow-node", Address: "203.0.113.1",
		UpstreamHost: "203.0.113.10", UpstreamPort: 1080}
	node.Inbounds = []NodeInbound{
		{InboundID: 1, InboundTag: "reality-443", Protocol: "vless", Transport: "reality",
			Security: "reality", Port: 443, SNI: "www.example.com",
			RealityPublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", RealityShortID: "abcdef01",
			Enabled: true, UpstreamMode: "follow"},
	}
	changed, err := syncUpstreamTwins(&node, "21000-30000", nextID1500())
	if err != nil || !changed || len(node.Inbounds) != 2 {
		t.Fatalf("节点配了上游时 follow 入站应建孪生，changed=%v err=%v 入站数=%d", changed, err, len(node.Inbounds))
	}
	twin := node.Inbounds[1]
	if twin.InboundTag != "reality-443-C" || twin.UpstreamMode != "follow" {
		t.Fatalf("follow 孪生应记 follow，实际 %+v", twin)
	}
	if node.Inbounds[0].UpstreamMode != "direct" {
		t.Fatalf("原入站应回到直连，实际 %q", node.Inbounds[0].UpstreamMode)
	}
	// 节点上游撤掉 → 孪生跟着删（原入站是 direct，第一遍跳过；第二遍
	// 孪生 follow 但节点没上游了，effectiveUpstream 为 false，删掉）。
	node.UpstreamHost = ""
	node.UpstreamPort = 0
	changed, err = syncUpstreamTwins(&node, "21000-30000", nextID1500())
	if err != nil || !changed || len(node.Inbounds) != 1 {
		t.Fatalf("节点上游撤掉后孪生应被删，changed=%v err=%v 入站数=%d", changed, err, len(node.Inbounds))
	}
}

// TestTwinSyncXHTTP1500：XHTTP 入站不能当孪生（validateInbound 拦）。
func TestTwinSyncXHTTP1500(t *testing.T) {
	xhttp := NodeInbound{InboundTag: "xhttp-443-C", Protocol: "vless", Transport: "xhttp",
		Security: "reality", Port: 18000, SNI: "www.example.com", Enabled: true,
		UpstreamMode: "custom", UpstreamHost: "203.0.113.10", UpstreamPort: 1080,
		UpstreamTwinOf: "xhttp-443"}
	if msg := validateInbound(xhttp); !strings.Contains(msg, "XHTTP") {
		t.Fatalf("XHTTP 孪生应被校验拦住，实际 %q", msg)
	}
	// 孪生端口越界也拦。
	bad := NodeInbound{InboundTag: "reality-443-C", Protocol: "vless", Transport: "reality",
		Security: "reality", Port: 443, SNI: "www.example.com", Enabled: true,
		UpstreamMode: "custom", UpstreamHost: "203.0.113.10", UpstreamPort: 1080,
		UpstreamTwinOf: "reality-443"}
	if msg := validateInbound(bad); !strings.Contains(msg, "10000") {
		t.Fatalf("孪生端口 443 应被校验拦住，实际 %q", msg)
	}
	// 孪生 tag 不对也拦（validateInboundList）。
	node := BackendNode{ID: 1, Name: "bad-twin", Address: "203.0.113.1"}
	node.Inbounds = []NodeInbound{
		{InboundID: 1, InboundTag: "reality-443", Protocol: "vless", Transport: "reality",
			Security: "reality", Port: 443, SNI: "www.example.com", Enabled: true,
			UpstreamMode: "direct"},
		{InboundID: 2, InboundTag: "reality-443-X", Protocol: "vless", Transport: "reality",
			Security: "reality", Port: 18000, SNI: "www.example.com", Enabled: true,
			UpstreamMode: "custom", UpstreamHost: "203.0.113.10", UpstreamPort: 1080,
			UpstreamTwinOf: "reality-443"},
	}
	if msg := validateInboundList(node.Inbounds, "21000-30000"); !strings.Contains(msg, "-C") {
		t.Fatalf("孪生 tag 不是原 tag＋-C 应被校验拦住，实际 %q", msg)
	}
}

// TestTwinPortAlloc1500：两个上游入站的孪生端口互不冲突，且都不在跳跃段里。
func TestTwinPortAlloc1500(t *testing.T) {
	node := BackendNode{ID: 1, Name: "ports-node", Address: "203.0.113.1"}
	node.Inbounds = []NodeInbound{
		{InboundID: 1, InboundTag: "reality-443", Protocol: "vless", Transport: "reality",
			Security: "reality", Port: 443, SNI: "www.example.com", Enabled: true,
			UpstreamMode: "custom", UpstreamHost: "203.0.113.10", UpstreamPort: 1080},
		{InboundID: 2, InboundTag: "hy2-443", Protocol: "hysteria2", Transport: "quic",
			Security: "tls", Port: 443, SNI: "hy2.example.com", Enabled: true,
			UpstreamMode: "custom", UpstreamHost: "203.0.113.10", UpstreamPort: 1080},
	}
	changed, err := syncUpstreamTwins(&node, "21000-30000", nextID1500())
	if err != nil || !changed || len(node.Inbounds) != 4 {
		t.Fatalf("两条上游入站应各建一个孪生，changed=%v err=%v 入站数=%d", changed, err, len(node.Inbounds))
	}
	ports := map[int]string{}
	for _, in := range node.Inbounds {
		if in.UpstreamTwinOf == "" {
			continue
		}
		if in.Port < 10000 || in.Port > 60000 {
			t.Fatalf("孪生 %s 端口应在 10000–60000，实际 %d", in.InboundTag, in.Port)
		}
		if in.Port >= 21000 && in.Port <= 30000 {
			t.Fatalf("孪生 %s 端口不应落在跳跃段里，实际 %d", in.InboundTag, in.Port)
		}
		if prev, ok := ports[in.Port]; ok {
			t.Fatalf("孪生端口冲突：%s 与 %s 都是 %d", prev, in.InboundTag, in.Port)
		}
		ports[in.Port] = in.InboundTag
	}
	if len(ports) != 2 {
		t.Fatalf("应有两个不同端口的孪生，实际 %v", ports)
	}
}

// ---------- 入站增改删接口 ----------

// seedTwinNode1500 建一个带订阅用户的节点（UUID 已配），返回节点 id。
func seedTwinNode1500(t *testing.T, s *Server, h http.Handler, ck string) int64 {
	t.Helper()
	id, _ := createNode1400(t, h, ck, "twin-node", "203.0.113.1")
	// UserIDs=nil＝所有用户都能访问该节点（与 seedRelayNode1495 同款）。
	s.nodes.mu.Lock()
	s.nodes.getNode(id).UserIDs = nil
	s.nodes.mu.Unlock()
	s.cfg.SubUsers = append(s.cfg.SubUsers, SubUser{
		ID: "su-1500", Name: "孪生用户",
		NodeUUIDs: map[string]string{"203.0.113.1": "11111111-2222-3333-4444-555555555555"},
	})
	return id
}

// TestTwinCreateAPI1500：新建带 custom 上游的入站 → 孪生建出来、原入站回直连。
func TestTwinCreateAPI1500(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id := seedTwinNode1500(t, s, h, ck)
	_, created := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.example.com","upstream_mode":"custom","upstream_host":"203.0.113.10","upstream_port":1080,"upstream_username":"u1","upstream_password":"p1","egress_ip_version":"v4"}`)
	// 回包是同步后的原入站：已回直连。
	if created["upstream_mode"] != "direct" {
		t.Fatalf("新建带上游的入站回包里原入站应为 direct，实际 %v", created)
	}
	if created["upstream_host"] != nil && created["upstream_host"] != "" {
		t.Fatalf("回包里原入站的自定义上游地址应清掉，实际 %v", created)
	}
	list := listInbounds1401(t, h, ck, id)
	if len(list) != 2 {
		t.Fatalf("列表应有 2 条入站（原＋孪生），实际 %d：%v", len(list), list)
	}
	twin := inboundByTag1401(list, "reality-443-C")
	if twin == nil {
		t.Fatalf("列表应有孪生 reality-443-C：%v", list)
	}
	if twin["upstream_twin_of"] != "reality-443" {
		t.Fatalf("孪生 upstream_twin_of 应为 reality-443，实际 %v", twin["upstream_twin_of"])
	}
	if twin["upstream_mode"] != "custom" || twin["upstream_host"] != "203.0.113.10" ||
		twin["upstream_port"] != float64(1080) {
		t.Fatalf("孪生应接管 custom 上游，实际 %v", twin)
	}
	if twin["egress_ip_version"] != "v4" {
		t.Fatalf("孪生出口档位应为 v4，实际 %v", twin["egress_ip_version"])
	}
	port, _ := twin["port"].(float64)
	if port < 10000 || port > 60000 || (port >= 21000 && port <= 30000) || port == 443 {
		t.Fatalf("孪生端口应在 10000–60000、避开跳跃段、不抢 443，实际 %v", port)
	}
	if twin["linkable"] != true {
		t.Fatalf("孪生 linkable 应为 true（协议／SNI 与原入站一致），实际 %v", twin["linkable"])
	}
	orig := inboundByTag1401(list, "reality-443")
	if orig == nil || orig["upstream_mode"] != "direct" {
		t.Fatalf("列表里原入站应为 direct，实际 %v", orig)
	}
}

// TestTwinUpdateAPI1500：改原入站其它字段孪生不受影响（原入站本来
// 就是直连，改它不删孪生）；孪生自己改成直连 → 孪生删掉
// （deleted_twin）；原入站重设上游 → 孪生重建。
func TestTwinUpdateAPI1500(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id := seedTwinNode1500(t, s, h, ck)
	origID, _ := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.example.com","upstream_mode":"custom","upstream_host":"203.0.113.10","upstream_port":1080}`)
	if len(listInbounds1401(t, h, ck, id)) != 2 {
		t.Fatal("前置：新建带上游的入站后应有 2 条入站")
	}
	base := "/api/v1/nodes/" + itoa1400(id) + "/inbounds/"
	// 改原入站的 SNI（上游仍是 direct）→ 孪生不受影响（原入站本来
	// 就是直连，改它不删孪生；撤上游的正确做法是改孪生本身）。
	code, body := authed1400(t, h, ck, "PUT", base+itoa1400(origID), `{"sni":"www.example.org"}`)
	if code != 200 {
		t.Fatalf("改原入站 SNI 应 200，实际 %d：%s", code, body)
	}
	list := listInbounds1401(t, h, ck, id)
	if len(list) != 2 || inboundByTag1401(list, "reality-443-C") == nil {
		t.Fatalf("改原入站 SNI 后孪生应还在，实际 %v", list)
	}
	// 孪生的 SNI 跟着原入站同步过来。
	if twin := inboundByTag1401(list, "reality-443-C"); twin["sni"] != "www.example.org" {
		t.Fatalf("孪生 SNI 应跟着原入站同步，实际 %v", twin["sni"])
	}
	// 孪生自己改成直连 → 孪生删掉，回包 deleted_twin=true。
	twin := inboundByTag1401(list, "reality-443-C")
	twinID, _ := twin["inbound_id"].(float64)
	code, body = authed1400(t, h, ck, "PUT", base+itoa1400(int64(twinID)), `{"upstream_mode":"direct"}`)
	if code != 200 {
		t.Fatalf("孪生改直连应 200，实际 %d：%s", code, body)
	}
	if m := respMap1400(t, body); m["deleted_twin"] != true {
		t.Fatalf("孪生改直连后回包应带 deleted_twin=true，实际 %s", body)
	}
	if len(listInbounds1401(t, h, ck, id)) != 1 {
		t.Fatalf("孪生改直连后只剩原入站 1 条")
	}
	// 原入站重设上游 → 孪生重建。
	code, body = authed1400(t, h, ck, "PUT", base+itoa1400(origID),
		`{"upstream_mode":"custom","upstream_host":"203.0.113.10","upstream_port":1080}`)
	if code != 200 {
		t.Fatalf("原入站重设上游应 200，实际 %d：%s", code, body)
	}
	list = listInbounds1401(t, h, ck, id)
	if len(list) != 2 || inboundByTag1401(list, "reality-443-C") == nil {
		t.Fatalf("重设上游后孪生应重建，实际 %v", list)
	}
}

// TestTwinPasswordKeep1500：编辑原入站时孪生的上游凭证不丢（回归）。
// 原入站的上游字段已被清掉，编辑它改端口（同地址、密码留空）时，
// applyInboundRequest 会把空密码当成“换地址清凭证”；同步到孪生
// 时 setTwinUpstream 须按孪生自己的地址判断——同地址留空＝保留旧
// 密码，换地址留空＝清掉。否则改一次端口，孪生的上游密码就丢了。
func TestTwinPasswordKeep1500(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id := seedTwinNode1500(t, s, h, ck)
	origID, _ := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.example.com","upstream_mode":"custom","upstream_host":"203.0.113.10","upstream_port":1080,"upstream_username":"u1","upstream_password":"p1"}`)
	base := "/api/v1/nodes/" + itoa1400(id) + "/inbounds/"
	twinOf := func() map[string]any {
		t.Helper()
		return inboundByTag1401(listInbounds1401(t, h, ck, id), "reality-443-C")
	}
	if tw := twinOf(); tw["upstream_has_password"] != true || tw["upstream_username"] != "u1" {
		t.Fatalf("新建后孪生应带账号密码，实际 %v", tw)
	}
	// 同地址改端口、密码留空：孪生密码保留、端口改成 1081。
	code, body := authed1400(t, h, ck, "PUT", base+itoa1400(origID), `{"upstream_mode":"custom","upstream_host":"203.0.113.10","upstream_port":1081}`)
	if code != 200 {
		t.Fatalf("同地址改端口应 200，实际 %d：%s", code, body)
	}
	if tw := twinOf(); tw["upstream_has_password"] != true || tw["upstream_username"] != "u1" || tw["upstream_port"] != float64(1081) {
		t.Fatalf("同地址留空时孪生凭证应保留、端口应改成 1081，实际 %v", tw)
	}
	// 换地址、密码留空：孪生凭证清掉（has_password 缺 key 即 false）。
	code, body = authed1400(t, h, ck, "PUT", base+itoa1400(origID), `{"upstream_mode":"custom","upstream_host":"203.0.113.20","upstream_port":1080}`)
	if code != 200 {
		t.Fatalf("换地址应 200，实际 %d：%s", code, body)
	}
	tw := twinOf()
	hasPw, _ := tw["upstream_has_password"].(bool)
	user, _ := tw["upstream_username"].(string)
	if hasPw || user != "" {
		t.Fatalf("换地址留空时孪生凭证应清掉，实际 %v", tw)
	}
	// 同地址再填新密码：新密码写进去。
	code, body = authed1400(t, h, ck, "PUT", base+itoa1400(origID), `{"upstream_mode":"custom","upstream_host":"203.0.113.20","upstream_port":1080,"upstream_username":"u2","upstream_password":"p2"}`)
	if code != 200 {
		t.Fatalf("同地址填新密码应 200，实际 %d：%s", code, body)
	}
	if tw := twinOf(); tw["upstream_has_password"] != true || tw["upstream_username"] != "u2" {
		t.Fatalf("同地址填新密码后孪生应带新凭证，实际 %v", tw)
	}
}

// TestTwinDeleteAPI1500：删原入站 → 孪生一起删；删孪生本身 → 只删它自己。
func TestTwinDeleteAPI1500(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id := seedTwinNode1500(t, s, h, ck)
	origID, _ := createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.example.com","upstream_mode":"custom","upstream_host":"203.0.113.10","upstream_port":1080}`)
	list := listInbounds1401(t, h, ck, id)
	twin := inboundByTag1401(list, "reality-443-C")
	twinID, _ := twin["inbound_id"].(float64)
	// 删孪生本身：只删它自己。
	code, _ := authed1400(t, h, ck, "DELETE", "/api/v1/nodes/"+itoa1400(id)+"/inbounds/"+itoa1400(int64(twinID)), "")
	if code != 200 {
		t.Fatalf("删孪生应 200，实际 %d", code)
	}
	list = listInbounds1401(t, h, ck, id)
	if len(list) != 1 || inboundByTag1401(list, "reality-443") == nil {
		t.Fatalf("删孪生后只剩原入站，实际 %v", list)
	}
	// 注意：删孪生后原入站仍是 direct（没上游），不会自动重建孪生。
	// 重设上游 → 孪生重建；再删原入站 → 孪生一起删。
	code, _ = authed1400(t, h, ck, "PUT", "/api/v1/nodes/"+itoa1400(id)+"/inbounds/"+itoa1400(origID),
		`{"upstream_mode":"custom","upstream_host":"203.0.113.10","upstream_port":1080}`)
	if code != 200 {
		t.Fatalf("重设上游应 200，实际 %d", code)
	}
	if len(listInbounds1401(t, h, ck, id)) != 2 {
		t.Fatal("重设上游后应重建孪生、共 2 条")
	}
	code, _ = authed1400(t, h, ck, "DELETE", "/api/v1/nodes/"+itoa1400(id)+"/inbounds/"+itoa1400(origID), "")
	if code != 200 {
		t.Fatalf("删原入站应 200，实际 %d", code)
	}
	if len(listInbounds1401(t, h, ck, id)) != 0 {
		t.Fatalf("删原入站后孪生应一起删、列表为空")
	}
}

// TestTwinNodeUpstreamAPI1500：节点级上游接口——配上游后 follow 入站出
// 孪生、撤上游后孪生消失。
func TestTwinNodeUpstreamAPI1500(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id := seedTwinNode1500(t, s, h, ck)
	_, _ = createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.example.com","upstream_mode":"follow"}`)
	if len(listInbounds1401(t, h, ck, id)) != 1 {
		t.Fatal("前置：节点没配上游时 follow 入站不应有孪生")
	}
	// 配节点上游 → follow 入站出孪生。
	code, body := authed1400(t, h, ck, "PUT", "/api/v1/nodes/"+itoa1400(id)+"/upstream",
		`{"upstream_host":"203.0.113.10","upstream_port":1080}`)
	if code != 200 {
		t.Fatalf("配节点上游应 200，实际 %d：%s", code, body)
	}
	list := listInbounds1401(t, h, ck, id)
	twin := inboundByTag1401(list, "reality-443-C")
	if twin == nil || twin["upstream_mode"] != "follow" {
		t.Fatalf("配节点上游后 follow 入站应出孪生（follow），实际 %v", list)
	}
	// 撤节点上游 → 孪生消失。
	code, body = authed1400(t, h, ck, "PUT", "/api/v1/nodes/"+itoa1400(id)+"/upstream",
		`{"upstream_host":"","upstream_port":0}`)
	if code != 200 {
		t.Fatalf("撤节点上游应 200，实际 %d：%s", code, body)
	}
	if len(listInbounds1401(t, h, ck, id)) != 1 {
		t.Fatalf("撤节点上游后孪生应消失，只剩原入站")
	}
}

// ---------- 订阅与单条链接 ----------

const twinUUID1500 = "11111111-2222-3333-4444-555555555555"

// twinSubNode1500 订阅测试用的节点：原入站（直连）＋孪生（custom 上游，v4 档）。
func twinSubNode1500() BackendNode {
	node := BackendNode{ID: 1, Name: "twin-node", Address: "203.0.113.1"}
	node.Inbounds = []NodeInbound{
		{InboundID: 1, InboundTag: "reality-443", Protocol: "vless", Transport: "reality",
			Security: "reality", Port: 443, SNI: "www.example.com",
			RealityPublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", RealityShortID: "abcdef01",
			RealityFingerprint: "chrome", Flow: "xtls-rprx-vision", Enabled: true,
			UpstreamMode: "direct"},
		{InboundID: 2, InboundTag: "reality-443-C", Protocol: "vless", Transport: "reality",
			Security: "reality", Port: 18000, SNI: "www.example.com",
			RealityPublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", RealityShortID: "abcdef01",
			RealityFingerprint: "chrome", Flow: "xtls-rprx-vision", Enabled: true,
			UpstreamMode: "custom", UpstreamHost: "203.0.113.10", UpstreamPort: 1080,
			UpstreamUsername: "u1", UpstreamPassword: "p1", EgressIPVersion: "v4",
			UpstreamTwinOf: "reality-443"},
	}
	return node
}

// TestTwinSubLinks1500：订阅里 A＋C 两条链接，名字分清；C 链接走孪生端口、
// 带档位参数；LinkMode 仅中转时不出 C；指派收窄自动带孪生。
func TestTwinSubLinks1500(t *testing.T) {
	s := newTestServer1400(t)
	node := twinSubNode1500()
	links := s.backendNodeLinks(node, twinUUID1500, nil, "", nil)
	byName := linksByName1476(links)
	a, ok := byName["twin-node-reality-443-A"]
	if !ok {
		t.Fatalf("订阅应有原入站 A 链接 twin-node-reality-443-A，实际 %v", links)
	}
	if !strings.Contains(a.Link, "203.0.113.1:443") {
		t.Fatalf("A 链接 host 应是节点地址:443，实际 %s", a.Link)
	}
	c, ok := byName["twin-node-reality-443-C"]
	if !ok {
		t.Fatalf("订阅应有孪生 C 链接 twin-node-reality-443-C，实际 %v", links)
	}
	if !strings.Contains(c.Link, "203.0.113.1:18000") {
		t.Fatalf("C 链接 host 应是节点地址:孪生端口 18000，实际 %s", c.Link)
	}
	if !strings.Contains(c.Link, "egress_ip_version=v4") {
		t.Fatalf("v4 档的 C 链接应带 egress_ip_version=v4，实际 %s", c.Link)
	}
	if strings.Contains(c.Link, "-C-A") || strings.Contains(c.Name, "-C-A") {
		t.Fatalf("C 链接名字不应带 -C-A，实际 name=%q link=%s", c.Name, c.Link)
	}
	// 孪生不出 A 链接、不出 B 链接（没路由时本来就没有 B；这里只核 A）。
	if _, ok := byName["twin-node-reality-443-C-A"]; ok {
		t.Fatal("孪生不应出 -C-A 这种名字")
	}
	// LinkMode 仅中转（relay）：A 与 C 都不出。
	links = s.backendNodeLinks(node, twinUUID1500, nil, "relay", nil)
	for _, l := range links {
		if strings.Contains(l.Name, "-C") || strings.HasSuffix(l.Name, "-A") {
			t.Fatalf("LinkMode 仅中转时不应出 A／C 链接，实际 %q", l.Name)
		}
	}
	// 指派收窄：只选原入站 → 孪生自动带上，C 链接照样出。
	links = s.backendNodeLinks(node, twinUUID1500, []string{"reality-443"}, "", nil)
	byName = linksByName1476(links)
	if _, ok := byName["twin-node-reality-443-C"]; !ok {
		t.Fatalf("指派只选原入站时 C 链接应自动带上，实际 %v", links)
	}
	if _, ok := byName["twin-node-reality-443-A"]; !ok {
		t.Fatalf("指派只选原入站时 A 链接应在，实际 %v", links)
	}
	// 指派只选别的入站 → C 链接不出。
	links = s.backendNodeLinks(node, twinUUID1500, []string{"hy2-443"}, "", nil)
	for _, l := range links {
		if strings.Contains(l.Name, "reality-443") {
			t.Fatalf("指派没选 reality-443 时不应出它的 A／C 链接，实际 %q", l.Name)
		}
	}
	// 订阅级仅 A（direct）：A 与 C 都出（C 也是直连节点地址），B 不出。
	links = s.backendNodeLinks(node, twinUUID1500, nil, "direct", nil)
	byName = linksByName1476(links)
	if _, ok := byName["twin-node-reality-443-A"]; !ok {
		t.Fatalf("订阅级仅 A 时 A 链接应在，实际 %v", links)
	}
	if _, ok := byName["twin-node-reality-443-C"]; !ok {
		t.Fatalf("订阅级仅 A 时 C 链接也应出（C 也是直连节点地址），实际 %v", links)
	}
	for _, l := range links {
		if strings.HasSuffix(l.Name, "-B") {
			t.Fatalf("订阅级仅 A 时 B 链接不应出，实际 %q", l.Name)
		}
	}
}

// TestTwinSubEgress1500：订阅渲染（v1.4.100 补缺口）——sing-box JSON
// 出站与 Clash proxy 都要带 egress_ip_version（与链接 query 参数一致：
// 仅 v4／v6 带，auto 不带）。1.4.99 只写了链接参数，JSON／Clash 里没有，
// 客户端拉 ?format=singbox 时档位恒为 null（JSON 一通就不再回退读链接）。
func TestTwinSubEgress1500(t *testing.T) {
	s := newTestServer1400(t)
	node := twinSubNode1500()
	links := s.backendNodeLinks(node, twinUUID1500, nil, "", nil)
	// sing-box JSON：解析出站，按 tag 查档位。
	js := renderSingboxJSON(links)
	var cfg map[string]any
	if err := json.Unmarshal([]byte(js), &cfg); err != nil {
		t.Fatalf("sing-box JSON 解析失败：%v", err)
	}
	obs, _ := cfg["outbounds"].([]any)
	byTag := map[string]map[string]any{}
	for _, raw := range obs {
		if m, ok := raw.(map[string]any); ok {
			if tag, _ := m["tag"].(string); tag != "" {
				byTag[tag] = m
			}
		}
	}
	cOb, ok := byTag["twin-node-reality-443-C"]
	if !ok {
		t.Fatalf("sing-box JSON 里找不到 C 出站")
	}
	if cOb["egress_ip_version"] != "v4" {
		t.Fatalf("v4 档的 C 出站应带 egress_ip_version=v4，实际 %v", cOb)
	}
	aOb, ok := byTag["twin-node-reality-443-A"]
	if !ok {
		t.Fatalf("sing-box JSON 里找不到 A 出站")
	}
	if _, has := aOb["egress_ip_version"]; has {
		t.Fatalf("直连 A 出站不应带 egress_ip_version，实际 %v", aOb)
	}
	// Clash YAML：按 proxy 名切块，C 带 v4、A 不带。
	yaml := renderClashYAML(links, "split")
	cBlock := clashProxyBlock1500(t, yaml, "twin-node-reality-443-C")
	if !strings.Contains(cBlock, `egress_ip_version: "v4"`) {
		t.Fatalf("Clash 里 C proxy 应带 egress_ip_version: \"v4\"，实际块：%s", cBlock)
	}
	aBlock := clashProxyBlock1500(t, yaml, "twin-node-reality-443-A")
	if strings.Contains(aBlock, "egress_ip_version") {
		t.Fatalf("Clash 里直连 A proxy 不应带 egress_ip_version，实际块：%s", aBlock)
	}
	// 直调渲染器：v6 带、auto 不带、非法值不带（HY2 链接）。
	hy2v6 := subLink{Name: "n-hy2-v6", Link: "hysteria2://uuid@203.0.113.1:443?sni=www.example.com&alpn=h3&egress_ip_version=v6"}
	if ob, ok := singboxOutboundFromLink(hy2v6); !ok || ob["egress_ip_version"] != "v6" {
		t.Fatalf("v6 档 HY2 出站应带 egress_ip_version=v6，实际 %v ok=%v", ob, ok)
	}
	hy2auto := subLink{Name: "n-hy2-auto", Link: "hysteria2://uuid@203.0.113.1:443?sni=www.example.com&alpn=h3"}
	if ob, ok := singboxOutboundFromLink(hy2auto); !ok {
		t.Fatalf("auto 档 HY2 出站应照常渲染，实际 ok=%v", ok)
	} else if _, has := ob["egress_ip_version"]; has {
		t.Fatalf("auto 档 HY2 出站不应带 egress_ip_version，实际 %v", ob)
	}
	hy2bad := subLink{Name: "n-hy2-bad", Link: "hysteria2://uuid@203.0.113.1:443?sni=www.example.com&alpn=h3&egress_ip_version=bogus"}
	if ob, ok := singboxOutboundFromLink(hy2bad); !ok {
		t.Fatalf("非法档位 HY2 出站应照常渲染，实际 ok=%v", ok)
	} else if _, has := ob["egress_ip_version"]; has {
		t.Fatalf("非法档位不应带进出站，实际 %v", ob)
	}
	// Clash 直调同款：v6 带、auto 不带。
	if p, ok := clashProxyFromLink(hy2v6); !ok || !strings.Contains(p, `egress_ip_version: "v6"`) {
		t.Fatalf("Clash 里 v6 档 HY2 proxy 应带 egress_ip_version: \"v6\"，实际 %q ok=%v", p, ok)
	}
	if p, ok := clashProxyFromLink(hy2auto); !ok || strings.Contains(p, "egress_ip_version") {
		t.Fatalf("Clash 里 auto 档 HY2 proxy 不应带 egress_ip_version，实际 %q ok=%v", p, ok)
	}
}

// clashProxyBlock1500 从 Clash YAML 里取出某个 proxy 名的块（从
// "  - name: \"<name>\"" 起，到下一个 proxy 或 proxy-groups 段为止）。
func clashProxyBlock1500(t *testing.T, yaml, name string) string {
	t.Helper()
	marker := "  - name: " + strconv.Quote(name)
	start := strings.Index(yaml, marker)
	if start < 0 {
		t.Fatalf("Clash YAML 里找不到 proxy %q", name)
	}
	rest := yaml[start+len(marker):]
	end := len(rest)
	if i := strings.Index(rest, "\n  - name: "); i >= 0 && i < end {
		end = i
	}
	if i := strings.Index(rest, "\nproxy-groups:"); i >= 0 && i < end {
		end = i
	}
	return yaml[start : start+len(marker)+end]
}

// TestTwinSingleLink1500：单条链接接口——孪生出 C 链接（不是 A 链接），
// 原入站出 A 链接；指派了原入站就能拿孪生的单条链接。
func TestTwinSingleLink1500(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	id := seedTwinNode1500(t, s, h, ck)
	_, _ = createInbound1401(t, h, ck, id,
		`{"inbound_tag":"reality-443","protocol":"vless","transport":"reality","security":"reality","port":443,"sni":"www.example.com","upstream_mode":"custom","upstream_host":"203.0.113.10","upstream_port":1080}`)
	list := listInbounds1401(t, h, ck, id)
	orig := inboundByTag1401(list, "reality-443")
	twin := inboundByTag1401(list, "reality-443-C")
	if orig == nil || twin == nil {
		t.Fatalf("列表应有原入站与孪生，实际 %v", list)
	}
	origID, _ := orig["inbound_id"].(float64)
	twinID, _ := twin["inbound_id"].(float64)
	base := "/api/v1/nodes/" + itoa1400(id) + "/inbounds/"
	// 孪生的单条链接：200，label 带 -C，链接是 vless。
	code, body := authed1400(t, h, ck, "GET", base+itoa1400(int64(twinID))+"/link?user_id=subuser:su-1500", "")
	if code != 200 {
		t.Fatalf("孪生单条链接应 200，实际 %d：%s", code, body)
	}
	m := respMap1400(t, body)
	if label, _ := m["label"].(string); !strings.HasSuffix(label, "-C") {
		t.Fatalf("孪生单条链接 label 应以 -C 结尾，实际 %q", label)
	}
	if link, _ := m["link"].(string); !strings.HasPrefix(link, "vless://") {
		t.Fatalf("孪生单条链接应是 vless 链接，实际 %q", link)
	}
	// 原入站的单条链接：label 带 -A。
	code, body = authed1400(t, h, ck, "GET", base+itoa1400(int64(origID))+"/link?user_id=subuser:su-1500", "")
	if code != 200 {
		t.Fatalf("原入站单条链接应 200，实际 %d：%s", code, body)
	}
	m = respMap1400(t, body)
	if label, _ := m["label"].(string); !strings.HasSuffix(label, "-A") {
		t.Fatalf("原入站单条链接 label 应以 -A 结尾，实际 %q", label)
	}
}

// TestTwinUpstreamLinkDirect1500：backendInboundUpstreamLink 直调——
// C 链接的名字与 host、档位参数。
func TestTwinUpstreamLinkDirect1500(t *testing.T) {
	node := twinSubNode1500()
	twin := node.Inbounds[1]
	l, ok := backendInboundUpstreamLink(node, twin, twinUUID1500, "")
	if !ok {
		t.Fatal("孪生应出 C 链接")
	}
	if l.Name != "twin-node-reality-443-C" {
		t.Fatalf("C 链接名字应为 twin-node-reality-443-C，实际 %q", l.Name)
	}
	if !strings.Contains(l.Link, "203.0.113.1:18000") {
		t.Fatalf("C 链接 host 应是 203.0.113.1:18000，实际 %s", l.Link)
	}
	if !strings.Contains(l.Link, "egress_ip_version=v4") {
		t.Fatalf("v4 档 C 链接应带参数，实际 %s", l.Link)
	}
	// auto 档不带参数。
	twin.EgressIPVersion = "auto"
	l, ok = backendInboundUpstreamLink(node, twin, twinUUID1500, "")
	if !ok || strings.Contains(l.Link, "egress_ip_version") {
		t.Fatalf("auto 档 C 链接不应带参数，实际 %s", l.Link)
	}
	// 停用的孪生不出链接。
	twin.Enabled = false
	if _, ok := backendInboundUpstreamLink(node, twin, twinUUID1500, ""); ok {
		t.Fatal("停用的孪生不应出 C 链接")
	}
}

// ---------- 启动迁移 ----------

// TestTwinLoadMigration1500：老数据（原入站带 custom 上游、没孪生）
// 写进 nodes.json 再 load，迁移后孪生建出来、原入站回直连。
func TestTwinLoadMigration1500(t *testing.T) {
	dir := t.TempDir()
	inbounds := []NodeInbound{
		{InboundID: 1, NodeID: 1, InboundTag: "reality-443", Protocol: "vless",
			Transport: "reality", Security: "reality", Port: 443, SNI: "www.example.com",
			RealityPublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", RealityShortID: "abcdef01",
			RealityFingerprint: "chrome", Flow: "xtls-rprx-vision", Enabled: true,
			UpstreamMode: "custom", UpstreamHost: "203.0.113.10", UpstreamPort: 1080,
			UpstreamUsername: "u1", UpstreamPassword: "p1"},
	}
	data := nodeBackendStoreData{
		NextID: 2, NextInboundID: 2,
		Nodes: []*BackendNode{{ID: 1, Name: "mig-node", Address: "203.0.113.1", Inbounds: inbounds}},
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
	if len(got) != 2 {
		t.Fatalf("load 迁移后应有 2 条入站（原＋孪生），实际 %d", len(got))
	}
	if got[0].InboundTag != "reality-443" || got[0].UpstreamMode != "direct" {
		t.Fatalf("迁移后原入站应回直连，实际 %+v", got[0])
	}
	if got[1].InboundTag != "reality-443-C" || got[1].UpstreamTwinOf != "reality-443" {
		t.Fatalf("迁移后应有孪生，实际 %+v", got[1])
	}
	if got[1].UpstreamMode != "custom" || got[1].UpstreamHost != "203.0.113.10" {
		t.Fatalf("迁移后孪生应接管 custom 上游，实际 %+v", got[1])
	}
	if got[1].Port < 10000 || got[1].Port > 60000 || (got[1].Port >= 21000 && got[1].Port <= 30000) {
		t.Fatalf("迁移后孪生端口应在 10000–60000 且避开跳跃段，实际 %d", got[1].Port)
	}
}

// ---------- 前端静态 ----------

// TestTwinFrontend1500：前端静态——卡片“上游孪生”用途行、h204 说明、
// 编辑弹窗孪生提示、删除孪生提示文案、教程页 C 链接段落。
func TestTwinFrontend1500(t *testing.T) {
	js, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	for _, want := range []string{
		"上游孪生（只出 C 链接）",
		`"h204": {"title": "C 链接（上游孪生）"`,
		"上游孪生（只出 C 链接）</b>",
		"已有（C 链接在孪生入站上）",
		"已有上游孪生（C 链接在孪生入站上）",
		"deleted_twin",
		"上游孪生（C 链接）已删除",
		"上游孪生 C 链接",
	} {
		if !strings.Contains(string(js), want) {
			t.Fatalf("app.js 应包含：%s", want)
		}
	}
	html, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	for _, want := range []string{
		"C 链接（上游孪生入站）",
		"订阅里 A=直连、B=中转、C=走上游 SOCKS5 出口",
	} {
		if !strings.Contains(string(html), want) {
			t.Fatalf("index.html 应包含：%s", want)
		}
	}
}
