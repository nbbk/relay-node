package main

// ---------- 后端节点健康告警 + TLS 握手探活（v1.4.74，④） ----------
// 现状：后端节点健康数据已上报（nodeBackendHealthStatus：失联超 180 秒
// 或 Xray 未运行即 offline），但只有展示层调用，没有告警评估器、没有
// 后台循环定期跑；也没有针对后端节点的应用层探测（健康完全依赖 agent
// 每 60 秒主动上报，agent 死了就只剩“失联”显示）。
// 本版补两块：
// ① 告警：新增 evaluateBackendHealth，照落地离线那套（evaluateLatency
//    的状态机写法：首次离线记审计＋发 Telegram、持续离线满 1 小时再提醒
//    一次、恢复报恢复、去重节流）；触发源取 nodeBackendHealthStatus 的
//    结果；跑在现有 healthLoop 里（5 分钟一轮，不新增定时器种类）。
//    sing-box 未运行不告警（无 sing-box 入站时 Running=false 不是故障）。
// ② 应用层探测 v1：只做 TLS 握手探活（复用 util.go fetchCertFrom 的
//    tls.DialWithDialer，InsecureSkipVerify，只判握手成功，不取证书），
//    15 分钟一轮，和⑤同一班次（gatewayCheckLoop）；真实拨测不做（v2）。
//    只探 TCP＋TLS 的入站（REALITY／XHTTP／TCP＋TLS）；QUIC（HY2／TUIC）
//    与 TCP 明文（SS／SOCKS／VLESS 明文）没有 TCP TLS 可握手，不探。

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

// backendHealthAlertState 某后端节点的告警状态（与 latencyAlertState 同款写法）。
type backendHealthAlertState struct {
	Online   bool // 上次已知状态（默认在线：首次离线也会提醒一次）
	LastSent time.Time
}

// evaluateBackendHealth 按 nodeBackendHealthStatus 的结果更新各后端节点
// 告警状态：首次离线记审计＋发 Telegram；持续离线满 1 小时只发 Telegram
// 提醒一次（不记审计）；恢复记审计＋发 Telegram 报恢复。从没上报过的
// 节点（刚建、还没入网）不算离线、不提醒。没配 Telegram 时 sendTelegram
// 本身就是空操作。锁内只收集要发的动作，锁外再发 Telegram／记审计。
func (s *Server) evaluateBackendHealth(now time.Time) {
	s.nodes.mu.Lock()
	nodes := make([]BackendNode, 0, len(s.nodes.data.Nodes))
	for _, n := range s.nodes.data.Nodes {
		if n != nil {
			nodes = append(nodes, *n)
		}
	}
	s.nodes.mu.Unlock()
	type action struct {
		node   string
		result string // 离线 / 恢复
		detail string
		tg     string // 为空 = 只记审计不发 Telegram
		audit  bool
	}
	var acts []action
	s.backendHealthMu.Lock()
	for i := range nodes {
		n := &nodes[i]
		status, detail := nodeBackendHealthStatus(n, now)
		if status == "never" {
			continue
		}
		prev, ok := s.backendHealthAlerts[n.ID]
		if !ok || prev == nil {
			prev = &backendHealthAlertState{Online: true}
			s.backendHealthAlerts[n.ID] = prev
		}
		if status == "offline" {
			if prev.Online {
				acts = append(acts, action{
					node: n.Name, result: "离线", audit: true, detail: detail,
					tg: fmt.Sprintf("后端节点离线：%s（%s），请检查节点 agent 是否在跑", n.Name, detail),
				})
				prev.Online = false
				prev.LastSent = now
			} else if now.Sub(prev.LastSent) >= time.Hour {
				// 同一节点持续离线：满 1 小时再提醒一次（只发 Telegram，不记审计）
				acts = append(acts, action{
					node: n.Name, audit: false,
					tg: fmt.Sprintf("后端节点仍离线：%s 已持续离线 1 小时（%s）", n.Name, detail),
				})
				prev.LastSent = now
			}
			continue
		}
		if !prev.Online {
			acts = append(acts, action{
				node: n.Name, result: "恢复", audit: true, detail: detail,
				tg: fmt.Sprintf("后端节点恢复：%s 已恢复在线", n.Name),
			})
			prev.Online = true
			prev.LastSent = now
		}
	}
	s.backendHealthMu.Unlock()
	for _, a := range acts {
		if a.audit {
			s.audit("system", "后端节点健康检查", a.node, a.result, a.detail)
		}
		if a.tg != "" {
			s.sendTelegram(a.tg)
		}
	}
}

// ---------- TLS 握手探活 ----------

// backendTLSDial TLS 握手拨号（包级变量，单测可替换；真机走
// tls.DialWithDialer，InsecureSkipVerify，只判握手成功，不取证书）。
var backendTLSDial = func(addr, sni string) error {
	d := &net.Dialer{Timeout: 5 * time.Second}
	conn, err := tls.DialWithDialer(d, "tcp", addr, &tls.Config{InsecureSkipVerify: true, ServerName: sni})
	if err != nil {
		return err
	}
	return conn.Close()
}

// inboundTLSProbeable 该入站是不是 TCP＋TLS（v1 只探这类）：REALITY／
// XHTTP 本身就是 TCP 上的 TLS 握手，TCP＋TLS（VLESS-TLS／Trojan／
// AnyTLS）也是；QUIC（HY2／TUIC）与 TCP 明文（SS／SOCKS／VLESS 明文）
// 没有 TCP TLS 可握手，不探、不记失败。
func inboundTLSProbeable(in NodeInbound) bool {
	if !in.Enabled || in.Port < 1 || in.Port > 65535 {
		return false
	}
	switch in.Transport {
	case "reality", "xhttp":
		return true
	case "tcp":
		return in.Security == "tls"
	default:
		return false
	}
}

// tlsProbeSNI 握手用的 SNI：入站 SNI → 域名 → 节点地址（去端口）。
func tlsProbeSNI(n *BackendNode, in NodeInbound) string {
	if s := strings.TrimSpace(in.SNI); s != "" {
		return s
	}
	if s := strings.TrimSpace(in.Domain); s != "" {
		return s
	}
	host := strings.TrimSpace(n.Address)
	if h, _, err := net.SplitHostPort(host); err == nil && h != "" {
		return h
	}
	return host
}

// tlsProbeInboundResult 一条入站的探活结果。
type tlsProbeInboundResult struct {
	Tag    string `json:"tag"`
	Target string `json:"target"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Ms     int64  `json:"ms"`
}

// tlsProbeNodeResult 一个节点的探活结果（最近一次）。
type tlsProbeNodeResult struct {
	NodeID    int64                   `json:"node_id"`
	NodeName  string                  `json:"node_name"`
	CheckedAt string                  `json:"checked_at"`
	Inbounds  []tlsProbeInboundResult `json:"inbounds"`
	// IPv6 v6 探活结果（v1.4.79）：nil＝没探（没上报 v6、或没有可探的
	// v6 入站）；前端按 nil 显示“未检测”。
	IPv6 *tlsProbeIPv6Result `json:"ipv6,omitempty"`
}

// tlsProbeIPv6Check 一条 v6 入站的检查结果（v1.4.79 建，v1.4.80 改）：
// HasAAAA／AddrMatch 是这条入站证书域名的两项；HandshakeOK 是节点级
// 可达性结果（首条 TCP＋TLS 入站的握手，QUIC 入站不参与），挂在各条
// 上只是复用结构，失败时结果 Detail 点名实际拨的那条入站。
type tlsProbeIPv6Check struct {
	Tag         string `json:"tag"`
	Domain      string `json:"domain"`
	HasAAAA     bool   `json:"has_aaaa"`
	AddrMatch   bool   `json:"addr_match"`
	HandshakeOK bool   `json:"handshake_ok"`
	// Detail 哪项不过（只在不过时填，如“域名没有 AAAA 记录”）。
	Detail string `json:"detail,omitempty"`
}

// tlsProbeIPv6Result 一个节点的 v6 探活结果（v1.4.79 建，v1.4.80 改）。
// Status：ok＝三项全过；fail＝任一项不过；unchecked＝没探到（面板本机
// 无 v6、或没有可握手的 TCP 入站；Detail 写明原因，前端显示“未检测
// （原因）”。没探时整个 IPv6 字段为 nil，前端显示“未检测”）。
type tlsProbeIPv6Result struct {
	Status    string              `json:"status"`
	Detail    string              `json:"detail,omitempty"`
	CheckedAt string              `json:"checked_at"`
	Checks    []tlsProbeIPv6Check `json:"checks,omitempty"`
}

// backendTLSStore 最近一次 TLS 探活结果（PANEL_HOME/backend_tls.json）：
// key 是节点 id 的十进制字符串。只存最近一次（与 latency.json 同款
// transient 结果，不进备份）。
type backendTLSStore struct {
	mu   sync.Mutex
	path string
	data map[string]*tlsProbeNodeResult
}

func newBackendTLSStore(path string) *backendTLSStore {
	return &backendTLSStore{path: path, data: map[string]*tlsProbeNodeResult{}}
}

func (t *backendTLSStore) load() {
	b, err := os.ReadFile(t.path)
	if err != nil {
		return
	}
	_ = json.Unmarshal(b, &t.data)
	if t.data == nil {
		t.data = map[string]*tlsProbeNodeResult{}
	}
}

func (t *backendTLSStore) saveLocked() {
	b, _ := json.MarshalIndent(t.data, "", "  ")
	_ = writeFileAtomic(t.path, b, 0o600)
}

func (t *backendTLSStore) save() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.saveLocked()
}

// get 取一份拷贝（没有结果时返回 nil）。
func (t *backendTLSStore) get(key string) *tlsProbeNodeResult {
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.data[key]
	if !ok || r == nil {
		return nil
	}
	cp := *r
	return &cp
}

func (t *backendTLSStore) set(key string, r *tlsProbeNodeResult) {
	t.mu.Lock()
	defer t.mu.Unlock()
	cp := *r
	t.data[key] = &cp
	t.saveLocked()
}

// probeBackendTLSOne 对一个节点做一次 TLS 握手探活：每个可探入站一个
// goroutine，各自带超时，互不阻塞；没有可探入站、或没填地址的节点返回
// nil（不记结果、不告警）。
func probeBackendTLSOne(n *BackendNode) *tlsProbeNodeResult {
	if n == nil || strings.TrimSpace(n.Address) == "" {
		return nil
	}
	type target struct {
		in     NodeInbound
		target string
		sni    string
	}
	var targets []target
	for _, in := range n.Inbounds {
		if !inboundTLSProbeable(in) {
			continue
		}
		targets = append(targets, target{
			in:     in,
			target: net.JoinHostPort(strings.TrimSpace(n.Address), fmt.Sprintf("%d", in.Port)),
			sni:    tlsProbeSNI(n, in),
		})
	}
	if len(targets) == 0 {
		return nil
	}
	var wg sync.WaitGroup
	out := make([]tlsProbeInboundResult, len(targets))
	for i, tg := range targets {
		wg.Add(1)
		go func(i int, tg target) {
			defer wg.Done()
			start := time.Now()
			err := backendTLSDial(tg.target, tg.sni)
			r := tlsProbeInboundResult{Tag: tg.in.InboundTag, Target: tg.target, Ms: time.Since(start).Milliseconds()}
			if err != nil {
				r.Error = err.Error()
			} else {
				r.OK = true
			}
			out[i] = r
		}(i, tg)
	}
	wg.Wait()
	return &tlsProbeNodeResult{
		NodeID: n.ID, NodeName: n.Name,
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
		Inbounds:  out,
	}
}

// backendIPv6Lookup 查域名 AAAA 记录（包级变量，单测可替换；真机走
// 系统解析，只取 IPv6 地址）。5 秒超时由调用方 ctx 给。
var backendIPv6Lookup = func(ctx context.Context, domain string) ([]net.IP, error) {
	return net.DefaultResolver.LookupIP(ctx, "ip6", domain)
}

// backendPanelIPv6EgressTargets 面板本机 v6 出口检测目标（公认的任播
// v6 地址，TCP 443；2026-12-06 在美国01（有 v6 的机器）上实测可通：
// Cloudflare 2606:4700:4700::1111 与 Google 2001:4860:4860::8888
// 的 TCP 443 都通）。只用来判断面板自己能不能走 v6，不探节点。
var backendPanelIPv6EgressTargets = []string{
	"[2606:4700:4700::1111]:443", // Cloudflare DNS
	"[2001:4860:4860::8888]:443", // Google DNS
}

// backendPanelIPv6Egress 面板本机能不能走 v6（包级变量，单测可替换；
// 真机对上面两个目标各做一次短超时 TCP 拨号，任一通即有 v6）。
// 探活轮次开始时测一次，结果缓存到本轮，不对每个节点重复测。
var backendPanelIPv6Egress = func() bool {
	for _, target := range backendPanelIPv6EgressTargets {
		d := &net.Dialer{Timeout: 3 * time.Second}
		conn, err := d.Dial("tcp", target)
		if err == nil {
			conn.Close()
			return true
		}
	}
	return false
}

// probeBackendIPv6One 对一个节点做一次 IPv6 探活（v1.4.79 建，v1.4.80 改）：
// ①每条有证书域名的入站查两项——域名有没有 AAAA 记录、解析地址与 agent
// 上报的 v6 地址对不对得上；②握手改走节点级可达性：对节点的首条 TCP＋TLS
// 入站（REALITY／XHTTP／VLESS-TLS／Trojan／AnyTLS，inboundTLSProbeable
// 同款口径）做一次 TLS 握手，证明节点 v6 地址可达且在服务 TLS。
// QUIC 入站（HY2／TUIC）不再拿 TCP 去握手：HY2 听的是 UDP 443，TCP 443
// 是 REALITY 的口，拿 TCP 拨 hy2 的端口测的根本不是 HY2（v1.4.79 的毛病，
// v4 探活一直是跳过 QUIC 的，v6 这边没跳过）。
// panelHasV6 是本轮开始时测好的面板本机 v6 出口（backendPanelIPv6Egress）：
// 面板自己没 v6 时返回 unchecked、Detail 写明原因，绝不标“不通”——
// 探活跑在面板自己身上，面板没 v6 就永远握不通（2026-12-06 真机实报：
// 管理面板域名无 AAAA、全部节点都显示不通，但同样的握手在美国01 上
// 一次就通，节点的 v6 是好的，探测器自己没 v6）。
// 节点没上报 IPv6、或没有可探的 v6 入站时返回 nil（前端显示“未检测”）。
// 开关关掉的节点照样探（状态照常显示，方便决定要不要打开）；不通只
// 显示，不发 Telegram（TLS 握手失败的告警逻辑不动）。
func probeBackendIPv6One(n *BackendNode, panelHasV6 bool) *tlsProbeIPv6Result {
	if n == nil || strings.TrimSpace(n.IPv6) == "" {
		return nil
	}
	// 面板本机没 v6：探不了，记“未检测”并写明原因，别标“不通”。
	if !panelHasV6 {
		return &tlsProbeIPv6Result{
			Status:    "unchecked",
			Detail:    "面板本机无 IPv6，无法探测",
			CheckedAt: time.Now().UTC().Format(time.RFC3339),
		}
	}
	reported := net.ParseIP(strings.TrimSpace(n.IPv6))
	var checks []tlsProbeIPv6Check
	for _, in := range n.Inbounds {
		if !in.Enabled || in.Port < 1 || in.Port > 65535 {
			continue
		}
		domain, ok := inboundCertDomain(in)
		if !ok {
			continue
		}
		c := tlsProbeIPv6Check{Tag: in.InboundTag, Domain: domain}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		ips, err := backendIPv6Lookup(ctx, domain)
		cancel()
		if err == nil && len(ips) > 0 {
			c.HasAAAA = true
		}
		if c.HasAAAA && reported != nil {
			for _, ip := range ips {
				if ip.Equal(reported) {
					c.AddrMatch = true
					break
				}
			}
		}
		switch {
		case !c.HasAAAA:
			c.Detail = "域名没有 AAAA 记录"
		case !c.AddrMatch:
			c.Detail = "AAAA 解析地址与节点上报的 IPv6 不一致"
		}
		checks = append(checks, c)
	}
	if len(checks) == 0 {
		return nil
	}
	// 任一域名不过＝不通（点名那条入站）；域名全过才做握手。
	for _, c := range checks {
		if c.Detail != "" {
			return &tlsProbeIPv6Result{
				Status:    "fail",
				Detail:    c.Tag + "：" + c.Detail,
				CheckedAt: time.Now().UTC().Format(time.RFC3339),
				Checks:    checks,
			}
		}
	}
	// 握手：节点级可达性，首条 TCP＋TLS 入站；QUIC 入站不参与。
	// HandshakeOK 是节点级结果（不是某条 QUIC 入站的握手），挂在各条
	// DNS 检查上只是复用同一个结构；失败时 Detail 点名实际拨的那条入站。
	var tcpIn *NodeInbound
	for i := range n.Inbounds {
		if inboundTLSProbeable(n.Inbounds[i]) {
			tcpIn = &n.Inbounds[i]
			break
		}
	}
	if tcpIn == nil {
		return &tlsProbeIPv6Result{
			Status:    "unchecked",
			Detail:    "没有可握手的 TCP 入站",
			CheckedAt: time.Now().UTC().Format(time.RFC3339),
			Checks:    checks,
		}
	}
	target := net.JoinHostPort(strings.TrimSpace(n.IPv6), fmt.Sprintf("%d", tcpIn.Port))
	handshakeOK := backendTLSDial(target, tlsProbeSNI(n, *tcpIn)) == nil
	for i := range checks {
		checks[i].HandshakeOK = handshakeOK
	}
	if !handshakeOK {
		return &tlsProbeIPv6Result{
			Status:    "fail",
			Detail:    tcpIn.InboundTag + "：IPv6 握手不通",
			CheckedAt: time.Now().UTC().Format(time.RFC3339),
			Checks:    checks,
		}
	}
	return &tlsProbeIPv6Result{
		Status:    "ok",
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
		Checks:    checks,
	}
}

// probeBackendTLSRound 一轮 TLS 探活：全部后端节点各探一次，存最近一次
// 结果，再评估告警。节点本身已离线（agent 失联／Xray 未运行）时不另发
// TLS 告警（离线告警已覆盖，免得同一故障发两条）；只在节点在线、握手
// 却失败时告警。
func (s *Server) probeBackendTLSRound() {
	s.nodes.mu.Lock()
	nodes := make([]BackendNode, 0, len(s.nodes.data.Nodes))
	for _, n := range s.nodes.data.Nodes {
		if n != nil {
			nodes = append(nodes, *n)
		}
	}
	s.nodes.mu.Unlock()
	var results []*tlsProbeNodeResult
	// 面板本机 v6 出口本轮测一次（backendPanelIPv6Egress，两个目标各
	// 3 秒超时，最多 6 秒），结果传给各节点的 v6 探活；面板没 v6 时各
	// 节点 v6 记“未检测（面板本机无 IPv6，无法探测）”，不标“不通”。
	panelV6 := backendPanelIPv6Egress()
	for i := range nodes {
		r := probeBackendTLSOne(&nodes[i])
		v6 := probeBackendIPv6One(&nodes[i], panelV6)
		if r == nil && v6 == nil {
			continue
		}
		if r == nil {
			// 只有 v6 探活有结果（如全是 HY2 入站、没有 TCP＋TLS 可探）：
			// 建一个空壳结果只带 IPv6；evaluateTLSProbeAlerts 只读
			// Inbounds，空壳不会触发误告警。
			r = &tlsProbeNodeResult{NodeID: nodes[i].ID, NodeName: nodes[i].Name, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
		}
		r.IPv6 = v6
		s.backendTLS.set(fmt.Sprintf("%d", r.NodeID), r)
		results = append(results, r)
	}
	s.evaluateTLSProbeAlerts(nodes, results, time.Now())
}

// evaluateTLSProbeAlerts 按一轮探活结果更新各（节点，入站）的告警状态
// （与 evaluateLatency 同款状态机）：首次握手失败记审计＋发 Telegram；
// 持续失败满 1 小时只发 Telegram 提醒一次；恢复记审计＋发 Telegram 报恢复。
func (s *Server) evaluateTLSProbeAlerts(nodes []BackendNode, results []*tlsProbeNodeResult, now time.Time) {
	byID := map[int64]*BackendNode{}
	for i := range nodes {
		byID[nodes[i].ID] = &nodes[i]
	}
	type action struct {
		node   string
		result string // 失败 / 恢复
		detail string
		tg     string
		audit  bool
	}
	var acts []action
	s.tlsAlertMu.Lock()
	for _, r := range results {
		n := byID[r.NodeID]
		if n == nil {
			continue
		}
		// 节点本身已离线：离线告警已覆盖，TLS 失败不再另发（免得同一故障发两条）。
		status, _ := nodeBackendHealthStatus(n, now)
		if status != "online" {
			continue
		}
		for _, in := range r.Inbounds {
			key := fmt.Sprintf("%d|%s", r.NodeID, in.Tag)
			prev, ok := s.tlsAlerts[key]
			if !ok || prev == nil {
				prev = &backendHealthAlertState{Online: true}
				s.tlsAlerts[key] = prev
			}
			if !in.OK {
				if prev.Online {
					acts = append(acts, action{
						node: n.Name, result: "失败", audit: true,
						detail: fmt.Sprintf("入站 %s（%s）TLS 握手失败：%s", in.Tag, in.Target, in.Error),
						tg:     fmt.Sprintf("TLS 探活失败：%s 入站 %s（%s）握手失败：%s", n.Name, in.Tag, in.Target, in.Error),
					})
					prev.Online = false
					prev.LastSent = now
				} else if now.Sub(prev.LastSent) >= time.Hour {
					acts = append(acts, action{
						node: n.Name, audit: false,
						tg: fmt.Sprintf("TLS 探活仍失败：%s 入站 %s 已持续握手失败 1 小时（%s）", n.Name, in.Tag, in.Error),
					})
					prev.LastSent = now
				}
				continue
			}
			if !prev.Online {
				acts = append(acts, action{
					node: n.Name, result: "恢复", audit: true,
					detail: fmt.Sprintf("入站 %s（%s）TLS 握手已恢复", in.Tag, in.Target),
					tg:     fmt.Sprintf("TLS 探活恢复：%s 入站 %s 握手已恢复", n.Name, in.Tag),
				})
				prev.Online = true
				prev.LastSent = now
			}
		}
	}
	s.tlsAlertMu.Unlock()
	for _, a := range acts {
		if a.audit {
			s.audit("system", "TLS 探活", a.node, a.result, a.detail)
		}
		if a.tg != "" {
			s.sendTelegram(a.tg)
		}
	}
}

// backendTLSView 某节点的最近一次探活摘要（节点列表／详情的健康视图里带上）。
func (s *Server) backendTLSView(nodeID int64) map[string]any {
	r := s.backendTLS.get(fmt.Sprintf("%d", nodeID))
	if r == nil {
		return nil
	}
	failed := 0
	for _, in := range r.Inbounds {
		if !in.OK {
			failed++
		}
	}
	return map[string]any{
		"checked_at": r.CheckedAt, "inbounds": len(r.Inbounds),
		"failed": failed, "ok": failed == 0,
		// IPv6（v1.4.79）：nil＝没探（前端显示“未检测”）。
		"ipv6": r.IPv6,
	}
}

// nodeBackendHealthMapWithTLS 列表／详情共用的健康视图＋最近一次 TLS 探活。
func (s *Server) nodeBackendHealthMapWithTLS(n *BackendNode, now time.Time) map[string]any {
	m := nodeBackendHealthMap(n, now)
	if v := s.backendTLSView(n.ID); v != nil {
		m["tls_probe"] = v
	}
	return m
}
