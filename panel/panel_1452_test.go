package main

// v1.4.52：只修文案，功能不动。节点详情弹窗“走上游的入站”汇总行是
// 有条件渲染的（panel/web/app.js 约 1342 行）：只在节点配了上游
// （upHost 非空）或有入站是自定义上游时才出现；节点没配上游、也
// 没有自定义入站时不出现，只看“出口方式”那行（直连）。但两份教程
// 都写成了无条件出现，1.4.51 真机复验时被当成缺失报上来。本版把
// 三处表述改准（TUTORIAL.md §2.9 与 §2.10、面板内教程页“上游代理”
// 一节、CHANGELOG v1.4.51 那节同句），渲染逻辑、入站三档、agent
// 0.1.13 一字未动。
//
// 覆盖：
//   - 版本断言 1.4.52。
//   - 文案条件 TestUpstreamRowDocs1452：三处教程表述都写明“只有节点
//     配了上游或有自定义上游的入站时才有这一行，两者都没有时不出现”。
//   - 取消按钮 TestAddCancelButton1452：手动添加入站表单与中转路由
//     表单底部都有“取消”按钮（btn secondary，同编辑表单做法），点
//     后直接关弹窗、不提交。

import (
	"os"
	"strings"
	"testing"
)

func TestVersion1452(t *testing.T) {
	if Version != "1.4.101" {
		t.Fatalf("Version 应为 1.4.70，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.101" {
		t.Fatalf("VERSION 文件应为 1.4.70，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestUpstreamRowDocs1452：三处教程表述都写明“走上游的入站”行的出现
// 条件（只有节点配了上游或有自定义上游的入站时才有这一行，两者都
// 没有时不出现），不再写成无条件出现。
func TestUpstreamRowDocs1452(t *testing.T) {
	// 仓库教程 TUTORIAL.md：§2.9 条目与 §2.10 三档说明两处。
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	tmd := string(tut)
	for _, want := range []string{
		"只有节点配了上游或有自定义上游的入站时才有这一行",
		"两者都没有时不出现",
	} {
		if strings.Count(tmd, want) < 2 {
			t.Fatalf("TUTORIAL.md 里条件表述应出现 2 次（§2.9 与 §2.10）：%s，实际 %d 次", want, strings.Count(tmd, want))
		}
	}
	// 面板内教程页（web/index.html 上游代理一节）。
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	for _, want := range []string{
		"只有节点配了上游或有自定义上游的入站时才有这一行",
		"两者都没有时不出现",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("面板内教程页缺条件表述：%s", want)
		}
	}
	// CHANGELOG：有 v1.4.52 一节，且 v1.4.51 那节同句已改准。
	cl, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	cls := string(cl)
	if !strings.Contains(cls, "## v1.4.52") {
		t.Fatalf("CHANGELOG.md 缺 v1.4.52 一节")
	}
	if !strings.Contains(cls, "只有节点配了上游或有自定义上游的入站时才出现") {
		t.Fatalf("CHANGELOG.md v1.4.51 那节同句未改准")
	}
}

// TestAddCancelButton1452：手动添加入站表单与中转路由表单底部都有
// “取消”按钮（btn secondary，与编辑入站表单同款做法），点后直接关
// 弹窗、不提交、不保存。两个表单都是克隆的 template，关弹窗即丢弃，
// 下次打开是全新表单。
func TestAddCancelButton1452(t *testing.T) {
	ih, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("读 index.html 失败：%v", err)
	}
	html := string(ih)
	for _, want := range []string{
		`id="nodes-ib-add-cancel"`,
		`id="nodes-relay-cancel"`,
		`添加入站</button><button class="btn secondary" type="button" id="nodes-ib-add-cancel">取消</button>`,
		`保存</button><button class="btn secondary" type="button" id="nodes-relay-cancel">取消</button>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("index.html 缺取消按钮：%s", want)
		}
	}
	aj, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("读 app.js 失败：%v", err)
	}
	js := string(aj)
	for _, want := range []string{
		`onIn(m, '#nodes-ib-add-cancel', 'click', closeModal)`,
		`onIn(m, '#nodes-relay-cancel', 'click', closeModal)`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js 缺取消接线：%s", want)
		}
	}
}
