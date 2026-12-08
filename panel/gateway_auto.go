package main

// ---------- 订阅网关定时自检（v1.4.74，⑤） ----------
// 手动“检测网关”已完整（handlers_gateway.go runGatewayChecks），但只
// 有人点按钮才跑、失败也不提醒。本版补上定时自动跑：后台每 15 分钟跑
// 一轮（走 Worker 验，不直连面板验——/m/ 教训：直连通不代表经 Worker
// 通），每次跑完：失败项发 Telegram＋记审计＋落盘最近一次结果（设置页
// “订阅网关”一节展示）；防刷屏照落地离线那套（evaluateLatency）：
// 同一条路持续失败每小时最多提醒一次，恢复时报一次恢复。
// 没配订阅对外域名时不跑（没东西可验）、不记结果、不告警。

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// gatewayAutoCheckInterval 定时自检间隔：15 分钟一轮（2026-12-04 拍板）。
const gatewayAutoCheckInterval = 15 * time.Minute

// gatewayLastCheck 最近一次网关检查结果（手动与自动共用一个落盘位；
// Auto 区分来源，前端按它显示“最近一次自动检查”还是“最近一次检查
// （手动）”）。checks 的形状与手动检测接口返回的逐条结果一致。
type gatewayLastCheck struct {
	CheckedAt string             `json:"checked_at"`
	AllOK     bool               `json:"all_ok"`
	Domain    string             `json:"domain"`
	Checks    []gatewayCheckItem `json:"checks"`
	Auto      bool               `json:"auto"`
}

// gatewayLastCheckStore 最近一次网关检查结果的落盘（PANEL_HOME/
// gateway_last_check.json，0600）。与 latency.json 同款 transient
// 结果，不进备份。
type gatewayLastCheckStore struct {
	mu   sync.Mutex
	path string
	data *gatewayLastCheck
}

func newGatewayLastCheckStore(path string) *gatewayLastCheckStore {
	return &gatewayLastCheckStore{path: path}
}

func (g *gatewayLastCheckStore) load() {
	b, err := os.ReadFile(g.path)
	if err != nil {
		return
	}
	var v gatewayLastCheck
	if err := json.Unmarshal(b, &v); err != nil {
		return
	}
	g.data = &v
}

func (g *gatewayLastCheckStore) saveLocked() {
	if g.data == nil {
		return
	}
	b, _ := json.MarshalIndent(g.data, "", "  ")
	_ = writeFileAtomic(g.path, b, 0o600)
}

func (g *gatewayLastCheckStore) save(v *gatewayLastCheck) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.data = v
	g.saveLocked()
}

// get 取一份拷贝（没有结果时返回 nil）。
func (g *gatewayLastCheckStore) get() *gatewayLastCheck {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.data == nil {
		return nil
	}
	cp := *g.data
	return &cp
}

// gatewayAlertState 某条路的告警状态（与 latencyAlertState 同款写法）。
type gatewayAlertState struct {
	Online   bool // 上次已知状态（默认在线：首次失败也会提醒一次）
	LastSent time.Time
}

// gatewayCheckLabel 检测项的中文名（Telegram 与审计用；前端另有一份
// 同款映射 gatewayCheckLabel，见 web/app.js）。
func gatewayCheckLabel(name string) string {
	switch name {
	case "public-info":
		return "公告"
	case "client-config":
		return "远程配置"
	case "subscription":
		return "订阅拉取"
	case "subconvert":
		return "订阅转换"
	default:
		return name
	}
}

// gatewayCheckLoop 定时自检循环：启动后立即跑一轮，之后每 15 分钟一轮；
// 同一班次还跑后端节点 TLS 握手探活（④，见 node_health.go）。
func (s *Server) gatewayCheckLoop() {
	s.runGatewayAutoCheck()
	s.probeBackendTLSRound()
	t := time.NewTicker(gatewayAutoCheckInterval)
	defer t.Stop()
	for range t.C {
		s.runGatewayAutoCheck()
		s.probeBackendTLSRound()
	}
}

// runGatewayAutoCheck 跑一轮自动自检：复用 runGatewayChecks，不改检测
// 逻辑；跑完落盘最近一次结果，再评估告警。没配订阅对外域名时直接返回。
func (s *Server) runGatewayAutoCheck() {
	domain := strings.TrimSpace(s.cfg.SubPublicDomain)
	if domain == "" {
		return
	}
	items := s.runGatewayChecks("https://"+domain, s.gatewayCheckOrigin(), gatewayCheckClient)
	allOK := true
	for _, it := range items {
		if !it.OK {
			allOK = false
		}
	}
	s.gatewayLast.save(&gatewayLastCheck{
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
		AllOK:     allOK, Domain: domain, Checks: items, Auto: true,
	})
	s.evaluateGatewayAlerts(items, time.Now())
}

// evaluateGatewayAlerts 按一轮自检结果更新各条路的告警状态（照
// evaluateLatency 的状态机写法）：首次失败记审计＋发 Telegram（文案
// 带哪条路、什么错；订阅那项的 Reason 里已含直连对照结果，如“网关没配
// 这条订阅路径（面板直连是通的）”）；持续失败满 1 小时只发 Telegram
// 提醒一次（不记审计，避免刷屏）；恢复记审计＋发 Telegram 报恢复。
// 锁内只收集要发的动作，锁外再发 Telegram／记审计。
func (s *Server) evaluateGatewayAlerts(items []gatewayCheckItem, now time.Time) {
	type action struct {
		name   string
		result string // 失败 / 恢复
		detail string
		tg     string // 为空 = 只记审计不发 Telegram
		audit  bool
	}
	var acts []action
	s.gatewayMu.Lock()
	for _, it := range items {
		prev, ok := s.gatewayAlerts[it.Name]
		if !ok || prev == nil {
			prev = &gatewayAlertState{Online: true}
			s.gatewayAlerts[it.Name] = prev
		}
		label := gatewayCheckLabel(it.Name)
		if !it.OK {
			if prev.Online {
				acts = append(acts, action{
					name: label, result: "失败", audit: true,
					detail: it.Reason,
					tg:     fmt.Sprintf("网关自检失败：%s 不通——%s", label, it.Reason),
				})
				prev.Online = false
				prev.LastSent = now
			} else if now.Sub(prev.LastSent) >= time.Hour {
				// 同一条路持续失败：满 1 小时再提醒一次（只发 Telegram，不记审计）
				acts = append(acts, action{
					name: label, audit: false,
					tg: fmt.Sprintf("网关仍不通：%s 已持续不通 1 小时——%s", label, it.Reason),
				})
				prev.LastSent = now
			}
			continue
		}
		if !prev.Online {
			acts = append(acts, action{
				name: label, result: "恢复", audit: true,
				detail: it.Reason,
				tg:     fmt.Sprintf("网关恢复：%s 已恢复正常（%s）", label, it.Reason),
			})
			prev.Online = true
			prev.LastSent = now
		}
	}
	s.gatewayMu.Unlock()
	for _, a := range acts {
		if a.audit {
			s.audit("system", "网关定时自检", a.name, a.result, a.detail)
		}
		if a.tg != "" {
			s.sendTelegram(a.tg)
		}
	}
}

// gatewayLastCheckView 设置接口下发的最近一次检查结果（没有时返回 nil，
// 前端显示“还没跑过”）。
func (s *Server) gatewayLastCheckView() map[string]any {
	last := s.gatewayLast.get()
	if last == nil {
		return nil
	}
	return map[string]any{
		"checked_at": last.CheckedAt, "all_ok": last.AllOK, "domain": last.Domain,
		"checks": last.Checks, "auto": last.Auto,
	}
}
