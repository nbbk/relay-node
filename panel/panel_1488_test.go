package main

// 面板 1.4.88：订阅转换三修＋中转流量按路由端口采样（方向 A）。
//
// ① VMess 导出断链：scBuildLink 的 VMess 分支在 base64 的 JSON 后面拼了
// `#名字`，客户端解 base64 时把 `#` 也算进去、整行失败（真数据：34 条
// VMess 全带 #、带 # 解码成功 0/34，去掉 # 后 34/34）；直接粘贴的 VMess
// 链接同款（scRenameVmessLink 改 JSON 里 ps 再重编码，不拼 #）。
// ② 批量检测进度：按钮“检测中 x/N”、行上蓝色“检测中”、新一轮清旧结果。
// ③ 分发记录三行式卡片（样图口径）：到期药丸（20 天内黄、其余蓝，没填
// 显示蓝色“到期 —”）、分发时间本地格式、详情弹窗时间同步改。
// ④ “查看节点”弹窗底部的“关闭”按钮点了没反应：openModal 统一绑
// [data-modal-close]。
// ⑥ 导出不再加名字前缀：删 scState.prefix 与“名字前缀”输入框，四条
// 导出路一律用原名（组名是订阅链接的域名）。
// ⑤ 中转流量按路由端口采样（方向 A）：中转面板每 60 秒按中转路由监听
// 端口读防火墙计数，不走按人转发；只喂看板中转列，不进订阅账本。
//
// Go 测试：路由规则生成与顺序、nft 路径、路由采样端到端、看板 has_relay
// 按 RelayRoutes 判断、①②③④⑥ 前端静态断言、版本／CHANGELOG／教程。
// jsdom test-1488.js 覆盖前端行为（VMess 导出无 #、检测进度、记录卡片、
// 弹窗关闭、前缀已删）。

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestVersion1488 CHANGELOG v1.4.88 一节置顶，在 v1.4.87 之上，提到 VMess
// 与中转；VERSION 文件是 1.4.88；TUTORIAL.md 版本现状句是 1.4.88。
func TestVersion1488(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.88") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.88 一节")
	}
	if strings.Index(s, "### v1.4.88") > strings.Index(s, "### v1.4.87") {
		t.Fatal("CHANGELOG.md 里 v1.4.88 一节应在 v1.4.87 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.88"):]
	for _, want := range []string{"VMess", "中转"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.88 一节应提到：%s", want)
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
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.101** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.101")
	}
}

// seedRoutes1488 给测试服务器放两条启用的中转路由（30004 TCP、30005 UDP，
// 都指到 166.0.17.193:443）与一条停用的（30006，不应建规则、不应采样）。
// RemoteNodeID 故意留 0：C 方案允许只填远端 IP:端口建路由，采样按
// RemoteAddr 匹配目标节点（findRouteTargetNode 的回退路）。
func seedRoutes1488(t *testing.T, s *Server) {
	t.Helper()
	s.nodes.mu.Lock()
	defer s.nodes.mu.Unlock()
	s.nodes.data.Routes = []BackendRelayRoute{
		{RelayID: 1, ListenAddr: "0.0.0.0:30004", RemoteAddr: "166.0.17.193", RemotePort: 443, Proto: "tcp", Enabled: true},
		{RelayID: 2, ListenAddr: "0.0.0.0:30005", RemoteAddr: "166.0.17.193", RemotePort: 443, Proto: "udp", Enabled: true},
		{RelayID: 3, ListenAddr: "0.0.0.0:30006", RemoteAddr: "166.0.17.193", RemotePort: 443, Proto: "tcp", Enabled: false},
	}
}

// iptRuleIndex1488 在假 iptables 状态文件里找一条 RULE 的下标（-1 为没有）。
// chain/proto/match/port 四元组定位一条规则；proto/match 为空即兜底 RETURN。
func iptRuleIndex1488(t *testing.T, state, chain, proto, match, port string) int {
	t.Helper()
	b, err := os.ReadFile(state)
	if err != nil {
		t.Fatalf("读假 iptables 状态失败：%v", err)
	}
	idx := -1
	for i, ln := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		p := strings.Split(ln, "|")
		if len(p) != 8 || p[0] != "RULE" {
			continue
		}
		if p[1] == chain && p[2] == proto && p[3] == match && p[4] == port {
			idx = i
			break
		}
	}
	return idx
}

// TestRelayRouteRulesOrder1488 路由端口计数规则必须建在末尾兜底 RETURN
// 之前（1.4.88 自查修掉的点：规则放错位置，包先被 RETURN 出链、永远走
// 不到计数规则——不能只信纸面核对）。停用的路由不建规则；重建后采样
// 基线清零（链被 -F 清掉后计数器归零，基线不清零就丢一分钟数）。
func TestRelayRouteRulesOrder1488(t *testing.T) {
	state := setupFakeIptables(t)
	home := t.TempDir()
	s := newTestServer1349(t, home)
	seedRoutes1488(t, s)
	// 先放一个旧基线：重建后应被清零。
	s.trafficDaily.mu.Lock()
	if s.trafficDaily.data.RelayLast == nil {
		s.trafficDaily.data.RelayLast = map[string][2]int64{}
	}
	s.trafficDaily.data.RelayLast["tcp:30004"] = [2]int64{12345, 67890}
	s.trafficDaily.mu.Unlock()

	if err := s.ensureTrafficChains(nil); err != nil {
		t.Fatalf("ensureTrafficChains 不应报错：%v", err)
	}
	// 路由规则都在，停用的 30006 不在。
	for _, c := range []struct{ chain, proto, match, port string }{
		{"RELAY-PANEL-IN", "tcp", "dport", "30004"},
		{"RELAY-PANEL-OUT", "tcp", "sport", "30004"},
		{"RELAY-PANEL-IN", "udp", "dport", "30005"},
		{"RELAY-PANEL-OUT", "udp", "sport", "30005"},
	} {
		if iptRuleIndex1488(t, state, c.chain, c.proto, c.match, c.port) < 0 {
			t.Errorf("应有路由计数规则 %s %s %s %s", c.chain, c.proto, c.match, c.port)
		}
	}
	for _, c := range []struct{ chain, proto, match, port string }{
		{"RELAY-PANEL-IN", "tcp", "dport", "30006"},
		{"RELAY-PANEL-OUT", "tcp", "sport", "30006"},
	} {
		if iptRuleIndex1488(t, state, c.chain, c.proto, c.match, c.port) >= 0 {
			t.Errorf("停用的路由不应建规则 %s %s %s %s", c.chain, c.proto, c.match, c.port)
		}
	}
	// 顺序：路由规则在兜底 RETURN 之前（两条链各查一次）。
	for _, c := range []struct{ chain, proto, match, port string }{
		{"RELAY-PANEL-IN", "tcp", "dport", "30004"},
		{"RELAY-PANEL-OUT", "tcp", "sport", "30004"},
		{"RELAY-PANEL-IN", "udp", "dport", "30005"},
		{"RELAY-PANEL-OUT", "udp", "sport", "30005"},
	} {
		ri := iptRuleIndex1488(t, state, c.chain, c.proto, c.match, c.port)
		ci := iptRuleIndex1488(t, state, c.chain, "", "", "0")
		if ci < 0 {
			t.Fatalf("应有兜底 RETURN 规则（%s），假 iptables 没记下来", c.chain)
		}
		if ri < 0 || ri > ci {
			t.Errorf("路由规则 %s %s %s %s（下标 %d）应在兜底 RETURN（下标 %d）之前", c.chain, c.proto, c.match, c.port, ri, ci)
		}
	}
	// 重建后中转采样基线清零。
	s.trafficDaily.mu.Lock()
	got := s.trafficDaily.data.RelayLast["tcp:30004"]
	s.trafficDaily.mu.Unlock()
	if got != [2]int64{0, 0} {
		t.Errorf("重建后 RelayLast 应清零，实际 %v", got)
	}
}

// TestRelayRouteRulesNft1488 nft 后端只建路由端口规则：表 inet zhexuexi-panel、
// 链 in/out，每路由端口一条计数规则；每次重建先 flush 两条链（路由删了，
// 下次重建规则跟着消失）；重建后采样基线清零。
func TestRelayRouteRulesNft1488(t *testing.T) {
	home := t.TempDir()
	s := newTestServer1349(t, home)
	// PATH 只留假 nft（不要真 iptables，否则后端判成 iptables）。
	dir := t.TempDir()
	logPath := filepath.Join(dir, "nft.log")
	script := "#!/bin/sh\necho \"$@\" >> " + logPath + "\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "nft"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	seedRoutes1488(t, s)
	s.trafficDaily.mu.Lock()
	if s.trafficDaily.data.RelayLast == nil {
		s.trafficDaily.data.RelayLast = map[string][2]int64{}
	}
	s.trafficDaily.data.RelayLast["tcp:30004"] = [2]int64{12345, 67890}
	s.trafficDaily.mu.Unlock()

	if err := s.ensureTrafficChains(nil); err != nil {
		t.Fatalf("ensureTrafficChains（nft）不应报错：%v", err)
	}
	b, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("读假 nft 日志失败：%v", err)
	}
	log := string(b)
	for _, want := range []string{
		"add rule inet zhexuexi-panel in tcp dport 30004 counter",
		"add rule inet zhexuexi-panel out tcp sport 30004 counter",
		"add rule inet zhexuexi-panel in udp dport 30005 counter",
		"add rule inet zhexuexi-panel out udp sport 30005 counter",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("nft 日志里应有规则：%s\n实际日志：%s", want, log)
		}
	}
	if strings.Contains(log, "30006") {
		t.Errorf("停用的路由不应建 nft 规则，实际日志：%s", log)
	}
	// 先 flush 再建规则（路由删了下次重建规则跟着消失的前提）。
	flushIdx := strings.Index(log, "flush chain inet zhexuexi-panel in")
	addIdx := strings.Index(log, "add rule inet zhexuexi-panel in tcp dport 30004 counter")
	if flushIdx < 0 || addIdx < 0 || flushIdx > addIdx {
		t.Errorf("应先 flush 再建规则，flush 下标 %d、建规则下标 %d\n实际日志：%s", flushIdx, addIdx, log)
	}
	s.trafficDaily.mu.Lock()
	got := s.trafficDaily.data.RelayLast["tcp:30004"]
	s.trafficDaily.mu.Unlock()
	if got != [2]int64{0, 0} {
		t.Errorf("重建后 RelayLast 应清零，实际 %v", got)
	}
}

// TestSampleRelayRouteTraffic1488 路由采样端到端（方向 A）：规则装上后，
// 假计数涨了，采样一次就进看板 relay 序列与本期分桶；同样计数再采一次
// 增量为 0；混合流量不进订阅账本（不 double-count）。
func TestSampleRelayRouteTraffic1488(t *testing.T) {
	state := setupFakeIptables(t)
	home := t.TempDir()
	s := newTestServer1349(t, home)
	s.nodes.mu.Lock()
	s.nodes.data.Nodes = []*BackendNode{{
		ID: 1, Name: "测试机", Address: "166.0.17.193",
		LastSeen: time.Now().Unix(), LastTrafficAt: time.Now().Unix(),
	}}
	s.nodes.mu.Unlock()
	seedRoutes1488(t, s)
	if err := s.ensureTrafficChains(nil); err != nil {
		t.Fatalf("ensureTrafficChains 不应报错：%v", err)
	}
	// 模拟内核计数：IN 方向 1000 字节、OUT 方向 2000 字节。
	fakeIptBump(t, state, "RELAY-PANEL-IN", "dport", 30004, 1000)
	fakeIptBump(t, state, "RELAY-PANEL-OUT", "sport", 30004, 2000)
	s.sampleRelayRouteTraffic()

	snap := s.trafficDaily.snapshot()
	rs := snap.Relay["166.0.17.193:443"]
	if rs == nil {
		t.Fatalf("采样后应有落地 166.0.17.193:443 的 relay 序列")
	}
	if rs.DayUp != 1000 || rs.DayDown != 2000 {
		t.Errorf("relay 今日应为上行 1000／下行 2000，实际 %d／%d", rs.DayUp, rs.DayDown)
	}
	if rs.TotalUp != 1000 || rs.TotalDown != 2000 {
		t.Errorf("relay 累计应为上行 1000／下行 2000，实际 %d／%d", rs.TotalUp, rs.TotalDown)
	}
	if len(snap.Relay) != 1 {
		t.Errorf("只应有 1 条 relay 序列（停用的 30006 不应采样），实际 %d 条", len(snap.Relay))
	}
	// 本期分桶：路由键、自然月周期。
	s.trafficDaily.mu.Lock()
	bk := s.trafficDaily.data.Period[periodKey(routeRelayPeriodUserKey, "relay:166.0.17.193:443")]
	s.trafficDaily.mu.Unlock()
	if bk == nil {
		t.Fatalf("采样后应有路由本期分桶（route 键）")
	}
	if bk.PeriodID != routeRelayPeriodID(time.Now()) {
		t.Errorf("路由本期分桶周期应为自然月 %d，实际 %d", routeRelayPeriodID(time.Now()), bk.PeriodID)
	}
	if bk.Up != 1000 || bk.Down != 2000 {
		t.Errorf("路由本期分桶应为上行 1000／下行 2000，实际 %d／%d", bk.Up, bk.Down)
	}
	// 同样计数再采一次：基线已更新，增量为 0。
	s.sampleRelayRouteTraffic()
	snap2 := s.trafficDaily.snapshot()
	rs2 := snap2.Relay["166.0.17.193:443"]
	if rs2 == nil || rs2.DayUp != 1000 || rs2.DayDown != 2000 {
		t.Errorf("计数没变时再采样不应涨数，实际今日 %v", rs2)
	}
	// 不进订阅账本：route 键下没有订阅用量记录（totals 只读不建记录；
	// 注意 get() 会在缺 key 时新建一条零记录，不能用它断言“没有”）。
	if _, _, _, _, ok := s.userTraffic.totals(routeRelayPeriodUserKey); ok {
		t.Errorf("路由采样不应写订阅账本（会 double-count），route 键下不应有记录")
	}
}

// dashboardNodes1488 调看板接口，返回节点行（按 id 索引）。
func dashboardNodes1488(t *testing.T, s *Server) map[float64]map[string]any {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/v1/traffic/dashboard", nil)
	rec := httptest.NewRecorder()
	s.handleTrafficDashboard(rec, req)
	if rec.Code != 200 {
		t.Fatalf("看板接口应回 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("看板接口应回 JSON：%v", err)
	}
	nodes, _ := body["nodes"].([]any)
	out := map[float64]map[string]any{}
	for _, v := range nodes {
		if n, ok := v.(map[string]any); ok {
			if id, ok := n["id"].(float64); ok {
				out[id] = n
			}
		}
	}
	return out
}

// TestDashboardHasRelayByRoute1488 看板节点有没有中转路由，按各远程快照
// 的 RelayRoutes 判断（路由目标地址主机＝节点地址），不再按本机按人转发。
// 没路由时 false；有指到本节点的路由时 true；只指到别的节点时仍 false。
func TestDashboardHasRelayByRoute1488(t *testing.T) {
	home := t.TempDir()
	s := newTestServer1349(t, home)
	latestVersionCache.set(Version)
	t.Cleanup(func() { latestVersionCache.set("") })
	s.nodes.mu.Lock()
	s.nodes.data.Nodes = []*BackendNode{{
		ID: 1, Name: "美国01", Address: "23.129.180.189", LastSeen: time.Now().Unix(), LastTrafficAt: time.Now().Unix(),
		Inbounds:       []NodeInbound{{InboundTag: "reality-443", Protocol: "vless", Transport: "reality"}},
		InboundTraffic: map[string][2]int64{"reality-443": {400 << 20, 600 << 20}},
	}}
	s.nodes.mu.Unlock()

	// 没路由：false。
	if n := dashboardNodes1488(t, s)[1]; n["has_relay"] != false {
		t.Errorf("没中转路由时 has_relay 应为 false，实际 %v", n["has_relay"])
	}
	// 远程快照里有指到本节点的路由：true。
	s.centralMu.Lock()
	s.centralCache["hk2"] = &RemoteStatusSnapshot{RelayRoutes: []centralRelayRoute{{ListenAddr: "0.0.0.0:30004", RemoteAddr: "23.129.180.189", RemotePort: 443, Proto: "tcp"}}}
	s.centralMu.Unlock()
	if n := dashboardNodes1488(t, s)[1]; n["has_relay"] != true {
		t.Errorf("有指到本节点的路由时 has_relay 应为 true，实际 %v", n["has_relay"])
	}
	// 路由只指到别的节点：仍 false（不是“有任意路由就 true”）。
	s.centralMu.Lock()
	s.centralCache["hk2"] = &RemoteStatusSnapshot{RelayRoutes: []centralRelayRoute{{ListenAddr: "0.0.0.0:30004", RemoteAddr: "198.51.100.7", RemotePort: 443, Proto: "tcp"}}}
	s.centralMu.Unlock()
	if n := dashboardNodes1488(t, s)[1]; n["has_relay"] != false {
		t.Errorf("路由只指到别的节点时 has_relay 应为 false，实际 %v", n["has_relay"])
	}
}

// TestSubConvertStatics1488 订阅转换 ①②③④⑥ 的前端静态断言（行为由
// jsdom test-1488.js 覆盖）：
// ① VMess 导出：scBuildLink 的 VMess 分支不再拼 frag；scRenameVmessLink
// 改 JSON 里 ps；scFinalLink 不再收 prefix，调用处不再传 scState.prefix。
// ② 检测进度：按钮“检测中 x/N”、行上蓝色“检测中”、新一轮清旧结果。
// ③ 记录三行式卡片：rec 样式类、分发时间本地格式、到期药丸（没填显示
// 蓝色“到期 —”）、20 天临近阈值。
// ④ openModal 给 [data-modal-close] 绑关闭。
// ⑥ 前缀已删：scState.prefix 与“名字前缀”输入框都不存在。
func TestSubConvertStatics1488(t *testing.T) {
	aj, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	js := string(aj)
	// ① VMess 导出。
	if !strings.Contains(js, "function scRenameVmessLink(link, name)") {
		t.Error("app.js 应有 scRenameVmessLink（VMess 改名改 JSON 里 ps，不拼 #）")
	}
	if strings.Contains(js, "replace(/=+$/, '') + frag") {
		t.Error("app.js 里 VMess 重拼不应再拼 frag（1.4.85–1.4.87 的断链根因）")
	}
	if !strings.Contains(js, "return 'vmess://' + scB64encode(JSON.stringify(j)).replace(/=+$/, '');") {
		t.Error("scBuildLink 的 VMess 分支应直接返回 base64 链接，不拼 # 片段")
	}
	if !strings.Contains(js, "function scFinalLink(n) {") {
		t.Error("scFinalLink 不应再收 prefix 参数")
	}
	if strings.Contains(js, "scFinalLink(n, scState.prefix)") {
		t.Error("调用 scFinalLink 时不应再传 scState.prefix")
	}
	if !strings.Contains(js, "if ((n.proto || '') === 'vmess') return scRenameVmessLink(n.link, name);") {
		t.Error("scFinalLink 里 VMess 行应走 scRenameVmessLink")
	}
	// ② 检测进度。
	if !strings.Contains(js, "检测中") || !strings.Contains(js, "checkDone") || !strings.Contains(js, "checkTotal") {
		t.Error("app.js 应有检测进度（按钮“检测中 x/N”、checkDone/checkTotal）")
	}
	if !strings.Contains(js, `badge blue">检测中`) {
		t.Error("检测中的行应显示蓝色“检测中”徽标")
	}
	if !strings.Contains(js, "scState.checkResults = {};") {
		t.Error("新一轮检测开始时应先清空旧 checkResults")
	}
	// ③ 记录三行式卡片。
	for _, want := range []string{"scFmtDateTime", "scExpireSoon", "分发于 ", "rec-top", "rec-del", "rec-view"} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js 应有记录三行式卡片相关内容：%s", want)
		}
	}
	if !strings.Contains(js, "到期 ' + esc(exp || '—')") {
		t.Error("到期为空时应显示蓝色药丸“到期 —”（样图源码口径）")
	}
	if !strings.Contains(js, "20 * 86400000") {
		t.Error("到期药丸临近阈值应按样图源码 20 天动态算")
	}
	css, err := os.ReadFile(filepath.Join("web", "style.css"))
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	for _, want := range []string{".rec-top{", ".rec-del{", ".rec-view{", ".rec-meta{"} {
		if !strings.Contains(string(css), want) {
			t.Errorf("style.css 应有记录卡片样式：%s", want)
		}
	}
	// ④ 弹窗关闭按钮。
	if !strings.Contains(js, "'[data-modal-close]'") {
		t.Error("openModal 应给 [data-modal-close] 绑关闭")
	}
	// ⑥ 前缀已删。
	if strings.Contains(js, "scState.prefix") {
		t.Error("app.js 里不应再有 scState.prefix（1.4.88 起导出用原名）")
	}
	if strings.Contains(js, "data-sc-prefix") {
		t.Error("app.js 里不应再有“名字前缀”输入框（data-sc-prefix）")
	}
	if strings.Contains(js, "prefixDefault") {
		t.Error("app.js 里不应再有 prefixDefault（前缀参数已删）")
	}
}
