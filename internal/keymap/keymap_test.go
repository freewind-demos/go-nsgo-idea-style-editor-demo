package keymap

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDefaultCommandCount 验证快捷键 SSOT 注册表包含完整的 35 条 IDEA 风格命令。
func TestDefaultCommandCount(t *testing.T) {
	if got := len(CommandSpecs); got != 35 {
		t.Fatalf("CommandSpecs 数量错误: got %d, want 35", got)
	}
	cfg := DefaultKeymapConfig()
	if len(cfg.Bindings) != 35 {
		t.Fatalf("DefaultKeymapConfig Bindings 数量错误: got %d, want 35", len(cfg.Bindings))
	}
}

// TestClipboardCommandsDefaultBindings 验证按行复制/剪切默认落在 macOS 的 ⌘C 与 ⌘X 上。
func TestClipboardCommandsDefaultBindings(t *testing.T) {
	cfg := DefaultKeymapConfig()
	for _, tc := range []struct {
		id    CommandID
		label string
	}{
		{CmdCopy, "C"},
		{CmdCut, "X"},
	} {
		b, ok := cfg.Bindings[tc.id]
		if !ok {
			t.Fatalf("%s 缺少默认快捷键", tc.id)
		}
		if b.KeyLabel != tc.label || len(b.Modifiers) != 1 || b.Modifiers[0] != ModMeta {
			t.Fatalf("%s 默认快捷键异常: %+v", tc.id, b)
		}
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

// TestResolveRepoConfigPath 验证可通过 runtime.Caller(0) 向上定位含 go.mod 的仓库根目录并拼接 keymap.json。
func TestResolveRepoConfigPath(t *testing.T) {
	resolved := ResolveRepoConfigPath(DefaultKeymapFileName)
	if filepath.Base(resolved) != DefaultKeymapFileName {
		t.Fatalf("文件名应为 %s, got=%s", DefaultKeymapFileName, resolved)
	}
	repoRoot := filepath.Dir(resolved)
	if _, err := os.Stat(filepath.Join(repoRoot, "go.mod")); err != nil {
		t.Fatalf("解析出的仓库根目录缺少 go.mod: root=%s err=%v", repoRoot, err)
	}
}

// TestKeymapFilePersistence 验证仓库内 keymap.json 的读取兜底、自定义保存与空 SelectionModifier 保留。
func TestKeymapFilePersistence(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, DefaultKeymapFileName)

	// 文件尚未创建时应无报错返回默认 35 条配置。
	initial, err := LoadKeymapConfigFile(path)
	if err != nil {
		t.Fatalf("读取不存在配置文件不应报错: %v", err)
	}
	if len(initial.Bindings) != 35 || initial.SelectionModifier != ModShift {
		t.Fatalf("默认配置异常: len=%d selMod=%q", len(initial.Bindings), initial.SelectionModifier)
	}

	// 修改一条命令绑定并显式清空 SelectionModifier，写入后再读回校验。
	initial.Bindings[CmdDuplicateLine] = kb("KeyB", "B", ModCtrl, ModMeta)
	initial.SelectionModifier = ""
	if err := SaveKeymapConfigFile(path, initial); err != nil {
		t.Fatalf("保存 keymap.json 失败: %v", err)
	}

	reloaded, err := LoadKeymapConfigFile(path)
	if err != nil {
		t.Fatalf("重读 keymap.json 失败: %v", err)
	}
	if FormatBinding(reloaded.Bindings[CmdDuplicateLine]) != "⌃⌘B" {
		t.Fatalf("重读自定义绑定失败: got=%s", FormatBinding(reloaded.Bindings[CmdDuplicateLine]))
	}
	if reloaded.SelectionModifier != "" {
		t.Fatalf("显式禁用的 SelectionModifier 应保留为空, got=%q", reloaded.SelectionModifier)
	}
	if len(reloaded.Bindings) != 35 {
		t.Fatalf("补全后命令总数应保持 35 条, got=%d", len(reloaded.Bindings))
	}
}
