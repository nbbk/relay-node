package main

// ---------- 轻量节点后端（v1.4.0，切片 1） ----------
//
// 面板是唯一的事实来源；节点后端（agent）每 60 秒拉一次配置。
// 入网：面板生成一次性 join_ 令牌（只存 SHA-256 哈希，30 分钟过期，
// 用一次即作废）与面板签发的 mTLS 客户端证书（面板当 CA）；agent
// 拿令牌换证书，之后拉配置只认 mTLS 证书。
//
// 注意：GET /api/v1/node/config 这个路径之前已是 D10 旧 agent 接口
// （handleNodeConfig，rpt_ 令牌认证）。新后端按证书分流：带有效
// 节点证书的请求走新后端配置，否则走旧接口（行为不变）。
// 旧接口的认证与返回一个字都没动，只改了路由注册这一行。
//
// 存储：$PANEL_HOME/nodes.json（600，原子写），Node／NodeConfig／
// RelayRoute／Certificate 四张模型放同一文件；切片 1 入站、路由、
// 证书三张表恒为空，只有模型与存储先落位。

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// nodeBackendJoinTokenTTL 入网令牌有效期：30 分钟，过期未用须重新生成。
	nodeBackendJoinTokenTTL = 30 * time.Minute
	// nodeBackendOfflineAfter 连续这么久没拉配置，节点算离线。
	nodeBackendOfflineAfter = 3 * time.Minute
	// nodeBackendCertYears 面板签发的节点证书有效期（年）；轮换靠重新入网。
	nodeBackendCertYears = 10
)

// ---------- §4.6 Node／Relay 清单 ----------

// BackendNode 一个后端节点（§4.6 字段＋入网字段）。
type BackendNode struct {
	ID             int64         `json:"id"`
	Name           string        `json:"name"`
	Address        string        `json:"address"`
	AgentVersion   string        `json:"agent_version"`
	XrayVersion    string        `json:"xray_version"`
	SingBoxVersion string        `json:"singbox_version"`
	// IPv6 本机全球单播 IPv6 地址（v1.4.76，③，agent 0.1.16 随 60 秒
	// 上报带上来；空 = 没上报（老 agent 或本机无 v6）。只在有 v6 的
	// 节点上出 v6 订阅链接、只对这类节点下发监听 "::"；9929 无 v6，
	// 该字段恒为空。只按非空覆盖（与 AgentVersion 同款口径：老 agent
	// 不发该字段时不清空存量）。
	IPv6           string        `json:"ipv6,omitempty"`
	// IPv6Enabled IPv6 开关（v1.4.79）：节点级，nil＝默认开（有 v6 的节
	// 点默认出 -v6 链接）；显式 false＝关掉，订阅不再出这台节点的
	// -v6 链接、只出 v4；只影响面板侧拼订阅，不影响 agent 配置、不
	// bump ConfigVersion（LinkMode 同款）。没 v6 的节点开关置灰，
	// 前端处理。
	IPv6Enabled *bool `json:"ipv6_enabled,omitempty"`
	LastSeen       int64         `json:"last_seen"` // unix 秒，0＝从没拉过配置
	ConfigVersion  int64         `json:"config_version"`
	Inbounds       []NodeInbound `json:"inbounds,omitempty"` // §4.3，切片 1 恒为空
	// UserIDs 每节点用户指派（v1.4.2，切片 3）：存用户键
	// "subuser:su-…" / "merged:ms-…"（见 nodeBackendUsersForNode）。
	// 语义：nil = 全部未停用用户（切片 2 行为，已有节点不受影响）；
	// 非 nil = 只发这些用户；空数组 [] = 一个不发。
	// 注意：字段不能加 omitempty——nil 要落盘成 null、[] 要落盘成 []，
	// 两者在 nodes.json 里必须分得清，否则“全部”与“一个不发”会混掉。
	UserIDs []string `json:"user_ids"`
	// Multiplier 节点自身流量倍率（v1.4.4，切片 4）：后端节点上报的
	// 按人流量先乘它（再乘中转倍率、归一化、上限 100，见
	// effectiveBackendMultiplier）。0 = 没填，按 1 算；默认 1。
	Multiplier float64 `json:"multiplier,omitempty"`
	// LinkMode 订阅链接模式（v1.4.25）：direct＝只出直连、relay＝只出
	// 中转、both＝两者都出（twin：同入站先 -A 后 -B）；空值＝默认 both。
	// 只影响面板侧拼订阅，不影响 agent 配置，改它不 bump ConfigVersion。
	LinkMode string `json:"link_mode,omitempty"`
	// Upstream* 上游 SOCKS5 代理（v1.4.46）：配上后该节点全部出站流量
	// （TCP＋UDP）经该代理出去；UpstreamHost 为空＝没配上游，直连。
	// 密码与 SS/SOCKS5 入站密码同款口径：明文存 nodes.json（0600），
	// 不另加密；列表／详情接口不返回密码，只返回 has_password。
	UpstreamHost     string `json:"upstream_host,omitempty"`
	UpstreamPort     int    `json:"upstream_port,omitempty"`
	UpstreamUsername string `json:"upstream_username,omitempty"`
	UpstreamPassword string `json:"upstream_password,omitempty"`
	// UpstreamCaps 上游能力探测结果（v1.4.99，agent 0.1.18 起随 60
	// 秒上报带 upstream_caps，面板按上报整体替换）；UpstreamCapsAt
	// 是收到那次上报的时间（unix 秒，0＝从没收到过）。老 agent
	// 不发该字段时不清空存量（与 IPv6 同款口径）；上报里没出现
	// 的上游按未探测处理（前端显示“未探测”，自动档按只用 IPv4）。
	UpstreamCaps   []UpstreamCap `json:"upstream_caps,omitempty"`
	UpstreamCapsAt int64         `json:"upstream_caps_at,omitempty"`
	// InboundTraffic 各入站累计流量（v1.4.4）：tag → [上行, 下行]
	// （原始字节，不乘倍率；agent 每次上报累加，随节点存 nodes.json）。
	InboundTraffic map[string][2]int64 `json:"inbound_traffic,omitempty"`
	// LastTrafficAt 上次收到流量上报的时间（unix 秒，0＝从没上报过；
	// v1.4.4）。健康 staleness 按它算，不按 LastSeen（配置拉取）算。
	LastTrafficAt int64 `json:"last_traffic_at,omitempty"`
	// Health* 上次上报的健康（v1.4.4，随节点存）：HealthAt 是收到
	// 时间；XrayRunning=false 且 HealthAt!=0 = Xray 未运行。
	HealthXrayRunning  bool  `json:"health_xray_running,omitempty"`
	HealthXrayRestarts int64 `json:"health_xray_restarts,omitempty"`
	// HealthSingbox* sing-box 健康（v1.4.7，切片 5）：SingboxRunning
	// = false 且 HealthAt!=0 = sing-box 未运行（无 sing-box 入站时
	// agent 本就不起 sing-box，此时 Running=false 但不是故障——
	// 前端只在节点有 sing-box 入站时才显示该行）。
	HealthSingboxRunning  bool    `json:"health_singbox_running,omitempty"`
	HealthSingboxRestarts int64   `json:"health_singbox_restarts,omitempty"`
	HealthLastError       string  `json:"health_last_error,omitempty"`
	HealthCPUPercent      float64 `json:"health_cpu_percent,omitempty"`
	HealthMemMB           float64 `json:"health_mem_mb,omitempty"`
	// HealthXrayMemMB / HealthSingboxMemMB 看门狗内存读数、
	// HealthWatchdogRestarts* 看门狗触发的重启次数、
	// HealthWatchdogAlert 停手告警、HealthLogs 每核心最近错误行
	// （v1.4.75，agent 0.1.15 上报；随节点存 nodes.json）。
	HealthXrayMemMB               float64             `json:"health_xray_mem_mb,omitempty"`
	HealthSingboxMemMB            float64             `json:"health_singbox_mem_mb,omitempty"`
	HealthWatchdogRestartsXray    int64               `json:"health_watchdog_restarts_xray,omitempty"`
	HealthWatchdogRestartsSingbox int64               `json:"health_watchdog_restarts_singbox,omitempty"`
	HealthWatchdogAlert           string              `json:"health_watchdog_alert,omitempty"`
	HealthLogs                    map[string][]string `json:"health_logs,omitempty"`
	HealthConfigVersion           int64               `json:"health_config_version,omitempty"`
	HealthAt                      int64               `json:"health_at,omitempty"`
	JoinTokenHash                 string              `json:"join_token_hash,omitempty"`
	JoinTokenExpires              int64               `json:"join_token_expires_at"`
	Joined                        bool                `json:"joined"`
	CreatedAt                     int64               `json:"created_at"`
}

// nodeHealth 健康：online／offline／never（§4.6 口径）。
func nodeHealth(n *BackendNode) string {
	if n.LastSeen == 0 {
		return "never"
	}
	if time.Since(time.Unix(n.LastSeen, 0)) <= nodeBackendOfflineAfter {
		return "online"
	}
	return "offline"
}

// ---------- §4.3 NodeConfig／入站模板 ----------

// NodeInbound 一条入站（§4.3 字段全表；切片 1 只有模型与存储，
// 入站列表恒为空，渲染 Xray／sing-box 配置是切片 2 的事）。
type NodeInbound struct {
	NodeID     int64  `json:"node_id"`
	InboundID  int64  `json:"inbound_id"`
	InboundTag string `json:"inbound_tag"`
	Protocol   string `json:"protocol"`
	Transport  string `json:"transport"`
	Security   string `json:"security"`
	Port       int    `json:"port"`
	// Listen 监听地址（变量原则 2026-11-23：随部署变化的值走配置，不写
	// 死；空或 0.0.0.0 = 监听全部网卡，多 IP 机器可填指定 IP）。
	Listen             string  `json:"listen,omitempty"`
	// HopPorts 端口跳跃段（v1.4.76，②）：HY2/TUIC 入站专用，"lo-hi"
	// 形式（如 "21000-30000"）；空 = 用面板全局默认（PanelConfig.HopPorts）。
	// agent 按该段建 DNAT 规则；订阅链接里以下发为主（hop_ports 参数）。
	HopPorts           string  `json:"hop_ports,omitempty"`
	SNI                string  `json:"sni"`
	Domain             string  `json:"domain"`
	RealityPrivateKey  string  `json:"reality_private_key,omitempty"`
	RealityPublicKey   string  `json:"reality_public_key,omitempty"`
	RealityShortID     string  `json:"reality_short_id,omitempty"`
	RealityDest        string  `json:"reality_dest,omitempty"`
	RealityServerName  string  `json:"reality_server_names,omitempty"`
	RealityFingerprint string  `json:"reality_fingerprint,omitempty"`
	CertRef            int64   `json:"cert_ref"`
	Flow               string  `json:"flow,omitempty"`
	SSMethod           string  `json:"ss_method,omitempty"`
	SSPassword         string  `json:"ss_password,omitempty"`
	SocksUsername      string  `json:"socks_username,omitempty"`
	SocksPassword      string  `json:"socks_password,omitempty"`
	Routes             string  `json:"routes,omitempty"`
	Limits             string  `json:"limits,omitempty"`
	Multiplier         float64 `json:"multiplier"`
	// Upstream 走上游代理（v1.4.48）：按入站选出口。true＝该入站出站
	// 走节点上游 SOCKS5，false＝直连；nil＝从没设过（老数据）。
	// v1.4.51 起是新三档 UpstreamMode 的老兼容影子：follow→true、
	// custom／direct→false，归一化由 normalizeUpstreamMode 维护；
	// 老 agent 0.1.12 只读它，新 agent 读 UpstreamMode＋自定义字段。
	Upstream           *bool   `json:"upstream,omitempty"`
	// UpstreamMode 上游选择（v1.4.51）：follow＝跟随节点（默认，走节点上
	// 配的那个上游；节点没配上游时就是直连）、custom＝自定义上游（这
	// 个入站自己填一套）、direct＝直连。空串＝老数据，load() 里按旧
	// Upstream 开关迁移（nil／true→follow，false→direct）。
	UpstreamMode       string  `json:"upstream_mode,omitempty"`
	// 自定义上游（v1.4.51，UpstreamMode=custom 时用；其余模式下清空，
	// 不留过期凭证）。密码下发给 agent 时原样进文档，管理接口视图里
	// 只回 UpstreamHasPassword（见 sanitizedInbound）。
	UpstreamHost       string  `json:"upstream_host,omitempty"`
	UpstreamPort       int     `json:"upstream_port,omitempty"`
	UpstreamUsername   string  `json:"upstream_username,omitempty"`
	UpstreamPassword   string  `json:"upstream_password,omitempty"`
	// UpstreamHasPassword 入站是否已设自定义上游密码（v1.4.51）。
	// 只在管理接口视图里算（sanitizedInbound），不落盘、不下发——
	// agent 读的是 UpstreamPassword 本身。
	UpstreamHasPassword bool   `json:"upstream_has_password,omitempty"`
	// EgressIPVersion 出口 IP 版本（v1.4.99）：配了上游的入站才有
	// 意义。auto＝自动（节点与上游都有 v6 才走 v6、经上游，缺一个
	// 就只走 v4，绝不直连）、v4＝只用 IPv4、v6＝只用 IPv6。
	// 空串＝老数据，按 auto；direct 入站上不存（归一化清掉）。
	// 下发给 agent（configDocOf 原样带入站对象）与订阅链接
	// （egress_ip_version 参数）共用同一字段名、同一组值。
	EgressIPVersion string `json:"egress_ip_version,omitempty"`
	// RelayOnly 中转专用入站（v1.4.95）：只出中转（B）链接、不出直连
	// （A）链接。订阅 A 分支跳过它；B 分支仍由 twin 路由匹配驱动（路由
	// 目标端口＝本入站端口时 B 从它出）。老数据缺字段即 false，不受影响。
	// agent 侧不认这个字段（下发文档里原样带着，agent 非严格解码忽略）。
	RelayOnly bool   `json:"relay_only,omitempty"`
	// UpstreamTwinOf 上游孪生入站（v1.4.100，C 链接）：非空＝这条入站
	// 是另一条入站的上游孪生，值是原入站的 tag。孪生只出 C 链接（走上
	// 游 SOCKS5 出口），不出 A/B 直连链接；原入站只出 A/B，不出 C。
	// 孪生的协议／SNI／证书等与原入站一致，端口另占一个不冲突的，
	// 出口档位自己带（默认 auto）。原入站设上游时面板自动建孪生、
	// 原入站回直连；删孪生即撤上游。老数据缺字段即 ""，不受影响。
	// agent 侧不认这个字段（下发文档里原样带着，agent 非严格解码忽略）。
	UpstreamTwinOf string `json:"upstream_twin_of,omitempty"`
	Enabled   bool   `json:"enabled"`
}

// boolPtr is a *bool literal helper（v1.4.48）：新入站与默认三件套
// 写显式的 false，迁移写显式的 true。
func boolPtr(b bool) *bool { return &b }

// normalizeUpstreamMode 归一化一条入站的上游选择（v1.4.51）：
// 空串／非法值→follow（老数据按旧 Upstream 开关迁移：nil／true→
// follow，false→direct）；非 custom 模式清空自定义字段（不留过期
// 凭证）；最后把老 Upstream 开关同步成 mode==follow，供老 agent
// 0.1.12 的文档兼容用。只改内存，落盘走调用方的 saveLocked。
func normalizeUpstreamMode(in *NodeInbound) {
	switch in.UpstreamMode {
	case "follow", "custom", "direct":
	case "":
		if in.Upstream != nil && !*in.Upstream {
			in.UpstreamMode = "direct"
		} else {
			in.UpstreamMode = "follow"
		}
	default:
		in.UpstreamMode = "follow"
	}
	if in.UpstreamMode != "custom" {
		in.UpstreamHost = ""
		in.UpstreamPort = 0
		in.UpstreamUsername = ""
		in.UpstreamPassword = ""
	}
	in.Upstream = boolPtr(in.UpstreamMode == "follow")
	// 出口 IP 版本（v1.4.99）：与上游档位一起归一化。
	normalizeEgressIPVersion(in)
}

// normalizeEgressIPVersion 归一化一条入站的出口 IP 版本（v1.4.99）：
// 非法值→auto；直连入站上这个字段没意义，清掉（不留过期值）；
// follow／custom 且空着→auto（老数据缺字段即 auto）。只改内存，
// 落盘走调用方的 saveLocked（与 normalizeUpstreamMode 同款）。
func normalizeEgressIPVersion(in *NodeInbound) {
	if in.UpstreamMode == "direct" {
		in.EgressIPVersion = ""
		return
	}
	switch strings.TrimSpace(in.EgressIPVersion) {
	case "v4", "v6":
		in.EgressIPVersion = strings.TrimSpace(in.EgressIPVersion)
	default:
		in.EgressIPVersion = "auto"
	}
}

// effectiveEgressIPVersion 一条入站生效的出口 IP 版本（v1.4.99）：
// 空串／非法值都按 auto；direct 入站也返回 auto（调用方只在有上游
// 的入站上用它，direct 上它没意义）。
func effectiveEgressIPVersion(in NodeInbound) string {
	switch strings.TrimSpace(in.EgressIPVersion) {
	case "v4":
		return "v4"
	case "v6":
		return "v6"
	default:
		return "auto"
	}
}

// 上游孪生（v1.4.100，C 链接）：孪生是原入站的另一条入站记录，tag＝
// 原 tag＋"-C"，只出 C 链接（走上游 SOCKS5 出口），原入站回直连。
// isUpstreamTwin 判一条入站是不是孪生；upstreamTwinTag 算原 tag 对
// 应的孪生 tag；upstreamTwinFor 在表里找某条原入站的孪生（没有返回 nil）。
func isUpstreamTwin(in NodeInbound) bool {
	return strings.TrimSpace(in.UpstreamTwinOf) != ""
}

func upstreamTwinTag(origTag string) string {
	return strings.TrimSpace(origTag) + "-C"
}

func upstreamTwinFor(inbounds []NodeInbound, origTag string) *NodeInbound {
	origTag = strings.TrimSpace(origTag)
	if origTag == "" {
		return nil
	}
	for i := range inbounds {
		if strings.TrimSpace(inbounds[i].UpstreamTwinOf) == origTag {
			return &inbounds[i]
		}
	}
	return nil
}

// effectiveUpstream 一条入站生效的上游（v1.4.100）：custom＝自己的
// 自定义上游，follow＝节点级上游，direct＝没有。ok＝false 时其余返
// 回值无意义（没配上游或地址／端口不全）。只读，不改入站。
func effectiveUpstream(in *NodeInbound, node *BackendNode) (host string, port int, user, pass string, mode string, ok bool) {
	if in == nil {
		return "", 0, "", "", "", false
	}
	switch strings.TrimSpace(in.UpstreamMode) {
	case "custom":
		host, port = strings.TrimSpace(in.UpstreamHost), in.UpstreamPort
		user, pass = in.UpstreamUsername, in.UpstreamPassword
		mode = "custom"
	case "follow":
		if node == nil {
			return "", 0, "", "", "", false
		}
		host, port = strings.TrimSpace(node.UpstreamHost), node.UpstreamPort
		user, pass = node.UpstreamUsername, node.UpstreamPassword
		mode = "follow"
	default:
		return "", 0, "", "", "", false
	}
	if host == "" || port < 1 || port > 65535 {
		return "", 0, "", "", "", false
	}
	return host, port, user, pass, mode, true
}

// UpstreamCap agent 上报的一条上游能力探测结果（v1.4.99，agent
// 0.1.18 起随 60 秒上报带 upstream_caps）：host／port 标识是哪个
// 上游（与入站生效的上游地址端口匹配）；ipv6＝经该上游连 IPv6
// 目标通不通，udp＝经该上游的 UDP ASSOCIATE 通不通；未探测到的
// 按 false 计（agent 不发这条记录时面板按“未探测”处理，不按
// 支持处理）。
type UpstreamCap struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	IPv6 bool   `json:"ipv6"`
	UDP  bool   `json:"udp"`
}

// upstreamCapFor 一条入站生效的上游的探测结果（v1.4.99）：按
// host:port 在节点上报的 UpstreamCaps 里匹配。direct 入站没有
// 上游、跟随节点但节点没配上游、自定义但地址没填时返回 nil；
// 上报里没有这条上游时也返回 nil（未探测到，按不支持处理）。
func upstreamCapFor(node *BackendNode, in *NodeInbound) *UpstreamCap {
	if node == nil || in == nil {
		return nil
	}
	var host string
	var port int
	switch in.UpstreamMode {
	case "custom":
		host, port = strings.TrimSpace(in.UpstreamHost), in.UpstreamPort
	case "follow":
		host, port = strings.TrimSpace(node.UpstreamHost), node.UpstreamPort
	default:
		return nil
	}
	if host == "" || port < 1 {
		return nil
	}
	for i := range node.UpstreamCaps {
		c := &node.UpstreamCaps[i]
		if strings.EqualFold(strings.TrimSpace(c.Host), host) && c.Port == port {
			return c
		}
	}
	return nil
}

// egressV6Selectable “只用 IPv6”这档能不能选（v1.4.99）：节点与
// 上游都有 v6 才能选，否则返回 false 与一句原因（前端据此置灰
// 选项并写明原因；后端保存时不硬拦——老 agent 还没上报探测结果
// 时管理员仍能先选，生效以 agent 侧为准，失败只会不通、绝不回
// 落直连）。原因文案不写具体节点名、IP、域名或数值（通用说法）。
func egressV6Selectable(node *BackendNode, in *NodeInbound) (bool, string) {
	if node == nil || in == nil {
		return false, "上游还没上报探测结果"
	}
	if in.UpstreamMode == "direct" {
		return false, "直连入站不用选出口 IP 版本"
	}
	if strings.TrimSpace(node.IPv6) == "" {
		return false, "节点没有 IPv6 地址"
	}
	// 跟随节点但节点没配上游、自定义但地址没填时，探测表里不可能
	// 有这条上游——先报这个原因，别报“还没上报探测结果”误导。
	if in.UpstreamMode == "follow" && strings.TrimSpace(node.UpstreamHost) == "" {
		return false, "节点没配上游"
	}
	if in.UpstreamMode == "custom" && (strings.TrimSpace(in.UpstreamHost) == "" || in.UpstreamPort < 1) {
		return false, "先填自定义上游地址与端口"
	}
	cap := upstreamCapFor(node, in)
	if cap == nil {
		return false, "上游还没上报探测结果"
	}
	if !cap.IPv6 {
		return false, "上游不支持 IPv6"
	}
	return true, ""
}

// ---------- §4.4 RelayRoute（中转路由） ----------

// BackendRelayRoute 一条中转路由（§4.4 字段全表；渲染、下发、增删改
// 接口见 node_relay.go，切片 8）。
type BackendRelayRoute struct {
	RelayID      int64  `json:"relay_id"`
	ListenAddr   string `json:"listen_addr"`
	RemoteNodeID int64  `json:"remote_node_id"`
	RemoteAddr   string `json:"remote_addr"`
	RemotePort   int    `json:"remote_port"`
	Proto        string `json:"proto"`
	UseUDP       bool   `json:"use_udp"`
	Transport    string `json:"transport"`
	Enabled      bool   `json:"enabled"`
}

// ---------- §4.5 Certificate（证书） ----------

// BackendCertificate 一张证书（§4.5 字段全表；切片 1 只有模型与
// 存储，证书表恒为空，签发与下发是切片 7 的事）。
type BackendCertificate struct {
	ID         int64  `json:"id"`
	Domain     string `json:"domain"`
	Mode       string `json:"mode"`
	Provider   string `json:"provider"`
	Expiry     int64  `json:"expiry"`
	CertPEMRef string `json:"cert_pem_ref"`
	KeyPEMRef  string `json:"key_pem_ref"`
	NodeID     int64  `json:"node_id"`
}

// ---------- 存储：$PANEL_HOME/nodes.json（600） ----------

type nodeBackendStoreData struct {
	NextID        int64                `json:"next_node_id"`
	NextInboundID int64                `json:"next_inbound_id"`
	Nodes         []*BackendNode       `json:"nodes"`
	DeletedIDs    []int64              `json:"deleted_ids"` // 删节点的墓碑：agent 再来拉时认得出“已删”，回空配置让它自停
	Routes        []BackendRelayRoute  `json:"routes"`
	Certs         []BackendCertificate `json:"certs"`
	// NextCertRef／NodeCerts 节点证书（v1.4.12，切片 7）：ref 计数器与
	// 元数据（证书文件另存 $PANEL_HOME/certs/node-<ref>.crt/.key，600 权限）。
	// 状态不落盘：列表按 ExpiresAt 现算（valid／expiring／expired），
	// 免得过期后存的状态 stale。
	NextCertRef int64      `json:"next_cert_ref"`
	NodeCerts   []NodeCert `json:"node_certs"`
}

type nodeBackendStore struct {
	mu        sync.Mutex
	path      string
	panelHome string
	data      nodeBackendStoreData
	// 节点 CA（懒加载，第一次用时生成或读盘；只存内存，不落别的盘）。
	caCert *x509.Certificate
	caKey  crypto.Signer
	caPool *x509.CertPool
}

func newNodeBackendStore(panelHome string) *nodeBackendStore {
	return &nodeBackendStore{panelHome: panelHome, path: filepath.Join(panelHome, "nodes.json"), data: nodeBackendStoreData{NextID: 1}}
}

func (n *nodeBackendStore) load() {
	b, err := os.ReadFile(n.path)
	if err != nil {
		return
	}
	var d nodeBackendStoreData
	if err := json.Unmarshal(b, &d); err != nil {
		return
	}
	if d.NextID < 1 {
		d.NextID = 1
	}
	if d.NextInboundID < 1 {
		d.NextInboundID = 1
	}
	if d.Nodes == nil {
		d.Nodes = []*BackendNode{}
	}
	if d.DeletedIDs == nil {
		d.DeletedIDs = []int64{}
	}
	if d.Routes == nil {
		d.Routes = []BackendRelayRoute{}
	}
	if d.Certs == nil {
		d.Certs = []BackendCertificate{}
	}
	if d.NextCertRef < 1 {
		d.NextCertRef = 1
	}
	if d.NodeCerts == nil {
		d.NodeCerts = []NodeCert{}
	}
	// v1.4.51 迁移：入站上游三档。老数据没有 upstream_mode（""），
	// 按旧 Upstream 开关迁移：没设过（nil）或开（true）→跟随节点，
	// 关（false）→直连；新入站建完就有档位，不用再迁。只改内存，
	// 下次 saveLocked 时自然落盘；崩溃丢了也无妨，下次加载重算。
	// 1.4.48 那段“节点配了上游就全开”已并进这里（nil→跟随节点；
	// 节点没配上游时跟随节点＝直连，与 1.4.46 整节点走上游的行
	// 为一致）；normalizeUpstreamMode 顺手把老 Upstream 开关同
	// 步成 mode==follow。
	for _, node := range d.Nodes {
		if node == nil {
			continue
		}
		for i := range node.Inbounds {
			normalizeUpstreamMode(&node.Inbounds[i])
		}
	}
	// v1.4.96 回填：1.4.95 建的中转专用 VLESS+REALITY 入站 Flow 存
	// 空，与订阅链接生成器的 vision 默认不一致，B 链接连不上；启
	// 动时把这类入站的 Flow 补成 xtls-rprx-vision。v1.4.97 起扩到
	// 普通 VLESS+REALITY 入站（手工新建的普通入站同样 Flow 为空、
	// A 链接连不上，见 backfillRelayVisionFlow）。只改内存，下次
	// saveLocked 时自然落盘（与上面 v1.4.51 迁移同款）；agent 配置
	// ETag 是版本＋内容哈希，Flow 一变 ETag 就变，agent 下次拉取
	// 必回 200，不用 bump ConfigVersion。XHTTP／HY2 不碰。
	for _, node := range d.Nodes {
		if node == nil {
			continue
		}
		for i := range node.Inbounds {
			backfillRelayVisionFlow(&node.Inbounds[i])
		}
	}
	// v1.4.100 迁移：上游孪生（C 链接）。老数据里上游配在原入站上
	// （原入站直接走上游），启动时把上游挪到孪生上、原入站回直连；
	// 孤儿孪生（原入站已删）清掉。只改内存，下次 saveLocked 时自
	// 然落盘；孪生是新增入站，agent 配置内容一变 ETag 就变，agent
	// 下次拉取必回 200，不用 bump ConfigVersion。hopPorts 段用面
	// 板默认值（启动时设置还没读到，用全局默认段 21000-30000 避
	// 让；sync 只用它排除跳跃段，端口分配不受影响）。
	for _, node := range d.Nodes {
		if node == nil {
			continue
		}
		nextID := func() int64 {
			if d.NextInboundID < 1 {
				d.NextInboundID = 1
			}
			id := d.NextInboundID
			d.NextInboundID++
			return id
		}
		_, _ = syncUpstreamTwins(node, defaultHopPorts, nextID)
	}
	n.data = d
}

func (n *nodeBackendStore) saveLocked() error {
	if n.data.Nodes == nil {
		n.data.Nodes = []*BackendNode{}
	}
	if n.data.DeletedIDs == nil {
		n.data.DeletedIDs = []int64{}
	}
	if n.data.Routes == nil {
		n.data.Routes = []BackendRelayRoute{}
	}
	if n.data.Certs == nil {
		n.data.Certs = []BackendCertificate{}
	}
	if n.data.NodeCerts == nil {
		n.data.NodeCerts = []NodeCert{}
	}
	b, err := json.MarshalIndent(n.data, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(n.path, b, 0o600)
}

// getNode 按 id 取节点（调用方须持有 n.mu；返回指针直接指内存，
// 调用方改完要调 saveLocked 落盘）。
func (n *nodeBackendStore) getNode(id int64) *BackendNode {
	for _, node := range n.data.Nodes {
		if node.ID == id {
			return node
		}
	}
	return nil
}

// isDeleted 该 id 是不是已删节点的墓碑。
func (n *nodeBackendStore) isDeleted(id int64) bool {
	for _, d := range n.data.DeletedIDs {
		if d == id {
			return true
		}
	}
	return false
}

// listNodes 节点列表（按 id 排序；返回拷贝，调用方随便改）。
func (n *nodeBackendStore) listNodes() []BackendNode {
	out := make([]BackendNode, 0, len(n.data.Nodes))
	for _, node := range n.data.Nodes {
		c := *node
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ---------- 入网令牌 ----------

// newJoinToken 生成一次性入网令牌（join_＋32 位十六进制）。
func newJoinToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("生成入网令牌失败：" + err.Error())
	}
	return "join_" + hex.EncodeToString(b[:])
}

func hashJoinToken(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

func verifyJoinToken(tok, hash string) bool {
	if tok == "" || hash == "" {
		return false
	}
	sum := sha256.Sum256([]byte(tok))
	want, err := hex.DecodeString(hash)
	if err != nil || len(want) != len(sum) {
		return false
	}
	return subtle.ConstantTimeCompare(sum[:], want) == 1
}

// ---------- 节点 CA（面板当 CA） ----------

// loadNodeCA 只读盘加载节点 CA（不生成）：给配置拉取的证书校验用——
// 校验路径绝不能因为 CA 不存在就地生成一个新 CA（那样签发与校验
// 用的就不是同一份 CA，验签永远失败，还会在奇怪的目录落文件）。
// 调用方须持有 n.mu。
func (n *nodeBackendStore) loadNodeCA() error {
	if n.caCert != nil && n.caKey != nil && n.caPool != nil {
		return nil
	}
	certPath, keyPath := filepath.Join(n.panelHome, "certs", "node-ca.crt"), filepath.Join(n.panelHome, "certs", "node-ca.key")
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return err
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return err
	}
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return fmt.Errorf("节点 CA 证书解析失败")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return fmt.Errorf("节点 CA 证书解析失败：%w", err)
	}
	kblock, _ := pem.Decode(keyPEM)
	if kblock == nil {
		return fmt.Errorf("节点 CA 私钥解析失败")
	}
	key, err := x509.ParseECPrivateKey(kblock.Bytes)
	if err != nil {
		return fmt.Errorf("节点 CA 私钥解析失败：%w", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	n.caCert, n.caKey, n.caPool = cert, key, pool
	return nil
}

// ensureNodeCA 读盘或生成节点 CA（ECDSA P-256，10 年，CN 固定）。
// 只在第一次用时做，之后缓存在内存里。调用方须持有 n.mu。
func (n *nodeBackendStore) ensureNodeCA(panelHome string) error {
	if n.caCert != nil && n.caKey != nil && n.caPool != nil {
		return nil
	}
	if err := n.loadNodeCA(); err == nil {
		return nil
	}
	// 生成新 CA（私钥只写盘一次，之后只读）。
	dir := filepath.Join(panelHome, "certs")
	certPath, keyPath := filepath.Join(dir, "node-ca.crt"), filepath.Join(dir, "node-ca.key")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "zhexuexi-panel node CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Duration(nodeBackendCertYears) * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := writeFileAtomic(certPath, certPEM, 0o644); err != nil {
		return err
	}
	if err := writeFileAtomic(keyPath, keyPEM, 0o600); err != nil {
		return err
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	n.caCert, n.caKey, n.caPool = cert, key, pool
	return nil
}

// issueNodeClientCert 给节点签发 mTLS 客户端证书（ECDSA P-256，
// CN=node-<id>，ClientAuth 用途，10 年）。私钥只返回给 agent 一次，
// 面板不存它；轮换靠重新入网。
func (n *nodeBackendStore) issueNodeClientCert(panelHome string, nodeID int64) (certPEM, keyPEM []byte, err error) {
	if err := n.ensureNodeCA(panelHome); err != nil {
		return nil, nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: fmt.Sprintf("node-%d", nodeID)},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Duration(nodeBackendCertYears) * 365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, n.caCert, &key.PublicKey, n.caKey)
	if err != nil {
		return nil, nil, err
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM, nil
}

// verifyNodeClientCert 验请求带的节点证书：
// 请求须走 TLS 且带证书；叶子证书须由节点 CA 签发、用途 ClientAuth、
// CN=node-<id>。验不过返回 ok=false（调用方按旧接口继续走）。
// 注意：主监听只设 RequestClientCert（要证书但不强制），校验在这里
// 手工做——没证书的浏览器与旧 agent 不受影响。CA 不存在时验不过
// （fail closed），绝不在校验路径生成新 CA。
func (n *nodeBackendStore) verifyNodeClientCert(r *http.Request) (nodeID int64, ok bool) {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		return 0, false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.loadNodeCA(); err != nil {
		return 0, false
	}
	leaf := r.TLS.PeerCertificates[0]
	if _, err := leaf.Verify(x509.VerifyOptions{
		Roots:       n.caPool,
		CurrentTime: time.Now(),
		KeyUsages:   []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}); err != nil {
		return 0, false
	}
	name := strings.TrimSpace(leaf.Subject.CommonName)
	if !strings.HasPrefix(name, "node-") {
		return 0, false
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(name, "node-"), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// ---------- 配置文档与 ETag ----------

// NodeConfigUser 下发给 agent 的一条用户记录（§4.1 字段子集）：
// 订阅记录的计量子集。UserID 与面板内部的订阅标识一致
// （"subuser:su-…" / "merged:ms-…"）；VLESSUUID 是该用户在这个
// 节点上的 UUID（按节点地址从 NodeUUIDs 里取，缺失时现生成并写回
// config，只补不剪）；Email 是 Xray user>>> 统计钥匙。
type NodeConfigUser struct {
	UserID    string `json:"user_id"`
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	VLESSUUID string `json:"vless_uuid"`
	Disabled  bool   `json:"disabled"`
	// Inbounds 该用户被指派的入站 tag 列表（v1.4.4，切片 4，四级指派
	// 的入站级）：空 = 全部入站；老 agent 不认这个字段时直接忽略、即
	// 全入站，保持兼容；新 agent（0.1.4 起）按它渲染用户列表。
	Inbounds []string `json:"inbounds,omitempty"`
}

// nodeCertDoc 下发给 agent 的一张证书（切片 7 约定形状）：ref 与入站
// 的 CertRef 对得上，crt／key 是 PEM 内容。只含本节点 TLS 入站引用的
// 证书（引用了但不存在／已过期的不发，agent 侧按 interim 契约
// fail-closed 跳过该入站）。
type nodeCertDoc struct {
	Ref int64  `json:"ref"`
	Crt string `json:"crt"`
	Key string `json:"key"`
}

// nodeUpstreamDoc 下发给 agent 的上游代理（v1.4.46）：只在节点配了
// 上游时下发；无上游时 configDocOf 里不填（omitempty），老 agent
// 忽略未知字段、新 agent 读它。
type nodeUpstreamDoc struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// TargetAgentAsset 目标 agent 版本的分架构下载信息（v1.4.53）：面板设置
// 目标版本时当场去 GitHub 拉 .sha256 校验后存下；agent 按自身 GOARCH 取
// 一份，下载二进制后验 SHA-256。URL 与安装脚本同款模板：
// https://github.com/nbbk/zhexuexi-node-backend/releases/download/v<V>/node-backend-<arch>
type TargetAgentAsset struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// nodeAgentUpgradeDoc 下发给 agent 的升级目标（v1.4.53）：目标版本＋分架构
// 下载信息；目标为空时整个字段不下发（omitempty），老 agent 直接忽略。
type nodeAgentUpgradeDoc struct {
	TargetVersion string `json:"target_version"`
	Assets map[string]TargetAgentAsset `json:"assets"`
}

// nodeBackendConfigDoc 下发给 agent 的配置文档（§6.4 形状；
// 切片 7：证书随配置下发（certs[]，只含本节点 TLS 入站引用的证书）。
type nodeBackendConfigDoc struct {
	ConfigVersion int64            `json:"config_version"`
	Inbounds      []NodeInbound    `json:"inbounds"`
	Users         []NodeConfigUser `json:"users"`
	Certs         []nodeCertDoc    `json:"certs"`
	Upstream      *nodeUpstreamDoc `json:"upstream,omitempty"`
	AgentUpgrade  *nodeAgentUpgradeDoc `json:"agent_upgrade,omitempty"`
	// 看门狗设置（v1.4.75）：指针＋omitempty，agent 侧同款指针字段；
	// 面板恒下发（见 handleNodeBackendConfig），老 agent 不认直接忽略。
	WatchdogEnabled          *bool `json:"watchdog_enabled,omitempty"`
	WatchdogThresholdPercent *int  `json:"watchdog_threshold_percent,omitempty"`
	WatchdogConsecutive       *int  `json:"watchdog_consecutive,omitempty"`
	// 端口跳跃全局默认段（v1.4.76，②）：指针＋omitempty；面板恒下发，
	// 入站没单独填 HopPorts 时 agent 用这个；老 agent 不认直接忽略。
	HopPorts *string `json:"hop_ports,omitempty"`
}

// configETag 配置文档的强 ETag：版本＋内容哈希。
// v1.4.53：后缀 -u1 是一次性格式标记——1.4.53 之前 handleNodeBackendConfig
// 手拼响应体漏发 upstream 字段（只算进哈希、没写进 body），跟随节点模式的
// 入站因此一直在 agent 侧走直连；旧 ETag 必须全部失效一次，让各节点下次
// 拉取都回 200，把上游配置真正发下去。之后 ETag 格式不再变。
func configETag(doc nodeBackendConfigDoc) string {
	b, _ := json.Marshal(doc)
	sum := sha256.Sum256(b)
	return `"` + fmt.Sprintf("v%d-%s-u1", doc.ConfigVersion, hex.EncodeToString(sum[:])) + `"`
}

// etagMatches If-None-Match 里有没有这个 ETag（弱校验 W/ 前缀也认，
// 多值逐个比对；与 handleNodeUsers 同款写法）。
func etagMatches(inm, etag string) bool {
	for _, v := range strings.Split(inm, ",") {
		v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "W/"))
		if v == etag {
			return true
		}
	}
	return false
}

// configDocOf 该节点的配置文档（切片 7：入站、用户、证书都下发）。
// users 由调用方从订阅用户表组装（见 nodeBackendUsersForNode）。
// 证书绑定在下发时解析（不存入站里）：TLS 入站按域名（Domain，没有
// 就用 SNI）找本节点有效的证书，找到就把 cert_ref 写进该入站、把 PEM
// 放进 certs[]；找不到、过期、文件缺失都不发，入站 cert_ref 留 0，
// agent 侧按 interim 契约 fail-closed 跳过该入站（不渲染无证书的
// TLS 入站）。调用方须持有 n.mu（读 NodeCerts 与证书文件）。
func (n *nodeBackendStore) configDocOf(node *BackendNode, users []NodeConfigUser) nodeBackendConfigDoc {
	inbounds := node.Inbounds
	if inbounds == nil {
		inbounds = []NodeInbound{}
	}
	if users == nil {
		users = []NodeConfigUser{}
	}
	// 拷贝一份再写 cert_ref，不动节点里存的入站（绑定是下发时现算的，
	// 续签换证书不用改入站）。
	out := make([]NodeInbound, len(inbounds))
	copy(out, inbounds)
	// v1.4.51：下发前归一化上游三档——老数据入站没有 upstream_mode
	// 时这里补上（跟随节点／直连），老 Upstream 开关同步成
	// mode==follow，供老 agent 0.1.12 按旧口径读。
	for i := range out {
		normalizeUpstreamMode(&out[i])
	}
	// v1.4.76，③：有 IPv6 的节点，监听默认走双栈 "::"（Xray 与 sing-box
	// 共用 inboundListen，空值默认 "0.0.0.0" 只绑 v4；"::" 下发后 agent
	// 侧绑双栈，逐台验 v4 映射仍通）。只动没显式填过的（空或 0.0.0.0），
	// 管理员手填了指定 IP 的不动；无 v6 的节点（9929）原样不动。
	if strings.TrimSpace(node.IPv6) != "" {
		for i := range out {
			if l := strings.TrimSpace(out[i].Listen); l == "" || l == "0.0.0.0" {
				out[i].Listen = "::"
			}
		}
	}
	now := time.Now()
	certs := []nodeCertDoc{}
	seen := map[int64]bool{}
	for i := range out {
		domain, ok := inboundCertDomain(out[i])
		if !ok {
			continue
		}
		cert := n.nodeCertForDomain(domain, now)
		if cert == nil {
			continue
		}
		if seen[cert.Ref] {
			out[i].CertRef = cert.Ref
			continue
		}
		crt, key, err := n.readNodeCertFiles(cert.Ref)
		if err != nil {
			// 文件缺失／损坏：当作没有这张证书，入站 cert_ref 留 0。
			continue
		}
		seen[cert.Ref] = true
		out[i].CertRef = cert.Ref
		certs = append(certs, nodeCertDoc{Ref: cert.Ref, Crt: string(crt), Key: string(key)})
	}
	return nodeBackendConfigDoc{
		ConfigVersion: node.ConfigVersion,
		Inbounds:      out,
		Users:         users,
		Certs:         certs,
		Upstream:      nodeUpstreamDocOf(node),
	}
}

// nodeUpstreamDocOf 该节点的上游代理下发对象（v1.4.46）：
// UpstreamHost 为空＝没配上游，返回 nil、不下发（omitempty），
// 与现在完全一致（直连）；配了就下发 host／port／用户名／密码。
func nodeUpstreamDocOf(node *BackendNode) *nodeUpstreamDoc {
	if strings.TrimSpace(node.UpstreamHost) == "" {
		return nil
	}
	return &nodeUpstreamDoc{
		Host:     strings.TrimSpace(node.UpstreamHost),
		Port:     node.UpstreamPort,
		Username: node.UpstreamUsername,
		Password: node.UpstreamPassword,
	}
}

// nodeHasUser 该节点发不发这个用户（v1.4.2，切片 3）：
// UserIDs 为 nil = 全部用户；非 nil = 只看列表里有没有这个键。
func nodeHasUser(node *BackendNode, key string) bool {
	if node.UserIDs == nil {
		return true
	}
	for _, k := range node.UserIDs {
		if k == key {
			return true
		}
	}
	return false
}

// nodeBackendUsersForNode 该节点的用户列表（v1.4.2，切片 3：按
// BackendNode.UserIDs 指派过滤；nil = 全部未停用用户，保留切片 2
// 行为）。v1.4.4 再过一道用户侧四级指派门（backendAssignAllows，
// 默认全部），入站级指派写进每条记录的 Inbounds（空 = 全部入站）。
// UUID 按节点地址取 NodeUUIDs，缺失时现生成并写回 config
// （只补不剪，与 ensureNodeUUIDs 同款语义）。
// 调用方须持有 opMu（写 config 用）；返回 changed 表示 config 被改过，
// 调用方负责 saveConfig 落盘。
func (s *Server) nodeBackendUsersForNode(node *BackendNode) ([]NodeConfigUser, bool) {
	changed := false
	users := make([]NodeConfigUser, 0, len(s.cfg.SubUsers)+len(s.cfg.IndependentMergedSubs))
	for i := range s.cfg.SubUsers {
		u := &s.cfg.SubUsers[i]
		if u.Disabled {
			continue
		}
		if !nodeHasUser(node, userSubKey("subuser", u.ID)) {
			continue
		}
		// v1.4.4，四级指派：用户侧的第二道门（默认全部，不过滤）。
		if !s.backendAssignAllows(u.BackendScope, u.BackendTargets, u.GroupID, node) {
			continue
		}
		// v1.4.48：生效节点勾选非空时只出有条目的节点（跟订阅链接
		// 同口径）；否则订阅上不显示、UUID 还在节点上能连。
		effNodeSel := s.effectiveNodeSelectionForSubUser(u)
		if !selectionNodeInScope(effNodeSel, node) {
			continue
		}
		uuids, c := ensureNodeUUIDs(u.NodeUUIDs, []string{node.Address})
		if c {
			u.NodeUUIDs = uuids
			changed = true
		}
		users = append(users, NodeConfigUser{
			UserID: userSubKey("subuser", u.ID), Kind: "subuser", ID: u.ID,
			Name: u.Name, Email: nodeUserEmail("subuser", u.ID),
			VLESSUUID: uuids[node.Address],
			// v1.4.47：勾选里的入站收窄与四级指派取交集，文档与订阅
			// 口径一致（不收窄时 intersectAllowed 原样返回，不动）。
			Inbounds: intersectAllowed(backendAssignInbounds(u.BackendScope, u.BackendTargets, node), selectionInboundsForNode(effNodeSel, node)),
		})
	}
	for i := range s.cfg.IndependentMergedSubs {
		ims := &s.cfg.IndependentMergedSubs[i]
		if ims.Disabled {
			continue
		}
		if !nodeHasUser(node, indMergedSubKey(ims.ID)) {
			continue
		}
		// v1.4.4，四级指派：用户侧的第二道门（默认全部，不过滤；独立
		// 合并订阅没有分组，组级指派不可用）。
		if !s.backendAssignAllows(ims.BackendScope, ims.BackendTargets, "", node) {
			continue
		}
		// v1.4.48：同上，生效节点勾选非空时只出有条目的节点。
		effNodeSel := selectionNodeEntries(ims.Selection)
		if !selectionNodeInScope(effNodeSel, node) {
			continue
		}
		uuids, c := ensureNodeUUIDs(ims.NodeUUIDs, []string{node.Address})
		if c {
			ims.NodeUUIDs = uuids
			changed = true
		}
		users = append(users, NodeConfigUser{
			UserID: indMergedSubKey(ims.ID), Kind: "indmerged", ID: ims.ID,
			Name: ims.Name, Email: nodeUserEmail("indmerged", ims.ID),
			VLESSUUID: uuids[node.Address],
			// v1.4.47：同上，勾选收窄与指派取交集（独立合并订阅的
			// 指派本就是勾选同步过去的，这里是同一集合再交一次）。
			Inbounds: intersectAllowed(backendAssignInbounds(ims.BackendScope, ims.BackendTargets, node), selectionInboundsForNode(effNodeSel, node)),
		})
	}
	return users, changed
}

// ---------- 管理接口（会话认证） ----------

// handleNodesCreate POST /api/v1/nodes：建节点（发入网令牌＋安装命令）。
// 入网令牌只在返回里出现一次，面板只存哈希；审计里不记令牌。
func (s *Server) handleNodesCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		Address string `json:"address"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	name := strings.TrimSpace(req.Name)
	addr := strings.TrimSpace(req.Address)
	if name == "" || addr == "" {
		writeJSON(w, 400, errResp("名字与地址都要填"))
		return
	}
	if len(name) > 64 {
		writeJSON(w, 400, errResp("名字最多 64 个字"))
		return
	}
	if !s.tryOpLock(w) {
		return
	}
	defer s.opMu.Unlock()
	s.nodes.mu.Lock()
	defer s.nodes.mu.Unlock()
	// 同名或同地址的节点不许重复建（地址是节点的身份，撞了分不清）。
	for _, node := range s.nodes.data.Nodes {
		if node.Name == name {
			writeJSON(w, 400, errResp("已有同名节点"))
			return
		}
		if node.Address == addr {
			writeJSON(w, 400, errResp("已有同地址节点"))
			return
		}
	}
	token := newJoinToken()
	node := &BackendNode{
		ID:            s.nodes.data.NextID,
		Name:          name,
		Address:       addr,
		ConfigVersion: 1,
		Inbounds:      []NodeInbound{},
		// UserIDs 显式空（§5.3：老用户不自动上新节点，须在“发到节点”
		// 里手动勾；nil = 全部用户只留给 1.4.2 之前建的老节点）。
		UserIDs:          []string{},
		JoinTokenHash:    hashJoinToken(token),
		JoinTokenExpires: time.Now().Add(nodeBackendJoinTokenTTL).Unix(),
		CreatedAt:        time.Now().Unix(),
	}
	s.nodes.data.NextID++
	s.nodes.data.Nodes = append(s.nodes.data.Nodes, node)
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "新建节点", fmt.Sprintf("节点 %d %s", node.ID, node.Name), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{
		"node_id": node.ID, "join_token": token,
		"install_command": s.nodeInstallCommand(r, node.ID, token),
		"expires_at":      time.Unix(node.JoinTokenExpires, 0).UTC().Format(time.RFC3339),
	}))
}

// nodeInstallCommand 一键安装命令（面板地址取本次请求的 Host——
// 管理员正用这个地址看面板，agent 用同一地址连回来才通）。
// 带 --node-id：join 请求体要求 node_id，agent 侧是必填参数。
// 有 curl 用 curl 拉脚本，没有 curl 用 wget 兜底（wget -qO-），两个
// 都没有就明说请先装 curl 或 wget、exit 1（不要静默成功、不要空跑
// bash）。保持一行可复制粘贴；curl 与 wget 两个分支的脚本 URL 与
// 参数（--panel／--node-id／--token）原样相同。
func (s *Server) nodeInstallCommand(r *http.Request, nodeID int64, token string) string {
	scheme := "http"
	if s.cfg.HTTPSEnabled {
		scheme = "https"
	}
	panelURL := scheme + "://" + r.Host
	args := fmt.Sprintf("--panel %s --node-id %d --token %s", panelURL, nodeID, token)
	script := "https://raw.githubusercontent.com/nbbk/zhexuexi-node-backend/main/install-node-backend.sh"
	return fmt.Sprintf("if command -v curl >/dev/null 2>&1; then curl -fsSL %s | bash -s -- %s; elif command -v wget >/dev/null 2>&1; then wget -qO- %s | bash -s -- %s; else echo '请先安装 curl 或 wget' >&2; exit 1; fi", script, args, script, args)
}

// nodeRowForList 节点列表里的一行（§4.6 字段＋健康）。
// backend_health 是上报健康（v1.4.4）：按最后上报时间算 staleness，
// 与 health（配置拉取心跳）分开算、互不干扰；v1.4.74 起带最近一次
// TLS 探活（tls_probe）。
func (s *Server) nodeRowForList(n BackendNode) map[string]any {
	lastSeen := ""
	if n.LastSeen != 0 {
		lastSeen = time.Unix(n.LastSeen, 0).UTC().Format(time.RFC3339)
	}
	return map[string]any{
		"id": n.ID, "name": n.Name, "address": n.Address,
		"agent_version": n.AgentVersion, "xray_version": n.XrayVersion,
		"singbox_version": n.SingBoxVersion, "health": nodeHealth(&n),
		"backend_health": s.nodeBackendHealthMapWithTLS(&n, time.Now()),
		"last_seen":      lastSeen, "config_version": n.ConfigVersion,
		"link_mode": n.LinkMode,
		// IPv6（v1.4.79）：列表角标与详情开关的来源；ipv6_enabled 为
		// nil 时前端按默认开处理（与后端 ipv6Enabled 同款口径）。
		"ipv6": n.IPv6, "ipv6_enabled": n.IPv6Enabled,
		// 上游 SOCKS5（v1.4.46）：详情页据此显示出口方式（直连／经上游
		// host:port）；密码不进列表／详情接口，只给 has_password。
		"upstream_host": n.UpstreamHost, "upstream_port": n.UpstreamPort,
		"upstream_username":     n.UpstreamUsername,
		"upstream_has_password": n.UpstreamPassword != "",
		"joined":                n.Joined,
		"created_at":            time.Unix(n.CreatedAt, 0).UTC().Format(time.RFC3339),
		"user_count":            0,
	}
}

// handleNodesList GET /api/v1/nodes：节点列表。
func (s *Server) handleNodesList(w http.ResponseWriter, r *http.Request) {
	s.nodes.mu.Lock()
	rows := make([]map[string]any, 0, len(s.nodes.data.Nodes))
	for _, node := range s.nodes.listNodes() {
		// v1.4.53：目标 agent 版本随行下发，前端据此标落后提醒；目标为空
		// 时只显示版本号、不标提醒。
		row := s.nodeRowForList(node)
		row["target_agent_version"] = s.cfg.TargetAgentVersion
		rows = append(rows, row)
	}
	s.nodes.mu.Unlock()
	writeJSON(w, 200, okResp(map[string]any{"nodes": rows}))
}

// nodeDetailPayload 节点详情的返回体（v1.4.19）：handleNodesGet 与被管端
// central/nodes/{id} 共用同一份形状——节点行、入站（私钥不返回，
// 切片 2）、流量块（本期按人合计＋各入站总量）与上报健康块。调用方须
// 持有 nodes.mu。
func (s *Server) nodeDetailPayload(node *BackendNode) map[string]any {
	// v1.4.53：目标 agent 版本随行下发（与列表同款）。被管端详情
	// （handleCentralNodeDetail）走远程面板自己的 s.cfg，远程行的目标来
	// 自远程面板、本地不代填；本地详情走本地 s.cfg。
	nodeRow := s.nodeRowForList(*node)
	nodeRow["target_agent_version"] = s.cfg.TargetAgentVersion
	return map[string]any{
		"node": nodeRow, "inbounds": sanitizedInbounds(node.Inbounds), "users": []any{},
		"traffic": s.nodeBackendTrafficBlock(node), "backend_health": s.nodeBackendHealthMapWithTLS(node, time.Now()),
		// 上游能力探测（v1.4.99）：节点详情页“上游 SOCKS5 代理”一节
		// 据此显示每条上游的 IPv6／UDP 探测结果；空＝从没收到过，
		// 前端显示“未探测”。
		"upstream_caps": node.UpstreamCaps, "upstream_caps_at": node.UpstreamCapsAt,
	}
}

// handleNodesGet GET /api/v1/nodes/{id}：节点详情。
func (s *Server) handleNodesGet(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	s.nodes.mu.Lock()
	node := s.nodes.getNode(id)
	if node == nil {
		s.nodes.mu.Unlock()
		writeJSON(w, 404, errResp("节点不存在"))
		return
	}
	payload := s.nodeDetailPayload(node)
	s.nodes.mu.Unlock()
	writeJSON(w, 200, okResp(payload))
}

// handleNodeLinkMode PUT /api/v1/nodes/{id}/link-mode（v1.4.25）：改节点
// 的订阅链接模式。body {"link_mode": "direct"|"relay"|"both"}，空串当
// both（重置为默认）；其它值 400 并直白说明可选值。只影响面板侧拼
// 订阅（backendSubLinksForUser 按它决定出直连／中转／两者），不影响
// agent 配置：不 bump 节点 ConfigVersion，只落盘 nodes.json
// （s.nodes.saveLocked；节点存在 nodes.json 里，不在 config.json 里，
// saveConfig 存不到它）。
func (s *Server) handleNodeLinkMode(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	var req struct {
		LinkMode string `json:"link_mode"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	mode := strings.TrimSpace(req.LinkMode)
	if mode == "" {
		mode = "both"
	}
	if mode != "direct" && mode != "relay" && mode != "both" {
		writeJSON(w, 400, errResp("链接模式不对：只能是 direct（只出直连）、relay（只出中转）或 both（两者都出）"))
		return
	}
	if !s.tryOpLock(w) {
		return
	}
	defer s.opMu.Unlock()
	s.nodes.mu.Lock()
	defer s.nodes.mu.Unlock()
	node := s.nodes.getNode(id)
	if node == nil {
		writeJSON(w, 404, errResp("节点不存在"))
		return
	}
	node.LinkMode = mode
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	writeJSON(w, 200, okResp(map[string]any{"node_id": id, "link_mode": mode}))
}

// handleNodeIPv6Enabled PUT /api/v1/nodes/{id}/ipv6-enabled（v1.4.79）：
// 改节点的 IPv6 开关。body {"ipv6_enabled": true|false}，缺字段 400
// （布尔值不能拿空串当默认，得显式传）。true＝默认行为（有 v6 的节点
// 出 -v6 链接）；false＝关掉，订阅不再出这台节点的 -v6 链接、只出 v4。
// 只影响面板侧拼订阅（backendInboundV6Link 按它门控），不影响 agent
// 配置：不 bump 节点 ConfigVersion，只落盘 nodes.json（LinkMode 同款）。
func (s *Server) handleNodeIPv6Enabled(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	var req struct {
		IPv6Enabled *bool `json:"ipv6_enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	if req.IPv6Enabled == nil {
		writeJSON(w, 400, errResp("ipv6_enabled 不对：只能是 true（开）或 false（关）"))
		return
	}
	if !s.tryOpLock(w) {
		return
	}
	defer s.opMu.Unlock()
	s.nodes.mu.Lock()
	defer s.nodes.mu.Unlock()
	node := s.nodes.getNode(id)
	if node == nil {
		writeJSON(w, 404, errResp("节点不存在"))
		return
	}
	node.IPv6Enabled = req.IPv6Enabled
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	writeJSON(w, 200, okResp(map[string]any{"node_id": id, "ipv6_enabled": *req.IPv6Enabled}))
}

// handleNodeUpstream PUT /api/v1/nodes/{id}/upstream（v1.4.46）：改节点
// 的上游 SOCKS5 代理。body {"upstream_host","upstream_port",
// "upstream_username","upstream_password"}。
// 地址留空＝停用上游（4 个字段全清，改回直连）；地址非空时须是 IP 或
// 域名（validIPOrDomain）、端口 1–65535。用户名／密码留空的语义与
// SOCKS5 入站编辑同款：地址没换时留空＝不改；换了地址后留空＝新上游
// 没配这项（旧凭证不带到新地址上）。上游影响 agent 出站配置：
// 有变化就 bump 节点 ConfigVersion（入站编辑同款；LinkMode 那种
// 不 bump 是例外，只因它只影响面板侧拼订阅）。
func (s *Server) handleNodeUpstream(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	var req struct {
		Host     string `json:"upstream_host"`
		Port     int    `json:"upstream_port"`
		Username string `json:"upstream_username"`
		Password string `json:"upstream_password"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	host := strings.TrimSpace(req.Host)
	username := strings.TrimSpace(req.Username)
	password := req.Password // 密码不 TrimSpace（空格可能是密码的一部分）
	if host != "" {
		if !validIPOrDomain(host) {
			writeJSON(w, 400, errResp("上游地址不对：填 IP 或域名"))
			return
		}
		if !validPort(req.Port) {
			writeJSON(w, 400, errResp("上游端口要在 1–65535 之间"))
			return
		}
		if len(username) > 128 {
			writeJSON(w, 400, errResp("上游用户名最多 128 个字"))
			return
		}
		if len(password) > 256 {
			writeJSON(w, 400, errResp("上游密码最多 256 个字"))
			return
		}
	}
	if !s.tryOpLock(w) {
		return
	}
	defer s.opMu.Unlock()
	s.nodes.mu.Lock()
	defer s.nodes.mu.Unlock()
	node := s.nodes.getNode(id)
	if node == nil {
		writeJSON(w, 404, errResp("节点不存在"))
		return
	}
	hostChanged := host != node.UpstreamHost
	newUsername, newPassword := username, password
	if host == "" {
		// 停用：用户名／密码跟着全清。
		newUsername, newPassword = "", ""
	} else if !hostChanged {
		// 地址没换：用户名／密码留空＝不改（SOCKS5 入站编辑同款）。
		if username == "" {
			newUsername = node.UpstreamUsername
		}
		if password == "" {
			newPassword = node.UpstreamPassword
		}
	}
	// 换了地址：留空＝新上游没配这项，旧凭证不带过去。
	changed := hostChanged || req.Port != node.UpstreamPort ||
		newUsername != node.UpstreamUsername || newPassword != node.UpstreamPassword
	node.UpstreamHost = host
	if host == "" {
		node.UpstreamPort = 0
	} else {
		node.UpstreamPort = req.Port
	}
	node.UpstreamUsername = newUsername
	node.UpstreamPassword = newPassword
	// v1.4.51：入站上游三档已有 mode 字段，load() 启动时已迁移完；
	// 这里只做防御性归一化（万一有没经过 load() 的老记录）。节点
	// 上游新配／停用不改任何入站的档位：跟随节点的入站本来就走
	// 它，没配时跟随节点＝直连；自定义／直连的入站本来就不走它。
	// （1.4.48 那段“新配上游时没设过的开关全开”已由 load() 的
	// 三档迁移替代，不再需要。）
	for i := range node.Inbounds {
		normalizeUpstreamMode(&node.Inbounds[i])
	}
	// 上游孪生（v1.4.100，C 链接）：节点级上游新配／停用时，跟随节
	// 点的入站要建／删孪生（新配→建，停用→删），原入站回直连。
	// 这里不跑 validateInboundList：孪生字段从已校验过的原入站复
	// 制、端口由分配器保证不冲突，而库里可能有绕过创建校验的老数
	// 据（例如 SS 入站缺密码），全表校验会把配上游本身拦成 500。
	if twinChanged, err := syncUpstreamTwins(node, s.hopPortsSettings(), s.nodes.nextInboundIDLocked); err != nil {
		writeJSON(w, 500, errResp("同步上游孪生失败："+err.Error()))
		return
	} else if twinChanged {
		changed = true
	}
	if changed {
		s.nodes.bumpNodeConfigVersionLocked(node)
	}
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "修改上游代理", fmt.Sprintf("节点 %d %s", node.ID, node.Name), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{
		"node_id": id, "upstream_host": node.UpstreamHost, "upstream_port": node.UpstreamPort,
		"upstream_username": node.UpstreamUsername, "upstream_has_password": node.UpstreamPassword != "",
		"config_version": node.ConfigVersion,
	}))
}

// handleNodesDelete DELETE /api/v1/nodes/{id}：删除节点。
// 先查有没有 RelayRoute 指向它：有且没勾“一起删路由”时拒绝并列出
// 路由（切片 1 路由表恒为空，这段是给切片 8 的校验先落位）。
// 删节点只删节点记录与入网状态：流量历史（user_traffic.json）保留，
// 墓碑留下——agent 再来拉时认得出“已删”，回空配置让它自停。
func (s *Server) handleNodesDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	var req struct {
		DeleteRoutes bool `json:"delete_routes"`
	}
	if r.ContentLength != 0 {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := decodeJSON(r, &req); err != nil {
			writeJSON(w, 400, errResp("请求格式不对"))
			return
		}
	}
	if !s.tryOpLock(w) {
		return
	}
	defer s.opMu.Unlock()
	s.nodes.mu.Lock()
	defer s.nodes.mu.Unlock()
	node := s.nodes.getNode(id)
	if node == nil {
		writeJSON(w, 404, errResp("节点不存在"))
		return
	}
	var orphans []BackendRelayRoute
	for _, rt := range s.nodes.data.Routes {
		if rt.RemoteNodeID == id {
			orphans = append(orphans, rt)
		}
	}
	if len(orphans) > 0 && !req.DeleteRoutes {
		writeJSON(w, 400, map[string]any{
			"ok": false, "error": "有中转路由指向该节点", "orphan_routes": orphans,
		})
		return
	}
	kept := s.nodes.data.Nodes[:0]
	for _, nd := range s.nodes.data.Nodes {
		if nd.ID != id {
			kept = append(kept, nd)
		}
	}
	s.nodes.data.Nodes = kept
	s.nodes.data.DeletedIDs = append(s.nodes.data.DeletedIDs, id)
	if req.DeleteRoutes {
		routes := s.nodes.data.Routes[:0]
		for _, rt := range s.nodes.data.Routes {
			if rt.RemoteNodeID != id {
				routes = append(routes, rt)
			}
		}
		s.nodes.data.Routes = routes
	}
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	// v1.4.18，切片 8：一起删了路由就重下发一次，把段从 config.toml
	// 里撤掉（不然段残留、realm 还在往已删节点转）。下发失败不回滚
	// 删除（节点已删），只把错误透给用户、留“重新下发”重试。
	applied, applyErr := false, ""
	if req.DeleteRoutes && len(orphans) > 0 {
		applied, applyErr = s.applyAfterRouteChangeLocked()
	}
	s.audit(s.currentUser(r), "删除节点", fmt.Sprintf("节点 %d %s", node.ID, node.Name), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{"deleted_id": id, "deleted_routes": len(orphans), "applied": applied, "apply_error": applyErr}))
}

// handleNodesRegenJoinToken POST /api/v1/nodes/{id}/join-token：
// 重新生成入网令牌（节点重装时用；旧令牌立即作废）。
func (s *Server) handleNodesRegenJoinToken(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	if !s.tryOpLock(w) {
		return
	}
	defer s.opMu.Unlock()
	s.nodes.mu.Lock()
	defer s.nodes.mu.Unlock()
	node := s.nodes.getNode(id)
	if node == nil {
		writeJSON(w, 404, errResp("节点不存在"))
		return
	}
	token := newJoinToken()
	node.JoinTokenHash = hashJoinToken(token)
	node.JoinTokenExpires = time.Now().Add(nodeBackendJoinTokenTTL).Unix()
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "重新生成入网令牌", fmt.Sprintf("节点 %d %s", node.ID, node.Name), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{
		"node_id": node.ID, "join_token": token,
		"install_command": s.nodeInstallCommand(r, node.ID, token),
		"expires_at":      time.Unix(node.JoinTokenExpires, 0).UTC().Format(time.RFC3339),
	}))
}

// ---------- agent 接口：入网换证 ----------

// handleNodeBackendJoin POST /api/v1/node-backend/join：
// agent 拿一次性入网令牌换长期身份（mTLS 客户端证书）。
// 不走会话认证——令牌本身就是鉴权；令牌验过即作废，只能用一次。
func (s *Server) handleNodeBackendJoin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NodeID int64  `json:"node_id"`
		Token  string `json:"token"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	if req.NodeID <= 0 || strings.TrimSpace(req.Token) == "" {
		writeJSON(w, 400, errResp("node_id 与 token 都要填"))
		return
	}
	if !s.tryOpLock(w) {
		return
	}
	defer s.opMu.Unlock()
	s.nodes.mu.Lock()
	defer s.nodes.mu.Unlock()
	node := s.nodes.getNode(req.NodeID)
	if node == nil {
		writeJSON(w, 404, errResp("节点不存在"))
		return
	}
	if !verifyJoinToken(req.Token, node.JoinTokenHash) || time.Now().Unix() > node.JoinTokenExpires {
		writeJSON(w, 400, errResp("入网令牌不对或已过期，请在面板上重新生成"))
		return
	}
	certPEM, keyPEM, err := s.nodes.issueNodeClientCert(s.env.PanelHome, req.NodeID)
	if err != nil {
		writeJSON(w, 500, errResp("签发证书失败："+err.Error()))
		return
	}
	// 令牌一次有效：换完即作废；节点标为已入网。
	node.JoinTokenHash = ""
	node.JoinTokenExpires = 0
	node.Joined = true
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit("node-backend", "节点入网", fmt.Sprintf("节点 %d %s", node.ID, node.Name), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{
		"node_id":         req.NodeID,
		"client_cert_pem": string(certPEM),
		"client_key_pem":  string(keyPEM),
	}))
}

// ---------- agent 接口：配置拉取（mTLS） ----------

// handleNodeConfigDispatch GET /api/v1/node/config：新后端按证书分流。
// 带有效节点证书 → 新后端配置；否则 → 旧 D10 接口（行为不变）。
func (s *Server) handleNodeConfigDispatch(w http.ResponseWriter, r *http.Request) {
	if id, ok := s.nodes.verifyNodeClientCert(r); ok {
		s.handleNodeBackendConfig(w, r, id)
		return
	}
	s.requireCentralToken(s.handleNodeConfig)(w, r)
}

// handleNodeBackendConfig 新后端配置下发（mTLS 已验过，nodeID 可信）。
// 200 回配置文档；If-None-Match 对得上回 304；已删节点回 deleted:true
// 的空配置，agent 收到后自停；证书有效但节点不存在回 404。
func (s *Server) handleNodeBackendConfig(w http.ResponseWriter, r *http.Request, nodeID int64) {
	// 先看节点在不在（只短暂持锁）。
	s.nodes.mu.Lock()
	node := s.nodes.getNode(nodeID)
	deleted := false
	if node == nil {
		deleted = s.nodes.isDeleted(nodeID)
	}
	s.nodes.mu.Unlock()
	if deleted {
		writeJSON(w, 200, okResp(map[string]any{
			"node_id": nodeID, "config_version": 0, "etag": `"deleted"`,
			"deleted": true, "inbounds": []any{}, "users": []any{}, "certs": []any{},
		}))
		return
	}
	if node == nil {
		writeJSON(w, 404, errResp("节点不存在"))
		return
	}
	// 用户表：按节点地址取每人 UUID，缺失时现生成并写回 config。
	// 拿 opMu 写 config；占用时回 409，agent 下个周期再拉。
	if !s.tryOpLock(w) {
		return
	}
	users, changed := s.nodeBackendUsersForNode(node)
	if changed {
		_ = s.saveConfig()
	}
	s.opMu.Unlock()
	// 组装配置文档并更新心跳。
	s.nodes.mu.Lock()
	node = s.nodes.getNode(nodeID)
	if node == nil {
		// 两步之间节点被删了：按已删处理。
		s.nodes.mu.Unlock()
		writeJSON(w, 200, okResp(map[string]any{
			"node_id": nodeID, "config_version": 0, "etag": `"deleted"`,
			"deleted": true, "inbounds": []any{}, "users": []any{}, "certs": []any{},
		}))
		return
	}
	doc := s.nodes.configDocOf(node, users)
	// v1.4.53：目标 agent 版本随配置文档下发（agent_upgrade）；填在算 ETag
	// 之前，目标一变 ETag 就变，agent 下次拉取必回 200 而不是 304。目标为
	// 空时不填，老 agent 不认该字段直接忽略。不 bump ConfigVersion（目标
	// 版本不改变渲染出的 Xray/sing-box 配置，bump 会谎报“配置变了”）。
	if v := strings.TrimSpace(s.cfg.TargetAgentVersion); v != "" && len(s.cfg.TargetAgentAssets) > 0 {
		doc.AgentUpgrade = &nodeAgentUpgradeDoc{TargetVersion: v, Assets: s.cfg.TargetAgentAssets}
	}
	// v1.4.75：看门狗设置随配置文档下发；同样填在算 ETag 之前，改完
	// ETag 就变，agent 下次拉取必回 200 而不是 304。三个字段恒下发
	// （面板是控制面；老 agent 不认直接忽略；1.4.74 面板不下发时
	// agent 用默认值跑）。手拼响应 map 里也要加这三个键（1.4.53
	// 漏发 upstream 的同款坑，两处必须一起改）。
	wdEnabled, wdThreshold, wdConsecutive := s.watchdogSettings()
	doc.WatchdogEnabled = &wdEnabled
	doc.WatchdogThresholdPercent = &wdThreshold
	doc.WatchdogConsecutive = &wdConsecutive
	// v1.4.76，②：端口跳跃全局默认段随配置文档下发；同样填在算 ETag
	// 之前，改完 ETag 就变，agent 下次拉取必回 200 而不是 304。恒下发
	// （老 agent 不认直接忽略）。手拼响应 map 里也要加这个键（1.4.53
	// 漏发 upstream 的同款坑，两处必须一起改）。入站级覆盖在
	// Inbounds 数组里每条入站的 hop_ports 字段上。
	hp := s.hopPortsSettings()
	doc.HopPorts = &hp
	etag := configETag(doc)
	// 拉配置即心跳：更新最后在线时间与 agent 版本（请求头带的）。
	node.LastSeen = time.Now().Unix()
	if v := strings.TrimSpace(r.Header.Get("X-Node-Backend-Version")); v != "" {
		node.AgentVersion = v
	}
	_ = s.nodes.saveLocked()
	s.nodes.mu.Unlock()
	w.Header().Set("ETag", etag)
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm != "" && etagMatches(inm, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	writeJSON(w, 200, okResp(map[string]any{
		"node_id": nodeID, "config_version": doc.ConfigVersion, "etag": etag,
		"deleted": false, "inbounds": doc.Inbounds, "users": doc.Users, "certs": doc.Certs,
		// v1.4.53：upstream 与 agent_upgrade 必须进响应体——之前手拼 map 漏了
		// upstream，agent 的 doc.Upstream 恒为 nil，跟随节点模式的入站实际
		// 一直在走直连（1.4.46 起的旧 bug，本版修掉；见 153-changes.md）。
		"upstream": doc.Upstream, "agent_upgrade": doc.AgentUpgrade,
		// v1.4.75：看门狗三个字段同样必须进响应体（同款坑）。
		"watchdog_enabled": doc.WatchdogEnabled, "watchdog_threshold_percent": doc.WatchdogThresholdPercent, "watchdog_consecutive": doc.WatchdogConsecutive,
		// v1.4.76，②：端口跳跃全局默认段同样必须进响应体（同款坑）。
		"hop_ports": doc.HopPorts,
	}))
}
