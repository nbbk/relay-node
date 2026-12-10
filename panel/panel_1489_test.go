package main

// 面板 1.4.89：/sc/ 分发订阅改成返回 base64（通用订阅格式）。
//
// 背景（用户 2026-12-08 报）：订阅转换生成的 /sc/ 订阅导入 FlClash 是空的
// （删记录之前导入的，不是 404），自家客户端已正常；served 内容已验是好的
// （80 行干净），剩下变量是响应格式——目前 /sc/ 返回明文链接列表，部分
// 客户端不认。修法：handleSubConvertServe 直接写出存储的 base64 串
// （blob.Content 本来就是 base64 存的），不再解码成明文；token 不存在或
// 已删仍 404，存储内容非法仍 500，Content-Type 保持 text/plain。
// 消费方核对：自家客户端 parseLinkList 认 base64（正文无 :// 先解 base64
// 再按行解析）；Worker /sc/ 只透传字节，不用改；网关自检只测 /sub/ 与 /m/
// 两类，不含 /sc/；前端“复制链接/下载 .txt”走 scExportLinks 明文，不动。
// 教程同步：TUTORIAL.md 与面板内教程订阅转换一节各补 base64 一句。
//
// 1.4.93 已改：/sc/ 改成返回 Clash YAML（分组面板的、规则市面通用），
// 见 panel_1493_test.go；本文件只保留 1.4.89 的版本断言与改后的
// 服务端行为断言（404/500 仍在，base64 部分已按新行为重写）。

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVersion1489 CHANGELOG v1.4.89 一节置顶，在 v1.4.88 之上，提到 base64
// 与 FlClash；VERSION 文件是 1.4.89；TUTORIAL.md 版本现状句是 1.4.89；
// TUTORIAL.md 订阅转换一节提到 base64。
func TestVersion1489(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.89") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.89 一节")
	}
	if strings.Index(s, "### v1.4.89") > strings.Index(s, "### v1.4.88") {
		t.Fatal("CHANGELOG.md 里 v1.4.89 一节应在 v1.4.88 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.89"):]
	for _, want := range []string{"base64", "FlClash"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.89 一节应提到：%s", want)
		}
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.102" {
		t.Fatalf("VERSION 文件应为 1.4.102，实际是 %s", strings.TrimSpace(string(vb)))
	}
	tut, err := os.ReadFile(filepath.Join("..", "TUTORIAL.md"))
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.102** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.102")
	}
	if !strings.Contains(string(tut), "Clash YAML") {
		t.Fatal("TUTORIAL.md 订阅转换一节应提到 Clash YAML（1.4.93 起 /sc/ 返回 Clash YAML）")
	}
}

// scServeFull1489 拉一次 /sc/{token}，返回状态码、Content-Type 与原样正文。
func scServeFull1489(t *testing.T, mux *http.ServeMux, token string) (int, string, string) {
	t.Helper()
	req := httptest.NewRequest("GET", "/sc/"+token, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec.Code, rec.Header().Get("Content-Type"), rec.Body.String()
}

// TestSubConvertServeClashYAML1489 生成→公开拉取（1.4.93 改后）：
// 返回体是 Clash YAML（带分组与通用规则），不是 base64；正文里没有
// 明文链接；Content-Type 是 text/yaml；不存在的 token 404；存储内容
// 非法（解不开 base64）500。
func TestSubConvertServeClashYAML1489(t *testing.T) {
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
	if token == "" {
		t.Fatal("generate 应回 token")
	}
	mux := scMux1485(s)
	code, ctype, respBody := scServeFull1489(t, mux, token)
	if code != 200 {
		t.Fatalf("公开拉取应回 200，实际 %d：%s", code, respBody)
	}
	if !strings.HasPrefix(ctype, "text/yaml") {
		t.Fatalf("公开拉取 Content-Type 应是 text/yaml，实际 %q", ctype)
	}
	for _, want := range []string{
		"proxy-groups:", "name: \"自动选择\"", "name: \"GLOBAL\"",
		"name: \"手动选择\"", "  - GEOIP,CN,DIRECT",
		"  - GEOSITE,CN,DIRECT", "  - MATCH,手动选择",
		"Test-1", "Test-2",
	} {
		if !strings.Contains(respBody, want) {
			t.Fatalf("公开拉取的正文应含 %q，实际：\n%s", want, respBody)
		}
	}
	for _, proto := range []string{"vless://", "trojan://", "vmess://"} {
		if strings.Contains(respBody, proto) {
			t.Fatalf("公开拉取的正文不应含明文 %s 链接，实际：\n%s", proto, respBody)
		}
	}
	if _, err := base64.StdEncoding.DecodeString(respBody); err == nil {
		t.Fatalf("公开拉取的正文不应是 base64（1.4.93 起返回 Clash YAML）")
	}
	if code, _, _ := scServeFull1489(t, mux, "no-such-token"); code != http.StatusNotFound {
		t.Fatalf("公开拉取不存在的 token 应回 404，实际 %d", code)
	}
	// 存储内容非法：直接放一条解不开 base64 的 blob，应回 500。
	s.subConvert.mu.Lock()
	s.subConvert.data.Blobs["badtoken1489"] = scBlob{Content: "!!!not-base64!!!", CreatedAt: "2026-12-08T14:00:00Z"}
	s.subConvert.mu.Unlock()
	if code, _, body := scServeFull1489(t, mux, "badtoken1489"); code != http.StatusInternalServerError {
		t.Fatalf("存储内容非法应回 500，实际 %d：%s", code, body)
	}
}
