package main

// v1.4.48：上游按入站选＋添加入站表单补倍率＋节点详情弹窗裁切修。
// v1.4.51 改口径：开关改成上游三档（跟随节点／自定义上游／直连），
// 本文件三处测试随之改——迁移按旧开关推导档位（nil／true→跟随节
// 点，false→直连；没配上游的节点也迁，不再留 nil）、新建默认跟
// 随节点、前端静态断言改成新三档字段。三档本身的覆盖见
// panel_1451_test.go。
//
// 覆盖：
//   - 启动迁移 load()：老数据入站没 upstream_mode 时按旧开关迁移
//     （nil／true→跟随节点，false→直连）；没配上游的节点也迁
//     （跟随节点＝直连）；迁移只改内存。
//   - PUT /upstream 首次配上游时同步：没档位的入站归一化成跟随节
//     点，显式直连的不动；换地址／停用时档位不动。
//   - 入站增改：新建默认跟随节点（显式 follow，flag true）；老
//     bool 兼容（PUT upstream=true→follow、false→direct，不带
//     不改）；列表回包带 upstream_host；配置文档下发 flag。
//   - 前端静态：编辑框／添加表单的三档 select＋自定义字段、卡片
//     出口行、详情汇总行＋保存后就地更新；style.css .modal-body
//     恒留滚动条位。
//   - 版本断言 1.4.51。

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestVersion1448(t *testing.T) {
	if Version != "1.4.101" {
		t.Fatalf("Version 应为 1.4.52，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.101" {
		t.Fatalf("VERSION 文件应为 1.4.52，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestUpstreamPerInboundMigration1448：老 nodes.json（入站没有
// upstream_mode）加载后按旧开关迁移成档位（v1.4.51 口径）。
func TestUpstreamPerInboundMigration1448(t *testing.T) {
	s := newTestServer1400(t)
	old := `{"next_node_id": 10, "next_inbound_id": 10, "nodes": [
		{"id": 1, "name": "有上游", "address": "203.0.113.1",
		 "upstream_host": "203.0.113.10", "upstream_port": 1080,
		 "inbounds": [
			{"inbound_id": 1, "inbound_tag": "reality-443", "protocol": "vless", "port": 443, "enabled": true},
			{"inbound_id": 2, "inbound_tag": "xhttp-443", "protocol": "vless", "port": 8443, "enabled": true, "upstream": false}
		 ]},
		{"id": 2, "name": "无上游", "address": "203.0.113.2",
		 "inbounds": [
			{"inbound_id": 3, "inbound_tag": "reality-443", "protocol": "vless", "port": 443, "enabled": true}
		 ]}
	]}`
	if err := os.WriteFile(s.nodes.path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s.nodes.load()
	flag := func(nodeID int64, tag string) (string, *bool) {
		t.Helper()
		s.nodes.mu.Lock()
		defer s.nodes.mu.Unlock()
		n := s.nodes.getNode(nodeID)
		if n == nil {
			t.Fatalf("节点 %d 找不到了", nodeID)
		}
		for _, ib := range n.Inbounds {
			if ib.InboundTag == tag {
				return ib.UpstreamMode, ib.Upstream
			}
		}
		t.Fatalf("节点 %d 没有入站 %s", nodeID, tag)
		return "", nil
	}
	// 有上游的节点：v1.4.51 先迁成 follow/true，v1.4.100 的孪生同
	// 步再把上游挪到孪生上——原入站回直连（direct/false），孪生
	// reality-443-C 带 follow/true；显式关的 xhttp-443 仍是直连、
	// 不建孪生。
	if mode, f := flag(1, "reality-443"); mode != "direct" || f == nil || *f {
		t.Fatalf("有上游节点的 reality-443 应回直连（上游挪到孪生），实际 mode=%q flag=%v", mode, f)
	}
	if mode, f := flag(1, "reality-443-C"); mode != "follow" || f == nil || !*f {
		t.Fatalf("有上游节点的孪生 reality-443-C 应是 follow/true，实际 mode=%q flag=%v", mode, f)
	}
	if mode, f := flag(1, "xhttp-443"); mode != "direct" || f == nil || *f {
		t.Fatalf("显式关掉的 xhttp-443 迁移后应是 direct/false，实际 mode=%q flag=%v", mode, f)
	}
	// 没配上游的节点：也迁——nil→跟随节点（flag true），跟随节点
	// 没配上游时就是直连，行为与以前一样，只是不再留 nil。
	if mode, f := flag(2, "reality-443"); mode != "follow" || f == nil || !*f {
		t.Fatalf("无上游节点的 reality-443 应迁移成 follow/true，实际 mode=%q flag=%v", mode, f)
	}
	// 迁移只改内存：落盘前 nodes.json 里仍没有迁移写进去的 true
	// （夹具里 xhttp-443 那个显式 false 是原样写的，不算）。
	raw, err := os.ReadFile(s.nodes.path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"upstream":true`) {
		t.Fatalf("迁移不应立即落盘，nodes.json 里不应出现迁移的 true：%s", raw)
	}
}

// TestUpstreamPerInboundAPI1448：入站开关的增改查＋上游首次配置同步＋
// 下发文档带 flag。
func TestUpstreamPerInboundAPI1448(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginCookie144(t, h)
	id, _ := createNode1400(t, h, cookie, "测试机", "203.0.113.1")
	base := "/api/v1/nodes/" + itoa1400(id)
	get := func(path string) map[string]any {
		t.Helper()
		code, body := authed1400(t, h, cookie, "GET", path, "")
		if code != 200 {
			t.Fatalf("GET %s 应 200，实际 %d：%s", path, code, body)
		}
		return respMap1400(t, body)
	}
	put := func(path, body string) (int, map[string]any) {
		t.Helper()
		code, resp := authed1400(t, h, cookie, "PUT", path, body)
		return code, respMap1400(t, resp)
	}

	// 新建入站不带 upstream_mode：默认跟随节点（flag true），回包里看得到。
	ibID, created := createInbound1401(t, h, cookie, id,
		`{"inbound_tag":"ss-8388","protocol":"shadowsocks","transport":"tcp","security":"none","port":8388,"ss_method":"aes-256-gcm"}`)
	if created["upstream"] != true || created["upstream_mode"] != "follow" {
		t.Fatalf("新建入站应默认 follow/true，实际 upstream=%v mode=%v", created["upstream"], created["upstream_mode"])
	}

	// 列表回包带 upstream_host（没配上游时为空串）。
	list := get(base + "/inbounds")
	if _, ok := list["upstream_host"]; !ok {
		t.Fatalf("入站列表回包应带 upstream_host：%v", list)
	}
	if list["upstream_host"] != "" {
		t.Fatalf("没配上游时 upstream_host 应为空串，实际 %v", list["upstream_host"])
	}

	// PUT 带 upstream=true：老 bool 兼容成 follow；不带 upstream：不动；
	// 再 PUT false：老 bool 兼容成 direct。档位与老开关同步。
	if code, m := put(base+"/inbounds/"+itoa1400(ibID), `{"upstream":true}`); code != 200 {
		t.Fatalf("PUT upstream=true 应 200，实际 %d：%v", code, m)
	} else if in, _ := m["inbound"].(map[string]any); in["upstream"] != true || in["upstream_mode"] != "follow" {
		t.Fatalf("PUT 后应为 follow/true，实际 %v", in)
	}
	if code, m := put(base+"/inbounds/"+itoa1400(ibID), `{"port":8388}`); code != 200 {
		t.Fatalf("PUT 不带 upstream 应 200，实际 %d：%v", code, m)
	} else if in, _ := m["inbound"].(map[string]any); in["upstream"] != true || in["upstream_mode"] != "follow" {
		t.Fatalf("PUT 不带 upstream 时档位不应变，实际 %v", in)
	}
	if code, m := put(base+"/inbounds/"+itoa1400(ibID), `{"upstream":false}`); code != 200 {
		t.Fatalf("PUT upstream=false 应 200，实际 %d：%v", code, m)
	} else if in, _ := m["inbound"].(map[string]any); in["upstream"] != false || in["upstream_mode"] != "direct" {
		t.Fatalf("PUT 后应为 direct/false，实际 %v", in)
	}

	// 首次配上游的同步：直接往库里放两条入站（一条没档位、一条显式
	// 直连），PUT /upstream 后没档位的归一化成跟随节点、直连的不动。
	s.nodes.mu.Lock()
	n := s.nodes.getNode(id)
	n.Inbounds = []NodeInbound{
		{InboundID: 100, InboundTag: "reality-443", Protocol: "vless", Transport: "reality", Security: "reality", Port: 443, SNI: "www.example.com", Enabled: true},
		{InboundID: 101, InboundTag: "ss-8388", Protocol: "shadowsocks", Transport: "tcp", Security: "none", Port: 8388, SSMethod: "aes-256-gcm", Enabled: true, Upstream: boolPtr(false)},
	}
	_ = s.nodes.saveLocked()
	s.nodes.mu.Unlock()
	if code, _ := put(base+"/upstream", `{"upstream_host":"203.0.113.10","upstream_port":1080}`); code != 200 {
		t.Fatalf("首次配上游应 200，实际 %d", code)
	}
	s.nodes.mu.Lock()
	n = s.nodes.getNode(id)
	var fNil, fFalse, fTwin *bool
	for i := range n.Inbounds {
		if n.Inbounds[i].InboundTag == "reality-443" {
			fNil = n.Inbounds[i].Upstream
		}
		if n.Inbounds[i].InboundTag == "ss-8388" {
			fFalse = n.Inbounds[i].Upstream
		}
		if n.Inbounds[i].InboundTag == "reality-443-C" {
			fTwin = n.Inbounds[i].Upstream
		}
	}
	s.nodes.mu.Unlock()
	if fNil == nil || *fNil {
		t.Fatalf("首次配上游后原入站 reality-443 应回直连（上游挪到孪生），实际 %v", fNil)
	}
	if fTwin == nil || !*fTwin {
		t.Fatalf("首次配上游后孪生 reality-443-C 应是 true（跟随节点），实际 %v", fTwin)
	}
	if fFalse == nil || *fFalse {
		t.Fatalf("首次配上游后显式直连的 ss-8388 应仍是 false，实际 %v", fFalse)
	}

	// 列表回包的 upstream_host 跟着变；配置文档下发 flag。
	list = get(base + "/inbounds")
	if list["upstream_host"] != "203.0.113.10" {
		t.Fatalf("配上游后列表 upstream_host 应为 203.0.113.10，实际 %v", list["upstream_host"])
	}
	s.nodes.mu.Lock()
	doc := s.nodes.configDocOf(s.nodes.getNode(id), nil)
	s.nodes.mu.Unlock()
	b, _ := json.Marshal(doc)
	var docMap map[string]any
	if err := json.Unmarshal(b, &docMap); err != nil {
		t.Fatal(err)
	}
	inbounds, _ := docMap["inbounds"].([]any)
	if len(inbounds) != 3 {
		t.Fatalf("下发文档应有 3 条入站（原入站＋孪生＋ss），实际 %s", b)
	}
	flags := map[string]any{}
	for _, raw := range inbounds {
		if m, ok := raw.(map[string]any); ok {
			flags[m["inbound_tag"].(string)] = m["upstream"]
		}
	}
	if flags["reality-443"] != false || flags["ss-8388"] != false || flags["reality-443-C"] != true {
		t.Fatalf("下发文档的 upstream flag 不对：%v", flags)
	}

	// 换地址：孪生跟着换（true 仍 true），原入站与显式直连的不动。
	if code, _ := put(base+"/upstream", `{"upstream_host":"203.0.113.20","upstream_port":1080}`); code != 200 {
		t.Fatalf("换上游地址应 200，实际 %d", code)
	}
	s.nodes.mu.Lock()
	n = s.nodes.getNode(id)
	for i := range n.Inbounds {
		if n.Inbounds[i].InboundTag == "reality-443" && (n.Inbounds[i].Upstream == nil || *n.Inbounds[i].Upstream) {
			t.Fatalf("换地址后原入站 reality-443 应仍是 false（直连）")
		}
		if n.Inbounds[i].InboundTag == "reality-443-C" && (n.Inbounds[i].Upstream == nil || !*n.Inbounds[i].Upstream) {
			t.Fatalf("换地址后孪生 reality-443-C 应仍是 true")
		}
		if n.Inbounds[i].InboundTag == "ss-8388" && (n.Inbounds[i].Upstream == nil || *n.Inbounds[i].Upstream) {
			t.Fatalf("换地址后 ss-8388 应仍是 false")
		}
	}
	s.nodes.mu.Unlock()
	// 停用上游：孪生没上游了就被删掉（C 链接随之消失），原入站仍
	// 是直连；要再走上游，须在原入站上重设一次上游重建孪生。
	if code, _ := put(base+"/upstream", `{"upstream_host":""}`); code != 200 {
		t.Fatalf("停用上游应 200，实际 %d", code)
	}
	s.nodes.mu.Lock()
	n = s.nodes.getNode(id)
	for i := range n.Inbounds {
		if n.Inbounds[i].InboundTag == "reality-443-C" {
			t.Fatalf("停用后孪生 reality-443-C 应已被删掉")
		}
		if n.Inbounds[i].InboundTag == "reality-443" && (n.Inbounds[i].Upstream == nil || *n.Inbounds[i].Upstream) {
			t.Fatalf("停用后原入站 reality-443 应仍是 false（直连）")
		}
	}
	s.nodes.mu.Unlock()
}

// TestUpstreamPerInboundFrontend1448：前端静态断言——编辑框／添加表单
// 的三档 select＋自定义字段、卡片出口行、详情汇总行、弹窗滚动条占位。
func TestUpstreamPerInboundFrontend1448(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`id="nodes-ib-edit-upstream-mode"`,
		`id="nodes-ib-edit-upstream-host"`,
		`id="nodes-ib-edit-upstream-port"`,
		`id="nodes-ib-edit-upstream-pass"`,
		`inboundUpstreamMode`,
		`inboundUpstreamLabel`,
		`经自定义上游`,
		`currentInboundsNodeUpstreamHost`,
		`upstreamInboundsLabel`,
		`id="node-upstream-inbounds"`,
		`走上游的入站`,
		`全部入站（`,
		`没有入站走上游`,
		`body.upstream_mode`,
		`<span>SOCKS5上游出口</span>`,
		`经 SOCKS5 上游`,
		`parseTrafficMultiplier($('#nodes-ib-multiplier'`,
		`body.upstream_mode = upModeAdd`,
		`body.upstream_mode = upModeEdit`,
		`'inbound-upstream'`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺 1.4.51 前端：%s", want)
		}
	}
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	for _, want := range []string{
		`id="nodes-ib-multiplier"`,
		`id="nodes-ib-upstream-mode"`,
		`id="nodes-ib-upstream-host"`,
		`id="nodes-ib-upstream-port"`,
		`id="nodes-ib-upstream-pass"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html 缺 1.4.51 添加表单字段：%s", want)
		}
	}
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	// v1.4.50 改：右缘留位改成常驻（.modal-body 加 padding-right:18px），
	// 不再依赖 1.4.49 的探针挂类；scrollbar-gutter:stable 仍在。
	if !strings.Contains(string(css), ".modal-body{overflow-y:auto; min-height:0; scrollbar-gutter:stable; padding-right:18px}") {
		t.Fatalf("style.css 里 .modal-body 应恒留滚动条位并常驻右内边距 18px（.modal-body{overflow-y:auto; min-height:0; scrollbar-gutter:stable; padding-right:18px}）")
	}
}

// TestGroupNodeScope1448：1.4.48 补 1.4.47 收窄的另一半——有条目的
// 节点按所勾入站收窄了，但没条目的节点根本没被排除（成员指派默认全部
// 时，没勾的节点照常全量出现）。修法：生效节点勾选非空时只出有条目
// 的节点（跟落地一个口径），订阅链接与 agent 文档同口径；没节点条目
// 时保持现在的行为（指派说了算），老数据不受影响。
// 夹具：契约节点 1（3 入站）＋第二台同款节点 2，契约用户 su-1420 两
// 台都能上（UserIDs=nil＝全部用户，指派默认全部）。
func TestGroupNodeScope1448(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	id1 := seedContractNode1420(t, s, h, cookie)
	id2, _ := createNode1400(t, h, cookie, "second-node", "203.0.113.2")
	s.nodes.mu.Lock()
	n2 := s.nodes.getNode(id2)
	n2.Inbounds = contractInbounds1420()
	for i := range n2.Inbounds {
		n2.Inbounds[i].NodeID = id2
	}
	n2.UserIDs = nil
	s.nodes.mu.Unlock()
	u := findSubUserByID(s.cfg.SubUsers, "su-1420")
	if u == nil {
		t.Fatalf("契约用户没建起来")
	}
	if u.NodeUUIDs == nil {
		u.NodeUUIDs = map[string]string{}
	}
	u.NodeUUIDs["203.0.113.2"] = contract1420UUID
	// 基线：没勾选时两台节点各 3 条，共 6 条。
	if links := s.backendSubLinksForUser("subuser", "su-1420"); len(links) != 6 {
		t.Fatalf("没勾选时应有 6 条，实际 %d：%v", len(links), links)
	}
	// 组只勾节点 1＋reality-443：订阅只剩节点 1 的 reality 1 条。
	g := SubGroup{ID: "sg-1448", Name: "独享定制组", Selection: []SubSelection{
		{Panel: "local", Node: id1, Inbounds: []string{"reality-443"}},
	}}
	s.cfg.SubGroups = append(s.cfg.SubGroups, g)
	u.GroupID = "sg-1448"
	links := s.backendSubLinksForUser("subuser", "su-1420")
	if len(links) != 1 || !strings.Contains(links[0].Name, "reality-443") || links[0].NodeName != contract1420Node {
		t.Fatalf("组只勾节点1＋reality 时订阅应只有节点1的 reality 1 条，实际 %v", links)
	}
	// agent 文档：节点 1 上有人且只剩 reality；节点 2 上没人。
	node1 := s.nodes.getNode(id1)
	users1, _ := s.nodeBackendUsersForNode(node1)
	found := false
	for _, cu := range users1 {
		if cu.UserID == "subuser:su-1420" {
			found = true
			if len(cu.Inbounds) != 1 || cu.Inbounds[0] != "reality-443" {
				t.Fatalf("节点1文档 inbounds 应为 [reality-443]，实际 %v", cu.Inbounds)
			}
		}
	}
	if !found {
		t.Fatalf("节点1文档里找不到契约用户")
	}
	node2 := s.nodes.getNode(id2)
	users2, _ := s.nodeBackendUsersForNode(node2)
	for _, cu := range users2 {
		if cu.UserID == "subuser:su-1420" {
			t.Fatalf("节点2文档里不应有契约用户（已被勾选排除），实际 %v", users2)
		}
	}
	// 组里没勾节点时行为不变：组只勾落地，成员订阅恢复 6 条，节点 2
	// 文档里重新有人。
	s.cfg.SubGroups[0].Selection = []SubSelection{{Panel: "local", Landing: 5}}
	if links := s.backendSubLinksForUser("subuser", "su-1420"); len(links) != 6 {
		t.Fatalf("组没勾节点时应恢复 6 条，实际 %d", len(links))
	}
	users2, _ = s.nodeBackendUsersForNode(node2)
	found = false
	for _, cu := range users2 {
		if cu.UserID == "subuser:su-1420" {
			found = true
		}
	}
	if !found {
		t.Fatalf("组没勾节点时节点2文档里应有契约用户")
	}
	// 出组：同样 6 条。
	u.GroupID = ""
	if links := s.backendSubLinksForUser("subuser", "su-1420"); len(links) != 6 {
		t.Fatalf("出组后应恢复 6 条，实际 %d", len(links))
	}
	// bump 坑：组从“只勾节点 1”改成“只勾节点 2”，节点 1 的文档要把
	// 人拿掉、节点 2 的文档要把人加上，两台都要 bump（只 bump 新旧
	// BackendNodeIDs 并集在这里恰好也覆盖，但成员回落自己勾选的那
	// 几路只靠并集不够——见下面第二段）。
	s.cfg.SubGroups[0].Selection = []SubSelection{{Panel: "local", Node: id1, Inbounds: []string{"reality-443"}}}
	u.GroupID = "sg-1448"
	v1Before := s.nodes.getNode(id1).ConfigVersion
	v2Before := s.nodes.getNode(id2).ConfigVersion
	code, body := authed1400(t, h, cookie, "PUT", "/api/v1/subscriptions/groups/sg-1448",
		`{"name":"独享定制组","note":"","selection":[{"panel":"local","node":`+itoa1400(id2)+`,"inbounds":["reality-443"]}],"members":[{"kind":"user","id":"su-1420"}]}`)
	if code != 200 {
		t.Fatalf("改组勾选应 200，实际 %d：%s", code, body)
	}
	if got := s.nodes.getNode(id1).ConfigVersion; got != v1Before+1 {
		t.Fatalf("节点1 ConfigVersion 应 +1（人被拿掉），改前 %d 改后 %d", v1Before, got)
	}
	if got := s.nodes.getNode(id2).ConfigVersion; got != v2Before+1 {
		t.Fatalf("节点2 ConfigVersion 应 +1（人被加上），改前 %d 改后 %d", v2Before, got)
	}
	// 坑的另一半：组从“有节点条目”改成“没节点条目”（成员回落自己
	// 的勾选——自己的勾选是空），节点 2 的文档要把人拿掉。只靠
	// BackendNodeIDs 并集（旧 [节点2]、新 []）恰好也覆盖这里；真正
	// 漏的是“组没节点条目→有节点条目”时成员自己勾选里的节点——
	// 下面这段：先给成员自己的勾选加上节点 1，再把组改成只勾节点 2，
	// 成员的生效勾选从自己的节点 1 变成组的节点 2，节点 1 必须 bump。
	u.Selection = []SubSelection{{Panel: "local", Node: id1}}
	s.cfg.SubGroups[0].Selection = []SubSelection{{Panel: "local", Landing: 5}}
	v1Before = s.nodes.getNode(id1).ConfigVersion
	v2Before = s.nodes.getNode(id2).ConfigVersion
	code, body = authed1400(t, h, cookie, "PUT", "/api/v1/subscriptions/groups/sg-1448",
		`{"name":"独享定制组","note":"","selection":[{"panel":"local","node":`+itoa1400(id2)+`,"inbounds":["reality-443"]}],"members":[{"kind":"user","id":"su-1420"}]}`)
	if code != 200 {
		t.Fatalf("改组勾选（第二段）应 200，实际 %d：%s", code, body)
	}
	if got := s.nodes.getNode(id1).ConfigVersion; got != v1Before+1 {
		t.Fatalf("第二段：节点1 ConfigVersion 应 +1（成员回落勾选里的节点1被排除），改前 %d 改后 %d", v1Before, got)
	}
	if got := s.nodes.getNode(id2).ConfigVersion; got != v2Before+1 {
		t.Fatalf("第二段：节点2 ConfigVersion 应 +1，改前 %d 改后 %d", v2Before, got)
	}
	// 订阅口径跟上：现在只剩节点 2 的 reality。
	if links := s.backendSubLinksForUser("subuser", "su-1420"); len(links) != 1 || links[0].NodeName != "second-node" {
		t.Fatalf("第二段后订阅应只有节点2的 reality 1 条，实际 %v", links)
	}
}

// TestGroupInboundAutoCheck1448：1.4.48 修 1.4.47 的分组勾选 bug——
// 勾入站不自动勾父节点时，subEditTreeSelection 把入站键丢掉、保存发
// 空集合，前端还弹“已保存”。修法：入站框 change 时把父节点键一起打
// 上、父节点框一起勾上（refresh 刷面板／全选半选态）。另：分组列表
// “落地数”只数落地条目（!e.node），节点条目不再算进去。
func TestGroupInboundAutoCheck1448(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`const nodeKey = key.slice(0, key.lastIndexOf(':'));`,
		`if (!checked[nodeKey]) {`,
		`nc.dataset.editNode === nodeKey`,
		`(g.selection || []).filter((e) => !e.node).length`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺 1.4.49 勾选修复：%s", want)
		}
	}
}
