package main

// 面板 1.4.86：订阅网关 Worker 模板补 /sc/ 路由。
//
// 背景（用户 2026-12-07 点：面板生成的 Worker 代码里没有 /sc/）：1.4.85 的
// /sc/ 转发只加在了手改的 worker-ccpanel.js 里，面板内置模板
// panel/gateway/worker.js 与仓库里另一份 subscription-gateway/worker/worker.js
// 都漏了，面板“网关”页生成的代码每次都会漏 /sc/，部署后经 Worker 拉 /sc/
// 链接就 404。本版两份文件都加上 /sc/* 转发（路由条件与文件头注释各一行），
// 改完与手改文件逐字一致（node --check 过）；subPath 替换机制一点不动。
// Caddy 一键容器与脚本直装的 Caddyfile 模板同样没接 /sc/（其它路径一律 404），
// 本版不动、已记为待办。网关自检（三条路）本版不加 /sc/ 探针（见 1486-changes.md）。
// 教程同步：TUTORIAL.md 第 14 章与面板内教程网关一节各补 /sc/ 一句，
// h187 的“!”说明里订阅路径改成四条（自定义路径、/sub/、/m/、/sc/）。

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVersion1486 CHANGELOG v1.4.86 一节置顶，在 v1.4.85 之上，提到 /sc/ 与 Worker；
// 教程同步断言：TUTORIAL.md 第 14 章、面板内教程网关一节、h187 都补了 /sc/。
func TestVersion1486(t *testing.T) {
	// CHANGELOG v1.4.86 一节置顶，在 v1.4.85 之上，提到 /sc/ 与 Worker。
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.86") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.86 一节")
	}
	if strings.Index(s, "### v1.4.86") > strings.Index(s, "### v1.4.85") {
		t.Fatal("CHANGELOG.md 里 v1.4.86 一节应在 v1.4.85 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.86"):]
	for _, want := range []string{"/sc/", "Worker"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.86 一节应提到：%s", want)
		}
	}
	// TUTORIAL.md 第 14 章“Worker 只代理哪些路径”补了 /sc/ 一句。
	tut, err := os.ReadFile(filepath.Join("..", "TUTORIAL.md"))
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "订阅转换生成的订阅链接固定走 `/sc/`，1.4.86 起生成代码自带这条路由") {
		t.Fatal("TUTORIAL.md 第 14 章应补 /sc/ 一句")
	}
	// 面板内教程网关一节（tut-panel-gateway）补了 /sc/ 一句。
	html, err := os.ReadFile(filepath.Join("web", "index.html"))
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	if !strings.Contains(string(html), "订阅转换生成的订阅链接固定走 /sc/，1.4.86 起生成代码自带这条路由") {
		t.Fatal("面板内教程网关一节应补 /sc/ 一句")
	}
	// 订阅网关卡片里藏着的 h187 原文（hidden 段）也要同步成四条路径。
	if !strings.Contains(string(html), "/m/、/sc/ 四条路径") {
		t.Fatal("订阅网关卡片 hidden 段应写订阅四条路径（含 /sc/）")
	}
	if strings.Contains(string(html), "（订阅含自定义路径、/sub/、/m/ 三条路径）") {
		t.Fatal("index.html 里不应再有旧的三条路径写法")
	}
	// h187 的“!”说明：订阅路径改成四条，旧的三条写法不应再出现。
	aj, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	js := string(aj)
	if !strings.Contains(js, "/m/、/sc/ 四条路径") {
		t.Fatal("INFO_NOTES h187 应写订阅四条路径（含 /sc/）")
	}
	if strings.Contains(js, "（订阅含自定义路径、/sub/、/m/ 三条路径）") {
		t.Fatal("INFO_NOTES h187 不应再写旧的三条路径")
	}
}

// TestGatewayWorkerScRoute1486 gatewayCode 生成的 worker.js 里有 /sc/ 路由：
// 路由条件与文件头注释两处都有；旧的“只到 /m/ 为止”的路由行不应再出现。
func TestGatewayWorkerScRoute1486(t *testing.T) {
	s := newTestServer1350(t)
	setGatewayCfg1350(s, true, "ccpanel.example.com", "gw.example.com")
	setSubPath1351(s, "x9f2")
	_, content, _, files, err := s.gatewayCode("worker")
	if err != nil {
		t.Fatalf("gatewayCode(worker): %v", err)
	}
	if !strings.Contains(content, `url.pathname.startsWith("/sc/")`) {
		t.Fatal("生成的 worker.js 路由条件里应有 /sc/")
	}
	if strings.Contains(content, `startsWith("/m/")) {`) {
		t.Fatal("生成的 worker.js 不应再有只到 /m/ 为止的旧路由行")
	}
	if !strings.Contains(content, `//   /sc/*                 -> 面板回源 ORIGIN（订阅转换生成的订阅链接拉取，1.4.85 起）`) {
		t.Fatal("生成的 worker.js 文件头注释里应有 /sc/ 路由说明行")
	}
	if len(files) == 0 || files[0].Name != "worker.js" {
		t.Fatalf("Worker 档第一份文件应是 worker.js，实际 %v", fileNames1351(files))
	}
	if !strings.Contains(files[0].Content, `url.pathname.startsWith("/sc/")`) {
		t.Fatal("生成文件 worker.js 本身的路由条件里应有 /sc/")
	}
}

// TestSubGatewayWorkerScRoute1486 仓库里另一份 Worker 代码// subscription-gateway/worker/worker.js 同样含 /sc/ 路由与注释，且与面板
// 内置模板 panel/gateway/worker.js 逐字一致（两份文件须同步改，1.4.85
// 漏同步就是本次修的根因）。
func TestSubGatewayWorkerScRoute1486(t *testing.T) {
	sub, err := os.ReadFile(filepath.Join("..", "subscription-gateway", "worker", "worker.js"))
	if err != nil {
		t.Fatalf("读 subscription-gateway/worker/worker.js 失败：%v", err)
	}
	tpl, err := os.ReadFile(filepath.Join("gateway", "worker.js"))
	if err != nil {
		t.Fatalf("读 panel/gateway/worker.js 失败：%v", err)
	}
	for _, want := range []string{
		`url.pathname.startsWith("/sc/")`,
		`//   /sc/*                 -> 面板回源 ORIGIN（订阅转换生成的订阅链接拉取，1.4.85 起）`,
	} {
		if !bytes.Contains(sub, []byte(want)) {
			t.Fatalf("subscription-gateway/worker/worker.js 里应有：%s", want)
		}
		if !bytes.Contains(tpl, []byte(want)) {
			t.Fatalf("panel/gateway/worker.js 里应有：%s", want)
		}
	}
	if !bytes.Equal(sub, tpl) {
		t.Fatal("两份 Worker 代码应逐字一致（panel/gateway/worker.js 与 subscription-gateway/worker/worker.js）")
	}
}

// stripMediaBlocks1486 去掉 CSS 里所有 @media 块（花括号配对），返回块外文本与块内文本。
func stripMediaBlocks1486(css string) (outside string, media []string) {
	var out strings.Builder
	i := 0
	for i < len(css) {
		j := strings.Index(css[i:], "@media")
		if j < 0 {
			out.WriteString(css[i:])
			break
		}
		out.WriteString(css[i : i+j])
		start := i + j
		open := strings.Index(css[start:], "{")
		if open < 0 {
			out.WriteString(css[start:])
			break
		}
		depth := 0
		k := start + open
		for k < len(css) {
			if css[k] == '{' {
				depth++
			} else if css[k] == '}' {
				depth--
				if depth == 0 {
					break
				}
			}
			k++
		}
		if k >= len(css) {
			media = append(media, css[start:])
			break
		}
		media = append(media, css[start:k+1])
		i = k + 1
	}
	return out.String(), media
}

// TestAuditTableCss1486 审计表列宽规则必须在全视口生效：1.4.71 时这组规则写在
// max-width:640px 手机档里，桌面端不满足媒体条件、规则不参与层叠，结果列的长
// 详情把表撑满后操作列被压到 33px、逐字竖排。断言四条规则在 @media 块之外，
// 且任何 @media 块里不再有 #audit-list（防止以后又被塞回手机档）。
func TestAuditTableCss1486(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("web", "style.css"))
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	outside, media := stripMediaBlocks1486(string(b))
	for _, m := range media {
		if strings.Contains(m, "#audit-list") {
			t.Fatal("style.css 的 @media 块里不应再有 #audit-list 规则（审计表列宽应全视口生效）")
		}
	}
	for _, want := range []string{
		`#audit-list .table-wrap th{white-space:nowrap}`,
		`#audit-list .table-wrap td:nth-child(1){white-space:nowrap; min-width:136px}`,
		`#audit-list .table-wrap td:nth-child(3){white-space:nowrap; min-width:114px}`,
		`#audit-list .table-wrap td:nth-child(5){min-width:150px}`,
	} {
		if !strings.Contains(outside, want) {
			t.Fatalf("@media 块外的 style.css 里应有审计表规则：%s", want)
		}
	}
}
