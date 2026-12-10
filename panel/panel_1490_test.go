package main

// 面板 1.4.90：/sc/ 到期自动失效＋到期时间可编辑＋记录二维码＋顶栏机器状态。
//
// 背景（用户 2026-12-08）：
// ① 分发记录的到期时间以前只是显示，到期了链接照样能拉——改成拉订阅时对
//    日期，到期日当天仍可用、次日失效（410）；没填到期永不过期；有订阅
//    内容但无记录的不受影响。1.4.85 定稿时时间限制曾砍掉，本次按用户新
//    决定做。② 记录的到期时间以前改不了——记录卡片上加修改入口，只改
//    日期，节点/链接/token 不动，空着表示永不过期。③ 记录卡片上以前只
//    能复制链接——加“二维码”按钮，弹窗与单条节点二维码共用一套。
// ④ 机器状态卡片只在总览页，管理面板模式没有总览页所以看不到——顶栏
//    本机 IP 旁边加一行紧凑条，各页都显示；总览页三张大卡片不动。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestVersion1490 CHANGELOG v1.4.90 一节置顶，在 v1.4.89 之上，提到到期、
// 二维码、顶栏；VERSION 文件是 1.4.90；TUTORIAL.md 版本现状句是 1.4.90；
// TUTORIAL.md 订阅转换一节提到到期自动失效与二维码，不再说“时间限制不做”。
func TestVersion1490(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.90") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.90 一节")
	}
	if strings.Index(s, "### v1.4.90") > strings.Index(s, "### v1.4.89") {
		t.Fatal("CHANGELOG.md 里 v1.4.90 一节应在 v1.4.89 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.90"):]
	for _, want := range []string{"到期", "二维码", "顶栏"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.90 一节应提到：%s", want)
		}
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.100" {
		t.Fatalf("VERSION 文件应为 1.4.100，实际是 %s", strings.TrimSpace(string(vb)))
	}
	tut, err := os.ReadFile(filepath.Join("..", "TUTORIAL.md"))
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	tuts := string(tut)
	if !strings.Contains(tuts, "面板版本现状以 **1.4.100** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.100")
	}
	if !strings.Contains(tuts, "次日自动失效") || !strings.Contains(tuts, "二维码") {
		t.Fatal("TUTORIAL.md 订阅转换一节应提到到期自动失效与记录二维码")
	}
	if strings.Contains(tuts, "时间限制不做") {
		t.Fatal("TUTORIAL.md 不应再说时间限制不做（1.4.90 已做到期自动失效）")
	}
	ih, err := os.ReadFile(filepath.Join("web", "index.html"))
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	if !strings.Contains(string(ih), "次日自动失效") {
		t.Fatal("面板内教程订阅转换一节应提到到期自动失效")
	}
	if !strings.Contains(string(ih), `id="topbar-machine"`) {
		t.Fatal("顶栏里应有机器状态紧凑条容器 topbar-machine")
	}
}

var scLinks1490 = []string{
	"vless://550e8400-e29b-41d4-a716-446655440000@203.0.113.10:443?encryption=none#Test-1",
	"trojan://pass@203.0.113.11:443#Test-2",
}

var scNodes1490 = []map[string]any{
	{"name": "Test-1", "proto": "vless", "host": "203.0.113.10", "port": 443, "link": scLinks1490[0]},
	{"name": "Test-2", "proto": "trojan", "host": "203.0.113.11", "port": 443, "link": scLinks1490[1]},
}

// scServe1490 生成一条订阅、记一条分发记录（到期时间按 expiresAt），
// 再公开拉一次，返回公开拉取的状态码与正文。expiresAt 为 "" 表示不记
// 记录（孤儿订阅内容），直接拉。
func scServe1490(t *testing.T, s *Server, expiresAt string, withRecord bool) (int, string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"links": scLinks1490})
	code, m := subConvertCall1485(t, s.handleSubConvertGenerate, "POST", "/api/v1/subconvert/generate", string(body))
	if code != 200 {
		t.Fatalf("generate 应回 200，实际 %d：%v", code, m)
	}
	token, _ := m["token"].(string)
	if token == "" {
		t.Fatal("generate 应回 token")
	}
	if withRecord {
		rbody, _ := json.Marshal(map[string]any{
			"token": token, "to": "测试", "source": "example.com",
			"expires_at": expiresAt, "nodes": scNodes1490,
		})
		code, m = subConvertCall1485(t, s.handleSubConvertRecordsCreate, "POST", "/api/v1/subconvert/records", string(rbody))
		if code != 200 {
			t.Fatalf("记分发记录应回 200，实际 %d：%v", code, m)
		}
	}
	mux := scMux1485(s)
	code, _, respBody := scServeFull1489(t, mux, token)
	return code, respBody
}

// TestSubConvertServeExpiry1490 到期自动失效：到期当天仍出 200，次日
// 410“订阅已过期”；没填到期永不过期；有订阅内容但无记录（孤儿）照常
// 出；存的日期写坏了按不过期处理，不把以前能用的链接打坏。
func TestSubConvertServeExpiry1490(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")

	if code, _ := scServe1490(t, s, today, true); code != 200 {
		t.Fatalf("到期当天公开拉取应回 200，实际 %d", code)
	}
	if code, body := scServe1490(t, s, yesterday, true); code != http.StatusGone {
		t.Fatalf("过期次日公开拉取应回 410，实际 %d：%s", code, body)
	} else if !strings.Contains(body, "订阅已过期") {
		t.Fatalf("过期次日正文应写明“订阅已过期”，实际 %q", body)
	}
	if code, _ := scServe1490(t, s, tomorrow, true); code != 200 {
		t.Fatalf("未到期公开拉取应回 200，实际 %d", code)
	}
	if code, _ := scServe1490(t, s, "", true); code != 200 {
		t.Fatalf("没填到期公开拉取应回 200，实际 %d", code)
	}
	if code, _ := scServe1490(t, s, "", false); code != 200 {
		t.Fatalf("有订阅内容但无记录（孤儿）公开拉取应回 200，实际 %d", code)
	}
	// 存的日期写坏了：直接改一条记录的 ExpiresAt 再拉，应按不过期处理。
	s.subConvert.mu.Lock()
	for i := range s.subConvert.data.Records {
		s.subConvert.data.Records[i].ExpiresAt = "not-a-date"
	}
	tok := ""
	if len(s.subConvert.data.Records) > 0 {
		tok = s.subConvert.data.Records[0].Token
	}
	s.subConvert.mu.Unlock()
	if tok == "" {
		t.Fatal("应至少有一条分发记录可改写坏日期")
	}
	mux := scMux1485(s)
	if code, _, _ := scServeFull1489(t, mux, tok); code != 200 {
		t.Fatalf("存的到期时间写坏时公开拉取应按不过期处理回 200，实际 %d", code)
	}
}

// scUpdateRecord1490 直接调修改接口（带 path value），返回状态码与 JSON。
func scUpdateRecord1490(t *testing.T, s *Server, id, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/v1/subconvert/records/"+id, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()
	s.handleSubConvertRecordsUpdate(rec, req)
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("修改接口返回的不是 JSON：%v（%s）", err, rec.Body.String())
	}
	return rec.Code, m
}

// TestSubConvertRecordsUpdate1490 修改分发记录到期时间：非法日期 400；
// 合法日期 200 且只改 ExpiresAt（收件人/机场/节点/链接/token 不动）；
// 空串清空变永不过期；不存在的记录 404；多余字段 400。
func TestSubConvertRecordsUpdate1490(t *testing.T) {
	s := newTestServer1349(t, t.TempDir())
	body, _ := json.Marshal(map[string]any{"links": scLinks1490})
	code, m := subConvertCall1485(t, s.handleSubConvertGenerate, "POST", "/api/v1/subconvert/generate", string(body))
	if code != 200 {
		t.Fatalf("generate 应回 200，实际 %d：%v", code, m)
	}
	token, _ := m["token"].(string)
	rbody, _ := json.Marshal(map[string]any{
		"token": token, "to": "测试", "source": "example.com",
		"expires_at": "2027-01-15", "nodes": scNodes1490,
	})
	code, m = subConvertCall1485(t, s.handleSubConvertRecordsCreate, "POST", "/api/v1/subconvert/records", string(rbody))
	if code != 200 {
		t.Fatalf("记分发记录应回 200，实际 %d：%v", code, m)
	}
	recMap, _ := m["record"].(map[string]any)
	id, _ := recMap["id"].(string)
	if id == "" {
		t.Fatal("记分发记录应回记录 id")
	}

	if code, _ := scUpdateRecord1490(t, s, id, `{"expires_at":"2027-13-40"}`); code != 400 {
		t.Fatalf("非法日期应回 400，实际 %d", code)
	}
	if code, _ := scUpdateRecord1490(t, s, id, `{"expires_at":"2027-02-01","to":"别人"}`); code != 400 {
		t.Fatalf("多余字段应回 400，实际 %d", code)
	}
	code, m = scUpdateRecord1490(t, s, id, `{"expires_at":"2027-02-01"}`)
	if code != 200 {
		t.Fatalf("合法日期应回 200，实际 %d：%v", code, m)
	}
	updated, _ := m["record"].(map[string]any)
	if updated["expires_at"] != "2027-02-01" {
		t.Fatalf("到期时间应改成 2027-02-01，实际 %v", updated["expires_at"])
	}
	for k, want := range map[string]any{"to": "测试", "source": "example.com", "token": token} {
		if updated[k] != want {
			t.Fatalf("修改到期时间不应动 %s（应是 %v，实际 %v）", k, want, updated[k])
		}
	}
	if nodes, _ := updated["nodes"].([]any); len(nodes) != 2 {
		t.Fatalf("修改到期时间不应动节点列表，实际 %d 个", len(nodes))
	}
	if updated["sub_link"] == "" {
		t.Fatal("修改到期时间不应动订阅链接")
	}
	code, m = scUpdateRecord1490(t, s, id, `{"expires_at":""}`)
	if code != 200 {
		t.Fatalf("清空到期时间应回 200，实际 %d：%v", code, m)
	}
	updated, _ = m["record"].(map[string]any)
	if updated["expires_at"] != "" {
		t.Fatalf("清空后到期时间应为空，实际 %v", updated["expires_at"])
	}
	if code, _ := scUpdateRecord1490(t, s, "scr-no-such-id", `{"expires_at":"2027-02-01"}`); code != 404 {
		t.Fatalf("不存在的记录应回 404，实际 %d", code)
	}
}
