package main

// ---------- v1.4.70：备份/恢复审计 10 个缺口 ----------

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVersion1470 版本号与 VERSION 文件都是 1.4.70。
func TestVersion1470(t *testing.T) {
	if Version != "1.4.102" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.102" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1470 CHANGELOG 有 v1.4.70 一节，写明备份 10 缺口。
func TestChangelog1470(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.70") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.70 一节")
	}
	// 只查 v1.4.70 这一节（到下一节为止），免得旧节里的词蒙混过关。
	// 下一节用通用标记找，不写旧版号字面量，免得本文件自己含旧版号。
	sec := s[strings.Index(s, "### v1.4.70"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"下载", "节点证书", "totp_enabled", "中转倍率", "DNS-01", "备份"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.70 一节应提到：%s", want)
		}
	}
}

// TestTutorialVersion1470 仓库教程的版本现状句是 1.4.70。
func TestTutorialVersion1470(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.102** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.70")
	}
}

// setupBackupSource1470 在 setupMigrationSource1329 的源面板上再加
// 1.4.70 缺口要用的字段：节点证书（元数据＋文件）、DNS 凭证、TOTP 开关、
// 中转倍率、目标 agent 版本、档位、集中用户、流量窗口去重表、落地流量库。
func setupBackupSource1470(t *testing.T) (*Server, string) {
	t.Helper()
	src, userTok, _ := setupMigrationSource1329(t)
	// 节点证书（缺口 3）：元数据＋文件各一份。
	src.nodes.mu.Lock()
	src.nodes.data.NodeCerts = []NodeCert{{Ref: 1, Domain: "node.example.com", Provider: "aliyun", IssuedAt: 1790000000, ExpiresAt: 1798000000}}
	if err := src.nodes.saveLocked(); err != nil {
		src.nodes.mu.Unlock()
		t.Fatal(err)
	}
	src.nodes.mu.Unlock()
	certPem := "-----BEGIN CERTIFICATE-----\nZmFrZS1ub2RlLWNlcnQtMTQ3MA==\n-----END CERTIFICATE-----\n"
	keyPem := "-----BEGIN PRIVATE KEY-----\nZmFrZS1ub2RlLWtleS0xNDcw\n-----END PRIVATE KEY-----\n"
	_ = os.MkdirAll(filepath.Join(src.env.PanelHome, "certs"), 0o700)
	if err := os.WriteFile(filepath.Join(src.env.PanelHome, "certs", "node-1.crt"), []byte(certPem), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src.env.PanelHome, "certs", "node-1.key"), []byte(keyPem), 0o600); err != nil {
		t.Fatal(err)
	}
	// DNS-01 服务商凭证（缺口 4）与 TOTP 开关（缺口 5）。
	src.cfg.DNSProvider = "aliyun"
	src.cfg.AliyunAccessKeyID = "test-akid-1470"
	src.cfg.AliyunAccessKeySecret = "test-aksecret-1470"
	src.cfg.DNSPodToken = "test-dnspod-token-1470"
	src.cfg.TOTPEnabled = true
	// 中转倍率（缺口 6）与目标 agent 版本（缺口 7）。
	src.cfg.RelayMultiplier = 2.5
	src.cfg.TargetAgentVersion = "0.1.14"
	src.cfg.TargetAgentAssets = map[string]TargetAgentAsset{
		"linux-amd64": {URL: "https://example.com/agent-amd64", SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		"linux-arm64": {URL: "https://example.com/agent-arm64", SHA256: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
	}
	// 档位（缺口 2 的 plans 项）与集中用户（缺口 9）。
	src.cfg.Plans = []Plan{{ID: "plan-1470", Name: "测试档位", TrafficLimitBytes: 200 * 1024 * 1024, TrafficLimitMode: "total"}}
	src.cfg.CentralUsers = map[string][]nodeUser{"203.0.113.1": {{UserID: "subuser:su-1", Kind: "subuser", ID: "su-1", Name: "小明"}}}
	if err := src.saveConfig(); err != nil {
		t.Fatal(err)
	}
	// 流量窗口去重表（缺口 8）与落地流量库（缺口 2 的 traffic 项）。
	seen := map[string]int64{"1:1790000000:1790000060": 1790000060}
	seenB, _ := json.MarshalIndent(seen, "", "  ")
	if err := os.WriteFile(filepath.Join(src.env.PanelHome, "node_traffic_seen.json"), seenB, 0o600); err != nil {
		t.Fatal(err)
	}
	src.nodeTrafficSeen.mu.Lock()
	src.nodeTrafficSeen.load()
	src.nodeTrafficSeen.mu.Unlock()
	traffic := map[string]*landingTraffic{"203.0.113.1": {UpTotal: 111, DownTotal: 222}}
	trafficB, _ := json.MarshalIndent(traffic, "", "  ")
	if err := os.WriteFile(filepath.Join(src.env.PanelHome, "traffic.json"), trafficB, 0o600); err != nil {
		t.Fatal(err)
	}
	src.traffic.mu.Lock()
	src.traffic.load()
	src.traffic.mu.Unlock()
	return src, userTok
}

// restoreBackup1470 把源面板的备份恢复到全新空面板，返回目标面板。
func restoreBackup1470(t *testing.T, src *Server) *Server {
	t.Helper()
	p := backupPayload1329(t, src)
	dst := newTestSubServer(t)
	warn, fail := dst.applyImportPayload(p, importApplyOpts{
		preBackupLabel: "测试恢复前备份", auditAction: "测试恢复", auditDetail: "1.4.70 缺口恢复测试",
		restartWarnPrefix: "导入成功，但重启失败：", verifyWarnPrefix: "", user: "test",
		migrationPassphrase: testMigrationPassphrase,
	})
	if fail != nil {
		t.Fatalf("恢复应成功，实际失败：%v", fail)
	}
	_ = warn
	return dst
}

// TestScheduledBackupDownload1470 缺口 1：定时备份有下载入口。
// 下载回来的就是备份文件原文；坏 id 与未登录分别 404／401。
func TestScheduledBackupDownload1470(t *testing.T) {
	s := newTestSubServer(t)
	id, err := s.runScheduledBackup("测试下载")
	if err != nil {
		t.Fatalf("立即备份失败：%v", err)
	}
	h := s.routes()
	cookie := loginCookie144(t, h)

	get := func(target, ck string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", target, nil)
		if ck != "" {
			req.Header.Set("Cookie", ck)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	rec := get("/api/v1/scheduled-backups/"+id+"/download", cookie)
	if rec.Code != 200 {
		t.Fatalf("下载应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, id+".json") {
		t.Fatalf("下载文件名应是 %s.json，实际 Content-Disposition=%q", id, cd)
	}
	want, err := os.ReadFile(filepath.Join(s.env.PanelHome, "scheduled-backups", id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Body.String() != string(want) {
		t.Fatalf("下载内容应与备份文件原文一致，实际长度 %d，文件长度 %d", rec.Body.Len(), len(want))
	}
	// 坏 id → 404；未登录 → 401。
	if rec := get("/api/v1/scheduled-backups/not-a-backup/download", cookie); rec.Code != 404 {
		t.Fatalf("坏 id 下载应 404，实际 %d", rec.Code)
	}
	if rec := get("/api/v1/scheduled-backups/"+id+"/download", ""); rec.Code != 401 {
		t.Fatalf("未登录下载应 401，实际 %d", rec.Code)
	}
}

// TestManualExportFull1470 缺口 2：手动导出与定时备份同一全量口径，
// 含订阅用户／独立合并订阅／档位／流量库，kind 标 manual。
func TestManualExportFull1470(t *testing.T) {
	src, _ := setupBackupSource1470(t)
	rec := callJSON130(t, src.handleExport, "GET", "/api/v1/export", "")
	if rec.Code != 200 {
		t.Fatalf("导出应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("导出响应不是 JSON：%v", err)
	}
	if m["kind"] != "manual" {
		t.Fatalf("手动导出 kind 应是 manual，实际 %v", m["kind"])
	}
	for _, k := range []string{"sub_users", "independent_merged_subs", "plans", "traffic"} {
		v, ok := m[k]
		if !ok {
			t.Fatalf("手动导出应含 %s", k)
		}
		if arr, isArr := v.([]any); isArr && len(arr) == 0 {
			t.Fatalf("手动导出里的 %s 不应是空数组", k)
		}
		if mp, isMap := v.(map[string]any); isMap && len(mp) == 0 {
			t.Fatalf("手动导出里的 %s 不应是空对象", k)
		}
	}
	// 订阅用户与档位内容对得上源面板。
	subs, _ := m["sub_users"].([]any)
	if len(subs) != 1 || subs[0].(map[string]any)["id"] != "su-1" {
		t.Fatalf("手动导出应有订阅用户 su-1，实际 %v", m["sub_users"])
	}
	plans, _ := m["plans"].([]any)
	if len(plans) != 1 || plans[0].(map[string]any)["id"] != "plan-1470" {
		t.Fatalf("手动导出应有档位 plan-1470，实际 %v", m["plans"])
	}
}

// TestNodeCertsBackup1470 缺口 3：节点证书文件进备份、恢复时写回。
func TestNodeCertsBackup1470(t *testing.T) {
	src, _ := setupBackupSource1470(t)
	data := src.exportData()
	raw, _ := json.Marshal(data)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	certs, ok := m["node_certs"].([]any)
	if !ok || len(certs) != 1 {
		t.Fatalf("备份应有 1 张节点证书，实际 %v", m["node_certs"])
	}
	c := certs[0].(map[string]any)
	if c["ref"] != float64(1) || !strings.Contains(c["crt"].(string), "ZmFrZS1ub2RlLWNlcnQtMTQ3MA==") || !strings.Contains(c["key"].(string), "ZmFrZS1ub2RlLWtleS0xNDcw") {
		t.Fatalf("节点证书内容不对：%v", c)
	}
	dst := restoreBackup1470(t, src)
	crtB, err := os.ReadFile(filepath.Join(dst.env.PanelHome, "certs", "node-1.crt"))
	if err != nil {
		t.Fatalf("恢复后 node-1.crt 应存在：%v", err)
	}
	if !strings.Contains(string(crtB), "ZmFrZS1ub2RlLWNlcnQtMTQ3MA==") {
		t.Fatalf("恢复后 node-1.crt 内容不对：%s", crtB)
	}
	keyB, err := os.ReadFile(filepath.Join(dst.env.PanelHome, "certs", "node-1.key"))
	if err != nil {
		t.Fatalf("恢复后 node-1.key 应存在：%v", err)
	}
	if !strings.Contains(string(keyB), "ZmFrZS1ub2RlLWtleS0xNDcw") {
		t.Fatalf("恢复后 node-1.key 内容不对：%s", keyB)
	}
}

// TestDNSCredentialsEnvelope1470 缺口 4：DNS-01 服务商凭证进迁移信封，
// 恢复后能用；信封解不开时不写盘（口径与 CloudflareToken 一致）。
func TestDNSCredentialsEnvelope1470(t *testing.T) {
	src, _ := setupBackupSource1470(t)
	enc, err := src.buildMigrationEnvelope()
	if err != nil {
		t.Fatalf("建迁移信封失败：%v", err)
	}
	env, ferr := src.decryptMigrationEnvelope(importPayload{MigrationEnc: enc}, testMigrationPassphrase)
	if ferr != nil {
		t.Fatalf("解迁移信封失败：%v", ferr)
	}
	if env.DNSCredentials.AliyunAccessKeyID != "test-akid-1470" || env.DNSCredentials.AliyunAccessKeySecret != "test-aksecret-1470" {
		t.Fatalf("信封里 Aliyun 凭证不对：%+v", env.DNSCredentials)
	}
	if env.DNSCredentials.DNSPodToken != "test-dnspod-token-1470" || env.DNSCredentials.DNSProvider != "aliyun" {
		t.Fatalf("信封里 DNSPod／provider 不对：%+v", env.DNSCredentials)
	}
	// 备份正文里不应出现明文 DNS 凭证（只进加密信封）。
	raw, _ := json.Marshal(src.exportData())
	for _, bad := range []string{"test-akid-1470", "test-aksecret-1470", "test-dnspod-token-1470"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("备份正文里不应出现 DNS 凭证明文 %q", bad)
		}
	}
	dst := restoreBackup1470(t, src)
	if dst.cfg.DNSProvider != "aliyun" || dst.cfg.AliyunAccessKeyID != "test-akid-1470" || dst.cfg.AliyunAccessKeySecret != "test-aksecret-1470" || dst.cfg.DNSPodToken != "test-dnspod-token-1470" {
		t.Fatalf("DNS 凭证应随信封恢复，实际 provider=%q aliyun=%q dnspod=%q", dst.cfg.DNSProvider, dst.cfg.AliyunAccessKeyID, dst.cfg.DNSPodToken)
	}
}

// TestTOTPEnabledRestore1470 缺口 5：TOTP 开关随信封恢复；恢复后仅凭
// 密码登录应被 TOTP 拦住（返回 need_totp，不发会话）。
func TestTOTPEnabledRestore1470(t *testing.T) {
	src := newTestSubServer(t)
	setMigrationPassphrase1329(t, src, testMigrationPassphrase)
	src.cfg.TOTPEnabled = true
	src.cfg.TOTPSecret = "JBSWY3DPEHPK3PXP"
	src.cfg.TOTPBackupCodes = []string{"backup-code-hash-1"}
	if err := os.WriteFile(filepath.Join(src.env.RealmDir, "config.toml"), []byte("[[endpoints]]\nlisten = \"0.0.0.0:24443\"\nremote = \"203.0.113.1:24443\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := src.saveConfig(); err != nil {
		t.Fatal(err)
	}
	dst := restoreBackup1470(t, src)
	if !dst.cfg.TOTPEnabled {
		t.Fatal("恢复后 TOTPEnabled 应是 true")
	}
	if dst.cfg.TOTPSecret != "JBSWY3DPEHPK3PXP" {
		t.Fatal("恢复后 TOTPSecret 应在")
	}
	h := dst.routes()
	req := httptest.NewRequest("POST", "/api/v1/login", strings.NewReader(`{"username":"admin","password":"test-password-123"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "need_totp") {
		t.Fatalf("仅凭密码登录应返回 need_totp：code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Set-Cookie") != "" {
		t.Fatal("need_totp 时不应发会话 cookie")
	}
}

// TestRelayMultiplierBackup1470 缺口 6：中转倍率进备份白名单并恢复。
func TestRelayMultiplierBackup1470(t *testing.T) {
	src, _ := setupBackupSource1470(t)
	raw, _ := json.Marshal(src.exportData())
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	pc, _ := m["panel_config"].(map[string]any)
	if pc["relay_multiplier"] != float64(2.5) {
		t.Fatalf("备份 panel_config 里 relay_multiplier 应是 2.5，实际 %v", pc["relay_multiplier"])
	}
	dst := restoreBackup1470(t, src)
	if dst.cfg.RelayMultiplier != 2.5 {
		t.Fatalf("恢复后中转倍率应是 2.5，实际 %v", dst.cfg.RelayMultiplier)
	}
}

// TestTargetAgentVersionBackup1470 缺口 7：目标 agent 版本进备份白名单并恢复。
func TestTargetAgentVersionBackup1470(t *testing.T) {
	src, _ := setupBackupSource1470(t)
	raw, _ := json.Marshal(src.exportData())
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	pc, _ := m["panel_config"].(map[string]any)
	if pc["target_agent_version"] != "0.1.14" {
		t.Fatalf("备份 panel_config 里 target_agent_version 应是 0.1.14，实际 %v", pc["target_agent_version"])
	}
	dst := restoreBackup1470(t, src)
	if dst.cfg.TargetAgentVersion != "0.1.14" {
		t.Fatalf("恢复后目标 agent 版本应是 0.1.14，实际 %q", dst.cfg.TargetAgentVersion)
	}
	assets := dst.cfg.TargetAgentAssets
	if len(assets) != 2 || assets["linux-amd64"].URL != "https://example.com/agent-amd64" || assets["linux-arm64"].SHA256 != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
		t.Fatalf("恢复后目标 agent 资产不对：%+v", assets)
	}
}

// TestNodeTrafficSeenBackup1470 缺口 8：流量窗口去重表进备份并恢复。
func TestNodeTrafficSeenBackup1470(t *testing.T) {
	src, _ := setupBackupSource1470(t)
	raw, _ := json.Marshal(src.exportData())
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	seen, ok := m["node_traffic_seen"].(map[string]any)
	if !ok || seen["1:1790000000:1790000060"] != float64(1790000060) {
		t.Fatalf("备份应含 node_traffic_seen，实际 %v", m["node_traffic_seen"])
	}
	dst := restoreBackup1470(t, src)
	b, err := os.ReadFile(filepath.Join(dst.env.PanelHome, "node_traffic_seen.json"))
	if err != nil {
		t.Fatalf("恢复后 node_traffic_seen.json 应存在：%v", err)
	}
	var back map[string]int64
	if err := json.Unmarshal(b, &back); err != nil || back["1:1790000000:1790000060"] != 1790000060 {
		t.Fatalf("恢复后去重表内容不对：%s", b)
	}
}

// TestCentralUsersBackup1470 缺口 9：集中用户进备份并恢复。
func TestCentralUsersBackup1470(t *testing.T) {
	src, _ := setupBackupSource1470(t)
	raw, _ := json.Marshal(src.exportData())
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	cu, ok := m["central_users"].(map[string]any)
	if !ok {
		t.Fatalf("备份应含 central_users，实际缺失")
	}
	rows, _ := cu["203.0.113.1"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["id"] != "su-1" {
		t.Fatalf("备份里的集中用户不对：%v", cu)
	}
	dst := restoreBackup1470(t, src)
	got := dst.cfg.CentralUsers["203.0.113.1"]
	if len(got) != 1 || got[0].ID != "su-1" || got[0].Name != "小明" {
		t.Fatalf("恢复后集中用户不对：%+v", dst.cfg.CentralUsers)
	}
}

// stubRestartFail1470 把 restartRealmImpl 换成必失败桩（缺口 10 测试用）。
func stubRestartFail1470(t *testing.T) {
	t.Helper()
	old := restartRealmImpl
	restartRealmImpl = func(s *Server) error { return fmt.Errorf("fake restart failure 1470") }
	t.Cleanup(func() { restartRealmImpl = old })
}

// TestImportWarnOkTrue1470 缺口 10：导入成功、但重启 realm 失败时，
// 响应应是 ok:true 带 warn，不再是 ok:false。
func TestImportWarnOkTrue1470(t *testing.T) {
	src, _ := setupBackupSource1470(t)
	p := backupPayload1329(t, src)
	p.Passphrase = testMigrationPassphrase
	body, _ := json.Marshal(p)

	dst := newTestSubServer(t)
	// 目标面板订阅路径与源面板一致（x9f2），免得导入后触发面板自重启。
	dst.cfg.SubPath = "x9f2"
	if err := dst.saveConfig(); err != nil {
		t.Fatal(err)
	}
	stubRestartFail1470(t)
	h := dst.routes()
	cookie := loginCookie144(t, h)
	code, resp := postJSON144(t, h, cookie, "/api/v1/import", string(body))
	if code != 200 {
		t.Fatalf("导入应 200，实际 %d：%v", code, resp)
	}
	if resp["ok"] != true {
		t.Fatalf("导入成功时 ok 应是 true，实际 %v", resp)
	}
	warn, _ := resp["warn"].(string)
	if !strings.Contains(warn, "导入已写入") {
		t.Fatalf("导入 warn 应写明“导入已写入”，实际 %v", resp)
	}
	if len(dst.cfg.SubUsers) != 1 || dst.cfg.SubUsers[0].ID != "su-1" {
		t.Fatalf("导入的数据应已写入，实际订阅用户：%+v", dst.cfg.SubUsers)
	}
}

// TestScheduledRestoreWarnOkTrue1470 缺口 10 同款：恢复定时备份时重启
// realm 失败，响应也应是 ok:true 带 warn。
func TestScheduledRestoreWarnOkTrue1470(t *testing.T) {
	dst := newTestSubServer(t)
	// 测试夹具默认 config.toml 是空文件，先补一份最小配置（validate 要求）。
	if err := os.WriteFile(filepath.Join(dst.env.RealmDir, "config.toml"), []byte("[[endpoints]]\nlisten = \"0.0.0.0:24443\"\nremote = \"203.0.113.1:24443\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := dst.runScheduledBackup("测试恢复")
	if err != nil {
		t.Fatalf("立即备份失败：%v", err)
	}
	stubRestartFail1470(t)
	h := dst.routes()
	cookie := loginCookie144(t, h)
	code, resp := postJSON144(t, h, cookie, "/api/v1/scheduled-backups/"+id+"/restore", `{}`)
	if code != 200 {
		t.Fatalf("恢复应 200，实际 %d：%v", code, resp)
	}
	if resp["ok"] != true {
		t.Fatalf("恢复成功时 ok 应是 true，实际 %v", resp)
	}
	warn, _ := resp["warn"].(string)
	if !strings.Contains(warn, "重启 realm 失败") {
		t.Fatalf("恢复 warn 应写明重启 realm 失败，实际 %v", resp)
	}
}

// TestScheduledBackupDownloadHTML1470 缺口 1 前端：备份列表每行有“下载”
// 按钮（data-dl-sbk），点它走下载接口。
func TestScheduledBackupDownloadHTML1470(t *testing.T) {
	js, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	s := string(js)
	for _, want := range []string{
		`data-dl-sbk="`,
		`/api/v1/scheduled-backups/' + encodeURIComponent(btn.dataset.dlSbk) + '/download`,
		`downloadFile(btn.dataset.dlSbk + '.json', text)`,
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 里备份列表下载按钮应有：%s", want)
		}
	}
}

// TestImportWarnHTML1470 缺口 10 前端：导入成功结果区与恢复 toast 都
// 把 warn 显示出来。
func TestImportWarnHTML1470(t *testing.T) {
	js, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	s := string(js)
	for _, want := range []string{
		`(r && r.warn) ? '<br>注意：' + esc(r.warn) : ''`,
		`(r && r.warn ? '；注意：' + r.warn : '')`,
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 里导入/恢复成功时应展示 warn：%s", want)
		}
	}
}

// TestVersionAssertions1470 全部旧版 test 文件里的写死版本号都已同步到
// 1.4.70：panel/*_test.go 里不应再有旧版号。旧版号字面量拆开写，免得
// 本文件自己含旧版号。例外：panel_1469_test.go 里两行查 style.css 的
// 旧版注释原文（那是上个版本留下的历史注释，文件本身仍写旧版号），
// 不算没同步，检查时跳过含 stats-table 的行。
func TestVersionAssertions1470(t *testing.T) {
	old := "1.4." + "69"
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
		s := string(b)
		if e.Name() == "panel_1469_test.go" {
			var lines []string
			for _, ln := range strings.Split(s, "\n") {
				if strings.Contains(ln, "stats-table") {
					continue
				}
				lines = append(lines, ln)
			}
			s = strings.Join(lines, "\n")
		}
		if strings.Contains(s, old) {
			t.Fatalf("%s 里还有旧版号 %s，没同步到 1.4.70", e.Name(), old)
		}
	}
	if n == 0 {
		t.Fatal("panel 目录下应有 *_test.go")
	}
}
