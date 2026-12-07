// Package keymap 定义 IDEA 风格编辑器的 35 条快捷键元数据、匹配协议、语言能力裁剪与冲突检测逻辑。
package keymap

import (
	"slices"
	"strings"
)

// KeyModifier 表示快捷键中使用的物理修饰键类型。
type KeyModifier string

const (
	// ModCtrl 对应 Control 键（macOS 下的 ⌃）。
	ModCtrl KeyModifier = "ctrl"
	// ModAlt 对应 Option / Alt 键（macOS 下的 ⌥）。
	ModAlt KeyModifier = "alt"
	// ModShift 对应 Shift 键（macOS 下的 ⇧）。
	ModShift KeyModifier = "shift"
	// ModMeta 对应 Command / Super 键（macOS 下的 ⌘）。
	ModMeta KeyModifier = "meta"
)

// modifierOrder 定义统一的修饰键展示与比较顺序：ctrl -> alt -> shift -> meta。
var modifierOrder = map[KeyModifier]int{
	ModCtrl:  0,
	ModAlt:   1,
	ModShift: 2,
	ModMeta:  3,
}

// KeyBinding 描述一条物理快捷键绑定（物理键码、展示符号与修饰键组合）。
type KeyBinding struct {
	// Code 为标准物理键码名称（如 "KeyG"、"ArrowLeft"、"BracketLeft"、"F12"）。
	Code string `json:"code"`
	// KeyLabel 为界面展示用的主按键符号（如 "G"、"←"、"["、"↩"）。
	KeyLabel string `json:"keyLabel"`
	// Modifiers 为修饰键列表。
	Modifiers []KeyModifier `json:"modifiers"`
}

// CommandGroup 表示快捷键在配置界面中的分组名称。
type CommandGroup string

const (
	// GroupGeneral 表示通用控制类快捷键。
	GroupGeneral CommandGroup = "通用控制"
	// GroupNavigation 表示光标与词导航类快捷键。
	GroupNavigation CommandGroup = "光标与词导航"
	// GroupLineEdit 表示行编辑类快捷键。
	GroupLineEdit CommandGroup = "行编辑"
	// GroupMultiCaret 表示多光标类快捷键。
	GroupMultiCaret CommandGroup = "多光标"
	// GroupAstBracket 表示 AST、括号与大纲类快捷键。
	GroupAstBracket CommandGroup = "AST 与括号"
	// GroupFindReplace 表示查找与替换类快捷键。
	GroupFindReplace CommandGroup = "查找与替换"
)

// GroupOrder 按界面固定顺序排列全部 6 个命令分组。
var GroupOrder = []CommandGroup{
	GroupGeneral,
	GroupNavigation,
	GroupLineEdit,
	GroupMultiCaret,
	GroupAstBracket,
	GroupFindReplace,
}

// LanguageFeature 表示命令依赖的语言语义能力标识。
type LanguageFeature string

const (
	// FeatureComment 表示行注释能力。
	FeatureComment LanguageFeature = "comment"
	// FeatureOutline 表示结构大纲提取与跳转能力。
	FeatureOutline LanguageFeature = "outline"
	// FeatureAST 表示语法树作用域扩选能力。
	FeatureAST LanguageFeature = "ast"
	// FeatureFormat 表示代码格式化能力。
	FeatureFormat LanguageFeature = "format"
)

// CommandID 枚举全部 35 条 IDEA 风格编辑器命令的唯一标识。
type CommandID string

const (
	CmdCollapseToSingleCursor    CommandID = "collapseToSingleCursor"
	CmdMoveToLineStart           CommandID = "moveToLineStart"
	CmdMoveToLineEnd             CommandID = "moveToLineEnd"
	CmdMoveToFileStart           CommandID = "moveToFileStart"
	CmdMoveToFileEnd             CommandID = "moveToFileEnd"
	CmdMoveWordLeft              CommandID = "moveWordLeft"
	CmdMoveWordRight             CommandID = "moveWordRight"
	CmdGotoLine                  CommandID = "gotoLine"
	CmdCopy                      CommandID = "copy"
	CmdCut                       CommandID = "cut"
	CmdDeleteLine                CommandID = "deleteLine"
	CmdDuplicateLine             CommandID = "duplicateLine"
	CmdSplitLine                 CommandID = "splitLine"
	CmdJoinLines                 CommandID = "joinLines"
	CmdInsertLineBelow           CommandID = "insertLineBelow"
	CmdInsertLineAbove           CommandID = "insertLineAbove"
	CmdMoveLineUp                CommandID = "moveLineUp"
	CmdMoveLineDown              CommandID = "moveLineDown"
	CmdToggleLineComment         CommandID = "toggleLineComment"
	CmdFormatCode                CommandID = "formatCode"
	CmdCloneCaretBelow           CommandID = "cloneCaretBelow"
	CmdCloneCaretAbove           CommandID = "cloneCaretAbove"
	CmdSelectNextOccurrence      CommandID = "selectNextOccurrence"
	CmdUnselectOccurrence        CommandID = "unselectOccurrence"
	CmdSelectAllOccurrences      CommandID = "selectAllOccurrences"
	CmdExpandSelection           CommandID = "expandSelection"
	CmdShrinkSelection           CommandID = "shrinkSelection"
	CmdJumpToEnclosingOpenBracket CommandID = "jumpToEnclosingOpenBracket"
	CmdJumpToInnerBracket        CommandID = "jumpToInnerBracket"
	CmdJumpToMatchingBracket     CommandID = "jumpToMatchingBracket"
	CmdShowOutline               CommandID = "showOutline"
	CmdPrevOutlineItem           CommandID = "prevOutlineItem"
	CmdNextOutlineItem           CommandID = "nextOutlineItem"
	CmdOpenFind                  CommandID = "openFind"
	CmdOpenReplace               CommandID = "openReplace"
)

// CommandSpec 描述单条命令的元信息、默认快捷键与启用约束。
type CommandSpec struct {
	// ID 为命令唯一标识。
	ID CommandID
	// Group 为命令所属分组。
	Group CommandGroup
	// Title 为界面显示的中文命令标题。
	Title string
	// DefaultMacBinding 为 macOS 平台默认快捷键。
	DefaultMacBinding KeyBinding
	// SupportsShiftSelection 表示该命令是否支持叠加选区修饰键执行扩选跳转。
	SupportsShiftSelection bool
	// RequiresEditorFocus 表示该命令是否仅在编辑器拥有焦点时触发。
	RequiresEditorFocus bool
	// RequiredFeature 为命令依赖的可选语言能力，空值表示纯文本也可用。
	RequiredFeature LanguageFeature
}

// kb 构造一条不可变风格的快捷键绑定结构体。
func kb(code, label string, mods ...KeyModifier) KeyBinding {
	return KeyBinding{
		Code:      code,
		KeyLabel:  label,
		Modifiers: SortModifiers(mods),
	}
}

// CommandSpecs 按功能顺序登记全部 35 条 IDEA 风格编辑器命令（SSOT）。
var CommandSpecs = []CommandSpec{
	// 通用控制（1 条）
	{ID: CmdCollapseToSingleCursor, Group: GroupGeneral, Title: "取消选区/多光标", DefaultMacBinding: kb("Escape", "⎋"), SupportsShiftSelection: false, RequiresEditorFocus: true},

	// 光标与词导航（7 条）
	{ID: CmdMoveToLineStart, Group: GroupNavigation, Title: "跳到行首 (Smart Home)", DefaultMacBinding: kb("ArrowLeft", "←", ModMeta), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdMoveToLineEnd, Group: GroupNavigation, Title: "跳到行尾", DefaultMacBinding: kb("ArrowRight", "→", ModMeta), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdMoveToFileStart, Group: GroupNavigation, Title: "跳到文件头", DefaultMacBinding: kb("ArrowUp", "↑", ModMeta), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdMoveToFileEnd, Group: GroupNavigation, Title: "跳到文件尾", DefaultMacBinding: kb("ArrowDown", "↓", ModMeta), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdMoveWordLeft, Group: GroupNavigation, Title: "前跳一个词", DefaultMacBinding: kb("ArrowLeft", "←", ModAlt), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdMoveWordRight, Group: GroupNavigation, Title: "后跳一个词", DefaultMacBinding: kb("ArrowRight", "→", ModAlt), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdGotoLine, Group: GroupNavigation, Title: "跳转到指定行", DefaultMacBinding: kb("KeyG", "G", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: false},

	// 行编辑（12 条）
	{ID: CmdCopy, Group: GroupLineEdit, Title: "复制（无选区复制整行）", DefaultMacBinding: kb("KeyC", "C", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdCut, Group: GroupLineEdit, Title: "剪切（无选区剪切整行）", DefaultMacBinding: kb("KeyX", "X", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdDeleteLine, Group: GroupLineEdit, Title: "删除当前行", DefaultMacBinding: kb("KeyY", "Y", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdDuplicateLine, Group: GroupLineEdit, Title: "复制行到下方", DefaultMacBinding: kb("KeyD", "D", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdSplitLine, Group: GroupLineEdit, Title: "折行但光标不变", DefaultMacBinding: kb("Enter", "↩", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdJoinLines, Group: GroupLineEdit, Title: "合并相邻两行", DefaultMacBinding: kb("KeyJ", "J", ModShift, ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdInsertLineBelow, Group: GroupLineEdit, Title: "下方插入新行", DefaultMacBinding: kb("Enter", "↩", ModShift), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdInsertLineAbove, Group: GroupLineEdit, Title: "上方插入新行", DefaultMacBinding: kb("Enter", "↩", ModShift, ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdMoveLineUp, Group: GroupLineEdit, Title: "向上移动行", DefaultMacBinding: kb("ArrowUp", "↑", ModAlt), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdMoveLineDown, Group: GroupLineEdit, Title: "向下移动行", DefaultMacBinding: kb("ArrowDown", "↓", ModAlt), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdToggleLineComment, Group: GroupLineEdit, Title: "注释/取消注释", DefaultMacBinding: kb("Slash", "/", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true, RequiredFeature: FeatureComment},
	{ID: CmdFormatCode, Group: GroupLineEdit, Title: "格式化代码", DefaultMacBinding: kb("KeyL", "L", ModAlt, ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true, RequiredFeature: FeatureFormat},

	// 多光标（5 条）
	{ID: CmdCloneCaretBelow, Group: GroupMultiCaret, Title: "向下增/收列光标", DefaultMacBinding: kb("ArrowDown", "↓", ModCtrl, ModShift), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdCloneCaretAbove, Group: GroupMultiCaret, Title: "向上增/收列光标", DefaultMacBinding: kb("ArrowUp", "↑", ModCtrl, ModShift), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdSelectNextOccurrence, Group: GroupMultiCaret, Title: "选中下一个匹配", DefaultMacBinding: kb("KeyG", "G", ModCtrl), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdUnselectOccurrence, Group: GroupMultiCaret, Title: "回退上一个匹配", DefaultMacBinding: kb("KeyG", "G", ModCtrl, ModShift), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdSelectAllOccurrences, Group: GroupMultiCaret, Title: "选中全部匹配", DefaultMacBinding: kb("KeyG", "G", ModCtrl, ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},

	// AST 与括号与大纲（8 条）
	{ID: CmdExpandSelection, Group: GroupAstBracket, Title: "AST 扩大选区", DefaultMacBinding: kb("KeyE", "E", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdShrinkSelection, Group: GroupAstBracket, Title: "AST 缩小选区", DefaultMacBinding: kb("KeyE", "E", ModShift, ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdJumpToEnclosingOpenBracket, Group: GroupAstBracket, Title: "跳到外层左括号", DefaultMacBinding: kb("BracketLeft", "[", ModMeta), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdJumpToInnerBracket, Group: GroupAstBracket, Title: "内收左括号", DefaultMacBinding: kb("BracketLeft", "[", ModShift, ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: true},
	{ID: CmdJumpToMatchingBracket, Group: GroupAstBracket, Title: "跳到匹配括号", DefaultMacBinding: kb("BracketRight", "]", ModMeta), SupportsShiftSelection: true, RequiresEditorFocus: true},
	{ID: CmdShowOutline, Group: GroupAstBracket, Title: "显示大纲", DefaultMacBinding: kb("F12", "F12", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: false, RequiredFeature: FeatureOutline},
	{ID: CmdPrevOutlineItem, Group: GroupAstBracket, Title: "上一个大纲条目", DefaultMacBinding: kb("ArrowUp", "↑", ModCtrl), SupportsShiftSelection: false, RequiresEditorFocus: true, RequiredFeature: FeatureOutline},
	{ID: CmdNextOutlineItem, Group: GroupAstBracket, Title: "下一个大纲条目", DefaultMacBinding: kb("ArrowDown", "↓", ModCtrl), SupportsShiftSelection: false, RequiresEditorFocus: true, RequiredFeature: FeatureOutline},

	// 查找与替换（2 条）
	{ID: CmdOpenFind, Group: GroupFindReplace, Title: "查找", DefaultMacBinding: kb("KeyF", "F", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: false},
	{ID: CmdOpenReplace, Group: GroupFindReplace, Title: "替换", DefaultMacBinding: kb("KeyR", "R", ModMeta), SupportsShiftSelection: false, RequiresEditorFocus: false},
}

// CommandSpecMap 提供按 CommandID 快速检索命令规格的只读索引表。
var CommandSpecMap = func() map[CommandID]CommandSpec {
	m := make(map[CommandID]CommandSpec, len(CommandSpecs))
	for _, spec := range CommandSpecs {
		m[spec.ID] = spec
	}
	return m
}()

// KeymapConfig 保存当前生效的全量快捷键映射与“跳转时同时选中”修饰键。
type KeymapConfig struct {
	// Bindings 保存每条命令对应的快捷键绑定。
	Bindings map[CommandID]KeyBinding `json:"bindings"`
	// SelectionModifier 指定跳转到行首/行尾/括号等操作时附加的选区扩展修饰键（默认为 shift，空字符串表示禁用）。
	SelectionModifier KeyModifier `json:"selectionModifier"`
}

// DefaultKeymapConfig 返回 macOS 下的默认快捷键配置副本。
func DefaultKeymapConfig() KeymapConfig {
	bindings := make(map[CommandID]KeyBinding, len(CommandSpecs))
	for _, spec := range CommandSpecs {
		bindings[spec.ID] = CloneBinding(spec.DefaultMacBinding)
	}
	return KeymapConfig{
		Bindings:          bindings,
		SelectionModifier: ModShift,
	}
}

// CloneBinding 深拷贝一条 KeyBinding，避免切片共享引发意外修改。
func CloneBinding(b KeyBinding) KeyBinding {
	mods := make([]KeyModifier, len(b.Modifiers))
	copy(mods, b.Modifiers)
	return KeyBinding{
		Code:      b.Code,
		KeyLabel:  b.KeyLabel,
		Modifiers: mods,
	}
}

// CloneConfig 深拷贝完整的快捷键配置。
func CloneConfig(cfg KeymapConfig) KeymapConfig {
	bindings := make(map[CommandID]KeyBinding, len(cfg.Bindings))
	for id, b := range cfg.Bindings {
		bindings[id] = CloneBinding(b)
	}
	return KeymapConfig{
		Bindings:          bindings,
		SelectionModifier: cfg.SelectionModifier,
	}
}

// SortModifiers 对修饰键去重并按固定顺序排列。
func SortModifiers(mods []KeyModifier) []KeyModifier {
	seen := make(map[KeyModifier]bool, len(mods))
	out := make([]KeyModifier, 0, len(mods))
	for _, m := range mods {
		if _, valid := modifierOrder[m]; !valid || seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b KeyModifier) int {
		return modifierOrder[a] - modifierOrder[b]
	})
	return out
}

// SameBinding 判断两条快捷键绑定是否指向同一个物理键码和同一组修饰键。
func SameBinding(a, b KeyBinding) bool {
	if a.Code == "" || b.Code == "" || a.Code != b.Code {
		return false
	}
	ma := SortModifiers(a.Modifiers)
	mb := SortModifiers(b.Modifiers)
	return slices.Equal(ma, mb)
}

// KeyEventInput 表示一次标准化的物理键盘按下事件。
type KeyEventInput struct {
	// Code 为物理键码（如 "KeyG"、"ArrowLeft"）。
	Code string
	// Modifiers 为按下的修饰键列表。
	Modifiers []KeyModifier
	// IsComposing 表示当前是否处于输入法组合态（组合态下不拦截快捷键）。
	IsComposing bool
}

// IsCommandEnabled 判断指定命令在当前语言能力集合下是否启用。
func IsCommandEnabled(id CommandID, caps map[LanguageFeature]bool) bool {
	spec, ok := CommandSpecMap[id]
	if !ok {
		return false
	}
	if spec.RequiredFeature == "" || caps == nil {
		return true
	}
	return caps[spec.RequiredFeature]
}

// MatchCommand 根据精确匹配优先、跳转扩选修饰符兜底的规则匹配当前键盘事件。
func MatchCommand(cfg KeymapConfig, ev KeyEventInput, caps map[LanguageFeature]bool) (id CommandID, extendSelection bool, matched bool) {
	if ev.IsComposing || ev.Code == "" {
		return "", false, false
	}
	evMods := SortModifiers(ev.Modifiers)

	// 第一阶段：优先精确匹配全部已启用命令，确保 ⇧⌘[ 直接命中内收左括号而非拆成 ⌘[ + Shift。
	for _, spec := range CommandSpecs {
		if !IsCommandEnabled(spec.ID, caps) {
			continue
		}
		b, ok := cfg.Bindings[spec.ID]
		if !ok || b.Code != ev.Code {
			continue
		}
		if slices.Equal(SortModifiers(b.Modifiers), evMods) {
			return spec.ID, false, true
		}
	}

	// 第二阶段：若启用了“跳转时同时选中”修饰键，剥离该修饰键后匹配支持扩选的跳转命令。
	if cfg.SelectionModifier != "" && slices.Contains(evMods, cfg.SelectionModifier) {
		stripped := make([]KeyModifier, 0, len(evMods))
		for _, m := range evMods {
			if m != cfg.SelectionModifier {
				stripped = append(stripped, m)
			}
		}
		for _, spec := range CommandSpecs {
			if !spec.SupportsShiftSelection || !IsCommandEnabled(spec.ID, caps) {
				continue
			}
			b, ok := cfg.Bindings[spec.ID]
			if !ok || b.Code != ev.Code {
				continue
			}
			bMods := SortModifiers(b.Modifiers)
			if slices.Contains(bMods, cfg.SelectionModifier) {
				continue
			}
			if slices.Equal(bMods, stripped) {
				return spec.ID, true, true
			}
		}
	}

	return "", false, false
}

// FindConflicts 查找在当前语言下与目标命令快捷键重复的其它已启用命令 ID 列表。
func FindConflicts(cfg KeymapConfig, target CommandID, caps map[LanguageFeature]bool) []CommandID {
	if !IsCommandEnabled(target, caps) {
		return nil
	}
	targetBinding, ok := cfg.Bindings[target]
	if !ok || targetBinding.Code == "" {
		return nil
	}
	var conflicts []CommandID
	for _, spec := range CommandSpecs {
		if spec.ID == target || !IsCommandEnabled(spec.ID, caps) {
			continue
		}
		if b, exists := cfg.Bindings[spec.ID]; exists && SameBinding(b, targetBinding) {
			conflicts = append(conflicts, spec.ID)
		}
	}
	return conflicts
}

// WithModifier 为原绑定追加一个修饰键并去重排序；若原绑定已包含该修饰键则返回 false。
func WithModifier(b KeyBinding, mod KeyModifier) (KeyBinding, bool) {
	if mod == "" || b.Code == "" {
		return KeyBinding{}, false
	}
	mods := SortModifiers(b.Modifiers)
	if slices.Contains(mods, mod) {
		return KeyBinding{}, false
	}
	next := CloneBinding(b)
	next.Modifiers = SortModifiers(append(mods, mod))
	return next, true
}

// macModifierGlyphs 将修饰键映射为 macOS 经典符号。
var macModifierGlyphs = map[KeyModifier]string{
	ModCtrl:  "⌃",
	ModAlt:   "⌥",
	ModShift: "⇧",
	ModMeta:  "⌘",
}

// FormatBinding 将快捷键绑定格式化为 macOS 风格的紧凑徽章文本（如 "⌃⇧↓"、"⌘["）。
func FormatBinding(b KeyBinding) string {
	if b.Code == "" {
		return "未设置"
	}
	var sb strings.Builder
	for _, m := range SortModifiers(b.Modifiers) {
		sb.WriteString(macModifierGlyphs[m])
	}
	if b.KeyLabel != "" {
		sb.WriteString(b.KeyLabel)
	} else {
		sb.WriteString(b.Code)
	}
	return sb.String()
}

// codeToNSGoKey 将标准物理键码映射为 NSGo OnKey 接受的规范化按键名。
var codeToNSGoKey = map[string]string{
	"Escape":       "escape",
	"Enter":        "enter",
	"NumpadEnter":  "enter",
	"Tab":          "tab",
	"Space":        "space",
	"Backspace":    "backspace",
	"Delete":       "delete",
	"ArrowLeft":    "left",
	"ArrowRight":   "right",
	"ArrowUp":      "up",
	"ArrowDown":    "down",
	"Home":         "home",
	"End":          "end",
	"PageUp":       "pageup",
	"PageDown":     "pagedown",
	"Slash":        "/",
	"Backslash":    "\\",
	"BracketLeft":  "[",
	"BracketRight": "]",
	"Comma":        ",",
	"Period":       ".",
	"Semicolon":    ";",
	"Quote":        "'",
	"Backquote":    "`",
	"Minus":        "-",
	"Equal":        "=",
	"F1":           "f1",
	"F2":           "f2",
	"F3":           "f3",
	"F4":           "f4",
	"F5":           "f5",
	"F6":           "f6",
	"F7":           "f7",
	"F8":           "f8",
	"F9":           "f9",
	"F10":          "f10",
	"F11":          "f11",
	"F12":          "f12",
}

// ToNSGoStroke 将 KeyBinding 转换为 NSGo `OnKeyWith` 使用的按键组合字符串（如 "ctrl+shift+down"）。
func ToNSGoStroke(b KeyBinding) string {
	if b.Code == "" {
		return ""
	}
	keyName := ""
	if mapped, ok := codeToNSGoKey[b.Code]; ok {
		keyName = mapped
	} else if strings.HasPrefix(b.Code, "Key") && len(b.Code) == 4 {
		keyName = strings.ToLower(b.Code[3:])
	} else if strings.HasPrefix(b.Code, "Digit") && len(b.Code) == 6 {
		keyName = b.Code[5:]
	} else if b.KeyLabel != "" {
		keyName = strings.ToLower(b.KeyLabel)
	}
	if keyName == "" {
		return ""
	}
	var parts []string
	for _, m := range SortModifiers(b.Modifiers) {
		parts = append(parts, string(m))
	}
	parts = append(parts, keyName)
	return strings.Join(parts, "+")
}

// nsgoKeyToLabel 将 NSGo 上报的按键名映射为简洁的展示符号。
var nsgoKeyToLabel = map[string]string{
	"escape":    "⎋",
	"enter":     "↩",
	"tab":       "⇥",
	"space":     "Space",
	"backspace": "⌫",
	"delete":    "⌦",
	"left":      "←",
	"right":     "→",
	"up":        "↑",
	"down":      "↓",
	"home":      "↖",
	"end":       "↘",
	"pageup":    "⇞",
	"pagedown":  "⇟",
}

// nsgoKeyToCode 在物理 Code 缺失时按 NSGo 按键名兜底反推出标准 Code。
var nsgoKeyToCode = map[string]string{
	"escape":    "Escape",
	"enter":     "Enter",
	"tab":       "Tab",
	"space":     "Space",
	"backspace": "Backspace",
	"delete":    "Delete",
	"left":      "ArrowLeft",
	"right":     "ArrowRight",
	"up":        "ArrowUp",
	"down":      "ArrowDown",
	"home":      "Home",
	"end":       "End",
	"pageup":    "PageUp",
	"pagedown":  "PageDown",
	"/":         "Slash",
	"\\":        "Backslash",
	"[":         "BracketLeft",
	"]":         "BracketRight",
	",":         "Comma",
	".":         "Period",
	";":         "Semicolon",
	"'":         "Quote",
	"`":         "Backquote",
	"-":         "Minus",
	"=":         "Equal",
	"f1":        "F1",
	"f2":        "F2",
	"f3":        "F3",
	"f4":        "F4",
	"f5":        "F5",
	"f6":        "F6",
	"f7":        "F7",
	"f8":        "F8",
	"f9":        "F9",
	"f10":       "F10",
	"f11":       "F11",
	"f12":       "F12",
}

// ModifiersState 表示跨平台修饰键布尔状态（用于从 NSGo KeyEvent 转换）。
type ModifiersState struct {
	Control  bool
	Alt      bool
	Shift    bool
	Platform bool
}

// KeyBindingFromNSGo 将 NSGo 的 KeyEvent 转换为内部 KeyBinding；单独按下修饰键时返回 false。
func KeyBindingFromNSGo(key, code string, mods ModifiersState) (KeyBinding, bool) {
	lowerKey := strings.ToLower(strings.TrimSpace(key))
	switch lowerKey {
	case "", "shift", "ctrl", "alt", "meta":
		return KeyBinding{}, false
	}

	resolvedCode := strings.TrimSpace(code)
	if resolvedCode == "" {
		if mapped, ok := nsgoKeyToCode[lowerKey]; ok {
			resolvedCode = mapped
		} else if len(lowerKey) == 1 && lowerKey[0] >= 'a' && lowerKey[0] <= 'z' {
			resolvedCode = "Key" + strings.ToUpper(lowerKey)
		} else if len(lowerKey) == 1 && lowerKey[0] >= '0' && lowerKey[0] <= '9' {
			resolvedCode = "Digit" + lowerKey
		} else {
			resolvedCode = lowerKey
		}
	}

	label := strings.ToUpper(lowerKey)
	if mapped, ok := nsgoKeyToLabel[lowerKey]; ok {
		label = mapped
	} else if len(lowerKey) == 1 {
		label = strings.ToUpper(lowerKey)
	}

	var modList []KeyModifier
	if mods.Control {
		modList = append(modList, ModCtrl)
	}
	if mods.Alt {
		modList = append(modList, ModAlt)
	}
	if mods.Shift {
		modList = append(modList, ModShift)
	}
	if mods.Platform {
		modList = append(modList, ModMeta)
	}

	return KeyBinding{
		Code:      resolvedCode,
		KeyLabel:  label,
		Modifiers: SortModifiers(modList),
	}, true
}
