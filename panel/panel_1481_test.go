package main

// 面板 1.4.81：订阅编辑树改成可折叠＋搜索＋分页——只改视图，勾选语义不动。
// 三个弹窗（编辑分组／编辑订阅用户／编辑独立合并订阅）共用 renderSubEditTree，
// 以前整棵树全展开平铺，几十个节点 × 3 入站就是上百行；本版按节点折叠、
// 按面板折叠、加搜索框、每面板节点分页（10/20/50/100，默认 10，记住条数）。
// Go 逻辑没有可测的后端改动；这里只钉 CHANGELOG 一节与 app.js／style.css 接线。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersion1481(t *testing.T) {
	// 版本四件套由 panel_1477_test.go 覆盖；这里只钉本版新增的
	// CHANGELOG 一节（置顶，在 v1.4.80 之上，提到折叠／分页／搜索）。
	b, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	s := string(b)
	if !strings.Contains(s, "### v1.4.81") {
		t.Fatal("CHANGELOG.md 里应有 ### v1.4.81 一节")
	}
	if strings.Index(s, "### v1.4.81") > strings.Index(s, "### v1.4.80") {
		t.Fatal("CHANGELOG.md 里 v1.4.81 一节应在 v1.4.80 之上（置顶）")
	}
	sec := s[strings.Index(s, "### v1.4.81"):]
	for _, want := range []string{"折叠", "分页", "搜索"} {
		if !strings.Contains(sec, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.81 一节应提到：%s", want)
		}
	}
}

func TestSubEditTreeFrontend1481(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("web", "app.js"))
	if err != nil {
		t.Fatalf("读 web/app.js 失败：%v", err)
	}
	s := string(b)
	// 五点都在：节点折叠、面板折叠、搜索框、分页、条数自定义＋小结。
	for _, want := range []string{
		"function subTreeStoredPageSize()",
		"data-tree-search",
		"data-panel-toggle",
		"data-node-toggle",
		"data-tree-summary",
		"data-panel-summary",
		"data-node-summary",
		"pagerHtml(pg.total, pg.cur, pg.totalPages, 'subtreep'",
		"wirePager(container, ns, info.cur, info.totalPages",
		"savePageSize(v); pageSize = v;",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 的勾选树应有：%s", want)
		}
	}
	// 勾选语义不动：键格式、收口逻辑、半选态、入站清键、勾入站自动勾父节点都在。
	for _, want := range []string{
		"function subEditTreeSelection(checked)",
		"function subEditTreeNodeIDs(checked)",
		"function isSubTreeItemKey(key)",
		"cb.indeterminate",
		"clearInboundKeys(pid + ':')",
		"checked[nodeKey] = true",
		"不勾入站 = 该节点全部入站",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("app.js 的勾选语义应原样保留：%s", want)
		}
	}
	// “发到节点”弹窗这次不动：它的搜索框与四级口径原样，没有沾上树的折叠／分页。
	if !strings.Contains(s, "function openNodeAssignModal(") || !strings.Contains(s, `id="assign-search"`) {
		t.Fatal("app.js 里 openNodeAssignModal 与 #assign-search 应原样在场")
	}
	css, err := os.ReadFile(filepath.Join("web", "style.css"))
	if err != nil {
		t.Fatalf("读 web/style.css 失败：%v", err)
	}
	for _, want := range []string{".subtree-head", ".subtree-toggle", "[data-tree-search]"} {
		if !strings.Contains(string(css), want) {
			t.Fatalf("style.css 应有勾选树折叠样式：%s", want)
		}
	}
}
