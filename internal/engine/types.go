// Package engine 实现与界面框架解耦的纯 Go 文档编辑、多光标演算、括号/选区栈与快捷键状态机。
package engine

import "github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/keymap"

// TextRange 表示基于 UTF-8 字节偏移的闭开区间 [Start, End)，满足 0 <= Start <= End <= len(text)。
type TextRange struct {
	// Start 为区间起始字节偏移。
	Start int
	// End 为区间结束字节偏移（不包含该位置字节）。
	End int
}

// SelectionRange 表示带方向的光标或选区（Anchor 为锚点，Active 为活动光标端；两者相等表示折叠光标）。
type SelectionRange struct {
	// Anchor 为选区固定锚点字节偏移。
	Anchor int
	// Active 为当前光标活动端字节偏移。
	Active int
}

// ColumnCaretAnchor 记录可逆列光标扩展的基准状态，支持向下扩展后按反方向逐行收回。
type ColumnCaretAnchor struct {
	// AnchorLine 为最初触发列光标的起始行号（0-based）。
	AnchorLine int
	// HeadLine 为当前列光标延伸端所在行号（0-based）。
	HeadLine int
	// TargetColumn 为列光标记忆的目标字符列号（按 Unicode 字符数计数）。
	TargetColumn int
}

// OutlineItemKind 表示结构大纲条目的语法符号类别。
type OutlineItemKind string

const (
	OutlineInterface OutlineItemKind = "interface"
	OutlineClass     OutlineItemKind = "class"
	OutlineStruct    OutlineItemKind = "struct"
	OutlineFunction  OutlineItemKind = "function"
	OutlineMethod    OutlineItemKind = "method"
	OutlineProperty  OutlineItemKind = "property"
	OutlineVariable  OutlineItemKind = "variable"
	OutlineHeading   OutlineItemKind = "heading"
)

// OutlineItem 描述单个可跳转的代码结构大纲条目。
type OutlineItem struct {
	// ID 为条目在当前文档中的唯一标识。
	ID string
	// Name 为展示给用户的符号名称或标题文本。
	Name string
	// Kind 为符号类型标签。
	Kind OutlineItemKind
	// Depth 为缩进层级深度（0 表示顶层）。
	Depth int
	// Offset 为符号在文档中的 UTF-8 字节起始偏移。
	Offset int
	// Line 为符号所在行号（1-based，便于界面直接展示）。
	Line int
}

// OutlineState 表示大纲浮层的开关状态、条目集合与当前光标所在激活索引。
type OutlineState struct {
	// Open 指示大纲面板是否处于打开状态。
	Open bool
	// Items 为按偏移升序排列的大纲条目列表。
	Items []OutlineItem
	// ActiveIndex 为当前光标所在条目索引，无匹配时为 -1。
	ActiveIndex int
}

// ActiveOverlay 表示当前界面激活的交互浮层上下文（决定 Esc 优先关闭浮层还是折叠选区）。
type ActiveOverlay string

const (
	OverlayNone     ActiveOverlay = "none"
	OverlayFind     ActiveOverlay = "find"
	OverlayReplace  ActiveOverlay = "replace"
	OverlayGotoLine ActiveOverlay = "gotoLine"
	OverlayOutline  ActiveOverlay = "outline"
)

// TextEditResult 表示一次文本变更命令输出的新文本与新选区集合。
type TextEditResult struct {
	// Text 为编辑后的完整文档内容。
	Text string
	// Selections 为编辑后规范化的光标/选区集合。
	Selections []SelectionRange
}

// LanguageSemantics 抽象语言能力端口：向核心编辑器提供注释前缀、大纲、AST 作用域、非代码区间与格式化能力。
type LanguageSemantics interface {
	// ID 返回语言唯一标识（如 "go"、"typescript"、"json"、"markdown"、"plaintext"）。
	ID() string
	// Label 返回界面展示名称。
	Label() string
	// FileName 返回示例文件名（用于语法高亮提示与页头展示）。
	FileName() string
	// Sample 返回该语言的默认示例代码。
	Sample() string
	// Capabilities 返回该语言启用的能力集合，用于能力驱动的快捷键裁剪。
	Capabilities() map[keymap.LanguageFeature]bool
	// CommentPrefix 返回行注释前缀（无行注释能力时返回空字符串）。
	CommentPrefix() string
	// OutlineItems 提取当前文档的结构大纲列表。
	OutlineItems(text string) []OutlineItem
	// AstScopes 返回包含指定选区的语法树候选范围，用于 AST 逐层扩选。
	AstScopes(text string, sel TextRange) []TextRange
	// NonCodeRanges 返回注释与字符串字面量所在的非代码字节区间，供括号匹配跳过。
	NonCodeRanges(text string) []TextRange
	// FormatDocument 对文档执行格式化并尽量映射光标位置，同时返回格式化器说明。
	FormatDocument(text string, sels []SelectionRange) (nextText string, nextSels []SelectionRange, note string)
}

// PlainTextSemantics 为默认纯文本兜底实现：关闭注释/大纲/AST/格式化，扩选退化为词→行→段落→全文。
type PlainTextSemantics struct{}

// ID 返回纯文本模式标识。
func (PlainTextSemantics) ID() string { return "plaintext" }

// Label 返回纯文本展示名。
func (PlainTextSemantics) Label() string { return "Plain Text" }

// FileName 返回纯文本默认文件名。
func (PlainTextSemantics) FileName() string { return "notes.txt" }

// Sample 返回纯文本默认演示内容。
func (PlainTextSemantics) Sample() string {
	return "Plain Text Mode\n\nCapabilities disabled: Toggle Line Comment (Cmd+/), Outline (Cmd+F12), Format (Alt+Cmd+L).\nExpand Selection (Cmd+E) gracefully degrades to: word -> trimmed line -> full line -> paragraph -> document.\n\nTry multi-cursor column carets with Ctrl+Shift+Down / Up, or occurrence selection with Ctrl+G.\nKeep exploring bracket pairs like (alpha, [beta, {gamma}]) which still navigate cleanly.\n"
}

// Capabilities 返回空的语义能力集合。
func (PlainTextSemantics) Capabilities() map[keymap.LanguageFeature]bool {
	return map[keymap.LanguageFeature]bool{}
}

// CommentPrefix 纯文本无行注释前缀。
func (PlainTextSemantics) CommentPrefix() string { return "" }

// OutlineItems 纯文本无结构大纲。
func (PlainTextSemantics) OutlineItems(string) []OutlineItem { return nil }

// AstScopes 纯文本无 AST 作用域。
func (PlainTextSemantics) AstScopes(string, TextRange) []TextRange { return nil }

// NonCodeRanges 纯文本不跳过任何字符区间。
func (PlainTextSemantics) NonCodeRanges(string) []TextRange { return nil }

// FormatDocument 纯文本不支持格式化，原样返回。
func (PlainTextSemantics) FormatDocument(text string, sels []SelectionRange) (string, []SelectionRange, string) {
	return text, sels, ""
}
