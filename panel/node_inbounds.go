package main

// ---------- 轻量节点后端（v1.4.1，切片 2）：入站模板 ----------
//
// 入站模板页的后端：入站 CRUD、一键生成默认三件套、443 端口主人校验、
// REALITY 密钥生成与轮换。入站存在节点的 Inbounds 里，随 nodes.json
// 落盘；任何改动都把节点 ConfigVersion＋1，agent 下次拉配置（60 秒内）
// 就能拿到新模板。
//
// 443 端口主人规则（§5.2.1，硬规则）：
//   - TCP 443 同一时间只能有一个启用的入站占着（REALITY 直出时是
//     reality-443；Caddy 在前时面板不管 Caddy，只校验 Xray 入站之间
//     不撞；xhttp-443 默认走 TCP 8443，不占 443）。
//   - UDP 443 同理：HY2 与 TUIC 不能同时占，面板校验时二选一。
// 校验不过时保存直接报错，写明冲突的两个入站 tag，不让用户存错配置。
//
// REALITY 密钥：X25519 密钥对，base64 RawURLEncoding（Xray 的格式）；
// 私钥只发给节点（配置拉取里带），绝不进管理接口的返回与订阅。

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"reflect"
	"strconv"
	"strings"
)

// realityPlaceholders REALITY 的 SNI 与 dest 占位值（用户 2026-11-23
// 定：代码与文档里只用占位，真实大站部署时再填）。
const (
	realityDefaultSNI  = "www.example.com"
	realityDefaultDest = "www.example.com:443"
)

// defaultInboundPorts 备用协议的模板默认端口（v1.4.10，切片 6；
// 实施方案 §5.2 定值）：SS／SS2022 默认 8388，SOCKS5 默认 1080。
// 只是新建入站的模板默认值，可改；端口本身仍是入站字段，不走配置。
const (
	defaultShadowsocksPort = 8388
	defaultSocksPort       = 1080
)

// ss2022KeyBytes SS2022 方法要的密钥字节数（agent 0.1.7 实测口径）：
// Xray 要求密码是 base64 编码的定长密钥，长度不对时应用配置报 bad key
// 拒掉（fail-closed）。2022-blake3-aes-128-gcm 要 16 字节，其余
// 2022 方法要 32 字节；不在表里的 2022- 开头方法返回 false。
func ss2022KeyBytes(method string) (int, bool) {
	switch method {
	case "2022-blake3-aes-128-gcm":
		return 16, true
	case "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305":
		return 32, true
	default:
		return 0, false
	}
}

// generateSS2022Key 生成 SS2022 的 base64 密钥：n 字节随机数，标准
// base64 编码（带 = 补齐，与 Xray 要求的格式一致）。
// rand.Read 失败是极小概率事件，失败时返回空串、调用方校验会 400
// 挡住，不会把非法密钥存进去。
func generateSS2022Key(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b)
}

// validateSS2022Password SS2022 密码格式校验（agent 0.1.7 实测口径）：
// 密码必须是 base64 编码的定长密钥；面板在保存时就拦住，不等节点上
// 应用配置失败才发现。其它 2022- 开头的方法只要求 base64 能解出
// 16 或 32 字节；非 2022 方法不校验。
func validateSS2022Password(method, password string) string {
	if !strings.HasPrefix(method, "2022-") {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(password))
	if err != nil {
		return "SS2022 密码须是 base64 编码的密钥（不是普通密码）"
	}
	if want, known := ss2022KeyBytes(method); known {
		if len(raw) != want {
			return fmt.Sprintf("SS2022 密码长度不对：%s 要 %d 字节密钥的 base64，实际解出 %d 字节", method, want, len(raw))
		}
		return ""
	}
	if len(raw) != 16 && len(raw) != 32 {
		return "SS2022 密码须是 16 或 32 字节密钥的 base64"
	}
	return ""
}

// generateRealityKeypair 生成 REALITY X25519 密钥对，返回
// (privateKey, publicKey)，都是 base64 RawURLEncoding。
func generateRealityKeypair() (string, string, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	privB64 := base64.RawURLEncoding.EncodeToString(priv.Bytes())
	pubB64 := base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes())
	return privB64, pubB64, nil
}

// newRealityShortID 生成 REALITY short id：8 位十六进制。
func newRealityShortID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("生成 REALITY short id 失败：" + err.Error())
	}
	return hex.EncodeToString(b[:])
}

// syncRealitySNIFields REALITY/XHTTP 入站的 SNI 同步（v1.4.2，修 SNI
// 编辑不同步）：SNI 是唯一事实来源，RealityDest 与 RealityServerName
// 都从 SNI 派生（dest = SNI:443，serverNames = SNI 去端口后的主机名）。
// 只对 transport 为 reality/xhttp 的入站做；TLS 入站的 SNI 有独立语义，
// 不动。新建与编辑都调：旧数据（SNI 改了、dest 还停在旧值）下次编辑即
// 自愈。agent 渲染 dest/serverNames 用的是这两个字段，不用 SNI，
// 不同步就会出现“列表显示新 SNI、节点实际跑的还是旧 dest”的断服。
func syncRealitySNIFields(in *NodeInbound) {
	if in.Transport != "reality" && in.Transport != "xhttp" {
		return
	}
	sni := strings.TrimSpace(in.SNI)
	if sni == "" {
		return
	}
	host := sni
	if h, _, err := net.SplitHostPort(sni); err == nil && h != "" {
		host = h
	}
	in.RealityServerName = host
	if strings.Contains(sni, ":") {
		in.RealityDest = sni
	} else {
		in.RealityDest = sni + ":443"
	}
}

// ---------- 入站校验 ----------

// inboundTransportIsTCP 该入站是不是走 TCP（占 TCP 端口）。
func inboundTransportIsTCP(in NodeInbound) bool {
	switch in.Transport {
	case "tcp", "reality", "xhttp", "tls":
		return true
	default:
		return false
	}
}

// validateInbound 校验一条入站的字段（不含端口主人冲突，那个要整
// 个列表一起看）。返回第一条不对的原因，空表示通过。
// realityFingerprintPresets REALITY 指纹预设（v1.4.4，切片 4）：
// 用户亲口定的 UI 预设（chrome、firefox、safari、ios、android、edge、
// qq、random），前端下拉框列全部预设＋“自定义”出文本框；后端只拦
// 非法字符，不拦预设外的值（手填自定义指纹要能存）。
var realityFingerprintPresets = []string{"chrome", "firefox", "safari", "ios", "android", "edge", "qq", "random"}

// sniPresets SNI 预设（v1.4.2 起的五个常用大站，用户亲口定的 UI 预设）。
var sniPresets = []string{"www.microsoft.com", "www.apple.com", "www.amazon.com", "www.cloudflare.com", "www.bing.com"}

// validateRealityFingerprint 指纹只允许字母数字、下划线、连字符
// （uTLS 指纹名就这几种字符；空格与其它符号直接 400）。
func validateRealityFingerprint(fp string) string {
	for _, r := range fp {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return "REALITY 指纹只能用字母、数字、下划线、连字符"
	}
	if len(fp) > 64 {
		return "REALITY 指纹太长，最多 64 个字"
	}
	return ""
}

func validateInbound(in NodeInbound) string {
	switch in.Protocol {
	case "vless":
		switch {
		case in.Transport == "reality" && in.Security == "reality":
		case in.Transport == "xhttp" && in.Security == "reality":
		case in.Transport == "tcp" && in.Security == "tls":
		case in.Transport == "tcp" && in.Security == "none":
		default:
			return "VLESS 的传输只支持 REALITY、XHTTP、TLS、TCP 明文四种"
		}
		if (in.Transport == "reality" || in.Transport == "xhttp") && strings.TrimSpace(in.SNI) == "" {
			return "REALITY 入站要填 SNI 目标"
		}
		if in.Transport == "tcp" && in.Security == "tls" && strings.TrimSpace(in.SNI) == "" {
			return "TLS 入站要填 SNI 目标（真实域名）"
		}
	case "trojan":
		if in.Transport != "tcp" || in.Security != "tls" {
			return "Trojan 只支持 TCP＋TLS"
		}
		if strings.TrimSpace(in.SNI) == "" {
			return "Trojan 需要真实域名"
		}
	case "shadowsocks":
		if in.Transport != "tcp" || in.Security != "none" {
			return "Shadowsocks 只支持 TCP 明文"
		}
		if strings.TrimSpace(in.SSMethod) == "" || strings.TrimSpace(in.SSPassword) == "" {
			return "Shadowsocks 要填加密方法与密码"
		}
		if msg := validateSS2022Password(in.SSMethod, in.SSPassword); msg != "" {
			return msg
		}
	case "hysteria2", "tuic":
		if in.Transport != "quic" {
			return in.Protocol + " 只支持 QUIC 传输"
		}
		if strings.TrimSpace(in.SNI) == "" {
			return in.Protocol + " 需要真实域名"
		}
	case "anytls":
		if in.Transport != "tcp" || in.Security != "tls" {
			return "AnyTLS 只支持 TCP＋TLS"
		}
		if strings.TrimSpace(in.SNI) == "" {
			return "AnyTLS 需要真实域名"
		}
	case "socks":
		if in.Transport != "tcp" || in.Security != "none" {
			return "SOCKS5 只支持 TCP 明文"
		}
	default:
		return "不支持的协议：" + in.Protocol
	}
	if in.Port < 1 || in.Port > 65535 {
		return "端口要在 1–65535 之间"
	}
	// 端口跳跃段（v1.4.76，②）：只对 HY2/TUIC 入站有效；格式与跨度
	// 走 parseHopPorts（"lo-hi"、1–65535、起 < 止、跨度 ≤10000）。
	// 空 = 用面板全局默认，不校验。段内冲突（撞上别的入站端口）由
	// validateHopPortsConflict 在整表校验里查。
	if hp := strings.TrimSpace(in.HopPorts); hp != "" {
		if in.Protocol != "hysteria2" && in.Protocol != "tuic" {
			return "端口段只对 HY2/TUIC 入站有效"
		}
		if _, _, msg := parseHopPorts(hp); msg != "" {
			return msg
		}
	}
	if l := strings.TrimSpace(in.Listen); l != "" && net.ParseIP(l) == nil {
		return "监听地址要是合法 IP（如 0.0.0.0）"
	}
	if strings.TrimSpace(in.InboundTag) == "" {
		return "入站 tag 不能为空"
	}
	if fp := strings.TrimSpace(in.RealityFingerprint); fp != "" {
		if msg := validateRealityFingerprint(fp); msg != "" {
			return msg
		}
	}
	// 上游选择（v1.4.51）：档位只能是三档；选自定义时地址必填、
	// 端口 1–65535、用户名／密码有长度上限（与节点级上游同款）。
	switch in.UpstreamMode {
	case "", "follow", "custom", "direct":
	default:
		return "上游选择不对：只能是跟随节点、自定义上游、直连"
	}
	if in.UpstreamMode == "custom" {
		h := strings.TrimSpace(in.UpstreamHost)
		if h == "" {
			return "自定义上游要填上游地址"
		}
		if !validIPOrDomain(h) {
			return "自定义上游地址不对：填 IP 或域名"
		}
		if in.UpstreamPort < 1 || in.UpstreamPort > 65535 {
			return "自定义上游端口要在 1–65535 之间"
		}
		if len(in.UpstreamUsername) > 128 {
			return "自定义上游用户名最多 128 个字"
		}
		if len(in.UpstreamPassword) > 256 {
			return "自定义上游密码最多 256 个字"
		}
	}
	// 出口 IP 版本（v1.4.99）：只能是三档；直连入站上 v4／v6 没意义
	// （归一化会清掉，这里拦直接调 validateInbound 的非法值）。
	switch strings.TrimSpace(in.EgressIPVersion) {
	case "", "auto", "v4", "v6":
	default:
		return "出口 IP 版本不对：只能是自动、只用 IPv4、只用 IPv6"
	}
	if in.UpstreamMode == "direct" {
		if v := strings.TrimSpace(in.EgressIPVersion); v == "v4" || v == "v6" {
			return "出口 IP 版本只对走上游的入站有效：直连入站不用选"
		}
	}
	// 中转专用（v1.4.95）：XHTTP 只作服务端 fallback，本身就不进订阅，
	// 当中转专用没有意义，直接拦住；端口须在 10000–60000 之间（与随
	// 机分配同段，用户平时不用手填这个端口，它只出现在路由目标里）。
	if in.RelayOnly {
		if in.Protocol == "vless" && in.Transport == "xhttp" {
			return "中转专用入站不支持 XHTTP：XHTTP 只作服务端 fallback，不进订阅"
		}
		if in.Port < 10000 || in.Port > 60000 {
			return "中转专用入站端口要在 10000–60000 之间（留空自动分配）"
		}
	}
	// 上游孪生（v1.4.100，C 链接）：同款——XHTTP 不进订阅，当孪生没
	// 有意义；端口须在 10000–60000 之间（与随机分配同段，孪生端口由
	// 面板自动分配，用户平时不用手填）。
	if isUpstreamTwin(in) {
		if in.Protocol == "vless" && in.Transport == "xhttp" {
			return "上游孪生入站不支持 XHTTP：XHTTP 只作服务端 fallback，不进订阅"
		}
		if in.Port < upstreamTwinPortMin || in.Port > upstreamTwinPortMax {
			return "上游孪生入站端口要在 10000–60000 之间（由面板自动分配）"
		}
	}
	return ""
}
// 有一个启用的入站占着。返回冲突描述，空表示通过。只看启用的入站，
// 停用的不占端口。
func validateInboundPortOwners(inbounds []NodeInbound) string {
	var tcp443, udp443 *NodeInbound
	for i := range inbounds {
		in := &inbounds[i]
		if !in.Enabled || in.Port != 443 {
			continue
		}
		if inboundTransportIsTCP(*in) {
			if tcp443 != nil {
				return fmt.Sprintf("TCP 443 端口冲突：%s 与 %s 都要占 TCP 443，同一时间只能有一个入站占着", tcp443.InboundTag, in.InboundTag)
			}
			tcp443 = in
			continue
		}
		if in.Transport == "quic" {
			if udp443 != nil {
				return fmt.Sprintf("UDP 443 端口冲突：%s 与 %s 都要占 UDP 443，HY2 与 TUIC 同一时间只能开一个", udp443.InboundTag, in.InboundTag)
			}
			udp443 = in
		}
	}
	return ""
}

// validateHopPortsConflict 校验端口跳跃段冲突（v1.4.76，②；v1.4.95 改按
// 生效段算）：启用的 HY2/TUIC 入站的跳跃段里不能含其它已启用入站的端口——
// 客户端随机挑到段内那个端口会撞到别的入站。只看启用的入站，停用的不占
// 端口；自己的端口在自己段里不算冲突（DNAT 到自己是空操作）。格式错的段
// 已由 validateInbound 拦，这里跳过（lo==0）。
// 生效段＝入站自填段，没填就用全局默认段（globalHopPorts）：默认三件套
// 的 hy2-443 根本没填段（走全局默认），以前这里直接跳过没填段的入站，
// 手动填一个落在全局段里的端口、校验是放行的，agent 侧会把普通 HY2 的
// 跳跃规则拒掉、A 链接跳跃默默断掉（见 1495-changes.md §4）。
func validateHopPortsConflict(inbounds []NodeInbound, globalHopPorts string) string {
	for i := range inbounds {
		in := &inbounds[i]
		if !in.Enabled {
			continue
		}
		hp := strings.TrimSpace(in.HopPorts)
		if hp == "" {
			if in.Protocol != "hysteria2" && in.Protocol != "tuic" {
				continue
			}
			hp = strings.TrimSpace(globalHopPorts)
		}
		if hp == "" {
			continue
		}
		lo, hi, _ := parseHopPorts(hp)
		if lo == 0 {
			continue
		}
		for j := range inbounds {
			if i == j {
				continue
			}
			other := &inbounds[j]
			if !other.Enabled {
				continue
			}
			if other.Port >= lo && other.Port <= hi {
				return fmt.Sprintf("端口跳跃段冲突：%s 的跳跃段 %s 里含 %s 的端口 %d，客户端随机挑到会撞到别的入站", in.InboundTag, hp, other.InboundTag, other.Port)
			}
		}
	}
	return ""
}

// validateInboundList 整表校验：逐条字段校验＋tag 不重复＋端口主人＋
// 专用入站（中转专用／上游孪生）端口不重＋跳跃段冲突＋孪生归属。
// globalHopPorts 是面板全局跳跃段（设置页“端口跳跃”卡，默认
// 21000-30000），供没填段的 HY2/TUIC 入站按生效段校验。
func validateInboundList(inbounds []NodeInbound, globalHopPorts string) string {
	seen := map[string]bool{}
	for _, in := range inbounds {
		if seen[in.InboundTag] {
			return "入站 tag 重复：" + in.InboundTag
		}
		seen[in.InboundTag] = true
		if msg := validateInbound(in); msg != "" {
			return in.InboundTag + "：" + msg
		}
	}
	if msg := validateInboundPortOwners(inbounds); msg != "" {
		return msg
	}
	// 上游孪生归属（v1.4.100，C 链接）：孪生的 tag 必须是原 tag＋"-C"，
	// 原入站必须在表里且本身不是孪生（不套娃）。
	for i := range inbounds {
		in := &inbounds[i]
		if !isUpstreamTwin(*in) {
			continue
		}
		origTag := strings.TrimSpace(in.UpstreamTwinOf)
		if strings.TrimSpace(in.InboundTag) != upstreamTwinTag(origTag) {
			return fmt.Sprintf("上游孪生入站 %s 的名字不对：应为 %s", in.InboundTag, upstreamTwinTag(origTag))
		}
		origOK := false
		for j := range inbounds {
			if i == j {
				continue
			}
			if strings.TrimSpace(inbounds[j].InboundTag) == origTag && !isUpstreamTwin(inbounds[j]) {
				origOK = true
				break
			}
		}
		if !origOK {
			return fmt.Sprintf("上游孪生入站 %s 找不到原入站 %s", in.InboundTag, origTag)
		}
	}
	// 专用入站（中转专用／上游孪生，v1.4.95／v1.4.100）端口不能与同
	// 传输类型（TCP 系／QUIC）的已启用入站同端口：撞上了 agent 侧起
	// 不来，订阅直接断。只查专用入站——它是新字段，老配置里没有，
	// 不影响旧数据。
	dedicatedLabel := func(in NodeInbound) string {
		if in.RelayOnly {
			return "中转专用入站"
		}
		return "上游孪生入站"
	}
	for i := range inbounds {
		in := &inbounds[i]
		if !in.Enabled || !isDedicatedInbound(*in) {
			continue
		}
		for j := range inbounds {
			if i == j {
				continue
			}
			other := &inbounds[j]
			if !other.Enabled || other.Port != in.Port {
				continue
			}
			if inboundTransportIsTCP(*in) != inboundTransportIsTCP(*other) {
				continue
			}
			return fmt.Sprintf("%s %s 的端口 %d 已被 %s 占用（同一传输类型不能同端口），换一个端口", dedicatedLabel(*in), in.InboundTag, in.Port, other.InboundTag)
		}
	}
	// 专用入站的端口不能落在任何生效跳跃段里（v1.4.95）：普通 HY2
	// 入站的跳跃 DNAT 会把段内流量劫到 443，专用入站的端口就接不到
	// 流量了。自己的段也算（全局默认段／自填段都算）；普通入站自己
	// 的端口在自己段里不算冲突（DNAT 到自己是空操作），专用入站没
	// 有这个例外。
	ranges := hopRangesOf(inbounds, globalHopPorts)
	for i := range inbounds {
		if !inbounds[i].Enabled || !isDedicatedInbound(inbounds[i]) {
			continue
		}
		for _, r := range ranges {
			if inbounds[i].Port >= r[0] && inbounds[i].Port <= r[1] {
				return fmt.Sprintf("%s %s 的端口 %d 落在端口跳跃段 %d-%d 里，换一个段外的端口", dedicatedLabel(inbounds[i]), inbounds[i].InboundTag, inbounds[i].Port, r[0], r[1])
			}
		}
	}
	return validateHopPortsConflict(inbounds, globalHopPorts)
}

// relayPortMin／relayPortMax 中转专用入站端口段（v1.4.95）：与现有
// randomFreeInboundPort 同段（10000–60000）。下限 10000 的另一层用
// 意：agent 跳跃规则重叠时按端口排序保留先者，专用入站端口恒大于 443，
// 普通入站的跳跃规则恒优先（见 1495-changes.md §3／§4）。
const relayPortMin = 10000
const relayPortMax = 60000

// upstreamTwinPortMin／upstreamTwinPortMax 上游孪生入站端口段
// （v1.4.100，C 链接）：与中转专用同段（10000–60000），专用入站
// 共用一个分配器（randomFreePortInRange），避开已占用端口与跳跃段。
const upstreamTwinPortMin = 10000
const upstreamTwinPortMax = 60000

// randomFreePortInRange 在 [min, max] 里随机抽一个空闲端口（v1.4.100）：
// 排除已启用入站占用的端口、全局跳跃段与各入站已填的跳跃段。excludeID
// 排除的入站不占位（换端口时排除自己）。中转专用与上游孪生共用。
func randomFreePortInRange(inbounds []NodeInbound, excludeID int64, globalHopPorts string, min, max int) (int, error) {
	used := map[int]bool{}
	for _, in := range inbounds {
		if in.InboundID == excludeID || !in.Enabled {
			continue
		}
		used[in.Port] = true
	}
	// 跳跃段禁区：全局默认段＋各入站自填段（只看 HY2/TUIC 的段，
	// 其它协议填了段保存时已被 validateInbound 拦住）。
	blocked := func(p int) bool {
		if used[p] {
			return true
		}
		for _, hp := range hopRangesOf(inbounds, globalHopPorts) {
			if p >= hp[0] && p <= hp[1] {
				return true
			}
		}
		return false
	}
	for i := 0; i < 200; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(max-min+1)))
		if err != nil {
			return 0, err
		}
		port := min + int(n.Int64())
		if !blocked(port) {
			return port, nil
		}
	}
	return 0, fmt.Errorf("抽 200 次没抽到空闲端口")
}

// randomFreeRelayPort 给中转专用入站抽一个空闲端口（v1.4.95）：在
// 10000–60000 里随机抽，排除已启用入站占用的端口、全局跳跃段与各入站
// 已填的跳跃段。excludeID 排除的入站不占位（换端口时排除自己）。
func randomFreeRelayPort(inbounds []NodeInbound, excludeID int64, globalHopPorts string) (int, error) {
	return randomFreePortInRange(inbounds, excludeID, globalHopPorts, relayPortMin, relayPortMax)
}

// randomFreeUpstreamPort 给上游孪生入站抽一个空闲端口（v1.4.100，C
// 链接）：与中转专用同段（10000–60000）、同款排除规则（已占用端口与
// 跳跃段）。excludeID 排除的入站不占位（更新孪生时排除孪生自己）。
func randomFreeUpstreamPort(inbounds []NodeInbound, excludeID int64, globalHopPorts string) (int, error) {
	return randomFreePortInRange(inbounds, excludeID, globalHopPorts, upstreamTwinPortMin, upstreamTwinPortMax)
}

// hopRangesOf 收集全部跳跃段（v1.4.95）：全局默认段＋各入站自填段；
// 没填段的 HY2/TUIC 入站按全局默认段算（与 validateHopPortsConflict
// 同口径）。格式错的段跳过（保存时已被 validateInbound 拦住）。
func hopRangesOf(inbounds []NodeInbound, globalHopPorts string) [][2]int {
	var out [][2]int
	add := func(hp string) {
		lo, hi, _ := parseHopPorts(strings.TrimSpace(hp))
		if lo != 0 {
			out = append(out, [2]int{lo, hi})
		}
	}
	add(globalHopPorts)
	for i := range inbounds {
		if !inbounds[i].Enabled {
			continue
		}
		hp := strings.TrimSpace(inbounds[i].HopPorts)
		if hp == "" {
			continue
		}
		add(hp)
	}
	return out
}

// defaultRelayMultiplier 中转专用入站新建时的默认倍率（v1.4.95）：
// 本节点首条已启用、非中转专用、同 Protocol 的普通入站倍率（0／未填
// 按 1）×2，归一化（≤0／非法→1，>100 钳到 100）。没有同协议普通
// 入站时默认 2。9929 的普通入站倍率是 2 → 专用入站默认 4；美国01／
// 测试机普通入站是 1 → 默认 2。
func defaultRelayMultiplier(inbounds []NodeInbound, protocol string) float64 {
	base := 1.0
	for i := range inbounds {
		in := &inbounds[i]
		if !in.Enabled || in.RelayOnly || in.Protocol != protocol {
			continue
		}
		base = normalizeTrafficMultiplier(in.Multiplier)
		break
	}
	return normalizeTrafficMultiplier(base * 2)
}

// ---------- 上游孪生（v1.4.100，C 链接） ----------

// isDedicatedInbound 一条入站是不是“专用”入站（中转专用或上游孪
// 生）：专用入站另占一个 10000–60000 的端口、不能与同传输类型入站
// 同端口、不能落在跳跃段里（validateInboundList 里共用同一套检查）。
func isDedicatedInbound(in NodeInbound) bool {
	return in.RelayOnly || isUpstreamTwin(in)
}

// copyUpstreamTwinFields 把原入站的连接字段抄到孪生上（v1.4.100）：
// 协议／传输／安全／监听／跳跃段／SNI／域名／REALITY 密钥与参数／
// 证书／Flow／SS／SOCKS5／路由／限额／倍率／启用状态。孪生的端口、
// 上游、出口档位、ID、tag、UpstreamTwinOf 不动（调用方另行处理）。
// REALITY 密钥对与原入站共用同一套（同一身份、不同端口，Xray 允许多
// 入站共用一套 REALITY 密钥；C 链接自带这套 pbk／sid，独立可用）。
func copyUpstreamTwinFields(tw, orig *NodeInbound) {
	tw.Protocol = orig.Protocol
	tw.Transport = orig.Transport
	tw.Security = orig.Security
	tw.Listen = orig.Listen
	tw.HopPorts = orig.HopPorts
	tw.SNI = orig.SNI
	tw.Domain = orig.Domain
	tw.RealityPrivateKey = orig.RealityPrivateKey
	tw.RealityPublicKey = orig.RealityPublicKey
	tw.RealityShortID = orig.RealityShortID
	tw.RealityDest = orig.RealityDest
	tw.RealityServerName = orig.RealityServerName
	tw.RealityFingerprint = orig.RealityFingerprint
	tw.CertRef = orig.CertRef
	tw.Flow = orig.Flow
	tw.SSMethod = orig.SSMethod
	tw.SSPassword = orig.SSPassword
	tw.SocksUsername = orig.SocksUsername
	tw.SocksPassword = orig.SocksPassword
	tw.Routes = orig.Routes
	tw.Limits = orig.Limits
	tw.Multiplier = orig.Multiplier
	tw.Enabled = orig.Enabled
}

// setTwinUpstream 给孪生写上游（v1.4.100）：custom＝原入站自定义的
// 那套（地址／端口／账号／密码全抄），follow＝跟节点级上游走（孪生
// 自己记 follow，agent 渲染时按节点上游解析，节点上游一改孪生自动
// 跟着改）。同时把老 Upstream 开关同步成 mode==follow（与
// normalizeUpstreamMode 同款），出口档位不动（新建默认 auto，更新
// 时保留孪生现有的档位）。
func setTwinUpstream(tw *NodeInbound, host string, port int, user, pass, mode string) {
	if mode == "follow" {
		tw.UpstreamMode = "follow"
		tw.UpstreamHost = ""
		tw.UpstreamPort = 0
		tw.UpstreamUsername = ""
		tw.UpstreamPassword = ""
	} else {
		// 同地址且没带新凭证时，保留孪生上已有的账号密码：原入站的
		// 上游字段已被清掉（normalizeUpstreamMode 非 custom 即清），
		// 编辑原入站时“同地址留空保密码”没了参照，空凭证会把孪生
		// 的旧密码覆盖掉。换地址时空凭证＝清掉（与节点级上游同款）。
		if host == strings.TrimSpace(tw.UpstreamHost) {
			if user == "" {
				user = tw.UpstreamUsername
			}
			if pass == "" {
				pass = tw.UpstreamPassword
			}
		}
		tw.UpstreamMode = "custom"
		tw.UpstreamHost = host
		tw.UpstreamPort = port
		tw.UpstreamUsername = user
		tw.UpstreamPassword = pass
	}
	tw.Upstream = boolPtr(tw.UpstreamMode == "follow")
}

// buildUpstreamTwin 按原入站建一条上游孪生（v1.4.100）：tag＝原 tag＋
// "-C"，端口在 10000–60000 里随机抽（避开已占用端口与跳跃段），上
// 游按传入的生效上游写，出口档位继承原入站（原入站回直连后档位被归一
// 化清掉，档位只留在孪生上；之后孪生自己带档位，同步不再覆盖），倍率
// 与原入站一致（走上游不改变流量计量口径）。nextID 分配新 InboundID
// （调用方须持有锁，传 s.nodes.nextInboundIDLocked 或 load() 里的局部分配器）。
func buildUpstreamTwin(node *BackendNode, orig *NodeInbound, host string, port int, user, pass, mode string, globalHopPorts string, nextID func() int64) (NodeInbound, error) {
	tw := NodeInbound{
		NodeID:         orig.NodeID,
		InboundID:      nextID(),
		InboundTag:     upstreamTwinTag(orig.InboundTag),
		UpstreamTwinOf: strings.TrimSpace(orig.InboundTag),
	}
	copyUpstreamTwinFields(&tw, orig)
	// 新孪生继承原入站的出口档位（上游连同档位一起挪过来；原入站回直连
	// 后档位被归一化清掉，档位只留在孪生上）；之后孪生自己带档位，
	// 同步更新现有孪生时不再覆盖（copyUpstreamTwinFields 不碰档位）。
	tw.EgressIPVersion = strings.TrimSpace(orig.EgressIPVersion)
	if tw.EgressIPVersion != "v4" && tw.EgressIPVersion != "v6" {
		tw.EgressIPVersion = "auto"
	}
	setTwinUpstream(&tw, host, port, user, pass, mode)
	p, err := randomFreeUpstreamPort(node.Inbounds, 0, globalHopPorts)
	if err != nil {
		return NodeInbound{}, err
	}
	tw.Port = p
	return tw, nil
}

// syncUpstreamTwins 同步一台节点的上游孪生（v1.4.100，C 链接）：
//  - 原入站（非孪生、非中转专用）有生效上游（custom 带地址端口，或
//    follow 且节点级配了上游）→ 确保有一条孪生（没有就新建，有就按
//    原入站更新连接字段与上游；孪生的端口与出口档位保留不动），然
//    后把原入站的上游清掉、回直连（孪生接管上游，原 A 链接保持直连）。
//  - 孪生没了原入站（孤儿）→ 删掉，不留孤儿。
//  - 孪生自己没上游了（被改成直连，或 follow 但节点级上游已撤）→
//    删掉，不留一个名不副实的 C 链接。孪生去留认孪生自己身上的生效
//    上游：原入站经第一次同步后已是直连，之后再查原入站永远查不到
//    上游、孪生永存不住，所以不能按原入站判。撤上游的正确做法是删
//    孪生本身、或把孪生改成直连（见 deleted_twin）；只改原入站的其
//    它字段、原入站本来就是直连时，孪生不受影响。节点上游重配后，
//    在原入站上重设一次上游即可重建孪生。
// 只改内存，落盘与 bump 版本走调用方（与 normalizeUpstreamMode 同
// 款）。返回改没改过（调用方据此决定要不要 save／bump）。
func syncUpstreamTwins(node *BackendNode, globalHopPorts string, nextID func() int64) (bool, error) {
	if node == nil {
		return false, nil
	}
	changed := false
	// 第一遍：原入站有上游 → 建／更新孪生，原入站回直连。
	// 新孪生先收进 newTwins、最后统一追加（追加会重分配切片，遍
	// 历中持指针不安全；已有孪生的更新按下标做，不跨追加）。
	var newTwins []NodeInbound
	for i := range node.Inbounds {
		orig := &node.Inbounds[i]
		if isUpstreamTwin(*orig) || orig.RelayOnly {
			continue
		}
		// 已有孪生时，先按原入站同步连接字段（SNI、密钥、Flow 等）——
		// 原入站回直连后第一遍常跳过它（没上游），不先同步孪生的
		// SNI 之类就再也不同步了。孪生的端口、上游与出口档位不动。
		// 字段真变了才置 changed（否则第二次同步不再是 no-op）。
		twinIdx := -1
		for j := range node.Inbounds {
			if strings.TrimSpace(node.Inbounds[j].UpstreamTwinOf) == strings.TrimSpace(orig.InboundTag) {
				twinIdx = j
				break
			}
		}
		if twinIdx >= 0 {
			before := node.Inbounds[twinIdx]
			copyUpstreamTwinFields(&node.Inbounds[twinIdx], orig)
			if !reflect.DeepEqual(before, node.Inbounds[twinIdx]) {
				changed = true
			}
		}
		host, port, user, pass, mode, ok := effectiveUpstream(orig, node)
		if !ok {
			continue
		}
		if twinIdx >= 0 {
			tw := &node.Inbounds[twinIdx]
			setTwinUpstream(tw, host, port, user, pass, mode)
			normalizeEgressIPVersion(tw)
		} else {
			tw, err := buildUpstreamTwin(node, orig, host, port, user, pass, mode, globalHopPorts, nextID)
			if err != nil {
				return changed, err
			}
			newTwins = append(newTwins, tw)
		}
		// 原入站的上游清掉、回直连（孪生接管上游）。
		orig.UpstreamMode = "direct"
		orig.UpstreamHost = ""
		orig.UpstreamPort = 0
		orig.UpstreamUsername = ""
		orig.UpstreamPassword = ""
		orig.Upstream = boolPtr(false)
		normalizeEgressIPVersion(orig)
		changed = true
	}
	if len(newTwins) > 0 {
		node.Inbounds = append(node.Inbounds, newTwins...)
	}
	// 第二遍：清孤儿孪生与没上游的孪生。
	kept := make([]NodeInbound, 0, len(node.Inbounds))
	for i := range node.Inbounds {
		in := node.Inbounds[i]
		if !isUpstreamTwin(in) {
			kept = append(kept, in)
			continue
		}
		origExists := false
		for j := range node.Inbounds {
			if !isUpstreamTwin(node.Inbounds[j]) && strings.TrimSpace(node.Inbounds[j].InboundTag) == strings.TrimSpace(in.UpstreamTwinOf) {
				origExists = true
				break
			}
		}
		if !origExists {
			changed = true
			continue
		}
		// 孪生自己没上游了（被改成直连，或 follow 但节点级上游已
		// 撤）→ 删掉，不留一个名不副实的 C 链接。节点上游重配后，
		// 在原入站上重设一次上游即可重建孪生。
		if _, _, _, _, _, ok := effectiveUpstream(&in, node); !ok {
			changed = true
			continue
		}
		kept = append(kept, in)
	}
	if changed {
		node.Inbounds = kept
	}
	return changed, nil
}

// ---------- 视图：私钥绝不进管理接口 ----------

// sanitizedInbound 入站的管理接口视图：私钥去掉，自定义上游密码只
// 回有没有（upstream_has_password），其余字段原样。
func sanitizedInbound(in NodeInbound) NodeInbound {
	in.RealityPrivateKey = ""
	in.UpstreamHasPassword = in.UpstreamPassword != ""
	in.UpstreamPassword = ""
	return in
}

func sanitizedInbounds(inbounds []NodeInbound) []NodeInbound {
	out := make([]NodeInbound, 0, len(inbounds))
	for _, in := range inbounds {
		out = append(out, sanitizedInbound(in))
	}
	return out
}

// bumpNodeConfigVersionLocked 节点配置版本＋1（调用方须持有 n.mu；
// 改完调用方负责 saveLocked 落盘）。
func (n *nodeBackendStore) bumpNodeConfigVersionLocked(node *BackendNode) {
	node.ConfigVersion++
}

// nextInboundIDLocked 取下一个入站 id（调用方须持有 n.mu）。
func (n *nodeBackendStore) nextInboundIDLocked() int64 {
	if n.data.NextInboundID < 1 {
		n.data.NextInboundID = 1
	}
	id := n.data.NextInboundID
	n.data.NextInboundID++
	return id
}

// ---------- 管理接口（会话认证） ----------

// nodeIDFromPath 从 /api/v1/nodes/{id}/... 取节点 id。
func nodeIDFromPath(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// nodeInboundListItem 入站列表里的一条：入站本身＋单条链接可行性
// （v1.4.22：linkable／link_reason 由 backendInboundLinkable 算，
// 前端据此置灰「复制链接」「二维码」按钮并写明原因；不进 config，
// 只在列表响应里现算）。
// v1.4.99：UpstreamCap 是这条入站生效的上游的探测结果（按
// host:port 匹配，见 upstreamCapFor）；nil＝没探到（没配上游、
// 直连、或 agent 还没上报），前端显示“未探测”，自动档按只用 IPv4。
type nodeInboundListItem struct {
	NodeInbound
	Linkable   bool   `json:"linkable"`
	LinkReason string `json:"link_reason,omitempty"`
	UpstreamCap *UpstreamCap `json:"upstream_cap,omitempty"`
}

// handleNodeInboundsList GET /api/v1/nodes/{id}/inbounds：入站列表
// （私钥不返回；每条附 linkable／link_reason，见 nodeInboundListItem）。
func (s *Server) handleNodeInboundsList(w http.ResponseWriter, r *http.Request) {
	id, ok := nodeIDFromPath(r)
	if !ok {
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
	inbounds := sanitizedInbounds(node.Inbounds)
	upstreamHost := node.UpstreamHost
	upstreamPort := node.UpstreamPort
	nodeIPv6 := node.IPv6
	upstreamCaps := node.UpstreamCaps
	// 上游能力探测（v1.4.99）：锁内先按 host:port 配好每条入站的
	// 探测结果（upstreamCapFor 读 node.UpstreamCaps，解锁后再读
	// node 会竞态）；items 里只带算好的结果。
	caps := make([]*UpstreamCap, len(inbounds))
	for i := range inbounds {
		caps[i] = upstreamCapFor(node, &inbounds[i])
	}
	s.nodes.mu.Unlock()
	items := make([]nodeInboundListItem, 0, len(inbounds))
	for idx, in := range inbounds {
		// 中转专用入站不出直连单条链接（v1.4.95）：linkable 置 false
		// 并附原因，卡片上的“复制链接／二维码”按钮随之置灰。这里不
		// 动 backendInboundLinkable——它是 A/B 共用的事实来源，中转
		// （B）链接还要走它。
		if in.RelayOnly {
			items = append(items, nodeInboundListItem{NodeInbound: in, Linkable: false, LinkReason: "中转专用入站只出中转链接，不支持单条直连链接", UpstreamCap: caps[idx]})
			continue
		}
		ok, reason := backendInboundLinkable(in)
		items = append(items, nodeInboundListItem{NodeInbound: in, Linkable: ok, LinkReason: reason, UpstreamCap: caps[idx]})
	}
	// v1.4.48：回包带 upstream_host，前端据此决定入站编辑框里的
	// “走上游代理”开关置灰与否、卡片出口行显不显示。
	// v1.4.99：再带 upstream_port（添加表单跟随节点时配对探测结果
	// 用）、ipv6（“只用 IPv6”能不能选要看节点有没有 v6）与
	// upstream_caps（整张探测表，添加表单自定义上游按地址端口查）。
	writeJSON(w, 200, okResp(map[string]any{"node_id": id, "upstream_host": upstreamHost, "upstream_port": upstreamPort, "ipv6": nodeIPv6, "upstream_caps": upstreamCaps, "inbounds": items}))
}

// handleNodeInboundLink GET /api/v1/nodes/{id}/inbounds/{inbound_id}/link?user_id=...
// （v1.4.22）：单条入站链接＋二维码。user_id 是用户键（subuser:su-…／
// merged:ms-…，节点用户列表返回的 user_id 原样传）。
// 校验：节点存在、入站存在、用户存在且未停用、用户能访问该节点
// （节点侧 UserIDs＋用户侧四级指派，含入站级）、UUID 制协议要求该
// 用户在该节点有 UUID（v1.4.23：SS／SOCKS5 不要求 UUID，没 UUID
// 也能出链接）、入站能出单条链接（backendInboundLink，与订阅同一
// 套拼法）。
// 只读：不生成 UUID、不写 config、不 bump 版本（UUID 缺失时报错，
// 让调用方先拉一次节点用户列表——那条接口会补生成 UUID）。
// 链接与订阅里同一条入站的链接逐字一致；二维码用 qrDataURI（与订阅
// 同一套 go-qrcode，Medium 纠错、256px）；二维码生成失败时仍返回链接，
// qr 为空，前端显示“二维码生成失败，仅显示链接”。
func (s *Server) handleNodeInboundLink(w http.ResponseWriter, r *http.Request) {
	id, ok := nodeIDFromPath(r)
	if !ok {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	inboundID, err := strconv.ParseInt(r.PathValue("inbound_id"), 10, 64)
	if err != nil || inboundID <= 0 {
		writeJSON(w, 400, errResp("入站 id 不对"))
		return
	}
	userKey := strings.TrimSpace(r.URL.Query().Get("user_id"))
	kind, userID, found := strings.Cut(userKey, ":")
	if !found || (kind != "subuser" && kind != "merged" && kind != "indmerged") || strings.TrimSpace(userID) == "" {
		writeJSON(w, 400, errResp("请先选一个用户"))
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
	var in *NodeInbound
	for i := range node.Inbounds {
		if node.Inbounds[i].InboundID == inboundID {
			in = &node.Inbounds[i]
			break
		}
	}
	if in == nil {
		writeJSON(w, 404, errResp("入站不存在"))
		return
	}
	// 中转专用入站不出直连单条链接（v1.4.95）：它只出中转（B）链接，
	// 单条链接接口本质是直连链接；中转链接请从订阅里拿。
	if in.RelayOnly {
		writeJSON(w, 400, errResp("中转专用入站不出直连链接：它只出中转链接，请从订阅里拿"))
		return
	}
	// 用户：存在、未停用、能访问该节点（含入站级指派）。
	var uuids map[string]string
	var scope string
	var targets []string
	var groupID string
	var userName string
	var disabled bool
	// effSel 是这份订阅的生效节点勾选（v1.4.47）：与订阅拼装同一口径，
	// 勾选里收窄掉的入站在这里也拿不到单条链接。
	var effSel []SubSelection
	switch kind {
	case "subuser":
		u := findSubUserByID(s.cfg.SubUsers, userID)
		if u == nil {
			writeJSON(w, 404, errResp("用户不存在"))
			return
		}
		uuids, scope, targets, groupID, userName, disabled = u.NodeUUIDs, u.BackendScope, u.BackendTargets, u.GroupID, u.Name, u.Disabled
		effSel = s.effectiveNodeSelectionForSubUser(u)
	case "indmerged":
		ims := findIndependentMergedSubByID(s.cfg.IndependentMergedSubs, userID)
		if ims == nil {
			writeJSON(w, 404, errResp("用户不存在"))
			return
		}
		uuids, scope, targets, userName, disabled = ims.NodeUUIDs, ims.BackendScope, ims.BackendTargets, ims.Name, ims.Disabled
		effSel = ims.Selection
	}
	if disabled {
		writeJSON(w, 400, errResp("该用户已停用"))
		return
	}
	if !nodeHasUser(node, userKey) || !s.backendAssignAllows(scope, targets, groupID, node) {
		writeJSON(w, 403, errResp("该用户不能访问这个节点"))
		return
	}
	if allowed := intersectAllowed(backendAssignInbounds(scope, targets, node), selectionInboundsForNode(effSel, node)); allowed != nil {
		found := false
		for _, tag := range allowed {
			if tag == in.InboundTag {
				found = true
				break
			}
			// 上游孪生（v1.4.100，C 链接）：指派／勾选了原入站，就能
			// 拿它的孪生单条链接（C 链接跟着原入站走，不用另指派）。
			if isUpstreamTwin(*in) && tag == strings.TrimSpace(in.UpstreamTwinOf) {
				found = true
				break
			}
		}
		if !found {
			writeJSON(w, 403, errResp("该用户没有被指派这个入站"))
			return
		}
	}
	uuid := ""
	if uuids != nil {
		uuid = uuids[node.Address]
	}
	// UUID 门控在协议级（v1.4.23）：只有 UUID 制协议要求 UUID，
	// SS／SOCKS5 不要求，没 UUID 也能出链接。
	if backendInboundNeedsUUID(*in) && uuid == "" {
		writeJSON(w, 400, errResp("该用户在该节点还没有 UUID：先打开节点用户列表同步一次，再回来复制链接"))
		return
	}
	// 上游孪生出 C 链接（v1.4.100），不是 A 链接。
	var l subLink
	if isUpstreamTwin(*in) {
		l, ok = backendInboundUpstreamLink(*node, *in, uuid, s.effectiveHopPorts(*in))
	} else {
		l, ok = backendInboundLink(*node, *in, uuid, s.effectiveHopPorts(*in))
	}
	if !ok {
		_, reason := backendInboundLinkable(*in)
		if reason == "" {
			reason = "该入站现在出不了单条链接"
		}
		writeJSON(w, 400, errResp(reason))
		return
	}
	qr, _ := qrDataURI(l.Link)
	writeJSON(w, 200, okResp(map[string]any{
		"node_id": id, "inbound_id": inboundID, "inbound_tag": in.InboundTag,
		"user_id": userKey, "username": userName,
		"label": l.Name, "link": l.Link, "qr": qr,
	}))
}

// inboundRequest 入站的新增／修改请求体（§4.3 字段；私钥不接受，
// 轮换走单独的接口）。
type inboundRequest struct {
	InboundTag         string  `json:"inbound_tag"`
	Protocol           string  `json:"protocol"`
	Transport          string  `json:"transport"`
	Security           string  `json:"security"`
	Port               int     `json:"port"`
	Listen             string  `json:"listen"`
	SNI                string  `json:"sni"`
	Domain             string  `json:"domain"`
	RealityDest        string  `json:"reality_dest"`
	RealityServerName  string  `json:"reality_server_names"`
	RealityFingerprint string  `json:"reality_fingerprint"`
	CertRef            int64   `json:"cert_ref"`
	Flow               string  `json:"flow"`
	SSMethod           string  `json:"ss_method"`
	SSPassword         string  `json:"ss_password"`
	SocksUsername      string  `json:"socks_username"`
	SocksPassword      string  `json:"socks_password"`
	Multiplier         float64 `json:"multiplier"`
	// Upstream 走上游代理（v1.4.48）：指针，nil＝没带这个字段＝不改；
	// 新建时没带＝默认跟随节点（v1.4.51 改）。v1.4.51 起主字段是
	// UpstreamMode（三档），这个 bool 只留给老客户端／老前端兼容：
	// 没带 upstream_mode 但带了 upstream 时按它推导档位（true→
	// follow，false→direct）。
	Upstream           *bool   `json:"upstream,omitempty"`
	// UpstreamMode 上游选择（v1.4.51）：follow＝跟随节点、custom＝
	// 自定义上游、direct＝直连；空串＝没带＝不改（新建默认 follow）。
	UpstreamMode       string  `json:"upstream_mode,omitempty"`
	// 自定义上游（v1.4.51，mode=custom 时用）：地址、端口、用户名、
	// 密码。密码留空＝不改（地址换了后留空＝新上游没密码，旧凭证
	// 不带过去，与节点级上游同款）。
	UpstreamHost       string  `json:"upstream_host,omitempty"`
	UpstreamPort       int     `json:"upstream_port,omitempty"`
	UpstreamUsername   string  `json:"upstream_username,omitempty"`
	UpstreamPassword   string  `json:"upstream_password,omitempty"`
	// EgressIPVersion 出口 IP 版本（v1.4.99）：auto／v4／v6；空串＝
	// 没带＝不改（新建默认 auto，由 normalizeEgressIPVersion 补）。
	// 只在 follow／custom 入站上有意义，direct 上归一化清掉。
	EgressIPVersion    string  `json:"egress_ip_version,omitempty"`
	// RelayOnly 中转专用入站（v1.4.95）：指针，nil＝没带这个字段＝不改；
	// 新建时没带＝普通入站。编辑弹窗与添加表单始终带这个字段（复选框
	// 恒有值）；只发 enabled 的开关切换不带，不会误清。
	RelayOnly          *bool   `json:"relay_only,omitempty"`
	Enabled            *bool   `json:"enabled"`
}

// applyInboundRequest 把请求体写进一条入站（新建时补默认值）。
func applyInboundRequest(in *NodeInbound, req inboundRequest, isNew bool) {
	if req.InboundTag != "" {
		in.InboundTag = strings.TrimSpace(req.InboundTag)
	}
	if req.Protocol != "" {
		in.Protocol = strings.TrimSpace(req.Protocol)
	}
	if req.Transport != "" {
		in.Transport = strings.TrimSpace(req.Transport)
	}
	if req.Security != "" {
		in.Security = strings.TrimSpace(req.Security)
	}
	if req.Port != 0 {
		in.Port = req.Port
	}
	if req.Listen != "" {
		in.Listen = strings.TrimSpace(req.Listen)
	}
	if req.SNI != "" {
		in.SNI = strings.TrimSpace(req.SNI)
	}
	if req.Domain != "" {
		in.Domain = strings.TrimSpace(req.Domain)
	}
	if req.RealityDest != "" {
		in.RealityDest = strings.TrimSpace(req.RealityDest)
	}
	if req.RealityServerName != "" {
		in.RealityServerName = strings.TrimSpace(req.RealityServerName)
	}
	if req.RealityFingerprint != "" {
		in.RealityFingerprint = strings.TrimSpace(req.RealityFingerprint)
	}
	if req.CertRef != 0 {
		in.CertRef = req.CertRef
	}
	if req.Flow != "" {
		in.Flow = strings.TrimSpace(req.Flow)
	}
	if req.SSMethod != "" {
		in.SSMethod = strings.TrimSpace(req.SSMethod)
	}
	if req.SSPassword != "" {
		in.SSPassword = req.SSPassword
	}
	if req.SocksUsername != "" {
		in.SocksUsername = strings.TrimSpace(req.SocksUsername)
	}
	if req.SocksPassword != "" {
		in.SocksPassword = req.SocksPassword
	}
	if req.Multiplier != 0 {
		in.Multiplier = req.Multiplier
	}
	// 中转专用（v1.4.95）：指针，nil＝没带＝不改（只发 enabled 的开关
	// 切换不带，不会误清）；带了就按值写。
	if req.RelayOnly != nil {
		in.RelayOnly = *req.RelayOnly
	}
	// 上游选择（v1.4.51）：三档。upstream_mode 没带时，老 bool 有带
	// 就按它推导（true→follow，false→direct）；都没带＝不改。
	// custom 时地址／端口／用户名按“带了就写”；密码留空＝不改，
	// 换了地址后留空＝新上游没密码（旧凭证不带过去，与节点级上
	// 游同款）；切到 follow／direct 时自定义字段全清（不留过期
	// 凭证）。编辑时地址留空＝不改（与 SNI 等字段同款“留空不改”）。
	if req.UpstreamMode != "" {
		mode := strings.TrimSpace(req.UpstreamMode)
		if mode == "custom" {
			newHost := strings.TrimSpace(req.UpstreamHost)
			hostChanged := newHost != "" && newHost != strings.TrimSpace(in.UpstreamHost)
			if newHost != "" {
				in.UpstreamHost = newHost
			}
			if req.UpstreamPort != 0 {
				in.UpstreamPort = req.UpstreamPort
			}
			if hostChanged {
				in.UpstreamUsername = strings.TrimSpace(req.UpstreamUsername)
				in.UpstreamPassword = req.UpstreamPassword
			} else {
				if strings.TrimSpace(req.UpstreamUsername) != "" {
					in.UpstreamUsername = strings.TrimSpace(req.UpstreamUsername)
				}
				if req.UpstreamPassword != "" {
					in.UpstreamPassword = req.UpstreamPassword
				}
			}
			in.UpstreamMode = "custom"
		} else {
			in.UpstreamMode = mode
			in.UpstreamHost = ""
			in.UpstreamPort = 0
			in.UpstreamUsername = ""
			in.UpstreamPassword = ""
		}
	} else if req.Upstream != nil {
		if *req.Upstream {
			in.UpstreamMode = "follow"
		} else {
			in.UpstreamMode = "direct"
		}
		in.UpstreamHost = ""
		in.UpstreamPort = 0
		in.UpstreamUsername = ""
		in.UpstreamPassword = ""
	}
	// 出口 IP 版本（v1.4.99）：带了就写（空串＝没带＝不改）；非法值
	// 与 direct 上的值由末尾的 normalizeEgressIPVersion 处理
	// （非法→auto，direct→清掉），validateInbound 再拦一遍直接调
	// 用的非法值。
	if req.EgressIPVersion != "" {
		in.EgressIPVersion = strings.TrimSpace(req.EgressIPVersion)
	}
	if req.Enabled != nil {
		in.Enabled = *req.Enabled
	}
	if isNew {
		if in.Multiplier == 0 {
			in.Multiplier = 1
		}
		if in.UpstreamMode == "" {
			// v1.4.51：新入站默认跟随节点（节点没配上游时就是直连）。
			in.UpstreamMode = "follow"
		}
		if strings.TrimSpace(in.Listen) == "" {
			in.Listen = "0.0.0.0"
		}
		if in.RealityFingerprint == "" && (in.Transport == "reality" || in.Transport == "xhttp") {
			in.RealityFingerprint = "chrome"
		}
		// 切片 6：备用协议的新建默认值——端口没填时按协议补模板
		// 默认值（SS／SS2022 8388，SOCKS5 1080）；密码没填时自动
		// 生成（可改；只在新建时生成，编辑留空不改）。SS2022 的密码
		// 不是普通随机串，而是对应方法长度的 base64 密钥（agent 0.1.7
		// 实测口径：128-gcm 16 字节、256-gcm／chacha20 32 字节），
		// 否则 Xray 应用配置时报 bad key 拒掉；普通 SS 与 SOCKS5
		// 仍生成 16 位随机密码。
		if in.Port == 0 {
			switch in.Protocol {
			case "shadowsocks":
				in.Port = defaultShadowsocksPort
			case "socks":
				in.Port = defaultSocksPort
			}
		}
		if in.Protocol == "shadowsocks" && strings.TrimSpace(in.SSPassword) == "" {
			if n, ok := ss2022KeyBytes(in.SSMethod); ok {
				in.SSPassword = generateSS2022Key(n)
			} else if strings.HasPrefix(in.SSMethod, "2022-") {
				// 不在表里的 2022 方法：默认按 32 字节生成（校验对未知
				// 方法只要求 16 或 32 字节，不会把自动生成的挡住）。
				in.SSPassword = generateSS2022Key(32)
			} else {
				in.SSPassword = randomPassword(16)
			}
		}
		if in.Protocol == "socks" && strings.TrimSpace(in.SocksPassword) == "" {
			in.SocksPassword = randomPassword(16)
		}
	}
	// 归一化：非法值→follow，非 custom 清字段，老开关同步成
	// mode==follow（新建与编辑都走这里，下发文档里的老开关永不为 nil）。
	normalizeUpstreamMode(in)
	// VLESS+REALITY 入站的 Flow 写死 xtls-rprx-vision（v1.4.96 只补
	// 中转专用，v1.4.97 起普通入站也补）：订阅链接生成器空 Flow
	// 默认补 vision（node_backend_sub.go），agent 按存值渲染、空
	// 就不带 flow，带 vision 的客户端对上没 flow 的服务端用户会
	// 失败；存值与链接必须一致。新建与改勾都走这里（编辑表单不发
	// flow，留空不改；空着的就是要补的）。
	backfillRelayVisionFlow(in)
}

// backfillRelayVisionFlow VLESS+REALITY 入站 Flow 为空时补
// xtls-rprx-vision（v1.4.96 只补中转专用，v1.4.97 起普通入站也补；
// 函数名沿用 1.4.96，范围已扩到普通入站）。XHTTP 不碰
// （transport=xhttp，Vision 在 Xray 里非法），HY2 没有 flow 概念。
func backfillRelayVisionFlow(in *NodeInbound) {
	if strings.TrimSpace(in.Flow) == "" &&
		in.Protocol == "vless" && in.Transport == "reality" && in.Security == "reality" {
		in.Flow = "xtls-rprx-vision"
	}
}

// handleNodeInboundsCreate POST /api/v1/nodes/{id}/inbounds：添加入站。
func (s *Server) handleNodeInboundsCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := nodeIDFromPath(r)
	if !ok {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	var req inboundRequest
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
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
	in := NodeInbound{NodeID: id, Enabled: true}
	// 中转专用入站新建时倍率没填（0）按 2×同协议普通入站补默认
	// （v1.4.95：9929 普通入站是 2 → 默认 4，其余节点普通入站是 1
	// → 默认 2）；填了就用填的值。须在 apply 之前算——apply 会把
	// 0 倍率补成 1，算完就分不清“没填”还是“填了 1”。
	if req.RelayOnly != nil && *req.RelayOnly && req.Multiplier == 0 {
		req.Multiplier = defaultRelayMultiplier(node.Inbounds, req.Protocol)
	}
	applyInboundRequest(&in, req, true)
	// 中转专用入站端口留空（0）时自动分配（v1.4.95）：10000–60000
	// 里随机抽，避开已占用端口与跳跃段。须在整表校验之前分好，
	// 否则 validateInbound 会把 0 端口拦住。
	if in.RelayOnly && req.Port == 0 && (in.Port < relayPortMin || in.Port > relayPortMax) {
		p, err := randomFreeRelayPort(node.Inbounds, 0, s.hopPortsSettings())
		if err != nil {
			writeJSON(w, 500, errResp("分配中转专用入站端口失败："+err.Error()))
			return
		}
		in.Port = p
	}
	// REALITY 入站没带 SNI／dest 时填占位默认值（真实值部署时再改），
	// 再从 SNI 同步 dest 与 serverNames（SNI 是唯一事实来源，v1.4.2）。
	if (in.Transport == "reality" || in.Transport == "xhttp") && in.SNI == "" {
		in.SNI = realityDefaultSNI
	}
	if (in.Transport == "reality" || in.Transport == "xhttp") && in.RealityDest == "" {
		in.RealityDest = realityDefaultDest
	}
	syncRealitySNIFields(&in)
	// REALITY 入站新建时生成密钥对。
	if in.Transport == "reality" || in.Transport == "xhttp" {
		priv, pub, err := generateRealityKeypair()
		if err != nil {
			writeJSON(w, 500, errResp("生成 REALITY 密钥失败："+err.Error()))
			return
		}
		in.RealityPrivateKey = priv
		in.RealityPublicKey = pub
		in.RealityShortID = newRealityShortID()
	}
	in.InboundID = s.nodes.nextInboundIDLocked()
	candidate := append(append([]NodeInbound{}, node.Inbounds...), in)
	// 上游孪生（v1.4.100，C 链接）：新建入站带上游时自动建孪生、原入
	// 站回直连。在候选副本上跑同步（校验失败不污染内存里的节点），
	// 校验通过才落盘。
	tmpNode := *node
	tmpNode.Inbounds = candidate
	if _, err := syncUpstreamTwins(&tmpNode, s.hopPortsSettings(), s.nodes.nextInboundIDLocked); err != nil {
		writeJSON(w, 500, errResp("建上游孪生失败："+err.Error()))
		return
	}
	if msg := validateInboundList(tmpNode.Inbounds, s.hopPortsSettings()); msg != "" {
		writeJSON(w, 400, errResp(msg))
		return
	}
	node.Inbounds = tmpNode.Inbounds
	// 回包用同步后的入站（原入站的上游已被清掉、回直连）。
	saved := in
	for i := range node.Inbounds {
		if node.Inbounds[i].InboundID == in.InboundID {
			saved = node.Inbounds[i]
			break
		}
	}
	s.nodes.bumpNodeConfigVersionLocked(node)
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "添加入站", fmt.Sprintf("节点 %d 入站 %s", node.ID, in.InboundTag), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{"inbound_id": in.InboundID, "inbound": sanitizedInbound(saved)}))
}

// handleNodeInboundsUpdate PUT /api/v1/nodes/{id}/inbounds/{inbound_id}：
// 改入站（私钥保留，不可改；改端口／协议后节点 60 秒内应用）。
func (s *Server) handleNodeInboundsUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := nodeIDFromPath(r)
	if !ok {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	inboundID, err := strconv.ParseInt(r.PathValue("inbound_id"), 10, 64)
	if err != nil || inboundID <= 0 {
		writeJSON(w, 400, errResp("入站 id 不对"))
		return
	}
	var req inboundRequest
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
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
	idx := -1
	for i := range node.Inbounds {
		if node.Inbounds[i].InboundID == inboundID {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeJSON(w, 404, errResp("入站不存在"))
		return
	}
	updated := node.Inbounds[idx]
	applyInboundRequest(&updated, req, false)
	// 把已存在入站改勾为中转专用、端口又没重填（0）时，旧端口
	// （如 443）不在 10000–60000 段里，自动分配一个（v1.4.95）；
	// 显式填了段内端口就用填的值。只在端口没填时触发，开关切换
	// （只发 enabled）不会误改端口。
	if updated.RelayOnly && req.Port == 0 && (updated.Port < relayPortMin || updated.Port > relayPortMax) {
		p, err := randomFreeRelayPort(node.Inbounds, updated.InboundID, s.hopPortsSettings())
		if err != nil {
			writeJSON(w, 500, errResp("分配中转专用入站端口失败："+err.Error()))
			return
		}
		updated.Port = p
	}
	// SNI 是唯一事实来源：REALITY/XHTTP 入站改 SNI 时 dest 与
	// serverNames 跟着同步（v1.4.2 修 SNI 编辑不同步；只改端口等
	// 其它字段时也同步一次，旧数据即自愈）。
	syncRealitySNIFields(&updated)
	candidate := append([]NodeInbound{}, node.Inbounds...)
	candidate[idx] = updated
	// 上游孪生（v1.4.100，C 链接）：改入站带上游时自动建／更新孪生、
	// 原入站回直连；孪生自身改到直连（撤上游）时同步删掉孪生。在候选
	// 副本上跑同步，校验通过才落盘。
	tmpNode := *node
	tmpNode.Inbounds = candidate
	if _, err := syncUpstreamTwins(&tmpNode, s.hopPortsSettings(), s.nodes.nextInboundIDLocked); err != nil {
		writeJSON(w, 500, errResp("同步上游孪生失败："+err.Error()))
		return
	}
	if msg := validateInboundList(tmpNode.Inbounds, s.hopPortsSettings()); msg != "" {
		writeJSON(w, 400, errResp(msg))
		return
	}
	node.Inbounds = tmpNode.Inbounds
	s.nodes.bumpNodeConfigVersionLocked(node)
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	// 回包用同步后的入站（原入站的上游可能已被清掉、回直连；孪生改
	// 到直连时已被同步删掉，回包告诉前端孪生已删、刷新列表）。
	var saved *NodeInbound
	for i := range node.Inbounds {
		if node.Inbounds[i].InboundID == inboundID {
			saved = &node.Inbounds[i]
			break
		}
	}
	if saved == nil {
		writeJSON(w, 200, okResp(map[string]any{"inbound": nil, "deleted_twin": true}))
		return
	}
	s.audit(s.currentUser(r), "修改入站", fmt.Sprintf("节点 %d 入站 %s", node.ID, updated.InboundTag), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{"inbound": sanitizedInbound(*saved)}))
}

// handleNodeInboundsDelete DELETE /api/v1/nodes/{id}/inbounds/{inbound_id}：
// 删除入站，节点 60 秒内下线该入站。
func (s *Server) handleNodeInboundsDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := nodeIDFromPath(r)
	if !ok {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	inboundID, err := strconv.ParseInt(r.PathValue("inbound_id"), 10, 64)
	if err != nil || inboundID <= 0 {
		writeJSON(w, 400, errResp("入站 id 不对"))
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
	idx := -1
	for i := range node.Inbounds {
		if node.Inbounds[i].InboundID == inboundID {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeJSON(w, 404, errResp("入站不存在"))
		return
	}
	tag := node.Inbounds[idx].InboundTag
	isTwin := isUpstreamTwin(node.Inbounds[idx])
	// 上游孪生（v1.4.100，C 链接）：删原入站时把它的孪生一起删掉
	// （C 链接随之消失），不留孤儿孪生；删孪生本身时只删它自己。
	kept := make([]NodeInbound, 0, len(node.Inbounds))
	for _, in := range node.Inbounds {
		if in.InboundID == inboundID {
			continue
		}
		if !isTwin && strings.TrimSpace(in.UpstreamTwinOf) == strings.TrimSpace(tag) {
			continue
		}
		kept = append(kept, in)
	}
	node.Inbounds = kept
	s.nodes.bumpNodeConfigVersionLocked(node)
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "删除入站", fmt.Sprintf("节点 %d 入站 %s", node.ID, tag), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{"deleted_id": inboundID}))
}

// handleNodeInboundsDefaultTrio POST /api/v1/nodes/{id}/inbounds/default-trio：
// 一键生成默认三件套。请求 {domain}：HY2 要用的域名；没有域名时只
// 生成前两条并提示。已存在的 tag 跳过不重复建；三条都已存在时报错。
func (s *Server) handleNodeInboundsDefaultTrio(w http.ResponseWriter, r *http.Request) {
	id, ok := nodeIDFromPath(r)
	if !ok {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	var req struct {
		Domain string `json:"domain"`
	}
	if r.ContentLength != 0 {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := decodeJSON(r, &req); err != nil {
			writeJSON(w, 400, errResp("请求格式不对"))
			return
		}
	}
	domain := strings.TrimSpace(req.Domain)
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
	existing := map[string]bool{}
	for _, in := range node.Inbounds {
		existing[in.InboundTag] = true
	}
	var created []NodeInbound
	var note string
	// reality-443：VLESS＋REALITY＋Vision，TCP 443。
	if !existing["reality-443"] {
		priv, pub, err := generateRealityKeypair()
		if err != nil {
			writeJSON(w, 500, errResp("生成 REALITY 密钥失败："+err.Error()))
			return
		}
		created = append(created, NodeInbound{
			NodeID: node.ID, InboundID: s.nodes.nextInboundIDLocked(),
			InboundTag: "reality-443", Protocol: "vless", Transport: "reality",
			Security: "reality", Port: 443, Listen: "0.0.0.0", SNI: realityDefaultSNI,
			RealityPrivateKey: priv, RealityPublicKey: pub,
			RealityShortID: newRealityShortID(), RealityDest: realityDefaultDest,
			RealityServerName: realityDefaultSNI, RealityFingerprint: "chrome",
			Flow: "xtls-rprx-vision", Multiplier: 1, Upstream: boolPtr(false), Enabled: true,
		})
	}
	// xhttp-443：VLESS＋REALITY＋XHTTP，TCP 8443（443 由 reality-443 独占）。
	if !existing["xhttp-443"] {
		priv, pub, err := generateRealityKeypair()
		if err != nil {
			writeJSON(w, 500, errResp("生成 REALITY 密钥失败："+err.Error()))
			return
		}
		created = append(created, NodeInbound{
			NodeID: node.ID, InboundID: s.nodes.nextInboundIDLocked(),
			InboundTag: "xhttp-443", Protocol: "vless", Transport: "xhttp",
			Security: "reality", Port: 8443, Listen: "0.0.0.0", SNI: realityDefaultSNI,
			RealityPrivateKey: priv, RealityPublicKey: pub,
			RealityShortID: newRealityShortID(), RealityDest: realityDefaultDest,
			RealityServerName: realityDefaultSNI, RealityFingerprint: "chrome",
			Multiplier: 1, Upstream: boolPtr(false), Enabled: true,
		})
	}
	// hy2-443：Hysteria2，UDP 443；要真实域名，没有就不生成。
	if domain != "" && !existing["hy2-443"] {
		created = append(created, NodeInbound{
			NodeID: node.ID, InboundID: s.nodes.nextInboundIDLocked(),
			InboundTag: "hy2-443", Protocol: "hysteria2", Transport: "quic",
			Security: "tls", Port: 443, Listen: "0.0.0.0", SNI: domain, Domain: domain,
			Multiplier: 1, Upstream: boolPtr(false), Enabled: true,
		})
	}
	if len(created) == 0 {
		writeJSON(w, 400, errResp("默认三件套已存在，不用重复生成"))
		return
	}
	candidate := append(append([]NodeInbound{}, node.Inbounds...), created...)
	if msg := validateInboundList(candidate, s.hopPortsSettings()); msg != "" {
		writeJSON(w, 400, errResp(msg))
		return
	}
	node.Inbounds = candidate
	s.nodes.bumpNodeConfigVersionLocked(node)
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	if domain == "" {
		note = "没有填域名，只生成了 REALITY＋XHTTP 两条；HY2 需要真实域名，填了域名再点一次就能补上"
	} else {
		note = "三条都生成了；HY2 需要面板签发的证书（切片 7）与 sing-box 监管（切片 5），现在还跑不起来，先跑 REALITY 两条"
	}
	s.audit(s.currentUser(r), "生成默认三件套", fmt.Sprintf("节点 %d 生成 %d 条入站", node.ID, len(created)), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{
		"created": sanitizedInbounds(created), "note": note,
		"inbounds": sanitizedInbounds(node.Inbounds),
	}))
}

// handleNodeInboundRotateRealityKey POST /api/v1/nodes/{id}/inbounds/{inbound_id}/rotate-reality-key：
// 轮换 REALITY 密钥（只对 REALITY／XHTTP 入站有效）。轮换后旧订阅
// 链接失效，用户须重新导入。
func (s *Server) handleNodeInboundRotateRealityKey(w http.ResponseWriter, r *http.Request) {
	id, ok := nodeIDFromPath(r)
	if !ok {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	inboundID, err := strconv.ParseInt(r.PathValue("inbound_id"), 10, 64)
	if err != nil || inboundID <= 0 {
		writeJSON(w, 400, errResp("入站 id 不对"))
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
	idx := -1
	for i := range node.Inbounds {
		if node.Inbounds[i].InboundID == inboundID {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeJSON(w, 404, errResp("入站不存在"))
		return
	}
	in := &node.Inbounds[idx]
	if in.Transport != "reality" && in.Transport != "xhttp" {
		writeJSON(w, 400, errResp("只有 REALITY 入站才能轮换密钥"))
		return
	}
	priv, pub, err := generateRealityKeypair()
	if err != nil {
		writeJSON(w, 500, errResp("生成 REALITY 密钥失败："+err.Error()))
		return
	}
	in.RealityPrivateKey = priv
	in.RealityPublicKey = pub
	in.RealityShortID = newRealityShortID()
	s.nodes.bumpNodeConfigVersionLocked(node)
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "轮换 REALITY 密钥", fmt.Sprintf("节点 %d 入站 %s", node.ID, in.InboundTag), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{
		"inbound": sanitizedInbound(*in),
		"note":    "密钥已换，旧订阅链接失效，用户须重新导入",
	}))
}

// ---------- 一键换端口（v1.4.2，切片 3） ----------

// randomFreeInboundPort 在 10000–60000 里随机抽一个空闲端口：避开
// 同节点其它已启用入站占的端口（TCP 与 UDP 端口是两个名字空间，这里
// 从严：两个都避开，换出来的端口一定不撞）；抽 100 次抽不到就报错，
// 调用方直接 500。特权端口（<1024）不抽，443 不在抽取范围里。
func randomFreeInboundPort(inbounds []NodeInbound, excludeID int64) (int, error) {
	used := map[int]bool{}
	for _, in := range inbounds {
		if in.InboundID == excludeID || !in.Enabled {
			continue
		}
		used[in.Port] = true
	}
	for i := 0; i < 100; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(50001))
		if err != nil {
			return 0, err
		}
		port := 10000 + int(n.Int64())
		if !used[port] {
			return port, nil
		}
	}
	return 0, fmt.Errorf("抽 100 次没抽到空闲端口")
}

// handleNodeInboundChangePort POST /api/v1/nodes/{id}/inbounds/{inbound_id}/change-port：
// 一键换端口。给该入站换一个随机空闲端口（避开已占用端口，换完走
// validateInboundList 全表校验——443 冲突等一样拦得住），bump 配置
// 版本号，节点 60 秒内应用；订阅按配置渲染，自动跟着更新，不用另做。
func (s *Server) handleNodeInboundChangePort(w http.ResponseWriter, r *http.Request) {
	id, ok := nodeIDFromPath(r)
	if !ok {
		writeJSON(w, 400, errResp("节点 id 不对"))
		return
	}
	inboundID, err := strconv.ParseInt(r.PathValue("inbound_id"), 10, 64)
	if err != nil || inboundID <= 0 {
		writeJSON(w, 400, errResp("入站 id 不对"))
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
	idx := -1
	for i := range node.Inbounds {
		if node.Inbounds[i].InboundID == inboundID {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeJSON(w, 404, errResp("入站不存在"))
		return
	}
	oldPort := node.Inbounds[idx].Port
	// 中转专用／上游孪生入站换端口走专用分配器（v1.4.95／v1.4.100）：
	// 10000–60000 里抽，避开已占用端口与跳跃段；普通入站走原来的随机端口。
	var newPort int
	if node.Inbounds[idx].RelayOnly {
		newPort, err = randomFreeRelayPort(node.Inbounds, inboundID, s.hopPortsSettings())
	} else if isUpstreamTwin(node.Inbounds[idx]) {
		newPort, err = randomFreeUpstreamPort(node.Inbounds, inboundID, s.hopPortsSettings())
	} else {
		newPort, err = randomFreeInboundPort(node.Inbounds, inboundID)
	}
	if err != nil {
		writeJSON(w, 500, errResp("换端口失败："+err.Error()))
		return
	}
	updated := node.Inbounds[idx]
	updated.Port = newPort
	candidate := append([]NodeInbound{}, node.Inbounds...)
	candidate[idx] = updated
	if msg := validateInboundList(candidate, s.hopPortsSettings()); msg != "" {
		writeJSON(w, 400, errResp(msg))
		return
	}
	node.Inbounds = candidate
	s.nodes.bumpNodeConfigVersionLocked(node)
	if err := s.nodes.saveLocked(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "入站换端口", fmt.Sprintf("节点 %d 入站 %s 端口 %d→%d", node.ID, updated.InboundTag, oldPort, newPort), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{
		"inbound":  sanitizedInbound(updated),
		"old_port": oldPort, "new_port": newPort,
		"note": "端口已换，节点 60 秒内应用，订阅自动更新",
	}))
}
