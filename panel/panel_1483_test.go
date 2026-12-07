package main

// 面板 1.4.83：分组编辑弹窗的成员（订阅用户）列表加搜索＋分页＋跳页＋
// 每页条数——以前一行一个复选框平铺，人一多就占满弹窗。本版：搜索框按用户
// 名过滤；分页单位是用户行；跳页输页码回车即跳；条数 10/20/50/100 默认 10，
// 与勾选树共用同一个 localStorage 键。关键修法：勾选不再读页面上的框——
// 翻页后别的页的框不在 DOM 里，保存时读 DOM 会丢勾选；改成勾选用一个集合
// 单独记着（事实来源），渲染按集合画 checked，点框改集合，保存时读集合。
// 成员搜索框带 1.4.82 同款组词守卫（isComposing＋compositionend）。
// Go 逻辑没有可测的后端改动；这里只钉 CHANGELOG 一节与 app.js 接线。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersion1483(t *testing.T) {
	// 版本四件套由 panel_1477_test.go 覆盖；这里只钉本版新增的
	// CHANGELOG 一节（置顶，在 v1.4.82 之上，提到成员／分页）。
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.83") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.83 一节")
	}
	if strings.Index(s, "### v1.4.83") > strings.Index(s, "### v1.4.82") {
		t.Fatal("CHANGELOG.md 里 v1.4.83 一节应在 v1.4.82 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.83"):]
	for _, want := range []string{"成员", "分页"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.83 一节应提到：%s", want)
		}
	}
}

func TestGroupMembersPaging1483(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	s := string(b)
	// 成员列表：搜索框＋分页条＋小结都在。
	for _, want := range []string{
		"data-member-search",
		"data-member-summary",
		"pagerHtml(pg.total, pg.cur, pg.totalPages, 'membersub'",
		"wirePager(memBox, 'membersub'",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 的成员列表应有搜索＋分页接线：%s", want)
		}
	}
	// 勾选存在集合里（事实来源）：初值是当前组成员，渲染按集合画 checked，
	// 点框改集合，保存读集合。
	for _, want := range []string{
		"const selectedMemberIds = new Set(",
		"selectedMemberIds.has(u.id)",
		"if (cb.checked) selectedMemberIds.add(id); else selectedMemberIds.delete(id);",
		"Array.from(selectedMemberIds).map((id) => ({ kind: 'user', id }))",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 的成员勾选应走 selectedMemberIds 集合：%s", want)
		}
	}
	// 保存绝不能再读页面上的框（翻页后别的页的框不在 DOM 里，读了会丢勾选）。
	if strings.Contains(s, "$$('[data-group-member-user]', m).filter((cb) => cb.checked)") {
		t.Fatal("app.js 保存成员时不应再读页面上的复选框，应读 selectedMemberIds 集合")
	}
	// 成员搜索框带 1.4.82 同款组词守卫：树＋成员两处都应有 compositionend。
	if strings.Count(s, "addEventListener('compositionend'") < 2 {
		t.Fatal("app.js 里 compositionend 监听应至少有两处（勾选树＋成员搜索框）")
	}
	if !strings.Contains(s, "if (e.isComposing) return;") {
		t.Fatal("app.js 的搜索框应有 isComposing 组词守卫")
	}
	// 勾选树与组详情页不动：树的接线、详情页两个搜索框原样在场。
	for _, want := range []string{
		"data-tree-search",
		"function renderSubEditTree(",
		"memberSearch = e.target.value; renderMemberList();",
		"addSearch = e.target.value; renderAddList();",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 的勾选树／组详情页接线应原样保留：%s", want)
		}
	}
	// 保存仍把成员＋落地选择＋后端节点一起发出去。
	if !strings.Contains(s, "selection, members, backend_node_ids") {
		t.Fatal("app.js 保存分组时仍应带 selection、members、backend_node_ids")
	}
}
