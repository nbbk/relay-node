package main

// ---------- 按订阅限流量 A（v1.3.25）：每人一条转发 ----------
//
// 核心：每个开了限流的订阅，在每台中转机上有一条独立转发（独立监听
// 端口 → 同一落地端口）。端口就是用户身份：流量按端口统计，复用现有
// 的 iptables/nftables 按端口计数 + 每分钟采样，粒度从“落地”细化
// 到“订阅 × 落地”。订阅链接里的中转节点改用该用户的端口，SNI 与域
// 名不变，链接本身不变，客户端更新即同步。落地零改动。
//
// 锁约定：本文件的 reconcile/apply/remove 函数不自己加 opMu，调用方
// 负责持锁——订阅处理器里调用前先 opMu.Lock()，后台 disableUserForwards
// 自己加锁（与 disableLanding 同一套路），落地增删处理器本来就持锁
// （tryOpLock）。不要在持锁的调用链里再调会加锁的版本，避免死锁。

import (
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 每用户端口段默认值（v1.3.25）：30000–39999，设置页可改。
const (
	defaultUserPortStart = 30000
	defaultUserPortEnd   = 39999
)

// userPortRange 返回每用户端口段（配置里 0 或非法 = 用默认值）。
func (s *Server) userPortRange() (int, int) {
	start, end := s.cfg.UserPortStart, s.cfg.UserPortEnd
	if start <= 0 || end <= 0 || start > end || end > 65535 {
		return defaultUserPortStart, defaultUserPortEnd
	}
	return start, end
}

// userSubKey 订阅标识："subuser:<id>"（旧 "merged:<id>" 已在 v1.4.40 随旧合并订阅移除；独立合并订阅用 indMergedSubKey）。
func userSubKey(kind, id string) string {
	return kind + ":" + id
}

// normalizeUserLimit 校验订阅的流量上限字段：limit<=0 = 不限流（其余
// 字段忽略）；limit>0 时模式只认 total/monthly（空 = total），重置
// 模式只认 monthly/anniversary/custom（空 = monthly），custom 必须
// 给 1–31 的 ResetDay。返回归一化后的四项。
func normalizeUserLimit(limitBytes int64, limitMode, resetMode string, resetDay int) (int64, string, string, int, error) {
	if limitBytes <= 0 {
		return 0, "", "", 0, nil
	}
	mode := strings.TrimSpace(limitMode)
	if mode == "" {
		mode = "total"
	}
	if mode != "total" && mode != "monthly" {
		return 0, "", "", 0, fmt.Errorf("流量上限模式只支持 累计/按月")
	}
	rm := strings.TrimSpace(resetMode)
	if rm == "" {
		rm = "monthly"
	}
	if rm != "monthly" && rm != "anniversary" && rm != "custom" {
		return 0, "", "", 0, fmt.Errorf("重置模式只支持 自然月/跟随生成日/自定义每月几号")
	}
	day := resetDay
	if rm == "custom" {
		if day < 1 || day > 31 {
			return 0, "", "", 0, fmt.Errorf("自定义重置日填 1–31 号")
		}
	}
	if day < 0 || day > 31 {
		day = 0
	}
	return limitBytes, mode, rm, day, nil
}

// ---------- 重置时间 ----------

// clampDay 把 day 钳制到该月的天数内（31 号在小月钳制到月末）。
func clampDay(year int, month time.Month, day int) int {
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > last {
		return last
	}
	if day < 1 {
		return 1
	}
	return day
}

// nextResetOccurrence 返回 resetDay（每月几号）在 from 之后下一次
// 出现的时间（当天 00:00，服务器本地时间）。from 正好是重置时刻
// 时返回下个月的，不会原地打转。
func nextResetOccurrence(resetDay int, from time.Time) time.Time {
	loc := from.Location()
	y, m, _ := from.Date()
	d := clampDay(y, m, resetDay)
	cand := time.Date(y, m, d, 0, 0, 0, 0, loc)
	if cand.After(from) {
		return cand
	}
	nm := m + 1
	ny := y
	if nm > 12 {
		nm = 1
		ny++
	}
	d2 := clampDay(ny, nm, resetDay)
	return time.Date(ny, nm, d2, 0, 0, 0, 0, loc)
}

// computeNextReset 按重置模式算下次重置时间：monthly 是每月 1 号，
// anniversary 是建订阅那天（anchor 的日），custom 是 ResetDay。
// from 是“现在”（传进来是为了测试能定死时间）。
func computeNextReset(resetMode string, resetDay int, anchor, from time.Time) time.Time {
	switch resetMode {
	case "anniversary":
		day := anchor.Day()
		return nextResetOccurrence(day, from)
	case "custom":
		return nextResetOccurrence(resetDay, from)
	default: // "monthly" 或空
		return nextResetOccurrence(1, from)
	}
}

// normalizeUserLimitFields 归一化一组限流字段并算出 NextResetAt：
// limit<=0 = 不限流（其余字段清掉，NextResetAt 为空）；monthly 模式
// 时 NextResetAt 是下一次重置时间（RFC3339），total 模式为空。
// anchor 是订阅创建时间（anniversary 取它的日），from 是“现在”。
func normalizeUserLimitFields(limitBytes int64, limitMode, resetMode string, resetDay int, anchor, from time.Time) (int64, string, string, int, string, error) {
	limit, mode, rm, day, err := normalizeUserLimit(limitBytes, limitMode, resetMode, resetDay)
	if err != nil {
		return 0, "", "", 0, "", err
	}
	if limit <= 0 {
		return 0, "", "", 0, "", nil
	}
	next := ""
	if mode == "monthly" {
		next = computeNextReset(rm, day, anchor, from).Format(time.RFC3339)
	}
	return limit, mode, rm, day, next, nil
}

// mbToBytes 兆字节转字节（前端传 MB，存字节；<=0 = 不限流）。
func mbToBytes(mb int64) int64 {
	if mb <= 0 {
		return 0
	}
	return mb * 1024 * 1024
}

// resetDayForMode 返回该重置模式对应的每月几号（monthly=1，
// anniversary=建订阅那天，custom=用户填的号）。
func resetDayForMode(resetMode string, resetDay int, anchor time.Time) int {
	switch resetMode {
	case "anniversary":
		return anchor.Day()
	case "custom":
		return resetDay
	default:
		return 1
	}
}

// ---------- 每用户流量累计（PANEL_HOME/user_traffic.json） ----------

// userTrafficRec 一个订阅在本面板上的流量累计：UpTotal/DownTotal 是
// 累计（total 模式用），UpPeriod/DownPeriod 是本期（monthly 模式用），
// PeriodID 是周期号（重置时 +1，推送带上防串周期），LastCounters 是
// 采样基数（key 是 "proto:port"，只对本订阅的用户端口采样）。
type userTrafficRec struct {
	UpTotal    int64 `json:"up_total"`
	DownTotal  int64 `json:"down_total"`
	UpPeriod   int64 `json:"up_period"`
	DownPeriod int64 `json:"down_period"`
	PeriodID   int   `json:"period_id"`
	// v1.3.32：日桶（落地卡片“今日”用；agent 总量没有 A 侧那样的 Daily 桶，
	// 在 addAgentDelta 里顺手记。老文件缺字段时默认零值，向后兼容）。
	DayKey  string `json:"day_key"`
	DayUp   int64  `json:"day_up"`
	DayDown int64  `json:"day_down"`
	// 采样基数（不导出到 API，存文件里用于增量计算）
	LastCounters map[string][2]int64 `json:"last_counters"`
}

type userTrafficStore struct {
	mu   sync.Mutex
	path string
	data map[string]*userTrafficRec
	// daily 每日历史（v1.4.84）：日子翻页时把完结的那天推进去；测试
	// 直接建 store 时为 nil，翻页推送要判空。
	daily *trafficDailyStore
}

func newUserTrafficStore(path string) *userTrafficStore {
	return &userTrafficStore{path: path, data: map[string]*userTrafficRec{}}
}

func (t *userTrafficStore) load() {
	b, err := os.ReadFile(t.path)
	if err != nil {
		return
	}
	_ = json.Unmarshal(b, &t.data)
	if t.data == nil {
		t.data = map[string]*userTrafficRec{}
	}
}

func (t *userTrafficStore) saveLocked() {
	b, _ := json.MarshalIndent(t.data, "", "  ")
	_ = writeFileAtomic(t.path, b, 0o600)
}

// resetBaselines 清零全部订阅记录的采样基线（v1.3.27）：与 trafficStore
// 同理，iptables 链被 -F 清掉后计数器归零，基线不清零下次采样就丢数。
// 由 ensureTrafficChains 在重建链后调用。
func (t *userTrafficStore) resetBaselines() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, rec := range t.data {
		if rec == nil {
			continue
		}
		if rec.LastCounters == nil {
			rec.LastCounters = map[string][2]int64{}
			continue
		}
		for k := range rec.LastCounters {
			rec.LastCounters[k] = [2]int64{0, 0}
		}
	}
	t.saveLocked()
}

func (t *userTrafficStore) get(key string) *userTrafficRec {
	t.mu.Lock()
	defer t.mu.Unlock()
	rec, ok := t.data[key]
	if !ok || rec == nil {
		rec = &userTrafficRec{LastCounters: map[string][2]int64{}}
		t.data[key] = rec
	}
	if rec.LastCounters == nil {
		rec.LastCounters = map[string][2]int64{}
	}
	return rec
}

// totals 只读累计（不建新记录）：返回累计上行/下行、本期上行/下行与有没有数据。
func (t *userTrafficStore) totals(key string) (up, down, upPeriod, downPeriod int64, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	rec, ok := t.data[key]
	if !ok || rec == nil {
		return 0, 0, 0, 0, false
	}
	return rec.UpTotal, rec.DownTotal, rec.UpPeriod, rec.DownPeriod, true
}

// agentGenericTotals 读 agent 推来的节点总量（"generic" 键）：累计、本期、
// 当日。没有记录时 ok=false，不建新记录（只读，不改变 store）。
// v1.3.32：落地卡片在 agent 在线时用这份数代替 A 侧 store（A 侧不采样
// agent 落地，再读它就永远是 0）。注意 agent 的 period_id 恒为 0，
// 所以本期 = 累计（Phase 0 固有口径，Phase 1 按人周期时再分）。
func (t *userTrafficStore) agentGenericTotals() (up, down, upPeriod, downPeriod, dayUp, dayDown int64, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	rec, ok := t.data[nodeAgentGenericUserID]
	if !ok || rec == nil {
		return 0, 0, 0, 0, 0, 0, false
	}
	return rec.UpTotal, rec.DownTotal, rec.UpPeriod, rec.DownPeriod, rec.DayUp, rec.DayDown, true
}

// periodIDOf 只读某用户的周期号（没有记录时返回 0，不建新记录）。
func (t *userTrafficStore) periodIDOf(key string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	if rec, ok := t.data[key]; ok && rec != nil {
		return rec.PeriodID
	}
	return 0
}

// addDelta 累计增量（采样用）；计数器重启清零时按新值重记基数，不算负增量。
// 倍率 1 的简写，实际走 addDeltaScaled。
func (t *userTrafficStore) addDelta(key string, counters map[string][2]int64) {
	t.addDeltaScaled(key, counters, nil)
}

// addDeltaScaled 按计数器倍率累计增量（v1.3.40）：mult 按计数器 key
// （"proto:port"）给倍率，缺项 = 1。基线仍按原始计数存，倍率只乘在
// 增量上——倍率中途改了也不影响已存基线，下一次采样直接按新倍率算。
// A 侧唯一的累计入口是 sampleUserTraffic（见下），agent 推送走
// addAgentDelta（handleNodePush 里乘倍率），两边各乘一次、不重复。
func (t *userTrafficStore) addDeltaScaled(key string, counters map[string][2]int64, mult map[string]float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	rec, ok := t.data[key]
	if !ok || rec == nil {
		rec = &userTrafficRec{LastCounters: map[string][2]int64{}}
		t.data[key] = rec
	}
	if rec.LastCounters == nil {
		rec.LastCounters = map[string][2]int64{}
	}
	var upDelta, downDelta int64
	for k, cur := range counters {
		prev, seen := rec.LastCounters[k]
		if !seen {
			// v1.3.27：首见按 0 起算——用户端口的规则是本面板建的，
			// 计数器从 0 开始，首见时 cur 就是建链以来流过的字节，
			// 应当计入；旧做法把 cur 当基线，建链后第一个采样周期
			// （60 秒）内的流量全丢了，新建限流订阅立即使用时第一
			// 分钟用量永远是 0（见 trafficStore.addDelta 同款修法）。
			prev = [2]int64{0, 0}
		}
		m := normalizeTrafficMultiplier(mult[k])
		upDelta += int64(math.Round(float64(deltaCounter(prev[0], cur[0])) * m))
		downDelta += int64(math.Round(float64(deltaCounter(prev[1], cur[1])) * m))
		rec.LastCounters[k] = cur
	}
	if upDelta == 0 && downDelta == 0 {
		return
	}
	rec.UpTotal += upDelta
	rec.DownTotal += downDelta
	rec.UpPeriod += upDelta
	rec.DownPeriod += downDelta
	t.saveLocked()
}

// userTrafficUsed 按模式算已用字节：total=累计，monthly=本期。
func userTrafficUsed(rec *userTrafficRec, mode string) int64 {
	if rec == nil {
		return 0
	}
	if mode == "monthly" {
		return rec.UpPeriod + rec.DownPeriod
	}
	return rec.UpTotal + rec.DownTotal
}

// userOverLimit 限量判定：上限>0 且已用>=上限。
func userOverLimit(rec *userTrafficRec, limit int64, mode string) bool {
	if limit <= 0 || rec == nil {
		return false
	}
	return userTrafficUsed(rec, mode) >= limit
}

// userQuotaRemaining 按人转发端口的 iptables quota 剩余量（原始字节，
// v1.3.40）：上限减已用（已按倍率折算）再除以倍率换回原始字节——
// 内核数的是原始流量，直接把折算后的剩余量当 quota 会让倍率>1 时
// 一分钟内的突发超限。倍率<=0 按 1 算；剩余量<0 钳到 0。
func userQuotaRemaining(limit, used int64, mult float64) int64 {
	m := normalizeTrafficMultiplier(mult)
	r := int64(float64(limit-used) / m)
	if r < 0 {
		return 0
	}
	return r
}

// landingMultiplier 取某落地地址的流量倍率（v1.3.40）：relay.conf 读不到、
// 落地不存在时返回 1（不拦计量）。node_id 就是落地地址，agent 推送
// 与采样都用它找倍率。
func (s *Server) landingMultiplier(addr string) float64 {
	rc, _, err := s.readRelayConf()
	if err != nil || rc == nil {
		return 1
	}
	for _, l := range rc.Landings {
		if l.Landing == addr {
			return l.multiplier()
		}
	}
	return 1
}

// relayMultiplier 中转倍率（v1.3.43）：面板级设置，存在 config.json，
// 默认 1；旧配置无该字段按 1 算。
func (s *Server) relayMultiplier() float64 {
	return normalizeTrafficMultiplier(s.cfg.RelayMultiplier)
}

// effectiveMultiplier 某落地的有效倍率（v1.3.43）：落地倍率 × 中转倍率，
// 再按同一规则归一化（≤0/非法→1，>100 钳到 100）。采样、agent 推送
// 与 quota 换算都走它，各乘一次、不重复。
func (s *Server) effectiveMultiplier(addr string) float64 {
	return normalizeTrafficMultiplier(s.landingMultiplier(addr) * s.relayMultiplier())
}

// effectiveLandingMultiplier 落地记录的有效倍率（v1.3.43）：与
// effectiveMultiplier 同口径，调用方手里已有 Landing 记录时用它，
// 不用再读一次 relay.conf。
func (s *Server) effectiveLandingMultiplier(l Landing) float64 {
	return normalizeTrafficMultiplier(l.multiplier() * s.relayMultiplier())
}

// ---------- 端口分配 ----------

// usedListenPorts 返回本机已被占用的监听端口：落地监听端口 + 已分配的
// 用户端口 + 面板自身端口。分配用户端口时避让这些。
func (s *Server) usedListenPorts() map[int]bool {
	used := map[int]bool{}
	if rc, _, err := s.readRelayConf(); err == nil && rc != nil {
		for _, l := range rc.Landings {
			for _, p := range l.Ports {
				used[p.Listen] = true
			}
		}
	}
	for _, f := range s.cfg.UserForwards {
		used[f.ListenPort] = true
	}
	if s.cfg.Port > 0 {
		used[s.cfg.Port] = true
	}
	return used
}

// allocateUserPort 在用户端口段内分配一个空闲端口（从小到大找）；
// 段内全满返回错误。used 是调用方算好的已占用集合（避免重复读配置）。
func (s *Server) allocateUserPort(used map[int]bool) (int, error) {
	start, end := s.userPortRange()
	for p := start; p <= end; p++ {
		if !used[p] {
			return p, nil
		}
	}
	return 0, fmt.Errorf("用户端口段 %d–%d 已满，请在设置里扩大端口段或删除不用的订阅", start, end)
}

// ---------- 转发规则 ----------

// nodePortForLanding 取一个落地的节点端口（twin 中转链接里的端口）：
// 先读 nodes.txt 里该落地的中转链接解析，解析不到回落到落地第一个
// TCP 端口的监听端口。
func (s *Server) nodePortForLanding(l Landing) int {
	groups, err := s.loadLinkGroups()
	if err == nil {
		for _, g := range groups {
			if g.Landing != l.Landing {
				continue
			}
			for _, lk := range g.Links {
				if lk.Label != "中转" {
					continue
				}
				if pl, err := parseNodeLink(lk.Link); err == nil && pl.Port > 0 {
					return pl.Port
				}
			}
		}
	}
	for _, p := range l.Ports {
		if p.Proto == "tcp" {
			return p.Listen
		}
	}
	if len(l.Ports) > 0 {
		return l.Ports[0].Listen
	}
	return 0
}

// userForwardEndpoints 一个用户转发要建的 [[endpoints]]：只镜像落地
// 里监听端口等于节点端口的那几条（24443 这类 tcp+udp 同号会出两条，
// 443 只出一条 tcp；80 这类非节点端口不镜像，免得一个监听端口指
// 两个远端起冲突）。返回的 PortSpec 里 Listen 是用户端口，
// Remote 是落地那边的端口。
func (s *Server) userForwardEndpoints(l Landing, userPort int) []PortSpec {
	nodePort := s.nodePortForLanding(l)
	var out []PortSpec
	seen := map[string]bool{}
	for _, p := range l.Ports {
		if p.Listen != nodePort {
			continue
		}
		k := p.Proto + ":" + strconv.Itoa(userPort)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, PortSpec{Proto: p.Proto, Listen: userPort, Remote: p.Remote})
	}
	if len(out) == 0 {
		// 兜底：节点端口对不上时镜像全部端口（按协议去重，避免冲突）。
		for _, p := range l.Ports {
			k := p.Proto + ":" + strconv.Itoa(userPort)
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, PortSpec{Proto: p.Proto, Listen: userPort, Remote: p.Remote})
		}
	}
	return out
}

// userForwardsFor 取一个订阅在本面板上的全部转发记录。
func (s *Server) userForwardsFor(key string) []UserForward {
	var out []UserForward
	for _, f := range s.cfg.UserForwards {
		if f.Key == key {
			out = append(out, f)
		}
	}
	return out
}

// findUserForward 取一个订阅在某落地上的转发记录（按落地地址找）。
func (s *Server) findUserForward(key, landingAddr string) *UserForward {
	for i := range s.cfg.UserForwards {
		if s.cfg.UserForwards[i].Key == key && s.cfg.UserForwards[i].LandingAddr == landingAddr {
			return &s.cfg.UserForwards[i]
		}
	}
	return nil
}

// userPortByAddr 取一个订阅在本面板上的转发端口表（落地地址 → 用户端口），
// 订阅内容生成时改写中转节点链接用；已停用的也返回（链接照常用端口，
// 流量到 quota 就断，客户端测速失败自动切走）。只取 Panel=local 的
// （本机转发）；远程的转发存在管理面板上是另一份记录（Panel=远程 id），
// 由远程自己在 handleCentralSubscription 里改写，不走这里。
// 注意：同一落地地址同时在本机与远程各有一条转发时（极少见，同一台
// 落地机在两个面板上都登记了），本地改写会按地址匹配到两条链接，
// 远程那条也会被换成本机端口——这时以本机端口为准，远程那条失效，
// 属于登记重复，应把落地只留在一个面板上。
func (s *Server) userPortByAddr(key string) map[string]int {
	m := map[string]int{}
	for _, f := range s.cfg.UserForwards {
		if f.Key == key && f.Panel == "local" {
			m[f.LandingAddr] = f.ListenPort
		}
	}
	return m
}

// localLandingsForSelection 取一份订阅勾选里属于本面板的落地：
// SubUser 空勾选 = 单面板全量（全部本地落地）；否则只取勾选里
// Panel == "local" 的那些。返回落地列表（按 relay.conf 顺序）。
func (s *Server) localLandingsForSelection(sel []SubSelection) []Landing {
	rc, _, err := s.readRelayConf()
	if err != nil || rc == nil {
		return nil
	}
	if len(sel) == 0 {
		return rc.Landings
	}
	want := map[int]bool{}
	for _, e := range sel {
		if e.Panel == "local" {
			want[e.Landing] = true
		}
	}
	var out []Landing
	for _, l := range rc.Landings {
		if want[l.Index] {
			out = append(out, l)
		}
	}
	return out
}

// reconcileUserForwards 按订阅的限流设置核对本面板上的转发：
// limit<=0 就删掉该订阅的全部转发（回共享端口）；否则给勾选里每个
// 本地落地确保一条转发（没有就分配端口新建，有就更新配额字段），
// 不在勾选里的落地转发删掉。改完重建用户 endpoints 并重启 realm。
// 调用方须持 opMu（见文件头锁约定）。
func (s *Server) reconcileUserForwards(subKind, subID, subName string, sel []SubSelection, limitBytes int64, limitMode, resetMode string, resetDay int, nextResetAt string) error {
	key := userSubKey(subKind, subID)
	if limitBytes <= 0 {
		return s.removeUserForwards(subKind, subID)
	}
	landings := s.localLandingsForSelection(sel)
	want := map[string]bool{}
	for _, l := range landings {
		want[l.Landing] = true
	}
	// 已占用端口：落地监听 + 其他订阅的转发 + 本订阅在新勾选内的转发。
	// 本订阅在新勾选之外的转发会被删掉，它们的端口可以复用。
	used := s.usedListenPorts()
	for _, f := range s.cfg.UserForwards {
		if f.Key == key && !want[f.LandingAddr] {
			delete(used, f.ListenPort)
		}
	}
	// 预检：先算要新建几条转发，端口段不够就直接报错，避免建一半
	// 失败、留半截转发（调用方持 opMu，预检与分配之间不会被插队）。
	need := 0
	for _, l := range landings {
		if s.findUserForward(key, l.Landing) == nil {
			need++
		}
	}
	if need > 0 {
		start, end := s.userPortRange()
		free := 0
		for p := start; p <= end; p++ {
			if !used[p] {
				free++
			}
		}
		if free < need {
			return fmt.Errorf("用户端口段 %d–%d 只剩 %d 个空闲端口，需要 %d 个（该订阅勾选了 %d 个落地），请在设置里扩大端口段或删掉不用的订阅", start, end, free, need, len(landings))
		}
	}
	changed := false
	for _, l := range landings {
		f := s.findUserForward(key, l.Landing)
		if f == nil {
			port, err := s.allocateUserPort(used)
			if err != nil {
				return err
			}
			used[port] = true
			s.cfg.UserForwards = append(s.cfg.UserForwards, UserForward{
				Key: key, SubKind: subKind, SubID: subID, SubName: subName,
				Panel: "local", LandingAddr: l.Landing, ListenPort: port,
				LimitBytes: limitBytes, LimitMode: limitMode, ResetMode: resetMode,
				ResetDay: resetDay, NextResetAt: nextResetAt,
			})
			changed = true
			continue
		}
		// 已有：更新配额字段（限流改了就同步下去）；停用状态不动，
		// 恢复走 resume（不在这里自动恢复，避免改个上限就把已停用的放行）。
		if f.LimitBytes != limitBytes || f.LimitMode != limitMode || f.ResetMode != resetMode || f.ResetDay != resetDay || f.NextResetAt != nextResetAt {
			f.LimitBytes = limitBytes
			f.LimitMode = limitMode
			f.ResetMode = resetMode
			f.ResetDay = resetDay
			f.NextResetAt = nextResetAt
			changed = true
		}
	}
	// 不在勾选里的转发删掉
	var kept []UserForward
	for _, f := range s.cfg.UserForwards {
		if f.Key == key && !want[f.LandingAddr] {
			changed = true
			continue
		}
		kept = append(kept, f)
	}
	s.cfg.UserForwards = kept
	if changed {
		if err := s.saveConfig(); err != nil {
			return err
		}
		return s.applyUserForwards()
	}
	return nil
}

// removeUserForwards 删掉一个订阅在本面板上的全部转发（订阅删除、
// 限流取消时调用）：删记录、撤 endpoints、重启 realm。调用方须持 opMu。
func (s *Server) removeUserForwards(subKind, subID string) error {
	key := userSubKey(subKind, subID)
	var kept []UserForward
	removed := false
	for _, f := range s.cfg.UserForwards {
		if f.Key == key {
			removed = true
			continue
		}
		kept = append(kept, f)
	}
	if !removed {
		return nil
	}
	s.cfg.UserForwards = kept
	if err := s.saveConfig(); err != nil {
		return err
	}
	return s.applyUserForwards()
}

// renameUserForwardsLanding 落地改地址时调用：把转发记录的落地地址
// 从 old 迁到 new（只改记录、不动 config.toml，调用方负责重建端点）。
// 返回有没有迁到记录。
func (s *Server) renameUserForwardsLanding(oldAddr, newAddr string) bool {
	if oldAddr == newAddr {
		return false
	}
	renamed := false
	for i := range s.cfg.UserForwards {
		if s.cfg.UserForwards[i].LandingAddr == oldAddr {
			s.cfg.UserForwards[i].LandingAddr = newAddr
			renamed = true
		}
	}
	if renamed {
		_ = s.saveConfig()
	}
	return renamed
}

// dropUserForwardsForLanding 删掉某落地上的全部用户转发记录（落地删除时
// 调用，按地址删，编号前移也不影响）。只清 config.json 里的记录、不动
// config.toml 与 realm——调用方（删落地处理器）已按 remote 地址把该
// 落地的端点全删了并重启了 realm。返回有没有删掉记录。
func (s *Server) dropUserForwardsForLanding(landingAddr string) bool {
	var kept []UserForward
	removed := false
	for _, f := range s.cfg.UserForwards {
		if f.LandingAddr == landingAddr {
			removed = true
			continue
		}
		kept = append(kept, f)
	}
	if !removed {
		return false
	}
	s.cfg.UserForwards = kept
	_ = s.saveConfig()
	return true
}

// reconcileAllUserForwards 给所有开了限流的订阅补转发（落地新增后调用，
// 新落地要进全量订阅与勾选含它的订阅；调用方须持 opMu）。
func (s *Server) reconcileAllUserForwards() {
	for i := range s.cfg.SubUsers {
		u := &s.cfg.SubUsers[i]
		if u.TrafficLimitBytes <= 0 {
			continue
		}
		_ = s.reconcileUserForwards("subuser", u.ID, u.Name, u.Selection, u.TrafficLimitBytes, u.TrafficLimitMode, u.ResetMode, u.ResetDay, u.NextResetAt)
	}
	for i := range s.cfg.IndependentMergedSubs {
		ims := &s.cfg.IndependentMergedSubs[i]
		if ims.TrafficLimitBytes <= 0 {
			continue
		}
		_ = s.reconcileUserForwards("indmerged", ims.ID, ims.Name, ims.Selection, ims.TrafficLimitBytes, ims.TrafficLimitMode, ims.ResetMode, ims.ResetDay, ims.NextResetAt)
	}
}

// ---------- config.toml 里的用户 endpoints ----------

// ensureTomlNewline 保证 toml 内容以换行结尾再追加新段：按空行分段的
// remove 类函数 join 后不带尾换行，直接追加会让最后一段与新段之间
// 没有空行，下次解析时两段合并成一段、listen 取最后一个，保留段会
// 被误删（v1.3.25 复现：建第 2 个限流用户后共享 24443 段消失；
// 更新最后一个落地时同理）。
func ensureTomlNewline(b []byte) []byte {
	if len(b) > 0 && b[len(b)-1] != '\n' {
		return append(b, '\n')
	}
	return b
}

// removeUserEndpointsFromToml 从 config.toml 删掉监听端口在 ports 里的
// [[endpoints]] 段（只按监听端口认，不碰共享落地的段）。
func removeUserEndpointsFromToml(data []byte, ports map[int]bool) []byte {
	text := string(data)
	parts := strings.Split(text, "\n\n")
	var kept []string
	for _, seg := range parts {
		if !strings.Contains(seg, "[[endpoints]]") {
			kept = append(kept, seg)
			continue
		}
		listen := 0
		for _, line := range strings.Split(seg, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "listen = ") {
				v := strings.Trim(strings.TrimPrefix(line, "listen = "), "\"")
				if _, p, err := net.SplitHostPort(v); err == nil {
					listen, _ = strconv.Atoi(p)
				}
			}
		}
		if listen > 0 && ports[listen] {
			continue
		}
		kept = append(kept, seg)
	}
	return []byte(strings.Join(kept, "\n\n"))
}

// removeOrphanUserEndpoints 清掉 config.toml 里无主的按人转发段
// （v1.3.29，恢复后调用）：孤儿 = 监听端口在用户端口段内、不是共享
// 落地的段、也不在当前 UserForwards 的 ListenPort 集合内。applyUserForwards
// 与 reconcileUserForwards 都删不掉它们（删除集合只来自 UserForwards，
// 为空时删空；reconcile 只处理现存订阅自己的 Key），所以恢复后单独清。
// 只改文件不重启（调用方 applyImportPayload 末尾统一 restartRealm）。
// 返回清掉的段数。
func (s *Server) removeOrphanUserEndpoints() int {
	rc, _, err := s.readRelayConf()
	if err != nil || rc == nil {
		return 0
	}
	tomlData, err := s.readConfigToml()
	if err != nil {
		return 0
	}
	shared := map[int]bool{}
	for _, l := range rc.Landings {
		for _, p := range l.Ports {
			shared[p.Listen] = true
		}
	}
	start, end := s.userPortRange()
	owned := map[int]bool{}
	for _, f := range s.cfg.UserForwards {
		owned[f.ListenPort] = true
	}
	orphans := map[int]bool{}
	for _, seg := range strings.Split(string(tomlData), "\n\n") {
		if !strings.Contains(seg, "[[endpoints]]") {
			continue
		}
		listen := tomlEndpointListen(seg)
		if listen > 0 && listen >= start && listen <= end && !shared[listen] && !owned[listen] {
			orphans[listen] = true
		}
	}
	if len(orphans) == 0 {
		return 0
	}
	newToml := removeUserEndpointsFromToml(tomlData, orphans)
	if !strings.Contains(string(newToml), "[[endpoints]]") {
		newToml = append(ensureTomlNewline(newToml), []byte("\n[[endpoints]]\nlisten = \"127.0.0.1:9\"\nremote = \"127.0.0.1:9\"\n")...)
	}
	if string(newToml) == string(tomlData) {
		return 0
	}
	if err := s.writeConfigTomlAtomic(newToml); err != nil {
		return 0
	}
	return len(orphans)
}

// tomlEndpointListen 解析一个 [[endpoints]] 段的监听端口（与
// removeUserEndpointsFromToml 同一套解析口径）。
func tomlEndpointListen(seg string) int {
	for _, line := range strings.Split(seg, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "listen = ") {
			v := strings.Trim(strings.TrimPrefix(line, "listen = "), "\"")
			if _, p, err := net.SplitHostPort(v); err == nil {
				n, _ := strconv.Atoi(p)
				return n
			}
		}
	}
	return 0
}

// tomlHasUserEndpoints config.toml 里还有没有用户端口段（v1.4.4，
// applyUserForwards 的跳过判断用）：监听端口落在用户端口段内的段。
func tomlHasUserEndpoints(tomlData []byte, start, end int) bool {
	for _, seg := range strings.Split(string(tomlData), "\n\n") {
		if !strings.Contains(seg, "[[endpoints]]") {
			continue
		}
		if p := tomlEndpointListen(seg); p >= start && p <= end {
			return true
		}
	}
	return false
}

// applyUserForwards 按当前 UserForwards 重建 config.toml 里的用户
// endpoints：先删掉全部用户端口的段，再把已启用的加回去；有变化才
// 写文件并重启 realm。调用方须持 opMu。
// v1.4.4（修 2026-11-23 实锤的 bug）：管理面板上没有本地 relay，
// 读 /etc/realm/relay.conf 失败，恢复把错抛给用户、停用把错吞掉。
// 现在分三种情况：①无本地 relay（读 relay.conf 失败且本机无 relay，
// 管理面板模式、或 relay.conf 文件不存在）→ 跳过重建、不报错，
// 恢复／停用都不应因此失败；②没有任何用户转发、且 config.toml 里
// 也没有残留的用户端口段 → 跳过重建、不报错（removeUserForwards
// 删掉最后一条转发时若还有残留段，仍走重建清掉，不留僵尸段）；
// ③有 relay 但重建本身失败（写文件／重启失败）→ 仍返回错误，
// 调用方（恢复／手动停用）把它报给用户。
func (s *Server) applyUserForwards() error {
	rc, _, err := s.readRelayConf()
	if err != nil {
		if !s.managesLocalRelay() || os.IsNotExist(err) {
			return nil
		}
		return err
	}
	tomlData, err := s.readConfigToml()
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	start, end := s.userPortRange()
	if len(s.cfg.UserForwards) == 0 && !tomlHasUserEndpoints(tomlData, start, end) {
		return nil
	}
	ports := map[int]bool{}
	for _, f := range s.cfg.UserForwards {
		ports[f.ListenPort] = true
	}
	newToml := removeUserEndpointsFromToml(tomlData, ports)
	// 保留内容末尾补一个换行再追加（ensureTomlNewline）。
	newToml = ensureTomlNewline(newToml)
	// 加回已启用的转发
	byAddr := map[string]Landing{}
	for _, l := range rc.Landings {
		byAddr[l.Landing] = l
	}
	var add strings.Builder
	// v1.3.33：同端口 tcp+udp 两条 PortSpec 只写一段（与
	// appendEndpointsForLanding 同理：不带 network 字段的段按全局
	// use_udp 开关同时走 TCP/UDP，写两段一模一样的，第二段绑定必定失败）。
	seen := map[string]bool{}
	for _, f := range s.cfg.UserForwards {
		if f.Disabled {
			continue
		}
		l, ok := byAddr[f.LandingAddr]
		if !ok {
			continue
		}
		for _, p := range s.userForwardEndpoints(l, f.ListenPort) {
			k := strconv.Itoa(p.Listen) + ":" + l.Landing + ":" + strconv.Itoa(p.Remote)
			if seen[k] {
				continue
			}
			seen[k] = true
			add.WriteString(fmt.Sprintf("\n[[endpoints]]\nlisten = \"0.0.0.0:%d\"\nremote = \"%s:%d\"\n", p.Listen, l.Landing, p.Remote))
		}
	}
	newToml = append(newToml, []byte(add.String())...)
	// realm 无 endpoint 会 panic：一个不剩就留占位（与删落地同一路数）。
	if !strings.Contains(string(newToml), "[[endpoints]]") {
		newToml = append(newToml, []byte("\n[[endpoints]]\nlisten = \"127.0.0.1:9\"\nremote = \"127.0.0.1:9\"\n")...)
	}
	if string(newToml) == string(tomlData) {
		return nil
	}
	if err := s.writeConfigTomlAtomic(newToml); err != nil {
		return err
	}
	return s.restartRealm()
}

// ---------- 采样与执法 ----------

// userTrafficPortMultipliers 用户转发端口 → 有效倍率（v1.3.40，v1.3.43
// 改成落地倍率 × 中转倍率）：按转发所属落地的倍率取；relay.conf 读不到、
// 落地不存在时该端口缺项（调用方按 1 算）。
func (s *Server) userTrafficPortMultipliers() map[int]float64 {
	m := map[int]float64{}
	rc, _, err := s.readRelayConf()
	if err != nil || rc == nil {
		return m
	}
	byAddr := map[string]Landing{}
	for _, l := range rc.Landings {
		byAddr[l.Landing] = l
	}
	for _, f := range s.cfg.UserForwards {
		if l, ok := byAddr[f.LandingAddr]; ok {
			m[f.ListenPort] = s.effectiveLandingMultiplier(l)
		}
	}
	return m
}

// sampleUserTraffic 一次采样：读本机计数器，按用户端口分到各订阅
// 的累计里（一个订阅在多落地上的端口汇总到同一条记录）。管理面板
// 模式不跑（本地没有转发）。
func (s *Server) sampleUserTraffic() {
	if !s.managesLocalRelay() {
		return
	}
	if len(s.cfg.UserForwards) == 0 {
		return
	}
	counters, err := readTrafficCounters()
	if err != nil {
		s.setTrafficErr(err)
		return
	}
	s.setTrafficErr(nil)
	if len(counters) == 0 {
		return
	}
	// 端口 → 订阅 key（同一订阅多落地多端口汇总到一条记录）
	// v1.3.30：端口 → 转发记录；agent 在线的落地的转发不采样（方案 §4.5：
	// 同一落地、同一用户只认节点侧的数，A 的中转侧计数会 double-count，
	// 中转流量最终也进了落地 Xray、已含在 agent 推的数里）。没 agent
	// 的落地照常采样。
	portToForward := map[int]*UserForward{}
	for i := range s.cfg.UserForwards {
		portToForward[s.cfg.UserForwards[i].ListenPort] = &s.cfg.UserForwards[i]
	}
	perKey := map[string]map[string][2]int64{}
	perKeyMult := map[string]map[string]float64{}
	// 逐端口倍率（v1.3.40）：一个订阅可能跨多个倍率不同的落地，
	// 倍率按转发所属的落地取，增量时逐条乘（见 addDeltaScaled）。
	portMult := s.userTrafficPortMultipliers()
	for key, cur := range counters {
		proto, portStr, ok := strings.Cut(key, ":")
		if !ok {
			continue
		}
		port, err := strconv.Atoi(portStr)
		if err != nil {
			continue
		}
		fwd, ok := portToForward[port]
		if !ok {
			continue
		}
		// v1.4.84：看板中转列——全部转发端口都记（包括有 agent 的落地）：
		// 订阅账本里跳过有 agent 的落地是为不 double-count，看板的中转
		// 列是另一个维度，不进订阅账本，记了也不冲突。基线与倍率与
		// addDeltaScaled 同款（首见按 0 起算、逐端口倍率）。
		upD, downD := s.trafficDaily.addRelayCounter(key, fwd.LandingAddr, cur[0], cur[1], portMult[port], time.Now())
		// v1.4.84 本期补全：同步累加（用户，中转落地）本期分桶（与
		// rec 同口径、已乘倍率；有 agent 的落地也记——中转列是另一个
		// 维度，与直连列分开算，不 double-count）。
		if upD != 0 || downD != 0 {
			s.trafficDaily.addUserPeriod(fwd.Key, "relay:"+fwd.LandingAddr, s.userTraffic.periodIDOf(fwd.Key), upD, downD)
		}
		if s.nodeAgentLive(fwd.LandingAddr) {
			continue
		}
		subKey := fwd.Key
		_ = proto
		if perKey[subKey] == nil {
			perKey[subKey] = map[string][2]int64{}
			perKeyMult[subKey] = map[string]float64{}
		}
		perKey[subKey][key] = cur
		if m, ok := portMult[port]; ok {
			perKeyMult[subKey][key] = m
		}
	}
	for key, per := range perKey {
		s.userTraffic.addDeltaScaled(key, per, perKeyMult[key])
	}
}

// routeRelayPeriodUserKey 路由采样在本期分桶里的用户键（v1.4.88，方向 A）：
// 不是真实订阅——路由端口是全部用户的混合流量，分不到各订阅。
// routeRelayPeriodID 路由本期分桶的周期号：自然月 YYYYMM，到月自动翻桶
// （addUserPeriod 的 PeriodID 不一致即清零重攒；mergeUserPeriod 新周期
// 替换旧桶）。看板节点中转本期＝各订阅中转桶之和＋路由桶（自然月）；
// h195 已写明这句。
const routeRelayPeriodUserKey = "route"

func routeRelayPeriodID(now time.Time) int {
	return now.Year()*100 + int(now.Month())
}

// findRouteTargetNode 按路由找目标节点：先按 RemoteNodeID，找不到再按
// RemoteAddr 匹配节点地址（C 方案允许只填远端 IP:端口建路由，
// RemoteNodeID 可能为 0）。
func findRouteTargetNode(nodes []*BackendNode, rt BackendRelayRoute) *BackendNode {
	if rt.RemoteNodeID != 0 {
		for _, n := range nodes {
			if n != nil && n.ID == rt.RemoteNodeID {
				return n
			}
		}
	}
	for _, n := range nodes {
		if n != nil && n.Address != "" && hostOf(n.Address) == hostOf(rt.RemoteAddr) {
			return n
		}
	}
	return nil
}

// sampleRelayRouteTraffic 中转路由端口采样（v1.4.88，方向 A）：读本机
// 防火墙计数，按路由监听端口读数，不走按人转发（后端节点名下从来
// 没有按人转发记录）。路由端口是全部用户的混合流量：不进订阅账本
// （限流账本由落地 agent 按 UUID 覆盖，重复计入会 double-count），
// 只喂看板中转列——relay 序列（今日／近 7 天／累计＋每日历史）与
// 本期分桶（路由键、自然月周期）。倍率按目标节点倍率 × 中转倍率，
// 与直连 effectiveBackendMultiplier 同口径。管理面板模式不跑
// （本地没有中转路由）。
func (s *Server) sampleRelayRouteTraffic() {
	if !s.managesLocalRelay() {
		return
	}
	s.nodes.mu.Lock()
	routes := append([]BackendRelayRoute{}, s.nodes.data.Routes...)
	nodes := append([]*BackendNode{}, s.nodes.data.Nodes...)
	s.nodes.mu.Unlock()
	enabled := false
	for _, rt := range routes {
		if rt.Enabled {
			enabled = true
			break
		}
	}
	if !enabled {
		return
	}
	counters, err := readTrafficCounters()
	if err != nil {
		s.setTrafficErr(err)
		return
	}
	s.setTrafficErr(nil)
	if len(counters) == 0 {
		return
	}
	now := time.Now()
	for _, rt := range routes {
		if !rt.Enabled {
			continue
		}
		port := listenPortOf(rt.ListenAddr)
		if port <= 0 {
			continue
		}
		proto := "tcp"
		if routeIsUDP(rt) {
			proto = "udp"
		}
		cur, ok := counters[proto+":"+strconv.Itoa(port)]
		if !ok {
			continue
		}
		if rt.RemoteAddr == "" || rt.RemotePort <= 0 {
			continue
		}
		target := rt.RemoteAddr + ":" + strconv.Itoa(rt.RemotePort)
		mult := s.relayMultiplier()
		if n := findRouteTargetNode(nodes, rt); n != nil {
			mult = s.effectiveBackendMultiplier(n)
		}
		upD, downD := s.trafficDaily.addRelayCounter(proto+":"+strconv.Itoa(port), target, cur[0], cur[1], mult, now)
		if upD != 0 || downD != 0 {
			s.trafficDaily.addUserPeriod(routeRelayPeriodUserKey, "relay:"+target, routeRelayPeriodID(now), upD, downD)
		}
	}
}

// rollUserPeriods 检查所有开了限流的订阅（monthly 模式）：到了
// NextResetAt 就翻周期（本期用量清零、周期号 +1、算下一次、清掉
// 80%/100% 提醒标志）。翻周期 = 新周期开始：之前因超量停用的也一
// 并恢复（新周期有新额度），转发在函数末尾统一加回去。
// 返回有没有翻过周期（翻过要存配置）。
// 调用方在 trafficLoop 里调，不持 opMu（只改内存里的用量与配置
// 字段，存配置时 saveConfig 本身是原子写；恢复转发要重启 realm
// 时自己加锁）。
func (s *Server) rollUserPeriods(now time.Time) bool {
	changed := false
	needApply := false
	// resumed 本次翻周期后用户记录已不再停用（没停过、或刚因流量恢复）：
	// 只有这些用户的本地转发才跟着恢复；"both" 降级成 "expired"、"expired"、
	// "手动停用"的转发保持停用（v1.4.91；原来只看 rolled 就清，会把手动
	// 停用和到期停用的用户转发也放开）。
	resumed := map[string]bool{}
	roll := func(limitMode, resetMode string, resetDay int, nextResetAt *string, disabled *bool, disabledReason *string) bool {
		if limitMode != "monthly" || *nextResetAt == "" {
			return false
		}
		next, err := time.Parse(time.RFC3339, *nextResetAt)
		if err != nil {
			return false
		}
		if now.Before(next) {
			return false
		}
		*nextResetAt = nextResetOccurrence(resetDayForMode(resetMode, resetDay, next), now).Format(time.RFC3339)
		if *disabled {
			switch *disabledReason {
			case "traffic":
				*disabled = false
				*disabledReason = ""
				needApply = true
			case "both":
				// v1.4.91：流量周期翻了，流量原因消除；到期原因还在，
				// 降级成 "expired"、保持停用（转发也不恢复，见 1298）。
				*disabledReason = "expired"
			}
		}
		return true
	}
	for i := range s.cfg.SubUsers {
		u := &s.cfg.SubUsers[i]
		if u.TrafficLimitBytes <= 0 {
			continue
		}
		if roll(u.TrafficLimitMode, u.ResetMode, u.ResetDay, &u.NextResetAt, &u.Disabled, &u.DisabledReason) {
			key := userSubKey("subuser", u.ID)
			resumed[key] = !u.Disabled
			rec := s.userTraffic.get(key)
			s.userTraffic.mu.Lock()
			rec.UpPeriod, rec.DownPeriod = 0, 0
			rec.PeriodID++
			s.userTraffic.saveLocked()
			// v1.4.84 本期补全：本期分桶同步清掉，自新周期重攒。
			if s.userTraffic.daily != nil {
				s.userTraffic.daily.clearUserPeriod(key)
			}
			s.userTraffic.mu.Unlock()
			u.TrafficWarned80, u.TrafficWarned100 = false, false
			u.LastResetAt = now.Format(time.RFC3339)
			changed = true
		}
	}
	for i := range s.cfg.IndependentMergedSubs {
		ims := &s.cfg.IndependentMergedSubs[i]
		if ims.TrafficLimitBytes <= 0 {
			continue
		}
		if roll(ims.TrafficLimitMode, ims.ResetMode, ims.ResetDay, &ims.NextResetAt, &ims.Disabled, &ims.DisabledReason) {
			key := indMergedSubKey(ims.ID)
			resumed[key] = !ims.Disabled
			rec := s.userTraffic.get(key)
			s.userTraffic.mu.Lock()
			rec.UpPeriod, rec.DownPeriod = 0, 0
			rec.PeriodID++
			s.userTraffic.saveLocked()
			// v1.4.84 本期补全：本期分桶同步清掉，自新周期重攒。
			if s.userTraffic.daily != nil {
				s.userTraffic.daily.clearUserPeriod(key)
			}
			s.userTraffic.mu.Unlock()
			ims.TrafficWarned80, ims.TrafficWarned100 = false, false
			ims.LastResetAt = now.Format(time.RFC3339)
			changed = true
		}
	}
	// 远程面板上的转发（本面板没有对应的订阅记录，配额是管理面板下
	// 发来的）：按转发自己的 NextResetAt 翻周期。没有这一步，远程
	// 面板上被停用的转发在新周期开始后永远恢复不了（管理面板离线
	// 时尤其如此）。NextResetAt 用转发自己的 ResetMode/ResetDay
	// 往后推，与管理面板算出来的是一致的（NextResetAt 一定落在重置
	// 日上，所以 anniversary 取它的日就是重置日）。
	remoteKeys := map[string]bool{}
	for _, f := range s.cfg.UserForwards {
		if f.LimitMode != "monthly" || f.NextResetAt == "" {
			continue
		}
		if f.SubKind == "subuser" && findSubUserByID(s.cfg.SubUsers, f.SubID) != nil {
			continue
		}
		if f.SubKind == "indmerged" && findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, f.SubID) != nil {
			continue
		}
		remoteKeys[f.Key] = true
	}
	for key := range remoteKeys {
		var rf *UserForward
		for i := range s.cfg.UserForwards {
			if s.cfg.UserForwards[i].Key == key {
				rf = &s.cfg.UserForwards[i]
				break
			}
		}
		if rf == nil {
			continue
		}
		next, err := time.Parse(time.RFC3339, rf.NextResetAt)
		if err != nil || now.Before(next) {
			continue
		}
		newNext := nextResetOccurrence(resetDayForMode(rf.ResetMode, rf.ResetDay, next), now).Format(time.RFC3339)
		for i := range s.cfg.UserForwards {
			if s.cfg.UserForwards[i].Key == key {
				s.cfg.UserForwards[i].NextResetAt = newNext
				// v1.4.91：这里保持翻周期就清停用。远程面板上的转发没有
				// 对应的订阅记录，原因只存在管理面板的用户记录上，远程
				// 面板无法做原因感知；管理面板的到期巡检
				// （enforceUserExpiry）每分钟会重申停用，转发被放开后
				// 1 分钟内会被重新停用。直接路径不受影响（agent 按用户
				// 记录的 Disabled 走）。
				if s.cfg.UserForwards[i].Disabled {
					s.cfg.UserForwards[i].Disabled = false
					needApply = true
				}
			}
		}
		rec := s.userTraffic.get(key)
		s.userTraffic.mu.Lock()
		rec.UpPeriod, rec.DownPeriod = 0, 0
		rec.PeriodID++
		s.userTraffic.saveLocked()
		// v1.4.84 本期补全：本期分桶同步清掉，自新周期重攒。
		if s.userTraffic.daily != nil {
			s.userTraffic.daily.clearUserPeriod(key)
		}
		s.userTraffic.mu.Unlock()
		changed = true
	}
	if changed {
		// 转发记录上的 NextResetAt 跟着订阅走（远程面板靠它离线执法）；
		// 翻了周期且用户已完全恢复的订阅，转发上的停用标志也清掉。
		// v1.4.91：只看 resumed（原来只看 rolled 就清，会把到期停用和
		// 手动停用的用户转发也放开）。
		for i := range s.cfg.UserForwards {
			f := &s.cfg.UserForwards[i]
			if u := findSubUserByID(s.cfg.SubUsers, f.SubID); u != nil && f.SubKind == "subuser" {
				f.NextResetAt = u.NextResetAt
			}
			if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, f.SubID); ims != nil && f.SubKind == "indmerged" {
				f.NextResetAt = ims.NextResetAt
			}
			if resumed[f.Key] && f.Disabled {
				f.Disabled = false
			}
		}
		_ = s.saveConfig()
	}
	if needApply {
		s.opMu.Lock()
		_ = s.applyUserForwards()
		s.opMu.Unlock()
	}
	return changed
}

func findSubUserByID(users []SubUser, id string) *SubUser {
	for i := range users {
		if users[i].ID == id {
			return &users[i]
		}
	}
	return nil
}

// userLimitForKey 取一个订阅的限流设置（本地订阅记录优先；远程面板上
// 只有转发记录时用转发上的）。返回 limit、mode、resetMode、resetDay、
// nextResetAt 与显示名。
func (s *Server) userLimitForKey(key string) (limit int64, mode, resetMode string, resetDay int, nextResetAt, name string, ok bool) {
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return 0, "", "", 0, "", "", false
	}
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil && u.TrafficLimitBytes > 0 {
			return u.TrafficLimitBytes, u.TrafficLimitMode, u.ResetMode, u.ResetDay, u.NextResetAt, u.Name, true
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil && ims.TrafficLimitBytes > 0 {
			return ims.TrafficLimitBytes, ims.TrafficLimitMode, ims.ResetMode, ims.ResetDay, ims.NextResetAt, ims.Name, true
		}
	}
	// 远程面板：只有转发记录，用它上面的配额。
	for _, f := range s.cfg.UserForwards {
		if f.Key == key && f.LimitBytes > 0 {
			return f.LimitBytes, f.LimitMode, f.ResetMode, f.ResetDay, f.NextResetAt, f.SubName, true
		}
	}
	return 0, "", "", 0, "", "", false
}

// enforceUserTrafficLimits 每分钟跑一次（trafficLoop 里，采样之后）：
// 先翻周期，再按订阅算用量——80% 发 Telegram 提醒一次，100% 停用
// 该订阅的全部转发（撤 endpoints + 重启 realm，quota 已先一步断流）。
// 管理面板模式不跑（本地没有转发）。
func (s *Server) enforceUserTrafficLimits() {
	if !s.managesLocalRelay() {
		return
	}
	if len(s.cfg.UserForwards) == 0 {
		return
	}
	s.rollUserPeriods(time.Now())
	// 去重：一个订阅多条转发只算一次
	seen := map[string]bool{}
	for _, f := range s.cfg.UserForwards {
		key := f.Key
		if seen[key] {
			continue
		}
		seen[key] = true
		limit, mode, _, _, _, name, ok := s.userLimitForKey(key)
		if !ok || limit <= 0 {
			continue
		}
		rec := s.userTraffic.get(key)
		used := userTrafficUsed(rec, mode)
		pct := float64(used) / float64(limit) * 100
		display := name
		if display == "" {
			display = key
		}
		if pct >= 80 && !s.userWarned80(key) {
			s.sendTelegram("流量提醒：订阅 " + display + " 流量已用 " + formatPct(pct) + "%")
			s.setUserWarned80(key, true)
		}
		if userOverLimit(rec, limit, mode) {
			s.disableUserForwards(key, "traffic")
			s.sendTelegram("流量用完：订阅 " + display + " 已自动停用（流量上限），续量后恢复")
			s.setUserWarned100(key, true)
		}
	}
	// quota 由同节拍跑的落地 enforceTrafficLimits 末尾统一重建
	// （ensureTrafficChains 里已含用户端口的 quota 规则），这里不
	// 再单独重建，避免一分钟内刷两次链。
}

// enforceUserExpiry 订阅用户到期自动停用（v1.4.91）：每分钟跑一次
// （trafficLoop 里，enforceBackendNodeTrafficLimits 之后、
// managesLocalRelay 门控之前——管理面板模式也要跑，订阅用户在管理面板上）。
// 到期日当天仍可用、次日失效（复用 subExpired，与拉订阅 410 同一边界）。
// 停用走现有停用状态机（原因 "expired"）：本地调 disableUserForwards，
// 带远程落地的调 disableCentralUser（远程面板同样停用）。
// 已停用的用户每分钟重申一次停用入口（本地幂等无操作；带远程落地的
// 重发一遍下发，让失联后回来的远程面板在一个周期内补上——与超量时
// enforceCentralUserTraffic 每分钟重发同款做法）。Telegram 与审计只在
// 状态迁移时发（新停用、或 "traffic" 升级成 "both"），重申时不发。
func (s *Server) enforceUserExpiry(now time.Time) {
	disable := func(key, name string, sel []SubSelection, notify bool) {
		display := name
		if display == "" {
			display = key
		}
		if hasRemoteSelection(sel) {
			if t, ok := s.centralUserTargetForKey(key); ok {
				s.disableCentralUser(t, "expired")
			} else {
				s.disableUserForwards(key, "expired")
			}
		} else {
			s.disableUserForwards(key, "expired")
		}
		if notify {
			s.sendTelegram("订阅到期：订阅 " + display + " 已自动停用（到期），续期后恢复")
		}
	}
	for i := range s.cfg.SubUsers {
		u := &s.cfg.SubUsers[i]
		if !subExpired(u.ExpiresAt, now) {
			continue
		}
		key := userSubKey("subuser", u.ID)
		switch s.userDisabledReason(key) {
		case "", "traffic":
			// 新停用，或 "traffic" 升级成 "both"：到期事件是新信息，发提醒。
			disable(key, u.Name, u.Selection, true)
		default:
			// 已停用（"expired"／"both"／"手动停用"）：幂等重申，不发提醒。
			disable(key, u.Name, u.Selection, false)
		}
	}
	for i := range s.cfg.IndependentMergedSubs {
		ims := &s.cfg.IndependentMergedSubs[i]
		if !subExpired(ims.ExpiresAt, now) {
			continue
		}
		key := indMergedSubKey(ims.ID)
		switch s.userDisabledReason(key) {
		case "", "traffic":
			disable(key, ims.Name, ims.Selection, true)
		default:
			disable(key, ims.Name, ims.Selection, false)
		}
	}
}

// userWarned80 / userWarned100 提醒去重标志（存在订阅记录上）。
func (s *Server) userWarned80(key string) bool {
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return false
	}
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil {
			return u.TrafficWarned80
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil {
			return ims.TrafficWarned80
		}
	}
	return false
}

func (s *Server) userWarned100(key string) bool {
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return false
	}
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil {
			return u.TrafficWarned100
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil {
			return ims.TrafficWarned100
		}
	}
	return false
}

func (s *Server) setUserWarned80(key string, v bool) {
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return
	}
	changed := false
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil {
			u.TrafficWarned80 = v
			changed = true
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil {
			ims.TrafficWarned80 = v
			changed = true
		}
	}
	if changed {
		_ = s.saveConfig()
	}
}

func (s *Server) setUserWarned100(key string, v bool) {
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return
	}
	changed := false
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil {
			u.TrafficWarned100 = v
			changed = true
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil {
			ims.TrafficWarned100 = v
			changed = true
		}
	}
	if changed {
		_ = s.saveConfig()
	}
}

// disableUserForwards 停用一个订阅的全部转发（超量/到期）：把 endpoints
// 从 config.toml 撤掉并重启 realm，同时把订阅与转发记成已停用。
// 自己加 opMu（与 disableLanding 同一套路），不要在已持锁的调用链里调。
func (s *Server) disableUserForwards(key, reason string) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.disableUserForwardsLocked(key, reason)
}

// disableUserForwardsLocked 同上，不加锁（调用方已持 opMu）。
// 审计标题固定写“自动停用订阅”：手动停用走 disableUserForwardsManual。
// 后台调用方没人可报错，重建错误这里吞掉（手动停用走
// disableUserForwardsManual，会把错误透传给接口）。
func (s *Server) disableUserForwardsLocked(key, reason string) {
	if changed, _ := s.applyDisableUserForwardsLocked(key, reason); changed {
		s.audit("system", "自动停用订阅", key, "成功", "原因："+reason)
	}
}

// disableUserForwardsManual 手动停用一条订阅（v1.4.3）：管理员在用户行上
// 点“停用”。与自动停用共用同一套状态机（applyDisableUserForwardsLocked），
// 只审计标题与操作人不同；已停用时幂等（apply 返回 false，不重复审计）。
// v1.4.4：返回重建错误——停用状态（Disabled 标记＋节点 bump）已落盘，
// 但有 relay 且重建失败时（写文件／重启失败）调用方要把错误报给用户，
// 而不是报“成功”（无 relay 时 applyUserForwards 返回 nil，不报错）。
// 自己加 opMu，不要在已持锁的调用链里调。
func (s *Server) disableUserForwardsManual(key, actor string) (bool, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	changed, err := s.applyDisableUserForwardsLocked(key, "手动停用")
	if !changed {
		return false, nil
	}
	s.audit(actor, "手动停用订阅", key, "成功", "原因：手动停用")
	return true, err
}

// upgradeDisabledReason 停用原因升级（v1.4.91）：已因流量停用的又到期、
// 或已因到期停用的流量又到 100%，原因合成 "both"。已是 "both" 或原因
// 相同的不动；"手动停用" 不参与合成（管理员手动停用的，自动原因不改写它）。
func upgradeDisabledReason(cur *string, newReason string) bool {
	if *cur == "both" || *cur == newReason {
		return false
	}
	if (*cur == "traffic" && newReason == "expired") || (*cur == "expired" && newReason == "traffic") {
		*cur = "both"
		return true
	}
	return false
}

// applyDisableUserForwardsLocked 停用的状态机（不审计）：把订阅与转发记成
// 已停用、保存、撤 endpoints、bump 已指派该用户的节点。返回是否真改了
// 东西（已停用时返回 false，调用方据此决定要不要记审计）与重建错误。
// v1.4.4：停用状态先落盘、节点先 bump，重建错误单独返回——调用方按
// 需决定报不报错；无 relay 时 applyUserForwards 返回 nil，不报错。
// v1.4.91：已停用的用户再因另一个原因停用时，原因升级成 "both"
// （只改原因＋落盘，不 bump、不重建转发——已停用，节点早已拿掉这个人）。
func (s *Server) applyDisableUserForwardsLocked(key, reason string) (bool, error) {
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return false, nil
	}
	changed := false
	reasonUpgraded := false
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil {
			if !u.Disabled {
				u.Disabled = true
				u.DisabledReason = reason
				changed = true
			} else if upgradeDisabledReason(&u.DisabledReason, reason) {
				reasonUpgraded = true
			}
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil {
			if !ims.Disabled {
				ims.Disabled = true
				ims.DisabledReason = reason
				changed = true
			} else if upgradeDisabledReason(&ims.DisabledReason, reason) {
				reasonUpgraded = true
			}
		}
	}
	for i := range s.cfg.UserForwards {
		if s.cfg.UserForwards[i].Key == key && !s.cfg.UserForwards[i].Disabled {
			s.cfg.UserForwards[i].Disabled = true
			changed = true
		}
	}
	if reasonUpgraded && !changed {
		// 纯原因升级：只落盘。返回 true，让 wrapper 记一条“自动停用订阅”
		// 审计（原因写新原因，记录的是新到的那个停用事件本身）。
		_ = s.saveConfig()
		return true, nil
	}
	if !changed {
		return false, nil
	}
	_ = s.saveConfig()
	err := s.applyUserForwards()
	// 切片 3：停用会改变节点上的有效用户集合，bump 已指派该用户的
	// 节点，agent 60 秒内拉到新用户列表（旧 UUID 新连接被拒）。
	s.bumpBackendNodesForUserLocked(key)
	return true, err
}

// userDisabledReason 取一条订阅当前的停用原因（"" = 未停用或不存在）。
func (s *Server) userDisabledReason(key string) string {
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return ""
	}
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil {
			return u.DisabledReason
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil {
			return ims.DisabledReason
		}
	}
	return ""
}

// userExpiresAtForKey 一条订阅的到期时间（"" = 永不过期或不存在）。
// v1.4.91：resumeSub 的到期门用。
func (s *Server) userExpiresAtForKey(key string) string {
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return ""
	}
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil {
			return u.ExpiresAt
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil {
			return ims.ExpiresAt
		}
	}
	return ""
}

// userUsageSummary 给列表行用的用量摘要：used 是按模式算的已用字节
// （monthly 用本期，total 用累计），limit 是上限字节；ok 表示本面板
// 上有该订阅的用量记录（没有时列表不显示用量，只显示上限）。
// v1.3.27：带远程落地的订阅以聚合缓存（本地+远程之和）为准——
// 管理面板上 enforceUserTrafficLimits 每分钟会对每条限流转发调
// get()，远程专属转发也在本机建出一条全 0 的空壳记录；旧的本地
// 优先会把空壳当成真 0 直接返回，中央缓存永远查不到，远程用量
// 再多列表也显示 0 B。本机落地订阅不在聚合目标里（无缓存条目），
// 仍走本地记录，不受影响。
func (s *Server) userUsageSummary(key string, limitBytes int64, limitMode string) (used, limit int64, ok bool) {
	if limitBytes <= 0 {
		return 0, 0, false
	}
	s.centralUserUsageMu.Lock()
	cu := s.centralUserUsage[key]
	s.centralUserUsageMu.Unlock()
	if cu != nil {
		if limitMode == "monthly" {
			return cu.UpPeriod + cu.DownPeriod, limitBytes, true
		}
		return cu.UpTotal + cu.DownTotal, limitBytes, true
	}
	up, down, upPeriod, downPeriod, has := s.userTraffic.totals(key)
	if has {
		if limitMode == "monthly" {
			return upPeriod + downPeriod, limitBytes, true
		}
		return up + down, limitBytes, true
	}
	return 0, limitBytes, false
}

// userLimitVersionWarn 限流的远程版本警告（v1.3.27）：订阅开了限流但勾选
// 里有远程面板版本低于 1.3.25 时，转发下发会被版本门拦住、走共享端口
// 不限流，创建/编辑时的瞬时警告一闪而过，列表行里要常驻提示。空 = 没问题。
func (s *Server) userLimitVersionWarn(sel []SubSelection) string {
	for _, e := range sel {
		if e.Panel == "local" || e.Panel == "" {
			continue
		}
		if ok, msg := s.remoteVersionOK(e.Panel, "1.3.25"); !ok {
			rem := s.remoteByID(e.Panel)
			name := e.Panel
			if rem != nil {
				name = rem.Name
			}
			return "远程面板 " + name + " " + msg + "，限流不生效（走共享端口）"
		}
	}
	return ""
}

// userTrafficWarnFor 该订阅的流量采样失败提示（v1.3.27）：勾选里有本机
// 落地（或空勾选 = 全部本机落地）时看本机采样错误，否则看聚合缓存里
// 的远程采样错误；都没有返回 ""。有它时列表用量不可信（可能是 0），
// 要在行里提示，而不是让用户对着 0 B 干着急。
func (s *Server) userTrafficWarnFor(key string, sel []SubSelection) string {
	hasLocal := len(sel) == 0
	for _, e := range sel {
		if e.Panel == "local" {
			hasLocal = true
			break
		}
	}
	if hasLocal {
		if terr := s.trafficErr(); terr != "" {
			return terr
		}
	}
	s.centralUserUsageMu.Lock()
	defer s.centralUserUsageMu.Unlock()
	if cu := s.centralUserUsage[key]; cu != nil {
		return cu.TrafficError
	}
	return ""
}

// syncUserForwardsWarning 创建/编辑订阅后调：先核对本机转发，再同步
// 到勾选里的各远程面板，返回警告文案（空 = 全成功）。本机转发失败
// 时远程照常同步（两边端口段独立），警告里分开写。
// 注意：本机核对持 opMu（要动 config.toml 与 realm），远程同步不持
// （只改 config.json 里的远程转发记录 + 调网络，持锁会把一次 15 秒
// 的远程调用变成全面板写锁）；与本地核对的并发写 config.json 竞争
// 是订阅处理器本来就有的（它们不拿 opMu），丢一条转发记录时下次
// 保存会重新对上，是自愈的。
func (s *Server) syncUserForwardsWarning(kind, id, name string, sel []SubSelection, limitBytes int64, limitMode, resetMode string, resetDay int, nextResetAt string) string {
	if limitBytes <= 0 {
		return ""
	}
	var warnings []string
	s.opMu.Lock()
	recErr := s.reconcileUserForwards(kind, id, name, sel, limitBytes, limitMode, resetMode, resetDay, nextResetAt)
	s.opMu.Unlock()
	if recErr != nil {
		warnings = append(warnings, "本机转发没建起来："+recErr.Error())
	}
	warnings = append(warnings, s.syncUserForwardsToRemotes(userSubKey(kind, id), name, sel, limitBytes, limitMode, resetMode, resetDay, nextResetAt)...)
	if len(warnings) == 0 {
		return ""
	}
	return "订阅已保存，但" + strings.Join(warnings, "；") + "。没建起来的那部分暂时走共享端口、不限流，请处理后重新保存一次。"
}

// clearDisabledCauseOnRecord 对一条订阅记录清掉其中一个停用原因：
// sole 是 cause → 全清（Disabled=false、原因=""），返回 true；
// "both" → 降级成 other、保持停用，返回 false；未停用、原因是另一个或
// "手动停用" → 不动，返回 false。清 "traffic" 原因时一并清
// TrafficWarned100（流量事件结束了，下次到 100% 还能再提醒）；清
// "expired" 时不碰它（流量状态与到期无关）。
func clearDisabledCauseOnRecord(disabled *bool, reason *string, warned100 *bool, cause, other string) bool {
	if !*disabled {
		return false
	}
	if *reason == cause {
		*disabled = false
		*reason = ""
		if cause == "traffic" {
			*warned100 = false
		}
		return true
	}
	if *reason == "both" {
		*reason = other
		if cause == "traffic" {
			*warned100 = false
		}
		return false
	}
	return false
}

// clearUserDisabled 清掉一个订阅停用的其中一个原因（v1.4.91，原因感知；
// 原来是全清）：原因 sole 是 cause 时完全恢复（清 Disabled/原因、清转发
// 停用、bump 节点），返回 true；原因是 "both" 时降级成另一个原因、保持
// 停用（只改原因，不动转发、不 bump），返回 false；其它情况不动。
// 只改内存里的配置字段＋bump，保存与转发重建由调用方负责（原契约不变）。
// 调用方：maybeResumeUser（cause "traffic"，编辑调高上限）、
// maybeResumeExpiredUser（cause "expired"，编辑续期）。
func (s *Server) clearUserDisabled(key, cause string) bool {
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return false
	}
	other := "traffic"
	if cause == "traffic" {
		other = "expired"
	}
	resumed := false
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil {
			resumed = clearDisabledCauseOnRecord(&u.Disabled, &u.DisabledReason, &u.TrafficWarned100, cause, other)
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil {
			resumed = clearDisabledCauseOnRecord(&ims.Disabled, &ims.DisabledReason, &ims.TrafficWarned100, cause, other)
		}
	}
	if !resumed {
		return false
	}
	for i := range s.cfg.UserForwards {
		if s.cfg.UserForwards[i].Key == key {
			s.cfg.UserForwards[i].Disabled = false
		}
	}
	// 切片 3：停用解除同样改变节点上的有效用户集合，bump 已指派该用户的
	// 节点（调用方须持有 opMu；bump 自己拿 nodes.mu 落盘）。
	s.bumpBackendNodesForUserLocked(key)
	return true
}

// userDisabledForExpiry 一条订阅当前是否因到期停用（原因 "expired" 或
// "both"）。central 自动恢复分支用它做门：到期停用的不要恢复。
func (s *Server) userDisabledForExpiry(key string) bool {
	reason := s.userDisabledReason(key)
	if reason != "expired" && reason != "both" {
		return false
	}
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return false
	}
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil {
			return u.Disabled
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil {
			return ims.Disabled
		}
	}
	return false
}

// maybeResumeUser 编辑时调高上限后调用：如果该订阅之前因超量停用，
// 而新上限大于当前已用，就解除停用（订阅记录与转发记录都清），
// 让接下来的 reconcile 把 endpoints 加回去；仍超量就继续停用。
// 只改内存，保存与 reconcile 由调用方负责。
func (s *Server) maybeResumeUser(key string, limitBytes int64, limitMode string) bool {
	kind, id, found := strings.Cut(key, ":")
	if !found || limitBytes <= 0 {
		return false
	}
	disabled := false
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil {
			disabled = u.Disabled && u.DisabledReason == "traffic"
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil {
			disabled = ims.Disabled && ims.DisabledReason == "traffic"
		}
	}
	if !disabled {
		return false
	}
	rec := s.userTraffic.get(key)
	if userTrafficUsed(rec, limitMode) >= limitBytes {
		return false
	}
	return s.clearUserDisabled(key, "traffic")
}

// maybeResumeExpiredUser 续期后调用（v1.4.91）：编辑把 ExpiresAt 改到未来
// 日期后，之前因到期停用的恢复启用；"both" 降级成 "traffic"、保持停用；
// "traffic"／"手动停用" 不动。只改内存里的停用标志，保存与转发重建由
// 调用方负责（与 maybeResumeUser 同款契约）；返回是否完全恢复。
// 调用点在编辑处理器里 ExpiresAt 赋值之后、保存之前，只在改了到期时调。
func (s *Server) maybeResumeExpiredUser(key string) bool {
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return false
	}
	var expiresAt string
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil {
			expiresAt = u.ExpiresAt
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil {
			expiresAt = ims.ExpiresAt
		}
	}
	if subExpired(expiresAt, time.Now()) {
		return false
	}
	return s.clearUserDisabled(key, "expired")
}

// resumeUserForwards 恢复一个订阅的转发（续量/手动恢复）：清掉停用标志，
// 把 endpoints 加回去并重启 realm。自己加 opMu。
func (s *Server) resumeUserForwards(key string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	return s.resumeUserForwardsLocked(key)
}

// resumeUserForwardsLocked 同上，不加锁（调用方已持 opMu）。
func (s *Server) resumeUserForwardsLocked(key string) error {
	kind, id, found := strings.Cut(key, ":")
	if !found {
		return fmt.Errorf("订阅标识不对")
	}
	changed := false
	if kind == "subuser" {
		if u := findSubUserByID(s.cfg.SubUsers, id); u != nil && u.Disabled {
			u.Disabled = false
			u.DisabledReason = ""
			u.TrafficWarned100 = false
			changed = true
		}
	} else if kind == "indmerged" {
		if ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, id); ims != nil && ims.Disabled {
			ims.Disabled = false
			ims.DisabledReason = ""
			ims.TrafficWarned100 = false
			changed = true
		}
	}
	for i := range s.cfg.UserForwards {
		if s.cfg.UserForwards[i].Key == key && s.cfg.UserForwards[i].Disabled {
			s.cfg.UserForwards[i].Disabled = false
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if err := s.saveConfig(); err != nil {
		return err
	}
	// 切片 3：恢复会改变节点上的有效用户集合，bump 已指派该用户的节点。
	s.bumpBackendNodesForUserLocked(key)
	return s.applyUserForwards()
}

// ---------- 订阅内容改写与 userinfo ----------

// rewriteSubLinksForUser 把订阅里的中转节点链接改成该用户的端口：
// 名字以“-中转”结尾的才改（直连不动）；portByAddr 是落地地址 →
// 用户端口。链接的 host（中转地址）不动，只换端口。
func rewriteSubLinksForUser(links []subLink, portByAddr map[string]int) []subLink {
	if len(portByAddr) == 0 {
		return links
	}
	out := make([]subLink, len(links))
	copy(out, links)
	for i, l := range out {
		if !strings.HasSuffix(l.Name, "-中转") {
			continue
		}
		port, ok := portByAddr[l.LandingAddr]
		if !ok || port <= 0 {
			continue
		}
		out[i].Link = setLinkPort(l.Link, port)
	}
	return out
}

// subUserinfoHeaderForUser 给开了限流的订阅拼 subscription-userinfo：
// upload/download 是该订阅本面板上的用量（monthly 用本期，total 用
// 累计），total 是该订阅的流量上限，expire 取令牌到期与落地到期中
// 更早的。本面板上没有该订阅的用量记录时先看管理面板的聚合缓存
// （centralUserUsage，远程面板每 60 秒汇总上来的用量）；还没有用量
// 记录时也不返回空头——仍拼 total（上限）与 expire（令牌到期），只
// 是不含 upload/download（不编用量数据）。三项全无时才返回 ""。
// v1.3.27：以前没有用量记录就直接 return ""，管理面板模式下本机永远
// 没有用量记录，开了限流的订阅在小火箭里看不到上限与到期时间。
func (s *Server) subUserinfoHeaderForUser(key string, limitBytes int64, limitMode, tokenExpiry string, localIndices map[int]bool) string {
	// v1.3.27：带远程落地的订阅以聚合缓存（本地+远程之和）为准；
	// 本地可能只有一条全 0 的空壳记录（enforceUserTrafficLimits
	// 每分钟建的），本地优先会把它当成真 0，远程用量再多头里
	// 也是 upload=0; download=0。本机落地订阅无缓存条目，仍走本地。
	s.centralUserUsageMu.Lock()
	cu := s.centralUserUsage[key]
	s.centralUserUsageMu.Unlock()
	var up, down, upPeriod, downPeriod int64
	var ok bool
	if cu != nil {
		up, down, upPeriod, downPeriod = cu.UpTotal, cu.DownTotal, cu.UpPeriod, cu.DownPeriod
		ok = true
	} else {
		up, down, upPeriod, downPeriod, ok = s.userTraffic.totals(key)
	}
	var usedUp, usedDown int64
	if ok {
		if limitMode == "monthly" {
			usedUp, usedDown = upPeriod, downPeriod
		} else {
			usedUp, usedDown = up, down
		}
	}
	earliest := s.earliestExpiry(localIndices, tokenExpiry)
	var parts []string
	if ok {
		parts = append(parts, "upload="+strconv.FormatInt(usedUp, 10), "download="+strconv.FormatInt(usedDown, 10))
	}
	if limitBytes > 0 {
		parts = append(parts, "total="+strconv.FormatInt(limitBytes, 10))
	}
	if !earliest.IsZero() {
		parts = append(parts, "expire="+strconv.FormatInt(earliest.Unix(), 10))
	} else if len(parts) > 0 {
		// v1.4.24：头非空但无到期（永久订阅）时补 expire=0，否则小火箭
		// 解析失败、把整条头原样显示成 UPLOAD=...; DOWNLOAD=...; TOTAL=...；
		// 三项全无时 parts 为空、仍返回空串（不编数据口径不变）。
		parts = append(parts, "expire=0")
	}
	return strings.Join(parts, "; ")
}

// earliestExpiry 取令牌到期与指定落地到期里最早的那个（都没有返回零值）。
func (s *Server) earliestExpiry(localIndices map[int]bool, tokenExpiry string) time.Time {
	var earliest time.Time
	if tokenExpiry != "" {
		if t, err := time.Parse(time.RFC3339, tokenExpiry); err == nil {
			earliest = t
		}
	}
	rc, _, err := s.readRelayConf()
	if err != nil {
		return earliest
	}
	s.stateMu.Lock()
	exts := map[string]*LandingExt{}
	for k, v := range s.state.Landings {
		exts[k] = v
	}
	s.stateMu.Unlock()
	for _, l := range rc.Landings {
		if localIndices != nil && !localIndices[l.Index] {
			continue
		}
		if ext := exts[l.Landing]; ext != nil && ext.Expiry != "" {
			if t, err := time.Parse(time.RFC3339, ext.Expiry); err == nil {
				if earliest.IsZero() || t.Before(earliest) {
					earliest = t
				}
			}
		}
	}
	return earliest
}
