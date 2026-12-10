package main

// ---------- 1.4.44：真机逐页核查发现的 8 处小问题 ----------
//
// 两台均已升 1.4.43、管理面板＋完整面板两面逐页验过后报的：
// ① 节点列表卡片切到中转路由／节点证书时还显示（1.4.39 设计只属于后端节点选项卡）；
// ② 侧边栏底部 landing-node 链接把 sing-box 断成 si／ng-box；
// ③ 历史记录组行复选框孤立在卡片顶部中央（全局 input{width:100%} 撑满整行）；
// ④ twin 提示文案“空着用原链接备注名”换行落单“名”；⑤ 流量页“暂无数据：暂无数据”重复；
// ⑥ 节点证书页占位符 (node-<ref>.crt / .key)；⑦ 订阅用户表头换行拥挤；
// ⑧ 备份搜索框与登记地址栏被浏览器自动填 nianba。

import (
	"os"
	"strings"
	"testing"
)

func TestVersion1444(t *testing.T) {
	if Version != "1.4.101" {
		t.Fatalf("Version 应为 1.4.50，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.101" {
		t.Fatalf("VERSION 文件应为 1.4.50，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestNodesListInBackendTab1444：节点列表（h2＋搜索工具条＋#nodes-list）
// 必须在后端节点选项卡面板（nodes-panel-backend）里面、即在中转路由面板
// （nodes-panel-relay）之前；切到另外两个选项卡时它随后端面板一起隐藏。
func TestNodesListInBackendTab1444(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	backend := strings.Index(html, `id="nodes-panel-backend"`)
	relay := strings.Index(html, `id="nodes-panel-relay"`)
	list := strings.Index(html, `id="nodes-list"`)
	if backend < 0 || relay < 0 || list < 0 {
		t.Fatalf("节点页缺后端面板／中转路由面板／节点列表：%d／%d／%d", backend, relay, list)
	}
	if !(backend < list && list < relay) {
		t.Fatalf("节点列表应在后端面板内（中转路由面板之前），实际位置：后端 %d、列表 %d、中转 %d", backend, list, relay)
	}
	if !strings.Contains(html, `<h2 style="margin-top:20px">节点列表</h2>`) {
		t.Fatalf("节点列表 h2 标题丢了")
	}
}

// TestHistoryCheckbox1444：历史记录组行里的复选框不再被全局 input{width:100%}
// 撑满整行——.list-row 里的 checkbox 定 18px、flex 不伸缩；全局规则本身不动。
func TestHistoryCheckbox1444(t *testing.T) {
	cs, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	css := string(cs)
	if !strings.Contains(css, `.list-row input[type="checkbox"]{width:18px; height:18px; flex:0 0 auto;`) {
		t.Fatalf("style.css 缺 .list-row 复选框 18px 定宽规则")
	}
	if !strings.Contains(css, `input,select,textarea{font:inherit;`) {
		t.Fatalf("全局 input 规则不应被删（修法是局部覆盖，不是去掉全局规则）")
	}
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	if !strings.Contains(string(aj), `data-group-check="`) {
		t.Fatalf("app.js 历史记录组行复选框丢了")
	}
}

// TestSidebarLinkNoBreak1444：侧边栏底部 landing-node 链接 1.4.70 已改成
// “落地节点，早期停更”，sing-box 二选一那段文字随之取消（nowrap 包裹
// 跟着取消）；第一条 zhexuexi-panel 链接不动。
func TestSidebarLinkNoBreak1444(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	if strings.Contains(html, `<span style="white-space:nowrap">sing-box</span> 二选一`) {
		t.Fatalf("侧栏 landing-node 链接应已改成“早期停更”，不应再有 sing-box 二选一")
	}
	if !strings.Contains(html, `landing-node（落地节点，早期停更）`) {
		t.Fatalf("侧栏 landing-node 链接应是“落地节点，早期停更”")
	}
	if !strings.Contains(html, `zhexuexi-panel（中转 + 面板）`) {
		t.Fatalf("第一条 zhexuexi-panel 链接不应动")
	}
}

// TestTwinHintNoBreak1444：twin 提示文案“空着用原链接备注名”整段包进 nowrap，
// 不再落单“名”；“节点名称”标签的 nowrap（1.4.42）还在。
func TestTwinHintNoBreak1444(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	if !strings.Contains(html, `<span style="white-space:nowrap">空着用原链接备注名</span>`) {
		t.Fatalf("twin 提示文案没包进 nowrap")
	}
	if !strings.Contains(html, `<span style="white-space:nowrap">节点名称</span>`) {
		t.Fatalf("“节点名称”标签的 nowrap（1.4.42）丢了")
	}
}

// TestTrafficNoData1444：无数据时图表只画一遍“暂无数据”——label 本身就是
// “暂无数据”时不再拼“：暂无数据”；“流量统计不可用”那路仍拼后缀。
func TestTrafficNoData1444(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	src := string(aj)
	if !strings.Contains(src, `label === '暂无数据' ? '暂无数据' : label + '：暂无数据'`) {
		t.Fatalf("drawChart 空数据分支没做去重")
	}
	if !strings.Contains(src, `drawChart([], '暂无数据')`) {
		t.Fatalf("无落地时仍应调 drawChart([], '暂无数据')")
	}
	if !strings.Contains(src, `drawChart([], '流量统计不可用')`) {
		t.Fatalf("“流量统计不可用”那路调用不应动")
	}
}

// TestCertCopy1444：节点证书页文案不再是占位符 (node-<ref>.crt / .key)，
// 按实际命名规则写（ref 是数字编号，如 node-1.crt／node-1.key）。
func TestCertCopy1444(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	if strings.Contains(html, `node-&lt;ref&gt;.crt`) {
		t.Fatalf("节点证书页还留着 (node-<ref>.crt / .key) 占位符")
	}
	if !strings.Contains(html, `按编号命名，如 node-1.crt／node-1.key`) {
		t.Fatalf("节点证书页没写成真实命名写法")
	}
}

// TestUserTableHeaders1444：订阅用户表头不换行（.user-table-wrap th nowrap）；
// 表本身仍在横向滚动容器里、粘性首／末列不动。
func TestUserTableHeaders1444(t *testing.T) {
	cs, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	css := string(cs)
	if !strings.Contains(css, `.user-table-wrap th{white-space:nowrap}`) {
		t.Fatalf("style.css 缺订阅用户表头 nowrap 规则")
	}
	if !strings.Contains(css, `.user-table-wrap table{min-width:900px}`) {
		t.Fatalf("用户表横向滚动的 min-width 不应动")
	}
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	if !strings.Contains(string(aj), `<th>链接走直连还是中转</th>`) {
		t.Fatalf("订阅用户表头文案不应动（只加 nowrap，不改文案）")
	}
}

// TestAutocompleteOff1444：备份搜索框与登记远程面板地址栏加 autocomplete="off"
// （浏览器不再自动填 nianba）；登录表单的自动填充不动。
func TestAutocompleteOff1444(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	for _, want := range []string{
		`id="sched-backup-search" class="list-search" type="search" autocomplete="off"`,
		`id="central-url" placeholder="http://203.0.113.1:11111" autocomplete="off"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html 缺 autocomplete=\"off\"：%s", want)
		}
	}
	for _, want := range []string{
		`id="login-user" name="username" autocomplete="username"`,
		`id="login-pass" name="password" type="password" autocomplete="current-password"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("登录表单的自动填充不应动：%s", want)
		}
	}
}
