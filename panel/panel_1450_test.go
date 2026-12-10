package main

// v1.4.50：节点详情弹窗右侧裁切真修——.modal-body 右缘留位改成常驻，
// 不再依赖 1.4.49 的启动探针（真机 Windows Chrome 上探针量出经典值、
// 类根本没挂上，修法没生效）。
//
// 覆盖：
//   - 版本断言 1.4.50（Version 与 panel/VERSION 文件一致）。
//   - style.css 的 .modal-body 常驻右内边距 18px；1.4.49 的叠加模式
//     值列规则已删掉；app.js 里不应再有探针函数与挂类逻辑（与
//     TestOverlayProbeRemoved1449 同口径，这里只守 CSS 一侧）。
//   - CHANGELOG 有 v1.4.50 一节，写明本次修法。

import (
	"os"
	"strings"
	"testing"
)

func TestVersion1450(t *testing.T) {
	if Version != "1.4.100" {
		t.Fatalf("Version 应为 1.4.50，实际 %q", Version)
	}
	vb, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读 VERSION 失败：%v", err)
	}
	if strings.TrimSpace(string(vb)) != "1.4.100" {
		t.Fatalf("VERSION 文件应为 1.4.50，实际 %q", strings.TrimSpace(string(vb)))
	}
}

// TestModalBodyPadding1450：.modal-body 右缘留位是常驻的，不再依赖
// 探针挂类——叠加滚动条（约 15px 宽）浮在 18px 内边距区里，盖不到
// .kv 值与上游表单 hint；经典滚动条模式下内容只是窄 18px。
func TestModalBodyPadding1450(t *testing.T) {
	cb, err := os.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("读 style.css 失败：%v", err)
	}
	css := string(cb)
	if !strings.Contains(css, ".modal-body{overflow-y:auto; min-height:0; scrollbar-gutter:stable; padding-right:18px}") {
		t.Fatalf("style.css 里 .modal-body 应有常驻右内边距规则（.modal-body{overflow-y:auto; min-height:0; scrollbar-gutter:stable; padding-right:18px}）")
	}
	if strings.Contains(css, ".overlay-scrollbars .modal-body .kv b{padding-right:18px}") {
		t.Fatalf("style.css 里 1.4.49 的叠加模式值列规则应已删掉")
	}
	if strings.Contains(css, ".overlay-scrollbars .modal-body") {
		t.Fatalf("style.css 里不应再有任何 .overlay-scrollbars .modal-body 规则")
	}
}

// TestChangelog1450：CHANGELOG 有 v1.4.50 一节，写明节点详情弹窗
// 裁切的真修（常驻右内边距、探针删除）与测试证据。
func TestChangelog1450(t *testing.T) {
	cb, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("读 CHANGELOG.md 失败：%v", err)
	}
	md := string(cb)
	if !strings.Contains(md, "### v1.4.50 更新") {
		t.Fatalf("CHANGELOG.md 里应有 ### v1.4.50 更新一节")
	}
	for _, want := range []string{
		"节点详情弹窗",
		"常驻",
		"探针",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.50 一节应提到：%s", want)
		}
	}
}
