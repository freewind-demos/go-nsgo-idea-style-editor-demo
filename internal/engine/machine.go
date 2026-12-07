package engine

import (
	"slices"

	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/keymap"
)

// DocumentState 保存编辑器的完整纯函数状态：文本、多光标、浮层状态、大纲与四大可逆历史栈。
type DocumentState struct {
	// Text 为当前文档完整文本。
	Text string
	// Selections 为当前规范化的光标/选区列表（下标 0 为当前主选区）。
	Selections []SelectionRange
	// EditorFocused 指示主编辑器当前是否拥有键盘焦点。
	EditorFocused bool
	// ActiveOverlay 指示当前激活的浮层上下文（find/replace/gotoLine/outline/none）。
	ActiveOverlay ActiveOverlay
	// Outline 保存实时同步的代码结构大纲与激活索引。
	Outline OutlineState
	// ColumnCaretAnchor 记录可逆列光标的起始锚点与目标记忆列号。
	ColumnCaretAnchor *ColumnCaretAnchor
	// SelectionHistory 保存 AST 扩选/缩选的选区历史栈。
	SelectionHistory []SelectionRange
	// BracketHistory 保存跳到外层左括号的光标回退历史栈。
	BracketHistory []SelectionRange
	// OccurrenceHistory 保存多处匹配扩展的选区历史栈。
	OccurrenceHistory [][]SelectionRange
	// CursorHistory 保存最近光标移动历史，用于 Cursor Undo。
	CursorHistory [][]SelectionRange
	// Bindings 保存当前生效的快捷键映射表。
	Bindings keymap.KeymapConfig
	// LastTriggeredCommand 记录最近一次执行成功的命令标识。
	LastTriggeredCommand keymap.CommandID
	// LastExtendSelection 记录最近一次是否叠加了跳转扩选修饰符。
	LastExtendSelection bool
	// LastNote 记录命令执行的补充提示（如格式化器名称）。
	LastNote string
	// PendingClipboard 保存最近一次 Copy/Cut 命令算出的剪贴板文本，由界面层写入系统剪贴板。
	PendingClipboard string
	// ClipboardReady 标记 PendingClipboard 是本轮命令刚产出的内容，界面层据此决定是否写剪贴板。
	ClipboardReady bool
}

// CommandOptions 为部分带参数的命令提供可选参数（如行号或大纲项索引）。
type CommandOptions struct {
	// LineNumber 在直接跳转指定行时传入 1-based 行号。
	LineNumber int
	// HasLineNumber 标记 LineNumber 是否显式传入。
	HasLineNumber bool
	// OutlineItemIndex 在选中具体大纲条目跳转时传入索引。
	OutlineItemIndex int
	// HasOutlineIndex 标记 OutlineItemIndex 是否显式传入。
	HasOutlineIndex bool
}

// NewInitialDocumentState 根据初始文本、选区和语言语义构建编辑器初始状态。
func NewInitialDocumentState(text string, sels []SelectionRange, lang LanguageSemantics) DocumentState {
	if lang == nil {
		lang = PlainTextSemantics{}
	}
	norm := NormalizeSelections(sels, len(text))
	return DocumentState{
		Text:          text,
		Selections:    norm,
		EditorFocused: true,
		ActiveOverlay: OverlayNone,
		Outline:       SyncOutlineState(text, norm, lang, false),
		Bindings:      keymap.DefaultKeymapConfig(),
	}
}

// pushCursorHistory 记录一次非空变化的光标快照（上限 100 条）。
func (s *DocumentState) pushCursorHistory(prev []SelectionRange) {
	if len(prev) == 0 {
		return
	}
	if len(s.CursorHistory) > 0 && slices.Equal(s.CursorHistory[len(s.CursorHistory)-1], prev) {
		return
	}
	s.CursorHistory = append(s.CursorHistory, slices.Clone(prev))
	if len(s.CursorHistory) > 100 {
		s.CursorHistory = s.CursorHistory[len(s.CursorHistory)-100:]
	}
}

// withClearedStacks 更新选区并按需保留单一指定可逆栈、清空其余互不兼容的栈。
func (s DocumentState) withClearedStacks(nextSels []SelectionRange, lang LanguageSemantics, cmdID keymap.CommandID, extend bool, keepStack string) DocumentState {
	norm := NormalizeSelections(nextSels, len(s.Text))
	if !slices.Equal(norm, s.Selections) {
		s.pushCursorHistory(s.Selections)
	}
	s.Selections = norm
	s.Outline = SyncOutlineState(s.Text, norm, lang, s.ActiveOverlay == OverlayOutline)
	if keepStack != "column" {
		s.ColumnCaretAnchor = nil
	}
	if keepStack != "selection" {
		s.SelectionHistory = nil
	}
	if keepStack != "bracket" {
		s.BracketHistory = nil
	}
	if keepStack != "occurrence" {
		s.OccurrenceHistory = nil
	}
	s.LastTriggeredCommand = cmdID
	s.LastExtendSelection = extend
	s.LastNote = ""
	return s
}

// applyTextEdit 应用文本修改并清理依赖旧偏移的全部临时栈。
func (s DocumentState) applyTextEdit(nextText string, nextSels []SelectionRange, lang LanguageSemantics, cmdID keymap.CommandID, note string) DocumentState {
	norm := NormalizeSelections(nextSels, len(nextText))
	s.Text = nextText
	s.Selections = norm
	s.Outline = SyncOutlineState(nextText, norm, lang, s.ActiveOverlay == OverlayOutline)
	s.ColumnCaretAnchor = nil
	s.SelectionHistory = nil
	s.BracketHistory = nil
	s.OccurrenceHistory = nil
	s.LastTriggeredCommand = cmdID
	s.LastExtendSelection = false
	s.LastNote = note
	return s
}

// SyncExternalText 在用户直接键入或外部修改文本后同步文档内容与大纲，清空旧栈。
func (s DocumentState) SyncExternalText(nextText string, nextSels []SelectionRange, lang LanguageSemantics) DocumentState {
	if lang == nil {
		lang = PlainTextSemantics{}
	}
	norm := NormalizeSelections(nextSels, len(nextText))
	s.Text = nextText
	s.Selections = norm
	s.Outline = SyncOutlineState(nextText, norm, lang, s.ActiveOverlay == OverlayOutline)
	s.ColumnCaretAnchor = nil
	s.SelectionHistory = nil
	s.BracketHistory = nil
	s.OccurrenceHistory = nil
	return s
}

// SyncExternalSelections 在鼠标点击或原生方向键移动光标后同步选区与大纲，清空临时栈。
func (s DocumentState) SyncExternalSelections(nextSels []SelectionRange, lang LanguageSemantics) DocumentState {
	if lang == nil {
		lang = PlainTextSemantics{}
	}
	norm := NormalizeSelections(nextSels, len(s.Text))
	if !slices.Equal(norm, s.Selections) {
		s.pushCursorHistory(s.Selections)
	}
	s.Selections = norm
	s.Outline = SyncOutlineState(s.Text, norm, lang, s.ActiveOverlay == OverlayOutline)
	s.ColumnCaretAnchor = nil
	s.SelectionHistory = nil
	s.BracketHistory = nil
	s.OccurrenceHistory = nil
	return s
}

// CloseOverlay 关闭当前激活的浮层面板，返回到正常编辑上下文。
func (s DocumentState) CloseOverlay(lang LanguageSemantics) DocumentState {
	if s.ActiveOverlay == OverlayNone {
		return s
	}
	s.ActiveOverlay = OverlayNone
	s.Outline = SyncOutlineState(s.Text, s.Selections, lang, false)
	return s
}

// JumpToLine 执行指定行号跳转并关闭行号浮层。
func (s DocumentState) JumpToLine(line1Based int, lang LanguageSemantics) DocumentState {
	nextSel := GotoLine(s.Text, line1Based)
	next := s.withClearedStacks(nextSel, lang, keymap.CmdGotoLine, false, "")
	next.ActiveOverlay = OverlayNone
	next.Outline = SyncOutlineState(s.Text, nextSel, lang, false)
	return next
}

// SelectOutlineItem 跳转到选定大纲条目并关闭大纲浮层。
func (s DocumentState) SelectOutlineItem(index int, lang LanguageSemantics) DocumentState {
	if index < 0 || index >= len(s.Outline.Items) {
		return s
	}
	item := s.Outline.Items[index]
	nextSel := []SelectionRange{Collapsed(item.Offset)}
	next := s.withClearedStacks(nextSel, lang, keymap.CmdShowOutline, false, "")
	next.ActiveOverlay = OverlayNone
	next.Outline = SyncOutlineState(s.Text, nextSel, lang, false)
	return next
}

// UndoCursor 回退最近一次记录的光标位置（Cursor Undo）。
func (s DocumentState) UndoCursor(lang LanguageSemantics) (DocumentState, bool) {
	if len(s.CursorHistory) == 0 {
		return s, false
	}
	prev := s.CursorHistory[len(s.CursorHistory)-1]
	s.CursorHistory = s.CursorHistory[:len(s.CursorHistory)-1]
	norm := NormalizeSelections(prev, len(s.Text))
	s.Selections = norm
	s.Outline = SyncOutlineState(s.Text, norm, lang, s.ActiveOverlay == OverlayOutline)
	s.ColumnCaretAnchor = nil
	s.SelectionHistory = nil
	s.BracketHistory = nil
	s.OccurrenceHistory = nil
	s.LastNote = "光标撤销"
	return s, true
}

// ExecuteCommand 执行一条 IDEA 风格快捷键命令并返回新状态与是否生效标志。
func (s DocumentState) ExecuteCommand(lang LanguageSemantics, cmdID keymap.CommandID, extendSelection bool, opts CommandOptions) (DocumentState, bool) {
	if lang == nil {
		lang = PlainTextSemantics{}
	}
	if !keymap.IsCommandEnabled(cmdID, lang.Capabilities()) {
		return s, false
	}
	norm := NormalizeSelections(s.Selections, len(s.Text))
	s.Selections = norm
	// 每次命令执行先清掉上一轮的剪贴板标记，避免界面层重复写入系统剪贴板。
	s.ClipboardReady = false
	primary := norm[0]

	switch cmdID {
	case keymap.CmdOpenFind:
		s.ActiveOverlay = OverlayFind
		s.Outline.Open = false
		s.LastTriggeredCommand = cmdID
		s.LastExtendSelection = false
		return s, true

	case keymap.CmdOpenReplace:
		s.ActiveOverlay = OverlayReplace
		s.Outline.Open = false
		s.LastTriggeredCommand = cmdID
		s.LastExtendSelection = false
		return s, true

	case keymap.CmdGotoLine:
		if opts.HasLineNumber {
			return s.JumpToLine(opts.LineNumber, lang), true
		}
		s.ActiveOverlay = OverlayGotoLine
		s.Outline.Open = false
		s.LastTriggeredCommand = cmdID
		s.LastExtendSelection = false
		return s, true

	case keymap.CmdShowOutline:
		if opts.HasOutlineIndex {
			return s.SelectOutlineItem(opts.OutlineItemIndex, lang), true
		}
		nextOpen := s.ActiveOverlay != OverlayOutline
		if nextOpen {
			s.ActiveOverlay = OverlayOutline
		} else {
			s.ActiveOverlay = OverlayNone
		}
		s.Outline = SyncOutlineState(s.Text, norm, lang, nextOpen)
		s.LastTriggeredCommand = cmdID
		s.LastExtendSelection = false
		return s, true

	case keymap.CmdCollapseToSingleCursor:
		if s.ActiveOverlay != OverlayNone {
			s.ActiveOverlay = OverlayNone
			s.Outline.Open = false
			s.LastTriggeredCommand = cmdID
			s.LastExtendSelection = false
			return s, true
		}
		hasSelection := false
		for _, sel := range norm {
			if sel.Anchor != sel.Active {
				hasSelection = true
				break
			}
		}
		if !hasSelection && len(norm) <= 1 {
			return s, false
		}
		return s.withClearedStacks([]SelectionRange{Collapsed(primary.Active)}, lang, cmdID, false, ""), true

	case keymap.CmdMoveToLineStart:
		return s.withClearedStacks(MoveToLineStart(s.Text, norm, extendSelection), lang, cmdID, extendSelection, ""), true
	case keymap.CmdMoveToLineEnd:
		return s.withClearedStacks(MoveToLineEnd(s.Text, norm, extendSelection), lang, cmdID, extendSelection, ""), true
	case keymap.CmdMoveToFileStart:
		return s.withClearedStacks(MoveToFileStart(s.Text, norm, extendSelection), lang, cmdID, extendSelection, ""), true
	case keymap.CmdMoveToFileEnd:
		return s.withClearedStacks(MoveToFileEnd(s.Text, norm, extendSelection), lang, cmdID, extendSelection, ""), true
	case keymap.CmdMoveWordLeft:
		return s.withClearedStacks(MoveWordLeft(s.Text, norm, extendSelection), lang, cmdID, extendSelection, ""), true
	case keymap.CmdMoveWordRight:
		return s.withClearedStacks(MoveWordRight(s.Text, norm, extendSelection), lang, cmdID, extendSelection, ""), true

	case keymap.CmdCopy:
		// 复制只读取文本，文档内容与光标位置保持不变。
		s.PendingClipboard = ExtractClipboardText(s.Text, norm)
		s.ClipboardReady = true
		s.LastTriggeredCommand = cmdID
		s.LastExtendSelection = false
		s.LastNote = ""
		return s, true

	case keymap.CmdCut:
		clipboard, res := CutSelections(s.Text, norm)
		next := s.applyTextEdit(res.Text, res.Selections, lang, cmdID, "")
		next.PendingClipboard = clipboard
		next.ClipboardReady = true
		return next, true

	case keymap.CmdDeleteLine:
		res := DeleteLines(s.Text, norm)
		return s.applyTextEdit(res.Text, res.Selections, lang, cmdID, ""), true
	case keymap.CmdDuplicateLine:
		res := DuplicateLines(s.Text, norm)
		return s.applyTextEdit(res.Text, res.Selections, lang, cmdID, ""), true
	case keymap.CmdSplitLine:
		res := SplitLines(s.Text, norm)
		return s.applyTextEdit(res.Text, res.Selections, lang, cmdID, ""), true
	case keymap.CmdJoinLines:
		res := JoinLines(s.Text, norm)
		return s.applyTextEdit(res.Text, res.Selections, lang, cmdID, ""), true
	case keymap.CmdInsertLineBelow:
		res := InsertLineBelow(s.Text, norm)
		return s.applyTextEdit(res.Text, res.Selections, lang, cmdID, ""), true
	case keymap.CmdInsertLineAbove:
		res := InsertLineAbove(s.Text, norm)
		return s.applyTextEdit(res.Text, res.Selections, lang, cmdID, ""), true
	case keymap.CmdMoveLineUp:
		res := MoveLines(-1, s.Text, norm)
		return s.applyTextEdit(res.Text, res.Selections, lang, cmdID, ""), true
	case keymap.CmdMoveLineDown:
		res := MoveLines(1, s.Text, norm)
		return s.applyTextEdit(res.Text, res.Selections, lang, cmdID, ""), true
	case keymap.CmdToggleLineComment:
		res := ToggleLineComments(s.Text, norm, lang.CommentPrefix())
		return s.applyTextEdit(res.Text, res.Selections, lang, cmdID, ""), true
	case keymap.CmdFormatCode:
		nextText, nextSels, note := lang.FormatDocument(s.Text, norm)
		return s.applyTextEdit(nextText, nextSels, lang, cmdID, note), true

	case keymap.CmdCloneCaretBelow, keymap.CmdCloneCaretAbove:
		dir := -1
		if cmdID == keymap.CmdCloneCaretBelow {
			dir = 1
		}
		nextSels, nextAnchor := UpdateColumnCarets(dir, s.Text, norm, s.ColumnCaretAnchor)
		next := s.withClearedStacks(nextSels, lang, cmdID, false, "column")
		next.ColumnCaretAnchor = nextAnchor
		return next, true

	case keymap.CmdSelectNextOccurrence:
		nextSels := SelectNextOccurrence(s.Text, norm)
		if slices.Equal(nextSels, norm) {
			s.ColumnCaretAnchor = nil
			s.SelectionHistory = nil
			s.BracketHistory = nil
			s.LastTriggeredCommand = cmdID
			s.LastExtendSelection = false
			return s, true
		}
		next := s.withClearedStacks(nextSels, lang, cmdID, false, "occurrence")
		next.OccurrenceHistory = append(slices.Clone(s.OccurrenceHistory), slices.Clone(norm))
		return next, true

	case keymap.CmdUnselectOccurrence:
		var nextSels []SelectionRange
		nextHist := slices.Clone(s.OccurrenceHistory)
		if len(nextHist) > 0 {
			nextSels = nextHist[len(nextHist)-1]
			nextHist = nextHist[:len(nextHist)-1]
		} else if len(norm) > 1 {
			nextSels = norm[:len(norm)-1]
		} else if primary.Anchor != primary.Active {
			nextSels = []SelectionRange{Collapsed(primary.Active)}
		} else {
			nextSels = norm
		}
		next := s.withClearedStacks(nextSels, lang, cmdID, false, "occurrence")
		next.OccurrenceHistory = nextHist
		return next, true

	case keymap.CmdSelectAllOccurrences:
		return s.withClearedStacks(SelectAllOccurrences(s.Text, norm), lang, cmdID, false, ""), true

	case keymap.CmdExpandSelection:
		expanded := ComputeExpandedSelection(s.Text, primary, lang)
		if expanded == primary {
			s.ColumnCaretAnchor = nil
			s.BracketHistory = nil
			s.OccurrenceHistory = nil
			s.LastTriggeredCommand = cmdID
			s.LastExtendSelection = false
			return s, true
		}
		next := s.withClearedStacks([]SelectionRange{expanded}, lang, cmdID, false, "selection")
		next.SelectionHistory = append(slices.Clone(s.SelectionHistory), primary)
		return next, true

	case keymap.CmdShrinkSelection:
		if len(s.SelectionHistory) == 0 {
			s.ColumnCaretAnchor = nil
			s.BracketHistory = nil
			s.OccurrenceHistory = nil
			s.LastTriggeredCommand = cmdID
			s.LastExtendSelection = false
			return s, true
		}
		prev := s.SelectionHistory[len(s.SelectionHistory)-1]
		nextHist := slices.Clone(s.SelectionHistory[:len(s.SelectionHistory)-1])
		next := s.withClearedStacks([]SelectionRange{prev}, lang, cmdID, false, "selection")
		next.SelectionHistory = nextHist
		return next, true

	case keymap.CmdJumpToEnclosingOpenBracket:
		nonCode := lang.NonCodeRanges(s.Text)
		openOff, ok := FindEnclosingOpenBracket(primary.Active, s.Text, nonCode)
		if !ok {
			s.ColumnCaretAnchor = nil
			s.SelectionHistory = nil
			s.OccurrenceHistory = nil
			s.LastTriggeredCommand = cmdID
			s.LastExtendSelection = extendSelection
			return s, true
		}
		nextSel := Collapsed(openOff)
		if extendSelection {
			nextSel = SelectionRange{Anchor: primary.Anchor, Active: openOff}
		}
		next := s.withClearedStacks([]SelectionRange{nextSel}, lang, cmdID, extendSelection, "bracket")
		next.BracketHistory = append(slices.Clone(s.BracketHistory), primary)
		return next, true

	case keymap.CmdJumpToInnerBracket:
		if len(s.BracketHistory) == 0 {
			s.ColumnCaretAnchor = nil
			s.SelectionHistory = nil
			s.OccurrenceHistory = nil
			s.LastTriggeredCommand = cmdID
			s.LastExtendSelection = false
			return s, true
		}
		prev := s.BracketHistory[len(s.BracketHistory)-1]
		nextHist := slices.Clone(s.BracketHistory[:len(s.BracketHistory)-1])
		next := s.withClearedStacks([]SelectionRange{prev}, lang, cmdID, false, "bracket")
		next.BracketHistory = nextHist
		return next, true

	case keymap.CmdJumpToMatchingBracket:
		nonCode := lang.NonCodeRanges(s.Text)
		matchOff, ok := FindMatchingBracketOffset(primary.Active, s.Text, nonCode)
		if !ok {
			s.ColumnCaretAnchor = nil
			s.SelectionHistory = nil
			s.OccurrenceHistory = nil
			s.LastTriggeredCommand = cmdID
			s.LastExtendSelection = extendSelection
			return s, true
		}
		nextSel := Collapsed(matchOff)
		if extendSelection {
			nextSel = SelectionRange{Anchor: primary.Anchor, Active: matchOff}
		}
		return s.withClearedStacks([]SelectionRange{nextSel}, lang, cmdID, extendSelection, ""), true

	case keymap.CmdPrevOutlineItem:
		for i := len(s.Outline.Items) - 1; i >= 0; i-- {
			if s.Outline.Items[i].Offset < primary.Active {
				return s.withClearedStacks([]SelectionRange{Collapsed(s.Outline.Items[i].Offset)}, lang, cmdID, false, ""), true
			}
		}
		s.LastTriggeredCommand = cmdID
		s.LastExtendSelection = false
		return s, true

	case keymap.CmdNextOutlineItem:
		for _, item := range s.Outline.Items {
			if item.Offset > primary.Active {
				return s.withClearedStacks([]SelectionRange{Collapsed(item.Offset)}, lang, cmdID, false, ""), true
			}
		}
		s.LastTriggeredCommand = cmdID
		s.LastExtendSelection = false
		return s, true
	}

	return s, false
}

// DispatchKeyEvent 按协议匹配物理按键事件并驱动状态机，在浮层开启时优先用 Esc 关闭浮层。
func (s DocumentState) DispatchKeyEvent(lang LanguageSemantics, ev keymap.KeyEventInput) (DocumentState, bool) {
	if lang == nil {
		lang = PlainTextSemantics{}
	}
	if ev.IsComposing {
		return s, false
	}
	if s.ActiveOverlay != OverlayNone && ev.Code == "Escape" && len(ev.Modifiers) == 0 {
		next := s.CloseOverlay(lang)
		next.LastTriggeredCommand = keymap.CmdCollapseToSingleCursor
		next.LastExtendSelection = false
		return next, true
	}

	cmdID, extend, matched := keymap.MatchCommand(s.Bindings, ev, lang.Capabilities())
	if !matched {
		return s, false
	}
	if s.ActiveOverlay == OverlayOutline {
		if cmdID == keymap.CmdShowOutline {
			return s.ExecuteCommand(lang, cmdID, false, CommandOptions{})
		}
		return s, false
	}
	spec := keymap.CommandSpecMap[cmdID]
	if spec.RequiresEditorFocus && !s.EditorFocused {
		return s, false
	}
	return s.ExecuteCommand(lang, cmdID, extend, CommandOptions{})
}
