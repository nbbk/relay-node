package main

// v1.4.51：一个入站一个上游——每个入站一个上游选择，三档：
// follow＝跟随节点（默认，走节点上配的那个上游；节点没配上游时就
// 是直连）、custom＝自定义上游（这入站自己填一套）、direct＝直连。
// 节点级上游不动，仍是默认值；老数据迁移：旧开关开→follow、
// 关→direct；新入站默认 follow。老 Upstream 开关保留，与档位同
// 步（follow→true，custom／direct→false），供老 agent 0.1.12
// 按旧口径读；新 agent 读 UpstreamMode＋自定义字段。
//
// 覆盖：
//   - validateInbound：档位非法／custom 缺地址／地址非法／端口越界／
//     用户名／密码超长都 400；custom 合法与 follow／direct 通过。
//   - applyInboundRequest：新建默认 follow；custom 写入与换地址后
//     密码不带过去、同地址留空不改；切出 custom 清字段；老 bool
//     兼容推导档位；非法档位归一化成 follow。
//   - 入站增改接口：custom 全流程（建→列表脱敏→同地址留空保密码→
//     换地址留空清密码→custom 缺地址／端口越界 400→切 direct 清字
//     段）；配置文档下发 custom 字段原样＋follow 的 flag。
//   - 教程与 CHANGELOG：面板内教程页上游一节、TUTORIAL.md §2.10、
//     CHANGELOG 都有 1.4.51 三档＋迁移说明。
//   - 版本断言 1.4.51。

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestVersion1451(t *testing.T) {
	if Version != "1.4.102" {
		t.Fatalf("Version 应为 1.4.52，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.102" {
		t.Fatalf("VERSION 文件应为 1.4.52，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestUpstreamModeValidation1451：validateInbound 的三档校验。
func TestUpstreamModeValidation1451(t *testing.T) {
	base := NodeInbound{Protocol: "shadowsocks", Transport: "tcp", Security: "none",
		Port: 8388, InboundTag: "ss-8388", SSMethod: "aes-256-gcm", SSPassword: "0123456789abcdef", Enabled: true}
	if msg := validateInbound(base); msg != "" {
		t.Fatalf("默认（没档位）应通过，实际 %q", msg)
	}
	cases := []struct {
		name string
		in   NodeInbound
		want string // 期望的报错子串，空＝通过
	}{
		{"follow 通过", func() NodeInbound { in := base; in.UpstreamMode = "follow"; return in }(), ""},
		{"direct 通过", func() NodeInbound { in := base; in.UpstreamMode = "direct"; return in }(), ""},
		{"非法档位", func() NodeInbound { in := base; in.UpstreamMode = "bogus"; return in }(), "上游选择不对"},
		{"custom 缺地址", func() NodeInbound { in := base; in.UpstreamMode = "custom"; in.UpstreamPort = 1080; return in }(), "自定义上游要填上游地址"},
		{"custom 地址非法", func() NodeInbound { in := base; in.UpstreamMode = "custom"; in.UpstreamHost = "not a host!!"; in.UpstreamPort = 1080; return in }(), "自定义上游地址不对"},
		{"custom 端口 0", func() NodeInbound { in := base; in.UpstreamMode = "custom"; in.UpstreamHost = "203.0.113.10"; in.UpstreamPort = 0; return in }(), "自定义上游端口要在 1–65535 之间"},
		{"custom 端口越界", func() NodeInbound { in := base; in.UpstreamMode = "custom"; in.UpstreamHost = "203.0.113.10"; in.UpstreamPort = 70000; return in }(), "自定义上游端口要在 1–65535 之间"},
		{"custom 用户名超长", func() NodeInbound { in := base; in.UpstreamMode = "custom"; in.UpstreamHost = "203.0.113.10"; in.UpstreamPort = 1080; in.UpstreamUsername = strings.Repeat("u", 129); return in }(), "自定义上游用户名最多 128 个字"},
		{"custom 密码超长", func() NodeInbound { in := base; in.UpstreamMode = "custom"; in.UpstreamHost = "203.0.113.10"; in.UpstreamPort = 1080; in.UpstreamPassword = strings.Repeat("p", 257); return in }(), "自定义上游密码最多 256 个字"},
		{"custom 域名地址通过", func() NodeInbound { in := base; in.UpstreamMode = "custom"; in.UpstreamHost = "proxy.example.com"; in.UpstreamPort = 1080; in.UpstreamUsername = "u1"; in.UpstreamPassword = "p1"; return in }(), ""},
	}
	for _, c := range cases {
		if msg := validateInbound(c.in); c.want == "" {
			if msg != "" {
				t.Fatalf("%s 应通过，实际 %q", c.name, msg)
			}
		} else if !strings.Contains(msg, c.want) {
			t.Fatalf("%s 应报 %q，实际 %q", c.name, c.want, msg)
		}
	}
}

// TestUpstreamModeApply1451：applyInboundRequest 的三档写入口径。
func TestUpstreamModeApply1451(t *testing.T) {
	// 新建不带档位：默认 follow，老开关同步成 true。
	in := NodeInbound{NodeID: 1, Enabled: true}
	applyInboundRequest(&in, inboundRequest{InboundTag: "ss-8388", Protocol: "shadowsocks", Transport: "tcp", Security: "none", Port: 8388, SSMethod: "aes-256-gcm"}, true)
	if in.UpstreamMode != "follow" || in.Upstream == nil || !*in.Upstream {
		t.Fatalf("新建默认应为 follow/true，实际 mode=%q flag=%v", in.UpstreamMode, in.Upstream)
	}
	// 新建 custom：四字段原样写进去。
	in2 := NodeInbound{NodeID: 1, Enabled: true}
	applyInboundRequest(&in2, inboundRequest{InboundTag: "ss-8388", Protocol: "shadowsocks", Transport: "tcp", Security: "none", Port: 8388, SSMethod: "aes-256-gcm", UpstreamMode: "custom", UpstreamHost: "203.0.113.10", UpstreamPort: 1080, UpstreamUsername: "u1", UpstreamPassword: "p1"}, true)
	if in2.UpstreamMode != "custom" || in2.UpstreamHost != "203.0.113.10" || in2.UpstreamPort != 1080 || in2.UpstreamUsername != "u1" || in2.UpstreamPassword != "p1" {
		t.Fatalf("新建 custom 四字段不对：%+v", in2)
	}
	if in2.Upstream == nil || *in2.Upstream {
		t.Fatalf("custom 的老开关应同步成 false，实际 %v", in2.Upstream)
	}
	// 编辑：同地址留空保密码；换地址留空清密码（旧凭证不带过去）。
	updated := in2
	applyInboundRequest(&updated, inboundRequest{UpstreamMode: "custom", UpstreamHost: "203.0.113.10", UpstreamPort: 1080}, false)
	if updated.UpstreamPassword != "p1" {
		t.Fatalf("同地址留空时密码应保留，实际 %q", updated.UpstreamPassword)
	}
	applyInboundRequest(&updated, inboundRequest{UpstreamMode: "custom", UpstreamHost: "203.0.113.20", UpstreamPort: 1080}, false)
	if updated.UpstreamHost != "203.0.113.20" || updated.UpstreamPassword != "" || updated.UpstreamUsername != "" {
		t.Fatalf("换地址后留空应清凭证，实际 host=%q user=%q pass=%q", updated.UpstreamHost, updated.UpstreamUsername, updated.UpstreamPassword)
	}
	// 编辑：切到 direct 清自定义字段；再切回 custom 要重新填地址。
	applyInboundRequest(&updated, inboundRequest{UpstreamMode: "direct"}, false)
	if updated.UpstreamMode != "direct" || updated.UpstreamHost != "" || updated.UpstreamPort != 0 || updated.UpstreamUsername != "" || updated.UpstreamPassword != "" {
		t.Fatalf("切到 direct 应清自定义字段，实际 %+v", updated)
	}
	if updated.Upstream == nil || *updated.Upstream {
		t.Fatalf("direct 的老开关应同步成 false，实际 %v", updated.Upstream)
	}
	// 老 bool 兼容：只带 upstream=true→follow，只带 false→direct。
	applyInboundRequest(&updated, inboundRequest{Upstream: boolPtr(true)}, false)
	if updated.UpstreamMode != "follow" {
		t.Fatalf("老 bool true 应推导成 follow，实际 %q", updated.UpstreamMode)
	}
	applyInboundRequest(&updated, inboundRequest{Upstream: boolPtr(false)}, false)
	if updated.UpstreamMode != "direct" {
		t.Fatalf("老 bool false 应推导成 direct，实际 %q", updated.UpstreamMode)
	}
	// 非法档位归一化成 follow（不报错，由 validateInbound 兜底时才报）。
	applyInboundRequest(&updated, inboundRequest{UpstreamMode: "bogus"}, false)
	if updated.UpstreamMode != "follow" {
		t.Fatalf("非法档位应归一化成 follow，实际 %q", updated.UpstreamMode)
	}
}

// TestUpstreamModeAPI1451：custom 全流程走接口——建、列表脱敏、
// 留空保密码、换地址清密码、校验 400、切 direct 清字段、文档下发。
func TestUpstreamModeAPI1451(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	cookie := loginTestCookie(t, h)
	id, _ := createNode1400(t, h, cookie, "测试机", "203.0.113.1")
	base := "/api/v1/nodes/" + itoa1400(id)
	put := func(path, body string) (int, map[string]any) {
		t.Helper()
		code, resp := authed1400(t, h, cookie, "PUT", path, body)
		return code, respMap1400(t, resp)
	}
	// 新建 custom 入站：上游挪到孪生上——原入站回直连（回包 direct），
	// 孪生 ss-8388-C 带 custom＋host＋has_password，不带密码明文。
	ibID, created := createInbound1401(t, h, cookie, id,
		`{"inbound_tag":"ss-8388","protocol":"shadowsocks","transport":"tcp","security":"none","port":8388,"ss_method":"aes-256-gcm","upstream_mode":"custom","upstream_host":"203.0.113.10","upstream_port":1080,"upstream_username":"u1","upstream_password":"p1"}`)
	if created["upstream_mode"] != "direct" || created["upstream"] != false {
		t.Fatalf("新建 custom 后原入站应回直连，实际 %v", created)
	}
	if _, has := created["upstream_password"]; has {
		t.Fatalf("回包不应带 upstream_password 明文：%v", created)
	}
	// 列表视图同样脱敏：密码只回 has_password（在孪生上）。
	list := listInbounds1401(t, h, cookie, id)
	ib := inboundByTag1401(list, "ss-8388-C")
	if ib == nil {
		t.Fatalf("列表里找不到孪生 ss-8388-C")
	}
	if ib["upstream_mode"] != "custom" || ib["upstream_host"] != "203.0.113.10" || ib["upstream_has_password"] != true {
		t.Fatalf("列表里孪生 custom 入站不对：%v", ib)
	}
	if _, has := ib["upstream_password"]; has {
		t.Fatalf("列表不应带 upstream_password 明文：%v", ib)
	}
	// 同地址改端口、密码留空：密码保留（改的是原入站，同步到孪生）。
	if code, m := put(base+"/inbounds/"+itoa1400(ibID), `{"upstream_mode":"custom","upstream_host":"203.0.113.10","upstream_port":1081}`); code != 200 {
		t.Fatalf("同地址改端口应 200，实际 %d：%v", code, m)
	}
	ib = inboundByTag1401(listInbounds1401(t, h, cookie, id), "ss-8388-C")
	if ib["upstream_has_password"] != true || ib["upstream_port"] != float64(1081) {
		t.Fatalf("同地址留空时密码应保留、端口应改成 1081，实际 %v", ib)
	}
	// 换地址、密码留空：密码清掉（旧凭证不带过去）。
	if code, m := put(base+"/inbounds/"+itoa1400(ibID), `{"upstream_mode":"custom","upstream_host":"203.0.113.20","upstream_port":1080}`); code != 200 {
		t.Fatalf("换地址应 200，实际 %d：%v", code, m)
	}
	ib = inboundByTag1401(listInbounds1401(t, h, cookie, id), "ss-8388-C")
	hasPw, _ := ib["upstream_has_password"].(bool)
	user, _ := ib["upstream_username"].(string)
	if hasPw || user != "" {
		t.Fatalf("换地址留空时孪生上的凭证应清掉，实际 %v", ib)
	}
	// custom 缺地址／端口越界：400。用一个没有自定义地址的新入站测
	// （它没有旧地址可“留空不改”，空地址直接被校验拦住）。
	ibID3, _ := createInbound1401(t, h, cookie, id,
		`{"inbound_tag":"ss-8391","protocol":"shadowsocks","transport":"tcp","security":"none","port":8391,"ss_method":"aes-256-gcm"}`)
	if code, _ := put(base+"/inbounds/"+itoa1400(ibID3), `{"upstream_mode":"custom","upstream_port":1080}`); code != 400 {
		t.Fatalf("custom 缺地址应 400，实际 %d", code)
	}
	if code, _ := put(base+"/inbounds/"+itoa1400(ibID3), `{"upstream_mode":"custom","upstream_host":"203.0.113.20","upstream_port":70000}`); code != 400 {
		t.Fatalf("custom 端口越界应 400，实际 %d", code)
	}
	// 切到 direct：自定义字段全清；再建一个 follow 入站，文档下发
	// 时 custom 字段原样、follow 的 flag 为 true。
	if code, m := put(base+"/inbounds/"+itoa1400(ibID), `{"upstream_mode":"direct"}`); code != 200 {
		t.Fatalf("切 direct 应 200，实际 %d：%v", code, m)
	}
	ib = inboundByTag1401(listInbounds1401(t, h, cookie, id), "ss-8388")
	host, _ := ib["upstream_host"].(string)
	if ib["upstream_mode"] != "direct" || host != "" {
		t.Fatalf("切 direct 后自定义字段应清掉，实际 %v", ib)
	}
	ibID2, _ := createInbound1401(t, h, cookie, id,
		`{"inbound_tag":"ss-8389","protocol":"shadowsocks","transport":"tcp","security":"none","port":8389,"ss_method":"aes-256-gcm","upstream_mode":"custom","upstream_host":"203.0.113.30","upstream_port":1080,"upstream_username":"u2","upstream_password":"p2"}`)
	_ = ibID2
	s.nodes.mu.Lock()
	doc := s.nodes.configDocOf(s.nodes.getNode(id), nil)
	s.nodes.mu.Unlock()
	b, _ := json.Marshal(doc)
	var docMap map[string]any
	if err := json.Unmarshal(b, &docMap); err != nil {
		t.Fatal(err)
	}
	inbounds, _ := docMap["inbounds"].([]any)
	byTag := map[string]map[string]any{}
	for _, raw := range inbounds {
		if m, ok := raw.(map[string]any); ok {
			byTag[m["inbound_tag"].(string)] = m
		}
	}
	// custom 字段下发到孪生上（原入站是 direct）；原入站下发 direct。
	custom := byTag["ss-8389-C"]
	if custom == nil || custom["upstream_mode"] != "custom" || custom["upstream_host"] != "203.0.113.30" || custom["upstream_port"] != float64(1080) || custom["upstream_username"] != "u2" || custom["upstream_password"] != "p2" {
		t.Fatalf("下发文档的孪生 custom 字段不对：%v", custom)
	}
	orig := byTag["ss-8389"]
	if orig == nil || orig["upstream_mode"] != "direct" || orig["upstream"] != false {
		t.Fatalf("下发文档的原入站应是 direct：%v", orig)
	}
	direct := byTag["ss-8388"]
	if direct["upstream_mode"] != "direct" || direct["upstream"] != false {
		t.Fatalf("下发文档的 direct 入站不对：%v", direct)
	}
	// 再建一个默认入站（不带档位）：文档里是 follow，flag true。
	_, _ = createInbound1401(t, h, cookie, id,
		`{"inbound_tag":"ss-8390","protocol":"shadowsocks","transport":"tcp","security":"none","port":8390,"ss_method":"aes-256-gcm"}`)
	s.nodes.mu.Lock()
	doc = s.nodes.configDocOf(s.nodes.getNode(id), nil)
	s.nodes.mu.Unlock()
	b, _ = json.Marshal(doc)
	if err := json.Unmarshal(b, &docMap); err != nil {
		t.Fatal(err)
	}
	inbounds, _ = docMap["inbounds"].([]any)
	for _, raw := range inbounds {
		if m, ok := raw.(map[string]any); ok && m["inbound_tag"] == "ss-8390" {
			if m["upstream_mode"] != "follow" || m["upstream"] != true {
				t.Fatalf("默认入站下发应为 follow/true，实际 %v", m)
			}
		}
	}
}

// TestUpstreamModeDocs1451：教程与 CHANGELOG 都有 1.4.51 三档＋迁移说明。
func TestUpstreamModeDocs1451(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	for _, want := range []string{
		`一个入站一个上游`,
		`跟随节点（默认）`,
		`自定义上游`,
		`老数据迁移`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("面板内教程页缺 1.4.51 上游说明：%s", want)
		}
	}
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	tmd := string(tut)
	for _, want := range []string{
		`一个入站一个上游（面板版本 1.4.51 起）`,
		`**老数据迁移**`,
		`1.4.48 的入站开关开 → 跟随节点`,
	} {
		if !strings.Contains(tmd, want) {
			t.Fatalf("TUTORIAL.md 缺 1.4.51 上游说明：%s", want)
		}
	}
	cl, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	if !strings.Contains(string(cl), "## v1.4.51") {
		t.Fatalf("CHANGELOG.md 缺 v1.4.51 一节")
	}
}
