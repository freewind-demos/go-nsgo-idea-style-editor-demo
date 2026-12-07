package lang_test

import (
	"strings"
	"testing"

	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/engine"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/keymap"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/lang"
)

// TestGoAstAndFormat 验证 Go 语言端口的 AST 大纲、NonCodeRanges 扫描与 gofmt 格式化。
func TestGoAstAndFormat(t *testing.T) {
	g := lang.GoSemantics{}
	items := g.OutlineItems(g.Sample())
	if len(items) < 4 {
		t.Fatalf("Go 大纲条目数量不足: got=%d", len(items))
	}

	messy := "package p\nfunc f( ){\nreturn\n}\n"
	formatted, sels, note := g.FormatDocument(messy, []engine.SelectionRange{engine.Collapsed(10)})
	if !strings.Contains(formatted, "func f() {\n\treturn\n}") {
		t.Fatalf("gofmt 格式化结果异常: %q", formatted)
	}
	if len(sels) != 1 || note == "" {
		t.Fatalf("格式化返回状态异常: sels=%+v note=%q", sels, note)
	}
}

// TestJSONAndMarkdownCapabilityPruning 验证 JSON 与 Markdown 各自开启大纲/格式化且禁用行注释。
func TestJSONAndMarkdownCapabilityPruning(t *testing.T) {
	j := lang.JSONSemantics{}
	if j.Capabilities()[keymap.FeatureComment] {
		t.Fatalf("JSON 不应开启行注释能力")
	}
	if len(j.OutlineItems(j.Sample())) == 0 {
		t.Fatalf("JSON 应提取对象键大纲")
	}
	formattedJSON, _, _ := j.FormatDocument(`{"b":1,"a":[2,3]}`, nil)
	if !strings.Contains(formattedJSON, "\n  \"a\": [") {
		t.Fatalf("JSON 格式化异常: %q", formattedJSON)
	}

	m := lang.MarkdownSemantics{}
	if m.Capabilities()[keymap.FeatureComment] {
		t.Fatalf("Markdown 不应开启单行前缀注释能力")
	}
	headings := m.OutlineItems(m.Sample())
	if len(headings) < 3 {
		t.Fatalf("Markdown 应通过 goldmark AST 提取多级标题: got=%d", len(headings))
	}
}
