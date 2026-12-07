package lang

import (
	"slices"
	"strings"

	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/engine"
)

// Registry 维护当前 Demo 支持的全部语言插件列表与按 ID 查找逻辑。
type Registry struct {
	languages []engine.LanguageSemantics
	byID      map[string]engine.LanguageSemantics
}

// NewRegistry 创建包含 TypeScript、Go、JSON、Markdown 与 Plain Text 的默认语言注册表。
func NewRegistry() *Registry {
	langs := []engine.LanguageSemantics{
		TypeScriptSemantics{},
		GoSemantics{},
		JSONSemantics{},
		MarkdownSemantics{},
		engine.PlainTextSemantics{},
	}
	byID := make(map[string]engine.LanguageSemantics, len(langs))
	for _, l := range langs {
		byID[l.ID()] = l
	}
	return &Registry{languages: langs, byID: byID}
}

// All 返回按默认展示顺序排列的全部语言端口。
func (r *Registry) All() []engine.LanguageSemantics {
	return slices.Clone(r.languages)
}

// Get 根据语言 ID 返回对应语言端口；未找到时回退到纯文本兜底实现。
func (r *Registry) Get(id string) engine.LanguageSemantics {
	if l, ok := r.byID[id]; ok {
		return l
	}
	return engine.PlainTextSemantics{}
}

// offsetInRanges 判断指定字节偏移是否落入区间列表中。
func offsetInRanges(offset int, ranges []engine.TextRange) bool {
	for _, r := range ranges {
		if offset >= r.Start && offset < r.End {
			return true
		}
	}
	return false
}

// trimTrailingWhitespace 清理每行末尾多余空白并同步修正光标位置。
func trimTrailingWhitespace(text string, sels []engine.SelectionRange) (string, []engine.SelectionRange) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t\r")
	}
	nextText := strings.Join(lines, "\n")
	return nextText, remapSelectionsByLineCol(text, nextText, sels)
}

// formatBraceIndentedCode 按大括号嵌套深度整理缩进并清理行尾空白。
func formatBraceIndentedCode(text string, indentWidth int, nonCode []engine.TextRange) string {
	lines := strings.Split(text, "\n")
	bounds := engine.ComputeLineBounds(text)
	depth := 0
	out := make([]string, len(lines))
	for idx, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			out[idx] = ""
			continue
		}
		leadingClose := 0
		for _, ch := range trimmed {
			if ch == '}' || ch == ']' || ch == ')' {
				leadingClose++
			} else {
				break
			}
		}
		lineDepth := max(0, depth-leadingClose)
		out[idx] = strings.Repeat(" ", lineDepth*indentWidth) + trimmed

		if idx < len(bounds) {
			b := bounds[idx]
			for pos := b.Start; pos < b.End; pos++ {
				if offsetInRanges(pos, nonCode) {
					continue
				}
				switch text[pos] {
				case '{', '[', '(':
					depth++
				case '}', ']', ')':
					if depth > 0 {
						depth--
					}
				}
			}
		}
	}
	res := strings.Join(out, "\n")
	if !strings.HasSuffix(res, "\n") {
		res += "\n"
	}
	return res
}

// remapSelectionsByLineCol 在格式化重排文本后按行列坐标尽量保真恢复光标选区。
func remapSelectionsByLineCol(oldText, newText string, sels []engine.SelectionRange) []engine.SelectionRange {
	if len(sels) == 0 {
		return []engine.SelectionRange{engine.Collapsed(0)}
	}
	out := make([]engine.SelectionRange, len(sels))
	for i, sel := range sels {
		aLine, aCol := engine.LineAndRuneColumn(sel.Anchor, oldText)
		hLine, hCol := engine.LineAndRuneColumn(sel.Active, oldText)
		out[i] = engine.SelectionRange{
			Anchor: engine.OffsetAtRuneColumn(aLine, aCol, newText),
			Active: engine.OffsetAtRuneColumn(hLine, hCol, newText),
		}
	}
	return engine.NormalizeSelections(out, len(newText))
}
