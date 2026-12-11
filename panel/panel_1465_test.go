package main

// ---------- v1.4.65：管理面板也要说明为什么没有倍率功能 ----------
//
// 起因（用户 2026-12-01 15:56–15:59 两张截图拍板）：中转倍率是每台中转面
// 板自己的设置（存各面板 config.json，记账时在那台面板 ingest 里乘），管
// 理面板本机没有中转、只汇总各面板已算好的流量，所以管理模式下中转倍率那
// 一节是隐藏的（2026-12-01 10:31 定的设计）；但解释只写在完整面板中转倍
// 率那一节的 hint 里（“管理面板本机没有中转，中转倍率这一节不显示，中转倍
// 率由各中转面板自己设”），管理面板的用户根本看不到，管理面板的限流端口
// 与倍率卡片里只字未提为什么没有倍率可设。
//
// 修法（只加一句说明，不改口径、不改后端行为）：
// ①管理模式下，设置页 → 系统选项卡 → 限流端口与倍率卡片里，中转倍率那一
// 节隐藏的位置改成一句说明（card-relay-multiplier-note，只显示文字，不给
// 输入框、不给保存按钮——管理面板本来就没有倍率可设，不造假输入框）；
// ②完整面板那一节的 hint 原文不动（它说的是对的，只是放错了地方）；
// ③公式句主语（本版已修，不再是“下版建议”）：管理模式下卡片开头的
// 公式句“本台中转机的流量倍率与单落地的倍率相乘……”——公式本身是对
// 的（最终计入的用量＝实际流量 × 落地倍率 × 中转倍率），但主语“本台中
// 转机”在管理面板上不准确（本机不是中转机，倍率是流量经过的那台中转
// 面板的），与新加的说明并排看会打架。修法是两段文案按模式显隐（与倍
// 率说明块同一做法）：管理模式下显示“各中转面板的流量倍率……”，完整
// 面板上“本台中转机”保持原样；只换主语，公式与数字不动。
//
// VERSION 与全部写死版本断言升到 1.4.65。

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1465 版本号与 VERSION 文件都是 1.4.70。
func TestVersion1465(t *testing.T) {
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

// TestChangelog1465 CHANGELOG 有 v1.4.65 一节，写明管理面板补倍率说明与
// 独立合并订阅表 ID 列修法。
func TestChangelog1465(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.65") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.65 一节")
	}
	// 只查 v1.4.65 这一节（之后是 v1.4.64），免得旧节里的词蒙混过关。
	sec := s[strings.Index(s, "### v1.4.65"):]
	if i := strings.Index(sec[10:], "### v1.4.64"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"中转倍率", "管理面板", "没有倍率可设", "各中转面板自己设", "本台中转机", "各中转面板的流量倍率", "ims-79b727ef66ab", "独立合并订阅"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.65 一节应提到：%s", want)
		}
	}
}

// TestRelayMultiplierNote1465 管理模式下的倍率说明块：
// 限流端口与倍率卡片里，中转倍率输入框那一节后面有一句说明
// （card-relay-multiplier-note，默认 hidden，管理模式下才显示）；说明块
// 里只有文字，没有输入框、没有保存按钮；说明文案是定稿那句；完整面板那
// 一节的 hint 原文不动；倍率输入框与保存按钮本身还在（完整面板要用）。
func TestRelayMultiplierNote1465(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	h := string(ih)
	// 说明块在限流卡片里，排在倍率输入框那一节后面。
	card := strings.Index(h, `id="card-rate-limit-ports"`)
	mult := strings.Index(h, `id="card-relay-multiplier"`)
	note := strings.Index(h, `id="card-relay-multiplier-note"`)
	if card < 0 || mult < 0 || note < 0 {
		t.Fatal("index.html 里应有限流卡片、倍率输入框那一节与倍率说明块")
	}
	if !(card < mult && mult < note) {
		t.Fatal("倍率说明块应在限流卡片里、排在倍率输入框那一节后面")
	}
	if !strings.Contains(h, `<div id="card-relay-multiplier-note" class="hidden">`) {
		t.Fatal("倍率说明块默认应是 hidden（完整面板下不显示，管理模式下由 JS 打开）")
	}
	// 说明块的内容：从说明块开头到它自己的 </div>，只有标题＋一段文字，
	// 没有输入框、没有保存按钮。
	rest := h[note:]
	end := strings.Index(rest, "</div>")
	if end < 0 {
		t.Fatal("倍率说明块应有闭合 </div>")
	}
	noteHTML := rest[:end]
	if !strings.Contains(noteHTML, "中转倍率由各中转面板自己设：流量经过哪台中转机，就按那台的倍率算；管理面板本机没有中转，这里没有倍率可设。") {
		t.Fatal("倍率说明块里应是定稿那句说明")
	}
	if strings.Contains(noteHTML, "<input") || strings.Contains(noteHTML, "<button") {
		t.Fatal("倍率说明块里不应有输入框或保存按钮（管理面板本来就没有倍率可设，不造假输入框）")
	}
	// 完整面板那一节的 hint 原文不动。
	if !strings.Contains(h, "空着 = 1（不加倍）。只设一处就只算那一处；改完才按新倍率算，之前已记的用量不追溯。管理面板本机没有中转，中转倍率这一节不显示，中转倍率由各中转面板自己设。") {
		t.Fatal("完整面板中转倍率那一节的 hint 原文不应动")
	}
	// 倍率输入框与保存按钮本身还在（完整面板要用）。
	for _, want := range []string{`id="relay-multiplier"`, `id="relay-multiplier-save"`} {
		if !strings.Contains(h, want) {
			t.Fatalf("index.html 里倍率输入框与保存按钮不应动：%s", want)
		}
	}
}

// TestRelayMultiplierNoteToggle1465 管理模式切换：loadSettingsPage 里
// 三张本机专属卡（任意门／延迟探测／中转倍率）仍按卡片隐藏；倍率说明块反
// 向切换——管理模式下显示、完整模式下隐藏。
func TestRelayMultiplierNoteToggle1465(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	if !strings.Contains(js, "['card-door', 'card-latency', 'card-relay-multiplier'].forEach") {
		t.Fatal("app.js 里三张本机专属卡的隐藏切换不应动")
	}
	if !strings.Contains(js, "document.getElementById('card-relay-multiplier-note')") {
		t.Fatal("app.js 里 loadSettingsPage 应取到倍率说明块")
	}
	if !strings.Contains(js, "rmn.classList.toggle('hidden', !modeOn)") {
		t.Fatal("app.js 里倍率说明块应反向切换（管理模式显示、完整模式隐藏）")
	}
}

// TestRateLimitFormulaSubject1465 卡片开头公式句的主语按模式区分：
// 完整段（rate-limit-formula-full）默认可见，主语“本台中转机”保持原样；
// 管理段（rate-limit-formula-manager）默认 hidden，主语改成“各中转面板
// 的流量倍率”；两段除主语外逐字相同（只换主语，公式与数字不动）；两段都
// 在限流卡片里，排在倍率输入框那一节前面。
func TestRateLimitFormulaSubject1465(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	h := string(ih)
	card := strings.Index(h, `id="card-rate-limit-ports"`)
	full := strings.Index(h, `id="rate-limit-formula-full"`)
	mgr := strings.Index(h, `id="rate-limit-formula-manager"`)
	mult := strings.Index(h, `id="card-relay-multiplier"`)
	if card < 0 || full < 0 || mgr < 0 || mult < 0 {
		t.Fatal("index.html 里限流卡片应有公式句完整段、管理段与倍率输入框那一节")
	}
	if !(card < full && full < mgr && mgr < mult) {
		t.Fatal("公式句两段应在限流卡片里、排在倍率输入框那一节前面（完整段在前、管理段在后）")
	}
	// v1.4.78：两段默认都 hidden（文案收进“!”h182，点开才看）；管理段仍是 hidden。
	if !strings.Contains(h, `<p class="muted" id="rate-limit-formula-full" hidden>`) {
		t.Fatal("公式句完整段默认应是 hidden（1.4.78 起收进“!”）")
	}
	if !strings.Contains(h, `<p class="muted hidden" id="rate-limit-formula-manager" hidden>`) {
		t.Fatal("公式句管理段默认应是 hidden（完整面板下不显示，管理模式下由 JS 打开）")
	}
	// 两段文本：只差主语。取各自 <p>…</p> 的内文比对。
	para := func(start int) string {
		gt := strings.Index(h[start:], ">")
		if gt < 0 {
			return ""
		}
		rest := h[start+gt+1:]
		end := strings.Index(rest, "</p>")
		if end < 0 {
			return ""
		}
		return rest[:end]
	}
	fullText := para(full)
	mgrText := para(mgr)
	if !strings.Contains(fullText, "本台中转机的流量倍率与单落地的倍率相乘：实际流量 × 落地倍率 × 中转倍率计入订阅用量") {
		t.Fatalf("公式句完整段应保留“本台中转机”原句，实际 %q", fullText)
	}
	if !strings.Contains(mgrText, "各中转面板的流量倍率与单落地的倍率相乘：实际流量 × 落地倍率 × 中转倍率计入订阅用量") {
		t.Fatalf("公式句管理段主语应是“各中转面板的流量倍率”，实际 %q", mgrText)
	}
	if strings.Contains(mgrText, "本台中转机") {
		t.Fatalf("公式句管理段里不应再出现“本台中转机”，实际 %q", mgrText)
	}
	if strings.ReplaceAll(fullText, "本台中转机的流量倍率", "各中转面板的流量倍率") != mgrText {
		t.Fatal("公式句两段除主语外应逐字相同（只换主语，公式与数字不动）")
	}
}

// TestRateLimitFormulaToggle1465 v1.4.78：公式句两段不再按模式显隐——
// 两段常驻 hidden，文案收进“!”（INFO_NOTES h182），showInfoNote 按模式取
// body（完整面板）或 bodyManager（管理面板）；loadSettingsPage 里不应再有
// 这两段的 toggle（旧 toggle 删干净）。
func TestRateLimitFormulaToggle1465(t *testing.T) {
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	if strings.Contains(js, "rate-limit-formula-") {
		t.Fatal("app.js 里不应再有公式句两段的 JS 引用（1.4.78 起常驻 hidden，改走 h182）")
	}
	if !strings.Contains(js, `"h182": {"title": "限流端口与倍率"`) {
		t.Fatal("INFO_NOTES 里应有 h182（限流端口与倍率）")
	}
	if !strings.Contains(js, "本台中转机的流量倍率与单落地的倍率相乘") {
		t.Fatal("h182 body（完整面板）应保留“本台中转机”原句")
	}
	if !strings.Contains(js, "各中转面板的流量倍率与单落地的倍率相乘") {
		t.Fatal("h182 bodyManager（管理面板）主语应是“各中转面板的流量倍率”")
	}
	if !strings.Contains(js, "(mgr && n.bodyManager) ? n.bodyManager : (n.body || '')") {
		t.Fatal("showInfoNote 应按管理模式取 bodyManager，否则取 body")
	}
}

// TestIndMergedIdNoWrap1465 独立合并订阅表 ID 列不断开（1.4.64 逐页验残
// 留，升级前就已存在）：根因是 .mono 的 word-break:break-all 把
// ims-79b727ef66ab 从中间断成两行。ID 列（第 2 列）锁 nowrap；只加 nowrap
// 表会从 944.6px 撑到 1077.7px（容器 904px），实测三步才落进卡片：本表
// 横向 cell padding 12px→8px 后 1005.7px（仍差 102px）、流量列（第 7 列）
// 放开换行省 88px、padding 收到 6px（只收本表，纵向 11px 不动）省 36px，
// 表 917.8→904px 正好落进容器（余量只剩 2px，见 165-changes.md）。
func TestIndMergedIdNoWrap1465(t *testing.T) {
	css, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	c := string(css)
	if !strings.Contains(c, ".indmerged-table-wrap td:nth-child(1),.indmerged-table-wrap td:nth-child(2),.indmerged-table-wrap td:nth-child(3),.indmerged-table-wrap td:nth-child(5),.indmerged-table-wrap td:nth-child(6),.indmerged-table-wrap td:nth-child(8),.indmerged-table-wrap td:nth-child(9){white-space:nowrap}") {
		t.Fatal("style.css 里独立合并订阅表 ID 列（第 2 列）应锁 nowrap，流量列（第 7 列）应放开换行")
	}
	if !strings.Contains(c, ".indmerged-table-wrap th,.indmerged-table-wrap td{padding:11px 6px}") {
		t.Fatal("style.css 里独立合并订阅表横向 cell padding 应收到 6px（只收本表，纵向 11px 不动）")
	}
	for _, want := range []string{
		".indmerged-table-wrap table{min-width:900px}",
		".indmerged-table-wrap th{white-space:nowrap}",
	} {
		if !strings.Contains(c, want) {
			t.Fatalf("style.css 里独立合并订阅表原有规则不应动：%s", want)
		}
	}
}

// TestTutorialVersion1465 仓库教程的版本现状句是 1.4.70。
func TestTutorialVersion1465(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.70")
	}
}
