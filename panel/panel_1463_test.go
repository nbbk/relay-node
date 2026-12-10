package main

// ---------- v1.4.63：四处排版修（只改排版，不改后端行为） ----------
//
// 起因（两台面板都已升 1.4.62，逐页验出，一单全修）：
// ①节点详情弹窗“上游 SOCKS5 代理”区标签重叠／截断；②入站模板弹窗
// “二维码”按钮文字被裁；③三张表列过窄、短词竖排换行；④完整面板节点页
// 后端节点卡片标题 IP 被截断；⑤顺手修设置备份子选项卡两处复选框标签。
//
// 修法（只改排版）：
// ①上游表单改单列（.node-upstream-form）：两列时每列约 230px（弹窗
// 560px 宽），“上游地址／上游密码”的 label＋hint＋ⓘ 挤成两行、ⓘ
// 贴到换行后的文字上，密码框占位文字也要 256px、框只有 229px；单列后
// 每项占满弹窗宽，label 改 flex 行、hint 是弹性项、ⓘ 不收缩不进文字流。
// 其他弹窗的 .form-grid 不动。
// ②.btn 加 white-space:nowrap：沙箱重渲染 360px／1280px 下按钮量出来
// 是满宽、没复现（可能是真机字体度量差异），做防御性加固——按钮文字
// 永不换行，配合已有的 .btn-row .btn{flex:0 0 auto}，按钮宽度不小于
// 文字宽、只会换行不会被裁；升完须真机再看一眼。
// ③三张表短词列 nowrap：表在横向滚动容器里、列宽不够时浏览器把短词列
// 往 1 字宽压（状态“正常”排成“正／常”、操作按钮排成“操／作”、表头
// 同款竖排）。短词列加 nowrap，挤压由能换行的长内容列承担（ID 的 mono
// 可断行、勾选摘要／正文预览本来就会换行）；表头三张表全锁 nowrap；
// 独立合并订阅表 min-width 与订阅用户表同款 900px。表格结构与数据不动。
// ④节点卡片标题改允许换行：1.4.55 定的单行省略与用户要的完整显示冲突，
// 标题在自然断点处换行，只有 IP 本身一行放不下时才在数字中间断
// （overflow-wrap:break-word）；徽标仍不收缩不断行。只动后端节点卡片。
// ⑤备份页复选框：全局 input{width:100%} 把 label 里的 checkbox 撑满
// 整行（“启用自动备份”量出来 checkbox 就 101px 宽），且 .btn-row 里
// 的 label 是可收缩的 flex 项、中文按字断行；自动备份行三个 label 都
// 不换行不收缩、checkbox 定 18px；R2／七牛云的启用 label 改行内 flex、
// checkbox 同款 18px。
//
// VERSION 与全部写死版本断言升到 1.4.63。

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1463 版本号与 VERSION 文件都是 1.4.70。
func TestVersion1463(t *testing.T) {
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

// TestChangelog1463 CHANGELOG 有 v1.4.63 一节，写明四处排版修。
func TestChangelog1463(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.63") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.63 一节")
	}
	// 只查 v1.4.63 这一节（之后是 v1.4.62），免得旧节里的词蒙混过关。
	sec := s[strings.Index(s, "### v1.4.63"):]
	if i := strings.Index(sec[10:], "### v1.4.62"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"上游 SOCKS5 代理", "二维码", "正／常", "完整显示", "启用自动备份"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.63 一节应提到：%s", want)
		}
	}
}

// TestUpstreamFormSingleCol1463 节点详情上游表单是单列：app.js 里
// 上游表单的 form-grid 带 node-upstream-form 类；style.css 里单列＋
// label flex 行＋ⓘ 不收缩；其他 .form-grid 不动（两列规则仍在）。
func TestUpstreamFormSingleCol1463(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	if !strings.Contains(string(aj), `'<div class="form-grid node-upstream-form">'`) {
		t.Fatal("app.js 里节点详情上游表单应带 node-upstream-form 类")
	}
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	c := string(css)
	for _, want := range []string{
		".node-upstream-form{grid-template-columns:1fr}",
		".node-upstream-form label{display:flex;",
		".node-upstream-form label .ib-help-btn,.node-upstream-form label .info-btn{flex-shrink:0;",
	} {
		if !strings.Contains(c, want) {
			t.Fatalf("style.css 缺 1.4.63 上游表单单列规则：%s", want)
		}
	}
	// 两列默认规则仍在（其他表单不动）。
	if !strings.Contains(c, ".form-grid{display:grid; grid-template-columns:1fr 1fr;") {
		t.Fatal("style.css 里 .form-grid 两列默认规则不应动")
	}
}

// TestTableNowrap1463 三张表短词列不换行：两张新包类在 app.js 里，
// nowrap 规则与合并订阅表 min-width 在 style.css 里；订阅用户表已有
// 的粘性首／末列与 th nowrap 不动。
func TestTableNowrap1463(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`<div class="table-wrap indmerged-table-wrap">`,
		`<div class="table-wrap ann-table-wrap">`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺 1.4.63 表包类：%s", want)
		}
	}
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	c := string(css)
	// v1.4.64：订阅用户表改口径——1.4.63 的“除 ID 外全部列 nowrap”把表撑出
	// 卡片，改成只锁短词列（序号／到期／状态／链接模式／操作）nowrap，长内容列
	// 可换行。断言跟新口径走。
	for _, want := range []string{
		".user-table-wrap td:nth-child(1),.user-table-wrap td:nth-child(7),.user-table-wrap td:nth-child(9),.user-table-wrap td:nth-child(10),.user-table-wrap td:nth-child(11){white-space:nowrap}",
		".indmerged-table-wrap table{min-width:900px}",
		".indmerged-table-wrap th{white-space:nowrap}",
		".ann-table-wrap th{white-space:nowrap}",
		".ann-table-wrap td:nth-child(2),.ann-table-wrap td:nth-child(4){white-space:nowrap}",
	} {
		if !strings.Contains(c, want) {
			t.Fatalf("style.css 缺 1.4.64 表格短列规则：%s", want)
		}
	}
	// 订阅用户表已有的粘性列与表头 nowrap 不动。
	for _, want := range []string{
		".user-table-wrap th{white-space:nowrap}",
		".user-table-wrap table{min-width:900px}",
	} {
		if !strings.Contains(c, want) {
			t.Fatalf("style.css 里订阅用户表原有规则不应动：%s", want)
		}
	}
}

// TestButtonsNoWrap1463 按钮文字不换行：.btn 规则里有
// white-space:nowrap（入站模板“二维码”按钮防御性加固）。
func TestButtonsNoWrap1463(t *testing.T) {
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	c := string(css)
	i := strings.Index(c, ".btn{")
	if i < 0 {
		t.Fatal("style.css 里应有 .btn 规则")
	}
	rule := c[i : i+400]
	if !strings.Contains(rule, "white-space:nowrap") {
		t.Fatal("style.css 里 .btn 规则应有 white-space:nowrap（1.4.63 按钮文字不换行）")
	}
}

// TestNodeCardTitleWrap1463 后端节点卡片标题允许换行：h3 规则是
// white-space:normal＋overflow-wrap:break-word，不再是单行省略；
// 徽标仍不收缩不断行；其他卡片的标题规则不动。
func TestNodeCardTitleWrap1463(t *testing.T) {
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	c := string(css)
	i := strings.Index(c, ".mini-card[data-node-card] .mini-top h3{")
	if i < 0 {
		t.Fatal("style.css 里应有节点卡片标题规则")
	}
	rule := c[i : i+200]
	for _, want := range []string{"white-space:normal", "overflow-wrap:break-word"} {
		if !strings.Contains(rule, want) {
			t.Fatalf("节点卡片标题规则应含 %s（1.4.63 完整显示），实际：%s", want, rule)
		}
	}
	if strings.Contains(rule, "text-overflow:ellipsis") {
		t.Fatalf("节点卡片标题不应再是单行省略，实际：%s", rule)
	}
	if !strings.Contains(c, ".mini-card[data-node-card] .mini-top>span{flex-shrink:0; white-space:nowrap}") {
		t.Fatal("节点卡片徽标不收缩不断行的规则不应动")
	}
}

// TestBackupCheckbox1463 备份页复选框标签：自动备份行带 bk-auto-row
// 类、R2／七牛云启用 label 带 check-inline 类；style.css 里两处规则
// 都有、checkbox 定 18px。
func TestBackupCheckbox1463(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	html := string(ih)
	for _, want := range []string{
		`class="btn-row bk-auto-row"`,
		`<label class="small check-inline"><input id="rb-r2-enabled" type="checkbox"> 启用 R2 上传</label>`,
		`<label class="small check-inline"><input id="rb-qn-enabled" type="checkbox"> 启用七牛云上传</label>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html 缺 1.4.63 备份复选框类：%s", want)
		}
	}
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	c := string(css)
	for _, want := range []string{
		`.bk-auto-row>label{display:inline-flex;`,
		`.bk-auto-row input[type="checkbox"]{width:18px;`,
		`.check-inline{display:inline-flex;`,
		`.check-inline input[type="checkbox"]{width:18px;`,
	} {
		if !strings.Contains(c, want) {
			t.Fatalf("style.css 缺 1.4.63 备份复选框规则：%s", want)
		}
	}
}

// TestTutorialVersion1463 仓库教程的版本现状句是 1.4.70。
func TestTutorialVersion1463(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.100** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.70")
	}
}
