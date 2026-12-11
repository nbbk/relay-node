package main

// ---------- v1.4.77：异地备份加更新服务器目的地（⑦）＋备份口径补漏＋跳跃段改 21000-30000 ----------

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// TestVersion1477 版本号与 VERSION 文件都是 1.4.103。
func TestVersion1477(t *testing.T) {
	if Version != "1.4.103" {
		t.Fatalf("Version 应为 1.4.103，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.103" {
		t.Fatalf("VERSION 文件应为 1.4.103，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1477 CHANGELOG 有 v1.4.103 一节（置顶，在 v1.4.102 之上），
// 写明 1.4.103 的内容（弹窗选、新建、radio）；v1.4.102 一节仍在下面，仍提七套主题、布局、液态玻璃（历史不动）；v1.4.101 一节仍在下面，仍提 液态玻璃、置顶栏、弹簧（历史不动）；v1.4.98 一节仍在下面，仍提
// 感叹号、说明弹窗、入站编辑（历史不动）；v1.4.97 一节仍在下面，仍提
// 普通、Flow、回填（历史不动）；v1.4.96 一节仍在下面，仍提
// 确认框、下拉、Flow（历史不动）；v1.4.95 一节仍在下面，仍提
// 中转专用、倍率（历史不动）；v1.4.94 一节仍在下面，仍提
// VMess、Content-Disposition（历史不动）；v1.4.93 一节仍在下面，仍提
// 订阅转换、Clash（历史不动）；v1.4.92 一节仍在下面，仍提
// 改名、zhexuexi-panel（历史不动）；v1.4.91 一节仍在下面，仍提
// 到期自动停用、续期（历史不动）；v1.4.90 一节仍在下面，仍提
// 到期、二维码（历史不动）；v1.4.89 一节仍在下面，仍提
// base64、FlClash（历史不动）；v1.4.88 一节仍在下面，仍提
// VMess、中转（历史不动）；v1.4.87 一节仍在下面，仍提
// 检测、生成（历史不动）；v1.4.86 一节仍在下面，仍提
// /sc/、Worker（历史不动）；v1.4.85 一节仍在下面，仍提
// 订阅、转换（历史不动）；v1.4.84 一节仍在下面，仍提
// 流量、看板（历史不动）；v1.4.83 一节仍在下面，仍提
// 成员、分页（历史不动）；v1.4.82 一节仍在下面，仍提
// 中文、输入法（历史不动）；v1.4.81 一节仍在下面，仍提
// 折叠、分页（历史不动）；v1.4.80 一节仍在下面，仍提
// 面板本机无 IPv6、QUIC（历史不动）；v1.4.79 一节仍在下面，仍提
// IPv6 开关、Clash（历史不动）；v1.4.78 一节仍在下面，仍提
// 知识库、“!”、网关弹窗、第三方链接、TUTORIAL（历史不动）；
// v1.4.77 一节仍在下面，仍提 SFTP（历史不动）。
func TestChangelog1477(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.103") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.103 一节")
	}
	if strings.Index(s, "### v1.4.103") > strings.Index(s, "### v1.4.102") {
		t.Fatal("CHANGELOG.md 里 v1.4.103 一节应在 v1.4.102 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.103"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"弹窗选", "新建", "radio"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.103 一节应提到：%s", want)
		}
	}
	// v1.4.102 一节仍在下面，历史内容不动：仍提 七套主题、布局、液态玻璃。
	sec102 := s[strings.Index(s, "### v1.4.102"):]
	if i := strings.Index(sec102[10:], "\n### v"); i >= 0 {
		sec102 = sec102[:10+i]
	}
	for _, want := range []string{"七套主题", "布局", "液态玻璃"} {
		if !strings.Contains(sec102, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.102 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.102") > strings.Index(s, "### v1.4.101") {
		t.Fatal("CHANGELOG.md 里 v1.4.102 一节应在 v1.4.101 之上（历史）")
	}
	// v1.4.101 一节仍在下面，历史内容不动：仍提 液态玻璃、置顶栏、弹簧。
	sec101 := s[strings.Index(s, "### v1.4.101"):]
	if i := strings.Index(sec101[10:], "\n### v"); i >= 0 {
		sec101 = sec101[:10+i]
	}
	for _, want := range []string{"液态玻璃", "置顶栏", "弹簧"} {
		if !strings.Contains(sec101, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.101 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.101") > strings.Index(s, "### v1.4.100") {
		t.Fatal("CHANGELOG.md 里 v1.4.101 一节应在 v1.4.100 之上（历史）")
	}
	// v1.4.100 一节仍在下面，历史内容不动：仍提 C 链接、上游孪生、upstream_twin_of。
	sec100 := s[strings.Index(s, "### v1.4.100"):]
	if i := strings.Index(sec100[10:], "\n### v"); i >= 0 {
		sec100 = sec100[:10+i]
	}
	for _, want := range []string{"C 链接", "上游孪生", "upstream_twin_of"} {
		if !strings.Contains(sec100, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.100 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.100") > strings.Index(s, "### v1.4.99") {
		t.Fatal("CHANGELOG.md 里 v1.4.100 一节应在 v1.4.99 之上（历史）")
	}
	// v1.4.99 一节仍在下面，历史内容不动：仍提 出口 IP 版本、上游能力探测、egress_ip_version。
	sec99 := s[strings.Index(s, "### v1.4.99"):]
	if i := strings.Index(sec99[10:], "\n### v"); i >= 0 {
		sec99 = sec99[:10+i]
	}
	for _, want := range []string{"出口 IP 版本", "上游能力探测", "egress_ip_version"} {
		if !strings.Contains(sec99, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.99 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.99") > strings.Index(s, "### v1.4.98") {
		t.Fatal("CHANGELOG.md 里 v1.4.99 一节应在 v1.4.98 之上（历史）")
	}

	// v1.4.98 一节仍在下面，历史内容不动：仍提 感叹号、说明弹窗、入站编辑。
	sec98 := s[strings.Index(s, "### v1.4.98"):]
	if i := strings.Index(sec98[10:], "\n### v"); i >= 0 {
		sec98 = sec98[:10+i]
	}
	for _, want := range []string{"感叹号", "说明弹窗", "入站编辑"} {
		if !strings.Contains(sec98, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.98 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.98") > strings.Index(s, "### v1.4.97") {
		t.Fatal("CHANGELOG.md 里 v1.4.98 一节应在 v1.4.97 之上（历史）")
	}

	// v1.4.97 一节仍在下面，历史内容不动：仍提 普通、Flow、回填。
	sec97 := s[strings.Index(s, "### v1.4.97"):]
	if i := strings.Index(sec97[10:], "\n### v"); i >= 0 {
		sec97 = sec97[:10+i]
	}
	for _, want := range []string{"普通", "Flow", "回填"} {
		if !strings.Contains(sec97, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.97 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.97") > strings.Index(s, "### v1.4.96") {
		t.Fatal("CHANGELOG.md 里 v1.4.97 一节应在 v1.4.96 之上（历史）")
	}

	// v1.4.96 一节仍在下面，历史内容不动：仍提 确认框、下拉、Flow。
	sec96 := s[strings.Index(s, "### v1.4.96"):]
	if i := strings.Index(sec96[10:], "\n### v"); i >= 0 {
		sec96 = sec96[:10+i]
	}
	for _, want := range []string{"确认框", "下拉", "Flow"} {
		if !strings.Contains(sec96, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.96 一节应仍提到：%s", want)
		}
	}
	if strings.Index(s, "### v1.4.96") > strings.Index(s, "### v1.4.95") {
		t.Fatal("CHANGELOG.md 里 v1.4.96 一节应在 v1.4.95 之上（历史）")
	}

	// v1.4.95 一节仍在下面，历史内容不动：仍提 中转专用、倍率。
	sec95 := s[strings.Index(s, "### v1.4.95"):]
	if i := strings.Index(sec95[10:], "\n### v"); i >= 0 {
		sec95 = sec95[:10+i]
	}
	for _, want := range []string{"中转专用", "倍率"} {
		if !strings.Contains(sec95, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.95 一节应仍提到：%s", want)
		}
	}

	// v1.4.94 一节仍在下面，历史内容不动：仍提 VMess、Content-Disposition。
	sec94 := s[strings.Index(s, "### v1.4.94"):]
	if i := strings.Index(sec94[10:], "\n### v"); i >= 0 {
		sec94 = sec94[:10+i]
	}
	for _, want := range []string{"VMess", "Content-Disposition"} {
		if !strings.Contains(sec94, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.94 一节应仍提到：%s", want)
		}
	}

	// v1.4.93 一节仍在下面，历史内容不动：仍提 订阅转换、Clash。
	sec93 := s[strings.Index(s, "### v1.4.93"):]
	if i := strings.Index(sec93[10:], "\n### v"); i >= 0 {
		sec93 = sec93[:10+i]
	}
	for _, want := range []string{"订阅转换", "Clash"} {
		if !strings.Contains(sec93, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.93 一节应仍提到：%s", want)
		}
	}

	// v1.4.92 一节仍在下面，历史内容不动：仍提 改名、zhexuexi-panel。
	sec92 := s[strings.Index(s, "### v1.4.92"):]
	if i := strings.Index(sec92[10:], "\n### v"); i >= 0 {
		sec92 = sec92[:10+i]
	}
	for _, want := range []string{"改名", "zhexuexi-panel"} {
		if !strings.Contains(sec92, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.92 一节应仍提到：%s", want)
		}
	}

	// v1.4.91 一节仍在下面，历史内容不动：仍提 到期自动停用、续期。
	sec91 := s[strings.Index(s, "### v1.4.91"):]
	if i := strings.Index(sec91[10:], "\n### v"); i >= 0 {
		sec91 = sec91[:10+i]
	}
	for _, want := range []string{"到期自动停用", "续期"} {
		if !strings.Contains(sec91, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.91 一节应仍提到：%s", want)
		}
	}

	// v1.4.90 一节仍在下面，历史内容不动：仍提 到期、二维码。
	sec90 := s[strings.Index(s, "### v1.4.90"):]
	if i := strings.Index(sec90[10:], "\n### v"); i >= 0 {
		sec90 = sec90[:10+i]
	}
	for _, want := range []string{"到期", "二维码"} {
		if !strings.Contains(sec90, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.90 一节应仍提到：%s", want)
		}
	}

	// v1.4.89 一节仍在下面，历史内容不动：仍提 base64、FlClash。
	sec89 := s[strings.Index(s, "### v1.4.89"):]
	if i := strings.Index(sec89[10:], "\n### v"); i >= 0 {
		sec89 = sec89[:10+i]
	}
	for _, want := range []string{"base64", "FlClash"} {
		if !strings.Contains(sec89, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.89 一节应仍提到：%s", want)
		}
	}

	// v1.4.88 一节仍在下面，历史内容不动：仍提 VMess、中转。
	sec88 := s[strings.Index(s, "### v1.4.88"):]
	if i := strings.Index(sec88[10:], "\n### v"); i >= 0 {
		sec88 = sec88[:10+i]
	}
	for _, want := range []string{"VMess", "中转"} {
		if !strings.Contains(sec88, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.88 一节应仍提到：%s", want)
		}
	}

	// v1.4.87 一节仍在下面，历史内容不动：仍提 检测、生成。
	sec87 := s[strings.Index(s, "### v1.4.87"):]
	if i := strings.Index(sec87[10:], "\n### v"); i >= 0 {
		sec87 = sec87[:10+i]
	}
	for _, want := range []string{"检测", "生成"} {
		if !strings.Contains(sec87, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.87 一节应仍提到：%s", want)
		}
	}

	// v1.4.86 一节仍在下面，历史内容不动：仍提 /sc/、Worker。
	sec86 := s[strings.Index(s, "### v1.4.86"):]
	if i := strings.Index(sec86[10:], "\n### v"); i >= 0 {
		sec86 = sec86[:10+i]
	}
	for _, want := range []string{"/sc/", "Worker"} {
		if !strings.Contains(sec86, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.86 一节应仍提到：%s", want)
		}
	}

	// v1.4.85 一节仍在下面，历史内容不动：仍提 订阅、转换。
	sec85 := s[strings.Index(s, "### v1.4.85"):]
	if i := strings.Index(sec85[10:], "\n### v"); i >= 0 {
		sec85 = sec85[:10+i]
	}
	for _, want := range []string{"订阅", "转换"} {
		if !strings.Contains(sec85, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.85 一节应仍提到：%s", want)
		}
	}

	// v1.4.84 一节仍在下面，历史内容不动：仍提 流量、看板。
	sec84 := s[strings.Index(s, "### v1.4.84"):]
	if i := strings.Index(sec84[10:], "\n### v"); i >= 0 {
		sec84 = sec84[:10+i]
	}
	for _, want := range []string{"流量", "看板"} {
		if !strings.Contains(sec84, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.84 一节应仍提到：%s", want)
		}
	}

	// v1.4.83 一节仍在下面，历史内容不动：仍提 成员、分页。
	sec83 := s[strings.Index(s, "### v1.4.83"):]
	if i := strings.Index(sec83[10:], "\n### v"); i >= 0 {
		sec83 = sec83[:10+i]
	}
	for _, want := range []string{"成员", "分页"} {
		if !strings.Contains(sec83, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.83 一节应仍提到：%s", want)
		}
	}

	// v1.4.82 一节仍在下面，历史内容不动：仍提 中文、输入法。
	sec82 := s[strings.Index(s, "### v1.4.82"):]
	if i := strings.Index(sec82[10:], "\n### v"); i >= 0 {
		sec82 = sec82[:10+i]
	}
	for _, want := range []string{"中文", "输入法"} {
		if !strings.Contains(sec82, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.82 一节应仍提到：%s", want)
		}
	}

	// v1.4.81 一节仍在下面，历史内容不动：仍提 折叠、分页。
	sec81 := s[strings.Index(s, "### v1.4.81"):]
	if i := strings.Index(sec81[10:], "\n### v"); i >= 0 {
		sec81 = sec81[:10+i]
	}
	for _, want := range []string{"折叠", "分页"} {
		if !strings.Contains(sec81, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.81 一节应仍提到：%s", want)
		}
	}

	// v1.4.80 一节仍在下面，历史内容不动：仍提 面板本机无 IPv6、QUIC。
	sec80 := s[strings.Index(s, "### v1.4.80"):]
	if i := strings.Index(sec80[10:], "\n### v"); i >= 0 {
		sec80 = sec80[:10+i]
	}
	for _, want := range []string{"面板本机无 IPv6", "QUIC"} {
		if !strings.Contains(sec80, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.80 一节应仍提到：%s", want)
		}
	}

	// v1.4.79 一节仍在下面，历史内容不动：仍提 IPv6 开关、Clash。
	sec79 := s[strings.Index(s, "### v1.4.79"):]
	if i := strings.Index(sec79[10:], "\n### v"); i >= 0 {
		sec79 = sec79[:10+i]
	}
	for _, want := range []string{"IPv6 开关", "Clash"} {
		if !strings.Contains(sec79, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.79 一节应仍提到：%s", want)
		}
	}

	// v1.4.78 一节仍在下面，历史内容不动：仍提知识库、“!”、网关、第三方、TUTORIAL。
	sec78 := s[strings.Index(s, "### v1.4.78"):]
	if i := strings.Index(sec78[10:], "\n### v"); i >= 0 {
		sec78 = sec78[:10+i]
	}
	for _, want := range []string{"知识库", "“!”", "网关", "第三方", "TUTORIAL"} {
		if !strings.Contains(sec78, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.78 一节应仍提到：%s", want)
		}
	}
	// v1.4.77 一节仍在下面，历史内容不动：仍提 SFTP。
	sec77 := s[strings.Index(s, "### v1.4.77"):]
	if i := strings.Index(sec77[10:], "\n### v"); i >= 0 {
		sec77 = sec77[:10+i]
	}
	if !strings.Contains(sec77, "SFTP") {
		t.Fatal("CHANGELOG.md 的 v1.4.77 一节应仍提到 SFTP（历史不动）")
	}
}

// TestTutorialVersion1477 仓库教程的版本现状句是 1.4.99。
func TestTutorialVersion1477(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.103")
	}
}

// TestVersionAssertions1477 旧版写死版本断言已同步到 1.4.97：
// panel/*_test.go 里不应再有旧版号的写死版本比较（Version !=／==），
// 也不应再有旧版号的教程版本现状句断言。
// 旧版号字面量拆开写，免得本文件自己含旧版号；报错信息里的旧版号
// （历史注释／旧测试的失败文案）不算没同步，只查断言本身。
// 例外：panel_1476_test.go 的 TestChangelog1476 仍在断言 v1.4.76 一节
// 存在（那是上一版的 CHANGELOG 测试，不是版本断言），不算。
func TestVersionAssertions1477(t *testing.T) {
	old := "1.4." + "96"
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读 panel 目录失败：%v", err)
	}
	n := 0
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(e.Name())
		if err != nil {
			t.Fatalf("读 %s 失败：%v", e.Name(), err)
		}
		n++
		for _, ln := range strings.Split(string(b), "\n") {
			if (strings.Contains(ln, "\""+old+"\"") || strings.Contains(ln, "'"+old+"'")) && (strings.Contains(ln, "!=") || strings.Contains(ln, "==")) {
				t.Fatalf("%s 里还有旧版号 %s 的写死版本比较，没同步到 1.4.97：%s", e.Name(), old, strings.TrimSpace(ln))
			}
			if strings.Contains(ln, "面板版本现状以 **"+old+"** 为准") {
				t.Fatalf("%s 里还有旧版号 %s 的教程版本断言，没同步到 1.4.97：%s", e.Name(), old, strings.TrimSpace(ln))
			}
		}
	}
	if n == 0 {
		t.Fatal("panel 目录下应有 *_test.go")
	}
}

// ---------- SFTP 假服务器（内存文件系统，走 net.Pipe） ----------

type fakeSFTPHandle1477 struct {
	path string
	dir  bool
}

type fakeSFTPServer1477 struct {
	mu         sync.Mutex
	files      map[string][]byte
	mtime      map[string]int64
	dirs       map[string]bool
	handles    map[string]fakeSFTPHandle1477
	nextHandle int
	readDone   map[string]bool
	deny       map[string]uint32 // open 时按路径回指定状态码
}

func newFakeSFTPServer1477() *fakeSFTPServer1477 {
	return &fakeSFTPServer1477{
		files:    map[string][]byte{},
		mtime:    map[string]int64{},
		dirs:     map[string]bool{"/": true},
		handles:  map[string]fakeSFTPHandle1477{},
		readDone: map[string]bool{},
		deny:     map[string]uint32{},
	}
}

func fakeSFTPStatus1477(id uint32, code uint32, msg string) []byte {
	b := []byte{sftpPacketStatus}
	b = sftpPutUint32(b, id)
	b = sftpPutUint32(b, code)
	b = sftpPutString(b, msg)
	b = sftpPutString(b, "")
	return b
}

func (f *fakeSFTPServer1477) serve(rw io.ReadWriteCloser) {
	defer rw.Close()
	for {
		body, err := sftpReadPacket(rw)
		if err != nil {
			return
		}
		resp := f.handle(body)
		if resp == nil {
			continue
		}
		if err := sftpWritePacket(rw, resp); err != nil {
			return
		}
	}
}

func (f *fakeSFTPServer1477) handle(body []byte) []byte {
	if len(body) < 1 {
		return nil
	}
	typ := body[0]
	if typ == sftpPacketInit {
		return append([]byte{sftpPacketVersion}, sftpPutUint32(nil, sftpVersion)...)
	}
	id, rest, ok := sftpGetUint32(body[1:])
	if !ok {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch typ {
	case sftpPacketOpen:
		path, r2, ok := sftpGetString(rest)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		flags, _, ok := sftpGetUint32(r2)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		if code, denied := f.deny[path]; denied {
			return fakeSFTPStatus1477(id, code, "拒绝访问")
		}
		_, exists := f.files[path]
		if flags&sftpOpenWrite != 0 {
			if !exists && flags&sftpOpenCreat == 0 {
				return fakeSFTPStatus1477(id, sftpStatusNoSuchFile, "文件不存在")
			}
			if !exists {
				f.files[path] = []byte{}
				f.mtime[path] = 1700000000
			} else if flags&sftpOpenTrunc != 0 {
				f.files[path] = []byte{}
			}
		} else {
			if !exists {
				return fakeSFTPStatus1477(id, sftpStatusNoSuchFile, "文件不存在")
			}
		}
		f.nextHandle++
		h := "h" + itoa1477(f.nextHandle)
		f.handles[h] = fakeSFTPHandle1477{path: path}
		b := []byte{sftpPacketHandle}
		b = sftpPutUint32(b, id)
		b = sftpPutString(b, h)
		return b
	case sftpPacketClose:
		h, _, ok := sftpGetString(rest)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		delete(f.handles, h)
		delete(f.readDone, h)
		return fakeSFTPStatus1477(id, sftpStatusOK, "")
	case sftpPacketWrite:
		h, r2, ok := sftpGetString(rest)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		off, r3, ok := sftpGetUint64(r2)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		data, _, ok := sftpGetString(r3)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		hd, ok := f.handles[h]
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "句柄不对")
		}
		cur := f.files[hd.path]
		end := int(off) + len(data)
		if end > len(cur) {
			nb := make([]byte, end)
			copy(nb, cur)
			cur = nb
		}
		copy(cur[off:], data)
		f.files[hd.path] = cur
		return fakeSFTPStatus1477(id, sftpStatusOK, "")
	case sftpPacketRead:
		h, r2, ok := sftpGetString(rest)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		off, r3, ok := sftpGetUint64(r2)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		n, _, ok := sftpGetUint32(r3)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		hd, ok := f.handles[h]
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "句柄不对")
		}
		data := f.files[hd.path]
		if int(off) >= len(data) {
			return fakeSFTPStatus1477(id, sftpStatusEOF, "")
		}
		chunk := data[off:]
		if uint32(len(chunk)) > n {
			chunk = chunk[:n]
		}
		b := []byte{sftpPacketData}
		b = sftpPutUint32(b, id)
		b = sftpPutBytes(b, chunk)
		return b
	case sftpPacketMkdir:
		path, _, ok := sftpGetString(rest)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		if f.dirs[path] {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "目录已存在")
		}
		f.dirs[path] = true
		return fakeSFTPStatus1477(id, sftpStatusOK, "")
	case sftpPacketRemove:
		path, _, ok := sftpGetString(rest)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		if _, exists := f.files[path]; !exists {
			return fakeSFTPStatus1477(id, sftpStatusNoSuchFile, "文件不存在")
		}
		delete(f.files, path)
		delete(f.mtime, path)
		return fakeSFTPStatus1477(id, sftpStatusOK, "")
	case sftpPacketOpendir:
		path, _, ok := sftpGetString(rest)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		if !f.dirs[path] {
			return fakeSFTPStatus1477(id, sftpStatusNoSuchFile, "目录不存在")
		}
		f.nextHandle++
		h := "d" + itoa1477(f.nextHandle)
		f.handles[h] = fakeSFTPHandle1477{path: path, dir: true}
		b := []byte{sftpPacketHandle}
		b = sftpPutUint32(b, id)
		b = sftpPutString(b, h)
		return b
	case sftpPacketReaddir:
		h, _, ok := sftpGetString(rest)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		hd, ok := f.handles[h]
		if !ok || !hd.dir {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "句柄不对")
		}
		if f.readDone[h] {
			return fakeSFTPStatus1477(id, sftpStatusEOF, "")
		}
		f.readDone[h] = true
		var names []string
		for p := range f.files {
			if strings.HasPrefix(p, hd.path+"/") && !strings.Contains(strings.TrimPrefix(p, hd.path+"/"), "/") {
				names = append(names, strings.TrimPrefix(p, hd.path+"/"))
			}
		}
		b := []byte{sftpPacketName}
		b = sftpPutUint32(b, id)
		b = sftpPutUint32(b, uint32(len(names)))
		for _, name := range names {
			full := hd.path + "/" + name
			b = sftpPutString(b, name)
			b = sftpPutString(b, name)
			b = sftpPutUint32(b, sftpAttrSize|sftpAttrACModTime)
			b = sftpPutUint64(b, uint64(len(f.files[full])))
			b = sftpPutUint32(b, uint32(f.mtime[full]))
			b = sftpPutUint32(b, uint32(f.mtime[full]))
		}
		return b
	case sftpPacketStat:
		path, _, ok := sftpGetString(rest)
		if !ok {
			return fakeSFTPStatus1477(id, sftpStatusFailure, "解析失败")
		}
		data, exists := f.files[path]
		if !exists {
			return fakeSFTPStatus1477(id, sftpStatusNoSuchFile, "文件不存在")
		}
		b := []byte{sftpPacketAttrs}
		b = sftpPutUint32(b, id)
		b = sftpPutUint32(b, sftpAttrSize|sftpAttrACModTime)
		b = sftpPutUint64(b, uint64(len(data)))
		b = sftpPutUint32(b, uint32(f.mtime[path]))
		b = sftpPutUint32(b, uint32(f.mtime[path]))
		return b
	}
	return fakeSFTPStatus1477(id, sftpStatusFailure, "不支持的操作")
}

func itoa1477(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// newTestSFTPStore1477 建一个走 net.Pipe 假服务器的 SFTP store。
func newTestSFTPStore1477(t *testing.T) (*sftpStore, *fakeSFTPServer1477) {
	t.Helper()
	client, server := net.Pipe()
	fs := newFakeSFTPServer1477()
	go fs.serve(server)
	conn := newSFTPConn(client)
	if err := conn.init(); err != nil {
		t.Fatalf("SFTP INIT 应通过，实际 %v", err)
	}
	return &sftpStore{conn: conn, dir: "/backup/panel"}, fs
}

// ---------- SFTP store：上传／下载／列表／删除 ----------

func TestSFTPStoreRoundTrip1477(t *testing.T) {
	store, _ := newTestSFTPStore1477(t)
	defer store.Close()
	ctx := context.Background()
	// 100KB：写分块（32KB）与读分块都走多轮。
	data := make([]byte, 100*1024)
	for i := range data {
		data[i] = byte(i % 251)
	}
	if err := store.PutObject(ctx, "backup-20261205-0001.json.enc", data); err != nil {
		t.Fatalf("上传应成功，实际 %v", err)
	}
	got, err := store.GetObject(ctx, "backup-20261205-0001.json.enc")
	if err != nil {
		t.Fatalf("下载应成功，实际 %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("下载内容应与上传一致，实际长度 %d（应 %d）", len(got), len(data))
	}
	// 覆盖写：TRUNC 应清掉旧内容。
	short := []byte("short")
	if err := store.PutObject(ctx, "backup-20261205-0001.json.enc", short); err != nil {
		t.Fatalf("覆盖上传应成功，实际 %v", err)
	}
	got, err = store.GetObject(ctx, "backup-20261205-0001.json.enc")
	if err != nil || !bytes.Equal(got, short) {
		t.Fatalf("覆盖后应读到新内容，实际 %v / %q", err, got)
	}
}

func TestSFTPStoreListDelete1477(t *testing.T) {
	store, _ := newTestSFTPStore1477(t)
	defer store.Close()
	ctx := context.Background()
	for _, k := range []string{"backup-20261205-0001.json.enc", "backup-20261205-0002.json.enc", "other.txt"} {
		if err := store.PutObject(ctx, k, []byte("x"+k)); err != nil {
			t.Fatalf("上传 %s 应成功，实际 %v", k, err)
		}
	}
	objs, err := store.ListObjects(ctx, "backup-")
	if err != nil {
		t.Fatalf("列目录应成功，实际 %v", err)
	}
	if len(objs) != 2 {
		t.Fatalf("backup- 前缀应有 2 个对象，实际 %v", objs)
	}
	if objs[0].Key != "backup-20261205-0002.json.enc" || objs[1].Key != "backup-20261205-0001.json.enc" {
		t.Fatalf("列表应按 Key 倒序（新的在前），实际 %v", objs)
	}
	if objs[0].Size == 0 || objs[0].LastModified == "" {
		t.Fatalf("列表应带大小与修改时间，实际 %+v", objs[0])
	}
	if _, err := time.Parse(time.RFC3339, objs[0].LastModified); err != nil {
		t.Fatalf("LastModified 应是 RFC3339，实际 %q", objs[0].LastModified)
	}
	if err := store.DeleteObject(ctx, "backup-20261205-0002.json.enc"); err != nil {
		t.Fatalf("删除应成功，实际 %v", err)
	}
	if _, err := store.GetObject(ctx, "backup-20261205-0002.json.enc"); err == nil {
		t.Fatal("删掉的文件再下载应报错")
	}
	objs, err = store.ListObjects(ctx, "backup-")
	if err != nil || len(objs) != 1 {
		t.Fatalf("删后列表应剩 1 个，实际 %v / %v", objs, err)
	}
}

func TestSFTPStoreErrors1477(t *testing.T) {
	store, fs := newTestSFTPStore1477(t)
	defer store.Close()
	ctx := context.Background()
	// 不存在的文件：NO_SUCH_FILE，不重试。
	if _, err := store.GetObject(ctx, "backup-nope.json.enc"); err == nil {
		t.Fatal("下载不存在的文件应报错")
	} else {
		var se *sftpError
		if !errors.As(err, &se) || se.Code != sftpStatusNoSuchFile {
			t.Fatalf("应是 SFTP 状态 2（不存在），实际 %v", err)
		}
		if sftpRetryable(err) {
			t.Fatal("文件不存在不应重试")
		}
	}
	// 权限拒绝：不重试。
	fs.deny["/backup/panel/backup-denied.json.enc"] = sftpStatusPermissionDenied
	if err := store.PutObject(ctx, "backup-denied.json.enc", []byte("x")); err == nil {
		t.Fatal("没权限的上传应报错")
	} else {
		var se *sftpError
		if !errors.As(err, &se) || se.Code != sftpStatusPermissionDenied {
			t.Fatalf("应是 SFTP 状态 3（没权限），实际 %v", err)
		}
		if sftpRetryable(err) {
			t.Fatal("没权限不应重试")
		}
	}
	// 网络错（传输层已关）：重试。
	bad := &sftpStore{conn: newSFTPConn(closedRW1477{}), dir: "/backup/panel"}
	if err := bad.PutObject(ctx, "backup-x.json.enc", []byte("x")); err == nil {
		t.Fatal("传输层已关的上传应报错")
	} else if !sftpRetryable(err) {
		t.Fatalf("网络错应重试，实际 %v", err)
	}
}

type closedRW1477 struct{}

func (closedRW1477) Read([]byte) (int, error)  { return 0, io.EOF }
func (closedRW1477) Write([]byte) (int, error) { return 0, io.EOF }
func (closedRW1477) Close() error              { return nil }

// ---------- 密钥对与主机密钥 TOFU ----------

func TestUpdateServerKeygen1477(t *testing.T) {
	priv1, pub1, err := generateUpdateServerKeypair()
	if err != nil {
		t.Fatalf("生成密钥对应成功，实际 %v", err)
	}
	if !strings.HasPrefix(pub1, "ssh-ed25519 ") {
		t.Fatalf("公钥应是 ssh-ed25519 一行，实际 %q", pub1)
	}
	if _, err := ssh.ParsePrivateKey([]byte(priv1)); err != nil {
		t.Fatalf("私钥 PEM 应能解析，实际 %v", err)
	}
	if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pub1)); err != nil {
		t.Fatalf("公钥应能解析，实际 %v", err)
	}
	_, pub2, err := generateUpdateServerKeypair()
	if err != nil {
		t.Fatalf("第二次生成应成功，实际 %v", err)
	}
	if pub1 == pub2 {
		t.Fatal("两次生成的密钥对应不同")
	}
}

func TestUpdateServerHostKeyTOFU1477(t *testing.T) {
	if _, err := parseUpdateServerHostKey(""); err == nil {
		t.Fatal("空主机密钥应报错（还没确认，先点测试连接）")
	}
	if _, err := parseUpdateServerHostKey("not-a-key"); err == nil {
		t.Fatal("不对的主机密钥应报错")
	}
	_, pub, err := generateUpdateServerKeypair()
	if err != nil {
		t.Fatal(err)
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pub))
	if err != nil {
		t.Fatal(err)
	}
	stored := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
	fp := updateServerHostKeyFingerprint(stored)
	if fp == "" || !strings.HasPrefix(fp, "SHA256:") {
		t.Fatalf("指纹应是 SHA256:…，实际 %q", fp)
	}
	if got := updateServerHostKeyFingerprint(stored); got != fp {
		t.Fatalf("同一主机密钥指纹应稳定，实际 %q / %q", got, fp)
	}
	if _, err := parseUpdateServerHostKey(stored); err != nil {
		t.Fatalf("存的主机密钥应能解析，实际 %v", err)
	}
}

// ---------- 备份口径：hop_ports 与 watchdog 进备份、恢复回来 ----------

func TestBackupRoundTripHopPortsWatchdog1477(t *testing.T) {
	src, _, _ := setupMigrationSource1329(t)
	src.cfg.HopPorts = "22000-23000"
	src.cfg.Watchdog = WatchdogCfg{Enabled: false, ThresholdPercent: 50, Consecutive: 5}
	data := src.buildScheduledBackupData("测试备份")
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("备份数据序列化失败：%v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("备份数据解析失败：%v", err)
	}
	pc, ok := m["panel_config"].(map[string]any)
	if !ok {
		t.Fatalf("备份应有 panel_config：%v", m)
	}
	if pc["hop_ports"] != "22000-23000" {
		t.Fatalf("备份 panel_config 应含 hop_ports=22000-23000，实际 %v", pc["hop_ports"])
	}
	wd, ok := pc["watchdog"].(map[string]any)
	if !ok {
		t.Fatalf("备份 panel_config 应含 watchdog：%v", pc["watchdog"])
	}
	if wd["enabled"] != false || wd["threshold_percent"] != float64(50) || wd["consecutive"] != float64(5) {
		t.Fatalf("备份 watchdog 应是关/50%%/5 次，实际 %v", wd)
	}
	var p importPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("备份解析成 importPayload 失败：%v", err)
	}
	dst, _, _ := setupMigrationSource1329(t)
	var notes []string
	_, fail := dst.applyImportPayload(p, importApplyOpts{
		preBackupLabel: "测试恢复前备份", auditAction: "测试导入", auditDetail: "1477 备份口径测试",
		restartWarnPrefix: "导入成功，但重启失败：", verifyWarnPrefix: "", user: "test", notes: &notes,
		migrationPassphrase: testMigrationPassphrase,
	})
	if fail != nil {
		t.Fatalf("恢复应成功，实际失败：%v", fail)
	}
	if dst.cfg.HopPorts != "22000-23000" {
		t.Fatalf("恢复后 hop_ports 应是 22000-23000，实际 %q", dst.cfg.HopPorts)
	}
	if dst.cfg.Watchdog != (WatchdogCfg{Enabled: false, ThresholdPercent: 50, Consecutive: 5}) {
		t.Fatalf("恢复后 watchdog 应是关/50%%/5 次，实际 %+v", dst.cfg.Watchdog)
	}
}

func TestBackupInvalidHopPortsWatchdogNotRestored1477(t *testing.T) {
	src, _, _ := setupMigrationSource1329(t)
	data := src.buildScheduledBackupData("测试备份")
	raw, _ := json.Marshal(data)
	var p importPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("备份解析失败：%v", err)
	}
	badHop := "not-a-range"
	p.PanelConfig.HopPorts = &badHop
	p.PanelConfig.Watchdog = &WatchdogCfg{Enabled: true, ThresholdPercent: 5, Consecutive: 99}
	dst, _, _ := setupMigrationSource1329(t)
	var notes []string
	_, fail := dst.applyImportPayload(p, importApplyOpts{
		preBackupLabel: "测试恢复前备份", auditAction: "测试导入", auditDetail: "1477 非法值测试",
		restartWarnPrefix: "导入成功，但重启失败：", verifyWarnPrefix: "", user: "test", notes: &notes,
		migrationPassphrase: testMigrationPassphrase,
	})
	if fail != nil {
		t.Fatalf("非法值不应让整单恢复失败，实际失败：%v", fail)
	}
	if dst.cfg.HopPorts != "21000-30000" {
		t.Fatalf("非法 hop_ports 不应恢复，仍应是默认 21000-30000，实际 %q", dst.cfg.HopPorts)
	}
	if dst.cfg.Watchdog != (WatchdogCfg{Enabled: true, ThresholdPercent: 35, Consecutive: 3}) {
		t.Fatalf("非法 watchdog 不应恢复，仍应是默认开/35%%/3 次，实际 %+v", dst.cfg.Watchdog)
	}
	joined := strings.Join(notes, "；")
	if !strings.Contains(joined, "端口跳跃默认段没恢复") || !strings.Contains(joined, "内存看门狗设置没恢复") {
		t.Fatalf("恢复说明里应写明两项没恢复，实际 %v", notes)
	}
}

// ---------- 设置接口：更新服务器目的地 ----------

func remoteBackupUpdateStatus1477(t *testing.T, h http.Handler, cookie string) map[string]any {
	t.Helper()
	code, body := authed1400(t, h, cookie, "GET", "/api/v1/settings", "")
	if code != 200 {
		t.Fatalf("设置接口应 200，实际 %d：%s", code, body)
	}
	rb, ok := respMap1400(t, body)["remote_backup"].(map[string]any)
	if !ok {
		t.Fatalf("设置接口应回 remote_backup：%s", body)
	}
	up, ok := rb["update"].(map[string]any)
	if !ok {
		t.Fatalf("设置接口应回 remote_backup.update：%s", body)
	}
	return up
}

func TestRemoteBackupUpdateSettings1477(t *testing.T) {
	s := newTestServer1400(t)
	h := s.routes()
	ck := loginTestCookie(t, h)
	updateBody := `{"r2":{"enabled":false},"qiniu":{"enabled":false},"update":{"enabled":true,"host":"update.example.com","port":22,"username":"backup","directory":"/backup/panel"}}`
	// 没设口令就开更新服务器：400。
	code, body := authed1400(t, h, ck, "POST", "/api/v1/settings/remote-backup", updateBody)
	if code != 400 || !strings.Contains(body, "先设置异地备份口令") {
		t.Fatalf("没口令开更新服务器应 400 提示先设口令，实际 %d：%s", code, body)
	}
	setMigrationPassphrase1329(t, s, "test-pass-123")
	// 有口令、没密钥对：400。
	code, body = authed1400(t, h, ck, "POST", "/api/v1/settings/remote-backup", updateBody)
	if code != 400 || !strings.Contains(body, "还没生成密钥对") {
		t.Fatalf("没密钥对开更新服务器应 400，实际 %d：%s", code, body)
	}
	// 生成密钥对：200，只回公钥，不回私钥。
	code, body = authed1400(t, h, ck, "POST", "/api/v1/settings/remote-backup/update-server/keygen", `{}`)
	if code != 200 {
		t.Fatalf("生成密钥对应 200，实际 %d：%s", code, body)
	}
	resp := respMap1400(t, body)
	pub1, _ := resp["public_key"].(string)
	if !strings.HasPrefix(pub1, "ssh-ed25519 ") {
		t.Fatalf("keygen 应回 ssh-ed25519 公钥，实际 %s", body)
	}
	if strings.Contains(body, "PRIVATE KEY") || strings.Contains(body, "private_key") {
		t.Fatalf("keygen 响应里绝不能有私钥，实际 %s", body)
	}
	// 再生成一次：公钥变了（旧公钥失效），响应里写明。
	code, body = authed1400(t, h, ck, "POST", "/api/v1/settings/remote-backup/update-server/keygen", `{}`)
	if code != 200 {
		t.Fatalf("第二次生成密钥对应 200，实际 %d：%s", code, body)
	}
	pub2, _ := respMap1400(t, body)["public_key"].(string)
	if pub2 == pub1 {
		t.Fatal("重新生成密钥对，公钥应变（旧公钥失效）")
	}
	if !strings.Contains(body, "旧公钥") {
		t.Fatalf("重新生成时响应应写明旧公钥失效，实际 %s", body)
	}
	// 保存开启：200；状态回显有密钥对、无私钥。
	code, body = authed1400(t, h, ck, "POST", "/api/v1/settings/remote-backup", updateBody)
	if code != 200 {
		t.Fatalf("保存更新服务器设置应 200，实际 %d：%s", code, body)
	}
	up := remoteBackupUpdateStatus1477(t, h, ck)
	if up["enabled"] != true || up["host"] != "update.example.com" || up["username"] != "backup" || up["directory"] != "/backup/panel" {
		t.Fatalf("更新服务器状态回显不对：%v", up)
	}
	if up["has_private_key"] != true {
		t.Fatalf("状态应标 has_private_key=true：%v", up)
	}
	if up["public_key"] != pub2 {
		t.Fatalf("状态回显的公钥应是最新生成的：%v", up)
	}
	if _, ok := up["private_key"]; ok {
		t.Fatalf("状态里绝不能回私钥：%v", up)
	}
	// 目录穿越：400，存量不动。
	badDir := `{"r2":{"enabled":false},"qiniu":{"enabled":false},"update":{"enabled":true,"host":"update.example.com","port":22,"username":"backup","directory":"../etc"}}`
	code, body = authed1400(t, h, ck, "POST", "/api/v1/settings/remote-backup", badDir)
	if code != 400 || !strings.Contains(body, "目录不对") {
		t.Fatalf("目录含 .. 应 400，实际 %d：%s", code, body)
	}
	up = remoteBackupUpdateStatus1477(t, h, ck)
	if up["directory"] != "/backup/panel" {
		t.Fatalf("校验失败后存量目录不应变，实际 %v", up)
	}
	// 清除口令：更新服务器开关同时关掉。
	code, body = authed1400(t, h, ck, "POST", "/api/v1/settings/remote-backup/passphrase/clear", `{}`)
	if code != 200 {
		t.Fatalf("清除口令应 200，实际 %d：%s", code, body)
	}
	up = remoteBackupUpdateStatus1477(t, h, ck)
	if up["enabled"] != false {
		t.Fatalf("清除口令后更新服务器应同时关闭，实际 %v", up)
	}
}

// TestUploadToDestUpdateNeedsHostKey1477 没确认主机密钥时，上传路径
// 直接报错、不拨号（逼管理员先点测试连接走 TOFU）。
func TestUploadToDestUpdateNeedsHostKey1477(t *testing.T) {
	s := newTestServer1400(t)
	setMigrationPassphrase1329(t, s, "test-pass-123")
	priv, pub, err := generateUpdateServerKeypair()
	if err != nil {
		t.Fatal(err)
	}
	s.cfg.RemoteBackup.Update = RemoteBackupUpdateDest{
		Enabled: true, Host: "update.example.com", Port: 22,
		Username: "backup", Directory: "/backup/panel",
		PrivateKey: priv, PublicKey: pub, HostKey: "",
	}
	err = s.uploadToDest("update", "backup-20261205-0001.json.enc", []byte("x"))
	if err == nil || !strings.Contains(err.Error(), "主机密钥") {
		t.Fatalf("没确认主机密钥应报主机密钥错、不拨号，实际 %v", err)
	}
}

// TestRemoteBackupDestNames1477 三个目的地名与 kind 校验。
func TestRemoteBackupDestNames1477(t *testing.T) {
	if destName("update") != "更新服务器" {
		t.Fatalf("update 目的地名应是“更新服务器”，实际 %q", destName("update"))
	}
	if !validRemoteDestKind("update") || validRemoteDestKind("nope") {
		t.Fatal("validRemoteDestKind 应认 update、不认 nope")
	}
	s := newTestServer1400(t)
	s.cfg.RemoteBackup.Update.Enabled = true
	if !s.remoteBackupAnyEnabled() || !s.remoteDestEnabled("update") {
		t.Fatal("更新服务器开了，remoteBackupAnyEnabled／remoteDestEnabled 应为 true")
	}
}

// TestUpdateServerPrivateKeyNotInEnvelope1477 v1.4.77：更新服务器私钥不进
// 迁移信封——面板生成的 Ed25519 密钥对私钥只存本机 config.json，绝不进
// 备份文件（包括加密信封）；公钥、主机密钥与连接参数照常随信封迁移，
// 恢复后新面板点一次“生成密钥对”、把新公钥装到更新服务器上就能继续用。
func TestUpdateServerPrivateKeyNotInEnvelope1477(t *testing.T) {
	src, _, _ := setupMigrationSource1329(t)
	const fakeKey = "-----BEGIN OPENSSH PRIVATE KEY-----\nFAKE-PRIVATE-KEY-1477\n-----END OPENSSH PRIVATE KEY-----"
	src.cfg.RemoteBackup.Update = RemoteBackupUpdateDest{
		Enabled: true, Host: "update.example.com", Port: 22,
		Username: "panel-backup", Directory: "/backup/panel",
		PrivateKey: fakeKey,
		PublicKey:  "ssh-ed25519 AAAAC3FakePublicKey1477",
		HostKey:    "SHA256:fakehostkey1477",
	}
	raw, err := json.Marshal(src.buildScheduledBackupData("测试备份"))
	if err != nil {
		t.Fatalf("备份数据序列化失败：%v", err)
	}
	// 备份正文明文里不应有私钥字面量（信封是加密的，字面量更不应出现）。
	if strings.Contains(string(raw), "FAKE-PRIVATE-KEY-1477") {
		t.Fatal("备份文件里不应出现更新服务器私钥")
	}
	p := backupPayload1329(t, src)
	if p.MigrationEnc == "" {
		t.Fatal("备份应有 migration_enc")
	}
	mig, ferr := src.decryptMigrationEnvelope(p, testMigrationPassphrase)
	if ferr != nil {
		t.Fatalf("解密迁移信封失败：%v", ferr)
	}
	if mig.RemoteBackup.Update.PrivateKey != "" {
		t.Fatalf("迁移信封不应含更新服务器私钥，实际 %q", mig.RemoteBackup.Update.PrivateKey)
	}
	// 公钥、主机密钥与连接参数照常迁移（恢复后新面板只需重新生成密钥对）。
	up := mig.RemoteBackup.Update
	if !up.Enabled || up.Host != "update.example.com" || up.Port != 22 || up.Username != "panel-backup" || up.Directory != "/backup/panel" {
		t.Fatalf("迁移信封里更新服务器连接参数不对：%+v", up)
	}
	if up.PublicKey != "ssh-ed25519 AAAAC3FakePublicKey1477" || up.HostKey != "SHA256:fakehostkey1477" {
		t.Fatalf("迁移信封里公钥／主机密钥应对上：%+v", up)
	}
}

// TestSFTPReadPacketTextError1477 v1.4.77：服务端回文本而非 SFTP 包时
// （如 nologin 账号走外部 sftp-server 被拒，服务端回 "This account is
// currently not available."），报错应指明可能原因，而不是只报一个
// 看不懂的长度数字。
func TestSFTPReadPacketTextError1477(t *testing.T) {
	_, err := sftpReadPacket(bytes.NewReader([]byte("This account is currently not available.")))
	if err == nil {
		t.Fatal("文本开头应报错")
	}
	if !strings.Contains(err.Error(), "SFTP 子系统") {
		t.Fatalf("报错应提示 SFTP 子系统／shell 问题，实际：%v", err)
	}
	// 正常包仍能读。
	pkt, err := sftpReadPacket(bytes.NewReader([]byte{0, 0, 0, 3, 2, 'o', 'k'}))
	if err != nil {
		t.Fatalf("正常包应能读：%v", err)
	}
	if len(pkt) != 3 || pkt[0] != 2 {
		t.Fatalf("包体不对：%v", pkt)
	}
}
