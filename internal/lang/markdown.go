package lang

import (
	"fmt"
	"strings"

	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/engine"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/keymap"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	gmtext "github.com/yuin/goldmark/text"
)

// MarkdownSemantics 基于 yuin/goldmark AST 提供标题大纲、区块作用域扩选与文档空白整理能力。
type MarkdownSemantics struct{}

// ID 返回语言标识。
func (MarkdownSemantics) ID() string { return "markdown" }

// Label 返回界面展示名称。
func (MarkdownSemantics) Label() string { return "Markdown" }

// FileName 返回示例文件名。
func (MarkdownSemantics) FileName() string { return "guide.md" }

// Sample 返回内置 Markdown 演示文档。
func (MarkdownSemantics) Sample() string {
	return `# IDEA Keymap Guide

## Navigation & Smart Home

Use ` + "`Cmd+Left`" + ` to toggle between indentation and column zero.
Jump directly to any line with ` + "`Cmd+G`" + `, or switch outlines via ` + "`Cmd+F12`" + `.

### Multi-Caret Workflow

- Extend column carets with ` + "`Ctrl+Shift+Down`" + ` and retract with ` + "`Ctrl+Shift+Up`" + `.
- Match occurrences incrementally via ` + "`Ctrl+G`" + ` and revert with ` + "`Ctrl+Shift+G`" + `.

## Structural Selection

Press ` + "`Cmd+E`" + ` to expand from word -> inline -> block -> section -> document.
`
}

// Capabilities 声明 Markdown 支持大纲、AST 与格式化（不启用行注释以演示部分能力裁剪）。
func (MarkdownSemantics) Capabilities() map[keymap.LanguageFeature]bool {
	return map[keymap.LanguageFeature]bool{
		keymap.FeatureOutline: true,
		keymap.FeatureAST:     true,
		keymap.FeatureFormat:  true,
	}
}

// CommentPrefix Markdown 不使用单行前缀注释，返回空串。
func (MarkdownSemantics) CommentPrefix() string { return "" }

// OutlineItems 使用 goldmark 解析 Markdown 文档 AST 并提取多级标题大纲。
func (MarkdownSemantics) OutlineItems(text string) []engine.OutlineItem {
	src := []byte(text)
	doc := goldmark.New().Parser().Parse(gmtext.NewReader(src))
	var items []engine.OutlineItem
	seq := 0

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		h, ok := n.(*ast.Heading)
		if !ok {
			return ast.WalkContinue, nil
		}
		var titleBuf strings.Builder
		offset := -1
		for c := h.FirstChild(); c != nil; c = c.NextSibling() {
			if t, ok := c.(*ast.Text); ok {
				if offset < 0 {
					offset = t.Segment.Start
				}
				titleBuf.Write(t.Segment.Value(src))
			} else if cs, ok := c.(*ast.CodeSpan); ok {
				for gc := cs.FirstChild(); gc != nil; gc = gc.NextSibling() {
					if gt, ok := gc.(*ast.Text); ok {
						if offset < 0 {
							offset = gt.Segment.Start
						}
						titleBuf.Write(gt.Segment.Value(src))
					}
				}
			}
		}
		if offset < 0 {
			lines := h.Lines()
			if lines.Len() > 0 {
				offset = lines.At(0).Start
			} else {
				offset = 0
			}
		}
		title := strings.TrimSpace(titleBuf.String())
		if title == "" {
			title = fmt.Sprintf("Heading %d", h.Level)
		}
		line, _ := engine.LineAndColumn(offset, text)
		seq++
		items = append(items, engine.OutlineItem{
			ID:     fmt.Sprintf("md-%d", seq),
			Name:   title,
			Kind:   engine.OutlineHeading,
			Depth:  max(0, h.Level-1),
			Offset: offset,
			Line:   line + 1,
		})
		return ast.WalkSkipChildren, nil
	})
	return items
}

// AstScopes 通过 goldmark AST 提取行内代码、段落、列表项与标题区块的范围作为扩选候选。
func (MarkdownSemantics) AstScopes(text string, sel engine.TextRange) []engine.TextRange {
	src := []byte(text)
	doc := goldmark.New().Parser().Parse(gmtext.NewReader(src))
	var scopes []engine.TextRange

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || n.Type() == ast.TypeDocument {
			return ast.WalkContinue, nil
		}
		if lines := n.Lines(); lines != nil && lines.Len() > 0 {
			start := lines.At(0).Start
			end := lines.At(lines.Len() - 1).Stop
			if start <= sel.Start && end >= sel.End {
				scopes = append(scopes, engine.TextRange{Start: start, End: end})
			}
		}
		if t, ok := n.(*ast.Text); ok {
			start, end := t.Segment.Start, t.Segment.Stop
			if start <= sel.Start && end >= sel.End {
				scopes = append(scopes, engine.TextRange{Start: start, End: end})
			}
		}
		return ast.WalkContinue, nil
	})
	return scopes
}

// NonCodeRanges 识别 Markdown 反引号围栏代码块以外的纯文本无需额外排除。
func (MarkdownSemantics) NonCodeRanges(string) []engine.TextRange { return nil }

// FormatDocument 规范化 Markdown 段落空行与行尾空白。
func (MarkdownSemantics) FormatDocument(text string, sels []engine.SelectionRange) (string, []engine.SelectionRange, string) {
	lines := strings.Split(text, "\n")
	var out []string
	blankRun := 0
	for _, line := range lines {
		trimmedRight := strings.TrimRight(line, " \t\r")
		if trimmedRight == "" {
			blankRun++
			if blankRun <= 1 {
				out = append(out, "")
			}
			continue
		}
		blankRun = 0
		out = append(out, trimmedRight)
	}
	nextText := strings.Join(out, "\n")
	if !strings.HasSuffix(nextText, "\n") {
		nextText += "\n"
	}
	return nextText, remapSelectionsByLineCol(text, nextText, sels), "Markdown 空白与段落规范化"
}
