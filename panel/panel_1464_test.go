package main

// ---------- v1.4.65：1.4.63 逐页验剩下的排版问题，一单全修（只改排版，不改后端行为） ----------
//
// 起因（两台面板都已升 1.4.63，逐页验出）：
// ①管理面板节点页入站模板弹窗“二维码”按钮仍裁字；②管理面板订阅页订阅用户表
// 溢出卡片；③管理面板设置基础公告表标题仍折字；④完整面板节点页后端节点卡片
// 标题 IP 从中间断开；⑤顺手修同款 checkbox-in-label 两处（全选／公告置顶）。
//
// 修法（只改排版）：
// ①入站按钮行改紧凑尺寸：沙箱 360／800／1280 三档视口＋最宽真实数据（长 SNI／
// 72 字 REALITY 公钥／超长入站名）都量出按钮满宽，代码里无宽度上限——.btn
// flex:0 0 auto＋nowrap、.card 无 overflow、弹窗只纵向滚动、资源 no-cache、
// body 已有 -webkit-text-size-adjust:100%，根因未定位（见 164-changes.md）。
// 本版只消拥挤：入站卡片按钮行加 ib-btn-row 类，按钮改紧凑尺寸，与节点卡片
// 按钮（1.4.18）同款 12px／5px 7px；行仍换行，不用 nowrap（360px 下 7 个
// 紧凑按钮一行放不下会溢出卡片）。升版后真机复验仲裁。
// ②订阅用户表改口径：1.4.63 的“除 ID 外全部列 nowrap”把表宽撑出卡片、底部
// 出横向滚动条、右侧“链接走直连还是中转”表头被卡片右缘截断。只锁短词列
// （序号／到期徽标／状态徽标／链接模式短标签／操作按钮）nowrap；长内容列
// （名字／档位／权限组／已用总流量／注册时间）恢复可换行，挤压由它们承担；
// 表 min-width 900px、表头 nowrap、粘性首／末列不动。
// ③公告标题列加 keep-all：CJK 默认按字断行把“开发成功”折成“开发成／功”。
// 标题 td 加 word-break:keep-all（短标题整词不断，只在空格／标点处断）＋
// min-width:96px（约 7 字一行），再加 overflow-wrap:break-word 兜底（单个
// 超长无空格标题实在放不下时才在词中断开，不撑出卡片）；创建时间与操作列
// 的 nowrap 不动。
// ④节点卡片标题 IP 包进 nowrap 行内元素：h3 里“（IP）”包进
// <span class="nowrap">，换行只发生在名字与 IP 之间，不拆 IP 中间；h3
// 的 white-space:normal＋overflow-wrap:break-word 仍作兜底（卡片极窄时
// IP 实在放不下才断，不溢出卡片）；一行能放下的（如测试机）保持一行。
// ⑤两处 checkbox-in-label 按备份页同款修法：链接全选 label 与公告置顶
// label 加 check-inline 类（行内 flex、checkbox 定 18px、整行不换行）。
//
// VERSION 与全部写死版本断言升到 1.4.64。

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1464 版本号与 VERSION 文件都是 1.4.70。
func TestVersion1464(t *testing.T) {
	if Version != "1.4.101" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.101" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1464 CHANGELOG 有 v1.4.65 一节，写明五处排版修。
func TestChangelog1464(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.64") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.64 一节")
	}
	// 只查 v1.4.64 这一节（之后是 v1.4.63），免得旧节里的词蒙混过关。
	sec := s[strings.Index(s, "### v1.4.64"):]
	if i := strings.Index(sec[10:], "### v1.4.63"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"二维码", "订阅用户表", "开发成功", "154.37.217.135", "全选", "置顶"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.64 一节应提到：%s", want)
		}
	}
}

// TestInboundButtonRow1464 入站模板弹窗入站卡片按钮行改紧凑尺寸：
// app.js 里入站卡片按钮行带 ib-btn-row 类；style.css 里该行按钮是
// 12px／5px 7px；行仍换行（没有给 ib-btn-row 加 flex-wrap:nowrap）；
// 全局 .btn 的 white-space:nowrap 不动。
func TestInboundButtonRow1464(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	if !strings.Contains(string(aj), `'<div class="btn-row ib-btn-row">'`) {
		t.Fatal("app.js 里入站卡片按钮行应带 ib-btn-row 类")
	}
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	c := string(css)
	if !strings.Contains(c, ".ib-btn-row .btn{padding:5px 7px; font-size:12px}") {
		t.Fatal("style.css 里应有 .ib-btn-row 紧凑按钮规则（12px／5px 7px）")
	}
	if strings.Contains(c, ".ib-btn-row{flex-wrap:nowrap") {
		t.Fatal("入站按钮行不应加 flex-wrap:nowrap（360px 下 7 个按钮一行放不下会溢出卡片）")
	}
	if !strings.Contains(c, ".btn-row .btn{flex:0 0 auto}") {
		t.Fatal("style.css 里 .btn-row .btn flex:0 0 auto 不应动")
	}
}

// TestSubUserTableFits1464 订阅用户表改口径：只锁短词列 nowrap，
// 1.4.63 的“除 ID 外全部列 nowrap”规则已删；表 min-width 900px、
// 表头 nowrap、粘性首／末列不动；长内容列恢复可换行（规则里不出现）。
func TestSubUserTableFits1464(t *testing.T) {
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	c := string(css)
	if strings.Contains(c, ".user-table-wrap td:not(:nth-child(2)){white-space:nowrap}") {
		t.Fatal("style.css 里 1.4.63 的订阅用户表全列 nowrap 规则应已删掉（它把表撑出卡片）")
	}
	if !strings.Contains(c, ".user-table-wrap td:nth-child(1),.user-table-wrap td:nth-child(7),.user-table-wrap td:nth-child(9),.user-table-wrap td:nth-child(10),.user-table-wrap td:nth-child(11){white-space:nowrap}") {
		t.Fatal("style.css 里应有订阅用户表短词列 nowrap 规则（序号／到期／状态／链接模式／操作）")
	}
	// 光改口径还不够：沙箱 1280px 实测表仍 936px、容器 908px——本表横向
	// cell padding 从 12px 收至 8px（只收本表，其他表不动），最小宽约 848px。
	if !strings.Contains(c, ".user-table-wrap th,.user-table-wrap td{padding:11px 8px}") {
		t.Fatal("style.css 里应有订阅用户表横向 padding 收紧规则（11px 8px）")
	}
	for _, want := range []string{
		".user-table-wrap table{min-width:900px}",
		".user-table-wrap th{white-space:nowrap}",
		".user-table-wrap th:first-child,.user-table-wrap td:first-child{position:sticky;left:0;",
		".user-table-wrap th:last-child,.user-table-wrap td:last-child{position:sticky;right:0;",
	} {
		if !strings.Contains(c, want) {
			t.Fatalf("style.css 里订阅用户表原有规则不应动：%s", want)
		}
	}
}

// TestAnnouncementTitleKeepAll1464 公告标题列不折字：标题 td 是
// keep-all＋overflow-wrap:break-word＋min-width:96px；创建时间与
// 操作列的 nowrap 不动；表头 nowrap 不动。
func TestAnnouncementTitleKeepAll1464(t *testing.T) {
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	c := string(css)
	if !strings.Contains(c, ".ann-table-wrap td:nth-child(1){word-break:keep-all; overflow-wrap:break-word; min-width:96px}") {
		t.Fatal("style.css 里应有公告标题列 keep-all 规则（word-break:keep-all＋overflow-wrap:break-word＋min-width:96px）")
	}
	for _, want := range []string{
		".ann-table-wrap th{white-space:nowrap}",
		".ann-table-wrap td:nth-child(2),.ann-table-wrap td:nth-child(4){white-space:nowrap}",
	} {
		if !strings.Contains(c, want) {
			t.Fatalf("style.css 里公告表原有规则不应动：%s", want)
		}
	}
}

// TestNodeCardTitleIPNoWrap1464 节点卡片标题 IP 不拆散：nodeMiniCard
// 把“（IP）”包进 <span class="nowrap">；style.css 里有 .nowrap 规则；
// h3 仍是 white-space:normal＋overflow-wrap:break-word（兜底），不是
// 单行省略；徽标仍不收缩不断行。
func TestNodeCardTitleIPNoWrap1464(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	if !strings.Contains(string(aj), `'<span class="nowrap">（' + esc(n.address || '') + '）</span></h3>`) {
		t.Fatal("app.js 里 nodeMiniCard 应把 IP 包进 <span class=\"nowrap\">")
	}
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	c := string(css)
	if !strings.Contains(c, ".nowrap{white-space:nowrap}") {
		t.Fatal("style.css 里应有 .nowrap 规则")
	}
	i := strings.Index(c, ".mini-card[data-node-card] .mini-top h3{")
	if i < 0 {
		t.Fatal("style.css 里应有节点卡片标题规则")
	}
	rule := c[i : i+200]
	for _, want := range []string{"white-space:normal", "overflow-wrap:break-word"} {
		if !strings.Contains(rule, want) {
			t.Fatalf("节点卡片标题规则应含 %s（1.4.64 兜底），实际：%s", want, rule)
		}
	}
	if strings.Contains(rule, "text-overflow:ellipsis") {
		t.Fatalf("节点卡片标题不应再是单行省略，实际：%s", rule)
	}
	if !strings.Contains(c, ".mini-card[data-node-card] .mini-top>span{flex-shrink:0; white-space:nowrap}") {
		t.Fatal("节点卡片徽标不收缩不断行的规则不应动")
	}
}

// TestCheckboxLabels1464 两处 checkbox-in-label 按备份页同款修法：
// 链接全选 label 与公告置顶 label 带 check-inline 类；style.css 里
// .check-inline 规则都有、checkbox 定 18px；index.html 里的四个 check-inline
// 不动（备份页 R2／七牛云各一个，设置页 OSS 启用一个，v1.4.73 加的第三个；
// 看门狗卡启用开关一个，v1.4.75 加的第四个）。
func TestCheckboxLabels1464(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`<label class="check-inline"><input type="checkbox" id="links-select-all">`,
		`<label class="check-inline"><input id="announcement-pinned" type="checkbox"`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺 1.4.64 复选框 check-inline 类：%s", want)
		}
	}
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	c := string(css)
	for _, want := range []string{
		`.check-inline{display:inline-flex;`,
		`.check-inline input[type="checkbox"]{width:18px;`,
	} {
		if !strings.Contains(c, want) {
			t.Fatalf("style.css 缺 check-inline 规则：%s", want)
		}
	}
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	if (strings.Count(string(ih), "check-inline")) != 5 {
		t.Fatal("index.html 里的五个 check-inline 不应动（备份页 R2／七牛云／更新服务器各一个，设置页 OSS 启用一个，看门狗卡启用开关一个）")
	}
}

// TestTutorialVersion1464 仓库教程的版本现状句是 1.4.70。
func TestTutorialVersion1464(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.101** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.70")
	}
}
