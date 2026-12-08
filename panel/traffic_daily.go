package main

// ---------- 每日流量历史（v1.4.84，流量看板） ----------
//
// traffic_daily.json：按日记的流量历史，只记“日桶”，不记窗口、不记
// 采样基线（去重与基线仍由各路原有机制管）。三种日序列＋一种本期分桶：
//   - users：按订阅 key（subuser:su-… / indmerged:…），只记已完结
//     的日子；“今日”仍以 user_traffic.json 的 DayUp/DayDown 为准
//     （订阅表也在用，同一事实来源，不另起一本账）。日子翻页时
//     addBackendDelta / addAgentDelta 把完结的那天推进来。
//   - inbounds：按“节点 id:入站 tag”，今日桶＋已完结日子；入站总
//     量仍以 nodes.json 的 InboundTraffic 为准（累计，原始字节，
//     不乘倍率——与按人条目乘倍率不同，两边对不上是正常的）。
//   - relay：按中转落地地址（"IP:端口"，即转发 LandingAddr），今日
//     桶＋已完结日子＋累计总量；只在中转面板上由 sampleUserTraffic
//     喂（全部转发端口都记，包括有 agent 的落地——订阅账本里跳过
//     有 agent 的落地是为不 double-count，看板的中转列是另一个维
//     度，不进订阅账本，不冲突）。管理面板不直接喂 relay，由
//     syncRemoteForwardTraffic 每 60 秒从各远程面板拉
//     /api/v1/central/forward-traffic 合并进来（远程是权威，按日
//     期合并）。
//   - period（v1.4.84 本期补全）：按（用户，维度）记的本期分桶，
//     key 是 "用户key\x00维度"，维度是直连 "节点id:入站tag" 或中转
//     "relay:落地地址"；值是本期内的上下行（已乘倍率，与
//     rec.UpPeriod/DownPeriod 同口径——节点／入站的本期就是各用户
//     在这条节点／入站上的本期用量之和）。翻周期时清掉重攒（见
//     rollUserPeriods / addAgentDelta）；自本版上线起攒，不补历史。
//
// 7 天口径：近 7 个自然日（含今日），缺的日子按 0 算；历史自上线
// 日起攒（Started），未满 7 天时 dashboard 如实报 history_days < 7，
// 页面标“不完整”。序列只留近 30 天已完结日子（跟老落地 Daily 90 天
// 同款做法，这里取 30 天——看板只画 7 天，30 天够回溯）；超过 35 天
// 没动静的序列在保存时清掉，文件不无限长。

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// trafficDailyKeepDays 已完结日子最多留多少天。
const trafficDailyKeepDays = 30

// trafficDailyPruneAfter 序列超过多少天没动静就清掉。
const trafficDailyPruneAfter = 35 * 24 * time.Hour

// dailySeries 一条序列的按日账本：今日桶＋已完结日子（旧→新）。
// users 只用 Days（今日在 user_traffic.json 里）；inbounds／relay
// 今日桶与 Days 都用；relay 另有累计总量 TotalUp/TotalDown。
type dailySeries struct {
	DayKey    string        `json:"day_key"`
	DayUp     int64         `json:"day_up"`
	DayDown   int64         `json:"day_down"`
	Days      []dailyBucket `json:"days"`
	TotalUp   int64         `json:"total_up,omitempty"`
	TotalDown int64         `json:"total_down,omitempty"`
}

// periodBucket 一个（用户，维度）本期分桶：本期内的上下行（已乘倍率，
// 与 rec.UpPeriod/DownPeriod 同口径）；PeriodID 记它属于用户的第几
// 个周期，翻周期时按 PeriodID 对不上就清零重攒。分桶跟 rec 同生命
// 周期：翻周期清掉，用户删了就不再攒（残留分桶看板不读，量级不过
// 用户数×入站数，不会无限长）。
type periodBucket struct {
	PeriodID int   `json:"period_id"`
	Up       int64 `json:"up"`
	Down     int64 `json:"down"`
}

type trafficDailyData struct {
	Started   string                  `json:"started"`
	Users     map[string]*dailySeries `json:"users"`
	Inbounds  map[string]*dailySeries `json:"inbounds"`
	Relay     map[string]*dailySeries `json:"relay"`
	RelayLast map[string][2]int64     `json:"relay_last"`
	Period    map[string]*periodBucket `json:"period"`
}

type trafficDailyStore struct {
	mu   sync.Mutex
	path string
	data *trafficDailyData
}

func newTrafficDailyStore(path string) *trafficDailyStore {
	return &trafficDailyStore{path: path, data: &trafficDailyData{
		Users: map[string]*dailySeries{}, Inbounds: map[string]*dailySeries{},
		Relay: map[string]*dailySeries{}, RelayLast: map[string][2]int64{},
		Period: map[string]*periodBucket{},
	}}
}

func (d *trafficDailyStore) load() {
	b, err := os.ReadFile(d.path)
	if err != nil {
		return
	}
	var data trafficDailyData
	if json.Unmarshal(b, &data) != nil {
		return
	}
	if data.Users == nil {
		data.Users = map[string]*dailySeries{}
	}
	if data.Inbounds == nil {
		data.Inbounds = map[string]*dailySeries{}
	}
	if data.Relay == nil {
		data.Relay = map[string]*dailySeries{}
	}
	if data.RelayLast == nil {
		data.RelayLast = map[string][2]int64{}
	}
	if data.Period == nil {
		data.Period = map[string]*periodBucket{}
	}
	d.data = &data
}

func (d *trafficDailyStore) saveLocked() {
	d.pruneLocked(time.Now())
	b, _ := json.MarshalIndent(d.data, "", "  ")
	_ = writeFileAtomic(d.path, b, 0o600)
}

// pruneLocked 清掉超过 35 天没动静的序列（按序列最新日期算）。
func (d *trafficDailyStore) pruneLocked(now time.Time) {
	cutoff := now.Add(-trafficDailyPruneAfter).Format("2006-01-02")
	prune := func(m map[string]*dailySeries) {
		for k, s := range m {
			if s == nil {
				delete(m, k)
				continue
			}
			latest := s.DayKey
			if len(s.Days) > 0 && s.Days[len(s.Days)-1].Date > latest {
				latest = s.Days[len(s.Days)-1].Date
			}
			if latest != "" && latest < cutoff {
				delete(m, k)
			}
		}
	}
	prune(d.data.Users)
	prune(d.data.Inbounds)
	prune(d.data.Relay)
}

// snapshot 深拷贝一份数据（dashboard 计算用，不持锁）。
func (d *trafficDailyStore) snapshot() *trafficDailyData {
	d.mu.Lock()
	defer d.mu.Unlock()
	b, _ := json.Marshal(d.data)
	var out trafficDailyData
	if json.Unmarshal(b, &out) != nil {
		return &trafficDailyData{Users: map[string]*dailySeries{}, Inbounds: map[string]*dailySeries{}, Relay: map[string]*dailySeries{}}
	}
	if out.Users == nil {
		out.Users = map[string]*dailySeries{}
	}
	if out.Inbounds == nil {
		out.Inbounds = map[string]*dailySeries{}
	}
	if out.Relay == nil {
		out.Relay = map[string]*dailySeries{}
	}
	if out.Period == nil {
		out.Period = map[string]*periodBucket{}
	}
	return &out
}

func (d *trafficDailyStore) touchLocked(now time.Time) {
	if d.data.Started == "" {
		d.data.Started = now.Format("2006-01-02")
	}
}

// rollLocked 日子翻页：把完结的今日桶推进 Days（同日期只留一条），
// 今日桶清零。Days 只留近 30 天。
func rollDailySeriesLocked(s *dailySeries, today string) {
	if s.DayKey == "" {
		s.DayKey = today
		return
	}
	if s.DayKey == today {
		return
	}
	if s.DayUp != 0 || s.DayDown != 0 {
		pushDailyBucket(s, s.DayKey, s.DayUp, s.DayDown)
	}
	s.DayKey = today
	s.DayUp, s.DayDown = 0, 0
}

// pushDailyBucket 把一个已完结日子推进 Days（同日期覆盖，旧→新，留 30 天）。
func pushDailyBucket(s *dailySeries, date string, up, down int64) {
	for i := range s.Days {
		if s.Days[i].Date == date {
			s.Days[i].Up = up
			s.Days[i].Down = down
			return
		}
	}
	s.Days = append(s.Days, dailyBucket{Date: date, Up: up, Down: down})
	sort.Slice(s.Days, func(i, j int) bool { return s.Days[i].Date < s.Days[j].Date })
	if len(s.Days) > trafficDailyKeepDays {
		s.Days = s.Days[len(s.Days)-trafficDailyKeepDays:]
	}
}

func (d *trafficDailyStore) seriesLocked(m map[string]*dailySeries, key string) *dailySeries {
	s, ok := m[key]
	if !ok || s == nil {
		s = &dailySeries{}
		m[key] = s
	}
	return s
}

// pushUserDay 推进一个订阅已完结的日子（由 addBackendDelta /
// addAgentDelta 在日子翻页时调；今日仍在 user_traffic.json 里）。
func (d *trafficDailyStore) pushUserDay(key, date string, up, down int64) {
	if d == nil || key == "" || date == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.touchLocked(time.Now())
	s := d.seriesLocked(d.data.Users, key)
	pushDailyBucket(s, date, up, down)
	d.saveLocked()
}

// addInbound 累加一条入站今日流量（原始字节，不乘倍率，与
// InboundTraffic 同口径；由 handleNodeBackendTraffic 在入站总量
// 累加旁调）。
func (d *trafficDailyStore) addInbound(nodeID int64, tag string, up, down int64, now time.Time) {
	if d == nil || tag == "" || (up == 0 && down == 0) {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.touchLocked(now)
	today := now.Format("2006-01-02")
	key := inboundDailyKey(nodeID, tag)
	s := d.seriesLocked(d.data.Inbounds, key)
	rollDailySeriesLocked(s, today)
	s.DayUp += up
	s.DayDown += down
	d.saveLocked()
}

func inboundDailyKey(nodeID int64, tag string) string {
	return strconv.FormatInt(nodeID, 10) + ":" + tag
}

// addRelayCounter 中转端口计数器的一次采样：按“proto:port”基线算
// 增量（首见按 0 起算，与 addDeltaScaled 同款：计数器从 0 开始），
// 乘端口倍率后记到该落地地址的 relay 序列里。订阅账本的跳过逻辑
// （有 agent 的落地不采样）只管订阅账本，不管这里——看板的中转列
// 是另一个维度，不进订阅账本，不会 double-count。
func (d *trafficDailyStore) addRelayCounter(counterKey, landingAddr string, curUp, curDown int64, mult float64, now time.Time) (upDelta, downDelta int64) {
	if d == nil || counterKey == "" || landingAddr == "" {
		return 0, 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.touchLocked(now)
	if d.data.RelayLast == nil {
		d.data.RelayLast = map[string][2]int64{}
	}
	prev, seen := d.data.RelayLast[counterKey]
	if !seen {
		prev = [2]int64{0, 0}
	}
	upDelta = deltaCounter(prev[0], curUp)
	downDelta = deltaCounter(prev[1], curDown)
	d.data.RelayLast[counterKey] = [2]int64{curUp, curDown}
	m := normalizeTrafficMultiplier(mult)
	upDelta = int64(math.Round(float64(upDelta) * m))
	downDelta = int64(math.Round(float64(downDelta) * m))
	if upDelta == 0 && downDelta == 0 {
		return 0, 0
	}
	today := now.Format("2006-01-02")
	s := d.seriesLocked(d.data.Relay, landingAddr)
	rollDailySeriesLocked(s, today)
	s.DayUp += upDelta
	s.DayDown += downDelta
	s.TotalUp += upDelta
	s.TotalDown += downDelta
	d.saveLocked()
	return upDelta, downDelta
}

// resetRelayBaselines 清零中转端口采样基线（v1.4.88）：防火墙链被重建
// （计数器归零）后调用，与 trafficStore/userTrafficStore 的同款复位
// 一致；不清零的话下次采样读到的新计数小于旧基线，deltaCounter 会
// 当成计数器回绕返回 0，整整一分钟的中转流量就丢了——链每分钟重建
// 一次，不清零等于每隔一分钟丢一分钟。1.4.84 的按人采样一直有这个
// 隐患（RelayLast 从没人清过），方向 A 采样上线前补上。
func (d *trafficDailyStore) resetRelayBaselines() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.data.RelayLast == nil {
		return
	}
	for k := range d.data.RelayLast {
		d.data.RelayLast[k] = [2]int64{0, 0}
	}
	d.saveLocked()
}

// ---------- 本期分桶（v1.4.84 本期补全） ----------

// periodKey 本期分桶的 key："用户key\x00维度"，维度是直连
// "节点id:入站tag"（与 inboundDailyKey 同形）或中转 "relay:落地地址"。
func periodKey(userKey, dim string) string {
	return userKey + "\x00" + dim
}

// periodDimOf 拆分桶 key，返回维度（直连 "节点id:入站tag"、中转
// "relay:落地地址"）；形不对返回 ""。
func periodDimOf(key string) string {
	_, dim, ok := strings.Cut(key, "\x00")
	if !ok {
		return ""
	}
	return dim
}

// addUserPeriod 累加一个（用户，维度）本期分桶：增量已乘倍率，与
// rec.UpPeriod/DownPeriod 同口径；PeriodID 对不上（翻过周期）就清零
// 重攒。0 增量不写盘。调用方在采样路径上调（后端上报直连维、
// sampleUserTraffic 中转维）。
func (d *trafficDailyStore) addUserPeriod(userKey, dim string, periodID int, up, down int64) {
	if d == nil || userKey == "" || dim == "" || (up == 0 && down == 0) {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.touchLocked(time.Now())
	if d.data.Period == nil {
		d.data.Period = map[string]*periodBucket{}
	}
	key := periodKey(userKey, dim)
	b, ok := d.data.Period[key]
	if !ok || b == nil {
		b = &periodBucket{PeriodID: periodID}
		d.data.Period[key] = b
	} else if b.PeriodID != periodID {
		b.PeriodID = periodID
		b.Up, b.Down = 0, 0
	}
	b.Up += up
	b.Down += down
	d.saveLocked()
}

// clearUserPeriod 清掉某用户的全部本期分桶（周期翻转时调，与 rec 的
// 本期清零同步；分桶自新周期重攒）。
func (d *trafficDailyStore) clearUserPeriod(userKey string) {
	if d == nil || userKey == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.data.Period == nil {
		return
	}
	prefix := userKey + "\x00"
	changed := false
	for k := range d.data.Period {
		if strings.HasPrefix(k, prefix) {
			delete(d.data.Period, k)
			changed = true
		}
	}
	if changed {
		d.saveLocked()
	}
}

// mergeUserPeriod 合并一台远程面板发来的（用户，中转维度）本期分桶
// （远程是权威，与 mergeRelaySeries 同款）：PeriodID 更大就整桶替换，
// 相等取较大值（计数器只涨不跌，取大即最新），更小就留着本地的。
// 翻周期前后 60 秒内可能把远程翻前的值短暂合回来一次，下一次同步
// （远程也翻了）即纠正，与 relay 序列合并同款 race。
func (d *trafficDailyStore) mergeUserPeriod(userKey, dim string, periodID int, up, down int64) {
	if d == nil || userKey == "" || dim == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.touchLocked(time.Now())
	if d.data.Period == nil {
		d.data.Period = map[string]*periodBucket{}
	}
	key := periodKey(userKey, dim)
	b, ok := d.data.Period[key]
	if !ok || b == nil {
		d.data.Period[key] = &periodBucket{PeriodID: periodID, Up: up, Down: down}
		d.saveLocked()
		return
	}
	changed := false
	if periodID > b.PeriodID {
		b.PeriodID, b.Up, b.Down = periodID, up, down
		changed = true
	} else if periodID == b.PeriodID {
		if up > b.Up {
			b.Up = up
			changed = true
		}
		if down > b.Down {
			b.Down = down
			changed = true
		}
	}
	if changed {
		d.saveLocked()
	}
}

// mergeRelaySeries 合并一台远程面板发来的 relay 序列（远程是权威）：
// 今日桶与已完结日子按日期取较大值（计数器只涨不跌，取大即最新；
// 单台中转面板时就是远程的值）。多台中转面板同指一个落地时会少计，
// 见 1484-changes.md。
func (d *trafficDailyStore) mergeRelaySeries(landingAddr string, remote *dailySeries) {
	if d == nil || landingAddr == "" || remote == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.touchLocked(time.Now())
	s := d.seriesLocked(d.data.Relay, landingAddr)
	if remote.DayKey != "" {
		if s.DayKey == "" || remote.DayKey > s.DayKey {
			s.DayKey = remote.DayKey
			s.DayUp = remote.DayUp
			s.DayDown = remote.DayDown
		} else if remote.DayKey == s.DayKey {
			if remote.DayUp > s.DayUp {
				s.DayUp = remote.DayUp
			}
			if remote.DayDown > s.DayDown {
				s.DayDown = remote.DayDown
			}
		}
	}
	for _, b := range remote.Days {
		found := false
		for i := range s.Days {
			if s.Days[i].Date == b.Date {
				if b.Up > s.Days[i].Up {
					s.Days[i].Up = b.Up
				}
				if b.Down > s.Days[i].Down {
					s.Days[i].Down = b.Down
				}
				found = true
				break
			}
		}
		if !found {
			s.Days = append(s.Days, b)
		}
	}
	sort.Slice(s.Days, func(i, j int) bool { return s.Days[i].Date < s.Days[j].Date })
	if len(s.Days) > trafficDailyKeepDays {
		s.Days = s.Days[len(s.Days)-trafficDailyKeepDays:]
	}
	if remote.TotalUp > s.TotalUp {
		s.TotalUp = remote.TotalUp
	}
	if remote.TotalDown > s.TotalDown {
		s.TotalDown = remote.TotalDown
	}
	d.saveLocked()
}

// last7Days 取序列近 7 个自然日（含今日）的逐日上下行（旧→新，
// 缺的日子补 0）。todayUp/todayDown 是今日桶（users 序列没有今日
// 桶时调用方传 user_traffic.json 的 Day 值）。
func last7Days(s *dailySeries, today string, todayUp, todayDown int64) (dates []string, ups, downs []int64) {
	days := map[string][2]int64{}
	if s != nil {
		for _, b := range s.Days {
			days[b.Date] = [2]int64{b.Up, b.Down}
		}
	}
	t, err := time.Parse("2006-01-02", today)
	if err != nil {
		t = time.Now()
		today = t.Format("2006-01-02")
	}
	for i := 6; i >= 0; i-- {
		d := t.AddDate(0, 0, -i).Format("2006-01-02")
		dates = append(dates, d)
		if d == today {
			ups = append(ups, todayUp)
			downs = append(downs, todayDown)
		} else if v, ok := days[d]; ok {
			ups = append(ups, v[0])
			downs = append(downs, v[1])
		} else {
			ups = append(ups, 0)
			downs = append(downs, 0)
		}
	}
	return dates, ups, downs
}

// sumLast7 近 7 天合计（今日桶＋已完结日子里近 6 天）。
func sumLast7(s *dailySeries, today string, todayUp, todayDown int64) (up, down int64) {
	_, ups, downs := last7Days(s, today, todayUp, todayDown)
	for i := range ups {
		up += ups[i]
		down += downs[i]
	}
	return up, down
}
