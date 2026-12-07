package main

// ---------- 自动定时备份（v1.3.6） ----------
// 每天一次把面板整机配置备份到面板本机 scheduled-backups/ 目录，带轮转
// （默认保留最近 7 份，防爆盘）。备份内容与手动导出同口径（relay.conf、
// config.toml、state.json、脱敏后的 panel_config），外加流量库与订阅用户
// （只留 id/name/note/selection，不含 token 哈希）；同样不含密码哈希与
// Telegram token。恢复走导入流程（applyImportPayload），不另造格式。
//
// v1.3.29 整机迁移：备份口径升级——订阅用户/合并订阅补全到期与限流字段，
// 令牌哈希与密文在已设异地备份口令时随备份走（未设口令时保持旧脱敏口径，
// 恢复后须轮换令牌，备份列表里明示）；面板设置、按人转发、每订阅用量、
// nodes.txt、Logo、面板证书随备份走；密码/TOTP/令牌密钥等敏感项打包进
// 迁移信封 migration_enc（复用异地备份口令与 encryptRemoteBackup 信封），
// 恢复时口令错整单失败、不写盘。

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- 备份排程配置（存在 config.json 的 backup 一节） ----------

type BackupCfg struct {
	Enabled bool   `json:"enabled"`
	Time    string `json:"time"` // 每天备份的时刻，HH:MM，如 "03:00"
	Keep    int    `json:"keep"` // 保留份数
}

// 默认：每天 03:00 备份一次，保留最近 7 份。
func defaultBackupCfg() BackupCfg {
	return BackupCfg{Enabled: true, Time: "03:00", Keep: 7}
}

// applyDefaults 只补没填过的值。注意 Enabled 是 bool，零值 false 分不清
// “用户关了”还是“旧 config 里根本没有这一节”，所以用 Time/Keep 全空
// 判断从没存过：从没存过就整节按默认来（默认开启）；存过的值不动。
func (c *BackupCfg) applyDefaults() {
	if c.Time == "" && c.Keep == 0 {
		*c = defaultBackupCfg()
		return
	}
	if c.Time == "" {
		c.Time = "03:00"
	}
	if c.Keep == 0 {
		c.Keep = 7
	}
}

// validate 校验设置页提交的值：时间必须是 HH:MM；保留份数钳制到 1–30。
func (c *BackupCfg) validate() error {
	if _, _, err := parseBackupTime(c.Time); err != nil {
		return fmt.Errorf("备份时间请填 HH:MM，如 03:00")
	}
	if c.Keep < 1 {
		c.Keep = 1
	}
	if c.Keep > 30 {
		c.Keep = 30
	}
	return nil
}

func parseBackupTime(v string) (int, int, error) {
	t, err := time.Parse("15:04", v)
	if err != nil {
		return 0, 0, err
	}
	return t.Hour(), t.Minute(), nil
}

// ---------- 定时备份文件 ----------

type ScheduledBackupMeta struct {
	ID                  string `json:"id"`    // 文件名（不含 .json），如 backup-20261119-030001
	TS                  string `json:"ts"`    // RFC3339
	Label               string `json:"label"` // 自动定时备份 / 手动立即备份
	Size                int64  `json:"size"`
	HasMigrationEnc     bool   `json:"has_migration_enc"`     // v1.3.29：含迁移信封，可整机迁移
	MigrationEncMissing bool   `json:"migration_enc_missing"` // v1.3.29：未设迁移口令，换机须轮换令牌
}

func (s *Server) scheduledBackupDir() string {
	return filepath.Join(s.env.PanelHome, "scheduled-backups")
}

// runScheduledBackup 写一份定时备份（导出同款 JSON + 流量库 + 脱敏订阅用户），
// 写完按保留份数轮转。返回备份 id（文件名，不含 .json）。
func (s *Server) runScheduledBackup(label string) (string, error) {
	dir := s.scheduledBackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	now := time.Now()
	base := "backup-" + now.Format("20060102-150405")
	// 同一秒多次备份的 id：plain 被轮转删掉后不能再复用——否则新备份顶掉
	// 旧 id，远程裁剪会按 id 把它当最旧的删掉（最新备份反而被裁）。
	// 做法：该秒已有任何带后缀的文件时 plain 不再用，后缀取现存最大 +1。
	id := base
	next, maxSuffix, havePlain := 0, 0, false
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			name := e.Name()
			if name == base+".json" {
				havePlain = true
				continue
			}
			if strings.HasPrefix(name, base+"-") && strings.HasSuffix(name, ".json") {
				var n int
				if _, err := fmt.Sscanf(strings.TrimSuffix(strings.TrimPrefix(name, base+"-"), ".json"), "%d", &n); err == nil && n > maxSuffix {
					maxSuffix = n
				}
			}
		}
	}
	if havePlain {
		next = 2
	}
	if maxSuffix >= 2 {
		next = maxSuffix + 1
	}
	if next > 0 {
		id = base + "-" + strconv.Itoa(next)
	}
	path := filepath.Join(dir, id+".json")
	b, err := json.MarshalIndent(s.buildScheduledBackupData(label), "", "  ")
	if err != nil {
		return "", err
	}
	if err := writeFileAtomic(path, b, 0o600); err != nil {
		return "", err
	}
	s.pruneScheduledBackups(s.cfg.Backup.Keep)
	return id, nil
}

// buildScheduledBackupData 定时备份的数据口径：手动导出同款 + kind/label +
// 流量库原文 + 订阅用户（v1.3.29：到期与限流字段全量；令牌哈希与密文只在
// 已设异地备份口令时才进备份——未设口令时保持旧脱敏口径，恢复后须轮换）。
func (s *Server) buildScheduledBackupData(label string) map[string]any {
	out := s.exportData()
	out["kind"] = "scheduled"
	out["label"] = label
	if b, err := os.ReadFile(filepath.Join(s.env.PanelHome, "traffic.json")); err == nil {
		var tj any
		if json.Unmarshal(b, &tj) == nil {
			out["traffic"] = tj
		}
	}
	withTokens := s.migrationPassphraseSet()
	out["sub_users"] = sanitizeSubUsers(s.cfg.SubUsers, withTokens)
	// 独立合并订阅（v1.4.34）：与订阅用户同款口径。
	out["independent_merged_subs"] = sanitizeIndMergedSubs(s.cfg.IndependentMergedSubs, withTokens)
	// 套餐档位（v1.4.27）：全量跟走（不含敏感字段，什么时候都进备份）。
	out["plans"] = sanitizePlans(s.cfg.Plans)
	return out
}

// migrationPassphraseSet 迁移口令是否已设：复用异地备份口令——
// 主密钥与盐都在 config.json 里（remoteBackupMasterKey 能读出来）
// 才算设了；没设时备份不带任何令牌哈希/密文与迁移信封。
func (s *Server) migrationPassphraseSet() bool {
	_, err := s.remoteBackupMasterKey()
	return err == nil
}

// subUserBackup / indMergedSubBackup 备份文件里的订阅用户。
// v1.3.29：到期与限流字段全量跟走（恢复后不再变永久/不限流）；
// token_hash/token_enc 只在已设迁移口令时才进备份（sanitize 时按
// withTokens 开关控制）。安全性：token_hash 单独拿不到订阅（鉴权要算
// 明文令牌的哈希）；token_enc 没 sub_token.key 解不开，是不透明密文；
// 真正敏感的密钥与口令类字段在迁移信封里（见 migrationEnvelope）。
// Mode（v1.3.17）是内容范围（both|relay|direct），跟着记录走，恢复时不丢；
// 老备份里没有该字段时按空处理（= 全部）。
// GroupID（v1.3.26，分组）：跟着记录走；恢复时指向的分组在备份里没有
// 就清掉（恢复为自己勾选），并在导入结果里写明。
type subUserBackup struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Note      string         `json:"note,omitempty"`
	CreatedAt string         `json:"created_at,omitempty"`
	Selection []SubSelection `json:"selection,omitempty"`
	Mode      string         `json:"mode,omitempty"`
	// LinkMode 订阅级链接模式（Unreleased）："" = 跟随节点。
	LinkMode          string `json:"link_mode,omitempty"`
	GroupID           string `json:"group_id,omitempty"`
	ExpiresAt         string `json:"expires_at,omitempty"`
	TrafficLimitBytes int64  `json:"traffic_limit_bytes,omitempty"`
	TrafficLimitMode  string `json:"traffic_limit_mode,omitempty"`
	ResetMode         string `json:"reset_mode,omitempty"`
	ResetDay          int    `json:"reset_day,omitempty"`
	NextResetAt       string `json:"next_reset_at,omitempty"`
	LastResetAt       string `json:"last_reset_at,omitempty"`
	TrafficWarned80   bool   `json:"traffic_warned_80,omitempty"`
	TrafficWarned100  bool   `json:"traffic_warned_100,omitempty"`
	Disabled          bool   `json:"disabled,omitempty"`
	DisabledReason    string `json:"disabled_reason,omitempty"`
	// NodeUUIDs（v1.3.30）：每落地一个 UUID；备份/恢复全量跟走，丢了它
	// Phase 1 的用户就得重新导入。
	NodeUUIDs map[string]string `json:"node_uuids,omitempty"`
	TokenHash string            `json:"token_hash,omitempty"`
	TokenEnc  string            `json:"token_enc,omitempty"`
	// 套餐档位与登录账号（v1.4.27）：PlanID/Username 全量跟走；
	// PasswordHash 是登录密码的哈希，只在已设迁移口令时才进备份
	// （与 token_hash/token_enc 同款开关），没口令的备份恢复后该
	// 用户须重设密码才能登录。
	PlanID       string `json:"plan_id,omitempty"`
	Username     string `json:"username,omitempty"`
	PasswordHash string `json:"password_hash,omitempty"`
}

// planBackup 备份文件里的套餐档位（v1.4.27）：全量跟走，不含敏感字段。
type planBackup struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	GroupID           string `json:"group_id,omitempty"`
	TrafficLimitBytes int64  `json:"traffic_limit_bytes,omitempty"`
	TrafficLimitMode  string `json:"traffic_limit_mode,omitempty"`
	ResetMode         string `json:"reset_mode,omitempty"`
	ResetDay          int    `json:"reset_day,omitempty"`
	ExpiresDays       int    `json:"expires_days,omitempty"`
	Mode              string `json:"mode,omitempty"`
	Note              string `json:"note,omitempty"`
	CreatedAt         string `json:"created_at,omitempty"`
}

func sanitizePlans(plans []Plan) []planBackup {
	out := make([]planBackup, 0, len(plans))
	for _, p := range plans {
		out = append(out, planBackup{ID: p.ID, Name: p.Name, GroupID: p.GroupID,
			TrafficLimitBytes: p.TrafficLimitBytes, TrafficLimitMode: p.TrafficLimitMode,
			ResetMode: p.ResetMode, ResetDay: p.ResetDay, ExpiresDays: p.ExpiresDays,
			Mode: p.Mode, Note: p.Note, CreatedAt: p.CreatedAt})
	}
	return out
}

// indMergedSubBackup 备份文件里的独立合并订阅（v1.4.34）：与
// subUserBackup 同款字段，但没有 GroupID（独立订阅不进分组）；
// token_hash/token_enc 只在已设迁移口令时才进备份（与旧合并订阅同款开关）。
type indMergedSubBackup struct {
	ID                string            `json:"id"`
	Name              string            `json:"name,omitempty"`
	CreatedAt         string            `json:"created_at,omitempty"`
	Selection         []SubSelection    `json:"selection"`
	Mode              string            `json:"mode,omitempty"`
	ExpiresAt         string            `json:"expires_at,omitempty"`
	TrafficLimitBytes int64             `json:"traffic_limit_bytes,omitempty"`
	TrafficLimitMode  string            `json:"traffic_limit_mode,omitempty"`
	ResetMode         string            `json:"reset_mode,omitempty"`
	ResetDay          int               `json:"reset_day,omitempty"`
	NextResetAt       string            `json:"next_reset_at,omitempty"`
	LastResetAt       string            `json:"last_reset_at,omitempty"`
	TrafficWarned80   bool              `json:"traffic_warned_80,omitempty"`
	TrafficWarned100  bool              `json:"traffic_warned_100,omitempty"`
	Disabled          bool              `json:"disabled,omitempty"`
	DisabledReason    string            `json:"disabled_reason,omitempty"`
	NodeUUIDs         map[string]string `json:"node_uuids,omitempty"`
	TokenHash         string            `json:"token_hash,omitempty"`
	TokenEnc          string            `json:"token_enc,omitempty"`
	BackendScope      string            `json:"backend_scope,omitempty"`
	BackendTargets    []string          `json:"backend_targets,omitempty"`
}

// sanitizeSubUsers 脱敏订阅用户进备份：无迁移口令时不带令牌与密码哈希。
func sanitizeSubUsers(users []SubUser, withTokens bool) []subUserBackup {
	out := make([]subUserBackup, 0, len(users))
	for _, u := range users {
		b := subUserBackup{ID: u.ID, Name: u.Name, Note: u.Note, CreatedAt: u.CreatedAt, Selection: u.Selection, Mode: u.Mode, GroupID: u.GroupID,
			ExpiresAt: u.ExpiresAt, TrafficLimitBytes: u.TrafficLimitBytes, TrafficLimitMode: u.TrafficLimitMode,
			ResetMode: u.ResetMode, ResetDay: u.ResetDay, NextResetAt: u.NextResetAt, LastResetAt: u.LastResetAt,
			TrafficWarned80: u.TrafficWarned80, TrafficWarned100: u.TrafficWarned100, Disabled: u.Disabled, DisabledReason: u.DisabledReason,
			NodeUUIDs: u.NodeUUIDs, PlanID: u.PlanID, Username: u.Username, LinkMode: u.LinkMode}
		if withTokens {
			b.TokenHash, b.TokenEnc = u.TokenHash, u.TokenEnc
			b.PasswordHash = u.PasswordHash
		}
		out = append(out, b)
	}
	return out
}

func sanitizeIndMergedSubs(subs []IndependentMergedSub, withTokens bool) []indMergedSubBackup {
	out := make([]indMergedSubBackup, 0, len(subs))
	for _, m := range subs {
		b := indMergedSubBackup{ID: m.ID, Name: m.Name, CreatedAt: m.CreatedAt, Selection: m.Selection, Mode: m.Mode,
			ExpiresAt: m.ExpiresAt, TrafficLimitBytes: m.TrafficLimitBytes, TrafficLimitMode: m.TrafficLimitMode,
			ResetMode: m.ResetMode, ResetDay: m.ResetDay, NextResetAt: m.NextResetAt, LastResetAt: m.LastResetAt,
			TrafficWarned80: m.TrafficWarned80, TrafficWarned100: m.TrafficWarned100, Disabled: m.Disabled, DisabledReason: m.DisabledReason,
			NodeUUIDs: m.NodeUUIDs, BackendScope: m.BackendScope, BackendTargets: m.BackendTargets}
		if withTokens {
			b.TokenHash, b.TokenEnc = m.TokenHash, m.TokenEnc
		}
		out = append(out, b)
	}
	return out
}

// ---------- 迁移信封 migration_enc（v1.3.29） ----------
// 敏感项（密码哈希、TOTP、令牌密钥、Telegram/Cloudflare Token、DNS-01
// 服务商凭证、远程面板明文令牌、远程备份配置）打包进一个信封，用异地备份
// 口令加密：密钥用面板已存的主密钥（remoteBackupMasterKey），信封格式复用
// encryptRemoteBackup（RPBK‖版本‖盐‖nonce‖密文，AES-256-GCM），不发明新格
// 式；解密复用 decryptRemoteBackup（用户输口令、按信封里的盐重派生），口令
// 错 GCM 认证失败。未设口令时不写信封，备份文件里记 migration_enc_missing:true，
// 备份列表与恢复入口据此提示，不静默降级。
type migrationEnvelope struct {
	SubTokenKey     string   `json:"sub_token_key,omitempty"` // base64，32 字节
	PasswordHash    string   `json:"password_hash,omitempty"`
	TOTPSecret      string   `json:"totp_secret,omitempty"`
	TOTPBackupCodes []string `json:"totp_backup_codes,omitempty"`
	// TOTPEnabled 二次验证开关（v1.4.70，审计缺口 5）：指针 = “信封里有
	// 才恢复，没有不动”——老信封没这字段时不碰目标面板的开关，不静默关闭。
	TOTPEnabled      *bool  `json:"totp_enabled,omitempty"`
	TelegramBotToken string `json:"telegram_bot_token,omitempty"`
	CloudflareToken  string `json:"cloudflare_token,omitempty"`
	// DNSCredentials DNS-01 服务商凭证（v1.4.70，审计缺口 4）：与
	// CloudflareToken 同款口径，只进加密信封，不进备份正文。
	DNSCredentials  dnsCredentials  `json:"dns_credentials,omitempty"`
	Remotes         []RemotePanel   `json:"remotes,omitempty"`
	RemoteTokenHash string          `json:"remote_token_hash,omitempty"`
	RemoteBackup    RemoteBackupCfg `json:"remote_backup,omitempty"`
}

// dnsCredentials 迁移信封里的 DNS-01 服务商凭证（v1.4.70）：字段与
// PanelConfig 里同名，恢复时只把非空字段写回（源面板没配过的服务商
// 不清空目标面板已有的凭证，见 applyTo）。
type dnsCredentials struct {
	DNSProvider            string `json:"dns_provider,omitempty"`
	AliyunAccessKeyID      string `json:"aliyun_access_key_id,omitempty"`
	AliyunAccessKeySecret  string `json:"aliyun_access_key_secret,omitempty"`
	DNSPodTokenID          string `json:"dnspod_token_id,omitempty"`
	DNSPodToken            string `json:"dnspod_token,omitempty"`
	Route53AccessKeyID     string `json:"route53_access_key_id,omitempty"`
	Route53SecretAccessKey string `json:"route53_secret_access_key,omitempty"`
	GoDaddyPAT             string `json:"godaddy_pat,omitempty"`
	NamecheapAPIUser       string `json:"namecheap_api_user,omitempty"`
	NamecheapAPIKey        string `json:"namecheap_api_key,omitempty"`
	NamecheapClientIP      string `json:"namecheap_client_ip,omitempty"`
	DigitalOceanToken      string `json:"digitalocean_token,omitempty"`
	LinodeToken            string `json:"linode_token,omitempty"`
	VultrAPIKey            string `json:"vultr_api_key,omitempty"`
	BunnyAPIKey            string `json:"bunny_api_key,omitempty"`
	HetznerToken           string `json:"hetzner_token,omitempty"`
	SpaceshipAPIKey        string `json:"spaceship_api_key,omitempty"`
	SpaceshipSecret        string `json:"spaceship_secret,omitempty"`
	GandiToken             string `json:"gandi_token,omitempty"`
	NameSiloAPIKey         string `json:"namesilo_api_key,omitempty"`
	DesecToken             string `json:"desec_token,omitempty"`
	PorkbunAPIKey          string `json:"porkbun_api_key,omitempty"`
	PorkbunSecret          string `json:"porkbun_secret,omitempty"`
	CloudNSAuthID          string `json:"cloudns_auth_id,omitempty"`
	CloudNSPassword        string `json:"cloudns_auth_password,omitempty"`
	CloudNSSubUser         string `json:"cloudns_sub_auth_user,omitempty"`
}

// dnsCredentialsFrom 从面板配置取 DNS-01 服务商凭证（打包进信封用）。
func dnsCredentialsFrom(cfg *PanelConfig) dnsCredentials {
	return dnsCredentials{
		DNSProvider: cfg.DNSProvider, AliyunAccessKeyID: cfg.AliyunAccessKeyID, AliyunAccessKeySecret: cfg.AliyunAccessKeySecret,
		DNSPodTokenID: cfg.DNSPodTokenID, DNSPodToken: cfg.DNSPodToken,
		Route53AccessKeyID: cfg.Route53AccessKeyID, Route53SecretAccessKey: cfg.Route53SecretAccessKey,
		GoDaddyPAT: cfg.GoDaddyPAT, NamecheapAPIUser: cfg.NamecheapAPIUser, NamecheapAPIKey: cfg.NamecheapAPIKey, NamecheapClientIP: cfg.NamecheapClientIP,
		DigitalOceanToken: cfg.DigitalOceanToken, LinodeToken: cfg.LinodeToken, VultrAPIKey: cfg.VultrAPIKey,
		BunnyAPIKey: cfg.BunnyAPIKey, HetznerToken: cfg.HetznerToken,
		SpaceshipAPIKey: cfg.SpaceshipAPIKey, SpaceshipSecret: cfg.SpaceshipSecret,
		GandiToken: cfg.GandiToken, NameSiloAPIKey: cfg.NameSiloAPIKey, DesecToken: cfg.DesecToken,
		PorkbunAPIKey: cfg.PorkbunAPIKey, PorkbunSecret: cfg.PorkbunSecret,
		CloudNSAuthID: cfg.CloudNSAuthID, CloudNSPassword: cfg.CloudNSPassword, CloudNSSubUser: cfg.CloudNSSubUser,
	}
}

// applyTo 把信封里的 DNS-01 凭证写回面板配置：只写非空字段，空字段不动
// （源面板没配过的服务商不清空目标面板已有的凭证）；返回有没有写过字段。
func (d dnsCredentials) applyTo(cfg *PanelConfig) bool {
	changed := false
	set := func(dst *string, v string) {
		if v != "" {
			*dst = v
			changed = true
		}
	}
	set(&cfg.DNSProvider, d.DNSProvider)
	set(&cfg.AliyunAccessKeyID, d.AliyunAccessKeyID)
	set(&cfg.AliyunAccessKeySecret, d.AliyunAccessKeySecret)
	set(&cfg.DNSPodTokenID, d.DNSPodTokenID)
	set(&cfg.DNSPodToken, d.DNSPodToken)
	set(&cfg.Route53AccessKeyID, d.Route53AccessKeyID)
	set(&cfg.Route53SecretAccessKey, d.Route53SecretAccessKey)
	set(&cfg.GoDaddyPAT, d.GoDaddyPAT)
	set(&cfg.NamecheapAPIUser, d.NamecheapAPIUser)
	set(&cfg.NamecheapAPIKey, d.NamecheapAPIKey)
	set(&cfg.NamecheapClientIP, d.NamecheapClientIP)
	set(&cfg.DigitalOceanToken, d.DigitalOceanToken)
	set(&cfg.LinodeToken, d.LinodeToken)
	set(&cfg.VultrAPIKey, d.VultrAPIKey)
	set(&cfg.BunnyAPIKey, d.BunnyAPIKey)
	set(&cfg.HetznerToken, d.HetznerToken)
	set(&cfg.SpaceshipAPIKey, d.SpaceshipAPIKey)
	set(&cfg.SpaceshipSecret, d.SpaceshipSecret)
	set(&cfg.GandiToken, d.GandiToken)
	set(&cfg.NameSiloAPIKey, d.NameSiloAPIKey)
	set(&cfg.DesecToken, d.DesecToken)
	set(&cfg.PorkbunAPIKey, d.PorkbunAPIKey)
	set(&cfg.PorkbunSecret, d.PorkbunSecret)
	set(&cfg.CloudNSAuthID, d.CloudNSAuthID)
	set(&cfg.CloudNSPassword, d.CloudNSPassword)
	set(&cfg.CloudNSSubUser, d.CloudNSSubUser)
	return changed
}

// buildMigrationEnvelope 打包并加密迁移信封（调用方须先确认已设口令）。
// sub_token.key 文件不存在（还没生成过令牌密钥）时信封里不带它。
func (s *Server) buildMigrationEnvelope() (string, error) {
	key, err := s.remoteBackupMasterKey()
	if err != nil {
		return "", err
	}
	salt, err := s.remoteBackupSalt()
	if err != nil {
		return "", err
	}
	env := migrationEnvelope{
		PasswordHash: s.cfg.PasswordHash, TOTPSecret: s.cfg.TOTPSecret, TOTPBackupCodes: s.cfg.TOTPBackupCodes,
		TelegramBotToken: s.cfg.Telegram.BotToken, CloudflareToken: s.cfg.CloudflareToken,
		Remotes: s.cfg.Remotes, RemoteTokenHash: s.cfg.RemoteTokenHash, RemoteBackup: s.cfg.RemoteBackup,
		DNSCredentials: dnsCredentialsFrom(&s.cfg),
	}
	// v1.4.77：更新服务器私钥不进迁移信封——面板生成的 Ed25519 密钥对
	// 私钥只存本机 config.json，绝不进备份文件（包括加密信封）；公钥、
	// 主机密钥与连接参数（地址／端口／用户名／目录）照常随信封迁移，
	// 恢复后新面板点一次“生成密钥对”、把新公钥装到更新服务器上就能
	// 继续用。R2／七牛云的 SecretKey 仍按 1.3.29 旧口径随信封迁移
	// （信封本身是口令加密的），本次只禁更新服务器私钥。
	env.RemoteBackup.Update.PrivateKey = ""
	// v1.4.70：TOTP 开关也进信封（指针，见 migrationEnvelope 注释）。
	totpOn := s.cfg.TOTPEnabled
	env.TOTPEnabled = &totpOn
	if b, err := os.ReadFile(filepath.Join(s.env.PanelHome, subTokenKeyFile)); err == nil && len(b) == 32 {
		env.SubTokenKey = base64.StdEncoding.EncodeToString(b)
	}
	plain, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	enc, err := encryptRemoteBackup(key, salt, plain)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(enc), nil
}

// decryptMigrationEnvelope 解迁移信封：没信封返回 (nil, nil)；有信封没
// 口令、口令错、信封损坏都返回 *importFailure，且调用方在它之后才写盘，
// 口令错整单失败、不写任何文件、不拍恢复前快照。
func (s *Server) decryptMigrationEnvelope(p importPayload, passphrase string) (*migrationEnvelope, *importFailure) {
	if strings.TrimSpace(p.MigrationEnc) == "" {
		return nil, nil
	}
	if strings.TrimSpace(passphrase) == "" {
		return nil, &importFailure{400, "这份备份含迁移信封（登录密码、TOTP、令牌密钥等），恢复需要输入异地备份口令"}
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(p.MigrationEnc))
	if err != nil {
		return nil, &importFailure{400, "迁移信封格式不对"}
	}
	plain, err := decryptRemoteBackup(passphrase, raw)
	if err != nil {
		if err == errRemoteBadPassphrase {
			return nil, &importFailure{400, "迁移口令不对，备份未改动"}
		}
		return nil, &importFailure{400, err.Error()}
	}
	var env migrationEnvelope
	if err := json.Unmarshal(plain, &env); err != nil {
		return nil, &importFailure{400, "迁移信封格式不对"}
	}
	return &env, nil
}

// backupIDOrder 解析备份 id/键 backup-YYYYMMDD-HHMMSS[-N]，返回（时间戳，序号）：
// 没后缀的序号是 0。字典序在同一秒多次备份时会排错（".json" 的 . 比 "-2" 的 -
// 大、无后缀那份会被当成最新；"-10" 又比 "-9" 小），列表与轮转不能只按字典序。
func backupIDOrder(id string) (string, int) {
	rest := strings.TrimPrefix(id, "backup-")
	if len(rest) < 15 {
		return rest, 0
	}
	ts, suffix := rest[:15], rest[15:]
	n := 0
	if strings.HasPrefix(suffix, "-") {
		fmt.Sscanf(suffix[1:], "%d", &n)
	}
	return ts, n
}

// listScheduledBackups 列出定时备份（新的在前）。文件损坏只丢 label，不丢整条。
func (s *Server) listScheduledBackups() []ScheduledBackupMeta {
	entries, err := os.ReadDir(s.scheduledBackupDir())
	if err != nil {
		return nil
	}
	var out []ScheduledBackupMeta
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "backup-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		m := ScheduledBackupMeta{ID: id, TS: parseScheduledBackupTS(id), Size: info.Size()}
		if b, err := os.ReadFile(filepath.Join(s.scheduledBackupDir(), name)); err == nil {
			var head struct {
				Label               string `json:"label"`
				MigrationEnc        string `json:"migration_enc"`
				MigrationEncMissing bool   `json:"migration_enc_missing"`
			}
			if json.Unmarshal(b, &head) == nil {
				m.Label = head.Label
				m.HasMigrationEnc = strings.TrimSpace(head.MigrationEnc) != ""
				m.MigrationEncMissing = head.MigrationEncMissing
			}
		}
		out = append(out, m)
	}
	// 新的在前：按（时间戳，序号）倒序，不只按 id 字典序（见 backupIDOrder）。
	sort.Slice(out, func(i, j int) bool {
		ti, ni := backupIDOrder(out[i].ID)
		tj, nj := backupIDOrder(out[j].ID)
		if ti != tj {
			return ti > tj
		}
		return ni > nj
	})
	return out
}

func (s *Server) lastScheduledBackup() *ScheduledBackupMeta {
	list := s.listScheduledBackups()
	if len(list) == 0 {
		return nil
	}
	return &list[0]
}

// scheduledBackupDoneToday 当天（YYYYMMDD）是否已有自动定时备份。
// v1.3.29：只认 label == "自动定时备份" 的文件——手动“立即备份”
// 不再顶掉当天 03:00 的自动备份（之前只看文件名前缀，手动点一次
// 当天自动备份就被跳过）。
func (s *Server) scheduledBackupDoneToday(yyyymmdd string) bool {
	for _, b := range s.listScheduledBackups() {
		if b.Label == "自动定时备份" && strings.HasPrefix(b.ID, "backup-"+yyyymmdd+"-") {
			return true
		}
	}
	return false
}

// pruneScheduledBackups 轮转：只留最新的 keep 份，多的删掉（防爆盘）。
func (s *Server) pruneScheduledBackups(keep int) {
	if keep <= 0 {
		keep = 7
	}
	list := s.listScheduledBackups() // 新的在前
	if len(list) <= keep {
		return
	}
	for _, b := range list[keep:] {
		_ = os.Remove(filepath.Join(s.scheduledBackupDir(), b.ID+".json"))
	}
}

// parseScheduledBackupTS 从文件名 backup-YYYYMMDD-HHMMSS[-N] 还原备份时间。
func parseScheduledBackupTS(id string) string {
	rest := strings.TrimPrefix(id, "backup-")
	if len(rest) < 15 {
		return ""
	}
	t, err := time.ParseInLocation("20060102-150405", rest[:15], time.Local)
	if err != nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

func (s *Server) readScheduledBackup(id string) ([]byte, error) {
	if strings.ContainsAny(id, `/\`) || strings.Contains(id, "..") {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(s.scheduledBackupDir(), id+".json"))
}

func (s *Server) deleteScheduledBackup(id string) error {
	if strings.ContainsAny(id, `/\`) || strings.Contains(id, "..") {
		return os.ErrNotExist
	}
	return os.Remove(filepath.Join(s.scheduledBackupDir(), id+".json"))
}

// ---------- 导出数据的共用口径（手动导出与定时备份共用） ----------

// exportData 导出/定时备份的共用数据口径：relay.conf、config.toml、state.json
// 与脱敏后的 panel_config（不含密码哈希与 Telegram token，备份排程也记一份）。
//
// v1.3.29 整机迁移：另补按人转发与端口段、每订阅用量、nodes.txt、Logo、
// 面板证书（只含 cert.pem/key.pem，不含 acme-key.pem，可重建）；迁移信封
// 只在已设异地备份口令（= 迁移口令）时才写——未设口令时保持旧脱敏口径，
// 备份文件里记 migration_enc_missing:true，恢复后须轮换令牌，不静默降级。
// （v1.4.58：通用订阅令牌已彻底移除，不再进备份；备份文件里残留的
// sub_token 键恢复时忽略。）
func (s *Server) exportData() map[string]any {
	relayConf, _ := os.ReadFile(filepath.Join(s.env.RealmDir, "relay.conf"))
	toml, _ := os.ReadFile(filepath.Join(s.env.RealmDir, "config.toml"))
	state, _ := os.ReadFile(filepath.Join(s.env.PanelHome, "state.json"))
	var stateJSON any
	_ = json.Unmarshal(state, &stateJSON)
	// 脱敏：不含密码哈希和 telegram token（这两项走迁移信封，见下）。
	panelCfg := map[string]any{
		"username": s.cfg.Username, "port": s.cfg.Port,
		"https_enabled": s.cfg.HTTPSEnabled, "https_domain": s.cfg.HTTPSDomain,
		"ip_whitelist": s.cfg.IPWhitelist,
		"telegram":     map[string]any{"enabled": s.cfg.Telegram.Enabled, "chat_id": s.cfg.Telegram.ChatID},
		"monitor":      s.cfg.Monitor,
		"latency":      s.cfg.Latency,
		"backup":       s.cfg.Backup,
		"version":      Version,
		// v1.3.29：面板设置全量写出，恢复时由 importPanelConfig 读回
		// （之前只写出不读回，是死数据；敏感字段仍不走这里，走信封）。
		"panel_name": s.cfg.PanelName, "login_notice": s.cfg.LoginNotice, "login_signature": s.cfg.LoginSignature,
		"sub_path": s.cfg.SubPath, "sub_public_domain": s.cfg.SubPublicDomain, "sub_file_name": s.cfg.SubFileName,
		"worker_origin": s.cfg.WorkerOrigin, "manager_only": s.cfg.ManagerOnly, "login_alert": s.cfg.LoginAlert,
		// v1.4.70：中转倍率（审计缺口 6）与目标 agent 版本（审计缺口 7）
		// 也进备份白名单；恢复时由 importPanelConfig 读回（指针字段，
		// 文件里有才恢复，没有不动）。
		"relay_multiplier":     s.cfg.RelayMultiplier,
		"target_agent_version": s.cfg.TargetAgentVersion, "target_agent_assets": s.cfg.TargetAgentAssets,
		// v1.4.73：OSS 更新同步配置只进非敏感字段（地域／桶／AccessKey），
		// SecretKey 不进备份，恢复后需重填（与 R2／七牛云同款口径：密钥不走备份）。
		"update_oss": map[string]any{"enabled": s.cfg.UpdateOSS.Enabled, "region": s.cfg.UpdateOSS.Region, "bucket": s.cfg.UpdateOSS.Bucket, "access_key": s.cfg.UpdateOSS.AccessKey, "source_url": s.cfg.UpdateOSS.SourceURL},
		// v1.4.77：端口跳跃全局默认段（1.4.76）与内存看门狗设置（1.4.75）
		// 也进备份白名单；恢复时由 importPanelConfig 读回（指针字段，
		// 文件里有才恢复，没有不动）。看门狗私钥无敏感字段，全量恢复。
		"hop_ports": s.cfg.HopPorts,
		"watchdog":  s.cfg.Watchdog,
	}
	out := map[string]any{
		"version": Version, "exported_at": time.Now().UTC().Format(time.RFC3339),
		"relay_conf": string(relayConf), "config_toml": string(toml),
		"state": stateJSON, "panel_config": panelCfg,
		// 分组（v1.3.26）：随整机配置一起导出/导入（不含令牌与密码哈希，
		// 与订阅用户同一口径）；手动导出与定时备份都带。
		"sub_groups": s.cfg.SubGroups,
		// 集中用户（v1.4.70，审计缺口 9）：随整机配置一起导出/导入；
		// 老备份没有这一项时恢复后靠每 2 分钟的集中同步兜底重补。
		"central_users": s.cfg.CentralUsers,
		// 公告（v1.4.29）：随整机配置一起导出/导入（与 sub_groups 同款
		// 顶级字段口径）；手动导出与定时备份都带。
		"announcements": s.cfg.Announcements,
		// 远程配置（v1.4.29）：已签名信封原文随整机配置一起导出/导入
		// （与 announcements 同款顶级字段口径）；手动导出与定时备份
		// 都带。信封是公开内容（客户端验签用），进备份文件无妨。
		"client_config_json": s.cfg.ClientConfigJSON,
		// v1.3.29：按人转发与端口段（恢复后按人段不再成孤儿）。
		"user_forwards":   s.cfg.UserForwards,
		"user_port_start": s.cfg.UserPortStart,
		"user_port_end":   s.cfg.UserPortEnd,
	}
	if b, err := os.ReadFile(filepath.Join(s.env.PanelHome, "user_traffic.json")); err == nil {
		var ut any
		if json.Unmarshal(b, &ut) == nil {
			out["user_traffic"] = ut
		}
	}
	// v1.3.30：推送去重表（恢复后重放仍会被挡住，否则恢复完 agent 一重推
	// 就 double-count；老备份没有这一项时恢复后按空表处理）。
	if b, err := os.ReadFile(filepath.Join(s.env.PanelHome, "node_push_seen.json")); err == nil {
		var seen any
		if json.Unmarshal(b, &seen) == nil {
			out["node_push_seen"] = seen
		}
	}
	// v1.4.70：流量窗口去重表（审计缺口 8，与 node_push_seen.json 同款口径）。
	if b, err := os.ReadFile(filepath.Join(s.env.PanelHome, "node_traffic_seen.json")); err == nil {
		var seen any
		if json.Unmarshal(b, &seen) == nil {
			out["node_traffic_seen"] = seen
		}
	}
	// v1.4.84：每日流量历史（看板 7 天口径的唯一来源；老备份没有这一项
	// 时恢复后 7 天视图从恢复日起重攒，头 7 天不完整，由页面说明）。
	if b, err := os.ReadFile(filepath.Join(s.env.PanelHome, "traffic_daily.json")); err == nil {
		var daily any
		if json.Unmarshal(b, &daily) == nil {
			out["traffic_daily"] = daily
		}
	}
	// v1.4.85：订阅转换分发记录与生成的订阅 blob（老备份没有这一项
	// 时恢复后记录为空，之前分发出去的链接同时失效，由页面说明）。
	if b, err := os.ReadFile(filepath.Join(s.env.PanelHome, "subconvert_records.json")); err == nil {
		var sc any
		if json.Unmarshal(b, &sc) == nil {
			out["subconvert_records"] = sc
		}
	}
	if b, err := os.ReadFile(s.nodesFilePath()); err == nil {
		out["nodes_txt"] = string(b)
	}
	// 后端节点库（v1.4.46）：$PANEL_HOME/nodes.json 整体跟走（节点、
	// 入站、路由、证书引用、上游代理 4 个字段都在里面；之前整机备
	// 份／导出根本没含它，恢复后节点全丢）。与 user_traffic.json 同款
	// 原文口径：先校验能解析成节点库形状再写出，坏文件不进备份。
	// 注意：备份里因此含上游代理密码明文（与 nodes.json 里 SS／SOCKS5
	// 入站密码同款口径）；证书文件本身也进备份（v1.4.70，见下 node_certs）。
	if b, err := os.ReadFile(s.nodes.path); err == nil {
		var nb nodeBackendStoreData
		if json.Unmarshal(b, &nb) == nil {
			var raw any
			if json.Unmarshal(b, &raw) == nil {
				out["backend_nodes"] = raw
			}
		}
	}
	if b, err := os.ReadFile(s.logoPath()); err == nil && len(b) > 0 {
		out["logo_b64"] = base64.StdEncoding.EncodeToString(b)
		out["logo_mime"] = s.cfg.LogoMime
	}
	if b, err := os.ReadFile(filepath.Join(s.env.PanelHome, "certs", "cert.pem")); err == nil && len(b) > 0 {
		if kb, err := os.ReadFile(filepath.Join(s.env.PanelHome, "certs", "key.pem")); err == nil && len(kb) > 0 {
			out["cert_pem"] = string(b)
			out["cert_key_pem"] = string(kb)
		}
	}
	// 节点证书（v1.4.70，审计缺口 3）：certs/node-<ref>.crt/.key 成对进
	// 备份（PEM 原文，与面板证书同款口径），恢复时写回同名文件。
	if certs := s.nodeCertBackups(); len(certs) > 0 {
		out["node_certs"] = certs
	}
	if s.migrationPassphraseSet() {
		if enc, err := s.buildMigrationEnvelope(); err == nil {
			out["migration_enc"] = enc
		} else {
			out["migration_enc_missing"] = true
		}
	} else {
		out["migration_enc_missing"] = true
	}
	return out
}

// ---------- 导入 / 恢复的共用落地逻辑 ----------

// importPayload 导入文件（手动导出与定时备份共用格式；定时备份多了
// kind/label/traffic/sub_users/independent_merged_subs，手动导出没有这些键时不走那几步）。
// v1.3.29：补按人转发、每订阅用量、nodes.txt、Logo、证书、
// 迁移信封与版本号；passphrase 只在导入请求体里带（前端恢复时用户现输），
// 绝不进备份文件。（v1.4.58：sub_token 已随通用订阅移除，旧备份文件里
// 残留的 sub_token 键恢复时忽略。）
type importPayload struct {
	Version       string               `json:"version"`
	RelayConf     string               `json:"relay_conf"`
	ConfigToml    string               `json:"config_toml"`
	State         json.RawMessage      `json:"state"`
	Traffic       json.RawMessage      `json:"traffic"`
	SubUsers      []subUserBackup      `json:"sub_users"`
	IndMergedSubs []indMergedSubBackup `json:"independent_merged_subs"`
	Plans         []planBackup         `json:"plans"`
	SubGroups     []SubGroup           `json:"sub_groups"`
	Announcements []Announcement       `json:"announcements"`
	// ClientConfigJSON 远程配置信封原文（v1.4.29）：指针 = “文件里有
	// 才恢复，没有不动”（空字符串也是合法值，表示“已撤下”，不能用
	// 零值判断）；恢复时不校验内容（备份是本面板自己导出的，发布时
	// 已校验过形状）。
	ClientConfigJSON *string         `json:"client_config_json"`
	UserForwards     []UserForward   `json:"user_forwards"`
	UserPortStart    int             `json:"user_port_start"`
	UserPortEnd      int             `json:"user_port_end"`
	UserTraffic      json.RawMessage `json:"user_traffic"`
	NodePushSeen     json.RawMessage `json:"node_push_seen"`
	// 流量窗口去重表（v1.4.70，审计缺口 8）：与 node_push_seen 同款口径。
	NodeTrafficSeen json.RawMessage `json:"node_traffic_seen"`
	// 每日流量历史（v1.4.84）：老备份没有这一项时不动。
	TrafficDaily json.RawMessage `json:"traffic_daily"`
	// 订阅转换分发记录与生成的订阅 blob（v1.4.85）：老备份没有这一项时不动。
	SubConvertRecords json.RawMessage `json:"subconvert_records"`
	// 集中用户（v1.4.70，审计缺口 9）：老备份没有这一项时不动。
	CentralUsers map[string][]nodeUser `json:"central_users"`
	// 后端节点库原文（v1.4.46）：nodes.json 整体恢复；老备份没有这一项
	// 时不动（与 node_push_seen 同款口径）。
	BackendNodes json.RawMessage `json:"backend_nodes"`
	NodesTxt     string          `json:"nodes_txt"`
	LogoB64      string          `json:"logo_b64"`
	LogoMime     string          `json:"logo_mime"`
	CertPem      string          `json:"cert_pem"`
	CertKeyPem   string          `json:"cert_key_pem"`
	// 节点证书（v1.4.70，审计缺口 3）：ref＋PEM 原文；老备份没有这一项时不动。
	NodeCerts           []nodeCertBackup   `json:"node_certs"`
	MigrationEnc        string             `json:"migration_enc"`
	MigrationEncMissing bool               `json:"migration_enc_missing"`
	Passphrase          string             `json:"passphrase,omitempty"`
	PanelConfig         *importPanelConfig `json:"panel_config"`
}

// importPanelConfig 导入时真正读回的面板设置（v1.3.29）：
// 指针字段 = “文件里有才恢复，没有不动”（0/空/false 也是合法值，不能
// 用零值判断）；敏感字段（密码哈希、TOTP、Telegram/Cloudflare Token、
// 远程面板明文令牌、远程备份密钥）不走这里，走迁移信封。
type importPanelConfig struct {
	Username     *string  `json:"username"`
	Port         *int     `json:"port"`
	HTTPSEnabled *bool    `json:"https_enabled"`
	HTTPSDomain  *string  `json:"https_domain"`
	IPWhitelist  []string `json:"ip_whitelist"`
	Telegram     *struct {
		Enabled *bool   `json:"enabled"`
		ChatID  *string `json:"chat_id"`
	} `json:"telegram"`
	Monitor         *MonitorCfg `json:"monitor"`
	Latency         *LatencyCfg `json:"latency"`
	PanelName       *string     `json:"panel_name"`
	LoginNotice     *string     `json:"login_notice"`
	LoginSignature  *string     `json:"login_signature"`
	SubPath         *string     `json:"sub_path"`
	SubPublicDomain *string     `json:"sub_public_domain"`
	SubFileName     *string     `json:"sub_file_name"`
	WorkerOrigin    *string     `json:"worker_origin"`
	ManagerOnly     *bool       `json:"manager_only"`
	LoginAlert      *bool       `json:"login_alert"`
	Backup          *BackupCfg  `json:"backup"`
	// 中转倍率（v1.4.70，审计缺口 6）：指针 = 文件里有才恢复，没有不动
	// （0 也是合法值 = 没填、按 1 算，不能用零值判断）。
	RelayMultiplier *float64 `json:"relay_multiplier"`
	// 目标 agent 版本（v1.4.70，审计缺口 7）：版本指针＋分架构下载信息。
	TargetAgentVersion *string                     `json:"target_agent_version"`
	TargetAgentAssets  map[string]TargetAgentAsset `json:"target_agent_assets"`
	// OSS 更新同步（v1.4.73）：只恢复非敏感字段，SecretKey 不进备份、恢复后需重填。
	UpdateOSS     *struct {
		Enabled   *bool   `json:"enabled"`
		Region    *string `json:"region"`
		Bucket    *string `json:"bucket"`
		AccessKey *string `json:"access_key"`
		SourceURL *string `json:"source_url"`
	} `json:"update_oss"`
	// 端口跳跃全局默认段（v1.4.77，1.4.76 的缺口）：文件里有才恢复。
	HopPorts *string `json:"hop_ports"`
	// 内存看门狗设置（v1.4.77，1.4.75 的缺口）：文件里有才恢复；
	// 校验口径照 handleWatchdogSet（百分比 10–90、次数 1–10），
	// 不合规的备份值不恢复、只记一条说明，不让整单恢复失败。
	Watchdog *WatchdogCfg `json:"watchdog"`
}

type importFailure struct {
	status int
	msg    string
}

func (e *importFailure) Error() string { return e.msg }

type importApplyOpts struct {
	preBackupLabel      string // 恢复前自动备份的 label
	auditAction         string // 审计动作，如“导入配置”/“恢复定时备份”
	auditDetail         string
	restartWarnPrefix   string // 写盘后重启失败的文案前缀
	verifyWarnPrefix    string // "" = 不做端口校验；否则为端口校验失败的文案前缀
	user                string
	migrationPassphrase string    // v1.3.29：解迁移信封用的异地备份口令（远程恢复已输过的不再多问）
	notes               *[]string // v1.3.29：恢复结果里要向用户写明的事项（令牌状态、订阅路径等），nil = 不收集
}

func (o importApplyOpts) addNote(n string) {
	if o.notes != nil && n != "" {
		*o.notes = append(*o.notes, n)
	}
}

// versionNewer 备份版本是否高于当前面板版本（v1.3.29：新备份恢复到旧面板
// 直接拒绝，提示先升级目标面板；版本号解析不出时不拦，老备份照旧）。
func versionNewer(have, current string) bool {
	parse := func(v string) (int, int, int, bool) {
		var a, b, c int
		v = strings.TrimSpace(strings.TrimPrefix(v, "v"))
		if _, err := fmt.Sscanf(v, "%d.%d.%d", &a, &b, &c); err != nil {
			return 0, 0, 0, false
		}
		return a, b, c, true
	}
	ha, hb, hc, ok1 := parse(have)
	ca, cb, cc, ok2 := parse(current)
	if !ok1 || !ok2 {
		return false
	}
	if ha != ca {
		return ha > ca
	}
	if hb != cb {
		return hb > cb
	}
	return hc > cc
}

// validateImportPayload 校验导入文件（只读，不写盘；调用方先调它再拿写锁）。
func (s *Server) validateImportPayload(p importPayload) *importFailure {
	if versionNewer(p.Version, Version) {
		return &importFailure{400, "这份备份来自新版面板 v" + strings.TrimSpace(strings.TrimPrefix(p.Version, "v")) + "，请先把目标面板升级到该版本或更高再恢复"}
	}
	if rc := parseRelayConf([]byte(p.RelayConf)); len(rc.Landings) == 0 && !strings.Contains(p.RelayConf, "LANDING=") {
		return &importFailure{400, "relay_conf 里没有落地"}
	}
	if err := validateConfigToml([]byte(p.ConfigToml)); err != nil {
		return &importFailure{400, "config_toml 校验失败：" + err.Error()}
	}
	return nil
}

// applyImportPayload 导入/恢复的共用落地逻辑（调用方须先拿 op 锁）：
// 先解迁移信封（口令错整单失败、不写盘）→ 备份当前 → 写 relay/config/state
// → 恢复流量库与订阅用户（文件里有才走）→ 恢复面板设置与迁移信封
// → 清孤儿按人段、按限流重建按人转发 → 恢复备份排程 → regenProxies
// → 重启 realm → 可选端口校验。
// 写盘前的硬失败返回 *importFailure；写盘后重启/校验失败只返回 warn
// （配置已生效），调用方按 200 + errResp 处理。成功时记审计。
func (s *Server) applyImportPayload(p importPayload, o importApplyOpts) (warn string, err *importFailure) {
	// v1.3.29：先解迁移信封再动任何文件——口令错直接整体失败，
	// 不写盘、不拍恢复前快照。没信封时返回 nil，照旧流程走。
	mig, ferr := s.decryptMigrationEnvelope(p, o.migrationPassphrase)
	if ferr != nil {
		return "", ferr
	}
	// v1.4.28：先恢复令牌密钥，再核对订阅令牌成对性——成对校验要解密
	// 备份密文，跨机恢复必须用备份里的密钥解，不能用本机旧密钥。密钥
	// 写盘在下面迁移信封段还会再做一次（同值，幂等），这里提前是为了
	// 让 SubUsers／独立合并订阅恢复循环里的 tokenPairMatches 能解开。
	if mig != nil && mig.SubTokenKey != "" {
		if kb, err := base64.StdEncoding.DecodeString(strings.TrimSpace(mig.SubTokenKey)); err == nil && len(kb) == 32 {
			if err := writeFileAtomic(filepath.Join(s.env.PanelHome, subTokenKeyFile), kb, 0o600); err == nil {
				s.subKeyMu.Lock()
				s.subKey = append([]byte(nil), kb...)
				s.subKeyMu.Unlock()
			}
		}
	}
	_, _ = s.backupNow(o.preBackupLabel, "realm")
	if err := s.writeRelayConfAtomic([]byte(p.RelayConf)); err != nil {
		return "", &importFailure{500, "写入 relay.conf 失败：" + err.Error()}
	}
	if err := s.writeConfigTomlAtomic([]byte(p.ConfigToml)); err != nil {
		return "", &importFailure{500, "写入 config.toml 失败：" + err.Error()}
	}
	if len(p.State) > 0 {
		var st PanelState
		if json.Unmarshal(p.State, &st) == nil {
			s.stateMu.Lock()
			s.state = st
			if s.state.Landings == nil {
				s.state.Landings = map[string]*LandingExt{}
			}
			s.stateMu.Unlock()
			_ = s.saveState()
		}
	}
	// 流量库：快照整体写回，采样基数清掉（下次采样重记基数，不把恢复前
	// 的旧基数算成一笔增量，避免恢复后流量突然暴涨）。
	if len(p.Traffic) > 0 {
		var td map[string]*landingTraffic
		if json.Unmarshal(p.Traffic, &td) == nil {
			for _, lt := range td {
				if lt != nil {
					lt.LastCounters = nil
				}
			}
			if b, err := json.MarshalIndent(td, "", "  "); err == nil {
				_ = writeFileAtomic(filepath.Join(s.env.PanelHome, "traffic.json"), b, 0o600)
				s.traffic.mu.Lock()
				s.traffic.load()
				s.traffic.mu.Unlock()
			}
		}
	}
	// 每订阅用量（v1.3.29）：整体写回，采样基数清零（与 traffic.json
	// 同款做法：LastCounters 置 nil，下次采样重记基数，避免恢复后
	// 流量突然暴涨；get/addDelta 里有 nil 重建保护）。
	if len(p.UserTraffic) > 0 {
		var ut map[string]*userTrafficRec
		if json.Unmarshal(p.UserTraffic, &ut) == nil {
			for _, rec := range ut {
				if rec != nil {
					rec.LastCounters = nil
				}
			}
			if b, err := json.MarshalIndent(ut, "", "  "); err == nil {
				_ = writeFileAtomic(filepath.Join(s.env.PanelHome, "user_traffic.json"), b, 0o600)
				s.userTraffic.mu.Lock()
				s.userTraffic.load()
				s.userTraffic.mu.Unlock()
			}
		}
	}
	// 推送去重表（v1.3.30）：整体写回并重载；老备份没有这一项时不动。
	if len(p.NodePushSeen) > 0 {
		var seen map[string]int64
		if json.Unmarshal(p.NodePushSeen, &seen) == nil {
			if b, err := json.MarshalIndent(seen, "", "  "); err == nil {
				_ = writeFileAtomic(filepath.Join(s.env.PanelHome, "node_push_seen.json"), b, 0o600)
				s.nodePushSeen.mu.Lock()
				s.nodePushSeen.load()
				s.nodePushSeen.mu.Unlock()
			}
		}
	}
	// 流量窗口去重表（v1.4.70，审计缺口 8）：整体写回并重载；老备份没有
	// 这一项时不动。
	if len(p.NodeTrafficSeen) > 0 {
		var seen map[string]int64
		if json.Unmarshal(p.NodeTrafficSeen, &seen) == nil {
			if b, err := json.MarshalIndent(seen, "", "  "); err == nil {
				_ = writeFileAtomic(filepath.Join(s.env.PanelHome, "node_traffic_seen.json"), b, 0o600)
				s.nodeTrafficSeen.mu.Lock()
				s.nodeTrafficSeen.load()
				s.nodeTrafficSeen.mu.Unlock()
			}
		}
	}
	// 每日流量历史（v1.4.84）：整体写回并重载；老备份没有这一项时不动。
	// RelayLast 基线清掉（与 user_traffic.json 的 LastCounters 同款口径：
	// 恢复后计数器可能已重建，旧基线会让第一轮采样少计；清掉后首轮按 0
	// 起算，最多一轮的量按建链以来全算，与 addDeltaScaled 同款）。
	if len(p.TrafficDaily) > 0 {
		var daily trafficDailyData
		if json.Unmarshal(p.TrafficDaily, &daily) == nil {
			daily.RelayLast = map[string][2]int64{}
			if b, err := json.MarshalIndent(daily, "", "  "); err == nil {
				_ = writeFileAtomic(filepath.Join(s.env.PanelHome, "traffic_daily.json"), b, 0o600)
				s.trafficDaily.mu.Lock()
				s.trafficDaily.load()
				s.trafficDaily.mu.Unlock()
			}
		}
	}
	// 订阅转换分发记录与生成的订阅 blob（v1.4.85）：整体写回并重载；
	// 老备份没有这一项时不动（记录为空，之前分出去的链接同时失效）。
	if len(p.SubConvertRecords) > 0 {
		var sc scStoreData
		if json.Unmarshal(p.SubConvertRecords, &sc) == nil {
			if sc.Blobs == nil {
				sc.Blobs = map[string]scBlob{}
			}
			if b, err := json.MarshalIndent(sc, "", "  "); err == nil {
				_ = writeFileAtomic(filepath.Join(s.env.PanelHome, "subconvert_records.json"), b, 0o600)
				s.subConvert.mu.Lock()
				s.subConvert.load()
				s.subConvert.mu.Unlock()
			}
		}
	}
	// 后端节点库（v1.4.46）：nodes.json 整体写回并重载；老备份没有
	// 这一项时不动。先校验形状（解析不成节点库就不写，免得坏文件把
	// 节点库顶掉）；写回后内存里的节点库立即重载，恢复完不用重启。
	if len(p.BackendNodes) > 0 {
		var nb nodeBackendStoreData
		if json.Unmarshal(p.BackendNodes, &nb) == nil {
			if b, err := json.MarshalIndent(nb, "", "  "); err == nil {
				_ = writeFileAtomic(s.nodes.path, b, 0o600)
				s.nodes.mu.Lock()
				s.nodes.load()
				s.nodes.mu.Unlock()
				o.addNote("后端节点（nodes.json）已恢复")
			}
		}
	}
	// 分组（v1.3.26）：备份里有分组就整体恢复（老备份没有这一项时不动）；
	// 成员的 GroupID 在下面恢复订阅用户/合并订阅时一起带回来，恢复完再
	// 核对指向（指向的分组不在备份里就清掉，恢复为自己勾选）。
	var groupWarns []string
	var tokenWarn string
	cfgChanged := false
	if p.SubGroups != nil {
		s.cfg.SubGroups = p.SubGroups
		cfgChanged = true
	}
	// 集中用户（v1.4.70，审计缺口 9）：备份里有就整体恢复（老备份没有这
	// 一项时不动，靠每 2 分钟的集中同步兜底重补）；过期数据无妨，同步会
	// 按落地全量替换纠正。
	if p.CentralUsers != nil {
		s.cfg.CentralUsers = p.CentralUsers
		cfgChanged = true
	}
	// 公告（v1.4.29）：备份里有公告就整体恢复（老备份没有这一项时不动，
	// 与 sub_groups 同款口径）；恢复时不校验内容（备份是本面板自己导出的）。
	if p.Announcements != nil {
		s.cfg.Announcements = p.Announcements
		cfgChanged = true
	}
	// 远程配置（v1.4.29）：备份里有就整体恢复（老备份没有这一项时不动，
	// 与 announcements 同款口径）；恢复时不校验内容（备份是本面板自己
	// 导出的，发布时已校验过形状）。
	if p.ClientConfigJSON != nil {
		s.cfg.ClientConfigJSON = *p.ClientConfigJSON
		cfgChanged = true
	}
	// 套餐档位（v1.4.27）：快照整体替换；档位关联的分组在备份里没有
	// 时清掉该档位的分组（只影响档位默认值，不删用户、不删链接）。
	if p.Plans != nil {
		plans := make([]Plan, 0, len(p.Plans))
		for _, bp := range p.Plans {
			pl := Plan{ID: bp.ID, Name: bp.Name, GroupID: bp.GroupID,
				TrafficLimitBytes: bp.TrafficLimitBytes, TrafficLimitMode: bp.TrafficLimitMode,
				ResetMode: bp.ResetMode, ResetDay: bp.ResetDay, ExpiresDays: bp.ExpiresDays,
				Mode: bp.Mode, Note: bp.Note, CreatedAt: bp.CreatedAt}
			if pl.GroupID != "" && s.findSubGroup(pl.GroupID) == nil {
				groupWarns = append(groupWarns, "套餐档位「"+pl.Name+"」的分组在备份里没有，已清除档位的分组")
				pl.GroupID = ""
			}
			plans = append(plans, pl)
		}
		s.cfg.Plans = plans
		cfgChanged = true
	}
	// 订阅用户：快照整体替换；v1.3.29：到期与限流字段全量带回（不再变
	// 永久/不限流）。令牌：同机恢复（本机已有该 ID）优先本机现有哈希与
	// 密文（备份后轮换过的令牌不被旧备份顶掉）；跨机（本机无此 ID）只有
	// 在迁移信封已解开（mig != nil，即备份时设了口令、本次口令也对）
	// 时才用备份里的 token_hash/token_enc，旧链接继续可用；没信封的
	// 备份正文里本就不应含令牌（sanitize 脱敏），这里再兜一道：没解开
	// 信封就以空哈希插入，须经“轮换”重新生成令牌。备份快照里没有的
	// 用户会被移除（快照语义）。
	tokenRestored, tokenEmpty := 0, 0
	if p.SubUsers != nil {
		keepHash := map[string]string{}
		keepEnc := map[string]string{}
		keepPassword := map[string]string{}
		for _, u := range s.cfg.SubUsers {
			if u.TokenHash != "" {
				keepHash[u.ID] = u.TokenHash
			}
			if u.TokenEnc != "" {
				keepEnc[u.ID] = u.TokenEnc
			}
			if u.PasswordHash != "" {
				keepPassword[u.ID] = u.PasswordHash
			}
		}
		users := make([]SubUser, 0, len(p.SubUsers))
		for _, bu := range p.SubUsers {
			u := SubUser{ID: bu.ID, Name: bu.Name, Note: bu.Note, CreatedAt: bu.CreatedAt, Selection: bu.Selection, Mode: bu.Mode, GroupID: bu.GroupID,
				ExpiresAt: bu.ExpiresAt, TrafficLimitBytes: bu.TrafficLimitBytes, TrafficLimitMode: bu.TrafficLimitMode,
				ResetMode: bu.ResetMode, ResetDay: bu.ResetDay, NextResetAt: bu.NextResetAt, LastResetAt: bu.LastResetAt,
				TrafficWarned80: bu.TrafficWarned80, TrafficWarned100: bu.TrafficWarned100, Disabled: bu.Disabled, DisabledReason: bu.DisabledReason,
				NodeUUIDs: bu.NodeUUIDs, PlanID: bu.PlanID, Username: bu.Username, LinkMode: bu.LinkMode}
			// v1.4.28：哈希与密文按“对”取，绝不分开混配（本机哈希＋备份
			// 密文拼出来的对校验不过，卡片链接 404）。本机对完整时优先
			// 本机对（备份后轮换过的令牌不被旧备份顶掉）；本机只有单边时，
			// 只接受解密校验通过的另一边（令牌没轮换过时本机哈希能对上
			// 备份密文），校验不过就只留本机单边（哈希还在，旧令牌拉取
			// 仍通；卡片显示走 legacy 提示，须轮换重发）；本机两边都
			// 没有时才用备份对（须 mig 已解开），并计 tokenRestored。
			localH, hasLocalH := keepHash[bu.ID]
			localE, hasLocalE := keepEnc[bu.ID]
			switch {
			case hasLocalH && hasLocalE:
				u.TokenHash, u.TokenEnc = localH, localE
			case hasLocalH:
				u.TokenHash = localH
				if mig != nil && bu.TokenEnc != "" && s.tokenPairMatches(localH, bu.TokenEnc) {
					u.TokenEnc = bu.TokenEnc
				}
			case hasLocalE:
				u.TokenEnc = localE
				if mig != nil && bu.TokenHash != "" && s.tokenPairMatches(bu.TokenHash, localE) {
					u.TokenHash = bu.TokenHash
				}
			case mig != nil && bu.TokenHash != "" && bu.TokenEnc != "":
				u.TokenHash, u.TokenEnc = bu.TokenHash, bu.TokenEnc
				tokenRestored++
			case mig != nil && bu.TokenHash != "":
				// 备份只有哈希没有密文：单留哈希（旧令牌拉取仍通，卡片
				// 显示走 legacy 提示）；单边不存在混配问题。
				u.TokenHash = bu.TokenHash
			case mig != nil && bu.TokenEnc != "":
				// 备份只有密文没有哈希：单留密文（与旧行为一致）。
				u.TokenEnc = bu.TokenEnc
			}
			// 登录密码哈希（v1.4.27）：同机恢复优先本机现有哈希；跨机
			// 只有迁移信封已解开时才用备份里的；都没拿到时该用户须重设
			// 密码才能登录（备份里没口令时正文里本就不含它）。
			if h, ok := keepPassword[bu.ID]; ok {
				u.PasswordHash = h
			} else if mig != nil && bu.PasswordHash != "" {
				u.PasswordHash = bu.PasswordHash
			}
			if u.TokenHash == "" {
				tokenEmpty++
			}
			users = append(users, u)
		}
		s.cfg.SubUsers = users
		cfgChanged = true
	}
	if p.IndMergedSubs != nil {
		keepHash := map[string]string{}
		keepEnc := map[string]string{}
		for _, m := range s.cfg.IndependentMergedSubs {
			if m.TokenHash != "" {
				keepHash[m.ID] = m.TokenHash
			}
			if m.TokenEnc != "" {
				keepEnc[m.ID] = m.TokenEnc
			}
		}
		subs := make([]IndependentMergedSub, 0, len(p.IndMergedSubs))
		for _, bm := range p.IndMergedSubs {
			m := IndependentMergedSub{ID: bm.ID, Name: bm.Name, CreatedAt: bm.CreatedAt, Selection: bm.Selection, Mode: bm.Mode,
				ExpiresAt: bm.ExpiresAt, TrafficLimitBytes: bm.TrafficLimitBytes, TrafficLimitMode: bm.TrafficLimitMode,
				ResetMode: bm.ResetMode, ResetDay: bm.ResetDay, NextResetAt: bm.NextResetAt, LastResetAt: bm.LastResetAt,
				TrafficWarned80: bm.TrafficWarned80, TrafficWarned100: bm.TrafficWarned100, Disabled: bm.Disabled, DisabledReason: bm.DisabledReason,
				NodeUUIDs: bm.NodeUUIDs, BackendScope: bm.BackendScope, BackendTargets: bm.BackendTargets}
			// v1.4.28：与旧合并订阅同款按“对”取（见上），绝不把本机哈希与
			// 备份密文分开混配；成对校验用同一密钥文件与机制。
			localH, hasLocalH := keepHash[bm.ID]
			localE, hasLocalE := keepEnc[bm.ID]
			switch {
			case hasLocalH && hasLocalE:
				m.TokenHash, m.TokenEnc = localH, localE
			case hasLocalH:
				m.TokenHash = localH
				if mig != nil && bm.TokenEnc != "" && s.tokenPairMatches(localH, bm.TokenEnc) {
					m.TokenEnc = bm.TokenEnc
				}
			case hasLocalE:
				m.TokenEnc = localE
				if mig != nil && bm.TokenHash != "" && s.tokenPairMatches(bm.TokenHash, localE) {
					m.TokenHash = bm.TokenHash
				}
			case mig != nil && bm.TokenHash != "" && bm.TokenEnc != "":
				m.TokenHash, m.TokenEnc = bm.TokenHash, bm.TokenEnc
				tokenRestored++
			case mig != nil && bm.TokenHash != "":
				m.TokenHash = bm.TokenHash
			case mig != nil && bm.TokenEnc != "":
				m.TokenEnc = bm.TokenEnc
			}
			if m.TokenHash == "" {
				tokenEmpty++
			}
			subs = append(subs, m)
		}
		s.cfg.IndependentMergedSubs = subs
		cfgChanged = true
	}
	if tokenRestored > 0 {
		o.addNote(fmt.Sprintf("订阅令牌已随备份恢复 %d 条，旧链接继续可用", tokenRestored))
	}
	if tokenEmpty > 0 {
		tokenWarn = fmt.Sprintf("备份里没有令牌，%d 条订阅的旧链接已失效，请逐个轮换后重新发链接", tokenEmpty)
	}
	// 分组指向核对（v1.3.26）：成员的 GroupID 指向的分组不在恢复后的分组
	// 列表里时，清掉该成员的分组（恢复为自己勾选），并在导入结果里写明。
	// 档位指向核对（v1.4.27）：同理，PlanID 指向的档位不在恢复后的档位
	// 列表里时清掉该用户的档位（只清档位挂接，不动限流/到期现值）。
	if p.SubGroups != nil || p.SubUsers != nil || p.Plans != nil {
		for i := range s.cfg.SubUsers {
			if s.cfg.SubUsers[i].PlanID != "" && s.findPlan(s.cfg.SubUsers[i].PlanID) == nil {
				groupWarns = append(groupWarns, "订阅用户「"+s.cfg.SubUsers[i].Name+"」的套餐档位在备份里没有，已取消档位")
				s.cfg.SubUsers[i].PlanID = ""
				cfgChanged = true
			}
			if s.cfg.SubUsers[i].GroupID != "" && s.findSubGroup(s.cfg.SubUsers[i].GroupID) == nil {
				groupWarns = append(groupWarns, "订阅用户「"+s.cfg.SubUsers[i].Name+"」的分组在备份里没有，已恢复为自己勾选")
				s.cfg.SubUsers[i].GroupID = ""
				cfgChanged = true
			}
		}
	}
	// 面板设置（v1.3.29）：白名单里的非敏感字段，文件里有才恢复，没有不动；
	// 敏感字段（密码哈希、TOTP、Telegram/Cloudflare Token、远程面板明文令牌、
	// 远程备份密钥）不走这里，走下面的迁移信封。
	if pc := p.PanelConfig; pc != nil {
		if pc.Username != nil {
			s.cfg.Username = *pc.Username
			cfgChanged = true
		}
		if pc.Port != nil {
			s.cfg.Port = *pc.Port
			cfgChanged = true
			o.addNote("面板端口已恢复，重启面板后生效")
		}
		if pc.HTTPSEnabled != nil {
			s.cfg.HTTPSEnabled = *pc.HTTPSEnabled
			cfgChanged = true
			o.addNote("面板 HTTPS 设置已恢复，重启面板后生效")
		}
		if pc.HTTPSDomain != nil {
			s.cfg.HTTPSDomain = *pc.HTTPSDomain
			cfgChanged = true
		}
		if pc.IPWhitelist != nil {
			s.cfg.IPWhitelist = pc.IPWhitelist
			cfgChanged = true
		}
		if pc.Telegram != nil {
			if pc.Telegram.Enabled != nil {
				s.cfg.Telegram.Enabled = *pc.Telegram.Enabled
				cfgChanged = true
			}
			if pc.Telegram.ChatID != nil {
				s.cfg.Telegram.ChatID = *pc.Telegram.ChatID
				cfgChanged = true
			}
		}
		if pc.Monitor != nil {
			s.cfg.Monitor = *pc.Monitor
			cfgChanged = true
		}
		if pc.Latency != nil {
			s.cfg.Latency = *pc.Latency
			cfgChanged = true
		}
		if pc.PanelName != nil {
			s.cfg.PanelName = *pc.PanelName
			cfgChanged = true
		}
		if pc.LoginNotice != nil {
			s.cfg.LoginNotice = *pc.LoginNotice
			cfgChanged = true
		}
		if pc.LoginSignature != nil {
			s.cfg.LoginSignature = *pc.LoginSignature
			cfgChanged = true
		}
		if pc.SubPath != nil {
			s.cfg.SubPath = *pc.SubPath
			cfgChanged = true
			o.addNote(fmt.Sprintf("订阅路径已恢复为 /%s（以备份为准），旧路径链接以此为准", strings.Trim(*pc.SubPath, "/")))
		}
		if pc.SubPublicDomain != nil {
			s.cfg.SubPublicDomain = *pc.SubPublicDomain
			cfgChanged = true
		}
		if pc.SubFileName != nil {
			s.cfg.SubFileName = *pc.SubFileName
			cfgChanged = true
		}
		if pc.WorkerOrigin != nil {
			s.cfg.WorkerOrigin = *pc.WorkerOrigin
			cfgChanged = true
		}
		if pc.ManagerOnly != nil {
			s.cfg.ManagerOnly = *pc.ManagerOnly
			cfgChanged = true
		}
		if pc.LoginAlert != nil {
			s.cfg.LoginAlert = *pc.LoginAlert
			cfgChanged = true
		}
		// v1.4.70：中转倍率随备份恢复（审计缺口 6）。
		if pc.RelayMultiplier != nil {
			s.cfg.RelayMultiplier = *pc.RelayMultiplier
			cfgChanged = true
		}
		// v1.4.70：目标 agent 版本随备份恢复（审计缺口 7）。
		if pc.TargetAgentVersion != nil {
			s.cfg.TargetAgentVersion = *pc.TargetAgentVersion
			cfgChanged = true
		}
		if pc.TargetAgentAssets != nil {
			s.cfg.TargetAgentAssets = pc.TargetAgentAssets
			cfgChanged = true
		}
		// v1.4.73：OSS 更新同步只恢复非敏感字段，SecretKey 不进备份，
		// 恢复后需在设置页重填。
		if pc.UpdateOSS != nil {
			if pc.UpdateOSS.Enabled != nil {
				s.cfg.UpdateOSS.Enabled = *pc.UpdateOSS.Enabled
				cfgChanged = true
			}
			if pc.UpdateOSS.Region != nil {
				s.cfg.UpdateOSS.Region = *pc.UpdateOSS.Region
				cfgChanged = true
			}
			if pc.UpdateOSS.Bucket != nil {
				s.cfg.UpdateOSS.Bucket = *pc.UpdateOSS.Bucket
				cfgChanged = true
			}
			if pc.UpdateOSS.AccessKey != nil {
				s.cfg.UpdateOSS.AccessKey = *pc.UpdateOSS.AccessKey
				cfgChanged = true
			}
			if pc.UpdateOSS.SourceURL != nil {
				s.cfg.UpdateOSS.SourceURL = *pc.UpdateOSS.SourceURL
				cfgChanged = true
			}
			o.addNote("OSS 同步配置已恢复（SecretKey 未进备份，请到设置页重填）")
		}
		// v1.4.77：端口跳跃全局默认段随备份恢复（1.4.76 的缺口）。
		if pc.HopPorts != nil {
			if _, _, em := parseHopPorts(*pc.HopPorts); em == "" {
				s.cfg.HopPorts = *pc.HopPorts
				cfgChanged = true
			} else {
				o.addNote("端口跳跃默认段没恢复：备份里的值不对（" + em + "），仍用当前值")
			}
		}
		// v1.4.77：内存看门狗设置随备份恢复（1.4.75 的缺口）。
		if pc.Watchdog != nil {
			w := *pc.Watchdog
			if w.ThresholdPercent >= 10 && w.ThresholdPercent <= 90 && w.Consecutive >= 1 && w.Consecutive <= 10 {
				s.cfg.Watchdog = w
				cfgChanged = true
			} else {
				o.addNote("内存看门狗设置没恢复：备份里的值超出范围（百分比 10–90、次数 1–10），仍用当前值")
			}
		}
		if pc.Backup != nil {
			nb := *pc.Backup
			nb.applyDefaults()
			if err := nb.validate(); err == nil {
				s.cfg.Backup = nb
				cfgChanged = true
			}
		}
	}
	// （v1.4.58：备份文件里残留的 sub_token 键忽略，不再恢复通用订阅令牌。）
	// 按人转发与端口段（v1.3.29）：随备份恢复，恢复后按订阅逐条核对。
	if p.UserForwards != nil {
		s.cfg.UserForwards = p.UserForwards
		cfgChanged = true
	}
	if p.UserPortStart > 0 {
		s.cfg.UserPortStart = p.UserPortStart
		cfgChanged = true
	}
	if p.UserPortEnd > 0 {
		s.cfg.UserPortEnd = p.UserPortEnd
		cfgChanged = true
	}
	// nodes.txt（v1.3.29）：写回 KIT_DIR，订阅链接本源随之回来，
	// 手动 twin 分组不再永久丢失。
	if strings.TrimSpace(p.NodesTxt) != "" {
		if err := writeFileAtomic(s.nodesFilePath(), []byte(p.NodesTxt), 0o644); err == nil {
			o.addNote("订阅链接本源 nodes.txt 已恢复")
		}
	}
	// Logo（v1.3.29）：文件写回 PANEL_HOME/logo（600），MIME 记回配置。
	if strings.TrimSpace(p.LogoB64) != "" {
		if raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(p.LogoB64)); err == nil && len(raw) > 0 && len(raw) <= logoMaxBytes {
			if err := writeFileAtomic(s.logoPath(), raw, 0o600); err == nil {
				s.cfg.LogoMime = p.LogoMime
				if s.cfg.LogoMime == "" {
					s.cfg.LogoMime = http.DetectContentType(raw)
				}
				cfgChanged = true
			}
		}
	}
	// 面板证书（v1.3.29）：cert.pem/key.pem 写回 certs/；acme-key.pem
	// 不备份，续签时重建。格式不对（不是 PEM）时跳过，不写坏文件。
	if strings.TrimSpace(p.CertPem) != "" && strings.TrimSpace(p.CertKeyPem) != "" {
		if strings.Contains(p.CertPem, "BEGIN CERTIFICATE") && strings.Contains(p.CertKeyPem, "BEGIN") {
			_ = os.MkdirAll(filepath.Join(s.env.PanelHome, "certs"), 0o700)
			if err := writeFileAtomic(filepath.Join(s.env.PanelHome, "certs", "cert.pem"), []byte(p.CertPem), 0o644); err == nil {
				if err := writeFileAtomic(filepath.Join(s.env.PanelHome, "certs", "key.pem"), []byte(p.CertKeyPem), 0o600); err == nil {
					o.addNote("面板证书已随备份恢复")
				}
			}
		}
	}
	// 节点证书（v1.4.70，审计缺口 3）：成对写回 certs/node-<ref>.crt/.key
	// （600）；内容不是 PEM 或 ref 非法时跳过，不写坏文件；老备份没有这
	// 一项时不动。
	if len(p.NodeCerts) > 0 {
		_ = os.MkdirAll(filepath.Join(s.env.PanelHome, "certs"), 0o700)
		restored := 0
		for _, nc := range p.NodeCerts {
			if nc.Ref <= 0 {
				continue
			}
			if !strings.Contains(nc.Crt, "BEGIN CERTIFICATE") || !strings.Contains(nc.Key, "BEGIN") {
				continue
			}
			crtPath, keyPath := s.nodes.nodeCertFilePaths(nc.Ref)
			if err := writeFileAtomic(crtPath, []byte(nc.Crt), 0o600); err != nil {
				continue
			}
			if err := writeFileAtomic(keyPath, []byte(nc.Key), 0o600); err != nil {
				continue
			}
			restored++
		}
		if restored > 0 {
			o.addNote(fmt.Sprintf("节点证书已随备份恢复 %d 张", restored))
		}
	}
	// 迁移信封（v1.3.29）：已在函数开头解开（口令错整单失败）；这里才
	// 写盘。sub_token.key 写盘后要清掉内存里的缓存密钥，否则后续
	// encrypt/decrypt 还用旧缓存，恢复回来的密文解不开。
	if mig != nil {
		if mig.SubTokenKey != "" {
			if kb, err := base64.StdEncoding.DecodeString(strings.TrimSpace(mig.SubTokenKey)); err == nil && len(kb) == 32 {
				if err := writeFileAtomic(filepath.Join(s.env.PanelHome, subTokenKeyFile), kb, 0o600); err == nil {
					s.subKeyMu.Lock()
					s.subKey = append([]byte(nil), kb...)
					s.subKeyMu.Unlock()
				}
			}
		}
		if mig.PasswordHash != "" {
			s.cfg.PasswordHash = mig.PasswordHash
			cfgChanged = true
		}
		if mig.TOTPSecret != "" {
			s.cfg.TOTPSecret = mig.TOTPSecret
			cfgChanged = true
		}
		if mig.TOTPBackupCodes != nil {
			s.cfg.TOTPBackupCodes = mig.TOTPBackupCodes
			cfgChanged = true
		}
		// v1.4.70：TOTP 开关随信封恢复（信封里有才动，老信封没这字段时不动）。
		if mig.TOTPEnabled != nil {
			s.cfg.TOTPEnabled = *mig.TOTPEnabled
			cfgChanged = true
		}
		if mig.TelegramBotToken != "" {
			s.cfg.Telegram.BotToken = mig.TelegramBotToken
			cfgChanged = true
		}
		if mig.CloudflareToken != "" {
			s.cfg.CloudflareToken = mig.CloudflareToken
			cfgChanged = true
		}
		// v1.4.70：DNS-01 服务商凭证随信封恢复（只写非空字段，见 applyTo）。
		if mig.DNSCredentials.applyTo(&s.cfg) {
			cfgChanged = true
		}
		if mig.Remotes != nil {
			s.cfg.Remotes = mig.Remotes
			cfgChanged = true
		}
		if mig.RemoteTokenHash != "" {
			s.cfg.RemoteTokenHash = mig.RemoteTokenHash
			cfgChanged = true
		}
		if mig.RemoteBackup.PassphraseSet {
			s.cfg.RemoteBackup = mig.RemoteBackup
			cfgChanged = true
		}
		o.addNote("迁移信封已恢复：登录密码、TOTP、Telegram/Cloudflare 令牌、DNS 服务商凭证、集中管理登记与异地备份配置已随备份恢复")
	}
	if cfgChanged {
		_ = s.saveConfig()
	}
	// 按人转发对齐（v1.3.29）：先清掉 config.toml 里恢复出来的无主按人段
	// （applyUserForwards/reconcile 都删不掉它们），再按恢复后的订阅限流
	// 重建合法段；没有限流订阅时只清孤儿、不新建。
	if p.UserForwards != nil || p.SubUsers != nil || p.IndMergedSubs != nil {
		if n := s.removeOrphanUserEndpoints(); n > 0 {
			o.addNote(fmt.Sprintf("已清理 %d 个无主按人转发段", n))
		}
		s.reconcileAllUserForwards()
	}
	_ = s.regenProxies()
	// 分组指向核对与令牌缺失的结果都带回给调用方（导入已生效，只是提醒）。
	groupWarn := strings.Join(groupWarns, "；")
	allWarn := groupWarn
	if tokenWarn != "" {
		if allWarn != "" {
			allWarn += "；"
		}
		allWarn += tokenWarn
	}
	if err := s.restartRealm(); err != nil {
		w := o.restartWarnPrefix + err.Error()
		if allWarn != "" {
			w += "；" + allWarn
		}
		return w, nil
	}
	if o.verifyWarnPrefix != "" {
		if rc, _, err := s.readRelayConf(); err == nil {
			var ports []PortSpec
			for _, l := range rc.Landings {
				ports = append(ports, l.Ports...)
			}
			if err := verifyPorts(ports); err != nil {
				w := o.verifyWarnPrefix + err.Error()
				if allWarn != "" {
					w += "；" + allWarn
				}
				return w, nil
			}
		}
	}
	// v1.4.28：恢复/导入后自检令牌成对性，失配只写服务端日志（见
	// checkSubTokenPairs），不拦恢复——数据不一致靠轮换修复。
	s.checkSubTokenPairs()
	s.audit(o.user, o.auditAction, "", "成功", o.auditDetail)
	return allWarn, nil
}

// restartForSubPathChange 恢复/导入后订阅路径变了：订阅路由是面板启动时
// 按旧路径注册的（handlers.go 注释：改路径要重启面板），不重启新路径
// 不生效、旧订阅链接 404；与设置页改路径同一做法：先回包，再异步重启
// 自身。路径没变返回 ""（不用重启）；变了返回写进恢复结果里的提示。
// 只在 applyImportPayload 成功后由调用方调（失败时配置没动，不重启）。
func (s *Server) restartForSubPathChange(oldPath string) string {
	if s.subPath() == oldPath {
		return ""
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		restartPanelFunc(s.env)
	}()
	return "订阅路径已恢复为 /" + s.subPath() + "，面板正在重启，重启后旧订阅链接生效"
}

// ---------- 自动备份设置与定时备份接口 ----------

func (s *Server) handleBackupSettingsGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, okResp(map[string]any{
		"backup": s.cfg.Backup, "last_backup": s.lastScheduledBackup(),
		"count": len(s.listScheduledBackups()),
	}))
}

func (s *Server) handleBackupSettingsPost(w http.ResponseWriter, r *http.Request) {
	// 以当前值为底合并：只发 enabled 时 time/keep 不丢，避免“只关开关”
	// 却被 applyDefaults 误判成从没存过、又把开关复活。
	req := s.cfg.Backup
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, 400, errResp("请求格式不对"))
		return
	}
	req.applyDefaults()
	if err := req.validate(); err != nil {
		writeJSON(w, 400, errResp(err.Error()))
		return
	}
	s.cfg.Backup = req
	if err := s.saveConfig(); err != nil {
		writeJSON(w, 500, errResp("保存失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "修改自动备份设置", "", "成功", fmt.Sprintf("启用=%v 时间=%s 保留=%d 份", req.Enabled, req.Time, req.Keep))
	writeJSON(w, 200, okResp(map[string]any{"backup": s.cfg.Backup}))
}

func (s *Server) handleScheduledBackupsList(w http.ResponseWriter, r *http.Request) {
	list := s.listScheduledBackups()
	if list == nil {
		list = []ScheduledBackupMeta{}
	}
	writeJSON(w, 200, okResp(map[string]any{"backups": list, "last_backup": s.lastScheduledBackup()}))
}

func (s *Server) handleScheduledBackupNow(w http.ResponseWriter, r *http.Request) {
	id, err := s.runScheduledBackup("手动立即备份")
	if err != nil {
		writeJSON(w, 500, errResp("备份失败："+err.Error()))
		return
	}
	s.audit(s.currentUser(r), "立即备份", id, "成功", "定时备份")
	// 手动立即备份也一样传异地（异步，不阻塞返回）。
	s.uploadBackupToRemoteAsync(id)
	writeJSON(w, 200, okResp(map[string]any{"id": id}))
}

// validScheduledBackupID 定时备份 id 是否合法（backup-YYYYMMDD-HHMMSS[-N]）：
// 只放行这种形状，id 进 Content-Disposition 文件名才安全；
// readScheduledBackup 本身只拦 / \ 与 ..，不够。
func validScheduledBackupID(id string) bool {
	if !strings.HasPrefix(id, "backup-") {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(id, "backup-"), "-")
	if len(parts) < 2 || len(parts) > 3 {
		return false
	}
	if len(parts[0]) != 8 || len(parts[1]) != 6 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

// handleScheduledBackupDownload 下载一份定时备份（原样下 JSON 文件；
// v1.4.70，审计缺口 1：之前没有下载入口，完整备份离不开本机）。
func (s *Server) handleScheduledBackupDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validScheduledBackupID(id) {
		writeJSON(w, 404, errResp("没有这份备份"))
		return
	}
	data, err := s.readScheduledBackup(id)
	if err != nil {
		writeJSON(w, 404, errResp("没有这份备份"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="`+id+`.json"`)
	w.WriteHeader(200)
	_, _ = w.Write(data)
}

func (s *Server) handleScheduledBackupRestore(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	data, err := s.readScheduledBackup(id)
	if err != nil {
		writeJSON(w, 404, errResp("没有这份备份"))
		return
	}
	var imp importPayload
	if err := json.Unmarshal(data, &imp); err != nil {
		writeJSON(w, 400, errResp("备份文件格式不对"))
		return
	}
	if ferr := s.validateImportPayload(imp); ferr != nil {
		writeJSON(w, ferr.status, errResp(ferr.msg))
		return
	}
	// v1.3.29：恢复请求体里可带 passphrase（有迁移信封时用它解信封；
	// 没信封时忽略；空体也行，老客户端照旧）。
	var req struct {
		Passphrase string `json:"passphrase"`
	}
	if body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)); err == nil && len(bytes.TrimSpace(body)) > 0 {
		_ = json.Unmarshal(body, &req)
	}
	if !s.tryOpLock(w) {
		return
	}
	defer s.opMu.Unlock()
	oldSubPath := s.subPath()
	var notes []string
	warn, ferr := s.applyImportPayload(imp, importApplyOpts{
		preBackupLabel: "恢复定时备份前自动备份", auditAction: "恢复定时备份",
		auditDetail:       "订阅用户按 ID 保留现有令牌，不在备份里的用户会被移除；有迁移信封时密码/TOTP/令牌密钥随备份恢复",
		restartWarnPrefix: "配置已恢复，但重启 realm 失败：",
		verifyWarnPrefix:  "恢复后端口校验失败：", user: s.currentUser(r),
		migrationPassphrase: req.Passphrase, notes: &notes,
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
	// v1.4.70：warn 只是提醒（配置已写入生效），不翻 ok——与 handleImport
	// 同款修法（审计缺口 10）。
	if warn != "" {
		writeJSON(w, 200, okResp(map[string]any{"notes": notes, "warn": warn}))
		return
	}
	writeJSON(w, 200, okResp(map[string]any{"notes": notes}))
}

func (s *Server) handleScheduledBackupDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.deleteScheduledBackup(id); err != nil {
		writeJSON(w, 404, errResp("没有这份备份"))
		return
	}
	s.audit(s.currentUser(r), "删除定时备份", id, "成功", "")
	writeJSON(w, 200, okResp(nil))
}
