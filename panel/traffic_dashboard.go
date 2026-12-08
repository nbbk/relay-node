package main

// ---------- 流量看板（v1.4.84，管理面板） ----------
// GET /api/v1/traffic/dashboard：流量页一次拿全——状态条、四张卡、
// 近 7 天趋势、三张排行（按用户／按节点／按入站）。
//
// 口径（与订阅表／节点页一致，不另起口径）：
//   - 按用户：本地 user_traffic.json 的 rec（今日／本期／累计）＋
//     每日历史的已完结日子（近 7 天＝今日＋近 6 天已完结日子）。
//     中转面板采样的流量（无 agent 落地）不在本地 rec 里，看板今日／
//     7 天会比订阅表汇总少那一部分；当前三台节点都有 agent，不影响。
//   - 按节点直连：入站每日序列求和（今日／近 7 天）；累计＝
//     InboundTraffic 求和。原始字节，不乘倍率。
//   - 按节点中转：relay 序列（中转面板按路由端口采样
//     sampleRelayRouteTraffic 喂、每 60 秒从远程面板合并；v1.4.88
//     方向 A，不走按人转发）；累计＝relay 序列 Total。原始字节，
//     不乘倍率。远程面板没升到 1.4.88 时没有这路数据，中转列显示“—”。
//     节点有没有中转路由按各远程快照的 RelayRoutes 判断（路由目标
//     地址主机＝节点地址），不再按本机按人转发。
//   - 按入站：同直连（今日／近 7 天／累计）；本期是各用户在本期里走
//     这条入站的用量之和（本期分桶，v1.4.84 本期补全，自本版上线起攒）。
//   - 本期口径：用户表取 rec 的本期（按订阅周期）；节点／入站取本期
//     分桶之和（直连维“节点id:入站tag”、中转维“relay:落地地址”）。
//     各用户的本期起止不一样，加总后不是同一个自然月——与用户表
//     本期卡同款口径。本期分桶是乘过倍率的折算用量（与用户表同口径），
//     而今日／近 7 天／累计三档节点／入站是原始字节、不乘倍率。
//   - 趋势图始终画近 7 天（只有日桶，没有本期／累计的日序列），
//     与范围开关无关；点排行行切到该行，不点就是全部流量。

import (
	"net"
	"net/http"
	"strings"
	"time"
)

// dashRange 排行行四档的用量（节点／入站的本期取本期分桶之和，
// v1.4.84 本期补全；用户行取 rec 的本期）。
type dashRange struct {
	UpToday    int64  `json:"up_today"`
	DownToday  int64  `json:"down_today"`
	UpWeek     int64  `json:"up_week"`
	DownWeek   int64  `json:"down_week"`
	UpPeriod   *int64 `json:"up_period,omitempty"`
	DownPeriod *int64 `json:"down_period,omitempty"`
	UpTotal    int64  `json:"up_total"`
	DownTotal  int64  `json:"down_total"`
}

func ptr64(v int64) *int64 { return &v }

// hostOf 取地址的主机部分（"IP:端口" → "IP"，裸 IP／域名原样返回）。
func hostOf(addr string) string {
	addr = strings.TrimSpace(addr)
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return strings.Trim(addr, "[]")
}

// inboundDisplay 入站展示名：协议大写＋传输／安全小字（样图口径，
// 如 VLESS · REALITY、Hysteria2、Trojan；-v6 入站追加 IPv6）。
func inboundDisplay(in NodeInbound) (proto, detail string) {
	tag := strings.ToLower(strings.TrimSpace(in.InboundTag))
	transport := strings.ToLower(strings.TrimSpace(in.Transport))
	security := strings.ToLower(strings.TrimSpace(in.Security))
	switch strings.ToLower(strings.TrimSpace(in.Protocol)) {
	case "vless":
		proto = "VLESS"
		switch {
		case transport == "reality" || security == "reality":
			detail = "REALITY"
		case transport == "xhttp":
			detail = "XHTTP"
		case transport == "ws" || transport == "websocket":
			detail = "WS"
		case security == "tls":
			detail = "TLS"
		}
	case "vmess":
		proto = "VMess"
	case "trojan":
		proto = "Trojan"
	case "shadowsocks":
		proto = "Shadowsocks"
	case "hysteria2", "hy2":
		proto = "Hysteria2"
	case "tuic":
		proto = "TUIC"
	case "anytls":
		proto = "AnyTLS"
	default:
		proto = strings.ToUpper(strings.TrimSpace(in.Protocol))
		if proto == "" {
			proto = "未知协议"
		}
	}
	if strings.HasSuffix(tag, "-v6") {
		if detail != "" {
			detail += " · IPv6"
		} else {
			detail = "IPv6"
		}
	}
	return proto, detail
}

func (s *Server) handleTrafficDashboard(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	today := now.Format("2006-01-02")
	snap := s.trafficDaily.snapshot()

	// 历史天数：自 Started 起到今日（含），最多 7 天；还没记过时
	// 历史从今天起算（刚升上 1.4.84），history_days=1。
	historyDays := 1
	historyStarted := today
	if snap.Started != "" {
		historyStarted = snap.Started
		if t, err := time.Parse("2006-01-02", snap.Started); err == nil {
			d := int(now.Sub(t).Hours()/24) + 1
			if d < 1 {
				d = 1
			}
			if d > 7 {
				d = 7
			}
			historyDays = d
		}
	}

	// ---------- 状态条 ----------
	nodes := s.nodes.listNodes()
	nodesOnline := 0
	for i := range nodes {
		if st, _ := nodeBackendHealthStatus(&nodes[i], now); st == "online" {
			nodesOnline++
		}
	}
	remotesTotal := len(s.cfg.Remotes)
	remotesOnline := 0
	s.centralMu.Lock()
	for _, rem := range s.cfg.Remotes {
		if snap, ok := s.centralCache[rem.ID]; ok && snap != nil && snap.Online {
			remotesOnline++
		}
	}
	s.centralMu.Unlock()
	latest, update := s.latestVersion()

	// ---------- 按用户 ----------
	planName := map[string]string{}
	for _, p := range s.cfg.Plans {
		planName[p.ID] = p.Name
	}
	type userRow struct {
		Key  string `json:"key"`
		Name string `json:"name"`
		Plan string `json:"plan"`
		dashRange
		DailyUp   []int64 `json:"daily_up"`
		DailyDown []int64 `json:"daily_down"`
	}
	var users []userRow
	cards := map[string][2]int64{"today": {}, "week": {}, "period": {}, "total": {}}
	trendUp := make([]int64, 7)
	trendDown := make([]int64, 7)
	addUser := func(key, name, plan string) {
		rec := s.userTraffic.get(key)
		var todayUp, todayDown, upPeriod, downPeriod, upTotal, downTotal int64
		if rec != nil {
			todayUp, todayDown = rec.DayUp, rec.DayDown
			upPeriod, downPeriod = rec.UpPeriod, rec.DownPeriod
			upTotal, downTotal = rec.UpTotal, rec.DownTotal
		}
		var series *dailySeries
		if snap != nil {
			series = snap.Users[key]
		}
		_, ups, downs := last7Days(series, today, todayUp, todayDown)
		upWeek, downWeek := int64(0), int64(0)
		for i := range ups {
			upWeek += ups[i]
			downWeek += downs[i]
			trendUp[i] += ups[i]
			trendDown[i] += downs[i]
		}
		c := cards["today"]
		c[0] += todayUp
		c[1] += todayDown
		cards["today"] = c
		c = cards["week"]
		c[0] += upWeek
		c[1] += downWeek
		cards["week"] = c
		c = cards["period"]
		c[0] += upPeriod
		c[1] += downPeriod
		cards["period"] = c
		c = cards["total"]
		c[0] += upTotal
		c[1] += downTotal
		cards["total"] = c
		users = append(users, userRow{
			Key: key, Name: name, Plan: plan,
			dashRange: dashRange{UpToday: todayUp, DownToday: todayDown, UpWeek: upWeek, DownWeek: downWeek, UpPeriod: ptr64(upPeriod), DownPeriod: ptr64(downPeriod), UpTotal: upTotal, DownTotal: downTotal},
			DailyUp: ups, DailyDown: downs,
		})
	}
	for _, u := range s.cfg.SubUsers {
		addUser(userSubKey("subuser", u.ID), u.Name, planName[u.PlanID])
	}
	for _, ims := range s.cfg.IndependentMergedSubs {
		addUser(indMergedSubKey(ims.ID), ims.Name, "")
	}
	if users == nil {
		users = []userRow{}
	}

	// ---------- 按节点／按入站 ----------
	// 节点有没有中转路由（v1.4.88，方向 A）：按各远程快照的
	// RelayRoutes 判断——路由的目标地址主机＝节点地址，即该节点有
	// 中转路由指过来。以前按本机 UserForwards（按人转发）判断，但
	// 后端节点名下从来没有按人转发记录，三台节点 has_relay 全是
	// false。路由摘要随 central/status 每 2 分钟同步，不另起轮询。
	nodeHasRelay := map[int64]bool{}
	s.centralMu.Lock()
	for _, rsnap := range s.centralCache {
		if rsnap == nil {
			continue
		}
		for _, rt := range rsnap.RelayRoutes {
			h := hostOf(rt.RemoteAddr)
			if h == "" {
				continue
			}
			for i := range nodes {
				if hostOf(nodes[i].Address) == h {
					nodeHasRelay[nodes[i].ID] = true
				}
			}
		}
	}
	s.centralMu.Unlock()
	// 入站每日序列（按节点 id:tag），中转 relay 序列（按落地地址）。
	inboundSeries := map[string]*dailySeries{}
	if snap != nil {
		for k, v := range snap.Inbounds {
			inboundSeries[k] = v
		}
	}
	relayByHost := map[string]*dailySeries{}
	if snap != nil {
		for addr, v := range snap.Relay {
			if v == nil {
				continue
			}
			h := hostOf(addr)
			if h == "" {
				continue
			}
			if ex, ok := relayByHost[h]; ok && ex != nil {
				// 同一台节点多个落地地址（不同端口）时按日期相加；今日桶
				// 只有两个序列是同一天时才相加，否则取较新的那天。
				if v.DayKey != "" && v.DayKey == ex.DayKey {
					ex.DayUp += v.DayUp
					ex.DayDown += v.DayDown
				} else if v.DayKey > ex.DayKey {
					ex.DayKey = v.DayKey
					ex.DayUp = v.DayUp
					ex.DayDown = v.DayDown
				}
				for _, b := range v.Days {
					found := false
					for i := range ex.Days {
						if ex.Days[i].Date == b.Date {
							ex.Days[i].Up += b.Up
							ex.Days[i].Down += b.Down
							found = true
							break
						}
					}
					if !found {
						ex.Days = append(ex.Days, b)
					}
				}
				ex.TotalUp += v.TotalUp
				ex.TotalDown += v.TotalDown
				continue
			}
			relayByHost[h] = v
		}
	}
	type nodeRow struct {
		ID           int64  `json:"id"`
		Name         string `json:"name"`
		Sub          string `json:"sub"`
		HasRelay     bool   `json:"has_relay"`
		RelayKnown   bool   `json:"relay_known"`
		DirectToday  int64  `json:"direct_today"`
		DirectWeek   int64  `json:"direct_week"`
		DirectPeriod int64  `json:"direct_period"`
		DirectTotal  int64  `json:"direct_total"`
		RelayToday   int64  `json:"relay_today"`
		RelayWeek    int64  `json:"relay_week"`
		RelayPeriod  int64  `json:"relay_period"`
		RelayTotal   int64  `json:"relay_total"`
		DailyUp      []int64 `json:"daily_up"`
		DailyDown    []int64 `json:"daily_down"`
	}
	type inboundRow struct {
		NodeID    int64  `json:"node_id"`
		NodeName  string `json:"node_name"`
		Tag       string `json:"tag"`
		Proto     string `json:"proto"`
		Detail    string `json:"detail"`
		dashRange
		DailyUp   []int64 `json:"daily_up"`
		DailyDown []int64 `json:"daily_down"`
	}
	// 本期分桶（v1.4.84 本期补全）：直连维按“节点id:入站tag”汇总，
	// 中转维按落地地址汇总；节点本期＝各用户在该节点入站上的本期用量
	// 之和，入站本期同理。分桶自本版上线起攒，不补历史。
	periodDirect := map[string][2]int64{}
	periodRelay := map[string][2]int64{}
	if snap != nil {
		for k, b := range snap.Period {
			if b == nil {
				continue
			}
			dim := periodDimOf(k)
			if dim == "" {
				continue
			}
			if addr, ok := strings.CutPrefix(dim, "relay:"); ok {
				v := periodRelay[addr]
				periodRelay[addr] = [2]int64{v[0] + b.Up, v[1] + b.Down}
			} else {
				v := periodDirect[dim]
				periodDirect[dim] = [2]int64{v[0] + b.Up, v[1] + b.Down}
			}
		}
	}
	var nodeRows []nodeRow
	var inboundRows []inboundRow
	for i := range nodes {
		n := &nodes[i]
		host := hostOf(n.Address)
		mode := "仅直连"
		if nodeHasRelay[n.ID] {
			mode = "直连+中转"
		}
		sub := host
		if sub != "" {
			sub += " · " + mode
		} else {
			sub = mode
		}
		var directToday, directWeek, directPeriod, directTotal int64
		nodeDailyUp := make([]int64, 7)
		nodeDailyDown := make([]int64, 7)
		for _, in := range n.Inbounds {
			tag := strings.TrimSpace(in.InboundTag)
			if tag == "" {
				continue
			}
			key := inboundDailyKey(n.ID, tag)
			series := inboundSeries[key]
			var todayUp, todayDown int64
			if series != nil {
				todayUp, todayDown = series.DayUp, series.DayDown
			}
			_, ups, downs := last7Days(series, today, todayUp, todayDown)
			upWeek, downWeek := int64(0), int64(0)
			for d := range ups {
				upWeek += ups[d]
				downWeek += downs[d]
				nodeDailyUp[d] += ups[d]
				nodeDailyDown[d] += downs[d]
			}
			var upTotal, downTotal int64
			if n.InboundTraffic != nil {
				if v, ok := n.InboundTraffic[tag]; ok {
					upTotal, downTotal = v[0], v[1]
				}
			}
			upPeriod, downPeriod := int64(0), int64(0)
			if v, ok := periodDirect[key]; ok {
				upPeriod, downPeriod = v[0], v[1]
			}
			directToday += todayUp + todayDown
			directWeek += upWeek + downWeek
			directPeriod += upPeriod + downPeriod
			directTotal += upTotal + downTotal
			proto, detail := inboundDisplay(in)
			inboundRows = append(inboundRows, inboundRow{
				NodeID: n.ID, NodeName: n.Name, Tag: tag, Proto: proto, Detail: detail,
				dashRange: dashRange{UpToday: todayUp, DownToday: todayDown, UpWeek: upWeek, DownWeek: downWeek, UpPeriod: ptr64(upPeriod), DownPeriod: ptr64(downPeriod), UpTotal: upTotal, DownTotal: downTotal},
				DailyUp: ups, DailyDown: downs,
			})
		}
		// 中转：按落地地址的 relay 序列（今日／近 7 天／累计）。
		var relayToday, relayWeek, relayTotal int64
		relayKnown := false
		if rs, ok := relayByHost[host]; ok && rs != nil {
			relayKnown = true
			relayToday = rs.DayUp + rs.DayDown
			ru, rd := sumLast7(rs, today, rs.DayUp, rs.DayDown)
			relayWeek = ru + rd
			relayTotal = rs.TotalUp + rs.TotalDown
			_, rups, rdowns := last7Days(rs, today, rs.DayUp, rs.DayDown)
			for d := range rups {
				nodeDailyUp[d] += rups[d]
				nodeDailyDown[d] += rdowns[d]
			}
		}
		// 中转本期：各用户在该节点中转落地上的本期用量之和（中转维分桶
		// 按落地地址主机汇总；中转列数据没到（远程没升 1.4.84）时
		// relay_known 为 false，前端显示“—”）。
		var relayPeriod int64
		for addr, v := range periodRelay {
			if hostOf(addr) == host {
				relayPeriod += v[0] + v[1]
			}
		}
		nodeRows = append(nodeRows, nodeRow{
			ID: n.ID, Name: n.Name, Sub: sub, HasRelay: nodeHasRelay[n.ID], RelayKnown: relayKnown,
			DirectToday: directToday, DirectWeek: directWeek, DirectPeriod: directPeriod, DirectTotal: directTotal,
			RelayToday: relayToday, RelayWeek: relayWeek, RelayPeriod: relayPeriod, RelayTotal: relayTotal,
			DailyUp: nodeDailyUp, DailyDown: nodeDailyDown,
		})
	}
	if nodeRows == nil {
		nodeRows = []nodeRow{}
	}
	if inboundRows == nil {
		inboundRows = []inboundRow{}
	}

	// 趋势图日期标签（MM/DD）。
	dates, _, _ := last7Days(nil, today, 0, 0)
	labels := make([]string, len(dates))
	for i, d := range dates {
		if len(d) == 10 {
			labels[i] = d[5:7] + "/" + d[8:10]
		} else {
			labels[i] = d
		}
	}

	writeJSON(w, 200, okResp(map[string]any{
		"panel_version":   Version,
		"today":           today,
		"history_started": historyStarted,
		"history_days":    historyDays,
		"status": map[string]any{
			"nodes_online": nodesOnline, "nodes_total": len(nodes),
			"remotes_online": remotesOnline, "remotes_total": remotesTotal,
			"update_available": update, "latest_version": latest,
		},
		"cards": map[string]any{
			"today":  map[string]any{"up": cards["today"][0], "down": cards["today"][1]},
			"week":   map[string]any{"up": cards["week"][0], "down": cards["week"][1]},
			"period": map[string]any{"up": cards["period"][0], "down": cards["period"][1]},
			"total":  map[string]any{"up": cards["total"][0], "down": cards["total"][1]},
		},
		"trend": map[string]any{"dates": labels, "up": trendUp, "down": trendDown},
		"users": users,
		"nodes": nodeRows,
		"inbounds": inboundRows,
	}))
}
