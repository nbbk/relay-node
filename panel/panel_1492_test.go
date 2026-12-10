package main

// 1.4.92 改名测试：仓库名、模块名、显示名、本地路径新优先旧回落、
// 运行时标识符（服务名／二进制名／数据目录／localStorage 键／会话 cookie）、
// 中转 API 参数新旧双读双写、面板内更新优先拉远端安装脚本。
import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVersion1492 版本号与 VERSION 文件都是 1.4.94（1.4.94 起断言同步到 1.4.94；
// 本文件其余 1.4.92 断言是 1.4.92 改名那版的历史，不动）。
func TestVersion1492(t *testing.T) {
	if Version != "1.4.100" {
		t.Fatalf("Version 应为 1.4.100，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.100" {
		t.Fatalf("VERSION 文件应为 1.4.100，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestChangelog1492 CHANGELOG 有 v1.4.92 一节（置顶，在 v1.4.91 之上），
// 写明本版内容（改名、zhexuexi-panel）；v1.4.91 一节仍在下面。
func TestChangelog1492(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.92") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.92 一节")
	}
	if strings.Index(s, "### v1.4.92") > strings.Index(s, "### v1.4.91") {
		t.Fatal("CHANGELOG.md 里 v1.4.92 一节应在 v1.4.91 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.92"):]
	if i := strings.Index(sec[10:], "\n### v"); i >= 0 {
		sec = sec[:10+i]
	}
	for _, want := range []string{"改名", "zhexuexi-panel"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.92 一节应提到：%s", want)
		}
	}
}

// TestTutorialVersion1492 仓库教程的版本现状句是 1.4.94。
func TestTutorialVersion1492(t *testing.T) {
	b, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(b), "面板版本现状以 **1.4.100** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.100")
	}
}

// TestUpdateURLs1492 检查更新地址、自更新命令、安装脚本地址全是新仓库名。
func TestUpdateURLs1492(t *testing.T) {
	if latestVersionURL != "https://raw.githubusercontent.com/nbbk/zhexuexi-panel/main/panel/VERSION" {
		t.Fatalf("latestVersionURL 应是新仓库地址，实际 %q", latestVersionURL)
	}
	if latestVersionRefURL != "https://api.github.com/repos/nbbk/zhexuexi-panel/git/ref/heads/main" {
		t.Fatalf("latestVersionRefURL 应是新仓库地址，实际 %q", latestVersionRefURL)
	}
	if latestInstallScriptURL != "https://raw.githubusercontent.com/nbbk/zhexuexi-panel/main/panel-install.sh" {
		t.Fatalf("latestInstallScriptURL 应是新仓库地址，实际 %q", latestInstallScriptURL)
	}
	// SHA 拼地址的逻辑只认 "/main/"，仓库名换了也不受影响。
	if !strings.Contains(latestVersionURL, "/main/") {
		t.Fatal("latestVersionURL 里应有 /main/（fetchLatestVersion 靠它拼 SHA 地址）")
	}
	// 自更新兜底命令（本地脚本缺失时远端直跑）也是新仓库地址。
	b, err := os.ReadFile("handlers2.go")
	if err != nil {
		t.Fatalf("读 handlers2.go 失败：%v", err)
	}
	if !strings.Contains(string(b), "curl -fsSL https://raw.githubusercontent.com/nbbk/zhexuexi-panel/main/panel-install.sh | bash") {
		t.Fatal("handlers2.go 里的自更新兜底 curl 命令应是新仓库地址")
	}
	if strings.Contains(string(b), "nbbk/relay-node") {
		t.Fatal("handlers2.go 里不应再有旧仓库地址 nbbk/relay-node")
	}
}

// TestRepoLinks1492 界面上的仓库链接是新地址，localStorage 键前缀是新名。
func TestRepoLinks1492(t *testing.T) {
	for _, f := range []string{"web/app.js", "web/index.html"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("读 %s 失败：%v", f, err)
		}
		s := string(b)
		if !strings.Contains(s, "https://github.com/nbbk/zhexuexi-panel") {
			t.Fatalf("%s 里应有新仓库链接 https://github.com/nbbk/zhexuexi-panel", f)
		}
		if strings.Contains(s, "github.com/nbbk/relay-node") {
			t.Fatalf("%s 里不应再有旧仓库链接 github.com/nbbk/relay-node", f)
		}
	}
	app, _ := os.ReadFile("web/app.js")
	if !strings.Contains(string(app), "zhexuexi-panel-") {
		t.Fatal("app.js 里 localStorage 键前缀应是 zhexuexi-panel-")
	}
	if strings.Contains(string(app), "'relay-panel-") {
		t.Fatal("app.js 里 localStorage 键前缀不应再有 relay-panel-（nodes-relay-* DOM id 仍含 relay-panel-，那是功能 id，特意保留）")
	}
}

// TestModuleName1492 Go 模块名是 zhexuexi-panel。
func TestModuleName1492(t *testing.T) {
	b, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatalf("读 go.mod 失败：%v", err)
	}
	s := string(b)
	if !strings.HasPrefix(s, "module zhexuexi-panel\n") {
		t.Fatalf("go.mod 第一行应是 module zhexuexi-panel，实际首行 %q", strings.SplitN(s, "\n", 2)[0])
	}
	if strings.Contains(s, "relay-panel") {
		t.Fatal("go.mod 里不应再有 relay-panel")
	}
}

// TestPanelName1492 显示名默认 哲学系面板；旧默认 CP管理 也按新默认显示；
// 管理员自己改过的自定义名绝不覆盖。
func TestPanelName1492(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", "哲学系面板"},
		{"   ", "哲学系面板"},
		{"CP管理", "哲学系面板"},
		{"我的面板", "我的面板"},
		{"哲学系面板", "哲学系面板"},
	}
	for _, c := range cases {
		s := &Server{cfg: PanelConfig{PanelName: c.in}}
		if got := s.panelName(); got != c.want {
			t.Fatalf("panelName(%q) 应为 %q，实际 %q", c.in, c.want, got)
		}
	}
}

// TestDetectKitDir1492 本地 kit 目录新优先、旧回落。
func TestDetectKitDir1492(t *testing.T) {
	// 沙箱外绝对路径（/usr/local/share、/root）上有旧／新目录时会抢在 $HOME
	// 之前，有就跳过本测试（真机上以绝对路径为准，逻辑不变）。
	for _, d := range []string{"/usr/local/share/zhexuexi-panel", "/usr/local/share/relay-node",
		"/root/zhexuexi-panel-kit", "/root/relay-node-kit"} {
		if _, err := os.Stat(filepath.Join(d, "install.sh")); err == nil {
			t.Skipf("绝对路径 %s 存在，本测试只覆盖 $HOME 回落逻辑", d)
		}
	}
	t.Setenv("KIT_DIR", "")
	home := t.TempDir()
	t.Setenv("HOME", home)

	// 只有旧目录：回落旧路径。
	oldDir := filepath.Join(home, "relay-node-kit")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "install.sh"), []byte("#!/bin/bash\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := detectKitDir(); got != oldDir {
		t.Fatalf("只有旧目录时 detectKitDir 应回落 %q，实际 %q", oldDir, got)
	}

	// 新旧都有：新路径优先。
	newDir := filepath.Join(home, "zhexuexi-panel-kit")
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "install.sh"), []byte("#!/bin/bash\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := detectKitDir(); got != newDir {
		t.Fatalf("新旧目录都有时 detectKitDir 应优先 %q，实际 %q", newDir, got)
	}

	// 只有新目录：走新路径。
	if err := os.RemoveAll(oldDir); err != nil {
		t.Fatal(err)
	}
	if got := detectKitDir(); got != newDir {
		t.Fatalf("只有新目录时 detectKitDir 应为 %q，实际 %q", newDir, got)
	}

	// 两边都没有：默认新路径（全新安装）。
	if err := os.RemoveAll(newDir); err != nil {
		t.Fatal(err)
	}
	if got := detectKitDir(); got != filepath.Join(home, "zhexuexi-panel-kit") {
		t.Fatalf("两边都没有时 detectKitDir 应默认 %q，实际 %q", filepath.Join(home, "zhexuexi-panel-kit"), got)
	}
}

// TestResolvePanelHome1492 数据目录：环境变量优先；两边都没配置时默认新路径。
// /etc 下旧路径有配置时沿用旧路径——那两个分支要动 /etc 真文件，
// 不在单元测试里建假文件，靠安装脚本的 resolve_panel_home 逐字断言
// （TestInstallScriptNames1492）与真机升级时核对。
func TestResolvePanelHome1492(t *testing.T) {
	if _, err := os.Stat("/etc/relay-panel/config.json"); err == nil {
		t.Skip("本机 /etc/relay-panel/config.json 存在，默认分支以它为准，跳过")
	}
	t.Setenv("PANEL_HOME", "/tmp/zhexuexi-panel-test-home")
	if got := resolvePanelHome(); got != "/tmp/zhexuexi-panel-test-home" {
		t.Fatalf("PANEL_HOME 已设时 resolvePanelHome 应原样返回，实际 %q", got)
	}
	t.Setenv("PANEL_HOME", "")
	if _, err := os.Stat("/etc/zhexuexi-panel/config.json"); err == nil {
		t.Skip("本机 /etc/zhexuexi-panel/config.json 存在，默认分支以它为准，跳过")
	}
	if got := resolvePanelHome(); got != "/etc/zhexuexi-panel" {
		t.Fatalf("两边都没配置时 resolvePanelHome 应默认 /etc/zhexuexi-panel，实际 %q", got)
	}
}

// TestRelayRouteDualRead1492 中转 API 参数新旧双读：新名优先，旧名并进新名。
func TestRelayRouteDualRead1492(t *testing.T) {
	decode := func(body string) relayRouteReq {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/v1/relay-routes", strings.NewReader(body))
		_, req, err := decodeRelayRouteBody(r)
		if err != nil {
			t.Fatalf("decodeRelayRouteBody(%s) 不应报错：%v", body, err)
		}
		return req
	}
	if got := decode(`{"relay_id":1,"zhexuexi_panel_id":"p-new"}`); got.RelayPanelID != "p-new" {
		t.Fatalf("新名 body 应解出 p-new，实际 %q", got.RelayPanelID)
	}
	if got := decode(`{"relay_id":1,"relay_panel_id":"p-old"}`); got.RelayPanelID != "p-old" {
		t.Fatalf("旧名 body 应并进新名 p-old，实际 %q", got.RelayPanelID)
	}
	if got := decode(`{"relay_id":1,"zhexuexi_panel_id":"p-new","relay_panel_id":"p-old"}`); got.RelayPanelID != "p-new" {
		t.Fatalf("新旧都填时应以新名为准 p-new，实际 %q", got.RelayPanelID)
	}

	// relayProxyPanelID：body 新名 > body 旧名 > query 新名 > query 旧名。
	req := &relayRouteReq{RelayPanelID: "p-new", RelayPanelIDLegacy: "p-old"}
	r := httptest.NewRequest("GET", "/x?zhexuexi_panel_id=p-q-new&relay_panel_id=p-q-old", nil)
	if got := relayProxyPanelID(r, req); got != "p-new" {
		t.Fatalf("body 有新名时应取 p-new，实际 %q", got)
	}
	req = &relayRouteReq{RelayPanelIDLegacy: "p-old"}
	if got := relayProxyPanelID(r, req); got != "p-old" {
		t.Fatalf("body 只有旧名时应取 p-old，实际 %q", got)
	}
	r = httptest.NewRequest("GET", "/x?zhexuexi_panel_id=p-q-new&relay_panel_id=p-q-old", nil)
	if got := relayProxyPanelID(r, nil); got != "p-q-new" {
		t.Fatalf("query 新旧都有时应取新名 p-q-new，实际 %q", got)
	}
	r = httptest.NewRequest("GET", "/x?relay_panel_id=p-q-old", nil)
	if got := relayProxyPanelID(r, nil); got != "p-q-old" {
		t.Fatalf("query 只有旧名时应取 p-q-old，实际 %q", got)
	}
}

// TestProxyListDualWrite1492 中转路由列表代理回包新旧两个字段都带。
func TestProxyListDualWrite1492(t *testing.T) {
	s := &Server{cfg: PanelConfig{Remotes: []RemotePanel{
		{ID: "rp-1", Name: "香港 plus", BaseURL: "http://127.0.0.1:9"},
	}}}
	// 用旧名 query 参数（模拟 1.4.91 管理面板）拉列表：远程连不上，
	// 走空列表＋提示分支，回包仍应带新旧两个字段。
	r := httptest.NewRequest("GET", "/api/v1/central/relay-routes?relay_panel_id=rp-1", nil)
	w := httptest.NewRecorder()
	s.proxyRelayRoutesList(w, r)
	if w.Code != 200 {
		t.Fatalf("proxyRelayRoutesList 应回 200，实际 %d", w.Code)
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("回包应是 JSON：%v", err)
	}
	for _, k := range []string{"zhexuexi_panel_id", "relay_panel_id"} {
		if resp[k] != "rp-1" {
			t.Fatalf("回包 %s 应为 rp-1，实际 %v", k, resp[k])
		}
	}
	for _, k := range []string{"zhexuexi_panel_name", "relay_panel_name"} {
		if resp[k] != "香港 plus" {
			t.Fatalf("回包 %s 应为 香港 plus，实际 %v", k, resp[k])
		}
	}
}

// TestInstallScriptNames1492 安装／更新脚本：服务名、二进制名、数据目录是新名，
// 升级时停掉并禁用旧服务、删旧 unit；kit 目录与仓库地址是新名。
func TestInstallScriptNames1492(t *testing.T) {
	b, err := os.ReadFile("../panel-install.sh")
	if err != nil {
		t.Fatalf("读 panel-install.sh 失败：%v", err)
	}
	s := string(b)
	for _, want := range []string{
		"zhexuexi-panel.service",
		"/usr/local/bin/zhexuexi-panel",
		"/etc/zhexuexi-panel",
		"enable zhexuexi-panel",
		"systemctl disable relay-panel",
		"/etc/systemd/system/relay-panel.service",
		"resolve_panel_home",
		"/etc/relay-panel",
		"https://raw.githubusercontent.com/nbbk/zhexuexi-panel/main/panel-install.sh",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("panel-install.sh 里应有 %q", want)
		}
	}
	if strings.Contains(s, "systemctl enable relay-panel") {
		t.Fatal("panel-install.sh 不应再启用旧服务 relay-panel")
	}
	if strings.Contains(s, "nbbk/relay-node") {
		t.Fatal("panel-install.sh 里不应再有旧仓库地址 nbbk/relay-node")
	}

	inst, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatalf("读 install.sh 失败：%v", err)
	}
	is := string(inst)
	for _, want := range []string{
		"https://raw.githubusercontent.com/nbbk/zhexuexi-panel/main/install.sh",
		"zhexuexi-panel-kit",
		"99-zhexuexi-panel.conf",
	} {
		if !strings.Contains(is, want) {
			t.Fatalf("install.sh 里应有 %q", want)
		}
	}
	if strings.Contains(is, "nbbk/relay-node") {
		t.Fatal("install.sh 里不应再有旧仓库地址 nbbk/relay-node")
	}
}

// TestFetchLatestInstallScript1492 面板内更新拉远端安装脚本：
// 拉得到就写盘（0755），拉不到（404／不是脚本／超大）就报错、不覆盖本地那份。
func TestFetchLatestInstallScript1492(t *testing.T) {
	orig := latestInstallScriptURL
	t.Cleanup(func() { latestInstallScriptURL = orig })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte("#!/bin/bash\necho new\n"))
		case "/notfound":
			w.WriteHeader(404)
		case "/notscript":
			w.Write([]byte("hello, not a script"))
		case "/big":
			w.Write([]byte("#!"))
			w.Write(bytes.Repeat([]byte("x"), 512<<10))
		}
	}))
	defer srv.Close()

	dst := filepath.Join(t.TempDir(), "panel-install.sh")

	latestInstallScriptURL = srv.URL + "/ok"
	if err := fetchLatestInstallScript(dst); err != nil {
		t.Fatalf("拉远端脚本（200＋合法脚本）不应报错：%v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("拉到的脚本应写盘：%v", err)
	}
	if string(got) != "#!/bin/bash\necho new\n" {
		t.Fatalf("写盘内容不对：%q", got)
	}
	if fi, err := os.Stat(dst); err != nil || fi.Mode().Perm() != 0o755 {
		t.Fatalf("写盘权限应为 0755，实际 %v", fi.Mode())
	}

	for _, p := range []string{"/notfound", "/notscript", "/big"} {
		latestInstallScriptURL = srv.URL + p
		if err := fetchLatestInstallScript(dst); err == nil {
			t.Fatalf("拉远端脚本（%s）应报错", p)
		}
		got, _ := os.ReadFile(dst)
		if string(got) != "#!/bin/bash\necho new\n" {
			t.Fatalf("拉失败时不应覆盖本地那份（%s），实际 %q", p, got)
		}
	}
}

// TestCookieName1492 会话 cookie 名是新名；登出时新旧两个 cookie 都清。
func TestCookieName1492(t *testing.T) {
	for _, f := range []string{"auth.go", "handlers.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("读 %s 失败：%v", f, err)
		}
		if !strings.Contains(string(b), "zhexuexi_panel_session") {
			t.Fatalf("%s 里应有新 cookie 名 zhexuexi_panel_session", f)
		}
	}
	h, _ := os.ReadFile("handlers.go")
	if !strings.Contains(string(h), `"relay_panel_session"`) {
		t.Fatal("handlers.go 登出时应仍清掉旧 cookie relay_panel_session")
	}
}

// TestVersionEnvVar1492 检查更新地址的环境变量：新名优先，旧名仍作 fallback。
func TestVersionEnvVar1492(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/new" {
			// mock 返回一个永远不会是真实版号的值（9.9.9）：用当时的真实
			// 版号会被 TestVersionAssertions1477 当成没同步的旧版号比较
			// （1.4.94 那版就是这么红的）。
			w.Write([]byte("9.9.9\n"))
			return
		}
		// 旧地址的 mock 返回一个老版本号（1.4.90），只证明 fallback 读的是旧地址；
		// 不用 1.4.92——TestVersionAssertions1477 会把 "1.4.92" 的写死比较当没同步。
		w.Write([]byte("1.4.90\n"))
	}))
	defer srv.Close()

	t.Setenv("ZHEXUEXI_PANEL_VERSION_URL", srv.URL+"/new")
	t.Setenv("RELAY_PANEL_VERSION_URL", srv.URL+"/old")
	v, err := fetchLatestVersion()
	if err != nil {
		t.Fatalf("fetchLatestVersion 不应报错：%v", err)
	}
	if v != "9.9.9" {
		t.Fatalf("新旧环境变量都设时应取新名对应的 9.9.9，实际 %q", v)
	}

	t.Setenv("ZHEXUEXI_PANEL_VERSION_URL", "")
	v, err = fetchLatestVersion()
	if err != nil {
		t.Fatalf("fetchLatestVersion（只设旧名）不应报错：%v", err)
	}
	if v != "1.4.90" {
		t.Fatalf("只设旧名时 fallback 应取旧地址的 1.4.90，实际 %q", v)
	}
}
