package main

// ---------- v1.4.61：入站卡片“出口”行文案改清楚 ----------
//
// 起因（1.4.60 真机，用户 2026-12-01 01:40 报、01:43 确认）：打开节点入站，
// 卡片上“出口”行全写着“直连”，但用户说有两个中转节点——指的是美国01和
// 测试机各有一条 B 中转链接（节点链接模式 A 直连链接／B 中转链接）。他把
// 出口行的“直连”读成了“这个节点是直连节点”。
//
// 代码事实：出口行是 1.4.51 的入站上游三档（跟随节点／自定义上游／直连），
// 指节点连互联网走不走 SOCKS5 上游；两台节点都没配上游、默认跟随节点时
// 显示“直连”是对的；“中转”指的是另一头——节点链接模式（手机怎么连节点）。
// 两处共用“直连”二字，就是看混的根源。
//
// 修法（只改文案，不改行为）：
//   - 入站卡片行标签“出口”→“上游出口”（与编辑表单的“上游出口”一致）；
//   - 跟随节点且节点没配上游时值“直连”→“直连（未配上游）”；
//   - 显式选直连时值“直连”→“直连（不走代理）”（节点配了上游、这入站自己
//     选了直连时，“未配上游”是错话，所以两档分开写）；
//   - 节点详情弹窗“出口方式”行→“上游出口方式”，值同款“直连（未配上游）”
//     （保存后就地更新与停用 toast 同口径）；
//   - 两份教程同句改准（TUTORIAL.md §2.9／§2.10、面板内教程页“上游代理”
//     一节），版本号现状句升到 1.4.61。
//
//   - 教程新增“中转配置”一节（用户 2026-12-01 01:57 要的）：面板内教程页
//     新增“中转配置”子选项卡（排在“上游代理”之后，两模式都有）＋仓库
//     TUTORIAL.md 同步补 §2.13，两份内容一致；写清先决条件／顺序（中转机
//     先装中转一键安装 realm＋中转面板；不需要装完整节点后端；本机 agent
//     不是必需的，127.0.0.1:18081 问不到就面板直写；管理面板本身不下发
//     路由，只存路由、转发给中转面板）。
//
// VERSION 与全部写死版本断言升到 1.4.61。

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1461 版本号与 VERSION 文件都是 1.4.70。
func TestVersion1461(t *testing.T) {
	if Version != "1.4.100" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.100" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1461 CHANGELOG 有 v1.4.61 一节，写明改的是入站卡片出口行
// 文案（上游出口／直连（未配上游））、起因是用户把“直连”读成直连节点。
func TestChangelog1461(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.61") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.61 一节")
	}
	// 只查 v1.4.61 这一节（之后是 v1.4.60），免得旧节里的词蒙混过关。
	sec := s[strings.Index(s, "### v1.4.61"):]
	if i := strings.Index(sec[10:], "### v1.4.60"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"上游出口", "直连（未配上游）", "文案", "中转配置"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.61 一节应提到：%s", want)
		}
	}
}

// TestUpstreamCopy1461 app.js 里上游出口文案是新口径：卡片行与详情弹窗
// 的标签都带“上游”二字，没配上游时值是“直连（未配上游）”，显式选直连
// 时值是“直连（不走代理）”；旧的裸标签与裸“直连”值不应再出现。
func TestUpstreamCopy1461(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`<span>SOCKS5上游出口</span>`,
		`<span>SOCKS5上游出口方式</span>`,
		`直连（未配上游）`,
		`直连（不走代理）`,
		`经节点上游`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺 1.4.61 上游出口文案：%s", want)
		}
	}
	for _, gone := range []string{
		`<span>出口</span>`,
		`<span>出口方式</span>`,
	} {
		if strings.Contains(js, gone) {
			t.Fatalf("app.js 里不应再有旧上游出口标签：%s", gone)
		}
	}
}

// TestUpstreamDocs1461 两份教程里上游出口的表述与界面新文案一致，且
// 版本现状句是 1.4.61；旧表述不应再出现。
func TestUpstreamDocs1461(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	tmd := string(tut)
	for _, want := range []string{
		"面板版本现状以 **1.4.100** 为准",
		"入站卡片上显示 SOCKS5 上游出口（跟随节点时显示“经节点上游”或“直连（未配上游）”",
		"只看“SOCKS5 上游出口方式”那行",
	} {
		if !strings.Contains(tmd, want) {
			t.Fatalf("TUTORIAL.md 缺 1.4.61 表述：%s", want)
		}
	}
	for _, gone := range []string{
		"入站卡片上显示出口（",
		"“出口方式”那行",
	} {
		if strings.Contains(tmd, gone) {
			t.Fatalf("TUTORIAL.md 里不应再有旧上游出口表述：%s", gone)
		}
	}
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	html := string(ih)
	for _, want := range []string{
		"入站卡片上显示 SOCKS5 上游出口（跟随节点时显示“经节点上游”或“直连（未配上游）”",
		"只看“SOCKS5上游出口方式”那行",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("面板内教程页缺 1.4.61 表述：%s", want)
		}
	}
	for _, gone := range []string{
		"入站卡片上显示出口（",
		"只看“出口方式”那行",
	} {
		if strings.Contains(html, gone) {
			t.Fatalf("面板内教程页不应再有旧上游出口表述：%s", gone)
		}
	}
}

// TestRelayTutorial1461 教程新增“中转配置”一节：面板内教程页有中转配置
// 子选项卡与面板（排在上游代理之后，两模式都有，不标 data-manager="0"），
// app.js 的 TUT_TABS 与 TUT_MANAGER_TABS 里都有 relay；仓库 TUTORIAL.md
// 有 §2.13，写清先决条件／顺序四句（先装中转一键安装、不需要装完整节点
// 后端、本机 agent 不是必需的、管理面板本身不下发路由）与两步、位置指引、
// 注意事项；两份教程的选项卡清单里都有中转配置。
func TestRelayTutorial1461(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	html := string(ih)
	for _, want := range []string{
		`id="tut-tab-relay"`,
		`id="tut-panel-relay"`,
		`data-tut-tab="relay"`,
		"中转配置",
		"先决条件",
		"127.0.0.1:18081",
		"POST /relay-config",
		"不需要装完整的节点后端",
		"管理面板本身不下发路由",
		"30004",
		"203.0.113.1:443",
		"登记了直接建，不用先加落地",
		"没选节点时落地地址必须直接填",
		"它指的就是路由的目标 IP:端口",
		"中转面板上落地是 0 个",
		"中转机 80／443 要保持空闲",
		"三处“直连／中转”分开看",
		"详见仓库 TUTORIAL.md 第 8 章",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("面板内教程页缺 1.4.61 中转配置内容：%s", want)
		}
	}
	// 中转配置选项卡两模式都有：不能标 data-manager="0"（那是部署、落地
	// 专用的，两处）；data-manager="0" 总数仍是 2。
	if strings.Contains(html, `id="tut-tab-relay" aria-controls="tut-panel-relay" aria-selected="false" data-tut-tab="relay" data-manager="0"`) {
		t.Fatal("中转配置选项卡不应标 data-manager=\"0\"（两模式都有）")
	}
	if strings.Count(html, `data-manager="0"`) != 2 {
		t.Fatalf("index.html 里 data-manager=\"0\" 应仍是 2 处（部署、落地），实际 %d 处", strings.Count(html, `data-manager="0"`))
	}
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`const TUT_TABS = ['start', 'deploy', 'landing', 'nodes', 'subscription', 'brand', 'upstream', 'relay', 'traffic', 'backup', 'troubleshoot', 'client', 'monitor', 'gateway'];`,
		`const TUT_MANAGER_TABS = ['start', 'nodes', 'subscription', 'brand', 'upstream', 'relay', 'traffic', 'backup', 'troubleshoot', 'client', 'monitor', 'gateway'];`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺 1.4.61 中转配置选项卡常量：%s", want)
		}
	}
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	tmd := string(tut)
	for _, want := range []string{
		"## 8 中转配置",
		"先决条件",
		"中转机先装中转一键安装",
		"中转机不需要装完整的节点后端",
		"中转机本机的 agent 不是必需的",
		"127.0.0.1:18081",
		"管理面板本身不下发路由",
		"建中转路由",
		"节点链接模式",
		"30004 TCP、30005 UDP",
		"登记了直接建，不用先加落地",
		"没选节点时落地地址必须直接填",
		"它指的就是路由的目标 IP：端口",
		"中转面板上落地是 0 个",
		"上游代理、中转配置、流量与限流",
	} {
		if !strings.Contains(tmd, want) {
			t.Fatalf("TUTORIAL.md 缺 1.4.61 中转配置内容：%s", want)
		}
	}
}
