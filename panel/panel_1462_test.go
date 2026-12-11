package main

// ---------- v1.4.62：入站卡片加一行“中转”＋标签改 B 方案 ----------
//
// 起因（1.4.61 升完真机，用户 2026-12-01 09:56 报）：测试机 hy2-443 的
// 卡片“上游出口”写着“直连（未配上游）”，但这台节点明明配了中转路由、
// 两条 B 链接都这么显示，看着像没走中转。
//
// 代码事实：值没错——“上游出口”说的是节点出站走不走 SOCKS5 代理
// （测试机没配代理，显示直连是对的）；中转是另一回事（手机怎么连到
// 节点），卡片上原来根本没有中转这一行。
//
// 修法①（加行，不改值）：入站卡片在“上游出口”行上面加一行“中转”，
// 有匹配的中转路由时显示“经××中转”（××是中转面板登记名），没有时
// 显示“仅直连”。匹配口径：路由目标地址＝该节点地址、协议与入站传输
// 匹配（TCP 入站找 TCP 路由、UDP 入站找 UDP 路由）、只算启用的路由；
// 路由数据复用节点页已拉的 relayRoutesCache，进弹窗时再拉一次，
// 不新增后台任务与轮询；取不到中转面板名时退化显示“经中转”。
//
// 修法②（标签改 B 方案）：用户 09:59 问“未配上游改成未配S5上游才直观
// 吧”，原 A 方案（值改成“直连（未配S5上游）”）作废，改做 B 方案——
// 改左边的标签、值不动：入站卡片“上游出口”→“SOCKS5上游出口”，节点
// 详情“上游出口方式”→“SOCKS5上游出口方式”，手动添加与编辑表单的
// “上游出口”标签、帮助主题“入站上游出口”标题同步改；值全部保持原样
// （“直连（未配上游）”、“经节点上游”、“经 SOCKS5 上游 x:x”
// “直连（不走代理）”）。为什么选 B 不选 A：标签一定性，整行一看就
// 知道是 SOCKS5 上游的事；值保持短，卡片上不挤；A 方案在每个值里
// 重复写 S5 反而啰嗦。
//
// VERSION 与全部写死版本断言升到 1.4.62。

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1462 版本号与 VERSION 文件都是 1.4.70。
func TestVersion1462(t *testing.T) {
	if Version != "1.4.103" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.103" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1462 CHANGELOG 有 v1.4.62 一节，写明中转行与标签 B 方案。
func TestChangelog1462(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.62") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.62 一节")
	}
	// 只查 v1.4.62 这一节（之后是 v1.4.61），免得旧节里的词蒙混过关。
	sec := s[strings.Index(s, "### v1.4.62"):]
	if i := strings.Index(sec[10:], "### v1.4.61"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"中转", "SOCKS5上游出口", "B 方案", "仅直连"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.62 一节应提到：%s", want)
		}
	}
}

// TestRelayRow1462 app.js 里入站卡片有“中转”行：inboundRelayLabel
// 与 relayRouteIsUDP 两个函数都在；渲染时中转行在 SOCKS5上游出口行
// 前面；打开弹窗时先拉一次中转路由（免得读旧缓存把有中转读成仅直连）。
func TestRelayRow1462(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`function inboundRelayLabel(inb)`,
		`function relayRouteIsUDP(rt)`,
		`<span>中转</span>`,
		`inboundRelayLabel(inb)`,
		`await loadRelayRoutes();`,
		`relayRoutesCache`,
		`currentInboundsNodeAddress`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺 1.4.62 中转行：%s", want)
		}
	}
	if strings.Index(js, `<span>中转</span>`) > strings.Index(js, `<span>SOCKS5上游出口</span>`) {
		t.Fatal("入站卡片里“中转”行应在“SOCKS5上游出口”行前面")
	}
}

// TestSocks5Labels1462 标签是 B 方案新口径：卡片行、详情行、添加／
// 编辑表单标签、帮助主题标题都带 SOCKS5；旧的裸标签不应再出现；
// 值全部保持原样（“直连（未配上游）”、“经节点上游”等一个字没动）。
func TestSocks5Labels1462(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`<span>SOCKS5上游出口</span>`,
		`<span>SOCKS5上游出口方式</span>`,
		`title: '入站SOCKS5上游出口'`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺 1.4.62 SOCKS5 标签：%s", want)
		}
	}
	for _, gone := range []string{
		`<span>上游出口</span>`,
		`<span>上游出口方式</span>`,
		`title: '入站上游出口'`,
	} {
		if strings.Contains(js, gone) {
			t.Fatalf("app.js 里不应再有旧上游出口标签：%s", gone)
		}
	}
	// 值不动：旧值文案仍在（B 方案只改标签）。
	for _, want := range []string{
		`直连（未配上游）`,
		`经节点上游`,
		`直连（不走代理）`,
		`经 SOCKS5 上游`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 里 1.4.62 的值文案不应动：%s", want)
		}
	}
	// 两个表单标签与帮助 aria-label 同步改了。v1.4.78：hint 收进“!”后
	// 标签后面跟的是 info-btn（文案留 hidden span），断言改成新布局。
	if strings.Count(js, `SOCKS5上游出口 <button type="button" class="info-btn"`) != 1 {
		t.Fatalf("编辑表单的 SOCKS5上游出口标签旁应有 1 个“!”按钮，实际 %d 处", strings.Count(js, `SOCKS5上游出口 <button type="button" class="info-btn"`))
	}
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	html := string(ih)
	for _, want := range []string{
		`SOCKS5上游出口 <button type="button" class="info-btn"`,
		`入站卡片上显示 SOCKS5 上游出口`,
		`只看“SOCKS5上游出口方式”那行`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("面板内教程页／添加表单缺 1.4.62 SOCKS5 标签：%s", want)
		}
	}
	if strings.Contains(html, `<span>上游出口</span>`) || strings.Contains(html, `入站卡片上显示上游出口（`) {
		t.Fatal("面板内教程页不应再有旧上游出口标签")
	}
}

// TestKvLabelNoShrink1462 窄屏标签不换行：沙箱重渲染 360px 下
// “协议”竖排成“协／议”（1.4.61 起就有）、“SOCKS5上游出口方式”
// 10 字在详情弹窗里也被挤换行，根因是 .kv 的 flex 标签会被挤缩
// （行宽 215px、内容要 222px，标签 30px 被缩到 29px 就掉一个字）。
// 修法 .kv span{flex-shrink:0}，挤压由值承担（值有 break-all）。
func TestKvLabelNoShrink1462(t *testing.T) {
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	if !strings.Contains(string(css), ".kv span{flex-shrink:0}") {
		t.Fatal("style.css 应有 .kv span{flex-shrink:0}（1.4.62 窄屏标签不换行）")
	}
}

// TestRelayDocs1462 两份教程都写了入站卡片上的“中转”行（有匹配路由
// 显示“经××中转”，没有显示“仅直连”），且标签是 SOCKS5 新口径。
func TestRelayDocs1462(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	tmd := string(tut)
	for _, want := range []string{
		"面板版本现状以 **1.4.103** 为准",
		"入站卡片上显示 SOCKS5 上游出口",
		"入站卡片上还有一行“中转”",
		"经××中转",
		"仅直连",
		"只看“SOCKS5 上游出口方式”那行",
	} {
		if !strings.Contains(tmd, want) {
			t.Fatalf("TUTORIAL.md 缺 1.4.62 表述：%s", want)
		}
	}
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	html := string(ih)
	for _, want := range []string{
		"入站卡片上还有一行“中转”",
		"经××中转",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("面板内教程页缺 1.4.62 中转行说明：%s", want)
		}
	}
}
