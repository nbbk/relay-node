package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ---------- 设置 ----------

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	latest, update := s.latestVersion()
	relayAddr := ""
	if rc, _, err := s.readRelayConf(); err == nil {
		relayAddr = rc.RelayAddr
	}
	writeJSON(w, 200, okResp(map[string]any{
		"port": s.cfg.Port, "https_enabled": s.cfg.HTTPSEnabled, "https_domain": s.cfg.HTTPSDomain,
		"ip_whitelist": s.cfg.IPWhitelist, "relay_addr": relayAddr,
		"manager_only":    s.cfg.ManagerOnly,
		"panel_name":      s.panelName(),
		"login_notice":    s.cfg.LoginNotice,
		"login_signature": s.cfg.LoginSignature,
		"telegram":        map[string]any{"enabled": s.cfg.Telegram.Enabled, "chat_id": s.cfg.Telegram.ChatID, "has_token": s.cfg.Telegram.BotToken != ""},
		"monitor":         s.cfg.Monitor,
		"latency":         s.cfg.Latency,
		"backup":          s.cfg.Backup,
		"remote_backup":   s.remoteBackupStatus(),
		"central_token":   map[string]any{"has_token": s.cfg.RemoteTokenHash != "", "created_at": s.cfg.RemoteTokenCreatedAt},
		"subscription":    map[string]any{"public_domain": s.cfg.SubPublicDomain, "worker_origin": s.cfg.WorkerOrigin, "sub_path": s.subPath(), "file_name": s.cfg.SubFileName, "gateway_last_check": s.gatewayLastCheckView()},
		"logo":            map[string]any{"has_logo": s.logoExists()},
		// 登录安全（v1.3.8，可选，默认关）：telegram_configured 指 Telegram 提醒
		// 真能发（开关开着且 Token 与 Chat ID 都填了），没配好时登录告警开关置灰；
		// 密钥与备用码明文绝不经这个接口返回。
		"security": map[string]any{
			"login_alert": s.cfg.LoginAlert, "telegram_configured": s.telegramReady(),
			"totp_enabled": s.cfg.TOTPEnabled, "totp_has_secret": s.cfg.TOTPSecret != "",
			"backup_codes_remaining": len(s.cfg.TOTPBackupCodes),
			// server_time 供二次验证卡片显示：扫码/输验证码前核对手机时间（带时区）。
			"server_time": serverTimeDisplay(),
		},
		"remotes_count": len(s.cfg.Remotes),
		"cloudflare":    map[string]any{"has_token": s.cfg.CloudflareToken != ""},
		// DNS-01 服务商（v1.3.49）：当前选中的服务商、各家凭证是否配齐、
		// 进行中的手动签发订单（有则回填 TXT 名与值）。
		"dns_provider":   s.dnsProviderID(),
		"dns_configured": s.dnsConfiguredMap(),
		"manual_pending": s.manualPendingStatus(),
		// 每用户端口段（v1.3.25）：返回生效值（没设过 = 默认 30000–39999）。
		"user_ports": func() map[string]any {
			start, end := s.userPortRange()
			return map[string]any{"start": start, "end": end}
		}(),
		// 中转倍率（v1.3.43）：返回生效值（没设过 = 1）。
		"relay_multiplier": s.relayMultiplier(),
		"panel_cert":       s.panelCertStatus(),
		// OSS 更新同步（v1.4.73）：桶配置与上次同步状态。
		"update_oss": s.updateOSSStatus(),
		"version":    Version, "latest_version": latest, "update_available": update,
		// 目标 agent 版本（v1.4.53）：设置页“检查更新”卡片里的输入框回填用。
		"target_agent_version": s.cfg.TargetAgentVersion,
		// 内存看门狗（v1.4.75）：设置页“内存看门狗”卡片回填用。
		"watchdog": func() map[string]any {
			en, th, co := s.watchdogSettings()
			return map[string]any{"enabled": en, "threshold_percent": th, "consecutive": co}
		}(),
		// 端口跳跃全局默认（v1.4.76，②）：设置页“端口跳跃”卡片回填用。
		"hop_ports": s.hopPortsSettings(),
		// 最新 agent 版本（v1.4.66）：同一卡片里“最新版本”那行回显用；拉不到
		// 时是 ""，前端显示“拉取失败，点链接查看”，发布页链接常驻在 HTML 里。
		"latest_agent_version": s.latestAgentVersion(),
	}))
}

// panelCertStatus 面板自身证书状态（HTTPS 卡片用）：证书在不在、是不是自签、
// 剩余天数、到期日、上次签发/续签失败的原因（成功后清掉，常驻显示）。
func (s *Server) panelCertStatus() map[string]any {
	info := s.panelCertInfo()
	expires := ""
	if info.Exists {
		expires = info.Expires.Format("2006-01-02")
	}
	return map[string]any{
		"exists": info.Exists, "days_left": info.DaysLeft,
		"self_signed": info.SelfSigned, "expires": expires,
		"last_error": s.cfg.PanelCertLastErr,
	}
}

// ---------- 每用户端口段（v1.3.25） ----------

// handleUserPortsSet 改每用户端口段：按人转发从这个段里分配监听端口
// （默认 30000–39999）。只校验范围合法（1–65535、起 <= 止）；已分配
// 的转发不受影响（端口照常工作，新分配才用新段）；段里撞上落地监听
// 端口或面板端口时分配会自动避让，不用在这里拦。
func (s *Server) handleUserPortsSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Start int `json:"start"`
		End   int `json:"end"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	if req.Start < 1 || req.End > 65535 || req.Start > req.End {
		writeJSON(w, 400, errResp("端口段不对：起止都要在 1–65535 内，且起始 <= 结束"))
		return
	}
	oldStart, oldEnd := s.userPortRange()
	s.cfg.UserPortStart, s.cfg.UserPortEnd = req.Start, req.End
	if err := s.saveConfig(); err != nil {
		s.cfg.UserPortStart, s.cfg.UserPortEnd = oldStart, oldEnd
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "改每用户端口段", fmt.Sprintf("%d–%d", req.Start, req.End), "成功", "已分配的转发不受影响，新分配才用新段")
	writeJSON(w, 200, okResp(map[string]any{"start": req.Start, "end": req.End}))
}

// ---------- 中转倍率（v1.3.43） ----------

// handleRelayMultiplierSet 改中转倍率：面板级设置，与单落地倍率相乘——
// 实际流量 × 落地倍率 × 中转倍率计入订阅用量（userinfo 与 80%/100%
// 限流都按折算后的用量算）。0 = 没填（按 1 算）；0.1–100 之外拒绝
// （与落地倍率的取值范围一致，见 parseTrafficMultiplier）；改完才按
// 新倍率算，之前已记的用量不追溯。管理面板模式下本机没有中转，设置页
// 这张卡隐藏，倍率由各中转面板自己设；集中管理聚合只加总各面板已折算
// 的数，不再乘。
func (s *Server) handleRelayMultiplierSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Multiplier float64 `json:"multiplier"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	if req.Multiplier != 0 && (req.Multiplier < 0.1 || req.Multiplier > maxTrafficMultiplier) {
		writeJSON(w, 400, errResp("中转倍率填 0.1–100，默认 1"))
		return
	}
	old := s.cfg.RelayMultiplier
	s.cfg.RelayMultiplier = req.Multiplier
	if err := s.saveConfig(); err != nil {
		s.cfg.RelayMultiplier = old
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "改中转倍率", fmt.Sprintf("×%s→×%s", formatMultiplier(old), formatMultiplier(req.Multiplier)), "成功", "改完才按新倍率算，之前已记的用量不追溯")
	writeJSON(w, 200, okResp(map[string]any{"relay_multiplier": s.relayMultiplier()}))
}

// ---------- 面板名称（v1.3.4） ----------

// handlePanelNameSet 改面板名称：存 config.json 的 panel_name。
// 改名后登录页标题/品牌、侧边栏品牌、manifest 都跟着变（下次打开页面即
// 生效，本次保存后前端刷新页面）；订阅导入客户端后配置名也用这个名字
// （订阅响应带 Content-Disposition 文件名）。名字为空、超 24 字或含
// 文件名/响应头非法字符时返回 400。
func (s *Server) handlePanelNameSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	name := strings.TrimSpace(req.Name)
	if !validPanelName(name) {
		writeJSON(w, 400, errResp("面板名称不对：1–24 个字，不能含 / \\ : * ? \" < > |，不能以 . 开头"))
		return
	}
	old := s.cfg.PanelName
	s.cfg.PanelName = name
	if err := s.saveConfig(); err != nil {
		s.cfg.PanelName = old
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "改面板名称", "改成 "+name, "成功", "")
	writeJSON(w, 200, okResp(map[string]any{"panel_name": s.panelName()}))
}

// ---------- 登录页公告（v1.3.21） ----------

// handlePublicInfo 公开读登录页公开信息：登录页未登录也要读，不走登录会话
// 与 IP 白名单（见 ipWhitelistMiddleware 的例外）。公告空 = 没设置，登录
// 页不显示；签名空 = 回落默认“{面板名} · 请登录”。
func (s *Server) handlePublicInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, okResp(map[string]any{"login_notice": s.cfg.LoginNotice, "login_signature": s.cfg.LoginSignature, "announcements": s.sortedAnnouncements()}))
}

// validLoginNotice 校验公告文案：限 500 字；只允许多行纯文本，控制字符里
// 只认换行与制表（\n \r \t），其余一律拒绝——登录页只按纯文本输出，不解析
// HTML，双重保险。
func validLoginNotice(notice string) bool {
	if utf8.RuneCountInString(notice) > 500 {
		return false
	}
	for _, r := range notice {
		if (r < 0x20 && r != '\n' && r != '\r' && r != '\t') || r == 0x7f {
			return false
		}
	}
	return true
}

// handleLoginNoticeSet 改登录页公告：存 config.json 的 login_notice。
// 留空 = 清掉，登录页不再显示。超 500 字或含非法控制字符时返回 400。
func (s *Server) handleLoginNoticeSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Notice string `json:"notice"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	notice := strings.TrimSpace(req.Notice)
	if !validLoginNotice(notice) {
		writeJSON(w, 400, errResp("公告不对：最多 500 字，不能含控制字符"))
		return
	}
	old := s.cfg.LoginNotice
	s.cfg.LoginNotice = notice
	if err := s.saveConfig(); err != nil {
		s.cfg.LoginNotice = old
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "改登录页公告", map[bool]string{true: "已清空", false: "已保存"}[notice == ""], "成功", "")
	writeJSON(w, 200, okResp(map[string]any{"login_notice": s.cfg.LoginNotice}))
}

// validLoginSignature 校验登录页签名：单行文本，限 60 字；任何控制字符
// （含换行、制表）都不认——登录页只按纯文本输出，不解析 HTML，双重保险。
func validLoginSignature(sig string) bool {
	if utf8.RuneCountInString(sig) > 60 {
		return false
	}
	for _, r := range sig {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// handleLoginSignatureSet 改登录页签名：存 config.json 的 login_signature。
// 留空 = 清掉，登录页副标题回落默认“{面板名} · 请登录”。超 60 字或含控制
// 字符时返回 400。
func (s *Server) handleLoginSignatureSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Signature string `json:"signature"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	sig := strings.TrimSpace(req.Signature)
	if !validLoginSignature(sig) {
		writeJSON(w, 400, errResp("签名不对：最多 60 字，不能换行、不能含控制字符"))
		return
	}
	old := s.cfg.LoginSignature
	s.cfg.LoginSignature = sig
	if err := s.saveConfig(); err != nil {
		s.cfg.LoginSignature = old
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "改登录页签名", map[bool]string{true: "已清空", false: "已保存"}[sig == ""], "成功", "")
	writeJSON(w, 200, okResp(map[string]any{"login_signature": s.cfg.LoginSignature}))
}

// ---------- 管理面板模式切换（v1.2.8） ----------

// handleManagerOnly 在完整面板与管理面板模式之间切换：只改 config.json 的
// manager_only 开关，本地落地/服务数据全部保留，切回来即恢复；
// 切到管理面板后前端隐藏本地区，只显示集中管理、订阅、节点与设置。
func (s *Server) handleManagerOnly(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ManagerOnly bool `json:"manager_only"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	old := s.cfg.ManagerOnly
	s.cfg.ManagerOnly = req.ManagerOnly
	if err := s.saveConfig(); err != nil {
		s.cfg.ManagerOnly = old
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	// 切换立即生效：马上刷新健康基线（不发提醒），不用等下一个 5 分钟 tick；
	// 切到管理面板后健康检查不再提醒，切回完整面板时也不拿旧基线误报。
	s.refreshHealthBaseline()
	mode := "完整面板"
	if req.ManagerOnly {
		mode = "管理面板"
	}
	s.audit(s.currentUser(r), "切换面板模式", "切到"+mode, "成功", "本地数据保留，切回来即恢复")
	writeJSON(w, 200, okResp(map[string]any{"manager_only": s.cfg.ManagerOnly}))
}

// ---------- 任意门地址 ----------

// handleRelayAddr 设置/清除任意门地址（relay.conf 的 RELAY_ADDR）。
// 空字符串 = 清除已保存值（删掉 RELAY_ADDR 键）；非空须是合法 IP 或域名。
// 保存成功后把 nodes.txt 里所有 label 为“任意门”的链接地址换成新值（端口不动；
// nodes.txt 不存在就跳过）。RELAY_ADDR 只用于生成链接，不用重启 realm。
func (s *Server) handleRelayAddr(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RelayAddr string `json:"relay_addr"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	addr := strings.TrimSpace(req.RelayAddr)
	if addr != "" && !validIPOrDomain(addr) {
		writeJSON(w, 400, errResp("中转地址不对：填 IP 或域名"))
		return
	}
	if !s.tryOpLock(w) {
		return
	}
	defer s.opMu.Unlock()
	user := s.currentUser(r)
	rc, _, err := s.readRelayConf()
	if err != nil {
		writeJSON(w, 500, errResp("relay.conf 不存在或读不到：中转还没装好"))
		return
	}
	if _, err := s.backupNow("改任意门地址前自动备份", "realm"); err != nil {
		writeJSON(w, 500, errResp("备份失败，操作已取消："+err.Error()))
		return
	}
	lines := rc.Lines
	if addr == "" {
		lines = removeRelayConfValue(lines, "RELAY_ADDR")
	} else {
		lines = setRelayConfValue(lines, "RELAY_ADDR", addr)
	}
	if err := s.writeRelayConfAtomic([]byte(strings.Join(lines, "\n") + "\n")); err != nil {
		writeJSON(w, 500, errResp("写 relay.conf 失败："+err.Error()))
		return
	}
	// 同步改 nodes.txt 里所有“任意门”链接的地址（端口不动；没有 nodes.txt 就跳过；
	// 清除地址时没东西可换，也跳过——下次加任意门落地时再自动探测）。
	if addr != "" {
		if p := s.nodesFilePath(); p != "" {
			if b, err := os.ReadFile(p); err == nil {
				if nb, changed := rewriteDoorLinks(b, addr); changed {
					_ = writeFileAtomic(p, nb, 0o644)
				}
			}
		}
	}
	s.audit(user, "设置任意门地址", addr, "成功", "")
	writeJSON(w, 200, okResp(map[string]any{"relay_addr": addr}))
}

// rewriteDoorLinks 把文本里所有“任意门：<链接>”行的地址换成新地址（端口不动），
// 返回新内容与是否改过。
func rewriteDoorLinks(data []byte, newAddr string) ([]byte, bool) {
	changed := false
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "任意门：") {
			continue
		}
		link := strings.TrimSpace(strings.TrimPrefix(t, "任意门："))
		if nl := setLinkHost(link, newAddr); nl != link {
			lines[i] = "任意门：" + nl
			changed = true
		}
	}
	if !changed {
		return data, false
	}
	return []byte(strings.Join(lines, "\n")), true
}

func (s *Server) latestVersion() (string, bool) {
	// 缓存 1 小时，避免每次打开设置都拉网
	if v, ok := latestVersionCache.get(); ok {
		return v, isNewerVersion(v, Version)
	}
	v, err := fetchLatestVersion()
	if err != nil {
		// 拉取失败：不缓存，界面显示“—”，不冒充已是最新
		return "", false
	}
	latestVersionCache.set(v)
	return v, isNewerVersion(v, Version)
}

// agentLatestReleaseURL agent 最新 Release 的 GitHub API 地址（包级变量，
// 测试可替身）。agent 的发版仓库是 nbbk/zhexuexi-node-backend（注意：不是
// zhexuexi-agent，那个仓库不存在——2026-12-01 查 GitHub API 实测 404；
// handleTargetAgentVersionSet 验 SHA 用的 agentReleaseBaseURL 也指这里）。
// 发布页链接见 web/index.html 里“目标 agent 版本”卡片的静态链接，须与
// 这里的仓库保持一致。
var agentLatestReleaseURL = "https://api.github.com/repos/nbbk/zhexuexi-node-backend/releases/latest"

// fetchLatestAgentVersion 取 agent 最新 Release 的 tag（去 v 前缀，如
// v0.1.14 → 0.1.14）。超时 10 秒（与 fetchMainCommitSHA 同款 ctxTimeout）。
// tag 不是数字点分形、无 Release（404）、超时都算拉取失败。
func fetchLatestAgentVersion() (string, error) {
	ctx, cancel := ctxTimeout(10 * time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", agentLatestReleaseURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("agent 最新 Release 请求失败（HTTP %d）", resp.StatusCode)
	}
	var rel struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&rel); err != nil {
		return "", fmt.Errorf("agent 最新 Release 解析失败：%w", err)
	}
	v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v"))
	if v == "" {
		return "", fmt.Errorf("agent 最新 Release 的 tag 为空")
	}
	// 只接受纯数字三段式（与设置目标版本时同一口径，避免 agent 侧版本比较歧义）。
	if _, ok := parseVersionNums(v); !ok || len(strings.Split(v, ".")) != 3 {
		return "", fmt.Errorf("agent 最新 Release 的 tag 格式不对：%q", rel.TagName)
	}
	return v, nil
}

// latestAgentVersion 设置页“目标 agent 版本”卡片的“最新版本”回显用：
// 缓存 1 小时（与 latestVersion 同款），拉取失败返回 ""、不缓存——前端
// 显示“拉取失败，点链接查看”，不冒充、不弹窗、不阻塞设置页其他内容。
// 拉取时机就是 settings GET 本身（打开设置页时拉一次），不新增调用链。
func (s *Server) latestAgentVersion() string {
	if v, ok := latestAgentVersionCache.get(); ok {
		return v
	}
	v, err := fetchLatestAgentVersion()
	if err != nil {
		return ""
	}
	latestAgentVersionCache.set(v)
	return v
}

// latestVersionFresh 手动“检查更新”用：绕过 1 小时缓存，强制重新拉取。
// 只在取到的值比缓存新（或缓存为空）时才写缓存：取数源一旦返回旧值
// （v1.4.52 前的 CDN 旧条目），不能把它重新盖戳再锁 1 小时（“投毒”）。
func (s *Server) latestVersionFresh() (string, bool, error) {
	v, err := fetchLatestVersion()
	if err != nil {
		return "", false, err
	}
	if cached, ok := latestVersionCache.get(); !ok || isNewerVersion(v, cached) {
		latestVersionCache.set(v)
	}
	return v, isNewerVersion(v, Version), nil
}

// latestVersionURL 远端 VERSION 地址（包级变量，方便测试指向本地 mock 服务）。
// 注意：这里的 /main/ 会在取数时换成取到的 commit SHA，见 fetchLatestVersion。
var latestVersionURL = "https://raw.githubusercontent.com/nbbk/zhexuexi-panel/main/panel/VERSION"

// latestVersionRefURL main 分支的 ref API（包级变量，测试可替身）：取数先
// 问它拿 main 的 commit SHA，再用 SHA 钉死的 raw 地址拉 VERSION。commit
// 钉死的 URL 内容不可变，CDN 缓存再久也是对的。
var latestVersionRefURL = "https://api.github.com/repos/nbbk/zhexuexi-panel/git/ref/heads/main"

// fetchMainCommitSHA 取 main 分支当前 commit SHA（GitHub API，权威源，
// 不走文件 CDN）。返回 40 位十六进制 SHA。
func fetchMainCommitSHA() (string, error) {
	ctx, cancel := ctxTimeout(10 * time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", latestVersionRefURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("远端分支请求失败（HTTP %d）", resp.StatusCode)
	}
	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&ref); err != nil {
		return "", fmt.Errorf("远端分支解析失败：%w", err)
	}
	sha := strings.TrimSpace(ref.Object.SHA)
	if len(sha) != 40 {
		return "", fmt.Errorf("远端分支 SHA 非法：%q", sha)
	}
	for _, c := range sha {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return "", fmt.Errorf("远端分支 SHA 非法：%q", sha)
		}
	}
	return sha, nil
}

// fetchVersionFile 单步拉一个 VERSION 文件地址，返回去空格后的版本号。
// 版本号须是数字点分形（可带 v 前缀），否则当拉取失败处理（不把错误页
// 当成版本号）。
func fetchVersionFile(u string) (string, error) {
	ctx, cancel := ctxTimeout(10 * time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("远端版本号请求失败（HTTP %d）", resp.StatusCode)
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
	v := strings.TrimSpace(string(b))
	if v == "" {
		return "", fmt.Errorf("远端版本号为空")
	}
	if _, ok := parseVersionNums(v); !ok {
		return "", fmt.Errorf("远端版本号格式不对：%q", v)
	}
	return v, nil
}

// latestInstallScriptURL 远端 panel-install.sh 地址（包级变量，方便测试指向本地 mock 服务）。
var latestInstallScriptURL = "https://raw.githubusercontent.com/nbbk/zhexuexi-panel/main/panel-install.sh"

// fetchLatestInstallScript 拉远端最新 panel-install.sh 存到 dst（原子写，0755）。
// 脚本超过 512KB 或状态码非 200 都算失败（不覆盖本地那份，调用方回落本地）。
func fetchLatestInstallScript(dst string) error {
	ctx, cancel := ctxTimeout(30 * time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", latestInstallScriptURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("远端安装脚本请求失败（HTTP %d）", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10+1))
	if err != nil {
		return err
	}
	if len(b) == 0 || len(b) > 512<<10 {
		return fmt.Errorf("远端安装脚本大小不对（%d 字节）", len(b))
	}
	if !strings.HasPrefix(string(b), "#!") {
		return fmt.Errorf("远端安装脚本不是脚本文件")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(dst, b, 0o755)
}

func fetchLatestVersion() (string, error) {
	// ZHEXUEXI_PANEL_VERSION_URL：测试/调试用，覆盖远端 VERSION 地址（单步直取，跳过 ref）。
	// 旧名 RELAY_PANEL_VERSION_URL 仍认（有人还设着旧的），新名优先。
	if override := os.Getenv("ZHEXUEXI_PANEL_VERSION_URL"); override != "" {
		return fetchVersionFile(override)
	}
	if override := os.Getenv("RELAY_PANEL_VERSION_URL"); override != "" {
		return fetchVersionFile(override)
	}
	// v1.4.53：不再拿分支 URL + ?t= 秒级时间戳问最新版——已实测证实
	// raw.githubusercontent.com 的 Fastly 边缘缓存忽略查询串，不同 t 值
	// 命中同一份缓存条目（max-age=300）：推版后 300 秒内第一次检查拿到旧版，
	// 第二次只有跨过过期点才拿到新版。改走两步：先取 main 的 commit SHA，
	// 再用 SHA 钉死的地址拉 VERSION（内容不可变，缓存无害）。
	sha, err := fetchMainCommitSHA()
	if err != nil {
		return "", err
	}
	u := latestVersionURL
	if i := strings.Index(u, "/main/"); i >= 0 {
		// "/main/" 换成 "/<sha>/"：u[i+len("/main"):] 以 "/panel/..." 开头，斜杠不能丢。
		u = u[:i] + "/" + sha + u[i+len("/main"):]
	} else {
		return "", fmt.Errorf("远端 VERSION 地址里没有 /main/，拼不出 SHA 地址：%q", latestVersionURL)
	}
	return fetchVersionFile(u)
}

// isNewerVersion 只有远端版本号大于本地才算有更新；解析失败时回退到字符串不等。
func isNewerVersion(latest, current string) bool {
	ln, lok := parseVersionNums(latest)
	cn, cok := parseVersionNums(current)
	if !lok || !cok {
		return latest != "" && latest != current
	}
	n := len(ln)
	if len(cn) > n {
		n = len(cn)
	}
	for i := 0; i < n; i++ {
		var a, b int
		if i < len(ln) {
			a = ln[i]
		}
		if i < len(cn) {
			b = cn[i]
		}
		if a != b {
			return a > b
		}
	}
	return false
}

func parseVersionNums(v string) ([]int, bool) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	if v == "" {
		return nil, false
	}
	parts := strings.Split(v, ".")
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		if i := strings.IndexAny(p, "-+"); i >= 0 {
			p = p[:i]
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, false
		}
		nums = append(nums, n)
	}
	return nums, true
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	if len(req.NewPassword) < 8 {
		writeJSON(w, 400, errResp("新密码至少 8 位"))
		return
	}
	if !verifyPassword(req.OldPassword, s.cfg.PasswordHash) {
		// 业务失败用 400：旧密码不对不是会话过期，前端不应踢回登录页。
		writeJSON(w, 400, errResp("旧密码不对"))
		return
	}
	h, err := hashPassword(req.NewPassword)
	if err != nil {
		writeJSON(w, 500, errResp("生成密码哈希失败"))
		return
	}
	s.cfg.PasswordHash = h
	if err := s.saveConfig(); err != nil {
		writeJSON(w, 500, errResp("保存配置失败："+err.Error()))
		return
	}
	// 同步更新 PANEL_HOME/credentials（只更新“密码”行，地址/端口行不动；600 权限，绝不经 API 返回）
	s.syncCredentials(req.NewPassword, 0)
	s.audit(s.currentUser(r), "改密码", "", "成功", "")
	writeJSON(w, 200, okResp(nil))
}

func (s *Server) handleChangePort(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Port int `json:"port"`
	}
	if err := decodeJSON(r, &req); err != nil || !validPort(req.Port) {
		writeJSON(w, 400, errResp("端口须在 1-65535 之间"))
		return
	}
	oldPort := s.cfg.Port
	s.cfg.Port = req.Port
	if err := s.saveConfig(); err != nil {
		s.cfg.Port = oldPort
		writeJSON(w, 500, errResp("保存配置失败"))
		return
	}
	// credentials 里端口行跟着改（地址行端口一并改）
	s.syncCredentials("", req.Port)
	s.audit(s.currentUser(r), "改面板端口", fmt.Sprintf("%d -> %d", oldPort, req.Port), "成功", "面板正在重启，请用新端口访问")
	writeJSON(w, 200, okResp(map[string]any{"msg": fmt.Sprintf("面板正在重启，请用新端口 %d 访问", req.Port)}))
	// 异步重启自身（先回包再重启）
	go func() {
		time.Sleep(300 * time.Millisecond)
		restartSelf(s.env)
	}()
}

func (s *Server) handleIPWhitelist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Whitelist []string `json:"whitelist"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	for _, ip := range req.Whitelist {
		if ip != "" && !isIP(ip) {
			writeJSON(w, 400, errResp("白名单里有非法 IP："+ip))
			return
		}
	}
	if req.Whitelist == nil {
		req.Whitelist = []string{}
	}
	s.cfg.IPWhitelist = req.Whitelist
	if err := s.saveConfig(); err != nil {
		writeJSON(w, 500, errResp("保存失败"))
		return
	}
	s.audit(s.currentUser(r), "改 IP 白名单", "", "成功", "")
	writeJSON(w, 200, okResp(nil))
}

func (s *Server) handleHTTPS(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enable bool   `json:"enable"`
		Domain string `json:"domain"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	if req.Domain != "" && !validDomain(req.Domain) {
		writeJSON(w, 400, errResp("域名格式不对"))
		return
	}
	if req.Enable {
		if req.Domain != "" {
			// 手动模式不能走自动签发：handleHTTPS 不碰它，前端点开启时走
			// 手动第一步接口；这里是第二道防线（直接调接口也拦住）。
			if s.dnsProviderID() == "manual" {
				writeJSON(w, 400, errResp("当前 DNS 服务商是手动模式：请点“开始手动签发”，按两步走（先下单拿 TXT 值，去 DNS 后台加上，再点继续验证）"))
				return
			}
			// 有域名：尝试 ACME DNS-01；失败保留自签并返回错误说明，
			// 失败原因写进 config 常驻显示在 HTTPS 卡片上（不只是 toast 一闪而过）。
			s.certMu.Lock()
			certErr := s.obtainACMECert(req.Domain)
			s.certMu.Unlock()
			if certErr != nil {
				_ = ensureSelfSigned(s.env.PanelHome, req.Domain)
				s.cfg.HTTPSEnabled = true
				s.cfg.HTTPSDomain = req.Domain
				s.cfg.PanelCertLastErr = certErr.Error()
				_ = s.saveConfig()
				writeJSON(w, 200, map[string]any{"ok": true, "warning": "真证书申请失败（" + certErr.Error() + "），已先用自签证书开启 HTTPS，稍后可在设置里重试"})
				go func() { time.Sleep(300 * time.Millisecond); restartPanelFunc(s.env) }()
				return
			}
		} else {
			if err := ensureSelfSigned(s.env.PanelHome, ""); err != nil {
				writeJSON(w, 500, errResp("自签证书生成失败："+err.Error()))
				return
			}
		}
		// 开启成功（无论真证书还是自签）：之前签发/续签失败的原因都过时了，清掉。
		s.cfg.PanelCertLastErr = ""
		s.cfg.PanelCertRenewWarned = false
		s.cfg.HTTPSEnabled = true
		s.cfg.HTTPSDomain = req.Domain
	} else {
		s.cfg.HTTPSEnabled = false
		s.cfg.PanelCertLastErr = ""
		s.cfg.PanelCertRenewWarned = false
	}
	if err := s.saveConfig(); err != nil {
		writeJSON(w, 500, errResp("保存失败"))
		return
	}
	s.audit(s.currentUser(r), "HTTPS 开关", fmt.Sprintf("enable=%v domain=%s", req.Enable, req.Domain), "成功", "")
	writeJSON(w, 200, okResp(map[string]any{"msg": "面板正在重启以切换 HTTPS"}))
	go func() { time.Sleep(300 * time.Millisecond); restartPanelFunc(s.env) }()
}

func (s *Server) handleTelegram(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled  bool   `json:"enabled"`
		BotToken string `json:"bot_token"`
		ChatID   string `json:"chat_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	// 空 token 表示保持原值（前端只传 has_token 时不覆盖）
	if req.BotToken == "" {
		req.BotToken = s.cfg.Telegram.BotToken
	}
	s.cfg.Telegram = TelegramCfg{Enabled: req.Enabled, BotToken: req.BotToken, ChatID: req.ChatID}
	if err := s.saveConfig(); err != nil {
		writeJSON(w, 500, errResp("保存失败"))
		return
	}
	s.audit(s.currentUser(r), "设置 Telegram", "", "成功", "")
	writeJSON(w, 200, okResp(nil))
}

func (s *Server) handleTelegramTest(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Telegram.BotToken == "" || s.cfg.Telegram.ChatID == "" {
		writeJSON(w, 400, errResp("先填 Bot Token 和 Chat ID 再测试"))
		return
	}
	s.sendTelegram("zhexuexi-panel 测试消息：Telegram 提醒已接通。")
	writeJSON(w, 200, okResp(map[string]any{"msg": "测试消息已发送，请到 Telegram 查看"}))
}

// handleCloudflare 保存 Cloudflare API Token（绑域名开 HTTPS 签证书用）。
// 令牌只保存、不回显、不随导出走；新版令牌以 cfut_ 开头，旧版是 40 位十六进制，
// 两者都接受，格式不对只提醒、不拦（以免将来格式再变把有效令牌挡在外面）。
func (s *Server) handleCloudflare(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	token := strings.TrimSpace(req.Token)
	if token == "" {
		writeJSON(w, 400, errResp("令牌不能为空"))
		return
	}
	s.cfg.CloudflareToken = token
	if err := s.saveConfig(); err != nil {
		writeJSON(w, 500, errResp("保存失败"))
		return
	}
	s.audit(s.currentUser(r), "设置 Cloudflare Token", "", "成功", "")
	// 换了令牌，之前签发/续签失败的原因就过时了，清掉（下次签发失败会重新记）。
	if s.cfg.PanelCertLastErr != "" {
		s.cfg.PanelCertLastErr = ""
		_ = s.saveConfig()
	}
	if !strings.HasPrefix(token, "cfut_") && len(token) != 40 {
		writeJSON(w, 200, map[string]any{"ok": true, "warning": "新版令牌以 cfut_ 开头，旧版是 40 位；当前令牌是 " + strconv.Itoa(len(token)) + " 位，请核对是否复制完整"})
		return
	}
	writeJSON(w, 200, okResp(nil))
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	// 手动检查必须绕过缓存、强制重拉；拉取失败要明确报错，不能返回“已是最新”
	latest, update, err := s.latestVersionFresh()
	if err != nil {
		writeJSON(w, 502, errResp("检查更新失败："+err.Error()))
		return
	}
	writeJSON(w, 200, okResp(map[string]any{"version": Version, "latest_version": latest, "update_available": update}))
}

// ---------- agent 一键升级：目标版本（v1.4.53） ----------

// agentReleaseBaseURL agent Release 下载地址前缀（包级变量，测试可替身）：
// 正式地址是 https://github.com/nbbk/zhexuexi-node-backend/releases/download，
// 后面接 /v<版本>/node-backend-<arch>[.sha256]。
var agentReleaseBaseURL = "https://github.com/nbbk/zhexuexi-node-backend/releases/download"

// fetchReleaseSHA256 拉一个 Release 的 .sha256 文件，返回第一列的 64 位
// 十六进制哈希（文件格式是 sha256sum 的 "<hash>  <filename>"）。
func fetchReleaseSHA256(u string) (string, error) {
	ctx, cancel := ctxTimeout(30 * time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return "", fmt.Errorf("文件为空")
	}
	sha := strings.ToLower(fields[0])
	if len(sha) != 64 {
		return "", fmt.Errorf("哈希不是 64 位：%q", fields[0])
	}
	for _, c := range sha {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return "", fmt.Errorf("哈希含非法字符：%q", fields[0])
		}
	}
	return sha, nil
}

// handleTargetAgentVersionSet POST /api/v1/settings/target-agent-version：
// 设置全局目标 agent 版本（空 = 清除、不升级）。设置时当场去 GitHub 拉
// amd64/arm64 两个 .sha256 校验后才落盘；拉不到或格式不对时 400、不存，
// 失败前移到管理员点保存时，而不是 60 秒后每台节点各自失败。
func (s *Server) handleTargetAgentVersionSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	v := strings.TrimSpace(req.Version)
	v = strings.TrimPrefix(v, "v")
	oldVersion, oldAssets := s.cfg.TargetAgentVersion, s.cfg.TargetAgentAssets
	if v == "" {
		// 清除目标：各节点下次拉取时文档里不再有 agent_upgrade，pending
		// 的升级随之作废（agent 侧目标为空即清 pending、不动作）。
		s.cfg.TargetAgentVersion = ""
		s.cfg.TargetAgentAssets = nil
		if err := s.saveConfig(); err != nil {
			s.cfg.TargetAgentVersion, s.cfg.TargetAgentAssets = oldVersion, oldAssets
			writeJSON(w, 500, errResp("保存失败："+err.Error()))
			return
		}
		s.audit(s.currentUser(r), "清除目标 agent 版本", oldVersion, "成功", "各节点不再自动升级")
		writeJSON(w, 200, okResp(map[string]any{"target_agent_version": "", "msg": "已清除目标 agent 版本，各节点不再自动升级"}))
		return
	}
	// 只接受纯数字三段式（可带 v 前缀）；rc/beta 等后缀一律拒绝，避免
	// agent 侧版本比较歧义。
	if _, ok := parseVersionNums(v); !ok || len(strings.Split(v, ".")) != 3 {
		writeJSON(w, 400, errResp("目标版本不对：填如 0.1.14（三段数字，可带 v 前缀）"))
		return
	}
	assets := make(map[string]TargetAgentAsset, 2)
	for _, arch := range []string{"amd64", "arm64"} {
		shaURL := agentReleaseBaseURL + "/v" + v + "/node-backend-" + arch + ".sha256"
		sha, err := fetchReleaseSHA256(shaURL)
		if err != nil {
			writeJSON(w, 400, errResp("拉不到 "+arch+" 的 SHA（"+shaURL+"）："+err.Error()+"；先确认该版本已发版且资产齐全"))
			return
		}
		assets[arch] = TargetAgentAsset{
			URL:    agentReleaseBaseURL + "/v" + v + "/node-backend-" + arch,
			SHA256: sha,
		}
	}
	s.cfg.TargetAgentVersion = v
	s.cfg.TargetAgentAssets = assets
	if err := s.saveConfig(); err != nil {
		s.cfg.TargetAgentVersion, s.cfg.TargetAgentAssets = oldVersion, oldAssets
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "设置目标 agent 版本", v, "成功", "各节点 60 秒内拉到后自动升级（只升不降，失败自动回滚旧版）")
	writeJSON(w, 200, okResp(map[string]any{"target_agent_version": v, "msg": "目标 agent 版本已设为 " + v + "，各节点 60 秒内拉到后自动升级"}))
}

// ---------- 端口跳跃（v1.4.76，②） ----------

// handleHopPortsSet 改端口跳跃全局默认段：HY2/TUIC 客户端连不上 443
// 时随机挑段内一个 UDP 端口重连。格式走 parseHopPorts（"lo-hi"、
// 1–65535、起 < 止、跨度 ≤10000）。保存后记审计；改完随配置文档下发
// （全局默认）与订阅渲染（入站没单独填时用它）生效，各节点下次拉
// 配置（60 秒内）即生效，不用重启 agent；入站已单独填段的不受影响。
func (s *Server) handleHopPortsSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		HopPorts string `json:"hop_ports"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	hp := strings.TrimSpace(req.HopPorts)
	if _, _, msg := parseHopPorts(hp); msg != "" {
		writeJSON(w, 400, errResp(msg))
		return
	}
	old := s.cfg.HopPorts
	s.cfg.HopPorts = hp
	if err := s.saveConfig(); err != nil {
		s.cfg.HopPorts = old
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "改端口跳跃全局默认", hp, "成功", "下次拉配置生效，入站已单独填段的不受影响")
	writeJSON(w, 200, okResp(map[string]any{"hop_ports": hp, "msg": "端口跳跃默认段已保存，下次拉配置生效"}))
}

// ---------- 内存看门狗（v1.4.75） ----------

// handleWatchdogSet 改内存看门狗设置：总开关＋触发百分比＋连续超标
// 次数。阈值只接受 10–90、次数只接受 1–10（与前端输入框的 min/max
// 一致，agent 侧收到越界值也会钳到同一范围）；开关关了也照常存三个
// 值（值保留，重开后继续用）。保存后记审计；改完随配置文档下发，
// 各节点下次拉配置（60 秒内）即生效，不用重启 agent。
func (s *Server) handleWatchdogSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled          bool `json:"enabled"`
		ThresholdPercent int  `json:"threshold_percent"`
		Consecutive      int  `json:"consecutive"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	if req.ThresholdPercent < 10 || req.ThresholdPercent > 90 {
		writeJSON(w, 400, errResp("触发百分比填 10–90，默认 35"))
		return
	}
	if req.Consecutive < 1 || req.Consecutive > 10 {
		writeJSON(w, 400, errResp("连续超标次数填 1–10，默认 3"))
		return
	}
	old := s.cfg.Watchdog
	s.cfg.Watchdog = WatchdogCfg{Enabled: req.Enabled, ThresholdPercent: req.ThresholdPercent, Consecutive: req.Consecutive}
	if err := s.saveConfig(); err != nil {
		s.cfg.Watchdog = old
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	state := "开"
	if !req.Enabled {
		state = "关（整个停工）"
	}
	s.audit(s.currentUser(r), "改内存看门狗", fmt.Sprintf("开关%s，阈值 %d%%，连续 %d 次", state, req.ThresholdPercent, req.Consecutive), "成功", "下次拉配置生效，不用重启 agent")
	writeJSON(w, 200, okResp(map[string]any{"enabled": req.Enabled, "threshold_percent": req.ThresholdPercent, "consecutive": req.Consecutive, "msg": "看门狗设置已保存，下次拉配置生效"}))
}

func (s *Server) handleUpdateApply(w http.ResponseWriter, r *http.Request) {
	// 后台重跑 panel-install.sh（只重启面板，不动 realm）
	go func() {
		script := filepath.Join(s.env.KitDir, "panel-install.sh")
		// 1.4.92：优先拉远端最新脚本存到本地再跑——本地那份安装时落下后
		// 再也没同步过，跑它等于跑旧版安装逻辑（改名这类安装期迁移就
		// 落不到升级里）；拉不到（断网）才回落本地那份。
		if err := fetchLatestInstallScript(script); err != nil {
			log.Printf("拉取最新 panel-install.sh 失败，用本地的：%v", err)
		}
		if _, err := os.Stat(script); err != nil {
			// 远程拉取安装脚本跑一次
			_, _ = runCmdOut(nil, updateTimeout1344, "bash", "-c", "curl -fsSL https://raw.githubusercontent.com/nbbk/zhexuexi-panel/main/panel-install.sh | bash")
			return
		}
		// v1.3.44：走 runUpdate1344（有 systemd 时 systemd-run --scope
		// 脱钩，超时 900 秒）；更新完跑一遍 check 存下来。
		// 1.4.93：更新脚本自己会重试＋健康检查＋回滚；这里只记结果——
		// 脚本成功重启面板时旧进程已死，这几行跑不到；能跑到这里说明
		// 脚本在重启前就失败了（或没 systemd），记下来方便排障。
		if res, err := s.runUpdate1344(); err != nil {
			out := res.Stdout + res.Stderr
			if len(out) > 2000 {
				out = out[len(out)-2000:]
			}
			log.Printf("面板更新失败（脚本退出，未重启）：%v，输出尾部：%s", err, out)
		} else {
			log.Printf("面板更新脚本已跑完（exit %d）", res.ExitCode)
		}
		// 更新完跑一遍 check 存下来
		if res, err := s.runScript("check.sh", 60*time.Second, nil, "--json"); err == nil {
			_ = os.WriteFile(filepath.Join(s.env.PanelHome, "last-check.json"), []byte(res.Stdout), 0o600)
		}
	}()
	s.audit(s.currentUser(r), "更新面板", "", "成功", "正在后台更新，面板稍后重启")
	writeJSON(w, 200, okResp(map[string]any{"msg": "正在更新，面板稍后重启"}))
}

// ---------- 端口管理（ufw） ----------

func (s *Server) handleFirewallGet(w http.ResponseWriter, r *http.Request) {
	if !commandExists("ufw") {
		writeJSON(w, 200, okResp(map[string]any{"available": false, "active": false, "rules": []any{}, "note": "本机没有 ufw，端口管理不可用；只管本机防火墙（ufw），云厂商安全组还得去控制台开"}))
		return
	}
	res, err := runCmdOut(nil, 10*time.Second, "ufw", "status")
	if err != nil {
		writeJSON(w, 200, okResp(map[string]any{"available": false, "active": false, "rules": []any{}, "note": "ufw 状态读不到：" + err.Error()}))
		return
	}
	active := strings.Contains(res.Stdout, "Status: active")
	var rules []map[string]any
	for _, line := range strings.Split(res.Stdout, "\n") {
		// "443/tcp  ALLOW  Anywhere" / "8000:8100/tcp ALLOW ..."
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		portPart := f[0]
		proto := "tcp"
		if strings.Contains(portPart, "/") {
			parts := strings.SplitN(portPart, "/", 2)
			portPart, proto = parts[0], parts[1]
		}
		if strings.Contains(portPart, ":") {
			continue // 范围规则在列表里只做展示，跳过单端口解析
		}
		p, err := strconv.Atoi(portPart)
		if err != nil {
			continue
		}
		action := "allow"
		if strings.EqualFold(f[1], "DENY") {
			action = "deny"
		}
		rules = append(rules, map[string]any{"port": p, "proto": proto, "action": action})
	}
	if rules == nil {
		rules = []map[string]any{}
	}
	writeJSON(w, 200, okResp(map[string]any{"available": true, "active": active, "rules": rules, "note": "只管本机防火墙（ufw），云厂商安全组还得去控制台开"}))
}

func (s *Server) handleFirewallPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action  string `json:"action"`
		Port    int    `json:"port"`
		Proto   string `json:"proto"`
		From    int    `json:"from"`
		To      int    `json:"to"`
		Confirm bool   `json:"confirm"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	if req.Proto == "" {
		req.Proto = "tcp"
	}
	if req.Proto != "tcp" && req.Proto != "udp" {
		writeJSON(w, 400, errResp("协议只能是 tcp 或 udp"))
		return
	}
	if !commandExists("ufw") {
		writeJSON(w, 200, errResp("本机没有 ufw，端口管理不可用"))
		return
	}
	if !s.tryOpLock(w) {
		return
	}
	defer s.opMu.Unlock()
	user := s.currentUser(r)
	runUfw := func(args ...string) error {
		_, err := runCmdOut(nil, 30*time.Second, "ufw", args...)
		return err
	}
	switch req.Action {
	case "allow":
		if !validPort(req.Port) {
			writeJSON(w, 400, errResp("端口不对"))
			return
		}
		if err := runUfw("allow", fmt.Sprintf("%d/%s", req.Port, req.Proto)); err != nil {
			writeJSON(w, 200, errResp("ufw 放行失败："+err.Error()))
			return
		}
	case "allow-range":
		if !validPort(req.From) || !validPort(req.To) || req.From > req.To {
			writeJSON(w, 400, errResp("端口范围不对"))
			return
		}
		if err := runUfw("allow", fmt.Sprintf("%d:%d/%s", req.From, req.To, req.Proto)); err != nil {
			writeJSON(w, 200, errResp("ufw 放行失败："+err.Error()))
			return
		}
	case "open-all":
		if !req.Confirm {
			writeJSON(w, 400, errResp("开放全部端口风险很大（所有端口都会暴露，包括 SSH），请二次确认后再提交"))
			return
		}
		if err := runUfw("allow", "1:65535/tcp"); err != nil {
			writeJSON(w, 200, errResp("ufw 放行失败："+err.Error()))
			return
		}
		if err := runUfw("allow", "1:65535/udp"); err != nil {
			writeJSON(w, 200, errResp("ufw 放行失败："+err.Error()))
			return
		}
	case "close":
		if !validPort(req.Port) {
			writeJSON(w, 400, errResp("端口不对"))
			return
		}
		if err := runUfw("delete", "allow", fmt.Sprintf("%d/%s", req.Port, req.Proto)); err != nil {
			writeJSON(w, 200, errResp("ufw 关闭失败："+err.Error()))
			return
		}
	case "restore-default":
		// 只开必要端口：面板端口 + 各落地监听端口 + 22
		_ = runUfw("delete", "allow", "1:65535/tcp")
		_ = runUfw("delete", "allow", "1:65535/udp")
		_ = runUfw("allow", "22/tcp")
		_ = runUfw("allow", fmt.Sprintf("%d/tcp", s.cfg.Port))
		if rc, _, err := s.readRelayConf(); err == nil {
			seen := map[int]bool{}
			for _, l := range rc.Landings {
				for _, p := range l.Ports {
					if !seen[p.Listen] {
						seen[p.Listen] = true
						_ = runUfw("allow", fmt.Sprintf("%d/%s", p.Listen, p.Proto))
					}
				}
			}
		}
	default:
		writeJSON(w, 400, errResp("未知操作："+req.Action))
		return
	}
	s.audit(user, "端口管理", req.Action, "成功", "")
	writeJSON(w, 200, okResp(nil))
}

// ---------- 流量 ----------

func (s *Server) handleTrafficGet(w http.ResponseWriter, r *http.Request) {
	be := detectTrafficBackend()
	available := be.Kind != ""
	idxStr := r.URL.Query().Get("landing_index")
	rng := r.URL.Query().Get("range")
	if rng == "" {
		rng = "day"
	}
	// 汇总全部落地
	rc, _, _ := s.readRelayConf()
	var landing string
	var lt *landingTraffic
	var ext *LandingExt
	if idxStr != "" {
		idx, _ := strconv.Atoi(idxStr)
		if l, _, err := s.landingByIndex(idx); err == nil {
			landing = l.Landing
			lt = s.traffic.get(landing)
			ext = s.state.ext(landing)
		}
	}
	if lt == nil {
		// 全部落地汇总
		lt = &landingTraffic{MonthKey: time.Now().Format("2006-01")}
		ext = &LandingExt{}
		if rc != nil {
			for _, l := range rc.Landings {
				one := s.traffic.get(l.Landing)
				lt.UpTotal += one.UpTotal
				lt.DownTotal += one.DownTotal
				lt.UpMonth += one.UpMonth
				lt.DownMonth += one.DownMonth
				e := s.state.ext(l.Landing)
				ext.TrafficLimitBytes += e.TrafficLimitBytes
			}
		}
	}
	var series []map[string]any
	switch rng {
	case "month":
		for _, d := range lt.Daily {
			series = append(series, map[string]any{"ts": d.Date, "up": d.Up, "down": d.Down})
		}
	case "total":
		series = []map[string]any{{"ts": "total", "up": lt.UpTotal, "down": lt.DownTotal}}
	default: // day：最近 24 小时按小时桶
		for _, h := range lt.Hourly {
			series = append(series, map[string]any{"ts": h.TS, "up": h.Up, "down": h.Down})
		}
	}
	if series == nil {
		series = []map[string]any{}
	}
	used := trafficUsed(lt, ext.TrafficLimitMode)
	pct := 0.0
	if ext.TrafficLimitBytes > 0 {
		pct = float64(used) / float64(ext.TrafficLimitBytes) * 100
	}
	note := ""
	if terr := s.trafficErr(); terr != "" {
		// 最近一次采样/建链失败：用量不会涨，明确告诉用户原因（v1.3.27；
		// 以前 available 只看二进制在不在，有二进制却读不到数时仍显示
		// 可用，用量静默为 0）。
		available = false
		note = terr
	} else if !available {
		note = "本机无 iptables/nftables，流量统计不可用"
	}
	writeJSON(w, 200, okResp(map[string]any{
		"available": available, "series": series, "note": note,
		"summary": map[string]any{
			"today_up": dayUp(lt), "today_down": dayDown(lt),
			"month_up": lt.UpMonth, "month_down": lt.DownMonth,
			"total_up": lt.UpTotal, "total_down": lt.DownTotal,
			"limit_bytes": ext.TrafficLimitBytes, "limit_mode": ext.TrafficLimitMode,
			"used_bytes": used, "pct": pct,
		},
	}))
}

func (s *Server) handleTrafficReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LandingIndex int    `json:"landing_index"`
		Scope        string `json:"scope"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	if req.Scope != "month" && req.Scope != "total" {
		writeJSON(w, 400, errResp("scope 只能是 month 或 total"))
		return
	}
	l, _, err := s.landingByIndex(req.LandingIndex)
	if err != nil {
		writeJSON(w, 404, errResp(err.Error()))
		return
	}
	s.traffic.mu.Lock()
	lt := s.traffic.data[l.Landing]
	if lt != nil {
		if req.Scope == "month" {
			lt.UpMonth, lt.DownMonth = 0, 0
		} else {
			lt.UpTotal, lt.DownTotal = 0, 0
			lt.UpMonth, lt.DownMonth = 0, 0
		}
		s.traffic.saveLocked()
	}
	s.traffic.mu.Unlock()
	s.audit(s.currentUser(r), "重置流量", l.Landing+" / "+req.Scope, "成功", "")
	writeJSON(w, 200, okResp(nil))
}

// ---------- 导出导入 / 审计 ----------
// v1.3.18：旧手动备份（/api/v1/backups，backups/ 文件快照）已删——
// 唯一备份入口是定时备份 JSON（/api/v1/scheduled-backups），恢复走它。
// backupNow 本身保留：仍是改配置前操作自动快照的内部安全网
// （写 backups/ 与 /etc/realm/backup/，各留最近 10 份；面板里不再列出）。

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	// v1.4.70：手动导出与定时备份同一全量口径（含订阅用户／独立合并
	// 订阅／档位／流量库，见 buildScheduledBackupData）——审计缺口 2：
	// 之前只返回 exportData()，换机导入必丢这四项，界面却说“全回来了”。
	// kind 标 manual，与定时备份（scheduled）区分；令牌与迁移信封的
	// 口径与定时备份一致（没设口令时脱敏，恢复后须轮换）。
	data := s.buildScheduledBackupData("手动导出")
	data["kind"] = "manual"
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="zhexuexi-panel-export.json"`)
	_ = json.NewEncoder(w).Encode(data)
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		writeJSON(w, 400, errResp("读取导入文件失败"))
		return
	}
	var imp importPayload
	if err := json.Unmarshal(body, &imp); err != nil {
		writeJSON(w, 400, errResp("导入文件格式不对"))
		return
	}
	if imp.RelayConf == "" || imp.ConfigToml == "" {
		writeJSON(w, 400, errResp("导入文件缺 relay_conf 或 config_toml"))
		return
	}
	if ferr := s.validateImportPayload(imp); ferr != nil {
		writeJSON(w, ferr.status, errResp(ferr.msg))
		return
	}
	if !s.tryOpLock(w) {
		return
	}
	defer s.opMu.Unlock()
	// 落地逻辑见 applyImportPayload（与定时备份恢复共用；不做端口校验，
	// 与旧版 handleImport 一致）。v1.3.29：导入文件里含迁移信封时，
	// 口令随请求体里的 passphrase 字段一起发（前端恢复时现输），
	// 口令错整单失败、不写盘。
	oldSubPath := s.subPath()
	var notes []string
	warn, ferr := s.applyImportPayload(imp, importApplyOpts{
		preBackupLabel: "导入前自动备份", auditAction: "导入配置",
		auditDetail:       "订阅用户按 ID 保留现有令牌，不在备份里的用户会被移除；有迁移信封时密码/TOTP/令牌密钥随备份恢复",
		restartWarnPrefix: "导入已写入，但重启 realm 失败：",
		verifyWarnPrefix:  "", user: s.currentUser(r),
		migrationPassphrase: imp.Passphrase, notes: &notes,
	})
	if ferr != nil {
		writeJSON(w, ferr.status, errResp(ferr.msg))
		return
	}
	if msg := s.restartForSubPathChange(oldSubPath); msg != "" {
		notes = append(notes, msg)
		if warn != "" {
			warn += "；" + msg
		}
	}
	// v1.4.70：warn 只是提醒（配置已写入生效），不翻 ok——审计缺口 10：
	// 之前这里回 errResp，导入成功却报 ok:false。
	if warn != "" {
		writeJSON(w, 200, okResp(map[string]any{"notes": notes, "warn": warn}))
		return
	}
	writeJSON(w, 200, okResp(map[string]any{"notes": notes}))
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	page := 1
	if v := r.URL.Query().Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			page = n
		}
	}
	pageSize := 20 // v1.4.35（P1-8）：审计统一成 20 条，与其它列表同一档
	if v := r.URL.Query().Get("page_size"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			pageSize = n
		}
	}
	if pageSize < 1 {
		pageSize = 1
	}
	if pageSize > 100 {
		pageSize = 100
	}
	q := r.URL.Query().Get("q")
	if len(q) > 200 {
		q = q[:200]
	}
	entries, total := s.readAuditPage(page, pageSize, q)
	totalPages := 0
	if total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	writeJSON(w, 200, okResp(map[string]any{
		"entries": entries, "total": total, "page": page,
		"page_size": pageSize, "total_pages": totalPages, "q": q,
	}))
}

var _ = sort.Strings
var _ = filepath.Base
