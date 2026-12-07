package main

// 面板 1.4.82：修搜索框中文输入法输入——1.4.81 的搜索框每敲一个键就整棵树
// 重渲染一次，搜索框自己也被销毁重建；英文靠事后恢复焦点与光标勉强能用，
// 中文拼音输入法走 composition 组词时每敲一个键就打断一次，候选框消失、
// 字打不出来。本版 input 事件先判 e.isComposing，组词中不重渲染；再加
// compositionend 监听，组词结束后再跑一次过滤。过滤逻辑、折叠／分页／
// 勾选语义、搜索框位置与样式一点不动。
// Go 逻辑没有可测的后端改动；这里只钉 CHANGELOG 一节与 app.js 接线。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersion1482(t *testing.T) {
	// 版本四件套由 panel_1477_test.go 覆盖；这里只钉本版新增的
	// CHANGELOG 一节（置顶，在 v1.4.81 之上，提到中文／输入法）。
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.82") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.82 一节")
	}
	if strings.Index(s, "### v1.4.82") > strings.Index(s, "### v1.4.81") {
		t.Fatal("CHANGELOG.md 里 v1.4.82 一节应在 v1.4.81 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.82"):]
	for _, want := range []string{"中文", "输入法"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.82 一节应提到：%s", want)
		}
	}
}

func TestSubEditTreeIme1482(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	s := string(b)
	// 组词守卫＋组词结束后再过滤：两处接线都在。
	for _, want := range []string{
		"if (e.isComposing) return;",
		"si.addEventListener('compositionend'",
		"const applySearch = () => {",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 的搜索框应有输入法组词处理：%s", want)
		}
	}
	// 树本身的接线与勾选语义原样：搜索框、折叠、分页、收口逻辑都在。
	for _, want := range []string{
		"data-tree-search",
		"function subTreeStoredPageSize()",
		"function subEditTreeSelection(checked)",
		"clearInboundKeys(pid + ':')",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 的勾选树接线应原样保留：%s", want)
		}
	}
	// 分组详情弹窗的两个搜索框不动：它们只重写列表容器（listEl.innerHTML），
	// 搜索框在容器外面，不会被销毁——input 处理原样在场。
	for _, want := range []string{
		"memberSearch = e.target.value; renderMemberList();",
		"addSearch = e.target.value; renderAddList();",
		"box.querySelector('[data-detail-member-list]')",
		"box.querySelector('[data-detail-add-list]')",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 的分组详情搜索框应原样保留：%s", want)
		}
	}
	// “发到节点”弹窗与 wireListSearch 不动：它们只重渲染列表容器。
	if !strings.Contains(s, `id="assign-search"`) || !strings.Contains(s, "function wireListSearch(sel, onInput)") {
		t.Fatal("app.js 里 #assign-search 与 wireListSearch 应原样在场")
	}
}
