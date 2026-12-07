package lang

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/engine"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/keymap"
)

// TypeScriptSemantics 基于 chroma/v2 词法切分与结构化扫描实现 TypeScript 的大纲、AST 扩选与非代码区间识别。
type TypeScriptSemantics struct{}

// ID 返回语言标识。
func (TypeScriptSemantics) ID() string { return "typescript" }

// Label 返回界面展示名称。
func (TypeScriptSemantics) Label() string { return "TypeScript" }

// FileName 返回示例文件名。
func (TypeScriptSemantics) FileName() string { return "taskFormatter.ts" }

// Sample 返回 TypeScript 演示源码，包含 interface、class、function 与嵌套括号表达式。
func (TypeScriptSemantics) Sample() string {
	return `// TypeScript 示例：展示结构大纲、AST 扩选与括号栈导航
interface TaskItem {
  id: string;
  title: string;
  priority: 'high' | 'normal';
  done: boolean;
}

class TaskFormatter {
  private readonly prefix: string;

  constructor(prefix = '[IDEA]') {
    this.prefix = prefix;
  }

  format(items: TaskItem[]): string {
    const active = items.filter((item) => !item.done);
    return active
      .map((item) => {
        const tag = item.priority === 'high' ? '(URGENT)' : '(NORMAL)';
        return ` + "`${this.prefix} ${tag} ${item.title.trim()}`" + `;
      })
      .join('\n');
  }
}

export function previewTasks(items: TaskItem[]): string {
  const formatter = new TaskFormatter('[DEMO]');
  return formatter.format(items);
}
`
}

// Capabilities 声明 TypeScript 支持注释、大纲、AST 扩选与格式化。
func (TypeScriptSemantics) Capabilities() map[keymap.LanguageFeature]bool {
	return map[keymap.LanguageFeature]bool{
		keymap.FeatureComment: true,
		keymap.FeatureOutline: true,
		keymap.FeatureAST:     true,
		keymap.FeatureFormat:  true,
	}
}

// CommentPrefix 返回 TypeScript 的行注释前缀。
func (TypeScriptSemantics) CommentPrefix() string { return "//" }

var (
	tsInterfaceRe = regexp.MustCompile(`^(?:export\s+)?interface\s+([A-Za-z_$][\w$]*)`)
	tsClassRe     = regexp.MustCompile(`^(?:export\s+)?(?:abstract\s+)?class\s+([A-Za-z_$][\w$]*)`)
	tsFuncRe      = regexp.MustCompile(`^(?:export\s+)?(?:async\s+)?function\s+([A-Za-z_$][\w$]*)\s*\(`)
	tsMethodRe    = regexp.MustCompile(`^(?:public|private|protected|static|async|\s)*([A-Za-z_$][\w$]*)\s*\([^;]*\)\s*(?::\s*[^\{]+)?\{`)
)

// OutlineItems 解析 TypeScript 源码提取 interface、class、method 与顶层 function 大纲条目。
func (TypeScriptSemantics) OutlineItems(text string) []engine.OutlineItem {
	bounds := engine.ComputeLineBounds(text)
	nonCode := (TypeScriptSemantics{}).NonCodeRanges(text)
	var items []engine.OutlineItem
	seq := 0
	classDepth := -1
	braceDepth := 0

	for lineIdx, b := range bounds {
		lineText := text[b.Start:b.End]
		trimmed := strings.TrimSpace(lineText)
		if trimmed != "" && !offsetInRanges(b.Start, nonCode) {
			if m := tsInterfaceRe.FindStringSubmatch(trimmed); m != nil {
				seq++
				items = append(items, engine.OutlineItem{
					ID:     fmt.Sprintf("ts-%d", seq),
					Name:   m[1],
					Kind:   engine.OutlineInterface,
					Depth:  0,
					Offset: b.Start + strings.Index(lineText, m[1]),
					Line:   lineIdx + 1,
				})
			} else if m := tsClassRe.FindStringSubmatch(trimmed); m != nil {
				seq++
				classDepth = braceDepth
				items = append(items, engine.OutlineItem{
					ID:     fmt.Sprintf("ts-%d", seq),
					Name:   m[1],
					Kind:   engine.OutlineClass,
					Depth:  0,
					Offset: b.Start + strings.Index(lineText, m[1]),
					Line:   lineIdx + 1,
				})
			} else if m := tsFuncRe.FindStringSubmatch(trimmed); m != nil {
				seq++
				items = append(items, engine.OutlineItem{
					ID:     fmt.Sprintf("ts-%d", seq),
					Name:   m[1],
					Kind:   engine.OutlineFunction,
					Depth:  0,
					Offset: b.Start + strings.Index(lineText, m[1]),
					Line:   lineIdx + 1,
				})
			} else if classDepth >= 0 && braceDepth == classDepth+1 {
				if m := tsMethodRe.FindStringSubmatch(trimmed); m != nil && m[1] != "if" && m[1] != "for" && m[1] != "while" && m[1] != "switch" {
					seq++
					items = append(items, engine.OutlineItem{
						ID:     fmt.Sprintf("ts-%d", seq),
						Name:   m[1],
						Kind:   engine.OutlineMethod,
						Depth:  1,
						Offset: b.Start + strings.Index(lineText, m[1]),
						Line:   lineIdx + 1,
					})
				}
			}
		}

		for i := b.Start; i < b.End; i++ {
			if offsetInRanges(i, nonCode) {
				continue
			}
			if text[i] == '{' {
				braceDepth++
			} else if text[i] == '}' {
				braceDepth--
				if classDepth >= 0 && braceDepth <= classDepth {
					classDepth = -1
				}
			}
		}
	}
	return items
}

// AstScopes 结合 Chroma 词法跨度（字符串与注释）以及大括号块作用域返回扩选候选列表。
func (TypeScriptSemantics) AstScopes(text string, sel engine.TextRange) []engine.TextRange {
	var scopes []engine.TextRange
	lexer := lexers.Get("typescript")
	if lexer != nil {
		if it, err := lexer.Tokenise(nil, text); err == nil {
			offset := 0
			for tok := it(); tok != chroma.EOF; tok = it() {
				end := offset + len(tok.Value)
				// 跳过纯空白节点及孤立标点（如 {、}、(、)、[、]），避免抢占块内容或语法节点选区。
				if strings.TrimSpace(tok.Value) != "" && tok.Type != chroma.Punctuation && !isSinglePunct(tok.Value) && offset <= sel.Start && end >= sel.End {
					scopes = append(scopes, engine.TextRange{Start: offset, End: end})
					if tok.Type.InCategory(chroma.LiteralString) && end-offset >= 2 {
						scopes = append(scopes, engine.TextRange{Start: offset + 1, End: end - 1})
					}
				}
				offset = end
			}
		}
	}

	// 补充从声明关键字起直到闭合大括号的完整块级声明区间。
	nonCode := (TypeScriptSemantics{}).NonCodeRanges(text)
	bounds := engine.ComputeLineBounds(text)
	for _, b := range bounds {
		trimmed := strings.TrimSpace(text[b.Start:b.End])
		if strings.HasPrefix(trimmed, "interface ") || strings.HasPrefix(trimmed, "class ") ||
			strings.HasPrefix(trimmed, "export ") || strings.HasPrefix(trimmed, "function ") {
			openIdx := strings.IndexByte(text[b.Start:], '{')
			if openIdx >= 0 {
				absOpen := b.Start + openIdx
				if closeOff, ok := engine.FindMatchingBracketOffset(absOpen, text, nonCode); ok {
					scopes = append(scopes, engine.TextRange{Start: b.Start, End: closeOff + 1})
				}
			}
		}
	}
	return scopes
}

// NonCodeRanges 利用 Chroma TypeScript 词法器提取注释和字符串/模板字面量区间。
func (TypeScriptSemantics) NonCodeRanges(text string) []engine.TextRange {
	lexer := lexers.Get("typescript")
	if lexer == nil {
		return nil
	}
	it, err := lexer.Tokenise(nil, text)
	if err != nil {
		return nil
	}
	var ranges []engine.TextRange
	offset := 0
	for tok := it(); tok != chroma.EOF; tok = it() {
		end := offset + len(tok.Value)
		if tok.Type.InCategory(chroma.Comment) || tok.Type.InCategory(chroma.LiteralString) {
			if end > offset {
				ranges = append(ranges, engine.TextRange{Start: offset, End: end})
			}
		}
		offset = end
	}
	return ranges
}

// isSinglePunct 判断文本是否为孤立的单字符定界符或标点。
func isSinglePunct(s string) bool {
	return len(s) == 1 && strings.ContainsAny(s, "{}()[].,;:")
}

// FormatDocument 对 TypeScript 源码执行基于括号深度与行尾空白清理的缩进格式化。
func (TypeScriptSemantics) FormatDocument(text string, sels []engine.SelectionRange) (string, []engine.SelectionRange, string) {
	formatted := formatBraceIndentedCode(text, 2, (TypeScriptSemantics{}).NonCodeRanges(text))
	return formatted, remapSelectionsByLineCol(text, formatted, sels), "TS 结构化缩进格式化"
}
