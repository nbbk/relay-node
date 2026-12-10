package main

// 面板 1.4.78：保姆级教程知识库＋“!”注解＋网关弹窗＋第三方链接。
//
// 约定：
//   - 版本四件套（Version/Changelog/TutorialVersion/VersionAssertions）
//     在 panel_1477_test.go 里，bump-1478.py 已抬升到 1.4.78；本文件只
//     测 1.4.78 的新行为。
//   - “!”按钮 204 个：字段 hint 185 个（index.html 100＋app.js 85）＋
//     卡片级长说明 18 个（h182–h187＋看板 h189–h195＋转换 h196–h200）＋1 个共用重复
//     （h194 排行说明同时挂在用户表与入站表上，样图同款；h201 中转专用说明
//     同时挂在添加与编辑弹窗上，编辑弹窗那份计在 app.js 的 85 个 hint 里）；INFO_NOTES
//     同数 202 条（共用的 h194、h201 各只记一条）。
//   - 文案留 DOM 隐藏态：hint span 全部 hidden，INFO_NOTES body 与之同文。

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func readFile1478(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(rel))
	if err != nil {
		t.Fatalf("读 %s 失败：%v", rel, err)
	}
	return string(b)
}

var tutTabs1478 = []string{"start", "deploy", "landing", "nodes", "subscription", "brand", "upstream", "relay", "traffic", "backup", "troubleshoot", "client", "monitor", "gateway"}

// TestInfoNotes1478 INFO_NOTES 完整性：204 条（h1–h204），每条有 title/body，
// tut 只取 14 个子选项卡之一；h182 另有 bodyManager（管理面板模式取管理版文案）。
func TestInfoNotes1478(t *testing.T) {
	js := readFile1478(t, filepath.Join("web", "app.js"))
	re := regexp.MustCompile(`"h(\d+)": \{"title": "([^"]*)", "body": "((?:[^"\\]|\\.)*)"(, "bodyManager": "((?:[^"\\]|\\.)*)")?(, "tut": ("[a-z]+"|null))?\}`)
	seen := map[int]bool{}
	tutOK := map[string]bool{}
	for _, s := range tutTabs1478 {
		tutOK[s] = true
	}
	for _, m := range re.FindAllStringSubmatch(js, -1) {
		n, _ := strconv.Atoi(m[1])
		seen[n] = true
		if strings.TrimSpace(m[2]) == "" {
			t.Errorf("INFO_NOTES h%d 没有 title", n)
		}
		if strings.TrimSpace(m[3]) == "" {
			t.Errorf("INFO_NOTES h%d 没有 body", n)
		}
		tut := m[7]
		if tut != "" && tut != "null" {
			tut = strings.Trim(tut, `"`)
			if !tutOK[tut] {
				t.Errorf("INFO_NOTES h%d 的 tut %q 不在 14 个子选项卡里", n, tut)
			}
		}
	}
	if len(seen) != 204 {
		t.Fatalf("INFO_NOTES 应为 204 条，实际 %d 条", len(seen))
	}
	for i := 1; i <= 204; i++ {
		if !seen[i] {
			t.Errorf("INFO_NOTES 缺 h%d", i)
		}
	}
	// h182 限流公式：双版本文案（完整面板“本台中转机”／管理面板“各中转面板”）。
	if !strings.Contains(js, `"h182": {"title": "限流端口与倍率"`) || !strings.Contains(js, `"bodyManager": "开了限流的订阅，每人每台中转机上占一个独立监听端口`) {
		t.Error("INFO_NOTES h182 应有 body 与 bodyManager（限流公式双版本）")
	}
	// 动态 hint（上游密码）两分支拼成静态文案。
	if !strings.Contains(js, "已设置，留空不改；换地址后留空＝无密码／选填，无密码就空着") {
		t.Error("INFO_NOTES 里动态上游密码 hint 应拼成两分支静态文案")
	}
	// showInfoNote 按模式取 bodyManager，infoWire 只绑一次。
	if !strings.Contains(js, "function showInfoNote(id)") || !strings.Contains(js, "n.bodyManager") {
		t.Error("app.js 应有 showInfoNote 且按管理模式取 bodyManager")
	}
	if strings.Count(js, "infoWire();") != 1 {
		t.Errorf("infoWire() 调用应恰好 1 次，实际 %d 次", strings.Count(js, "infoWire();"))
	}
	if !strings.Contains(js, `data-goto-tut`) || !strings.Contains(js, `showTutorialTab(t.dataset.gotoTut)`) {
		t.Error("“!”弹窗底应有“去教程页看完整版”，点后跳教程页对应选项卡")
	}
}

// TestInfoButtonLayout1478 “!”布局：hint 全部收进隐藏态，按钮数与 INFO_NOTES
// 对得上；ⓘ 已全部换成“!”；.info-btn 与 .ib-help-btn 同款。
func TestInfoButtonLayout1478(t *testing.T) {
	html := readFile1478(t, filepath.Join("web", "index.html"))
	js := readFile1478(t, filepath.Join("web", "app.js"))
	css := readFile1478(t, filepath.Join("web", "style.css"))
	if strings.Contains(html, "ⓘ") || strings.Contains(js, "ⓘ") {
		t.Error("app.js/index.html 里不应再有 ⓘ（应全换成“!”）")
	}
	if strings.Contains(html, `<span class="hint">`) || strings.Contains(js, `<span class="hint">`) {
		t.Error("不应再有可见态的 <span class=\"hint\">（应全是 hidden）")
	}
	nBtn := strings.Count(html, `class="info-btn"`) + strings.Count(js, `class="info-btn"`)
	// DNS 18 个“怎么获取？”按钮也换成了 info-btn（data-dns-tutorial），另计。
	nDNS := strings.Count(html, `data-dns-tutorial="`)
	if nBtn != 210+nDNS {
		t.Errorf("info-btn 应为 210（“!”：204 条说明＋h194、h201、h203 各共用重复 1 个＋h204 共用重复 3 个）＋%d（DNS）＝%d 个，实际 %d 个", nDNS, 210+nDNS, nBtn)
	}
	nHidden := strings.Count(html, `<span class="hint" hidden>`) + strings.Count(js, `<span class="hint" hidden>`)
	if nHidden != 189 {
		t.Errorf("hidden hint span 应为 189 个（字段级），实际 %d 个", nHidden)
	}
	if !strings.Contains(css, ".ib-help-btn,.info-btn{display:inline-flex;") {
		t.Error("style.css 里 .info-btn 应与 .ib-help-btn 同款（18px 圆形按钮）")
	}
	// 每个 data-info 都有 INFO_NOTES 条目（h201 在编辑弹窗复用，h203 在添加表单与编辑弹窗复用，h204 在入站卡片两行与编辑弹窗两行共用，distinct 共 204 个）。
	re := regexp.MustCompile(`data-info="h(\d+)"`)
	ids := map[int]bool{}
	for _, src := range []string{html, js} {
		for _, m := range re.FindAllStringSubmatch(src, -1) {
			n, _ := strconv.Atoi(m[1])
			ids[n] = true
		}
	}
	if len(ids) != 204 {
		t.Errorf("data-info 应覆盖 h1–h204 共 204 个，实际 %d 个", len(ids))
	}
	for i := 1; i <= 204; i++ {
		if !ids[i] {
			t.Errorf("缺 data-info=\"h%d\" 的“!”按钮", i)
		}
		if !strings.Contains(js, `"h`+strconv.Itoa(i)+`": {`) {
			t.Errorf("INFO_NOTES 缺 h%d", i)
		}
	}
	// 动态状态提示不收进“!”：6 类 id/属性仍在原地、仍是常驻元素。
	for _, want := range []string{
		`id="nodes-ib-cert-hint"`, `id="node-cert-provider-hint"`,
		`id="https-token-hint"`, `id="assign-level-hint"`,
		`data-uf-plan-hint`, `id="ib-link-shared-hint"`, `id="gateway-auto-check"`,
	} {
		if !strings.Contains(html, want) && !strings.Contains(js, want) {
			t.Errorf("动态状态提示 %s 不应被收进“!”（应保持原样）", want)
		}
	}
}

// TestGatewayModal1478 网关弹窗：页面上不再有代码盒子，点部署方式按钮后
// 代码进 openModal 宽弹窗；最近检查状态行留在页面上；三处官方链接在场。
func TestGatewayModal1478(t *testing.T) {
	html := readFile1478(t, filepath.Join("web", "index.html"))
	js := readFile1478(t, filepath.Join("web", "app.js"))
	if strings.Contains(html, "gateway-code-box") || strings.Contains(js, "gateway-code-box") {
		t.Error("index.html/app.js 里不应再有 #gateway-code-box（代码盒子已删，改走弹窗）")
	}
	if strings.Contains(html, "gateway-code-note") || strings.Contains(js, "gateway-code-note") {
		t.Error("不应再有 #gateway-code-note（提示条已进弹窗）")
	}
	if !strings.Contains(html, `id="gateway-auto-check"`) {
		t.Error("最近检查状态行 #gateway-auto-check 应留在页面上")
	}
	if !strings.Contains(js, "openModal('<h2>' + esc(title) + '</h2>'") || !strings.Contains(js, "GATEWAY_STEPS_HTML, true") {
		t.Error("loadGatewayCode 应把代码放进 openModal 宽弹窗（标题＋步骤＋复制/检测/下载）")
	}
	if !strings.Contains(js, `onIn(m, '#gateway-copy'`) || !strings.Contains(js, `onIn(m, '#gateway-check'`) {
		t.Error("复制/检测按钮应在 openModal 后现场绑（弹窗内元素，初始化时不存在）")
	}
	for _, want := range []string{
		"https://dash.cloudflare.com/workers",
		"https://developers.cloudflare.com/workers/wrangler/install-and-update/",
		"https://docs.github.com/en/pages",
	} {
		if !strings.Contains(html, want) && !strings.Contains(js, want) {
			t.Errorf("网关区缺官方链接 %s", want)
		}
	}
}

// TestTutorialTabs1478 教程页 14 个子选项卡：TUT_TABS 与面板一一对应，
// 管理模式下新增三项也可见；每面板都有新手必看／进阶两级。
func TestTutorialTabs1478(t *testing.T) {
	html := readFile1478(t, filepath.Join("web", "index.html"))
	js := readFile1478(t, filepath.Join("web", "app.js"))
	for _, tab := range tutTabs1478 {
		if !strings.Contains(html, `id="tut-tab-`+tab+`"`) {
			t.Errorf("教程页缺按钮 tut-tab-%s", tab)
		}
		if !strings.Contains(html, `id="tut-panel-`+tab+`"`) {
			t.Errorf("教程页缺面板 tut-panel-%s", tab)
		}
	}
	if n := strings.Count(html, `data-tut-tab="`); n != 14 {
		t.Errorf("教程子选项卡按钮应为 14 个，实际 %d 个", n)
	}
	if !strings.Contains(js, "const TUT_TABS = ['start', 'deploy', 'landing', 'nodes', 'subscription', 'brand', 'upstream', 'relay', 'traffic', 'backup', 'troubleshoot', 'client', 'monitor', 'gateway'];") {
		t.Error("TUT_TABS 应为 14 项（新增 client/monitor/gateway 在 troubleshoot 之后）")
	}
	if !strings.Contains(js, "const TUT_MANAGER_TABS = ['start', 'nodes', 'subscription', 'brand', 'upstream', 'relay', 'traffic', 'backup', 'troubleshoot', 'client', 'monitor', 'gateway'];") {
		t.Error("TUT_MANAGER_TABS 应含新增三项（管理面板模式下也显示）")
	}
	if n := strings.Count(html, "<h3>新手必看</h3>"); n != 14 {
		t.Errorf("每子选项卡都应有“新手必看”，实际 %d 处", n)
	}
	if n := strings.Count(html, "<h3>进阶</h3>"); n != 14 {
		t.Errorf("每子选项卡都应有“进阶”，实际 %d 处", n)
	}
}

// TestTutorialDocSync1478 TUTORIAL.md 与教程页同源：14 章、顺序与 TUT_TABS
// 一致；关键句两处都在场；文档示例不用真实域名/IP（V1/V2）。
func TestTutorialDocSync1478(t *testing.T) {
	doc := readFile1478(t, filepath.Join("..", "TUTORIAL.md"))
	html := readFile1478(t, filepath.Join("web", "index.html"))
	wantChapters := []string{
		"## 1 快速上手（start）", "## 2 部署安装（deploy）", "## 3 落地管理（landing）",
		"## 4 节点与入站（nodes）", "## 5 订阅与分组（subscription）", "## 6 打包工具（brand）",
		"## 7 上游代理（upstream）", "## 8 中转配置（relay）", "## 9 流量与限流（traffic）",
		"## 10 备份恢复（backup）", "## 11 排查（troubleshoot）", "## 12 客户端使用（client）",
		"## 13 监控告警（monitor）", "## 14 订阅网关（gateway）",
	}
	prev := -1
	for _, ch := range wantChapters {
		idx := strings.Index(doc, ch)
		if idx < 0 {
			t.Errorf("TUTORIAL.md 缺章节 %q", ch)
			continue
		}
		if idx <= prev {
			t.Errorf("TUTORIAL.md 章节顺序不对：%q 应在上一章之后", ch)
		}
		prev = idx
	}
	if n := strings.Count(doc, "\n### 新手必看"); n != 14 {
		t.Errorf("TUTORIAL.md 每章都应有“新手必看”，实际 %d 处", n)
	}
	if n := strings.Count(doc, "\n### 进阶"); n != 14 {
		t.Errorf("TUTORIAL.md 每章都应有“进阶”，实际 %d 处", n)
	}
	for _, bad := range []string{"update.jiankong.cf", "zhexuexi-update", "129.146.27.163", "154.37.217.135", "23.129.180.189", "166.0.17.193", "154.40.32.128"} {
		if strings.Contains(doc, bad) {
			t.Errorf("TUTORIAL.md 不应出现真实域名/IP %q（示例一律用 example.com/TEST-NET）", bad)
		}
	}
	if strings.Contains(doc, "9929") {
		t.Error("TUTORIAL.md 不应用自家节点名“9929”举例（V2：用通用示例名）")
	}
	// 防漂移抽查：INFO_NOTES 卡片级关键句在对应 tut 面板里也在场。
	drift := []struct{ panel, phrase string }{
		{"tut-panel-traffic", "中转倍率"},
		{"tut-panel-backup", "最近 7 份"},
		{"tut-panel-monitor", "每 5 分钟采样一次"},
		{"tut-panel-gateway", "检测网关"},
	}
	for _, d := range drift {
		start := strings.Index(html, `id="`+d.panel+`"`)
		if start < 0 {
			t.Errorf("缺教程面板 %s", d.panel)
			continue
		}
		end := strings.Index(html[start:], `id="tut-panel-`)
		seg := html[start:]
		if end > 0 {
			seg = html[start : start+end]
		}
		if !strings.Contains(seg, d.phrase) {
			t.Errorf("教程面板 %s 里缺关键句 %q（INFO_NOTES 与知识库应同源）", d.panel, d.phrase)
		}
	}
}

// TestDNSLinks1478 DNS_TUTORIALS 相关链接补到 17/18；Hetzner 控制台入口
// 以官方文档为准用 console.hetzner.com（旧 console.hetzner.cloud 废弃）。
func TestDNSLinks1478(t *testing.T) {
	js := readFile1478(t, filepath.Join("web", "app.js"))
	if strings.Contains(js, "console.hetzner.cloud") {
		t.Error("app.js 里不应再有 console.hetzner.cloud（Hetzner 控制台已迁到 console.hetzner.com）")
	}
	if !strings.Contains(js, "https://console.hetzner.com") {
		t.Error("Hetzner 控制台入口应为 https://console.hetzner.com")
	}
	start := strings.Index(js, "const DNS_TUTORIALS = {")
	if start < 0 {
		t.Fatal("找不到 DNS_TUTORIALS")
	}
	seg := js[start:]
	if n := strings.Count(seg, "相关链接："); n != 17 {
		t.Errorf("DNS_TUTORIALS“相关链接”应为 17 处（manual 手动模式除外），实际 %d 处", n)
	}
	for _, want := range []string{
		"https://www.alibabacloud.com/help/en/ram/user-guide/create-an-accesskey-pair",
		"https://docs.dnspod.com/",
		"https://docs.aws.amazon.com/IAM/latest/UserGuide/access-key-self-managed.html",
		"https://docs.digitalocean.com/reference/api/create-personal-access-token/",
		"https://docs.vultr.com/",
		"https://docs.gandi.net/en/managing_an_organization/organizations/personal_access_token.html",
		"https://www.namesilo.com/blog/en/api/how-to-set-up-the-namesilo-reseller-api-in-2026",
	} {
		if !strings.Contains(seg, want) {
			t.Errorf("DNS_TUTORIALS 缺相关链接 %s", want)
		}
	}
	if !strings.Contains(seg, `target="_blank" rel="noopener"`) {
		t.Error("DNS 相关链接应新标签页打开（target=\"_blank\" rel=\"noopener\"）")
	}
}

// TestAuditFixes1478 审计修复抽查：O1/O2/C1/O5/O6/O8/O11 在代码与文档里落地。
func TestAuditFixes1478(t *testing.T) {
	doc := readFile1478(t, filepath.Join("..", "TUTORIAL.md"))
	// O1：Clash 八协议（版本注记齐全）。
	if !strings.Contains(doc, "Clash 格式与 sing-box 格式均含 VLESS／Trojan／VMess／Shadowsocks／Hysteria2／TUIC／AnyTLS／SOCKS5 八种协议") {
		t.Error("TUTORIAL.md 应写清 Clash 与 sing-box 均含八种协议（O1）")
	}
	// O2：独立合并订阅三标识。
	for _, want := range []string{"ims-", "mrg_", "/m/<令牌>", "旧合并订阅体系已随面板 1.4.40 退场"} {
		if !strings.Contains(doc, want) {
			t.Errorf("TUTORIAL.md 缺独立合并订阅说法 %q（O2）", want)
		}
	}
	// C1：更新服务器用户名全站统一成 panel-backup（教程/CHANGELOG/Go 注释/app.js 文案）。
	changelog := readFile1478(t, filepath.Join("..", "CHANGELOG.md"))
	js := readFile1478(t, filepath.Join("web", "app.js"))
	_ = js
	if strings.Contains(changelog, "更新服务器 backup 用户") || strings.Contains(changelog, "backup 用户名") {
		t.Error("CHANGELOG 里更新服务器用户名应统一成 panel-backup（C1）")
	}
	if !strings.Contains(doc, "panel-backup") {
		t.Error("TUTORIAL.md 应写 panel-backup（C1）")
	}
	// O8：1.4.76 历史一节的“升完真机验”行后有 1.4.77 改段的注。
	if !strings.Contains(changelog, "1.4.77 起默认段改为 21000-30000，以 1.4.77 为准") {
		t.Error("CHANGELOG 1.4.76 一节应加注默认段已改为 21000-30000（O8）")
	}
	// O11：README landing-node 定性。
	readme := readFile1478(t, filepath.Join("..", "README.md"))
	if !strings.Contains(readme, "早期停更的老一代路线") || strings.Contains(readme, "新装落地一律用 landing-node") {
		t.Error("README 应定性 landing-node 为老一代路线、新落地走后端节点（O11）")
	}
	// O5/O6：位置指引不再写“设置页订阅选项卡”。
	if strings.Contains(doc, "设置页订阅选项卡") || strings.Contains(doc, "设置页‘域名与反代’选项卡里的") {
		t.Error("TUTORIAL.md 不应再写旧位置“设置页订阅选项卡”（O5/O6）")
	}
}
