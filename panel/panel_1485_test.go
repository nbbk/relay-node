package main

// 面板 1.4.85：订阅转换工具页（独立工具页，读别家机场的订阅、挑节点
// 单独导出分发）。只做转换和读取提取，不写节点库、不动现有订阅、
// 不新增后台任务；拉取只在用户点的时候做一次，带超时与大小上限。
//
//   - 前端接线：PAGES push subconvert（复用 links 页图标，不另写 SVG）、
//     MANAGER_PAGES 在 nodes 后插 subconvert、loadPage 分支、
//     loadSubConvert/renderSubConvert、解析器 scParse*（三格式嗅探：
//     sing-box JSON → base64/明文链接列表 → Clash YAML）、INFO_NOTES
//     h196–h200、index.html 骨架、style.css 两栏。
//   - 后端接口（subconvert.go）：fetch（SSRF 防护＋HTML 明报错）、
//     check（TCP 拨号）、generate（现生成 blob＋公开 /sc/ 链接）、
//     qr、records（记／列／删／清空）、公开拉取 /sc/{token}。
//   - 教程同步（2026-12-07 长期规矩）：面板内教程页订阅与分组子选项卡
//     与仓库 TUTORIAL.md 第 5 章都有订阅转换一节。
//   - 文案修法（用户 2026-12-07 点，顺手放进本版）：h195“按节点”的
//     “!”说明不再写具体节点名举例，改成通用说法；本版所有 INFO_NOTES
//     与教程文案扫过一遍，用户可见文案里不再写死具体节点名／IP／域名。

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestVersion1485(t *testing.T) {
	// CHANGELOG v1.4.85 一节置顶，在 v1.4.84 之上，提到订阅／转换。
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.85") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.85 一节")
	}
	if strings.Index(s, "### v1.4.85") > strings.Index(s, "### v1.4.84") {
		t.Fatal("CHANGELOG.md 里 v1.4.85 一节应在 v1.4.84 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.85"):]
	for _, want := range []string{"订阅", "转换"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.85 一节应提到：%s", want)
		}
	}
	// 前端接线。
	aj, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`PAGES.push({ id: 'subconvert', title: '订阅转换', icon: PAGES.find((p) => p.id === 'links').icon });`,
		`const MANAGER_PAGES = ['trafficdash', 'central', 'subscription', 'nodes', 'subconvert', 'tutorial', 'settings']`,
		`else if (page === 'subconvert') return loadSubConvert();`,
		`async function loadSubConvert()`,
		`function renderSubConvert()`,
		`function scParseContent(`,
		`function scParseLinkList(`,
		`function scParseClash(`,
		`function scParseSingbox(`,
		`function scBuildLink(`,
		`function scFinalLink(`,
		`function scDetectFormat(`,
		`function scParseLink(`,
		`function scB64decodeLoose(`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 的订阅转换应有：%s", want)
		}
	}
	for i := 196; i <= 200; i++ {
		if !strings.Contains(js, `"h`+strconv.Itoa(i)+`": {`) {
			t.Fatalf("INFO_NOTES 缺 h%d（订阅转换说明）", i)
		}
	}
	// h195 不再写具体节点名举例（用户 2026-12-07 点的文案修法）。
	re := regexp.MustCompile(`"h195": \{"title": "[^"]*", "body": "((?:[^"\\]|\\.)*)"`)
	m := re.FindStringSubmatch(js)
	if m == nil {
		t.Fatal("INFO_NOTES 里找不到 h195")
	}
	for _, bad := range []string{"9929", "美国-洛杉矶"} {
		if strings.Contains(m[1], bad) {
			t.Fatalf("INFO_NOTES h195 不应再写具体节点名 %q", bad)
		}
	}
	// 全部 INFO_NOTES body 里不出现具体节点名／IP／域名（代码注释不算）。
	reAll := regexp.MustCompile(`"h(\d+)": \{"title": "([^"]*)", "body": "((?:[^"\\]|\\.)*)"(, "bodyManager": "((?:[^"\\]|\\.)*)")?(, "tut": ("[a-z]+"|null))?\}`)
	for _, mm := range reAll.FindAllStringSubmatch(js, -1) {
		body := mm[3]
		if mm[5] != "" {
			body += " " + mm[5]
		}
		for _, bad := range []string{"9929", "美国-洛杉矶", "美国01", "测试机", "930327", "jiankong", "23.129", "166.0.17", "154.40"} {
			if strings.Contains(body, bad) {
				t.Fatalf("INFO_NOTES h%s 的 body 不应写死 %q", mm[1], bad)
			}
		}
	}
	// index.html 里有转换页骨架；style.css 里有两栏与生成链接虚线框。
	html, err := os.ReadFile(filepath.Join("web", "index.html"))
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	for _, want := range []string{`id="page-subconvert"`, `id="subconvert-body"`, "订阅转换工具（1.4.85 起）"} {
		if !strings.Contains(string(html), want) {
			t.Fatalf("index.html 里应有订阅转换：%s", want)
		}
	}
	css, err := os.ReadFile(filepath.Join("web", "style.css"))
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	for _, want := range []string{".sc-cols", ".sc-gen-box", ".drop-zone"} {
		if !strings.Contains(string(css), want) {
			t.Fatalf("style.css 里应有订阅转换样式：%s", want)
		}
	}
	// 教程同步：面板内教程页订阅与分组子选项卡与仓库 TUTORIAL.md 第 5 章
	// 都有订阅转换一节；仓库教程里不含具体节点名“美国-洛杉矶”。
	for _, want := range []string{
		"订阅转换工具（1.4.85 起）",
		"导入四路",
		"三种格式自动识别",
		"导出时节点保持原名",
		"记录不写节点库、不进订阅",
	} {
		if !strings.Contains(string(html), want) {
			t.Fatalf("面板内教程页（tut-panel-subscription）应讲订阅转换：%s", want)
		}
	}
	tut, err := os.ReadFile(filepath.Join("..", "TUTORIAL.md"))
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	sec5 := string(tut)
	if i := strings.Index(sec5, "## 5 订阅与分组"); i >= 0 {
		sec5 = sec5[i:]
		if j := strings.Index(sec5, "## 6 "); j >= 0 {
			sec5 = sec5[:j]
		}
	}
	for _, want := range []string{
		"订阅转换工具（面板版本 1.4.85 起）",
		"导入四路",
		"三种格式自动识别",
		"导出时节点保持原名",
		"记录不写节点库、不进订阅",
	} {
		if !strings.Contains(sec5, want) {
			t.Fatalf("仓库 TUTORIAL.md 第 5 章应讲订阅转换：%s", want)
		}
	}
	if strings.Contains(string(tut), "美国-洛杉矶") {
		t.Fatal("TUTORIAL.md 里不应再写死具体节点名“美国-洛杉矶”")
	}
}

// subConvertCall1485 直接调一个 subconvert 处理函数，返回状态码与 JSON 体。
func subConvertCall1485(t *testing.T, h func(http.ResponseWriter, *http.Request), method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h(rec, req)
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("%s %s 返回的不是 JSON：%v（%s）", method, path, err, rec.Body.String())
	}
	return rec.Code, m
}

// TestSubConvertFetchSSRF1485 拉取保护：只接受公开 http(s)，不带
// userinfo，不拉内网地址；HTML 正文（登录页／验证页）明报错。
func TestSubConvertFetchSSRF1485(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	cases := []struct {
		url  string
		want string
	}{
		{"ftp://example.com/sub", "只接受 http(s) 订阅链接"},
		{"http://127.0.0.1:8080/sub", "不拉取内网地址"},
		{"http://10.0.0.1/sub", "不拉取内网地址"},
		{"http://192.168.1.1/sub", "不拉取内网地址"},
		{"http://user:pass@example.com/sub", "链接里不能带账号密码"},
		{"", "只接受 http(s) 订阅链接"},
		{"http:///sub", "链接里没有地址"},
	}
	for _, c := range cases {
		code, m := subConvertCall1485(t, s.handleSubConvertFetch, "POST", "/api/v1/subconvert/fetch", `{"url":`+strconv.Quote(c.url)+`}`)
		if code != 400 {
			t.Fatalf("fetch %q 应回 400，实际 %d：%v", c.url, code, m)
		}
		if m["ok"] != false || !strings.Contains(m["error"].(string), c.want) {
			t.Fatalf("fetch %q 报错应含 %q，实际 %v", c.url, c.want, m)
		}
	}
	// localhost 不是字面量 IP，走解析后同样拦在拨号前（拨 127.0.0.1）。
	code, m := subConvertCall1485(t, s.handleSubConvertFetch, "POST", "/api/v1/subconvert/fetch", `{"url":"http://localhost:8080/sub"}`)
	if code != 400 || m["ok"] != false {
		t.Fatalf("fetch localhost 应回 400，实际 %d：%v", code, m)
	}
	// HTML 判定与 userinfo 解析（纯函数，不走网络）。
	if !scLooksLikeHTML("<!DOCTYPE html><html><body>login</body></html>") || !scLooksLikeHTML("  <HTML lang=\"en\">") || scLooksLikeHTML("vless://uuid@203.0.113.10:443#x") || scLooksLikeHTML("dHJvamFuOi8v") {
		t.Fatal("scLooksLikeHTML 判定不对：HTML 应认、订阅内容不应认")
	}
	ui := parseSubUserinfo("upload=100; download=200; total=1000; expire=1790000000")
	if ui["upload"] != 100 || ui["download"] != 200 || ui["total"] != 1000 || ui["expire"] != 1790000000 {
		t.Fatalf("parseSubUserinfo 解析不对：%v", ui)
	}
	if len(parseSubUserinfo("")) != 0 || len(parseSubUserinfo("garbage; upload=abc")) != 0 {
		t.Fatal("parseSubUserinfo 空串／非法值应解析出空表")
	}
}

// TestSubConvertCheck1485 连通性检测：TCP 拨号，只证明端口开着；
// 空列表与超 50 个直接 400；无效节点不拨号、直接判不通。
func TestSubConvertCheck1485(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	old := probeDial
	defer func() { probeDial = old }()
	probeDial = func(network, address string, timeout time.Duration) (net.Conn, error) {
		if strings.HasPrefix(address, "203.0.113.10:") {
			c1, c2 := net.Pipe()
			defer c2.Close()
			return c1, nil
		}
		return nil, errTestDial1485
	}
	code, m := subConvertCall1485(t, s.handleSubConvertCheck, "POST", "/api/v1/subconvert/check",
		`{"nodes":[{"host":"203.0.113.10","port":443},{"host":"203.0.113.11","port":443},{"host":"","port":0}]}`)
	if code != 200 {
		t.Fatalf("check 应回 200，实际 %d：%v", code, m)
	}
	results, _ := m["results"].([]any)
	if len(results) != 3 {
		t.Fatalf("check 应回 3 个结果，实际 %v", m["results"])
	}
	if results[0].(map[string]any)["ok"] != true || results[1].(map[string]any)["ok"] != false || results[2].(map[string]any)["ok"] != false {
		t.Fatalf("check 结果不对（通／不通／无效）：%v", results)
	}
	for _, body := range []string{`{"nodes":[]}`, `{"nodes":[` + strings.Repeat(`{"host":"203.0.113.10","port":443},`, 50) + `{"host":"203.0.113.10","port":443}]}`} {
		code, m := subConvertCall1485(t, s.handleSubConvertCheck, "POST", "/api/v1/subconvert/check", body)
		if code != 400 {
			t.Fatalf("check 空列表／超 50 个应回 400，实际 %d：%v", code, m)
		}
	}
}

var errTestDial1485 = &testDialError1485{}

type testDialError1485 struct{}

func (e *testDialError1485) Error() string { return "test dial refused" }

// TestSubConvertQR1485 二维码：任意链接出 data URI；空链接与超长链接 400。
func TestSubConvertQR1485(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	code, m := subConvertCall1485(t, s.handleSubConvertQR, "POST", "/api/v1/subconvert/qr",
		`{"url":"vless://550e8400-e29b-41d4-a716-446655440000@203.0.113.10:443?encryption=none#Test-1"}`)
	if code != 200 {
		t.Fatalf("qr 应回 200，实际 %d：%v", code, m)
	}
	qr, _ := m["qr"].(string)
	if !strings.HasPrefix(qr, "data:image/") {
		t.Fatalf("qr 应回 data URI，实际 %.40s", qr)
	}
	for _, body := range []string{`{"url":""}`, `{"url":"` + strings.Repeat("x", 2049) + `"}`} {
		code, m := subConvertCall1485(t, s.handleSubConvertQR, "POST", "/api/v1/subconvert/qr", body)
		if code != 400 {
			t.Fatalf("qr 空链接／超长链接应回 400，实际 %d：%v", code, m)
		}
	}
}

// scMux1485 给需要 PathValue 的接口（删记录、公开拉取）搭一个本地 mux，
// 绕过 requireAuth（测试直接调处理函数，不走登录）。
func scMux1485(s *Server) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE /api/v1/subconvert/records/{id}", s.handleSubConvertRecordsDelete)
	mux.HandleFunc("GET /sc/{token}", s.handleSubConvertServe)
	return mux
}

func scServe1485(t *testing.T, mux *http.ServeMux, token string) (int, string) {
	t.Helper()
	req := httptest.NewRequest("GET", "/sc/"+token, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// TestSubConvertGenerateRecords1485 生成→记记录→公开拉取→删记录后
// 公开 404→一键清空，全链路端到端。
func TestSubConvertGenerateRecords1485(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	links := []string{
		"vless://550e8400-e29b-41d4-a716-446655440000@203.0.113.10:443?encryption=none#Test-1",
		"trojan://pass@203.0.113.11:443#Test-2",
	}
	body, _ := json.Marshal(map[string]any{"links": links})
	code, m := subConvertCall1485(t, s.handleSubConvertGenerate, "POST", "/api/v1/subconvert/generate", string(body))
	if code != 200 {
		t.Fatalf("generate 应回 200，实际 %d：%v", code, m)
	}
	token, _ := m["token"].(string)
	if len(token) != 24 {
		t.Fatalf("generate 应回 24 位 token，实际 %q", token)
	}
	subLink, _ := m["sub_link"].(string)
	if !strings.Contains(subLink, "/sc/"+token) || !strings.Contains(subLink, "n=2") {
		t.Fatalf("generate 的 sub_link 应含 /sc/<token> 与 n=2，实际 %q", subLink)
	}
	if m["n"] != float64(2) {
		t.Fatalf("generate 应回 n=2，实际 %v", m["n"])
	}
	subQR, _ := m["sub_qr"].(string)
	if subQR != "" && !strings.HasPrefix(subQR, "data:image/") {
		t.Fatalf("generate 的 sub_qr 应是 data URI 或空，实际 %.40s", subQR)
	}
	if code, _ := subConvertCall1485(t, s.handleSubConvertGenerate, "POST", "/api/v1/subconvert/generate", `{"links":[]}`); code != 400 {
		t.Fatalf("generate 空链接列表应回 400，实际 %d", code)
	}
	// 记一条分发记录（节点必须带 link，否则“节点不对”）。
	nodes := []scRecordNode{
		{Name: "Test-1", Proto: "vless", Host: "203.0.113.10", Port: 443, Link: links[0]},
		{Name: "Test-2", Proto: "trojan", Host: "203.0.113.11", Port: 443, Link: links[1]},
	}
	recBody, _ := json.Marshal(map[string]any{
		"token": token, "to": "小明", "source": "example.com", "expires_at": "2027-01-15", "nodes": nodes,
	})
	code, m = subConvertCall1485(t, s.handleSubConvertRecordsCreate, "POST", "/api/v1/subconvert/records", string(recBody))
	if code != 200 {
		t.Fatalf("记分发记录应回 200，实际 %d：%v", code, m)
	}
	rec, _ := m["record"].(map[string]any)
	recID, _ := rec["id"].(string)
	if !strings.HasPrefix(recID, "scr-") {
		t.Fatalf("记录 ID 应以 scr- 开头，实际 %q", recID)
	}
	if rec["sub_link"] == "" {
		t.Fatal("记录里应保留生成的订阅链接")
	}
	// 校验失败：没填给谁、token 没生成过、到期格式不对、节点为空。
	for _, bad := range []string{
		`{"token":"` + token + `","to":"","source":"example.com","nodes":[{"name":"x","proto":"vless","host":"203.0.113.10","port":443,"link":"vless://a@203.0.113.10:443"}]}`,
		`{"token":"no-such-token","to":"小明","source":"example.com","nodes":[{"name":"x","proto":"vless","host":"203.0.113.10","port":443,"link":"vless://a@203.0.113.10:443"}]}`,
		`{"token":"` + token + `","to":"小明","source":"example.com","expires_at":"2027/01/15","nodes":[{"name":"x","proto":"vless","host":"203.0.113.10","port":443,"link":"vless://a@203.0.113.10:443"}]}`,
		`{"token":"` + token + `","to":"小明","source":"example.com","nodes":[]}`,
	} {
		code, _ := subConvertCall1485(t, s.handleSubConvertRecordsCreate, "POST", "/api/v1/subconvert/records", bad)
		if code != 400 {
			t.Fatalf("记分发记录校验失败应回 400，实际 %d：%s", code, bad)
		}
	}
	// 列出记录：1 条。
	code, m = subConvertCall1485(t, s.handleSubConvertRecordsList, "GET", "/api/v1/subconvert/records", "")
	if code != 200 {
		t.Fatalf("列分发记录应回 200，实际 %d：%v", code, m)
	}
	list, _ := m["records"].([]any)
	if len(list) != 1 {
		t.Fatalf("列分发记录应有 1 条，实际 %v", m["records"])
	}
	// 公开拉取（v1.4.93：返回体是 Clash YAML，带分组与通用规则；明文
	// 链接列表与 base64 FlClash 都不认——前者无分组、后者 FlClash 只当
	// 链接列表解析，同样无分组）。
	mux := scMux1485(s)
	code, body2 := scServe1485(t, mux, token)
	if code != 200 {
		t.Fatalf("公开拉取应回 200，实际 %d：%s", code, body2)
	}
	for _, want := range []string{
		"proxy-groups:", "name: \"自动选择\"", "name: \"GLOBAL\"",
		"name: \"手动选择\"", "  - GEOIP,CN,DIRECT",
		"  - GEOSITE,CN,DIRECT", "  - MATCH,手动选择",
		"Test-1", "Test-2",
	} {
		if !strings.Contains(body2, want) {
			t.Fatalf("公开拉取的正文应含 %q，实际：\n%s", want, body2)
		}
	}
	for _, proto := range []string{"vless://", "trojan://", "vmess://"} {
		if strings.Contains(body2, proto) {
			t.Fatalf("公开拉取的正文不应含明文 %s 链接，实际：\n%s", proto, body2)
		}
	}
	if code, _ := scServe1485(t, mux, "no-such-token"); code != 404 {
		t.Fatalf("公开拉取不存在的 token 应回 404，实际 %d", code)
	}
	// 删记录：链接跟着删，公开再拉 404；列表空了。
	req := httptest.NewRequest("DELETE", "/api/v1/subconvert/records/"+recID, nil)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req)
	if rec2.Code != 200 {
		t.Fatalf("删分发记录应回 200，实际 %d：%s", rec2.Code, rec2.Body.String())
	}
	if code, _ := scServe1485(t, mux, token); code != 404 {
		t.Fatalf("删记录后公开拉取应回 404，实际 %d", code)
	}
	code, m = subConvertCall1485(t, s.handleSubConvertRecordsList, "GET", "/api/v1/subconvert/records", "")
	if list, _ := m["records"].([]any); len(list) != 0 {
		t.Fatalf("删记录后列表应为空，实际 %v", m["records"])
	}
	// 删不存在的记录 404。
	req = httptest.NewRequest("DELETE", "/api/v1/subconvert/records/scr-deadbeefcafe", nil)
	rec2 = httptest.NewRecorder()
	mux.ServeHTTP(rec2, req)
	if rec2.Code != 404 {
		t.Fatalf("删不存在的记录应回 404，实际 %d", rec2.Code)
	}
	// 一键清空：再建一条记录，清掉后记录与链接一起没。
	code, m = subConvertCall1485(t, s.handleSubConvertGenerate, "POST", "/api/v1/subconvert/generate", string(body))
	token2, _ := m["token"].(string)
	recBody2, _ := json.Marshal(map[string]any{
		"token": token2, "to": "小红", "source": "example.com", "nodes": nodes,
	})
	if code, _ := subConvertCall1485(t, s.handleSubConvertRecordsCreate, "POST", "/api/v1/subconvert/records", string(recBody2)); code != 200 {
		t.Fatalf("第二条记录应记上，实际 %d", code)
	}
	if code, _ := subConvertCall1485(t, s.handleSubConvertRecordsClear, "POST", "/api/v1/subconvert/records/clear", `{}`); code != 200 {
		t.Fatalf("一键清空应回 200，实际 %d", code)
	}
	code, m = subConvertCall1485(t, s.handleSubConvertRecordsList, "GET", "/api/v1/subconvert/records", "")
	if list, _ := m["records"].([]any); len(list) != 0 {
		t.Fatalf("清空后列表应为空，实际 %v", m["records"])
	}
	if code, _ := scServe1485(t, mux, token2); code != 404 {
		t.Fatalf("清空后公开拉取应回 404，实际 %d", code)
	}
}

// TestSubConvertBackup1485 备份导出／导入带 subconvert_records.json：
// 导出含记录与 blob；导入到另一台服务器后记录与公开拉取都回来。
func TestSubConvertBackup1485(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	// applyImportPayload 会把导出里的 config.toml 写回，测试夹具默认是空文件，
	// 先给源服务器补一份最小配置（panel_1429 同款），否则导出里的 ConfigToml 为空、恢复时校验失败。
	if err := os.WriteFile(filepath.Join(s.env.RealmDir, "config.toml"), []byte("[[endpoints]]\nlisten = \"0.0.0.0:24443\"\nremote = \"203.0.113.1:24443\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	links := []string{"vless://550e8400-e29b-41d4-a716-446655440000@203.0.113.10:443?encryption=none#Test-1"}
	body, _ := json.Marshal(map[string]any{"links": links})
	_, m := subConvertCall1485(t, s.handleSubConvertGenerate, "POST", "/api/v1/subconvert/generate", string(body))
	token, _ := m["token"].(string)
	nodes := []scRecordNode{{Name: "Test-1", Proto: "vless", Host: "203.0.113.10", Port: 443, Link: links[0]}}
	recBody, _ := json.Marshal(map[string]any{"token": token, "to": "小明", "source": "example.com", "nodes": nodes})
	if code, _ := subConvertCall1485(t, s.handleSubConvertRecordsCreate, "POST", "/api/v1/subconvert/records", string(recBody)); code != 200 {
		t.Fatalf("记分发记录应回 200，实际 %d", code)
	}
	raw, _ := json.Marshal(s.exportData())
	var exported map[string]any
	if err := json.Unmarshal(raw, &exported); err != nil {
		t.Fatalf("备份导出应是 JSON：%v", err)
	}
	sc, ok := exported["subconvert_records"].(map[string]any)
	if !ok {
		t.Fatalf("备份导出应含 subconvert_records，实际 keys：%v", exported)
	}
	recs, _ := sc["records"].([]any)
	if len(recs) != 1 {
		t.Fatalf("备份里的分发记录应有 1 条，实际 %v", sc["records"])
	}
	blobs, _ := sc["blobs"].(map[string]any)
	if _, ok := blobs[token]; !ok {
		t.Fatalf("备份里的 blob 应含 token %q，实际 %v", token, blobs)
	}
	var p importPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("备份导出应能解析成 importPayload：%v", err)
	}
	dst := newTestServer1349(t, t.TempDir())
	// applyImportPayload 会写回 config.toml，测试夹具默认是空文件，先补一份最小配置（panel_1429 同款）。
	if err := os.WriteFile(filepath.Join(dst.env.RealmDir, "config.toml"), []byte("[[endpoints]]\nlisten = \"0.0.0.0:24443\"\nremote = \"203.0.113.1:24443\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, fail := dst.applyImportPayload(p, importApplyOpts{
		preBackupLabel: "测试", auditAction: "测试恢复", auditDetail: "订阅转换备份恢复测试",
		restartWarnPrefix: "导入成功，但重启失败：", user: "test",
	}); fail != nil {
		t.Fatalf("恢复应成功，实际失败：%v", fail)
	}
	dst.subConvert.mu.Lock()
	nRecs := len(dst.subConvert.data.Records)
	_, hasBlob := dst.subConvert.data.Blobs[token]
	dst.subConvert.mu.Unlock()
	if nRecs != 1 || !hasBlob {
		t.Fatalf("恢复后记录与 blob 应读回，实际 %d 条记录、blob 在否 %v", nRecs, hasBlob)
	}
	if code, body2 := scServe1485(t, scMux1485(dst), token); code != 200 {
		t.Fatalf("恢复后公开拉取应回 200，实际 %d：%s", code, body2)
	} else if !strings.Contains(body2, "Test-1") || !strings.Contains(body2, "proxy-groups:") {
		// v1.4.93：公开拉取返回 Clash YAML，正文含节点名与分组。
		t.Fatalf("恢复后公开拉取的 Clash YAML 应含节点名与分组，实际 %d：%s", code, body2)
	}
}
