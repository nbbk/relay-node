package main

// ---------- 轻量节点后端进订阅（v1.4.20，切片 10） ----------
//
// 后端节点（BackendNode＋NodeInbound）进订阅的规则：
//   - 只进按人订阅（SubUser／独立合并订阅的令牌）：凭证是每人每节点一个
//     UUID（NodeUUIDs[节点地址]），通用订阅没有用户身份、拿不到 UUID，
//     不含后端节点（与“发人用合并订阅”的口径一致）。
//   - 只认八种后端入站：VLESS＋REALITY、VLESS＋TLS、AnyTLS、
//     Hysteria2、TUIC、SS／SS2022、Trojan、SOCKS5（v1.4.23 补全；
//     之前切片 10 只做前三种，HY2／TUIC／SS／Trojan／VLESS-TLS
//     是已知缺口）；XHTTP 入站不进（§8.3，服务端 fallback）；
//     VLESS 明文（tcp＋none）不进（订阅渲染器与客户端解析器都
//     默认当 WS，TLS 才有意义）。
//   - 指派口径与 agent 下发一致：节点侧 UserIDs（nodeHasUser）＋用户侧
//     四级指派（backendAssignAllows／backendAssignInbounds）；停用的
//     订阅不进；UUID 还没生成（节点地址不在 NodeUUIDs 里）时，UUID 制
//     协议的入站先跳过、SS／SOCKS5 照常出（只读路径上不现生成 UUID、
//     不写 config，生成是建用户／节点同步时的事）。
//   - UUID 门控在协议级（v1.4.23）：只有 6 种 UUID 制协议
//     （VLESS＋REALITY、VLESS＋TLS、HY2、TUIC、AnyTLS、Trojan）
//     要求用户在该节点有 UUID；SS／SOCKS5 用入站级共享凭证，
//     不要求 UUID——没 UUID 的用户也能拿到这两条链接。
//     backendInboundLink 按 backendInboundNeedsUUID 判断，
//   - 命名：<节点名>-<入站 tag>-A（直连）／<节点名>-<入站 tag>-B（中转）
//     （v1.4.25，twin：同入站先 A 后 B；-A／-B 是成对后缀，不是
//     「中转」／「直连」字样——链接名里绝不出现这两个词。直连链接的
//     地址就是节点地址；中转链接的地址是中转机的监听地址，UUID 与
//     入站参数与直连逐字一致。NodeName 填节点名，供渲染器做同节点
//     多入站分组（Clash fallback／sing-box urltest）。按内容范围
//     过滤时两边都留着（filterSubLinksByKind 的无后缀口径：-A／-B
//     既不是 -中转也不是 -直连，两边过滤都通过）。
//   - 私钥绝不进订阅：REALITY 只写公钥（pbk）与 short id，
//     RealityPrivateKey 在这里碰都不碰。

import (
	"encoding/base64"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// backendInboundNeedsUUID 一条后端入站出链接是否要求用户在该节点有
// UUID（v1.4.23，UUID 门控下移到协议级）：6 种 UUID 制协议要求，
// SS／SOCKS5 用入站级共享凭证、不要求。linkable 不管 UUID，只管入站
// 字段；backendInboundLink 与单条链接接口按它判断。
func backendInboundNeedsUUID(in NodeInbound) bool {
	switch {
	case in.Protocol == "vless" && in.Transport == "reality" && in.Security == "reality":
		return true
	case in.Protocol == "vless" && in.Transport == "tcp" && in.Security == "tls":
		return true
	case in.Protocol == "anytls":
		return true
	case in.Protocol == "hysteria2":
		return true
	case in.Protocol == "tuic":
		return true
	case in.Protocol == "trojan":
		return true
	default:
		return false
	}
}

// backendInboundLinkable 判断一条后端入站能不能出单条链接（v1.4.22，
// v1.4.23 补全到八种协议）。
// 只看入站本身（启用状态、协议、必填字段），不看节点地址与用户 UUID。
// ok=false 时附一句直白原因，供入站卡片置灰按钮的 title 与单条链接
// 接口的报错。协议口径与 backendInboundLink 完全一致——这里是唯一
// 事实来源，backendInboundLink 复用它，订阅能拼什么这里就认什么。
func backendInboundLinkable(in NodeInbound) (bool, string) {
	if !in.Enabled {
		return false, "入站已停用"
	}
	switch {
	case in.Protocol == "vless" && in.Transport == "reality" && in.Security == "reality":
		if strings.TrimSpace(in.RealityPublicKey) == "" || strings.TrimSpace(in.RealityShortID) == "" {
			return false, "REALITY 公钥或 short id 缺失，轮换一次密钥即可"
		}
		sni := strings.TrimSpace(in.SNI)
		if sni == "" {
			sni = strings.TrimSpace(in.RealityServerName)
		}
		if sni == "" {
			return false, "SNI 为空，请先填 SNI"
		}
		return true, ""
	case in.Protocol == "vless" && in.Transport == "tcp" && in.Security == "tls":
		// VLESS＋TLS（v1.4.23）：SNI 必填；证书不检查（保持 1.4.22 口径）。
		if strings.TrimSpace(in.SNI) == "" {
			return false, "SNI 为空，请先填 SNI"
		}
		return true, ""
	case in.Protocol == "anytls":
		if strings.TrimSpace(in.SNI) == "" {
			return false, "SNI 为空，请先填 SNI"
		}
		return true, ""
	case in.Protocol == "hysteria2":
		// HY2（v1.4.23）：SNI 必填；不带 obfs（agent 没开）。
		if strings.TrimSpace(in.SNI) == "" {
			return false, "SNI 为空，请先填 SNI"
		}
		return true, ""
	case in.Protocol == "tuic":
		// TUIC（v1.4.23）：SNI 必填。
		if strings.TrimSpace(in.SNI) == "" {
			return false, "SNI 为空，请先填 SNI"
		}
		return true, ""
	case in.Protocol == "shadowsocks":
		// SS／SS2022（v1.4.23）：方法与密码必填；SS2022 密码长度复用
		// validateSS2022Password（与保存时同一口径）。
		if strings.TrimSpace(in.SSMethod) == "" || strings.TrimSpace(in.SSPassword) == "" {
			return false, "SS 加密方法或密码为空"
		}
		if msg := validateSS2022Password(in.SSMethod, in.SSPassword); msg != "" {
			return false, msg
		}
		return true, ""
	case in.Protocol == "trojan":
		// Trojan（v1.4.23）：SNI 必填。
		if strings.TrimSpace(in.SNI) == "" {
			return false, "SNI 为空，请先填 SNI"
		}
		return true, ""
	case in.Protocol == "socks":
		if strings.TrimSpace(in.SocksUsername) == "" || in.SocksPassword == "" {
			return false, "SOCKS5 用户名或密码为空"
		}
		return true, ""
	case in.Protocol == "vless" && in.Transport == "xhttp":
		return false, "XHTTP 只作服务端 fallback，不进订阅，不支持单条链接"
	case in.Protocol == "vless":
		return false, "该 VLESS 入站不进后端订阅，不支持单条链接"
	default:
		return false, "该协议不支持单条链接"
	}
}

// backendInboundLink 把一条后端入站渲染成一条直连订阅链接（v1.4.20，
// 切片 10；v1.4.23 补全到八种协议；v1.4.25：名字带 -A 后缀，见
// backendInboundLinkHost）。单条链接接口也走这里（直连不变）。
// hopPorts 是生效的端口跳跃段（入站单独填的或面板全局默认，调用方
// 已按 effectiveHopPorts 算好；空 = 不下发该参数）。
func backendInboundLink(node BackendNode, in NodeInbound, uuid, hopPorts string) (subLink, bool) {
	if strings.TrimSpace(node.Address) == "" {
		return subLink{}, false
	}
	host := net.JoinHostPort(strings.TrimSpace(node.Address), strconv.Itoa(in.Port))
	return backendInboundLinkHost(node, in, uuid, host, "-A", hopPorts)
}

// backendInboundRelayLink 把一条后端入站渲染成一条中转订阅链接
// （v1.4.25，twin 的 B 链接）：host 是中转机的监听地址（"ip:port"），
// 名字带 -B 后缀；UUID 与入站参数与直连逐字一致（同一套 builder）。
// 地址／端口不对时返回 false，调用方跳过该路由、绝不凭空编链接。
func backendInboundRelayLink(node BackendNode, in NodeInbound, uuid, relayHost string, relayPort int) (subLink, bool) {
	if strings.TrimSpace(relayHost) == "" || relayPort < 1 || relayPort > 65535 {
		return subLink{}, false
	}
	host := net.JoinHostPort(strings.TrimSpace(relayHost), strconv.Itoa(relayPort))
	// 中转链接不带 hop_ports：跳跃段的 DNAT 建在落地节点上，中转机
	// （realm 单监听端口转发）没法跟着跳，B 链接只走 443 主力。
	return backendInboundLinkHost(node, in, uuid, host, "-B", "")
}

// backendInboundUpstreamLink 把一条上游孪生入站渲染成一条上游订阅
// 链接（v1.4.100，C 链接）：host 是节点地址＋孪生端口（直连到节点，
// 出口由孪生上的上游决定）；名字不另加后缀——孪生 tag 本身已带
// "-C"（如 reality-443-C），链接名即“节点名-入站 tag”，与 A（-A）
// B（-B）一个路子。UUID 与入站参数与直连逐字一致（同一套 builder）。
// 出口档位（v4／v6 时 egress_ip_version 参数）由孪生自己的档位带。
func backendInboundUpstreamLink(node BackendNode, in NodeInbound, uuid, hopPorts string) (subLink, bool) {
	if strings.TrimSpace(node.Address) == "" {
		return subLink{}, false
	}
	host := net.JoinHostPort(strings.TrimSpace(node.Address), strconv.Itoa(in.Port))
	return backendInboundLinkHost(node, in, uuid, host, "", hopPorts)
}

// backendInboundV6Link 直连 v6 孪生链接（v1.4.76，③）：只出直连 v6，
// 中转 v6 不碰。条件：节点上报过 IPv6（node.IPv6 非空）且入站有证书
// 域名（inboundCertDomain：Domain，没有就用 SNI；REALITY 的 SNI 是
// 伪装目标、不进证书域名，SS/SOCKS5 也没有——这类入站不出 v6 链接）。
// host 用域名（域名＋AAAA 路线，不用字面量 IPv6）；名字后缀 -v6 放
// A/B 之前（…-hy2-443-v6-A，禁止尾巴是 -v6 的名字）；HY2/TUIC 的
// v6 链接同样带 hop_ports 参数。
func backendInboundV6Link(node BackendNode, in NodeInbound, uuid, hopPorts string) (subLink, bool) {
	// v1.4.79：IPv6 开关关掉的节点不出 -v6 链接（只出 v4）。
	if !node.ipv6Enabled() {
		return subLink{}, false
	}
	if strings.TrimSpace(node.IPv6) == "" {
		return subLink{}, false
	}
	domain, ok := inboundCertDomain(in)
	if !ok {
		return subLink{}, false
	}
	host := net.JoinHostPort(strings.TrimSpace(domain), strconv.Itoa(in.Port))
	return backendInboundLinkHost(node, in, uuid, host, "-v6-A", hopPorts)
}

// effectiveHopPorts 一条入站生效的端口跳跃段（v1.4.76，②）：入站
// 单独填了就用入站的，空着用面板全局默认。
func (s *Server) effectiveHopPorts(in NodeInbound) string {
	if hp := strings.TrimSpace(in.HopPorts); hp != "" {
		return hp
	}
	return s.hopPortsSettings()
}

// egressQuerySuffix 订阅链接里的出口 IP 版本参数（v1.4.99）：
// 入站走了上游且档位是 v4／v6 时带 "&egress_ip_version=v4|v6"，
// 客户端按选中节点换 DNS 策略；auto 不带（缺失即 auto）；-v6 孪生
// 链接不带（那条链接本身就是 v6 地址族，出口版本是另一回事）；
// SS／SOCKS5 链接没有 query 参数（SIP002 口径），也不带。
// 与 agent 配置文档共用同一字段名 egress_ip_version、同一组值。
func egressQuerySuffix(in NodeInbound, suffix string) string {
	if strings.Contains(suffix, "-v6-") {
		return ""
	}
	if in.UpstreamMode != "follow" && in.UpstreamMode != "custom" {
		return ""
	}
	switch effectiveEgressIPVersion(in) {
	case "v4", "v6":
		return "&egress_ip_version=" + effectiveEgressIPVersion(in)
	default:
		return ""
	}
}

// backendInboundLinkHost 直连／中转共用的链接 builder（v1.4.25）：
// 按传入的 host（"ip:port"）与名字后缀拼链接。uuid 是该用户在该节点
// 的 VLESS UUID（HY2／TUIC／Trojan／AnyTLS 的凭证口径见各分支注释；
// SS／SOCKS5 不用 UUID）。不在范围的入站（XHTTP／VLESS 明文）与必填
// 字段缺失的入站返回 ok=false，调用方跳过，不断链。
// v1.4.22：启用／协议／必填字段的判断收进 backendInboundLinkable，
// 这里只剩节点地址／tag 与各分支的 UUID 口径，行为与原来逐字一致。
// v1.4.23：UUID 要求按 backendInboundNeedsUUID 在协议级判断，缺了
// 返回 false；SS／SOCKS5 不要求 UUID。
// 链接模板（已核对过订阅渲染器与客户端解析器，逐字拼）：
//   - VLESS-TLS：vless://<uuid>@<host>:<port>?encryption=none&security=tls&sni=<sni>&type=tcp#<名>-<tag>-A
//     （必须带 security=tls 和 type=tcp，否则渲染器与客户端解析器都
//     默认当 WS；不要带 fp/alpn，渲染器会丢）。
//   - HY2：hysteria2://<uuid>@<host>:<port>?sni=<sni>&alpn=h3#<名>-<tag>-A
//     （密码＝UUID；alpn=h3 写死；不要带 obfs，agent 没开）。
//   - TUIC：tuic://<uuid>:<uuid>@<host>:<port>?congestion_control=bbr&alpn=h3&sni=<sni>#<名>-<tag>-A
//     （uuid 与 password 都是用户 UUID；congestion_control=bbr 与 alpn=h3 写死）。
//   - SS：ss://<base64url(method:password)>@<host>:<port>#<名>-<tag>-A
//     （SIP002 形式；method／password 是入站级共享凭证；必须整体 base64
//     RawURLEncoding（去=），不能把密码原文拼进 userinfo——SS2022 密码
//     本身就是带+/=的 base64；不要带任何 query 参数）。
//   - Trojan：trojan://<uuid>@<host>:<port>?security=tls&sni=<sni>&type=tcp#<名>-<tag>-A
//     （密码＝UUID；必须带 security=tls 和 type=tcp，理由同 VLESS-TLS）。
func backendInboundLinkHost(node BackendNode, in NodeInbound, uuid, host, suffix, hopPorts string) (subLink, bool) {
	if strings.TrimSpace(in.InboundTag) == "" {
		return subLink{}, false
	}
	if ok, _ := backendInboundLinkable(in); !ok {
		return subLink{}, false
	}
	if backendInboundNeedsUUID(in) && uuid == "" {
		return subLink{}, false
	}
	name := strings.TrimSpace(node.Name)
	if name == "" {
		name = strings.TrimSpace(node.Address)
	}
	display := name + "-" + strings.TrimSpace(in.InboundTag) + suffix
	switch {
	case in.Protocol == "vless" && in.Transport == "reality" && in.Security == "reality":
		// VLESS＋REALITY（§8.2）：参数顺序与对齐契约逐字一致
		// （encryption=none&security=reality&pbk=…&sid=…&sni=…&
		// fp=…&type=tcp&flow=…）；fp／flow 缺省时补 §8.2 默认值。
		pbk := strings.TrimSpace(in.RealityPublicKey)
		sid := strings.TrimSpace(in.RealityShortID)
		sni := strings.TrimSpace(in.SNI)
		if sni == "" {
			sni = strings.TrimSpace(in.RealityServerName)
		}
		// pbk／sid／sni 非空已由 backendInboundLinkable 保证，uuid 非空
		// 已由上面的 backendInboundNeedsUUID 门控保证。
		fp := strings.TrimSpace(in.RealityFingerprint)
		if fp == "" {
			fp = "chrome"
		}
		flow := strings.TrimSpace(in.Flow)
		if flow == "" {
			flow = "xtls-rprx-vision"
		}
		u := url.URL{Scheme: "vless", User: url.User(uuid), Host: host, Fragment: display}
		u.RawQuery = "encryption=none&security=reality" +
			"&pbk=" + url.QueryEscape(pbk) +
			"&sid=" + url.QueryEscape(sid) +
			"&sni=" + url.QueryEscape(sni) +
			"&fp=" + url.QueryEscape(fp) +
			"&type=tcp&flow=" + url.QueryEscape(flow) + egressQuerySuffix(in, suffix)
		return subLink{Name: display, Link: u.String(), LandingAddr: node.Address, NodeName: name}, true
	case in.Protocol == "vless" && in.Transport == "tcp" && in.Security == "tls":
		// VLESS＋TLS（v1.4.23）：uuid 是用户 UUID；sni 是入站域名。
		// type=tcp 与 security=tls 都必须写死在模板里（见函数头注释）。
		sni := strings.TrimSpace(in.SNI)
		// sni 非空已由 backendInboundLinkable 保证。
		u := url.URL{Scheme: "vless", User: url.User(uuid), Host: host, Fragment: display}
		u.RawQuery = "encryption=none&security=tls" +
			"&sni=" + url.QueryEscape(sni) + "&type=tcp" + egressQuerySuffix(in, suffix)
		return subLink{Name: display, Link: u.String(), LandingAddr: node.Address, NodeName: name}, true
	case in.Protocol == "anytls":
		// AnyTLS（切片 10）：password＝UUID（§9.4 凭证口径），sni 是
		// 入站域名；链接里只带 sni 一个参数（与对齐契约逐字一致）。
		sni := strings.TrimSpace(in.SNI)
		// sni 非空已由 backendInboundLinkable 保证。
		u := url.URL{Scheme: "anytls", User: url.User(uuid), Host: host, Fragment: display}
		u.RawQuery = "sni=" + url.QueryEscape(sni) + egressQuerySuffix(in, suffix)
		return subLink{Name: display, Link: u.String(), LandingAddr: node.Address, NodeName: name}, true
	case in.Protocol == "hysteria2":
		// HY2（v1.4.23）：密码＝UUID；sni 是入站域名；alpn=h3 写死。
		// v1.4.76，②：hop_ports 参数（生效段，调用方已算好；空就不带）。
		sni := strings.TrimSpace(in.SNI)
		// sni 非空已由 backendInboundLinkable 保证。
		u := url.URL{Scheme: "hysteria2", User: url.User(uuid), Host: host, Fragment: display}
		u.RawQuery = "sni=" + url.QueryEscape(sni) + "&alpn=h3"
		if hp := strings.TrimSpace(hopPorts); hp != "" {
			u.RawQuery += "&hop_ports=" + url.QueryEscape(hp)
		}
		u.RawQuery += egressQuerySuffix(in, suffix)
		return subLink{Name: display, Link: u.String(), LandingAddr: node.Address, NodeName: name}, true
	case in.Protocol == "tuic":
		// TUIC（v1.4.23）：uuid 与 password 都是用户 UUID；sni 是入站
		// 域名；congestion_control=bbr 与 alpn=h3 写死。
		// v1.4.76，②：hop_ports 参数同 HY2。
		sni := strings.TrimSpace(in.SNI)
		// sni 非空已由 backendInboundLinkable 保证。
		u := url.URL{Scheme: "tuic", User: url.UserPassword(uuid, uuid), Host: host, Fragment: display}
		u.RawQuery = "congestion_control=bbr&alpn=h3&sni=" + url.QueryEscape(sni)
		if hp := strings.TrimSpace(hopPorts); hp != "" {
			u.RawQuery += "&hop_ports=" + url.QueryEscape(hp)
		}
		u.RawQuery += egressQuerySuffix(in, suffix)
		return subLink{Name: display, Link: u.String(), LandingAddr: node.Address, NodeName: name}, true
	case in.Protocol == "shadowsocks":
		// SS／SS2022（v1.4.23）：SIP002 形式，整体 base64url 编码
		// method:password（RawURLEncoding，去=）；凭证取入站配置，
		// 全员共用，不用 UUID；不带任何 query 参数。
		// 方法／密码非空与 SS2022 长度已由 backendInboundLinkable 保证。
		method := strings.TrimSpace(in.SSMethod)
		cred := base64.RawURLEncoding.EncodeToString([]byte(method + ":" + in.SSPassword))
		u := url.URL{Scheme: "ss", User: url.User(cred), Host: host, Fragment: display}
		return subLink{Name: display, Link: u.String(), LandingAddr: node.Address, NodeName: name}, true
	case in.Protocol == "trojan":
		// Trojan（v1.4.23）：密码＝UUID；sni 是入站域名。
		// security=tls 与 type=tcp 都必须写死在模板里（理由同 VLESS-TLS）。
		sni := strings.TrimSpace(in.SNI)
		// sni 非空已由 backendInboundLinkable 保证。
		u := url.URL{Scheme: "trojan", User: url.User(uuid), Host: host, Fragment: display}
		u.RawQuery = "security=tls&sni=" + url.QueryEscape(sni) + "&type=tcp" + egressQuerySuffix(in, suffix)
		return subLink{Name: display, Link: u.String(), LandingAddr: node.Address, NodeName: name}, true
	case in.Protocol == "socks":
		// SOCKS5（切片 10）：凭证取入站配置的用户名／密码。
		// 用户名／密码非空已由 backendInboundLinkable 保证。
		user := strings.TrimSpace(in.SocksUsername)
		pw := in.SocksPassword
		u := url.URL{Scheme: "socks5", User: url.UserPassword(user, pw), Host: host, Fragment: display}
		return subLink{Name: display, Link: u.String(), LandingAddr: node.Address, NodeName: name}, true
	default:
		// XHTTP（§8.3，只作服务端 fallback）／VLESS 明文：本切片不进订阅。
		return subLink{}, false
	}
}

// ---------- 后端订阅 twin 链接（v1.4.25） ----------
//
// 同一条后端入站可以同时出直连（-A）与中转（-B）两条链接：中转链接
// 是把直连链接的地址换成中转机的监听地址，UUID 与入站参数逐字不变
// （已验证：这样拼出来的链接能走中转）。中转路由不在管理面板上，
// 在中转面板（远程面板）上——管理面板靠已有的 2 分钟集中管理拉取链
// 从远程面板的 central/status 里收 relay_routes（见 central.go），
// 不新增轮询；本地面板自己的路由（s.nodes.data.Routes，管理面板
// 一般没有）也纳入。
//
// 匹配（四条全满足才出 B）：路由已启用（远程的发之前已过滤，本地的
// 在这里过滤）、目标地址与节点 Address 字符串相等（EqualFold，空
// 目标跳过）、目标端口＝入站端口、协议一致（路由 UDP 当且仅当
// proto=="udp" 或 UseUDP；入站 UDP 当且仅当 HY2 或 TUIC，其余全算
// TCP）。每个入站最多一条 B（多条匹配时取第一条，顺序确定：本地
// 路由在前，再按远程面板 ID、listen_addr 排序）。

// ipv6Enabled 节点的 IPv6 开关（v1.4.79）：IPv6Enabled 为 nil 或 true
// 都是开（有 v6 的节点默认出 -v6 链接）；显式 false＝关掉，订阅不
// 再出这台节点的 -v6 链接。值接收者：backendInboundV6Link 拿的是
// 节点值拷贝，照样能调。
func (n BackendNode) ipv6Enabled() bool {
	return n.IPv6Enabled == nil || *n.IPv6Enabled
}

// linkModeOf 节点的订阅链接模式：direct／relay／both；空值＝默认 both。
func linkModeOf(node *BackendNode) string {
	switch strings.TrimSpace(node.LinkMode) {
	case "direct", "relay", "both":
		return strings.TrimSpace(node.LinkMode)
	default:
		return "both"
	}
}

// backendInboundIsUDP 一条后端入站是不是 UDP 入站（twin 匹配用）：
// 只有 HY2 与 TUIC 是 UDP，其余全算 TCP。
func backendInboundIsUDP(in NodeInbound) bool {
	return in.Protocol == "hysteria2" || in.Protocol == "tuic"
}

// twinRelay 一条可供 twin 匹配的中转路由（已归一化：只含启用的路由，
// host 是拼 B 链接用的中转机地址（不带端口），port 是监听端口）。
type twinRelay struct {
	remoteAddr string // 路由的目标地址（节点地址）
	remotePort int    // 路由的目标端口（入站端口）
	udp        bool   // 路由是不是 UDP
	host       string // 中转机地址（RelayAddr 或远程面板地址的 hostname）
	port       int    // 中转监听端口（路由 ListenAddr 里拆出来的）
	sortKey    string // 排序键：本地路由在前，再按远程面板 ID、listen_addr
}

// twinRelayHost 中转机地址归一化：RelayAddr 里万一带了端口就只取 host
// 部分（"1.2.3.4:8080"→"1.2.3.4"）；不带端口时原样返回。
func twinRelayHost(addr string) string {
	addr = strings.TrimSpace(addr)
	if h, _, err := net.SplitHostPort(addr); err == nil && h != "" {
		return h
	}
	return addr
}

// twinListenPort 从路由 ListenAddr（"0.0.0.0:30004"）里拆监听端口；
// 拆不出或不在 1-65535 时返回 0，调用方跳过该路由。
func twinListenPort(listenAddr string) int {
	_, p, err := net.SplitHostPort(strings.TrimSpace(listenAddr))
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(p)
	if err != nil || n < 1 || n > 65535 {
		return 0
	}
	return n
}

// twinRelayCandidates 收集全部可供 twin 匹配的中转路由（已排序，
// 本地路由在前，再按远程面板 ID、listen_addr）。只读快照与本地
// 路由表，不发任何请求、不新增轮询。快照里没有路由的远程面板、
// RelayAddr 与 BaseURL 都拿不到地址的远程面板、本地没配 RelayAddr
// 的面板，对应的路由直接跳过（绝不凭空编地址）。
func (s *Server) twinRelayCandidates() []twinRelay {
	// 远程快照：centralMu 下只拷贝指针，匹配在锁外做。
	s.centralMu.Lock()
	remotes := make([]RemotePanel, len(s.cfg.Remotes))
	copy(remotes, s.cfg.Remotes)
	snaps := make(map[string]*RemoteStatusSnapshot, len(s.centralCache))
	for k, v := range s.centralCache {
		snaps[k] = v
	}
	s.centralMu.Unlock()
	var out []twinRelay
	for _, rem := range remotes {
		snap := snaps[rem.ID]
		if snap == nil || len(snap.RelayRoutes) == 0 {
			continue
		}
		host := twinRelayHost(snap.RelayAddr)
		if host == "" {
			// RelayAddr 为空时退到远程面板登记地址的 hostname。
			if u, err := url.Parse(snap.BaseURL); err == nil && u.Hostname() != "" {
				host = u.Hostname()
			} else if u, err := url.Parse(rem.BaseURL); err == nil && u.Hostname() != "" {
				host = u.Hostname()
			}
		}
		if host == "" {
			continue
		}
		for _, r := range snap.RelayRoutes {
			// 远程面板发之前已只含启用的路由；这里不再验 Enabled。
			port := twinListenPort(r.ListenAddr)
			if port == 0 {
				continue
			}
			out = append(out, twinRelay{
				remoteAddr: strings.TrimSpace(r.RemoteAddr), remotePort: r.RemotePort,
				udp:  strings.EqualFold(strings.TrimSpace(r.Proto), "udp"),
				host: host, port: port, sortKey: rem.ID + "\x00" + r.ListenAddr,
			})
		}
	}
	// 本地路由（管理面板一般没有，有也纳入；host 取本地 relay 配置
	// 的 RelayAddr，读不到或为空就跳过）。
	s.nodes.mu.Lock()
	localRoutes := append([]BackendRelayRoute(nil), s.nodes.data.Routes...)
	s.nodes.mu.Unlock()
	localHost := ""
	if rc, _, err := s.readRelayConf(); err == nil && rc != nil {
		localHost = twinRelayHost(rc.RelayAddr)
	}
	if localHost != "" {
		for _, r := range localRoutes {
			if !r.Enabled {
				continue
			}
			port := twinListenPort(r.ListenAddr)
			if port == 0 {
				continue
			}
			out = append(out, twinRelay{
				remoteAddr: strings.TrimSpace(r.RemoteAddr), remotePort: r.RemotePort,
				udp: routeIsUDP(r), host: localHost, port: port,
				sortKey: "\x00" + r.ListenAddr,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].sortKey < out[j].sortKey })
	return out
}

// twinRelayFor 在候选里找第一条匹配（节点，入站）的中转路由；没有
// 时返回 ok=false。四条全满足才算匹配：目标地址 EqualFold 相等
// （空目标跳过）、目标端口＝入站端口、协议一致（UDP 对 UDP、TCP
// 对 TCP）。候选已排好序，取第一条即顺序确定。
func twinRelayFor(cands []twinRelay, node BackendNode, in NodeInbound) (twinRelay, bool) {
	addr := strings.TrimSpace(node.Address)
	if addr == "" {
		return twinRelay{}, false
	}
	wantUDP := backendInboundIsUDP(in)
	for _, rt := range cands {
		if strings.TrimSpace(rt.remoteAddr) == "" {
			continue
		}
		if !strings.EqualFold(rt.remoteAddr, addr) {
			continue
		}
		if rt.remotePort != in.Port {
			continue
		}
		if rt.udp != wantUDP {
			continue
		}
		return rt, true
	}
	return twinRelay{}, false
}

// entryAllowedInbounds 一条节点勾选在某台节点上允许的入站 tag 列表
// （v1.4.47）：没勾入站 = 全部（nil）；勾了 = 只留该节点上真实存在
// 的 tag，按节点入站顺序排。已删的 tag 在这里自然掉出去，不报错。
func entryAllowedInbounds(e SubSelection, node *BackendNode) []string {
	if len(e.Inbounds) == 0 || node == nil {
		return nil
	}
	want := map[string]bool{}
	for _, t := range e.Inbounds {
		want[t] = true
	}
	var out []string
	for _, in := range node.Inbounds {
		if in.InboundTag != "" && want[in.InboundTag] {
			out = append(out, in.InboundTag)
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// selectionInboundsForNode 一份生效勾选在某台本机节点上的入站收窄
// （v1.4.47）：找到该节点的勾选条目（Panel="local"），没条目或没勾
// 入站 = 不收窄（nil）；勾了 = entryAllowedInbounds 的结果。
func selectionInboundsForNode(sel []SubSelection, node *BackendNode) []string {
	if node == nil {
		return nil
	}
	for _, e := range sel {
		if e.Node == node.ID && e.Panel == "local" {
			return entryAllowedInbounds(e, node)
		}
	}
	return nil
}

// selectionNodeInScope 生效节点勾选对某台本机节点的范围判定（v1.4.48）：
// 勾选里没有本机节点条目 = 不限范围（老行为，指派说了算）；有本机节点
// 条目 = 只出有条目的节点。跟落地一个口径（组里有落地条目＝订阅只出
// 这些落地）。1.4.47 只在有条目的节点上做入站交集，没条目的节点根本
// 没被排除——成员指派默认全部时，没勾的节点照常全量出现。
// 注意不能拿 selectionInboundsForNode 的 nil 来判断“没条目”：有条目
// 但没勾入站时它也返回 nil（= 不收窄）。
func selectionNodeInScope(sel []SubSelection, node *BackendNode) bool {
	if node == nil {
		return false
	}
	hasLocal := false
	for _, e := range sel {
		if e.Node > 0 && e.Panel == "local" {
			hasLocal = true
			if e.Node == node.ID {
				return true
			}
		}
	}
	return !hasLocal
}

// intersectAllowed 两道入站过滤取交集（v1.4.47）：allowed 是四级指派
// 的结果（nil = 全部），narrowed 是勾选的收窄（nil = 不收窄）；两边
// 都是 nil = 全部（nil）；一边是 nil 取另一边；都有 = 交集，按
// allowed 的顺序。结果是空切片（非 nil）= 该节点一个入站都不出。
func intersectAllowed(allowed, narrowed []string) []string {
	if narrowed == nil {
		return allowed
	}
	if allowed == nil {
		return narrowed
	}
	want := map[string]bool{}
	for _, t := range narrowed {
		want[t] = true
	}
	out := []string{}
	for _, t := range allowed {
		if want[t] {
			out = append(out, t)
		}
	}
	return out
}

// backendSubLinksForUser 取某份按人订阅（kind="subuser"/"indmerged"）在
// 全部后端节点上的订阅链接（只读：不生成 UUID、不写 config、不 bump
// 版本）。调用方是订阅内容生成（serveSubContent 与被管端订阅接口）。
// 节点顺序按节点 id（listNodes 已排好序），同节点内按入站列表顺序。
// v1.4.25 twin：每条（节点，入站）按 LinkMode 出直连（-A）与／或中转
// （-B），同入站先 A 后 B；没有路由的节点照常只出直连；relay 模式
// 但无路由时该入站不出链接。订阅级 LinkMode（Unreleased）：
// kind="subuser" 时订阅的 LinkMode 非空就优先于节点 LinkMode；
// 空值 = 跟随节点；独立合并订阅没有该字段，走节点模式。
func (s *Server) backendSubLinksForUser(kind, id string) []subLink {
	var uuids map[string]string
	var scope string
	var targets []string
	var groupID string
	var subLinkMode string
	// effSel 是这份订阅的生效节点勾选（v1.4.47）：订阅用户按
	// effectiveNodeSelectionForSubUser（进了组跟组走，不管组有没有
	// 落地条目），独立合并订阅就是自己的 Selection。勾选里的入站收窄
	// 在下面与四级指派的结果取交集。
	var effSel []SubSelection
	switch kind {
	case "subuser":
		found := false
		for i := range s.cfg.SubUsers {
			if s.cfg.SubUsers[i].ID == id {
				u := &s.cfg.SubUsers[i]
				if u.Disabled {
					return nil
				}
				uuids, scope, targets, groupID = u.NodeUUIDs, u.BackendScope, u.BackendTargets, u.GroupID
				effSel = s.effectiveNodeSelectionForSubUser(u)
				// 订阅级链接模式：合法的显式值才接管，空值或非法值
				// 都按节点模式走（写接口已校验，非法值正常进不来，
				// 这里是读路径兜底）。
				switch strings.TrimSpace(u.LinkMode) {
				case "direct", "relay", "both":
					subLinkMode = strings.TrimSpace(u.LinkMode)
				}
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	case "indmerged":
		found := false
		for i := range s.cfg.IndependentMergedSubs {
			if s.cfg.IndependentMergedSubs[i].ID == id {
				ims := &s.cfg.IndependentMergedSubs[i]
				if ims.Disabled {
					return nil
				}
				uuids, scope, targets = ims.NodeUUIDs, ims.BackendScope, ims.BackendTargets
				effSel = ims.Selection
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	default:
		return nil
	}
	// 节点列表是拷贝（centralNodesSummary 同款做法：持 nodes.mu 取）。
	s.nodes.mu.Lock()
	nodes := s.nodes.listNodes()
	s.nodes.mu.Unlock()
	// 中转路由候选（远程快照＋本地路由，已排序；只读，不发请求）。
	relays := s.twinRelayCandidates()
	key := userSubKey(kind, id)
	var out []subLink
	for _, node := range nodes {
		if !nodeHasUser(&node, key) {
			continue
		}
		if !s.backendAssignAllows(scope, targets, groupID, &node) {
			continue
		}
		// v1.4.48：生效节点勾选非空时只出有条目的节点（见
		// selectionNodeInScope）；没节点条目时保持现在的行为
		// （指派说了算），老数据不受影响。
		if !selectionNodeInScope(effSel, &node) {
			continue
		}
		// UUID 门控在协议级（v1.4.23）：uuid 可能为空，传给
		// backendInboundLink 由它按协议决定（SS／SOCKS5 不要求
		// UUID，照常出链接；UUID 制协议缺 UUID 时该入站跳过）。
		uuid := uuids[node.Address]
		allowed := backendAssignInbounds(scope, targets, &node)
		// v1.4.47：勾选里的入站收窄与四级指派取交集——没勾入站
		// = 不收窄，老订阅行为不动。
		allowed = intersectAllowed(allowed, selectionInboundsForNode(effSel, &node))
		mode := linkModeOf(&node)
		if subLinkMode != "" {
			// 订阅级显式设置优先于节点级（订阅比节点更具体，
			// 面向具体使用者）；订阅是“跟随节点”（空值）时才按
			// 节点模式出。只对 kind="subuser" 生效。
			mode = subLinkMode
		}
		out = append(out, s.backendNodeLinks(node, uuid, allowed, mode, relays)...)
	}
	return out
}

// backendNodeLinks 一台后端节点上一个订阅的链接（直连＋中转，按模式）：
// uuid 为空时 UUID 制协议的入站跳过（SS／SOCKS5 照常出，见
// backendInboundLinkHost 的协议级门控）；allowed 非 nil 时只出允许的
// 入站；mode 为空时按节点 LinkMode（linkModeOf，非法值回落 both）。
// backendSubLinksForUser 与独立合并订阅的远程节点条目
// （indMergedRemoteNodeLinks）共用。
func (s *Server) backendNodeLinks(node BackendNode, uuid string, allowed []string, mode string, relays []twinRelay) []subLink {
	if mode == "" {
		mode = linkModeOf(&node)
	}
	// 上游孪生（v1.4.100，C 链接）：指派／勾选里选了原入站，就自动带
	// 上它的孪生（C 链接跟着原入站走，不用另勾）。allowed 为 nil＝不
	// 限（全部入站都出），不用展开。
	allowedSet := map[string]bool{}
	if allowed != nil {
		for _, tag := range allowed {
			allowedSet[tag] = true
		}
		for _, in := range node.Inbounds {
			if isUpstreamTwin(in) && allowedSet[strings.TrimSpace(in.UpstreamTwinOf)] {
				allowedSet[in.InboundTag] = true
			}
		}
	}
	var out []subLink
	for _, in := range node.Inbounds {
		if allowed != nil && !allowedSet[in.InboundTag] {
			continue
		}
		// 上游孪生只出 C 链接（v1.4.100）：走上游 SOCKS5 出口，不出
		// A／v6 直连链接，也不出 B 中转链接（孪生不是中转目标）。
		if isUpstreamTwin(in) {
			if mode != "relay" {
				hp := s.effectiveHopPorts(in)
				if l, ok := backendInboundUpstreamLink(node, in, uuid, hp); ok {
					out = append(out, l)
				}
			}
			continue
		}
		// 中转专用入站不出直连（A）链接（v1.4.95）：只出中转（B）链接。
		// B 分支在下面，仍由 twin 路由匹配驱动。
		if mode != "relay" && !in.RelayOnly {
			hp := s.effectiveHopPorts(in)
			if l, ok := backendInboundLink(node, in, uuid, hp); ok {
				out = append(out, l)
				// v1.4.76，③：直连 v6 孪生链接（只出直连 v6，中转 v6 不碰；
				// 没上报 IPv6 或入站没证书域名时不出，见 backendInboundV6Link）。
				if vl, ok := backendInboundV6Link(node, in, uuid, hp); ok {
					out = append(out, vl)
				}
			}
		}
		if mode != "direct" {
			if rt, ok := twinRelayFor(relays, node, in); ok {
				if l, ok := backendInboundRelayLink(node, in, uuid, rt.host, rt.port); ok {
					out = append(out, l)
				}
			}
		}
	}
	return out
}

// backendSubLinksForUserKey 按 userSubKey（"subuser:su-…"/"merged:ms-…"）
// 取后端订阅链接（被管端订阅接口的 for_user 参数就是这个格式）。
func (s *Server) backendSubLinksForUserKey(key string) []subLink {
	kind, id, ok := strings.Cut(key, ":")
	if !ok || (kind != "subuser" && kind != "merged" && kind != "indmerged") || id == "" {
		return nil
	}
	return s.backendSubLinksForUser(kind, id)
}
