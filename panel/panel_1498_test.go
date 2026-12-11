// ---------- v1.4.98：感叹号“!”说明弹窗不再顶掉底下弹窗 ----------

package main

import (
	"os"
	"strings"
	"testing"
)

// TestVersion1498 版本号与 VERSION 文件都是 1.4.103。
func TestVersion1498(t *testing.T) {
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

// TestChangelog1498 CHANGELOG 有 v1.4.103 一节（置顶，在 v1.4.102 之上），
// 写明 1.4.103 的内容（弹窗选、新建、radio）；v1.4.102 一节仍在下面，仍提七套主题、布局、液态玻璃（历史不动）；v1.4.101 一节仍在下面，仍提 液态玻璃、置顶栏、弹簧（历史不动）；v1.4.98 一节仍在下面，仍提
// 感叹号、说明弹窗、入站编辑（历史不动）；v1.4.97 一节仍在下面，仍提
// 普通、Flow、回填（历史不动）。
func TestChangelog1498(t *testing.T) {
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

	sec97 := s[strings.Index(s, "### v1.4.97"):]
	if i := strings.Index(sec97[10:], "\n### v"); i >= 0 {
		sec97 = sec97[:10+i]
	}
	for _, want := range []string{"普通", "Flow", "回填"} {
		if !strings.Contains(sec97, want) {
			t.Fatalf("CHANGELOG.md 的 v1.4.97 一节应仍提到：%s", want)
		}
	}
}

// TestTutorialVersion1498 仓库教程的版本现状句是 1.4.103，并提到感叹号
// 说明弹窗（关说明只关说明，入站编辑弹窗不被顶掉）。
func TestTutorialVersion1498(t *testing.T) {
	tut, err := os.ReadFile("../TUTORIAL.md")
	if err != nil {
		t.Fatalf("读 TUTORIAL.md 失败：%v", err)
	}
	if !strings.Contains(string(tut), "面板版本现状以 **1.4.103** 为准") {
		t.Fatal("TUTORIAL.md 版本现状句应是 1.4.103")
	}
	if !strings.Contains(string(tut), "感叹号") {
		t.Fatal("TUTORIAL.md 应提到感叹号说明弹窗")
	}
}
