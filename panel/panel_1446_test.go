package main

// ---------- 1.4.46：后端节点上游 SOCKS5 代理 ----------
//
// 后端节点可配一个上游 SOCKS5 代理，配上后该节点全部出站流量
// （TCP＋UDP）经该代理出去；没配＝直连，与现在完全一致。
//
// 修法：
//   - BackendNode 加 UpstreamHost／UpstreamPort／UpstreamUsername／
//     UpstreamPassword（明文存 nodes.json，与 SS／SOCKS5 入站密码
//     同款口径，不另加密；列表／详情接口不返回密码，只给
//     upstream_has_password）。
//   - nodeBackendConfigDoc 加 Upstream（{"host","port","username",
//     "password"}），只在 UpstreamHost 非空时下发；无上游不下发，
//     老 agent 忽略未知字段、新 agent 读它。
//   - PUT /api/v1/nodes/{id}/upstream 改上游：地址留空＝停用（4 个
//     字段全清）；地址非空时须是 IP 或域名、端口 1–65535；用户名／
//     密码留空时地址没换＝不改、换了地址＝新上游没配这项；有变化就
//     bump 节点 ConfigVersion（入站编辑同款，LinkMode 不 bump 是例外）。
//   - 备份／恢复：nodes.json 之前根本不在整机备份里（上游字段恢复后
//     会丢），本版起 exportData 带 backend_nodes 原文、恢复时整体
//     写回并重载；老备份没有这一项时不动。
//   - 前端：节点详情弹窗加“上游 SOCKS5 代理”一节（地址／端口／用户
//     名／密码＋保存按钮），详情显示出口方式（直连／经 SOCKS5 上游
//     host:port）；远程节点只显示、不给改。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersion1446(t *testing.T) {
	if Version != "1.4.100" {
		t.Fatalf("Version 应为 1.4.50，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.100" {
		t.Fatalf("VERSION 文件应为 1.4.50，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestNodeUpstreamAPI1446：PUT /upstream 的校验、持久化、bump 口径、
// 密码不外泄、留空语义、停用。
func TestNodeUpstreamAPI1446(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, cookie, "测试机", "203.0.113.1")
	put := func(body string) (int, map[string]any) {
		t.Helper()
		code, resp := authed1400(t, h, cookie, "PUT", "/api/v1/nodes/"+itoa1400(id)+"/upstream", body)
		return code, respMap1400(t, resp)
	}
	getDetail := func() (map[string]any, string) {
		t.Helper()
		code, resp := authed1400(t, h, cookie, "GET", "/api/v1/nodes/"+itoa1400(id), "")
		if code != 200 {
			t.Fatalf("节点详情应 200，实际 %d：%s", code, resp)
		}
		m := respMap1400(t, resp)
		node, _ := m["node"].(map[string]any)
		if node == nil {
			t.Fatalf("节点详情里没有 node：%s", resp)
		}
		return node, resp
	}
	nodesJSON := func() string {
		t.Helper()
		raw, err := os.ReadFile(s.nodes.path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}

	// 不存在的节点 404、未登录 401。
	if code, _ := authed1400(t, h, cookie, "PUT", "/api/v1/nodes/999/upstream", `{"upstream_host":"203.0.113.10","upstream_port":1080}`); code != 404 {
		t.Fatalf("不存在的节点应 404，实际 %d", code)
	}
	if code, _ := authed1400(t, h, "", "PUT", "/api/v1/nodes/"+itoa1400(id)+"/upstream", `{"upstream_host":"203.0.113.10","upstream_port":1080}`); code != 401 {
		t.Fatalf("未登录应 401，实际 %d", code)
	}
	// 非法地址 400（纯数字加点不是 IP 也不是域名；下划线不是合法域名）。
	for _, bad := range []string{`{"upstream_host":"256.1.1.1","upstream_port":1080}`, `{"upstream_host":"bad host!","upstream_port":1080}`, `{"upstream_host":"a_b","upstream_port":1080}`} {
		if code, m := put(bad); code != 400 {
			t.Fatalf("非法上游地址应 400，实际 %d：%v", code, m)
		}
	}
	// 地址非空但端口缺失／越界 400。
	for _, bad := range []string{`{"upstream_host":"203.0.113.10"}`, `{"upstream_host":"203.0.113.10","upstream_port":0}`, `{"upstream_host":"203.0.113.10","upstream_port":65536}`} {
		if code, m := put(bad); code != 400 {
			t.Fatalf("非法上游端口应 400，实际 %d：%v", code, m)
		}
	}

	before, _ := getDetail()
	cvBefore, _ := before["config_version"].(float64)

	// 合法设置：200，详情带出 host／port／用户名／has_password，
	// ConfigVersion＋1，nodes.json 落盘。
	if code, m := put(`{"upstream_host":"203.0.113.10","upstream_port":1080,"upstream_username":"u1","upstream_password":"p1"}`); code != 200 || m["upstream_host"] != "203.0.113.10" {
		t.Fatalf("设置上游应 200 且回 upstream_host，实际 %d：%v", code, m)
	}
	after, body := getDetail()
	if after["upstream_host"] != "203.0.113.10" || after["upstream_port"] != float64(1080) ||
		after["upstream_username"] != "u1" || after["upstream_has_password"] != true {
		t.Fatalf("节点详情应带出上游 host／port／用户名／has_password，实际 %v", after)
	}
	if cvAfter, _ := after["config_version"].(float64); cvAfter != cvBefore+1 {
		t.Fatalf("改上游应 bump ConfigVersion（改前 %v，改后 %v）", cvBefore, cvAfter)
	}
	if !strings.Contains(nodesJSON(), `"upstream_host": "203.0.113.10"`) {
		t.Fatalf("nodes.json 里应落盘 upstream_host，实际：%s", nodesJSON())
	}
	// 密码不外泄：详情与列表响应里既没有 upstream_password 字段，
	// 也没有密码明文。
	if strings.Contains(body, "upstream_password") || strings.Contains(body, `"p1"`) {
		t.Fatalf("节点详情不应返回上游密码：%s", body)
	}
	code, listResp := authed1400(t, h, cookie, "GET", "/api/v1/nodes", "")
	if code != 200 || strings.Contains(listResp, "upstream_password") || strings.Contains(listResp, `"p1"`) {
		t.Fatalf("节点列表不应返回上游密码：%d %s", code, listResp)
	}

	// 原值重放（什么都没变）：不 bump。
	dSame, _ := getDetail()
	cvSame, _ := dSame["config_version"].(float64)
	if code, _ := put(`{"upstream_host":"203.0.113.10","upstream_port":1080,"upstream_username":"u1","upstream_password":"p1"}`); code != 200 {
		t.Fatalf("原值重放应 200，实际 %d", code)
	}
	dAfter, _ := getDetail()
	if cvAfter, _ := dAfter["config_version"].(float64); cvAfter != cvSame {
		t.Fatalf("原值重放不应 bump ConfigVersion（重放前 %v，重放后 %v）", cvSame, cvAfter)
	}
	// 只改端口、密码留空：bump，密码保持（nodes.json 里还在）。
	if code, _ := put(`{"upstream_host":"203.0.113.10","upstream_port":1081,"upstream_username":"u1"}`); code != 200 {
		t.Fatalf("只改端口应 200，实际 %d", code)
	}
	if !strings.Contains(nodesJSON(), `"upstream_password": "p1"`) {
		t.Fatalf("只改端口时密码留空应保持，实际 nodes.json：%s", nodesJSON())
	}
	dHP, _ := getDetail()
	if dHP["upstream_has_password"] != true {
		t.Fatalf("只改端口后 has_password 应仍为 true")
	}
	// 换地址、密码留空：旧密码不带到新地址上（has_password 变 false）。
	if code, _ := put(`{"upstream_host":"proxy.example.com","upstream_port":1080,"upstream_username":"u2"}`); code != 200 {
		t.Fatalf("换地址应 200，实际 %d", code)
	}
	dHP2, _ := getDetail()
	if dHP2["upstream_has_password"] != false {
		t.Fatalf("换地址后密码留空应清空，has_password 应为 false")
	}
	if strings.Contains(nodesJSON(), `"p1"`) {
		t.Fatalf("换地址后 nodes.json 里不应再有旧密码 p1：%s", nodesJSON())
	}
	// 停用（地址留空）：4 个字段全清、端口归 0、bump。
	if code, m := put(`{"upstream_host":"","upstream_port":0,"upstream_username":"","upstream_password":""}`); code != 200 || m["upstream_host"] != "" {
		t.Fatalf("停用上游应 200 且回空 host，实际 %d：%v", code, m)
	}
	off, _ := getDetail()
	if off["upstream_host"] != "" || off["upstream_port"] != float64(0) ||
		off["upstream_username"] != "" || off["upstream_has_password"] != false {
		t.Fatalf("停用后上游 4 个字段应全清，实际 %v", off)
	}
	if strings.Contains(nodesJSON(), "upstream_host") {
		t.Fatalf("停用后 nodes.json 里不应再有 upstream_host：%s", nodesJSON())
	}
}

// TestUpstreamConfigDoc1446：configDocOf 的下发口径——有上游下发对象，
// 无上游不下发（老 agent 忽略未知字段）。
func TestUpstreamConfigDoc1446(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, cookie, "测试机", "203.0.113.1")
	docJSON := func() string {
		t.Helper()
		s.nodes.mu.Lock()
		defer s.nodes.mu.Unlock()
		node := s.nodes.getNode(id)
		if node == nil {
			t.Fatalf("节点 %d 找不到了", id)
		}
		doc := s.nodes.configDocOf(node, nil)
		b, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// 没配上游：不下发 upstream 键。
	if j := docJSON(); strings.Contains(j, `"upstream"`) {
		t.Fatalf("无上游时下发文档不应含 upstream：%s", j)
	}
	// 配上游：下发对象含 host／port／用户名／密码。
	if code, _ := authed1400(t, h, cookie, "PUT", "/api/v1/nodes/"+itoa1400(id)+"/upstream", `{"upstream_host":"203.0.113.10","upstream_port":1080,"upstream_username":"u1","upstream_password":"p1"}`); code != 200 {
		t.Fatalf("设置上游应 200，实际 %d", code)
	}
	j := docJSON()
	var doc map[string]any
	if err := json.Unmarshal([]byte(j), &doc); err != nil {
		t.Fatal(err)
	}
	up, _ := doc["upstream"].(map[string]any)
	if up == nil || up["host"] != "203.0.113.10" || up["port"] != float64(1080) ||
		up["username"] != "u1" || up["password"] != "p1" {
		t.Fatalf("有上游时下发文档应含 upstream 对象（host／port／用户名／密码），实际 %s", j)
	}
	// 停用后又不下发。
	if code, _ := authed1400(t, h, cookie, "PUT", "/api/v1/nodes/"+itoa1400(id)+"/upstream", `{"upstream_host":""}`); code != 200 {
		t.Fatalf("停用上游应 200，实际 %d", code)
	}
	if j := docJSON(); strings.Contains(j, `"upstream"`) {
		t.Fatalf("停用后下发文档不应再含 upstream：%s", j)
	}
}

// TestUpstreamBackupRestore1446：nodes.json 进备份／恢复——上游 4 个
// 字段跟着走；老备份（没有 backend_nodes）不动节点库。
func TestUpstreamBackupRestore1446(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, cookie, "测试机", "203.0.113.1")
	if code, _ := authed1400(t, h, cookie, "PUT", "/api/v1/nodes/"+itoa1400(id)+"/upstream", `{"upstream_host":"203.0.113.10","upstream_port":1080,"upstream_username":"u1","upstream_password":"p1"}`); code != 200 {
		t.Fatalf("设置上游应 200，实际 %d", code)
	}
	// 导出带 backend_nodes，且含上游 4 个字段。
	data := s.exportData()
	raw, ok := data["backend_nodes"]
	if !ok {
		t.Fatalf("exportData 应含 backend_nodes")
	}
	rawB, _ := json.Marshal(raw)
	var nb nodeBackendStoreData
	if err := json.Unmarshal(rawB, &nb); err != nil {
		t.Fatalf("backend_nodes 解析失败：%v：%s", err, rawB)
	}
	if len(nb.Nodes) != 1 {
		t.Fatalf("backend_nodes 里应有 1 个节点，实际 %d：%s", len(nb.Nodes), rawB)
	}
	bn := nb.Nodes[0]
	if bn.UpstreamHost != "203.0.113.10" || bn.UpstreamPort != 1080 ||
		bn.UpstreamUsername != "u1" || bn.UpstreamPassword != "p1" {
		t.Fatalf("backend_nodes 里应含上游 4 个字段，实际 host=%q port=%d user=%q has_pw=%v",
			bn.UpstreamHost, bn.UpstreamPort, bn.UpstreamUsername, bn.UpstreamPassword != "")
	}
	// 恢复要用的 relay.conf／config.toml 种子（applyImportPayload 写回
	// 这两个文件时会校验形状，空 payload 在这步就失败，与上游无关）。
	// 用 panel_122_test.go 里现成的最小合法内容。
	seedRealm := func(sv *Server) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(sv.env.RealmDir, "relay.conf"), []byte(test122EditConf), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sv.env.RealmDir, "config.toml"), []byte(test122EditToml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	seedRealm(s)
	// 恢复到全新空面板：节点与上游都回来（走真实备份口径）。
	rawBackup, _ := json.Marshal(s.buildScheduledBackupData("测试备份"))
	var p importPayload
	if err := json.Unmarshal(rawBackup, &p); err != nil {
		t.Fatalf("备份数据解析失败：%v", err)
	}
	if len(p.BackendNodes) == 0 {
		t.Fatalf("定时备份里应有 backend_nodes")
	}
	dst := newTestServer1400(t)
	seedRealm(dst)
	var notes []string
	if _, fail := dst.applyImportPayload(p, importApplyOpts{
		preBackupLabel: "测试恢复前备份", auditAction: "测试恢复", auditDetail: "上游备份恢复测试",
		restartWarnPrefix: "导入成功，但重启失败：", user: "test", notes: &notes,
	}); fail != nil {
		t.Fatalf("恢复应成功，实际失败：%v", fail)
	}
	dst.nodes.mu.Lock()
	restored := dst.nodes.getNode(id)
	dst.nodes.mu.Unlock()
	if restored == nil {
		t.Fatalf("恢复后节点 %d 应回来", id)
	}
	if restored.UpstreamHost != "203.0.113.10" || restored.UpstreamPort != 1080 ||
		restored.UpstreamUsername != "u1" || restored.UpstreamPassword != "p1" {
		t.Fatalf("恢复后上游 4 个字段应全量回来，实际 host=%q port=%d user=%q has_pw=%v",
			restored.UpstreamHost, restored.UpstreamPort, restored.UpstreamUsername, restored.UpstreamPassword != "")
	}
	if !strings.Contains(strings.Join(notes, "；"), "后端节点（nodes.json）已恢复") {
		t.Fatalf("恢复结果应写明后端节点已恢复，实际 notes=%v", notes)
	}
	// 老备份（没有 backend_nodes）不动节点库：先在目标面板上设一个
	// 上游，再恢复一份不含 backend_nodes 的 payload，上游应还在。
	dst2 := newTestServer1400(t)
	h2 := dst2.routes()
	cookie2 := loginTestCookie(t, h2)
	id2, _ := createNode1400(t, h2, cookie2, "测试机", "203.0.113.1")
	if code, _ := authed1400(t, h2, cookie2, "PUT", "/api/v1/nodes/"+itoa1400(id2)+"/upstream", `{"upstream_host":"203.0.113.99","upstream_port":1080}`); code != 200 {
		t.Fatalf("目标面板设置上游应 200，实际 %d", code)
	}
	seedRealm(dst2)
	pOld := importPayload{RelayConf: test122EditConf, ConfigToml: test122EditToml}
	if _, fail := dst2.applyImportPayload(pOld, importApplyOpts{
		preBackupLabel: "测试恢复前备份", auditAction: "测试恢复", auditDetail: "老备份测试",
		restartWarnPrefix: "导入成功，但重启失败：", user: "test",
	}); fail != nil {
		t.Fatalf("老备份恢复应成功，实际失败：%v", fail)
	}
	dst2.nodes.mu.Lock()
	kept := dst2.nodes.getNode(id2)
	dst2.nodes.mu.Unlock()
	if kept == nil || kept.UpstreamHost != "203.0.113.99" {
		t.Fatalf("老备份恢复后原有上游应不动，实际 %v", kept)
	}
	// 坏的 backend_nodes（解析不成节点库）不顶掉现有节点库。
	pBad := importPayload{RelayConf: test122EditConf, ConfigToml: test122EditToml, BackendNodes: json.RawMessage(`{"nodes": "not-a-list"}`)}
	if _, fail := dst2.applyImportPayload(pBad, importApplyOpts{
		preBackupLabel: "测试恢复前备份", auditAction: "测试恢复", auditDetail: "坏备份测试",
		restartWarnPrefix: "导入成功，但重启失败：", user: "test",
	}); fail != nil {
		t.Fatalf("坏 backend_nodes 恢复应成功（跳过该节），实际失败：%v", fail)
	}
	dst2.nodes.mu.Lock()
	kept2 := dst2.nodes.getNode(id2)
	dst2.nodes.mu.Unlock()
	if kept2 == nil || kept2.UpstreamHost != "203.0.113.99" {
		t.Fatalf("坏 backend_nodes 不应顶掉现有节点库，实际 %v", kept2)
	}
}

// TestUpstreamFrontend1446：前端静态断言——详情弹窗有上游一节（地址／
// 端口／用户名／密码＋保存按钮＋提示文案），密码栏是 new-password，
// 出口方式行在；IB_HELP 有 node-upstream 条目。
func TestUpstreamFrontend1446(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`id="node-upstream-host"`,
		`id="node-upstream-port" type="number" min="1" max="65535"`,
		`id="node-upstream-user"`,
		`id="node-upstream-pass" type="password" autocomplete="new-password"`,
		`id="node-upstream-save"`,
		`id="node-upstream-mode"`,
		`TCP/UDP 均走该代理；HY2/TUIC 需商家支持 UDP，否则不通`,
		`地址留空＝停用上游`,
		`'/upstream'`,
		`method: 'PUT'`,
		`upstream_host: host, upstream_port: host ? port : 0, upstream_username: username, upstream_password: password`,
		`'node-upstream': {`,
		`远程节点的上游代理请到远程面板上改。`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺上游前端：%s", want)
		}
	}
	// 详情弹窗里上游一节在“订阅链接”之后、“流量”之前。
	sub := strings.Index(js, "上游 SOCKS5 代理</h3>")
	if sub < 0 {
		t.Fatalf("app.js 找不到上游一节标题")
	}
	if !strings.Contains(js[:sub], "订阅链接</h3>") {
		t.Fatalf("上游一节应在订阅链接一节之后")
	}
	if !strings.Contains(js[sub:], "流量（本期按人合计）</h3>") {
		t.Fatalf("上游一节应在流量一节之前")
	}
}
