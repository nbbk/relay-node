package main

// 面板 1.4.87：订阅转换两个 bug（用户 2026-12-08 各发一张截图报的）。
//
// Bug 1（连通性检测超 50 个就全灭）：前端 scCheckSelected 把全部勾选节点一次
// POST 到 /api/v1/subconvert/check，后端一次只接 50 个、超了回 400“一次最多检测
// 50 个节点”，前端还把这个真原因吞掉、只弹通用“检测失败”。修法：前端按 50 个
// 一批顺序发、结果逐批合并，某批失败弹服务端原文。后端 50 个上限不动。
//
// Bug 2（生成订阅链接永远报“请求格式不对”）：前端 scGenerate 发的是
// scExportLinks 拼好的换行整串（一个 string），后端按 []string 数组解码，解不
// 进去就 400，勾几个都生成不了。修法：从勾选节点直接拼 links 数组再发；复制
// 选中链接与下载 .txt 仍用 scExportLinks 的字符串。
// 1.4.85 这处 bug 能发版，就是因为没有测试按真实请求形状点过“生成订阅链接”；
// 这次 Go 静态断言＋jsdom test-1487.js 一起钉住请求体形状。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVersion1487 CHANGELOG v1.4.87 一节置顶，在 v1.4.86 之上，提到检测与生成；
// VERSION 文件是 1.4.87；TUTORIAL.md 版本现状句是 1.4.87。
func TestVersion1487(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.87") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.87 一节")
	}
	if strings.Index(s, "### v1.4.87") > strings.Index(s, "### v1.4.86") {
		t.Fatal("CHANGELOG.md 里 v1.4.87 一节应在 v1.4.86 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.87"):]
	for _, want := range []string{"检测", "生成"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.87 一节应提到：%s", want)
		}
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.87" {
		t.Fatalf("VERSION 文件应为 1.4.87，实际是 %s", strings.TrimSpace(string(vb)))
	}
	tut, err := os.ReadFile(filepath.Join("..", "TUTORIAL.md"))
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.87** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.87")
	}
}

// TestSubConvertCheckBatch1487 连通性检测分批：scCheckSelected 按每批 50 个
// 顺序发（SC_CHECK_BATCH）、逐批合并结果；失败时弹服务端原文，不再只弹通用
// “检测失败”。
func TestSubConvertCheckBatch1487(t *testing.T) {
	aj, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	js := string(aj)
	if !strings.Contains(js, "const SC_CHECK_BATCH = 50;") {
		t.Fatal("app.js 应有每批 50 个的分批常量 SC_CHECK_BATCH")
	}
	if !strings.Contains(js, "targets.slice(off, off + SC_CHECK_BATCH)") {
		t.Fatal("scCheckSelected 应按 SC_CHECK_BATCH 切片分批")
	}
	if !strings.Contains(js, "await apiPost('/api/v1/subconvert/check'") {
		t.Fatal("scCheckSelected 应顺序 await 每一批的检测请求")
	}
	if !strings.Contains(js, "toast('检测失败：' + ((e && e.message) || '未知错误'))") {
		t.Fatal("检测某批失败时应弹服务端原文，不应只弹通用“检测失败”")
	}
	if strings.Contains(js, ".catch(() => { scState.checking = false; toast('检测失败'); renderSubConvert(); })") {
		t.Fatal("app.js 里不应再有吞掉报错原文的旧检测 catch")
	}
}

// TestSubConvertGenerateArray1487 生成订阅链接发数组：scGenerate 从勾选节点
// 直接拼 links 数组；scExportLinks 仍返回换行拼起来的字符串（复制与下载用）。
func TestSubConvertGenerateArray1487(t *testing.T) {
	aj, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	js := string(aj)
	if !strings.Contains(js, "const links = scSelectedNodes().map((n) => scFinalLink(n, scState.prefix));") {
		t.Fatal("scGenerate 应从勾选节点直接拼 links 数组")
	}
	if !strings.Contains(js, "apiPost('/api/v1/subconvert/generate', { links })") {
		t.Fatal("scGenerate 应把 links 数组 POST 到 /api/v1/subconvert/generate")
	}
	// scExportLinks 保持原样：复制选中链接与下载 .txt 还要那个字符串。
	if !strings.Contains(js, "return scSelectedNodes().map((n) => scFinalLink(n, scState.prefix)).join('\\n');") {
		t.Fatal("scExportLinks 应仍返回换行拼起来的字符串（复制与下载用）")
	}
}
