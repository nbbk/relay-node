package main

// ---------- v1.4.74：公开路径定时自检（⑤）+ 后端节点健康告警与 TLS 探活（④） ----------

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestVersion1474 版本号与 VERSION 文件都是 1.4.74（1.4.75 起断言同步到
// 1.4.75；CHANGELOG 的 v1.4.74 一节仍由 TestChangelog1474 覆盖）。
func TestVersion1474(t *testing.T) {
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

// TestChangelog1474 CHANGELOG 有 v1.4.74 一节（置顶，在 v1.4.73 之上），
// 写明网关自检、后端节点告警、TLS 探活、15 分钟。
func TestChangelog1474(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.74") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.74 一节")
	}
	if strings.Index(s, "### v1.4.74") > strings.Index(s, "### v1.4.73") {
		t.Fatal("CHANGELOG.md 里 v1.4.74 一节应在 v1.4.73 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.74"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"网关", "自检", "Telegram", "后端节点", "TLS", "探活", "15 分钟"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.74 一节应提到：%s", want)
		}
	}
}

// TestTutorialVersion1474 仓库教程的版本现状句是 1.4.74（1.4.75 起同步到 1.4.75）。
func TestTutorialVersion1474(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.103")
	}
}

// TestVersionAssertions1474 旧版写死版本断言已同步到 1.4.74：
// panel/*_test.go 里不应再有旧版号的写死版本比较（Version !=／==），
// 也不应再有旧版号的教程版本现状句断言。
// 旧版号字面量拆开写，免得本文件自己含旧版号；报错信息里的旧版号
// （历史注释／旧测试的失败文案）不算没同步，只查断言本身。
// 例外：panel_1473_test.go 的 TestChangelog1473 仍在断言 v1.4.73 一节
// 存在（那是上一版的 CHANGELOG 测试，不是版本断言），不算。
func TestVersionAssertions1474(t *testing.T) {
	old := "1.4." + "73"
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
				t.Fatalf("%s 里还有旧版号 %s 的写死版本比较，没同步到 1.4.74：%s", e.Name(), old, strings.TrimSpace(ln))
			}
			if strings.Contains(ln, "面板版本现状以 **"+old+"** 为准") {
				t.Fatalf("%s 里还有旧版号 %s 的教程版本断言，没同步到 1.4.74：%s", e.Name(), old, strings.TrimSpace(ln))
			}
		}
	}
	if n == 0 {
		t.Fatal("panel 目录下应有 *_test.go")
	}
}

// ---------- ⑤ 网关定时自检 ----------

// tlsGateway1474 假网关（TLS）：公告与远程配置恒通，订阅路径按 subStatus
// 回（200 时给 sing-box 体，404 时给 Not Found）。返回 server 与它的
// host（填 SubPublicDomain 用，不带 scheme）。
func tlsGateway1474(t *testing.T, subStatus int) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/public-info":
			w.WriteHeader(200)
			fmt.Fprint(w, `{"ok":true}`)
		case "/client-config.json":
			w.WriteHeader(200)
			fmt.Fprint(w, `{}`)
		default:
			w.WriteHeader(subStatus)
			if subStatus == 200 {
				fmt.Fprint(w, singboxBody1350(2))
			} else {
				fmt.Fprint(w, "Not Found")
			}
		}
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("解析假网关地址：%v", err)
	}
	orig := gatewayCheckClient
	gatewayCheckClient = srv.Client()
	t.Cleanup(func() { gatewayCheckClient = orig })
	return srv, u.Host
}

// auditEntries1474 读审计里指定操作的条目。
func auditEntries1474(t *testing.T, s *Server, action string) []AuditEntry {
	t.Helper()
	entries, _ := s.readAuditPage(1, 1000, "")
	var out []AuditEntry
	for _, e := range entries {
		if e.Action == action {
			out = append(out, e)
		}
	}
	return out
}

// TestGatewayAutoCheckAllOK1474 四条路全通：自动跑完落盘最近一次结果
// （Auto=true、全部通过、4 条；1.4.93 加了 /sc/ 探针），不发 Telegram。
func TestGatewayAutoCheckAllOK1474(t *testing.T) {
	s, _ := newGatewayCheckServer1351(t)
	_, host := tlsGateway1474(t, 200)
	s.cfg.SubPublicDomain = host
	got := captureTelegram140(t)
	enableTelegram140(s)
	s.runGatewayAutoCheck()
	if len(*got) != 0 {
		t.Fatalf("四条路全通时不应发 Telegram，实际 %v", *got)
	}
	last := s.gatewayLast.get()
	if last == nil {
		t.Fatal("自动跑完应落盘最近一次结果")
	}
	if !last.Auto || !last.AllOK || last.Domain != host || len(last.Checks) != 4 {
		t.Fatalf("最近一次结果不对：%+v", last)
	}
	// 落盘文件真实存在，重启读回一致（newServer 会 load）。
	raw, err := os.ReadFile(s.gatewayLast.path)
	if err != nil {
		t.Fatalf("落盘文件应存在：%v", err)
	}
	var disk gatewayLastCheck
	if err := json.Unmarshal(raw, &disk); err != nil || !disk.AllOK || disk.Domain != host {
		t.Fatalf("落盘文件内容不对：%s / %v", raw, err)
	}
}

// TestGatewayAutoCheckFailTelegramAndAudit1474 订阅那条 404：自动跑完
// 发一条 Telegram（带路名与原因）＋记一条失败审计＋落盘 AllOK=false。
func TestGatewayAutoCheckFailTelegramAndAudit1474(t *testing.T) {
	s, _ := newGatewayCheckServer1351(t)
	_, host := tlsGateway1474(t, 404)
	s.cfg.SubPublicDomain = host
	// 证书域名留空：对照探测探不了（回落到原来的原因），不向外发真实请求。
	s.cfg.HTTPSDomain = ""
	got := captureTelegram140(t)
	enableTelegram140(s)
	s.runGatewayAutoCheck()
	if len(*got) != 1 {
		t.Fatalf("订阅不通时应只发 1 条 Telegram，实际 %d 条：%v", len(*got), *got)
	}
	if !strings.Contains((*got)[0], "网关自检失败") || !strings.Contains((*got)[0], "订阅拉取") {
		t.Fatalf("Telegram 应带“网关自检失败：订阅拉取”，实际：%s", (*got)[0])
	}
	ents := auditEntries1474(t, s, "网关定时自检")
	if len(ents) != 1 || ents[0].Result != "失败" {
		t.Fatalf("应记 1 条“网关定时自检／失败”审计，实际 %+v", ents)
	}
	last := s.gatewayLast.get()
	if last == nil || last.AllOK {
		t.Fatalf("订阅不通时最近一次结果应 AllOK=false：%+v", last)
	}
}

// TestGatewayAlertThrottleAndRecovery1474 节流与恢复：首次失败发 1 条；
// 30 分钟后仍失败不发；61 分钟后仍失败再发 1 条“仍不通”；恢复发 1 条
// “恢复”＋记恢复审计。
func TestGatewayAlertThrottleAndRecovery1474(t *testing.T) {
	s := newTestServer1350(t)
	got := captureTelegram140(t)
	enableTelegram140(s)
	fail := []gatewayCheckItem{{Name: "subscription", OK: false, Reason: "订阅令牌不对"}}
	ok := []gatewayCheckItem{{Name: "subscription", OK: true, Reason: "通，2 个节点"}}
	t0 := time.Now()
	s.evaluateGatewayAlerts(fail, t0)
	if len(*got) != 1 || !strings.Contains((*got)[0], "网关自检失败") {
		t.Fatalf("首次失败应发 1 条，实际 %v", *got)
	}
	s.evaluateGatewayAlerts(fail, t0.Add(30*time.Minute))
	if len(*got) != 1 {
		t.Fatalf("30 分钟后仍失败不应再发，实际 %v", *got)
	}
	s.evaluateGatewayAlerts(fail, t0.Add(61*time.Minute))
	if len(*got) != 2 || !strings.Contains((*got)[1], "仍不通") {
		t.Fatalf("满 1 小时仍失败应再发 1 条“仍不通”，实际 %v", *got)
	}
	s.evaluateGatewayAlerts(ok, t0.Add(62*time.Minute))
	if len(*got) != 3 || !strings.Contains((*got)[2], "网关恢复") {
		t.Fatalf("恢复应发 1 条“网关恢复”，实际 %v", *got)
	}
	ents := auditEntries1474(t, s, "网关定时自检")
	if len(ents) != 2 || ents[0].Result != "恢复" || ents[1].Result != "失败" {
		t.Fatalf("应记失败＋恢复 2 条审计（倒序），实际 %+v", ents)
	}
}

// TestGatewayAutoCheckNoDomain1474 没配订阅对外域名：自动跑是空操作，
// 不记结果、不发 Telegram。
func TestGatewayAutoCheckNoDomain1474(t *testing.T) {
	s := newTestServer1350(t)
	s.cfg.SubPublicDomain = ""
	got := captureTelegram140(t)
	enableTelegram140(s)
	s.runGatewayAutoCheck()
	if len(*got) != 0 {
		t.Fatalf("没配域名时不应发 Telegram，实际 %v", *got)
	}
	if s.gatewayLast.get() != nil {
		t.Fatal("没配域名时不应落盘最近一次结果")
	}
}

// TestGatewayLastCheckStoreRoundTrip1474 落盘 store：save 后新 store
// load 能读回同一份（含 Auto=false 的手动结果）。
func TestGatewayLastCheckStoreRoundTrip1474(t *testing.T) {
	s := newTestServer1350(t)
	s.gatewayLast.save(&gatewayLastCheck{
		CheckedAt: "2027-02-01T10:00:00Z", AllOK: true, Domain: "gw.example.com",
		Checks: []gatewayCheckItem{{Name: "public-info", OK: true, Reason: "通"}}, Auto: false,
	})
	again := newGatewayLastCheckStore(s.gatewayLast.path)
	again.load()
	got := again.get()
	if got == nil || got.Domain != "gw.example.com" || got.Auto || len(got.Checks) != 1 {
		t.Fatalf("落盘重读应与保存一致：%+v", got)
	}
}

// TestSettingsGatewayLastCheck1474 设置接口下发最近一次网关检查结果。
func TestSettingsGatewayLastCheck1474(t *testing.T) {
	s := newTestServer144(t)
	s.gatewayLast.save(&gatewayLastCheck{
		CheckedAt: "2027-02-01T10:00:00Z", AllOK: false, Domain: "gw.example.com",
		Checks: []gatewayCheckItem{{Name: "subscription", OK: false, Reason: "订阅令牌不对"}}, Auto: true,
	})
	h := s.routes()
	cookie := loginCookie144(t, h)
	code, body := getSettings1466(t, h, cookie)
	if code != 200 {
		t.Fatalf("settings 应 200，实际 %d", code)
	}
	sub, ok := body["subscription"].(map[string]any)
	if !ok {
		t.Fatalf("settings 里应有 subscription：%v", body)
	}
	last, ok := sub["gateway_last_check"].(map[string]any)
	if !ok {
		t.Fatalf("subscription 里应有 gateway_last_check：%v", sub)
	}
	if last["checked_at"] != "2027-02-01T10:00:00Z" || last["all_ok"] != false || last["auto"] != true {
		t.Fatalf("gateway_last_check 内容不对：%v", last)
	}
	checks, ok := last["checks"].([]any)
	if !ok || len(checks) != 1 {
		t.Fatalf("gateway_last_check 应带 1 条 checks：%v", last)
	}
}

// TestManualGatewayCheckSavesLast1474 手动检测也落盘最近一次结果
// （Auto=false），前端刷新后能直接展示。
func TestManualGatewayCheckSavesLast1474(t *testing.T) {
	// newTestServer144（登录密码 test-password-123）＋网关配置手工搭：
	// newGatewayCheckServer1351 用的是 1350 的 server（密码不同，登不进）。
	s := newTestServer144(t)
	setGatewayCfg1350(s, true, "ccpanel.example.com", "gw.example.com")
	setSubPath1351(s, "x9f2")
	setGatewayToken1351(t, s, 'f')
	_, host := tlsGateway1474(t, 200)
	s.cfg.SubPublicDomain = host
	h := s.routes()
	cookie := loginCookie144(t, h)
	code, body := postJSON144(t, h, cookie, "/api/v1/settings/gateway/check", `{}`)
	if code != 200 {
		t.Fatalf("手动检测应 200，实际 %d：%v", code, body)
	}
	if body["all_ok"] != true {
		t.Fatalf("三条路全通时 all_ok 应为 true：%v", body)
	}
	last := s.gatewayLast.get()
	if last == nil || last.Auto || !last.AllOK {
		t.Fatalf("手动检测后最近一次结果应 Auto=false、AllOK=true：%+v", last)
	}
}

// ---------- ④ 后端节点健康告警 ----------

// backendNode1474 造一个后端节点：lastTrafficAt 是上次上报的 unix 秒；
// healthAt 非 0 表示上报过健康，xrayRunning=false 即 Xray 未运行。
func backendNode1474(id int64, name string, lastTrafficAt, healthAt int64, xrayRunning bool) *BackendNode {
	return &BackendNode{
		ID: id, Name: name, LastTrafficAt: lastTrafficAt,
		HealthAt: healthAt, HealthXrayRunning: xrayRunning,
		HealthSingboxRunning: true,
	}
}

func addBackendNodes1474(t *testing.T, s *Server, nodes ...*BackendNode) {
	t.Helper()
	s.nodes.mu.Lock()
	defer s.nodes.mu.Unlock()
	s.nodes.data.Nodes = append(s.nodes.data.Nodes, nodes...)
}

// TestEvaluateBackendHealth1474 状态机：从没上报不告警；失联与 Xray 未
// 运行各告警一次；同一轮内重复评估不重复发；满 1 小时仍离线再提醒一次；
// 恢复报恢复＋记审计。
func TestEvaluateBackendHealth1474(t *testing.T) {
	s := newTestServer1350(t)
	got := captureTelegram140(t)
	enableTelegram140(s)
	now := time.Now()
	// 从没上报（LastTrafficAt=0）：刚建的节点，不算离线。
	never := backendNode1474(1, "新节点", 0, 0, false)
	// 失联：超过 180 秒没收到上报。
	offline := backendNode1474(2, "美国01", now.Add(-200*time.Second).Unix(), now.Add(-200*time.Second).Unix(), true)
	// Xray 未运行：上报是新鲜的，但 HealthXrayRunning=false。
	xrayDown := backendNode1474(3, "测试机", now.Unix(), now.Unix(), false)
	xrayDown.HealthLastError = "xray exited"
	online := backendNode1474(4, "在线节点", now.Unix(), now.Unix(), true)
	addBackendNodes1474(t, s, never, offline, xrayDown, online)
	s.evaluateBackendHealth(now)
	if len(*got) != 2 {
		t.Fatalf("应发 2 条（失联＋Xray 未运行），实际 %d 条：%v", len(*got), *got)
	}
	if !strings.Contains((*got)[0], "美国01") || !strings.Contains((*got)[0], "后端节点离线") {
		t.Fatalf("第 1 条应是美国01离线：%s", (*got)[0])
	}
	if !strings.Contains((*got)[1], "测试机") || !strings.Contains((*got)[1], "Xray 未运行") {
		t.Fatalf("第 2 条应是测试机 Xray 未运行：%s", (*got)[1])
	}
	// 同一轮再评一次：不重复发。
	s.evaluateBackendHealth(now)
	if len(*got) != 2 {
		t.Fatalf("重复评估不应重复发，实际 %v", *got)
	}
	// 61 分钟后仍离线：各再提醒一次（只发 Telegram，不记审计）。
	// 其余两台仍在上报（上报时间推到当前），状态不变：失联那台继续失联、
	// Xray 停的那台继续报 Xray 未运行（不是翻成失联）。
	t61 := now.Add(61 * time.Minute)
	s.nodes.mu.Lock()
	xrayDown.LastTrafficAt = t61.Unix()
	online.LastTrafficAt = t61.Unix()
	s.nodes.mu.Unlock()
	s.evaluateBackendHealth(t61)
	if len(*got) != 4 {
		t.Fatalf("满 1 小时仍离线应再发 2 条，实际 %v", *got)
	}
	if !strings.Contains((*got)[2], "仍离线") || !strings.Contains((*got)[3], "仍离线") {
		t.Fatalf("第 3、4 条应是“仍离线”提醒：%v", (*got)[2:])
	}
	// 恢复：两台都恢复在线（上报时间改成当前），各报一次恢复。
	s.nodes.mu.Lock()
	offline.LastTrafficAt = now.Add(62 * time.Minute).Unix()
	xrayDown.LastTrafficAt = now.Add(62 * time.Minute).Unix()
	xrayDown.HealthXrayRunning = true
	s.nodes.mu.Unlock()
	s.evaluateBackendHealth(now.Add(62 * time.Minute))
	if len(*got) != 6 {
		t.Fatalf("恢复应再发 2 条，实际 %v", *got)
	}
	if !strings.Contains((*got)[4], "恢复") || !strings.Contains((*got)[5], "恢复") {
		t.Fatalf("第 5、6 条应是恢复提醒：%v", (*got)[4:])
	}
	ents := auditEntries1474(t, s, "后端节点健康检查")
	// 失败 2 条＋恢复 2 条（每小时提醒不记审计）。
	if len(ents) != 4 {
		t.Fatalf("应记 4 条审计（失败 2＋恢复 2），实际 %+v", ents)
	}
}

// TestEvaluateBackendHealthSingboxDownNoAlert1474 sing-box 未运行不告警：
// 无 sing-box 入站时 Running=false 不是故障（node_backend.go 注释）。
func TestEvaluateBackendHealthSingboxDownNoAlert1474(t *testing.T) {
	s := newTestServer1350(t)
	got := captureTelegram140(t)
	enableTelegram140(s)
	now := time.Now()
	n := backendNode1474(1, "只有 Xray 的节点", now.Unix(), now.Unix(), true)
	n.HealthSingboxRunning = false
	addBackendNodes1474(t, s, n)
	s.evaluateBackendHealth(now)
	if len(*got) != 0 {
		t.Fatalf("sing-box 未运行不应告警，实际 %v", *got)
	}
}

// ---------- ④ TLS 握手探活 ----------

// TestInboundTLSProbeable1474 可探入站真值表：REALITY／XHTTP／TCP＋TLS
// 可探；QUIC 与 TCP 明文不可探；停用的入站不探。
func TestInboundTLSProbeable1474(t *testing.T) {
	cases := []struct {
		in   NodeInbound
		want bool
	}{
		{NodeInbound{Enabled: true, Transport: "reality", Security: "reality", Port: 443}, true},
		{NodeInbound{Enabled: true, Transport: "xhttp", Security: "reality", Port: 8443}, true},
		{NodeInbound{Enabled: true, Transport: "tcp", Security: "tls", Port: 443}, true},
		{NodeInbound{Enabled: true, Transport: "tcp", Security: "none", Port: 443}, false},
		{NodeInbound{Enabled: true, Transport: "quic", Security: "tls", Port: 443}, false},
		{NodeInbound{Enabled: false, Transport: "reality", Security: "reality", Port: 443}, false},
		{NodeInbound{Enabled: true, Transport: "reality", Security: "reality", Port: 0}, false},
	}
	for i, c := range cases {
		if got := inboundTLSProbeable(c.in); got != c.want {
			t.Fatalf("用例 %d（%+v）应为 %v，实际 %v", i, c.in, c.want, got)
		}
	}
}

// closedPort1474 拿一个当前没监听的本地端口（先占后放）。
func closedPort1474(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("占端口失败：%v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

// tlsServerPort1474 真 TLS 服务器的监听端口。
func tlsServerPort1474(t *testing.T, srv *httptest.Server) int {
	t.Helper()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("解析 TLS 服务器地址：%v", err)
	}
	_, portStr, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatalf("拆 TLS 服务器地址：%v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("TLS 服务器端口不是数字：%v", err)
	}
	return port
}

// TestProbeBackendTLSRealServer1474 真 TLS 服务器：REALITY 入站握手成功，
// 闭端口的 Trojan 入站握手失败；QUIC 与明文入站不进探活结果。
func TestProbeBackendTLSRealServer1474(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	n := &BackendNode{ID: 1, Name: "测试机", Address: "127.0.0.1", Inbounds: []NodeInbound{
		{NodeID: 1, InboundTag: "reality-443", Protocol: "vless", Transport: "reality", Security: "reality", Port: tlsServerPort1474(t, srv), SNI: "example.com", Enabled: true},
		{NodeID: 1, InboundTag: "trojan-8443", Protocol: "trojan", Transport: "tcp", Security: "tls", Port: closedPort1474(t), SNI: "example.com", Enabled: true},
		{NodeID: 1, InboundTag: "hy2-443", Protocol: "hysteria2", Transport: "quic", Security: "tls", Port: 443, SNI: "example.com", Enabled: true},
		{NodeID: 1, InboundTag: "ss-8388", Protocol: "shadowsocks", Transport: "tcp", Security: "none", Port: 8388, Enabled: true},
	}}
	r := probeBackendTLSOne(n)
	if r == nil {
		t.Fatal("有可探入站时应返回探活结果")
	}
	if len(r.Inbounds) != 2 {
		t.Fatalf("应只探 2 条 TCP＋TLS 入站，实际 %d 条：%+v", len(r.Inbounds), r.Inbounds)
	}
	if !r.Inbounds[0].OK || r.Inbounds[0].Tag != "reality-443" {
		t.Fatalf("REALITY 入站对真 TLS 服务器应握手成功：%+v", r.Inbounds[0])
	}
	if r.Inbounds[1].OK || r.Inbounds[1].Tag != "trojan-8443" || r.Inbounds[1].Error == "" {
		t.Fatalf("闭端口的 Trojan 入站应握手失败且带原因：%+v", r.Inbounds[1])
	}
}

// TestTLSProbeAlertOnlyWhenOnline1474 TLS 告警只在节点在线时发：节点已
// 离线时握手失败不另发（离线告警已覆盖）；在线节点握手失败发 1 条，
// 恢复后报恢复。
func TestTLSProbeAlertOnlyWhenOnline1474(t *testing.T) {
	s := newTestServer1350(t)
	got := captureTelegram140(t)
	enableTelegram140(s)
	now := time.Now()
	closed := closedPort1474(t)
	offline := &BackendNode{ID: 1, Name: "离线节点", Address: "127.0.0.1",
		LastTrafficAt: now.Add(-200 * time.Second).Unix(),
		Inbounds:      []NodeInbound{{NodeID: 1, InboundTag: "reality-443", Protocol: "vless", Transport: "reality", Security: "reality", Port: closed, SNI: "example.com", Enabled: true}}}
	online := &BackendNode{ID: 2, Name: "在线节点", Address: "127.0.0.1",
		LastTrafficAt: now.Unix(), HealthAt: now.Unix(), HealthXrayRunning: true,
		Inbounds: []NodeInbound{{NodeID: 2, InboundTag: "reality-443", Protocol: "vless", Transport: "reality", Security: "reality", Port: closed, SNI: "example.com", Enabled: true}}}
	addBackendNodes1474(t, s, offline, online)
	s.probeBackendTLSRound()
	if len(*got) != 1 {
		t.Fatalf("只应发 1 条（在线节点的 TLS 失败），实际 %d 条：%v", len(*got), *got)
	}
	if !strings.Contains((*got)[0], "TLS 探活失败") || !strings.Contains((*got)[0], "在线节点") {
		t.Fatalf("应是在线节点的 TLS 探活失败：%s", (*got)[0])
	}
	// 恢复：握手桩成成功，再跑一轮报恢复；离线节点那条仍不发。
	orig := backendTLSDial
	backendTLSDial = func(addr, sni string) error { return nil }
	t.Cleanup(func() { backendTLSDial = orig })
	s.probeBackendTLSRound()
	if len(*got) != 2 || !strings.Contains((*got)[1], "TLS 探活恢复") {
		t.Fatalf("握手恢复后应发 1 条 TLS 探活恢复，实际 %v", *got)
	}
	ents := auditEntries1474(t, s, "TLS 探活")
	if len(ents) != 2 {
		t.Fatalf("应记 2 条 TLS 探活审计（失败＋恢复），实际 %+v", ents)
	}
}

// TestBackendTLSView1474 节点健康视图带最近一次探活摘要；没探过的不带。
func TestBackendTLSView1474(t *testing.T) {
	s := newTestServer1350(t)
	n := backendNode1474(1, "测试机", time.Now().Unix(), time.Now().Unix(), true)
	m := s.nodeBackendHealthMapWithTLS(n, time.Now())
	if _, ok := m["tls_probe"]; ok {
		t.Fatalf("没探过时健康视图不应带 tls_probe：%v", m)
	}
	s.backendTLS.set("1", &tlsProbeNodeResult{
		NodeID: 1, NodeName: "测试机", CheckedAt: "2027-02-01T10:00:00Z",
		Inbounds: []tlsProbeInboundResult{
			{Tag: "reality-443", Target: "127.0.0.1:443", OK: true, Ms: 12},
			{Tag: "trojan-8443", Target: "127.0.0.1:8443", OK: false, Error: "connection refused", Ms: 1},
		},
	})
	m = s.nodeBackendHealthMapWithTLS(n, time.Now())
	v, ok := m["tls_probe"].(map[string]any)
	if !ok {
		t.Fatalf("探过后健康视图应带 tls_probe：%v", m)
	}
	if v["ok"] != false || v["failed"] != 1 || v["inbounds"] != 2 || v["checked_at"] != "2027-02-01T10:00:00Z" {
		t.Fatalf("tls_probe 摘要不对：%v", v)
	}
}

// TestProbeBackendTLSNoProbeable1474 没有可探入站的节点不记结果。
func TestProbeBackendTLSNoProbeable1474(t *testing.T) {
	n := &BackendNode{ID: 1, Name: "纯 HY2 节点", Address: "127.0.0.1", Inbounds: []NodeInbound{
		{NodeID: 1, InboundTag: "hy2-443", Protocol: "hysteria2", Transport: "quic", Security: "tls", Port: 443, SNI: "example.com", Enabled: true},
	}}
	if r := probeBackendTLSOne(n); r != nil {
		t.Fatalf("没有可探入站时应返回 nil，实际 %+v", r)
	}
	empty := &BackendNode{ID: 2, Name: "没地址", Address: "", Inbounds: []NodeInbound{
		{NodeID: 2, InboundTag: "reality-443", Protocol: "vless", Transport: "reality", Security: "reality", Port: 443, SNI: "example.com", Enabled: true},
	}}
	if r := probeBackendTLSOne(empty); r != nil {
		t.Fatalf("没填地址时应返回 nil，实际 %+v", r)
	}
}
