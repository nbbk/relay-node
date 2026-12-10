package main

// ---------- v1.4.57：Worker 远程配置不用再手动加变量＋撤销确认弹窗首击排查 ----------
//
// ① Worker 远程配置不用再手动加变量（用户 2026-11-30 12:29 点选）：
// 症状：面板生成的 worker.js 里 /client-config.json 只认 env.CONFIG_UPSTREAM，
// 没配就回 404 "client-config.json upstream not configured"。用户当天在
// Cloudflare 后台 Variables 里根本没存进去（表是空的），部署完检测网关远程配置
// 仍不通。面板自己的生成原则（handlers_gateway.go 头注释）是“生成出来的代码
// 里不留要用户自己填的变量，复制过去就能用”，CONFIG_UPSTREAM 是唯一例外。
// 修法（panel/gateway/worker.js，面板内嵌与套件逐字同改）：/client-config.json
// 分支改成优先走 env.CONFIG_UPSTREAM（已配的继续生效），没配就回源面板公开的
// GET /client-config.json（origin + "/client-config.json"，1.4.29 起公开免鉴权，
// 面板已发布签名文件时即通），不用再手动加变量；上游和回源都没有（套件通用版里
// ORIGIN 也没配）才回 404 "upstream not configured"。生成的 wrangler.toml 里
// CONFIG_UPSTREAM 从 [vars] 拿掉，只留一行注释说明它是可选覆盖。检测
// checkGatewayClientConfig 里 "upstream not configured" 那条特判分支保留（还没
// 重新部署的旧版 Worker 仍回这句），原因改成新口径：报旧版代码、请重新部署
// 新版 worker.js，而不是让人填变量。面板里 client-config 的发布流程不动。
//
// ② 撤销确认弹窗红色按钮首击没反应（排查，见 157-changes.md）：
// 1.4.55/1.4.56 两次升级的浏览器任务里，confirmModal 的红色“撤销”按钮都是
// 第一次点击没反应、第二次才生效，两台面板合计 6/6。代码审计结论：接线没问题——
// confirmModal 绑 click 是同步的（openModal 里 innerHTML 后立即 onIn，$ 按
// 根作用域查得对）；弹窗没有入场动画；没有 pointer-events:none；document 级
// 三个 click 委托都不碰 #cf-ok、不关弹窗；操作菜单 act 里 closeModal(); fn()
// 同步交接，确认弹窗在同一次点击事件里就建好。jsdom test-1457.js E 节用真实
// .click() 按完整链路跑一遍（操作菜单→点撤销→确认弹窗→第一次点 #cf-ok），
// 第一次点击就关弹窗、调 DELETE、弹“已撤销”。这项不改代码。
//
// VERSION 与全部写死版本断言升到 1.4.57。

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestVersion1457 版本号与 VERSION 文件都是 1.4.59。
func TestVersion1457(t *testing.T) {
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

// TestChangelog1457 CHANGELOG 有 v1.4.57 一节，写明远程配置回源与撤销排查。
func TestChangelog1457(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.57") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.57 一节")
	}
	for _, want := range []string{"回源", "CONFIG_UPSTREAM", "撤销"} {
		if !strings.Contains(s, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.57 一节应提到：%s", want)
		}
	}
}

// TestGatewayWorkerConfigFallback1457 生成的 worker.js 里 /client-config.json
// 没配上游时回源面板取，而不是直接 404：含 CONFIG_UPSTREAM 优先的回落行，
// 不含旧的“没配上游就直接 return 404”分支；生成的 wrangler.toml 里 [vars]
// 不再有 CONFIG_UPSTREAM。
func TestGatewayWorkerConfigFallback1457(t *testing.T) {
	s := newTestServer1350(t)
	setGatewayCfg1350(s, true, "ccpanel.example.com", "gw.example.com")
	setSubPath1351(s, "x9f2")
	_, content, _, files, err := s.gatewayCode("worker")
	if err != nil {
		t.Fatalf("gatewayCode(worker): %v", err)
	}
	if !strings.Contains(content, `env.CONFIG_UPSTREAM ||`) {
		t.Fatal("worker.js 的 /client-config.json 分支应优先走 env.CONFIG_UPSTREAM")
	}
	if !strings.Contains(content, `origin + "/client-config.json"`) {
		t.Fatal("worker.js 没配上游时应回源面板公开的 /client-config.json")
	}
	if strings.Contains(content, "if (!env.CONFIG_UPSTREAM) {") {
		t.Fatal("worker.js 里不应再有“没配上游就直接 404”的旧分支")
	}
	if len(files) != 2 || files[1].Name != "wrangler.toml" {
		t.Fatalf("Worker 档应返回 [worker.js, wrangler.toml]，实际 %v", fileNames1351(files))
	}
	if strings.Contains(files[1].Content, "CONFIG_UPSTREAM = ") {
		t.Fatal("生成的 wrangler.toml 的 [vars] 里不应再有 CONFIG_UPSTREAM")
	}
}

// TestGatewayCheckClientConfigNewWorker1457 新版 Worker 下检测网关远程配置
// 两状态都报得准：面板已发布签名文件→200 通；面板没发布→新版 Worker 代理
// 面板自己的 404（{"ok":false,"error":"远程配置还没发布"}），报通用“没找到”。
func TestGatewayCheckClientConfigNewWorker1457(t *testing.T) {
	s := newTestServer1350(t)
	setGatewayCfg1350(s, true, "ccpanel.example.com", "gw.example.com")
	setSubPath1351(s, "x9f2")
	setGatewayToken1351(t, s, 'g')

	newStub := func(configStatus int, configBody string) *httptest.Server {
		gw := &stubHTTP1351{handler: func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/public-info" {
				w.WriteHeader(200)
				fmt.Fprint(w, `{"ok":true}`)
				return
			}
			if r.URL.Path == "/client-config.json" {
				w.WriteHeader(configStatus)
				fmt.Fprint(w, configBody)
				return
			}
			w.WriteHeader(200)
			fmt.Fprint(w, singboxBody1350(0))
		}}
		return httptest.NewServer(gw)
	}

	// 面板已发布：远程配置项通。
	srv := newStub(200, `{"config_version":1}`)
	defer srv.Close()
	items := s.runGatewayChecks(srv.URL, "", checkClient1350())
	if !items[1].OK || items[1].Reason != "通" {
		t.Fatalf("面板已发布时远程配置项应通，实际 ok=%v reason=%q", items[1].OK, items[1].Reason)
	}

	// 面板没发布：新版 Worker 代理面板的 404，报通用“没找到”，不再报“未配上游”。
	srv2 := newStub(404, `{"ok":false,"error":"远程配置还没发布"}`)
	defer srv2.Close()
	items = s.runGatewayChecks(srv2.URL, "", checkClient1350())
	if items[1].OK || !strings.Contains(items[1].Reason, "没找到") {
		t.Fatalf("面板没发布时远程配置项应报通用“没找到”，实际 ok=%v reason=%q", items[1].OK, items[1].Reason)
	}
	if strings.Contains(items[1].Reason, "CONFIG_UPSTREAM") {
		t.Fatalf("面板没发布时原因不应再让人填变量，实际 reason=%q", items[1].Reason)
	}
}
