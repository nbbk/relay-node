package main

// ---------- v1.4.71：手机版界面错乱修复＋教程页加“打包工具” ----------

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1471 版本号与 VERSION 文件都是 1.4.71。
func TestVersion1471(t *testing.T) {
	if Version != "1.4.103" {
		t.Fatalf("Version 应为 1.4.71，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.103" {
		t.Fatalf("VERSION 文件应为 1.4.71，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1471 CHANGELOG 有 v1.4.71 一节（置顶，在 v1.4.70 之上），
// 写明手机版修法逐项＋教程一节＋升级注意。
func TestChangelog1471(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.71") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.71 一节")
	}
	if strings.Index(s, "### v1.4.71") > strings.Index(s, "### v1.4.70") {
		t.Fatal("CHANGELOG.md 里 v1.4.71 一节应在 v1.4.70 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.71"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"手机版", "顶栏", "抽屉", "打包工具", "桌面端", "备份行", "stats-table"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.71 一节应提到：%s", want)
		}
	}
}

// TestTutorialVersion1471 仓库教程的版本现状句是 1.4.71。
func TestTutorialVersion1471(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.71")
	}
}

// TestTutorialBrandSection1471 仓库教程有第 6 章全新版打包工具一节，
// 指到客户端仓的工具目录与教程文件，不用用户真实域名和 IP。
func TestTutorialBrandSection1471(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	s := string(tut)
	for _, want := range []string{
		"## 6 打包工具（brand）",
		"tools/brand-setup/packaging-values-web/",
		"PACKAGING-VALUES-WEB.md",
		"Ed25519",
		"已经在跑的部署不要用这套工具换 keystore",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("TUTORIAL.md 的第 6 章应提到：%s", want)
		}
	}
}

// TestTutorialBrandTab1471 面板内教程页有“打包工具”选项卡（id brand，
// 在“订阅与分组”之后）：完整模式 11 个、管理模式 9 个，都含 brand。
func TestTutorialBrandTab1471(t *testing.T) {
	b, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "const TUT_TABS = ['start', 'deploy', 'landing', 'nodes', 'subscription', 'brand', 'upstream', 'relay', 'traffic', 'backup', 'troubleshoot', 'client', 'monitor', 'gateway'];") {
		t.Fatal("app.js 的 TUT_TABS 应在 subscription 之后加 'brand'、末尾加 client/monitor/gateway（共 14 个）")
	}
	if !strings.Contains(s, "const TUT_MANAGER_TABS = ['start', 'nodes', 'subscription', 'brand', 'upstream', 'relay', 'traffic', 'backup', 'troubleshoot', 'client', 'monitor', 'gateway'];") {
		t.Fatal("app.js 的 TUT_MANAGER_TABS 应在 subscription 之后加 'brand'、末尾加 client/monitor/gateway（共 12 个）")
	}
}

// mobileCSS1471 取 style.css 里 v1.4.71 的手机媒体查询块（文件末尾，
// 从 v1.4.71 注释后的 @media (max-width:640px) 起到文件尾）。
func mobileCSS1471(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	s := string(b)
	i := strings.Index(s, "v1.4.71")
	if i < 0 {
		t.Fatal("style.css 里应有 v1.4.71 注释")
	}
	j := strings.Index(s[i:], "@media (max-width:640px)")
	if j < 0 {
		t.Fatal("style.css 里 v1.4.71 注释后应有 @media (max-width:640px)")
	}
	return s[i+j:]
}

// desktopCSS1471 取 style.css 里 v1.4.71 注释之前的部分（桌面端规则）。
func desktopCSS1471(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	s := string(b)
	i := strings.Index(s, "v1.4.71")
	if i < 0 {
		t.Fatal("style.css 里应有 v1.4.71 注释")
	}
	return s[:i]
}

// TestMobileCSSInMediaQuery1471 全部手机版修复都在 ≤640px 媒体查询里：
// 顶栏藏 IP、抽屉实面玻璃、fixed 背景改 scroll、选项卡收 padding／字号、
// stats-table 横滑、合并订阅表放宽、备份行换行、证书搜索框占满行。
// 例外（1.4.86）：审计表那组列宽规则移出手机档、全视口生效（桌面端原来不生效，
// 操作列被压成竖排），不再断言它们在媒体查询块里，见 TestAuditTableCss1486。
func TestMobileCSSInMediaQuery1471(t *testing.T) {
	m := mobileCSS1471(t)
	for _, want := range []string{
		".topbar-ip{display:none}",
		".sidebar{\n    background:var(--lg-solid-bg);",
		"html[data-theme=\"glass\"] body{background-attachment:scroll}",
		"padding:10px 6px; font-size:13px}",
		".settings-tabs, .central-tabs, .rb-tabs, .add-tabs, .service-tabs, .fw-tabs, .sub-tabs, .links-tabs, .nodes-tabs, .certs-tabs, .manage-tabs, .traffic-tabs{padding:10px 0 0}",
		"#sub-plan-list .table-wrap table{min-width:800px}",
		".stats-table-wrap{overflow-x:auto}",
		"table.stats-table{min-width:560px}",
		".indmerged-table-wrap table{min-width:1080px}",
		"#sched-backup-list .kv, #rb-r2-list .kv, #rb-qn-list .kv, #rb-up-list .kv{flex-wrap:wrap}",
		".list-toolbar .list-search{flex:1 1 100%; max-width:none}",
		".mini-row>span{flex-shrink:0}",
		".central-landing-head>span:last-child{white-space:nowrap; flex-shrink:0}",
		".kv b, .mini-row b, .stats-tile .t-break, .list-row .cell-name{word-break:keep-all; overflow-wrap:break-word}",
	} {
		if !strings.Contains(m, want) {
			t.Fatalf("style.css 的 v1.4.71 媒体查询块里应有：%s", want)
		}
	}
}

// TestMobileTopbarOpaque1471 v1.4.102：手机上顶栏与桌面端一样是满宽常驻玻璃
// 条（1.4.101 的 ≤540px 胶囊圆角 22px 已撤）；玻璃抽屉改实面玻璃
// （.94/.90＋blur 48px）＋弹簧滑入，各主题都走同一条（不再只限玻璃主题），
// 避免新主题的半透明 --surface 在手机上透字；旧 0.98 不透明顶栏与实色无
// blur 抽屉已撤。
func TestMobileTopbarOpaque1471(t *testing.T) {
	m := mobileCSS1471(t)
	for _, want := range []string{
		".sidebar{\n    background:var(--lg-solid-bg);",
	} {
		if !strings.Contains(m, want) {
			t.Fatalf("style.css 的 v1.4.71 媒体查询块里应有：%s", want)
		}
	}
	if strings.Contains(m, "border-radius:22px; margin:8px 10px 0") {
		t.Fatal("style.css 的手机档里不应再有 ≤540px 顶栏胶囊（1.4.102 已撤）")
	}
}

// TestTabScrollIntoView1471 点选选项卡后把选中项滚进视野：app.js 有
// matchMedia ≤640px 守卫的 document click 监听，只在手机宽度生效。
func TestTabScrollIntoView1471(t *testing.T) {
	b, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	s := string(b)
	for _, want := range []string{
		"window.matchMedia('(max-width: 640px)').matches",
		"ev.target.closest('[role=\"tab\"]')",
		"tab.scrollIntoView({ behavior: 'auto', inline: 'nearest', block: 'nearest' })",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 里应有选项卡滚动进视野的接线：%s", want)
		}
	}
}

// TestStatsTableWrap1471 三处 stats-table 外包一层 .stats-table-wrap
// （节点统计表、入站明细表、集中管理统计表），手机上走卡片内横滑。
func TestStatsTableWrap1471(t *testing.T) {
	b, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	s := string(b)
	for _, want := range []string{
		"'<div class=\"stats-table-wrap\"><table class=\"stats-table\">' + head +",
		"'<div class=\"stats-detail-title\">入站明细</div><div class=\"stats-table-wrap\"><table class=\"stats-table\">' +",
		"'<div class=\"stats-table-wrap\"><table class=\"stats-table\"><tr><th>面板</th><th>中转</th><th>直连</th><th>其它</th><th>合计</th></tr>' +",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 里三处 stats-table 应外包 .stats-table-wrap，缺：%s", want)
		}
	}
	if n := strings.Count(s, "<div class=\"stats-table-wrap\">"); n != 3 {
		t.Fatalf("app.js 里 <div class=\"stats-table-wrap\"> 应出现 3 次（三处表），实际 %d 次", n)
	}
}

// TestMobileUserTableUnsticky1471 手机上订阅用户表取消首／末列固定定位。
func TestMobileUserTableUnsticky1471(t *testing.T) {
	m := mobileCSS1471(t)
	want := ".user-table-wrap th:first-child, .user-table-wrap td:first-child, .user-table-wrap th:last-child, .user-table-wrap td:last-child{position:static}"
	if !strings.Contains(m, want) {
		t.Fatalf("style.css 的 v1.4.71 媒体查询块里应有：%s", want)
	}
}

// TestMobileIndmergedMinWidth1471 手机上合并订阅表放宽到 min-width 1080px。
func TestMobileIndmergedMinWidth1471(t *testing.T) {
	m := mobileCSS1471(t)
	if !strings.Contains(m, ".indmerged-table-wrap table{min-width:1080px}") {
		t.Fatal("style.css 的 v1.4.71 媒体查询块里应有 .indmerged-table-wrap table{min-width:1080px}")
	}
}

// TestMobileBackupWrap1471 手机上备份行换行：本地备份与 R2／七牛云／更新服务器
// 远程备份同款 .kv 结构一起修，按钮列不收缩（v1.4.77：更新服务器列表补进选择器）。
func TestMobileBackupWrap1471(t *testing.T) {
	m := mobileCSS1471(t)
	for _, want := range []string{
		"#sched-backup-list .kv, #rb-r2-list .kv, #rb-qn-list .kv, #rb-up-list .kv{flex-wrap:wrap}",
		"#sched-backup-list .kv>span:last-child, #rb-r2-list .kv>span:last-child, #rb-qn-list .kv>span:last-child, #rb-up-list .kv>span:last-child{flex-shrink:0}",
	} {
		if !strings.Contains(m, want) {
			t.Fatalf("style.css 的 v1.4.71 媒体查询块里应有：%s", want)
		}
	}
}

// TestMobileTableHeaders1471 手机上档位／分组两张表表头不换行
// （不被压成一字一行竖排）。审计表表头 1.4.86 起移到媒体查询外面全视口生效，
// 不再断言它在手机档里，见 TestAuditTableCss1486。
func TestMobileTableHeaders1471(t *testing.T) {
	m := mobileCSS1471(t)
	want := "#sub-plan-list .table-wrap th, #sub-group-list .table-wrap th{white-space:nowrap}"
	if !strings.Contains(m, want) {
		t.Fatalf("style.css 的 v1.4.71 媒体查询块里应有：%s", want)
	}
}

// TestMobileWordBreak1471 手机上断字改 keep-all：.kv b／.mini-row b／
// stats-tile .t-break／.list-row .cell-name／stats-table td，词内不断，
// 只在超出行宽时由 overflow-wrap 断行。
func TestMobileWordBreak1471(t *testing.T) {
	m := mobileCSS1471(t)
	for _, want := range []string{
		".kv b, .mini-row b, .stats-tile .t-break, .list-row .cell-name{word-break:keep-all; overflow-wrap:break-word}",
		"table.stats-table td{word-break:keep-all; overflow-wrap:break-word}",
	} {
		if !strings.Contains(m, want) {
			t.Fatalf("style.css 的 v1.4.71 媒体查询块里应有：%s", want)
		}
	}
}

// TestMobileCertSearch1471 手机上证书搜索框工具条换行、搜索框占满一行。
func TestMobileCertSearch1471(t *testing.T) {
	m := mobileCSS1471(t)
	for _, want := range []string{
		".list-toolbar{flex-wrap:wrap}",
		".list-toolbar .list-search{flex:1 1 100%; max-width:none}",
	} {
		if !strings.Contains(m, want) {
			t.Fatalf("style.css 的 v1.4.71 媒体查询块里应有：%s", want)
		}
	}
}

// TestDesktopUnchanged1471 桌面端规则不动：v1.4.71 注释之前的部分里，
// 玻璃抽屉仍 0.60 磨砂（变量块）、stats-table 仍 min-width:0、
// 订阅用户表首／末列仍 sticky、合并订阅表仍 900px、选项卡仍 10px 16px／15px、
// .topbar-ip 仍 display:flex（display:none 只在手机媒体查询里）。
// v1.4.101 例外：玻璃顶栏平时透明的旧规则已撤（改常驻玻璃胶囊，见文件末尾
// 新一节），桌面端部分不应再有它。
func TestDesktopUnchanged1471(t *testing.T) {
	d := desktopCSS1471(t)
	for _, want := range []string{
		"rgba(230,238,248,0.60)",
		"table.stats-table{width:100%;border-collapse:collapse;font-size:14px;margin-top:12px;min-width:0}",
		".user-table-wrap th:first-child,.user-table-wrap td:first-child{position:sticky;left:0",
		".user-table-wrap th:last-child,.user-table-wrap td:last-child{position:sticky;right:0",
		".indmerged-table-wrap table{min-width:900px}",
		"padding:10px 16px; font-size:15px",
		".topbar-ip{display:flex",
	} {
		if !strings.Contains(d, want) {
			t.Fatalf("style.css 的桌面端部分（v1.4.71 注释之前）应仍有：%s", want)
		}
	}
	if strings.Contains(d, "html[data-theme=\"glass\"] .topbar{background:transparent") {
		t.Fatal("1.4.101 已撤玻璃顶栏平时透明规则（改常驻玻璃胶囊）")
	}
	if strings.Contains(d, ".topbar-ip{display:none}") {
		t.Fatal("style.css 的桌面端部分不应有 .topbar-ip{display:none}（只许在手机媒体查询里）")
	}
	if strings.Contains(d, "stats-table-wrap") {
		t.Fatal("style.css 的桌面端部分不应有 stats-table-wrap（只许在手机媒体查询里）")
	}
}

// TestVersionAssertions1471 旧版写死版本断言已同步到 1.4.71：
// panel/*_test.go 里不应再有旧版号的写死版本比较（Version !=／==），
// 也不应再有旧版号的教程版本现状句断言。
// 旧版号字面量拆开写，免得本文件自己含旧版号；报错信息里的旧版号
// （历史注释／旧测试的失败文案）不算没同步，只查断言本身。
func TestVersionAssertions1471(t *testing.T) {
	old := "1.4." + "70"
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读 panel 目录失败：%v", err)
	}
	n := 0
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(e.Name())
		if err != nil {
			t.Fatalf("读 %s 失败：%v", e.Name(), err)
		}
		n++
		for _, ln := range strings.Split(string(b), "\n") {
			if (strings.Contains(ln, "\""+old+"\"") || strings.Contains(ln, "'"+old+"'")) && (strings.Contains(ln, "!=") || strings.Contains(ln, "==")) {
				t.Fatalf("%s 里还有旧版号 %s 的写死版本比较，没同步到 1.4.71：%s", e.Name(), old, strings.TrimSpace(ln))
			}
			if strings.Contains(ln, "面板版本现状以 **"+old+"** 为准") {
				t.Fatalf("%s 里还有旧版号 %s 的教程版本断言，没同步到 1.4.71：%s", e.Name(), old, strings.TrimSpace(ln))
			}
		}
	}
	if n == 0 {
		t.Fatal("panel 目录下应有 *_test.go")
	}
}
