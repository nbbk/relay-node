package main

// ---------- 更新服务器备份目的地：SFTP/SSH 密钥认证 ----------
// 面板作 SFTP 客户端，把加密备份推到更新服务器（复用现有 sshd，不新起
// 服务）。Go 标准库没有 SFTP 客户端；pkg/sftp 要 go 1.23，面板是 go 1.22
// 用不了，所以这里手写一个最小 SFTP v3 客户端——只实现备份要用的几个
// 操作（上传、下载、列目录、删除、建目录、查属性），包格式与状态码按
// draft-ietf-secsh-filexfer-02 第 6 节。传输走 golang.org/x/crypto/ssh
//（v0.33.0，go 1.20 起可用，与面板 go 1.22 兼容；静态编译不受影响，
// 纯 Go 实现）。
//
// 认证：Ed25519 密钥对，私钥存面板 config.json（600 权限），任何接口都
// 不返回它；公钥由管理员一次性加到更新服务器 panel-backup 用户的
// authorized_keys。主机密钥走 TOFU：第一次点“测试连接”时记下服务器主
// 机密钥指纹并存入配置，之后每次连接都校验，不一致就报错（防中间人）。
// 密钥对与主机密钥都只进加密的迁移信封备份，不进备份正文（与 R2／七牛
// 云 SecretKey 同款口径）。

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	sftpVersion = 3

	sftpPacketInit    = 1
	sftpPacketVersion = 2
	sftpPacketOpen    = 3
	sftpPacketClose   = 4
	sftpPacketRead    = 5
	sftpPacketWrite   = 6
	sftpPacketOpendir = 11
	sftpPacketReaddir = 12
	sftpPacketRemove  = 13
	sftpPacketMkdir   = 14
	sftpPacketStat    = 17

	sftpPacketStatus = 101
	sftpPacketHandle = 102
	sftpPacketData   = 103
	sftpPacketName   = 104
	sftpPacketAttrs  = 105
)

const (
	sftpStatusOK               = 0
	sftpStatusEOF              = 1
	sftpStatusNoSuchFile       = 2
	sftpStatusPermissionDenied = 3
	sftpStatusFailure          = 4
)

const (
	sftpAttrSize      = 0x00000001
	sftpAttrUIDGID    = 0x00000002
	sftpAttrPerms     = 0x00000004
	sftpAttrACModTime = 0x00000008
)

const (
	sftpOpenRead  = 0x00000001
	sftpOpenWrite = 0x00000002
	sftpOpenCreat = 0x00000008
	sftpOpenTrunc = 0x00000010
)

// sftpOpTimeout 一次 SFTP 请求的超时（超时后关掉传输层、调用方按网络错重试）。
const sftpOpTimeout = 60 * time.Second

// sftpMaxPacket 单个 SFTP 包上限（读 32KB 分块、目录列表都远小于它）。
const sftpMaxPacket = 1 << 20

// sftpError 服务器回的 STATUS（不是 OK）：code 是 SFTP 状态码。
type sftpError struct {
	Code uint32
	Msg  string
	Op   string
}

func (e *sftpError) Error() string {
	if e.Msg != "" {
		return fmt.Sprintf("SFTP %s失败（状态 %d）：%s", e.Op, e.Code, e.Msg)
	}
	return fmt.Sprintf("SFTP %s失败（状态 %d）", e.Op, e.Code)
}

// sftpRetryable 该不该重试：网络错与未知失败重试；文件不存在、没权限不重试。
func sftpRetryable(err error) bool {
	var se *sftpError
	if errors.As(err, &se) {
		return se.Code != sftpStatusNoSuchFile && se.Code != sftpStatusPermissionDenied
	}
	return true
}

// ---------- 包编解码（测试里的假服务器共用同一套） ----------

func sftpPutUint32(b []byte, v uint32) []byte {
	var tmp [4]byte
	binary.BigEndian.PutUint32(tmp[:], v)
	return append(b, tmp[:]...)
}

func sftpPutUint64(b []byte, v uint64) []byte {
	var tmp [8]byte
	binary.BigEndian.PutUint64(tmp[:], v)
	return append(b, tmp[:]...)
}

func sftpPutString(b []byte, s string) []byte {
	b = sftpPutUint32(b, uint32(len(s)))
	return append(b, s...)
}

func sftpPutBytes(b []byte, p []byte) []byte {
	b = sftpPutUint32(b, uint32(len(p)))
	return append(b, p...)
}

func sftpGetUint32(b []byte) (uint32, []byte, bool) {
	if len(b) < 4 {
		return 0, b, false
	}
	return binary.BigEndian.Uint32(b), b[4:], true
}

func sftpGetUint64(b []byte) (uint64, []byte, bool) {
	if len(b) < 8 {
		return 0, b, false
	}
	return binary.BigEndian.Uint64(b), b[8:], true
}

func sftpGetString(b []byte) (string, []byte, bool) {
	n, rest, ok := sftpGetUint32(b)
	if !ok || uint64(len(rest)) < uint64(n) {
		return "", b, false
	}
	return string(rest[:n]), rest[n:], true
}

// isPrintableASCII 四个字节是否全是可读 ASCII（用于识别服务端回的文本而非 SFTP 包）。
func isPrintableASCII(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return len(b) > 0
}

// sftpReadPacket 从传输层读一个完整包（4 字节长度前缀 + 包体），返回包体
// （不含长度前缀，首字节是类型）。
func sftpReadPacket(r io.Reader) ([]byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n == 0 || n > sftpMaxPacket {
		// 长度字段像可读文本时，基本是服务器回了一句人话而不是 SFTP 包
		// （例如账号 shell 是 nologin、外部 sftp-server 走 shell 被拒，
		// 服务端会回 "This account is currently not available."；
		// 更新服务器上 panel-backup 账号须用 ForceCommand internal-sftp）。
		if isPrintableASCII(hdr[:]) {
			return nil, fmt.Errorf("服务器没返回 SFTP 数据（开头是文本 %q），可能是 SFTP 子系统没开、或账号 shell 不可用", string(hdr[:]))
		}
		return nil, fmt.Errorf("SFTP 包长度不对：%d", n)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return body, nil
}

// sftpWritePacket 写一个完整包（包体首字节是类型）。
func sftpWritePacket(w io.Writer, body []byte) error {
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(body)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(body)
	return err
}

// ---------- 最小 SFTP v3 客户端（一次只发一个请求，串行） ----------

type sftpConn struct {
	rw     io.ReadWriteCloser
	mu     sync.Mutex
	nextID uint32
}

func newSFTPConn(rw io.ReadWriteCloser) *sftpConn {
	return &sftpConn{rw: rw}
}

// init 发 INIT，收 VERSION（服务器版本高于 3 也按 3 用，低了就报错）。
func (c *sftpConn) init() error {
	req := []byte{sftpPacketInit}
	req = sftpPutUint32(req, sftpVersion)
	if err := sftpWritePacket(c.rw, req); err != nil {
		return err
	}
	body, err := sftpReadPacket(c.rw)
	if err != nil {
		return err
	}
	if len(body) < 1 || body[0] != sftpPacketVersion {
		return fmt.Errorf("SFTP 服务器没回 VERSION（类型 %d）", body[0])
	}
	ver, _, ok := sftpGetUint32(body[1:])
	if !ok || ver < sftpVersion {
		return fmt.Errorf("SFTP 版本太低：%d", ver)
	}
	return nil
}

// call 发一个请求、等响应。op 是操作名（只进报错文案）；payload 是请求
// 体（不含类型与 id）；返回响应类型与响应体（不含类型与 id）。
func (c *sftpConn) call(op string, reqType byte, payload []byte) (byte, []byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextID++
	id := c.nextID
	req := []byte{reqType}
	req = sftpPutUint32(req, id)
	req = append(req, payload...)
	done := make(chan struct{})
	var werr error
	go func() {
		werr = sftpWritePacket(c.rw, req)
		close(done)
	}()
	select {
	case <-done:
		if werr != nil {
			return 0, nil, werr
		}
	case <-time.After(sftpOpTimeout):
		_ = c.rw.Close()
		return 0, nil, fmt.Errorf("SFTP %s超时", op)
	}
	type resp struct {
		body []byte
		err  error
	}
	ch := make(chan resp, 1)
	go func() {
		body, err := sftpReadPacket(c.rw)
		ch <- resp{body, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return 0, nil, r.err
		}
		if len(r.body) < 5 || r.body[0] == 0 {
			return 0, nil, fmt.Errorf("SFTP 响应不对")
		}
		rid, rest, ok := sftpGetUint32(r.body[1:])
		if !ok || rid != id {
			return 0, nil, fmt.Errorf("SFTP 响应 id 对不上")
		}
		return r.body[0], rest, nil
	case <-time.After(sftpOpTimeout):
		_ = c.rw.Close()
		return 0, nil, fmt.Errorf("SFTP %s超时", op)
	}
}

// callStatus 发请求、只认 STATUS OK；不是 OK 就按 sftpError 返回。
func (c *sftpConn) callStatus(op string, reqType byte, payload []byte) error {
	typ, body, err := c.call(op, reqType, payload)
	if err != nil {
		return err
	}
	if typ != sftpPacketStatus {
		return fmt.Errorf("SFTP %s没回 STATUS（类型 %d）", op, typ)
	}
	code, rest, ok := sftpGetUint32(body)
	if !ok {
		return fmt.Errorf("SFTP %s的 STATUS 解析失败", op)
	}
	if code == sftpStatusOK {
		return nil
	}
	msg, _, _ := sftpGetString(rest)
	return &sftpError{Code: code, Msg: msg, Op: op}
}

// callHandle 发请求、取 HANDLE。
func (c *sftpConn) callHandle(op string, reqType byte, payload []byte) (string, error) {
	typ, body, err := c.call(op, reqType, payload)
	if err != nil {
		return "", err
	}
	if typ == sftpPacketStatus {
		code, rest, _ := sftpGetUint32(body)
		msg, _, _ := sftpGetString(rest)
		return "", &sftpError{Code: code, Msg: msg, Op: op}
	}
	if typ != sftpPacketHandle {
		return "", fmt.Errorf("SFTP %s没回 HANDLE（类型 %d）", op, typ)
	}
	h, _, ok := sftpGetString(body)
	if !ok {
		return "", fmt.Errorf("SFTP %s的 HANDLE 解析失败", op)
	}
	return h, nil
}

func sftpEmptyAttrs() []byte { return sftpPutUint32(nil, 0) }

// open 打开文件：pflags 见 sftpOpen* 常量。
func (c *sftpConn) open(path string, pflags uint32) (string, error) {
	p := sftpPutString(nil, path)
	p = sftpPutUint32(p, pflags)
	p = append(p, sftpEmptyAttrs()...)
	return c.callHandle("打开文件", sftpPacketOpen, p)
}

func (c *sftpConn) close(handle string) error {
	p := sftpPutString(nil, handle)
	return c.callStatus("关闭文件", sftpPacketClose, p)
}

// writeAll 写满 data（分 32KB 块，带 offset）。
func (c *sftpConn) writeAll(handle string, data []byte) error {
	var off uint64
	for len(data) > 0 {
		n := len(data)
		if n > 32<<10 {
			n = 32 << 10
		}
		p := sftpPutString(nil, handle)
		p = sftpPutUint64(p, off)
		p = sftpPutBytes(p, data[:n])
		if err := c.callStatus("写文件", sftpPacketWrite, p); err != nil {
			return err
		}
		off += uint64(n)
		data = data[n:]
	}
	return nil
}

// readAll 读到 EOF 为止。
func (c *sftpConn) readAll(handle string) ([]byte, error) {
	var out []byte
	var off uint64
	for {
		p := sftpPutString(nil, handle)
		p = sftpPutUint64(p, off)
		p = sftpPutUint32(p, 32<<10)
		typ, body, err := c.call("读文件", sftpPacketRead, p)
		if err != nil {
			return nil, err
		}
		if typ == sftpPacketStatus {
			code, rest, _ := sftpGetUint32(body)
			if code == sftpStatusEOF {
				return out, nil
			}
			msg, _, _ := sftpGetString(rest)
			return nil, &sftpError{Code: code, Msg: msg, Op: "读文件"}
		}
		if typ != sftpPacketData {
			return nil, fmt.Errorf("SFTP 读文件没回 DATA（类型 %d）", typ)
		}
		chunk, _, ok := sftpGetString(body)
		if !ok {
			return nil, fmt.Errorf("SFTP 读文件的 DATA 解析失败")
		}
		if len(chunk) == 0 {
			return out, nil
		}
		out = append(out, chunk...)
		off += uint64(len(chunk))
	}
}

func (c *sftpConn) mkdir(path string) error {
	p := sftpPutString(nil, path)
	p = append(p, sftpEmptyAttrs()...)
	return c.callStatus("建目录", sftpPacketMkdir, p)
}

func (c *sftpConn) remove(path string) error {
	p := sftpPutString(nil, path)
	return c.callStatus("删文件", sftpPacketRemove, p)
}

// sftpDirEntry 目录里的一条：名字、大小、修改时间（秒）。
type sftpDirEntry struct {
	Name    string
	Size    int64
	ModTime int64
}

// readDir 读完整个目录（READDIR 到 EOF 为止），返回条目（不含 . 与 ..）。
func (c *sftpConn) readDir(path string) ([]sftpDirEntry, error) {
	p := sftpPutString(nil, path)
	handle, err := c.callHandle("打开目录", sftpPacketOpendir, p)
	if err != nil {
		return nil, err
	}
	defer func() { _ = c.close(handle) }()
	var out []sftpDirEntry
	for {
		rp := sftpPutString(nil, handle)
		typ, body, err := c.call("读目录", sftpPacketReaddir, rp)
		if err != nil {
			return nil, err
		}
		if typ == sftpPacketStatus {
			code, rest, _ := sftpGetUint32(body)
			if code == sftpStatusEOF {
				return out, nil
			}
			msg, _, _ := sftpGetString(rest)
			return nil, &sftpError{Code: code, Msg: msg, Op: "读目录"}
		}
		if typ != sftpPacketName {
			return nil, fmt.Errorf("SFTP 读目录没回 NAME（类型 %d）", typ)
		}
		count, rest, ok := sftpGetUint32(body)
		if !ok {
			return nil, fmt.Errorf("SFTP 读目录的 NAME 解析失败")
		}
		for i := uint32(0); i < count; i++ {
			var name string
			name, rest, ok = sftpGetString(rest)
			if !ok {
				return nil, fmt.Errorf("SFTP 读目录的条目解析失败")
			}
			// longname 跳过
			if _, rest, ok = sftpGetString(rest); !ok {
				return nil, fmt.Errorf("SFTP 读目录的条目解析失败")
			}
			e := sftpDirEntry{Name: name}
			flags, r2, ok := sftpGetUint32(rest)
			if !ok {
				return nil, fmt.Errorf("SFTP 读目录的属性解析失败")
			}
			rest = r2
			if flags&sftpAttrSize != 0 {
				sz, r3, ok := sftpGetUint64(rest)
				if !ok {
					return nil, fmt.Errorf("SFTP 读目录的属性解析失败")
				}
				e.Size = int64(sz)
				rest = r3
			}
			if flags&sftpAttrUIDGID != 0 {
				if _, r3, ok := sftpGetUint32(rest); !ok {
					return nil, fmt.Errorf("SFTP 读目录的属性解析失败")
				} else {
					rest = r3
				}
				if _, r3, ok := sftpGetUint32(rest); !ok {
					return nil, fmt.Errorf("SFTP 读目录的属性解析失败")
				} else {
					rest = r3
				}
			}
			if flags&sftpAttrPerms != 0 {
				if _, r3, ok := sftpGetUint32(rest); !ok {
					return nil, fmt.Errorf("SFTP 读目录的属性解析失败")
				} else {
					rest = r3
				}
			}
			if flags&sftpAttrACModTime != 0 {
				if _, r3, ok := sftpGetUint32(rest); !ok {
					return nil, fmt.Errorf("SFTP 读目录的属性解析失败")
				} else {
					rest = r3
				}
				mt, r3, ok := sftpGetUint32(rest)
				if !ok {
					return nil, fmt.Errorf("SFTP 读目录的属性解析失败")
				}
				e.ModTime = int64(mt)
				rest = r3
			}
			if name != "." && name != ".." {
				out = append(out, e)
			}
		}
	}
}

// ---------- SFTP 对象存储口子（与 s3Client 同款方法签名） ----------

type sftpStore struct {
	sshClient *ssh.Client
	conn      *sftpConn
	dir       string // 远程目录，不带末尾斜杠
}

func (s *sftpStore) Close() error {
	if s.conn != nil {
		_ = s.conn.rw.Close()
	}
	if s.sshClient != nil {
		return s.sshClient.Close()
	}
	return nil
}

func (s *sftpStore) keyPath(key string) string {
	return strings.TrimSuffix(s.dir, "/") + "/" + key
}

// mkdirAll 逐级建目录（已存在就报错，忽略；最后 OPEN 失败时再报真错）。
func (s *sftpStore) mkdirAll(dir string) {
	parts := strings.Split(strings.Trim(dir, "/"), "/")
	cur := ""
	if strings.HasPrefix(dir, "/") {
		cur = "/"
	}
	for _, p := range parts {
		if p == "" {
			continue
		}
		cur = cur + p
		_ = s.conn.mkdir(cur)
		cur += "/"
	}
}

// PutObject 上传一个对象（备份 .enc 文件）。
func (s *sftpStore) PutObject(ctx context.Context, key string, data []byte) error {
	s.mkdirAll(s.dir)
	h, err := s.conn.open(s.keyPath(key), sftpOpenWrite|sftpOpenCreat|sftpOpenTrunc)
	if err != nil {
		return err
	}
	if err := s.conn.writeAll(h, data); err != nil {
		_ = s.conn.close(h)
		return err
	}
	return s.conn.close(h)
}

// GetObject 下载一个对象。
func (s *sftpStore) GetObject(ctx context.Context, key string) ([]byte, error) {
	h, err := s.conn.open(s.keyPath(key), sftpOpenRead)
	if err != nil {
		return nil, err
	}
	defer func() { _ = s.conn.close(h) }()
	return s.conn.readAll(h)
}

// DeleteObject 删除一个对象。
func (s *sftpStore) DeleteObject(ctx context.Context, key string) error {
	return s.conn.remove(s.keyPath(key))
}

// ListObjects 列出指定前缀的对象（新的在前按 Key 排，与 s3Client 同款）。
func (s *sftpStore) ListObjects(ctx context.Context, prefix string) ([]s3Object, error) {
	entries, err := s.conn.readDir(s.dir)
	if err != nil {
		return nil, err
	}
	out := make([]s3Object, 0, len(entries))
	for _, e := range entries {
		if !strings.HasPrefix(e.Name, prefix) {
			continue
		}
		last := ""
		if e.ModTime > 0 {
			last = time.Unix(e.ModTime, 0).UTC().Format(time.RFC3339)
		}
		out = append(out, s3Object{Key: e.Name, Size: e.Size, LastModified: last})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key > out[j].Key })
	return out, nil
}

// ---------- SSH 连接与主机密钥 TOFU ----------

// parseUpdateServerHostKey 解析存的服务器主机密钥（authorized_keys 一行）。
func parseUpdateServerHostKey(stored string) (ssh.PublicKey, error) {
	stored = strings.TrimSpace(stored)
	if stored == "" {
		return nil, errors.New("还没确认服务器主机密钥，先点“测试连接”")
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(stored))
	if err != nil {
		return nil, errors.New("存的服务器主机密钥不对，请重新点“测试连接”")
	}
	return key, nil
}

// updateServerHostKeyFingerprint 存的主机密钥指纹（设置页回显用）。
func updateServerHostKeyFingerprint(stored string) string {
	key, err := parseUpdateServerHostKey(stored)
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(key)
}

// dialSFTPStore 连更新服务器并打开 SFTP 子系统；返回 store 与观测到的
// 服务器主机密钥（authorized_keys 一行，调用方按 TOFU 处理）：
// storedHostKey 为空 = 首次使用，只记录观测值、不校验；
// 非空则必须一致，否则报错（防中间人）。
func dialSFTPStore(host string, port int, username, privateKeyPEM, storedHostKey string) (*sftpStore, string, error) {
	signer, err := ssh.ParsePrivateKey([]byte(privateKeyPEM))
	if err != nil {
		return nil, "", errors.New("备份密钥对不对，请重新生成密钥对")
	}
	var observed string
	var expected ssh.PublicKey
	if strings.TrimSpace(storedHostKey) != "" {
		expected, err = parseUpdateServerHostKey(storedHostKey)
		if err != nil {
			return nil, "", err
		}
	}
	config := &ssh.ClientConfig{
		User: username,
		Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			observed = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
			if expected == nil {
				return nil
			}
			if bytes.Equal(key.Marshal(), expected.Marshal()) {
				return nil
			}
			return errors.New("服务器主机密钥变了（可能是中间人，也可能是服务器重装），请重新点“测试连接”确认")
		},
		Timeout: 30 * time.Second,
	}
	addr := host + ":" + strconv.Itoa(port)
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return nil, "", fmt.Errorf("连不上更新服务器：%w", err)
	}
	sess, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		return nil, "", err
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		_ = sess.Close()
		_ = client.Close()
		return nil, "", err
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		_ = sess.Close()
		_ = client.Close()
		return nil, "", err
	}
	if err := sess.RequestSubsystem("sftp"); err != nil {
		_ = sess.Close()
		_ = client.Close()
		return nil, "", fmt.Errorf("服务器没开 SFTP 子系统：%w", err)
	}
	rw := &sftpSessionRW{stdin: stdin, stdout: stdout, sess: sess}
	conn := newSFTPConn(rw)
	if err := conn.init(); err != nil {
		_ = rw.Close()
		_ = client.Close()
		return nil, "", err
	}
	return &sftpStore{sshClient: client, conn: conn}, observed, nil
}

// sftpSessionRW 把 ssh 会话的 stdin/stdout 包成 ReadWriteCloser。
type sftpSessionRW struct {
	stdin  io.WriteCloser
	stdout io.Reader
	sess   *ssh.Session
}

func (r *sftpSessionRW) Read(p []byte) (int, error)  { return r.stdout.Read(p) }
func (r *sftpSessionRW) Write(p []byte) (int, error) { return r.stdin.Write(p) }
func (r *sftpSessionRW) Close() error {
	_ = r.stdin.Close()
	return r.sess.Close()
}

// ---------- 密钥对生成 ----------

// generateUpdateServerKeypair 生成一对 Ed25519 密钥：私钥 PEM（PKCS8，
// 存 config.json，绝不返回给前端以外的地方）、公钥 authorized_keys 一行。
func generateUpdateServerKeypair() (privatePEM, publicAuthorized string, err error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	sshPub, err := ssh.NewPublicKey(priv.Public())
	if err != nil {
		return "", "", err
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return "", "", err
	}
	privatePEM = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}))
	publicAuthorized = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub)))
	return privatePEM, publicAuthorized, nil
}
