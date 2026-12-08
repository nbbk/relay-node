package main

// 面板 1.4.84：管理面板新增“流量”看板页，并做成管理面板的默认打开页。
//
//   - 管理面板新增“流量”页（trafficdash），加入 MANAGER_PAGES 首位；
//     管理面板默认打开页面改成流量页（默认页回退逻辑 managerOnly 时
//     'trafficdash'）；完整面板不动，仍默认总览（它的流量页按老落地计，
//     0 个落地会是空页）。
//   - 流量页顶部一条状态条：节点在线数、远程面板状态、有新版本时提示更新。
//   - 范围开关 今日／近7天／本期／累计 管整页；顶部四张上下行汇总卡；
//     7 天双线趋势图（点排行行切到该行趋势，可“回到全部流量”）；
//     按用户／按节点／按入站三张排行，默认按所选时段用量从多到少，
//     均带分页（wirePager/pagerHtml/paginate，每页 10/20/50/100 默认 10，
//     与树/成员共用同一个 localStorage 键）；按节点排行直连与中转分列，
//     9929 没有中转路由、中转列显示“—”。
//   - 每日历史存储（唯一的存储改动，采集逻辑不动）：每天零点把昨天推进
//     近 30 天日桶；历史自上线日起攒，头 7 天视图不全，页面须写明。
//   - 容易误解的说明一律放“!”弹窗（INFO_NOTES h189–h195），卡片文案本身
//     保持短、保持原样；“本期”不改名，弹窗里说明它是各订阅当前重置周期内
//     的用量（不是统一自然月）。
//
// 口径（与订阅表／节点页一致，不另起口径）：今日取 Day 桶；本期按订阅周期；
// 累计＝整个历史总量，周期翻转不清它；7 天＝今日＋近 6 天已完结日子，缺
// 历史时 history_days < 7；节点／入站的本期取本期分桶之和（各用户在本期
// 里走这条节点／入站的用量之和，自本版上线起攒）；今日／近 7 天／累计
// 三档节点／入站数字是原始字节，不乘倍率，本期档是乘过倍率的折算用量，
// 与用户表同口径。

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestVersion1484(t *testing.T) {
	// 版本四件套由 panel_1477_test.go 覆盖；这里只钉本版新增的
	// CHANGELOG 一节（置顶，在 v1.4.83 之上，提到流量／看板）。
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.84") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.84 一节")
	}
	if strings.Index(s, "### v1.4.84") > strings.Index(s, "### v1.4.83") {
		t.Fatal("CHANGELOG.md 里 v1.4.84 一节应在 v1.4.83 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.84"):]
	for _, want := range []string{"流量", "看板"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.84 一节应提到：%s", want)
		}
	}
	// 前端接线：MANAGER_PAGES 首位 trafficdash、默认页回退 trafficdash、
	// loadTrafficDash、SVG 趋势图、排行按用量降序、三张表分页。
	aj, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`const MANAGER_PAGES = ['trafficdash', 'central', 'subscription', 'nodes', 'subconvert', 'tutorial', 'settings']`,
		`(managerOnly ? 'trafficdash' : 'overview')`,
		`if (managerOnly && !MANAGER_PAGES.includes(page)) page = 'trafficdash'`,
		`else if (page === 'trafficdash') return loadTrafficDash();`,
		`function loadTrafficDash()`,
		`function renderTrafficDash()`,
		`function dashChartSVG(`,
		`function dashSortRows(`,
		`dashRangeVal(b, range, kind) - dashRangeVal(a, range, kind)`,
		`pagerHtml(uPage.total, uPage.cur, uPage.totalPages, 'dashuser', { size: subTreeStoredPageSize() })`,
		`pagerHtml(nPage.total, nPage.cur, nPage.totalPages, 'dashnode', { size: subTreeStoredPageSize() })`,
		`pagerHtml(bPage.total, bPage.cur, bPage.totalPages, 'dashinbound', { size: subTreeStoredPageSize() })`,
		`wirePager(wrap, 'dashuser'`,
		`wirePager(wrap, 'dashnode'`,
		`wirePager(wrap, 'dashinbound'`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 的流量看板应有：%s", want)
		}
	}
	for i := 189; i <= 195; i++ {
		if !strings.Contains(js, `"h`+strconv.Itoa(i)+`": {`) {
			t.Fatalf("INFO_NOTES 缺 h%d（流量看板说明）", i)
		}
	}
	// index.html 里有看板页骨架；style.css 里有看板选中态与窄屏隐藏占比列。
	html, err := os.ReadFile(filepath.Join("web", "index.html"))
	if err != nil {
		t.Fatalf("读 web/index.html 失败：%v", err)
	}
	if !strings.Contains(string(html), `id="page-trafficdash"`) {
		t.Fatal("index.html 里没有 page-trafficdash")
	}
	// 教程同步（2026-12-07 长期规矩：新功能要同步更新两处教程）：面板内
	// 教程页“流量与限流”子选项卡里有流量看板一节（怎么看、范围开关、
	// 本期口径、默认页、状态条）。
	for _, want := range []string{
		"流量看板页（管理面板，1.4.84 起）",
		"打开管理面板默认就是流量页",
		"范围开关 今日／近7天／本期／累计 管整页",
		"本期是每个订阅用户当前重置周期内的用量，不是统一的自然月",
		"7 天趋势图始终画近 7 天，不随范围开关变",
	} {
		if !strings.Contains(string(html), want) {
			t.Fatalf("面板内教程页（tut-panel-traffic）应讲流量看板：%s", want)
		}
	}
	// 仓库 TUTORIAL.md 第 9 章同样有一节（与面板内教程页同文）。
	tut, err := os.ReadFile(filepath.Join("..", "TUTORIAL.md"))
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	sec9 := string(tut)
	if i := strings.Index(sec9, "## 9 流量与限流"); i >= 0 {
		sec9 = sec9[i:]
		if j := strings.Index(sec9, "## 10 "); j >= 0 {
			sec9 = sec9[:j]
		}
	}
	for _, want := range []string{
		"流量看板页（管理面板，1.4.84 起）",
		"打开管理面板默认就是流量页",
		"范围开关 今日／近7天／本期／累计 管整页",
		"本期是每个订阅用户当前重置周期内的用量，不是统一的自然月",
	} {
		if !strings.Contains(sec9, want) {
			t.Fatalf("仓库 TUTORIAL.md 第 9 章应讲流量看板：%s", want)
		}
	}
	css, err := os.ReadFile(filepath.Join("web", "style.css"))
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	for _, want := range []string{".dash-card.sel", "@media (max-width:860px){ .dash-share{display:none} }"} {
		if !strings.Contains(string(css), want) {
			t.Fatalf("style.css 里应有流量看板样式：%s", want)
		}
	}
}

// TestTrafficDashboard1484 看板 API 的数据口径：今日取 Day 桶、本期按
// 订阅周期、累计不清零、7 天缺历史时 history_days < 7、节点／入站本期
// 取本期分桶（直连维／中转维之和）、排行用的原始值齐全。
func TestTrafficDashboard1484(t *testing.T) {
	home := t.TempDir()
	s := newTestServer1349(t, home)
	// 版本缓存：不拉网，当前版即最新（panel_1453 同款 pattern）。
	latestVersionCache.set(Version)
	t.Cleanup(func() { latestVersionCache.set("") })

	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")

	// 一个订阅用户 000：今日 100MB、本期 500MB、累计 2GB；昨天已完结 80MB。
	s.cfg.Plans = []Plan{{ID: "p1", Name: "220元每年"}}
	s.cfg.SubUsers = []SubUser{{ID: "su-test000", Name: "000", PlanID: "p1"}}
	key := userSubKey("subuser", "su-test000")
	s.userTraffic.mu.Lock()
	s.userTraffic.data[key] = &userTrafficRec{
		DayKey: today, DayUp: 30 << 20, DayDown: 70 << 20,
		UpPeriod: 200 << 20, DownPeriod: 300 << 20,
		UpTotal: 800 << 20, DownTotal: 1200 << 20,
	}
	s.userTraffic.mu.Unlock()
	s.trafficDaily.mu.Lock()
	s.trafficDaily.data.Started = yesterday
	s.trafficDaily.data.Users[key] = &dailySeries{Days: []dailyBucket{{Date: yesterday, Up: 20 << 20, Down: 60 << 20}}}
	// 一个节点美国01：reality-443 入站，今日入站桶 50MB，累计 1GB；
	// 中转 relay 序列（落地地址与节点地址同主机）今日 20MB、累计 300MB。
	s.trafficDaily.data.Inbounds[inboundDailyKey(1, "reality-443")] = &dailySeries{DayKey: today, DayUp: 10 << 20, DayDown: 40 << 20}
	s.trafficDaily.data.Relay["23.129.180.189:443"] = &dailySeries{DayKey: today, DayUp: 5 << 20, DayDown: 15 << 20, TotalUp: 100 << 20, TotalDown: 200 << 20}
	// 本期分桶（自本版上线起攒）：000 走 reality-443 本期 120MB/180MB，
	// 走中转落地 23.129.180.189:443 本期 40MB/60MB。
	s.trafficDaily.data.Period[periodKey(key, inboundDailyKey(1, "reality-443"))] = &periodBucket{PeriodID: 0, Up: 120 << 20, Down: 180 << 20}
	s.trafficDaily.data.Period[periodKey(key, "relay:23.129.180.189:443")] = &periodBucket{PeriodID: 0, Up: 40 << 20, Down: 60 << 20}
	s.trafficDaily.mu.Unlock()
	s.nodes.mu.Lock()
	s.nodes.data.Nodes = []*BackendNode{{
		ID: 1, Name: "美国01", Address: "23.129.180.189", LastSeen: time.Now().Unix(), LastTrafficAt: time.Now().Unix(),
		Inbounds:    []NodeInbound{{InboundTag: "reality-443", Protocol: "vless", Transport: "reality"}},
		InboundTraffic: map[string][2]int64{"reality-443": {400 << 20, 600 << 20}},
	}}
	s.nodes.mu.Unlock()
	// 中转路由摘要（v1.4.88，方向 A）：远程快照的 RelayRoutes 指到美国01，
	// 看板 has_relay 按它判断，不再按本机按人转发。
	s.centralMu.Lock()
	s.centralCache["hk2"] = &RemoteStatusSnapshot{RelayRoutes: []centralRelayRoute{{ListenAddr: "0.0.0.0:30004", RemoteAddr: "23.129.180.189", RemotePort: 443, Proto: "tcp"}}}
	s.centralMu.Unlock()

	req := httptest.NewRequest("GET", "/api/v1/traffic/dashboard", nil)
	rec := httptest.NewRecorder()
	s.handleTrafficDashboard(rec, req)
	if rec.Code != 200 {
		t.Fatalf("看板接口应回 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("看板接口应回 JSON：%v", err)
	}
	if body["ok"] != true {
		t.Fatalf("看板接口 ok 应为 true：%v", body)
	}
	// 7 天缺历史：Started=昨天，history_days=2（<7），页面须标不完整。
	if body["history_days"] != float64(2) {
		t.Errorf("history_days 应为 2（昨天上线），实际 %v", body["history_days"])
	}
	if body["history_started"] != yesterday {
		t.Errorf("history_started 应为昨天 %s，实际 %v", yesterday, body["history_started"])
	}
	// 状态条：1 台节点（在线：LastSeen 刚报）、0 远程面板、无新版本。
	st, _ := body["status"].(map[string]any)
	if st["nodes_total"] != float64(1) || st["nodes_online"] != float64(1) {
		t.Errorf("状态条节点应为在线 1/1，实际 %v", st)
	}
	if st["update_available"] != false {
		t.Errorf("状态条 update_available 应为 false（当前版即最新），实际 %v", st["update_available"])
	}
	// 四张卡：今日 100MB、近 7 天 180MB、本期 500MB、累计 2GB。
	cards, _ := body["cards"].(map[string]any)
	cardVal := func(name string) (up, down float64) {
		m, _ := cards[name].(map[string]any)
		return m["up"].(float64), m["down"].(float64)
	}
	if up, down := cardVal("today"); up != float64(30<<20) || down != float64(70<<20) {
		t.Errorf("今日卡应为上行 30MB/下行 70MB（取 Day 桶），实际 %v/%v", up, down)
	}
	if up, down := cardVal("week"); up != float64(50<<20) || down != float64(130<<20) {
		t.Errorf("近 7 天卡应为上行 50MB/下行 130MB（今日＋昨天已完结），实际 %v/%v", up, down)
	}
	if up, down := cardVal("period"); up != float64(200<<20) || down != float64(300<<20) {
		t.Errorf("本期卡应为上行 200MB/下行 300MB（按订阅周期），实际 %v/%v", up, down)
	}
	if up, down := cardVal("total"); up != float64(800<<20) || down != float64(1200<<20) {
		t.Errorf("累计卡应为上行 800MB/下行 1200MB（周期翻转不清累计），实际 %v/%v", up, down)
	}
	// 趋势图：7 个点，最后一天是今日。
	trend, _ := body["trend"].(map[string]any)
	ups, _ := trend["up"].([]any)
	downs, _ := trend["down"].([]any)
	if len(ups) != 7 || len(downs) != 7 {
		t.Fatalf("趋势图应为 7 个点，实际 %d/%d", len(ups), len(downs))
	}
	if ups[6] != float64(30<<20) || downs[6] != float64(70<<20) {
		t.Errorf("趋势图最后一天应为今日 30MB/70MB，实际 %v/%v", ups[6], downs[6])
	}
	if ups[5] != float64(20<<20) || downs[5] != float64(60<<20) {
		t.Errorf("趋势图倒数第二天应为昨天 20MB/60MB，实际 %v/%v", ups[5], downs[5])
	}
	// 按用户行：今日／本期／累计与卡片同口径。
	users, _ := body["users"].([]any)
	if len(users) != 1 {
		t.Fatalf("用户行应为 1 行，实际 %d", len(users))
	}
	u, _ := users[0].(map[string]any)
	if u["up_today"] != float64(30<<20) || u["down_today"] != float64(70<<20) {
		t.Errorf("用户行今日应取 Day 桶 30MB/70MB，实际 %v/%v", u["up_today"], u["down_today"])
	}
	if u["up_period"] != float64(200<<20) || u["down_period"] != float64(300<<20) {
		t.Errorf("用户行本期应按订阅周期 200MB/300MB，实际 %v/%v", u["up_period"], u["down_period"])
	}
	if u["up_total"] != float64(800<<20) || u["down_total"] != float64(1200<<20) {
		t.Errorf("用户行累计应为 800MB/1200MB（不清零），实际 %v/%v", u["up_total"], u["down_total"])
	}
	if u["plan"] != "220元每年" {
		t.Errorf("用户行档位应为 220元每年，实际 %v", u["plan"])
	}
	// 按节点行：直连今日 50MB、累计 1GB；中转今日 20MB、累计 300MB；
	// 直连本期 300MB（分桶之和）、中转本期 100MB（中转维分桶之和）。
	nodes, _ := body["nodes"].([]any)
	if len(nodes) != 1 {
		t.Fatalf("节点行应为 1 行，实际 %d", len(nodes))
	}
	n, _ := nodes[0].(map[string]any)
	if n["direct_today"] != float64(50<<20) || n["direct_total"] != float64(1000<<20) {
		t.Errorf("节点行直连应为今日 50MB/累计 1GB，实际 %v/%v", n["direct_today"], n["direct_total"])
	}
	if n["relay_today"] != float64(20<<20) || n["relay_total"] != float64(300<<20) {
		t.Errorf("节点行中转应为今日 20MB/累计 300MB，实际 %v/%v", n["relay_today"], n["relay_total"])
	}
	if n["direct_period"] != float64(300<<20) {
		t.Errorf("节点行直连本期应为 300MB（本期分桶之和），实际 %v", n["direct_period"])
	}
	if n["relay_period"] != float64(100<<20) {
		t.Errorf("节点行中转本期应为 100MB（中转维分桶之和），实际 %v", n["relay_period"])
	}
	if n["has_relay"] != true || n["relay_known"] != true {
		t.Errorf("节点行 has_relay/relay_known 应为 true，实际 %v/%v", n["has_relay"], n["relay_known"])
	}
	// 按入站行：今日 10MB/40MB、累计 400MB/600MB、本期 120MB/180MB（分桶）。
	inbounds, _ := body["inbounds"].([]any)
	if len(inbounds) != 1 {
		t.Fatalf("入站行应为 1 行，实际 %d", len(inbounds))
	}
	in, _ := inbounds[0].(map[string]any)
	if in["up_today"] != float64(10<<20) || in["down_today"] != float64(40<<20) {
		t.Errorf("入站行今日应为 10MB/40MB，实际 %v/%v", in["up_today"], in["down_today"])
	}
	if in["up_total"] != float64(400<<20) || in["down_total"] != float64(600<<20) {
		t.Errorf("入站行累计应为 400MB/600MB，实际 %v/%v", in["up_total"], in["down_total"])
	}
	if in["up_period"] != float64(120<<20) || in["down_period"] != float64(180<<20) {
		t.Errorf("入站行本期应为 120MB/180MB（本期分桶），实际 %v/%v", in["up_period"], in["down_period"])
	}
	if in["proto"] != "VLESS" || in["detail"] != "REALITY" {
		t.Errorf("入站行展示名应为 VLESS · REALITY，实际 %v · %v", in["proto"], in["detail"])
	}
}

// TestTrafficDashboardPeriod1484 本期分桶（v1.4.84 本期补全）：
//   - 后端上报走真实路径喂直连维分桶（addBackendDelta），看板接口的
//     入站／节点本期字段有值且等于分桶之和；
//   - 中转采样走真实路径喂中转维分桶（addRelayCounter＋addUserPeriod，
//     即 sampleUserTraffic 里的两步），节点中转本期有值；远程合进来的
//     中转维分桶（mergeUserPeriod）同样算进节点中转本期；
//   - 周期翻转清零：addAgentDelta 的 period_id 翻转与 rollUserPeriods
//     的 NextResetAt 到期都清掉该用户的分桶，翻后重攒从 0 开始。
func TestTrafficDashboardPeriod1484(t *testing.T) {
	home := t.TempDir()
	s := newTestServer1349(t, home)
	latestVersionCache.set(Version)
	t.Cleanup(func() { latestVersionCache.set("") })

	s.cfg.Plans = []Plan{{ID: "p1", Name: "220元每年"}}
	s.cfg.SubUsers = []SubUser{
		{ID: "su-test000", Name: "000", PlanID: "p1", TrafficLimitBytes: 100 << 20, TrafficLimitMode: "monthly", ResetMode: "monthly", ResetDay: 1, NextResetAt: time.Now().Add(-time.Hour).Format(time.RFC3339)},
		{ID: "su-test001", Name: "001", PlanID: "p1"},
	}
	key0 := userSubKey("subuser", "su-test000")
	key1 := userSubKey("subuser", "su-test001")
	s.nodes.mu.Lock()
	s.nodes.data.Nodes = []*BackendNode{{
		ID: 1, Name: "美国01", Address: "23.129.180.189", LastSeen: time.Now().Unix(), LastTrafficAt: time.Now().Unix(),
		Inbounds: []NodeInbound{
			{InboundTag: "reality-443", Protocol: "vless", Transport: "reality"},
			{InboundTag: "hy2-443", Protocol: "hysteria2"},
		},
		InboundTraffic: map[string][2]int64{"reality-443": {400 << 20, 600 << 20}, "hy2-443": {100 << 20, 200 << 20}},
	}}
	s.nodes.mu.Unlock()
	// 中转路由摘要（v1.4.88，方向 A）：远程快照的 RelayRoutes 指到美国01，
	// 看板 has_relay 按它判断，不再按本机按人转发。
	s.centralMu.Lock()
	s.centralCache["hk2"] = &RemoteStatusSnapshot{RelayRoutes: []centralRelayRoute{{ListenAddr: "0.0.0.0:30004", RemoteAddr: "23.129.180.189", RemotePort: 443, Proto: "tcp"}}}
	s.centralMu.Unlock()

	dash := func() map[string]any {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/v1/traffic/dashboard", nil)
		rec := httptest.NewRecorder()
		s.handleTrafficDashboard(rec, req)
		if rec.Code != 200 {
			t.Fatalf("看板接口应回 200，实际 %d：%s", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("看板接口应回 JSON：%v", err)
		}
		return body
	}
	rows := func(body map[string]any) (map[string]any, map[string]any, map[string]any) {
		t.Helper()
		inbounds, _ := body["inbounds"].([]any)
		if len(inbounds) != 2 {
			t.Fatalf("入站行应为 2 行，实际 %d", len(inbounds))
		}
		byTag := map[string]map[string]any{}
		for _, r := range inbounds {
			m, _ := r.(map[string]any)
			byTag[m["tag"].(string)] = m
		}
		nodes, _ := body["nodes"].([]any)
		if len(nodes) != 1 {
			t.Fatalf("节点行应为 1 行，实际 %d", len(nodes))
		}
		n, _ := nodes[0].(map[string]any)
		return byTag["reality-443"], byTag["hy2-443"], n
	}

	// ① 直连维：后端上报走真实路径。000 走 reality-443 300MB、hy2-443
	// 100MB；001 走 reality-443 50MB（倍率都是 1，分桶＝rec 本期）。
	s.userTraffic.addBackendDelta(key0, 1, "reality-443", 120<<20, 180<<20)
	s.userTraffic.addBackendDelta(key0, 1, "hy2-443", 40<<20, 60<<20)
	s.userTraffic.addBackendDelta(key1, 1, "reality-443", 20<<20, 30<<20)
	// ② 中转维：sampleUserTraffic 里的两步（计数器基线 0 起算）。
	// 000 的中转落地 23.129.180.189:443：第一轮 100MB/200MB，第二轮
	// 再涨 20MB/30MB，合计 120MB/230MB。
	upD, downD := s.trafficDaily.addRelayCounter("tcp:30004", "23.129.180.189:443", 100<<20, 200<<20, 1, time.Now())
	s.trafficDaily.addUserPeriod(key0, "relay:23.129.180.189:443", s.userTraffic.periodIDOf(key0), upD, downD)
	upD, downD = s.trafficDaily.addRelayCounter("tcp:30004", "23.129.180.189:443", 120<<20, 230<<20, 1, time.Now())
	s.trafficDaily.addUserPeriod(key0, "relay:23.129.180.189:443", s.userTraffic.periodIDOf(key0), upD, downD)
	// ③ 远程合进来的中转维分桶：001 的中转落地同主机，10MB/10MB。
	s.trafficDaily.mergeUserPeriod(key1, "relay:23.129.180.189:443", 0, 10<<20, 10<<20)

	reality, hy2, node := rows(dash())
	if reality["up_period"] != float64(140<<20) || reality["down_period"] != float64(210<<20) {
		t.Errorf("reality-443 本期应为 140MB/210MB（000 120/180＋001 20/30），实际 %v/%v", reality["up_period"], reality["down_period"])
	}
	if hy2["up_period"] != float64(40<<20) || hy2["down_period"] != float64(60<<20) {
		t.Errorf("hy2-443 本期应为 40MB/60MB，实际 %v/%v", hy2["up_period"], hy2["down_period"])
	}
	if node["direct_period"] != float64(450<<20) {
		t.Errorf("节点直连本期应为 450MB（140+210＋40+60），实际 %v", node["direct_period"])
	}
	if node["relay_period"] != float64(370<<20) {
		t.Errorf("节点中转本期应为 370MB（000 120+230＋远程合入 001 10+10），实际 %v", node["relay_period"])
	}
	// 入站本期值的大小关系就是前端排序的依据：reality-443（350MB）＞
	// hy2-443（100MB），切本期后 reality-443 应排在前面。
	if (reality["up_period"].(float64) + reality["down_period"].(float64)) <= (hy2["up_period"].(float64) + hy2["down_period"].(float64)) {
		t.Error("入站本期值大小关系不对：reality-443（350MB）应大于 hy2-443（100MB）")
	}

	// ④ addAgentDelta 的 period_id 翻转清桶：001 的 rec 周期号是 0，
	// 推一条 period_id=3 的增量，翻周期后 001 的分桶应清掉（reality
	// 只剩 000 的 120MB/180MB；③远程合入的 001 中转桶也被清掉，
	// 中转本期只剩 000 的 350MB——下次同步远程仍会按旧周期号合回来，
	// 属 mergeUserPeriod 已注明的短暂合回，远程翻周期后即纠正）。
	s.userTraffic.addAgentDelta(key1, 1<<20, 1<<20, 3)
	reality, hy2, node = rows(dash())
	if reality["up_period"] != float64(120<<20) || reality["down_period"] != float64(180<<20) {
		t.Errorf("addAgentDelta 翻周期后 reality-443 本期应只剩 000 的 120MB/180MB，实际 %v/%v", reality["up_period"], reality["down_period"])
	}
	if node["relay_period"] != float64(350<<20) {
		t.Errorf("addAgentDelta 翻周期应清掉 001 的中转桶（中转本期只剩 000 的 350MB），实际 %v", node["relay_period"])
	}

	// ⑤ rollUserPeriods：000 的 NextResetAt 已过，翻周期后 000 的直连
	// 与中转分桶都清掉（hy2、reality、中转本期全归 0），rec 周期号＋1；
	// 翻后重攒从 0 开始（再推 5MB，reality 本期就是 5MB）。
	if !s.rollUserPeriods(time.Now()) {
		t.Fatal("rollUserPeriods 应翻掉 000 的周期（NextResetAt 已过）")
	}
	if rec := s.userTraffic.get(key0); rec.UpPeriod != 0 || rec.PeriodID != 1 {
		t.Errorf("翻周期后 000 的 rec 本期应清零、周期号应为 1，实际本期 %d、周期号 %d", rec.UpPeriod, rec.PeriodID)
	}
	reality, hy2, node = rows(dash())
	if reality["up_period"] != float64(0) || reality["down_period"] != float64(0) {
		t.Errorf("翻周期后 reality-443 本期应归 0，实际 %v/%v", reality["up_period"], reality["down_period"])
	}
	if hy2["up_period"] != float64(0) || hy2["down_period"] != float64(0) {
		t.Errorf("翻周期后 hy2-443 本期应归 0，实际 %v/%v", hy2["up_period"], hy2["down_period"])
	}
	if node["direct_period"] != float64(0) || node["relay_period"] != float64(0) {
		t.Errorf("翻周期后节点直连／中转本期应归 0，实际 %v/%v", node["direct_period"], node["relay_period"])
	}
	s.userTraffic.addBackendDelta(key0, 1, "reality-443", 5<<20, 5<<20)
	reality, _, _ = rows(dash())
	if reality["up_period"] != float64(5<<20) || reality["down_period"] != float64(5<<20) {
		t.Errorf("翻后重攒：reality-443 本期应为 5MB/5MB，实际 %v/%v", reality["up_period"], reality["down_period"])
	}

	// ⑥ mergeUserPeriod 语义：同周期取大、新周期替换旧的（④ 已清掉
	// 001 的桶，这里从 0 开始合）。
	s.trafficDaily.mergeUserPeriod(key1, "relay:23.129.180.189:443", 0, 5<<20, 5<<20)
	_, _, node = rows(dash())
	if node["relay_period"] != float64(10<<20) {
		t.Errorf("合入 5MB/5MB 后节点中转本期应为 10MB，实际 %v", node["relay_period"])
	}
	s.trafficDaily.mergeUserPeriod(key1, "relay:23.129.180.189:443", 0, 3<<20, 3<<20)
	_, _, node = rows(dash())
	if node["relay_period"] != float64(10<<20) {
		t.Errorf("同周期合入更小的值不应顶掉已有的 5MB/5MB，实际 %v", node["relay_period"])
	}
	s.trafficDaily.mergeUserPeriod(key1, "relay:23.129.180.189:443", 0, 8<<20, 8<<20)
	_, _, node = rows(dash())
	if node["relay_period"] != float64(16<<20) {
		t.Errorf("同周期合入更大的值应顶掉旧值（8MB/8MB），实际 %v", node["relay_period"])
	}
	s.trafficDaily.mergeUserPeriod(key1, "relay:23.129.180.189:443", 1, 3<<20, 3<<20)
	_, _, node = rows(dash())
	if node["relay_period"] != float64(6<<20) {
		t.Errorf("新周期合入应替换旧桶（3MB/3MB），实际 %v", node["relay_period"])
	}
}
