package keymap

import "testing"

// TestDefaultCommandCount 验证快捷键 SSOT 注册表包含完整的 33 条 IDEA 风格命令。
func TestDefaultCommandCount(t *testing.T) {
	if got := len(CommandSpecs); got != 33 {
		t.Fatalf("CommandSpecs 数量错误: got %d, want 33", got)
	}
	cfg := DefaultKeymapConfig()
	if len(cfg.Bindings) != 33 {
		t.Fatalf("DefaultKeymapConfig Bindings 数量错误: got %d, want 33", len(cfg.Bindings))
	}
}

// TestExactMatchBeforeSelectionModifier 验证精确匹配（如 ⇧⌘[ 内收左括号）优先于剥离 Shift 的跳转扩选匹配。
func TestExactMatchBeforeSelectionModifier(t *testing.T) {
	cfg := DefaultKeymapConfig()
	caps := map[LanguageFeature]bool{FeatureComment: true, FeatureOutline: true, FeatureAST: true, FeatureFormat: true}

	// ⇧⌘[ 应精确命中 CmdJumpToInnerBracket，而不是拆分成 CmdJumpToEnclosingOpenBracket + Shift。
	id, extend, ok := MatchCommand(cfg, KeyEventInput{
		Code:      "BracketLeft",
		Modifiers: []KeyModifier{ModShift, ModMeta},
	}, caps)
	if !ok || id != CmdJumpToInnerBracket || extend {
		t.Fatalf("⇧⌘[ 匹配异常: id=%s extend=%v ok=%v", id, extend, ok)
	}

	// ⇧⌘] 无精确绑定，应剥离 Shift 命中 CmdJumpToMatchingBracket 且 extend=true。
	id, extend, ok = MatchCommand(cfg, KeyEventInput{
		Code:      "BracketRight",
		Modifiers: []KeyModifier{ModShift, ModMeta},
	}, caps)
	if !ok || id != CmdJumpToMatchingBracket || !extend {
		t.Fatalf("⇧⌘] 扩选匹配异常: id=%s extend=%v ok=%v", id, extend, ok)
	}
}

// TestCapabilityPruningAndConflicts 验证语言能力裁剪开关以及同语言冲突检测规则。
func TestCapabilityPruningAndConflicts(t *testing.T) {
	plainCaps := map[LanguageFeature]bool{}
	if IsCommandEnabled(CmdToggleLineComment, plainCaps) {
		t.Fatalf("纯文本模式下 toggleLineComment 应被裁剪")
	}
	if IsCommandEnabled(CmdShowOutline, plainCaps) {
		t.Fatalf("纯文本模式下 showOutline 应被裁剪")
	}
	if IsCommandEnabled(CmdFormatCode, plainCaps) {
		t.Fatalf("纯文本模式下 formatCode 应被裁剪")
	}

	cfg := DefaultKeymapConfig()
	// 将 formatCode 改绑到与 duplicateLine 相同的 ⌘D。
	cfg.Bindings[CmdFormatCode] = cfg.Bindings[CmdDuplicateLine]

	fullCaps := map[LanguageFeature]bool{FeatureComment: true, FeatureOutline: true, FeatureAST: true, FeatureFormat: true}
	conflictsFull := FindConflicts(cfg, CmdDuplicateLine, fullCaps)
	if len(conflictsFull) != 1 || conflictsFull[0] != CmdFormatCode {
		t.Fatalf("全能力语言应检测到 formatCode 冲突: got=%v", conflictsFull)
	}

	// 在无 format 能力的语言中，已裁剪命令不产生误报冲突。
	noFormatCaps := map[LanguageFeature]bool{FeatureComment: true, FeatureOutline: true, FeatureAST: true}
	conflictsNoFmt := FindConflicts(cfg, CmdDuplicateLine, noFormatCaps)
	if len(conflictsNoFmt) != 0 {
		t.Fatalf("无 format 能力时不应报告冲突: got=%v", conflictsNoFmt)
	}
}

// TestKeyBindingFromNSGo 验证从 NSGo 键盘事件转换物理键码、展示符号及忽略纯修饰键按下的逻辑。
func TestKeyBindingFromNSGo(t *testing.T) {
	if _, ok := KeyBindingFromNSGo("shift", "ShiftLeft", ModifiersState{Shift: true}); ok {
		t.Fatalf("单独按下修饰键不应生成快捷键绑定")
	}
	b, ok := KeyBindingFromNSGo("k", "KeyK", ModifiersState{Platform: true, Shift: true})
	if !ok {
		t.Fatalf("组合键转换失败")
	}
	if FormatBinding(b) != "⇧⌘K" {
		t.Fatalf("展示格式异常: got=%s, want=⇧⌘K", FormatBinding(b))
	}
	if ToNSGoStroke(b) != "shift+meta+k" {
		t.Fatalf("NSGo 按键串异常: got=%s, want=shift+meta+k", ToNSGoStroke(b))
	}
}
