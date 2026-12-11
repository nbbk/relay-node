package main

// ---------- v1.4.75：0.1.15 上报 400 回归＋节点日志查看器（⑥）＋内存看门狗设置卡（⑧） ----------

import (
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestVersion1475 版本号与 VERSION 文件都是 1.4.75（1.4.76 起断言同步到
// 1.4.76；CHANGELOG 的 v1.4.75 一节仍由 TestChangelog1475 覆盖）。
func TestVersion1475(t *testing.T) {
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

// TestChangelog1475 CHANGELOG 有 v1.4.75 一节（置顶，在 v1.4.74 之上），
// 写明 400、看门狗、节点日志、0.1.15、Telegram。
func TestChangelog1475(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.75") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.75 一节")
	}
	if strings.Index(s, "### v1.4.75") > strings.Index(s, "### v1.4.74") {
		t.Fatal("CHANGELOG.md 里 v1.4.75 一节应在 v1.4.74 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.75"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"400", "看门狗", "节点日志", "0.1.15", "Telegram"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.75 一节应提到：%s", want)
		}
	}
}

// TestTutorialVersion1475 仓库教程的版本现状句是 1.4.75（1.4.76 起同步到 1.4.76）。
func TestTutorialVersion1475(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.103")
	}
}

// TestVersionAssertions1475 旧版写死版本断言已同步到 1.4.75：
// panel/*_test.go 里不应再有旧版号的写死版本比较（Version !=／==），
// 也不应再有旧版号的教程版本现状句断言。
// 旧版号字面量拆开写，免得本文件自己含旧版号；报错信息里的旧版号
// （历史注释／旧测试的失败文案）不算没同步，只查断言本身。
// 例外：panel_1474_test.go 的 TestChangelog1474 仍在断言 v1.4.74 一节
// 存在（那是上一版的 CHANGELOG 测试，不是版本断言），不算。
func TestVersionAssertions1475(t *testing.T) {
	old := "1.4." + "74"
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
				t.Fatalf("%s 里还有旧版号 %s 的写死版本比较，没同步到 1.4.75：%s", e.Name(), old, strings.TrimSpace(ln))
			}
			if strings.Contains(ln, "面板版本现状以 **"+old+"** 为准") {
				t.Fatalf("%s 里还有旧版号 %s 的教程版本断言，没同步到 1.4.75：%s", e.Name(), old, strings.TrimSpace(ln))
			}
		}
	}
	if n == 0 {
		t.Fatal("panel 目录下应有 *_test.go")
	}
}

// ---------- ③ 0.1.15 上报 400 回归 ----------

// trafficBody0151475 拼一发 0.1.15 形状的上报：health 里带 6 个新字段
// （xray_mem_mb／singbox_mem_mb／watchdog_restarts_*／watchdog_alert／
// logs）。2026-12-05 线上故障：1.4.74 的 nodeTrafficHealth 缺这 6 个
// 字段，decodeJSON 全局 DisallowUnknownFields 让整单 400。
func trafficBody0151475(windowStart, windowEnd int, alert string) string {
	alertJSON, _ := json.Marshal(alert)
	return `{"node_id":1,"window_start":` + itoa1400(int64(windowStart)) + `,"window_end":` + itoa1400(int64(windowEnd)) + `,"users":[],"inbounds":[],"online":[],"health":{"agent_version":"0.1.15","xray_version":"26.11.9","xray_running":true,"xray_restarts":0,"singbox_running":true,"singbox_restarts":1,"config_version":3,"last_error":"","cpu_percent":3.2,"mem_mb":210,"xray_mem_mb":48.5,"singbox_mem_mb":22.25,"watchdog_restarts_xray":1,"watchdog_restarts_singbox":0,"watchdog_alert":` + string(alertJSON) + `,"logs":{"xray":["2026-12-05T00:00:00Z [Warning] something failed"],"sing-box":[]}}}`
}

// backendHealth1475 读节点详情里的 backend_health。
func backendHealth1475(t *testing.T, h http.Handler, cookie string) map[string]any {
	t.Helper()
	code, body := authed1400(t, h, cookie, "GET", "/api/v1/nodes/1", "")
	if code != 200 {
		t.Fatalf("节点详情应 200，实际 %d：%s", code, body)
	}
	return respMap1400(t, body)["backend_health"].(map[string]any)
}

// TestTrafficNewFields0151475 带 6 个新字段的 0.1.15 上报不再 400，
// 且 6 个字段都落盘、详情里能读到。
func TestTrafficNewFields0151475(t *testing.T) {
	s, h, cookie, cert := setupTrafficNode1404(t)
	if code, body := postTraffic1404(t, h, cert, trafficBody0151475(1000, 1060, "")); code != 200 {
		t.Fatalf("0.1.15 上报应 200（不再 400），实际 %d：%s", code, body)
	}
	bh := backendHealth1475(t, h, cookie)
	if bh["xray_mem_mb"] != float64(48.5) || bh["singbox_mem_mb"] != float64(22.25) {
		t.Fatalf("每核心内存应落盘 48.5／22.25：%v", bh)
	}
	if bh["watchdog_restarts_xray"] != float64(1) || bh["watchdog_restarts_singbox"] != float64(0) {
		t.Fatalf("看门狗重启次数应落盘 1／0：%v", bh)
	}
	logs, ok := bh["logs"].(map[string]any)
	if !ok {
		t.Fatalf("详情里应有 logs：%v", bh)
	}
	xrayLines, _ := logs["xray"].([]any)
	if len(xrayLines) != 1 || !strings.Contains(xrayLines[0].(string), "something failed") {
		t.Fatalf("xray 错误行应落盘 1 行：%v", logs)
	}
	if bh["logs_at"] == "" {
		t.Fatalf("logs_at 应有最后上报时间：%v", bh)
	}
	// 存量字段也进 nodes.json（直接读 store，不只走接口视图）。
	n := s.nodes.getNode(1)
	if n.HealthXrayMemMB != 48.5 || n.HealthSingboxMemMB != 22.25 || n.HealthWatchdogRestartsXray != 1 {
		t.Fatalf("store 里看门狗字段不对：%+v", n)
	}
	if len(n.HealthLogs["xray"]) != 1 {
		t.Fatalf("store 里 HealthLogs 不对：%v", n.HealthLogs)
	}
}

// TestTrafficOldAgentStillOK1475 老 agent 上报（无 6 个新字段）照常通过。
func TestTrafficOldAgentStillOK1475(t *testing.T) {
	_, h, _, cert := setupTrafficNode1404(t)
	if code, body := postTraffic1404(t, h, cert, trafficBody1404(1, `[]`)); code != 200 {
		t.Fatalf("老 agent 上报应 200，实际 %d：%s", code, body)
	}
}

// TestWatchdogAlertTelegram1475 看门狗停手告警：新告警发 Telegram＋
// 记审计；重复内容不重发；告警清除发恢复提醒。
func TestWatchdogAlertTelegram1475(t *testing.T) {
	s, h, _, cert := setupTrafficNode1404(t)
	got := captureTelegram140(t)
	enableTelegram140(s)
	alert := "watchdog stopped: xray restarted 3 times in the last hour; auto-restart paused until the oldest restart ages out"
	if code, body := postTraffic1404(t, h, cert, trafficBody0151475(1000, 1060, alert)); code != 200 {
		t.Fatalf("带告警的上报应 200，实际 %d：%s", code, body)
	}
	if len(*got) != 1 {
		t.Fatalf("新告警应只发 1 条 Telegram，实际 %d 条：%v", len(*got), *got)
	}
	if !strings.Contains((*got)[0], "内存看门狗告警") || !strings.Contains((*got)[0], alert) {
		t.Fatalf("Telegram 应带节点名与告警原文，实际：%s", (*got)[0])
	}
	ents := auditEntries1474(t, s, "内存看门狗")
	if len(ents) != 1 || ents[0].Result != "告警" {
		t.Fatalf("应记 1 条“内存看门狗／告警”审计，实际 %+v", ents)
	}
	// 同一告警再报一次（新窗口）：不重发、不重记。
	if code, _ := postTraffic1404(t, h, cert, trafficBody0151475(1060, 1120, alert)); code != 200 {
		t.Fatalf("重复告警上报应 200，实际 %d", code)
	}
	if len(*got) != 1 {
		t.Fatalf("重复告警不应重发 Telegram，实际 %d 条：%v", len(*got), *got)
	}
	if len(auditEntries1474(t, s, "内存看门狗")) != 1 {
		t.Fatalf("重复告警不应重记审计")
	}
	// 告警清除：发恢复提醒＋记恢复审计。
	if code, _ := postTraffic1404(t, h, cert, trafficBody0151475(1120, 1180, "")); code != 200 {
		t.Fatalf("告警清除上报应 200，实际 %d", code)
	}
	if len(*got) != 2 || !strings.Contains((*got)[1], "内存看门狗恢复") {
		t.Fatalf("告警清除应发 1 条恢复提醒，实际 %v", *got)
	}
	ents = auditEntries1474(t, s, "内存看门狗")
	// readAuditPage 按时间倒序：最新一条在前。
	if len(ents) != 2 || ents[0].Result != "恢复" || ents[1].Result != "告警" {
		t.Fatalf("应有 2 条审计（最新恢复、之前告警），实际 %+v", ents)
	}
}

// ---------- ⑧ 看门狗设置 ----------

// TestWatchdogApplyDefaults1475 老 config.json 缺 watchdog 一节时
// 按默认补（开、35%、3 次）；存过的值不动。
func TestWatchdogApplyDefaults1475(t *testing.T) {
	c := WatchdogCfg{}
	c.applyDefaults()
	if c != (WatchdogCfg{Enabled: true, ThresholdPercent: 35, Consecutive: 3}) {
		t.Fatalf("空配置应补默认开／35／3，实际 %+v", c)
	}
	c = WatchdogCfg{Enabled: false, ThresholdPercent: 50, Consecutive: 5}
	c.applyDefaults()
	if c != (WatchdogCfg{Enabled: false, ThresholdPercent: 50, Consecutive: 5}) {
		t.Fatalf("存过的值（关／50／5）不应动，实际 %+v", c)
	}
	c = WatchdogCfg{ThresholdPercent: 0, Consecutive: 0}
	c.applyDefaults()
	if !c.Enabled || c.ThresholdPercent != 35 || c.Consecutive != 3 {
		t.Fatalf("阈值与次数全 0 时应整节按默认补，实际 %+v", c)
	}
}

// watchdogSettings1475 读设置接口里的 watchdog 一节。
func watchdogSettings1475(t *testing.T, h http.Handler, cookie string) map[string]any {
	t.Helper()
	code, body := authed1400(t, h, cookie, "GET", "/api/v1/settings", "")
	if code != 200 {
		t.Fatalf("设置接口应 200，实际 %d：%s", code, body)
	}
	wd, ok := respMap1400(t, body)["watchdog"].(map[string]any)
	if !ok {
		t.Fatalf("设置接口应回 watchdog 一节：%s", body)
	}
	return wd
}

// TestWatchdogSettingsAPI1475 设置接口：默认开／35／3；保存成功记审计；
// 阈值 10–90 外、次数 1–10 外回 400。
func TestWatchdogSettingsAPI1475(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	wd := watchdogSettings1475(t, h, cookie)
	if wd["enabled"] != true || wd["threshold_percent"] != float64(35) || wd["consecutive"] != float64(3) {
		t.Fatalf("新装面板看门狗默认应为开／35／3：%v", wd)
	}
	code, body := authed1400(t, h, cookie, "POST", "/api/v1/settings/watchdog", `{"enabled":false,"threshold_percent":50,"consecutive":5}`)
	if code != 200 {
		t.Fatalf("保存看门狗设置应 200，实际 %d：%s", code, body)
	}
	wd = watchdogSettings1475(t, h, cookie)
	if wd["enabled"] != false || wd["threshold_percent"] != float64(50) || wd["consecutive"] != float64(5) {
		t.Fatalf("保存后应回显关／50／5：%v", wd)
	}
	ents := auditEntries1474(t, s, "改内存看门狗")
	if len(ents) != 1 || ents[0].Result != "成功" {
		t.Fatalf("应记 1 条“改内存看门狗／成功”审计，实际 %+v", ents)
	}
	for _, bad := range []string{
		`{"enabled":true,"threshold_percent":5,"consecutive":3}`,
		`{"enabled":true,"threshold_percent":91,"consecutive":3}`,
		`{"enabled":true,"threshold_percent":35,"consecutive":0}`,
		`{"enabled":true,"threshold_percent":35,"consecutive":11}`,
	} {
		if code, body := authed1400(t, h, cookie, "POST", "/api/v1/settings/watchdog", bad); code != 400 {
			t.Fatalf("越界值 %s 应 400，实际 %d：%s", bad, code, body)
		}
	}
	// 越界保存失败后，存量值不动。
	wd = watchdogSettings1475(t, h, cookie)
	if wd["threshold_percent"] != float64(50) || wd["consecutive"] != float64(5) {
		t.Fatalf("越界保存失败后值应保留关／50／5：%v", wd)
	}
}

// configDocWatchdog1475 拉一次配置文档，读三个看门狗下发字段。
func configDocWatchdog1475(t *testing.T, h http.Handler, cert *x509.Certificate) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, configReq1400(cert))
	if rec.Code != 200 {
		t.Fatalf("拉配置应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	return respMap1400(t, rec.Body.String())
}

// TestWatchdogConfigDoc1475 配置文档下发含三个看门狗字段；改完设置
// 后下次拉取即变（ETag 一变必回 200，不用重启 agent）。
func TestWatchdogConfigDoc1475(t *testing.T) {
	_, h, cookie, cert := setupTrafficNode1404(t)
	doc := configDocWatchdog1475(t, h, cert)
	if doc["watchdog_enabled"] != true || doc["watchdog_threshold_percent"] != float64(35) || doc["watchdog_consecutive"] != float64(3) {
		t.Fatalf("配置文档默认应下发开／35／3：%v", doc)
	}
	code, body := authed1400(t, h, cookie, "POST", "/api/v1/settings/watchdog", `{"enabled":false,"threshold_percent":60,"consecutive":2}`)
	if code != 200 {
		t.Fatalf("保存看门狗设置应 200，实际 %d：%s", code, body)
	}
	doc = configDocWatchdog1475(t, h, cert)
	if doc["watchdog_enabled"] != false || doc["watchdog_threshold_percent"] != float64(60) || doc["watchdog_consecutive"] != float64(2) {
		t.Fatalf("改完设置后配置文档应下发关／60／2：%v", doc)
	}
}
