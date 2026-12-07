package lang

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/engine"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/keymap"
)

// JSONSemantics 提供纯 Go JSON 结构大纲、字符串与键值作用域扩选及 json.Indent 格式化（不支持行注释以演示能力裁剪）。
type JSONSemantics struct{}

// ID 返回语言标识。
func (JSONSemantics) ID() string { return "json" }

// Label 返回界面展示名称。
func (JSONSemantics) Label() string { return "JSON" }

// FileName 返回示例文件名。
func (JSONSemantics) FileName() string { return "keymap.json" }

// Sample 返回内置 JSON 演示数据。
func (JSONSemantics) Sample() string {
	return `{
  "editor": {
    "style": "IDEA",
    "tabSize": 2,
    "smartHome": true,
    "features": ["multi-caret", "ast-selection", "bracket-stack"]
  },
  "capabilities": {
    "comment": false,
    "outline": true,
    "ast": true,
    "format": true
  }
}
`
}

// Capabilities 声明 JSON 支持大纲、AST 与格式化，但不支持行注释。
func (JSONSemantics) Capabilities() map[keymap.LanguageFeature]bool {
	return map[keymap.LanguageFeature]bool{
		keymap.FeatureOutline: true,
		keymap.FeatureAST:     true,
		keymap.FeatureFormat:  true,
	}
}

// CommentPrefix JSON 标准不支持行注释，返回空串以触发快捷键裁剪。
func (JSONSemantics) CommentPrefix() string { return "" }

// jsonSpan 记录 JSON 扫描出的单个字符串字面量区间及其在对象中的键角色信息。
type jsonStringSpan struct {
	start, end int
	isKey      bool
	depth      int
	value      string
}

// scanJSONStrings 扫描 JSON 字符串字面量，区分对象键名与普通字符串值。
func scanJSONStrings(text string) []jsonStringSpan {
	var spans []jsonStringSpan
	depth := 0
	for i := 0; i < len(text); i++ {
		ch := text[i]
		switch ch {
		case '{', '[':
			depth++
		case '}', ']':
			if depth > 0 {
				depth--
			}
		case '"':
			start := i
			i++
			var buf strings.Builder
			for i < len(text) {
				if text[i] == '\\' && i+1 < len(text) {
					buf.WriteByte(text[i])
					buf.WriteByte(text[i+1])
					i += 2
					continue
				}
				if text[i] == '"' {
					break
				}
				buf.WriteByte(text[i])
				i++
			}
			end := min(len(text), i+1)
			j := end
			for j < len(text) && (text[j] == ' ' || text[j] == '\t' || text[j] == '\r' || text[j] == '\n') {
				j++
			}
			isKey := j < len(text) && text[j] == ':'
			spans = append(spans, jsonStringSpan{
				start: start,
				end:   end,
				isKey: isKey,
				depth: max(0, depth-1),
				value: buf.String(),
			})
		}
	}
	return spans
}

// OutlineItems 提取 JSON 中全部对象键路径作为结构大纲条目。
func (JSONSemantics) OutlineItems(text string) []engine.OutlineItem {
	spans := scanJSONStrings(text)
	var items []engine.OutlineItem
	seq := 0
	for _, sp := range spans {
		if !sp.isKey || sp.value == "" {
			continue
		}
		line, _ := engine.LineAndColumn(sp.start, text)
		seq++
		items = append(items, engine.OutlineItem{
			ID:     fmt.Sprintf("json-%d", seq),
			Name:   sp.value,
			Kind:   engine.OutlineProperty,
			Depth:  sp.depth,
			Offset: sp.start,
			Line:   line + 1,
		})
	}
	return items
}

// AstScopes 提供字符串内容、完整引号字符串与整行键值对作用域候选。
func (JSONSemantics) AstScopes(text string, sel engine.TextRange) []engine.TextRange {
	var scopes []engine.TextRange
	for _, sp := range scanJSONStrings(text) {
		if sp.start <= sel.Start && sp.end >= sel.End {
			scopes = append(scopes, engine.TextRange{Start: sp.start, End: sp.end})
			if sp.end-sp.start >= 2 {
				scopes = append(scopes, engine.TextRange{Start: sp.start + 1, End: sp.end - 1})
			}
		}
	}
	return scopes
}

// NonCodeRanges 返回全部 JSON 字符串字节区间，防止字符串内部的括号参与匹配。
func (JSONSemantics) NonCodeRanges(text string) []engine.TextRange {
	spans := scanJSONStrings(text)
	out := make([]engine.TextRange, len(spans))
	for i, sp := range spans {
		out[i] = engine.TextRange{Start: sp.start, End: sp.end}
	}
	return out
}

// FormatDocument 使用标准库 json.Indent 格式化 JSON 文档。
func (JSONSemantics) FormatDocument(text string, sels []engine.SelectionRange) (string, []engine.SelectionRange, string) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(text), "", "  "); err != nil {
		cleanText, cleanSels := trimTrailingWhitespace(text, sels)
		return cleanText, cleanSels, "JSON 解析失败（已清理行尾空白）"
	}
	buf.WriteByte('\n')
	nextText := buf.String()
	return nextText, remapSelectionsByLineCol(text, nextText, sels), "encoding/json.Indent"
}
