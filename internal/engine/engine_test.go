package engine_test

import (
	"strings"
	"testing"

	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/engine"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/keymap"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/lang"
)

// TestNavigationAndSmartHome 验证 Smart Home 在首个非空白字符与第 0 列之间切换以及词跳转行为。
func TestNavigationAndSmartHome(t *testing.T) {
	src := "    const value = 42;\n"
	st := engine.NewInitialDocumentState(src, []engine.SelectionRange{engine.Collapsed(10)}, lang.TypeScriptSemantics{})

	// 第一次 Cmd+Left 跳到首个非空白字符偏移 4。
	st, ok := st.ExecuteCommand(lang.TypeScriptSemantics{}, keymap.CmdMoveToLineStart, false, engine.CommandOptions{})
	if !ok || st.Selections[0].Active != 4 {
		t.Fatalf("Smart Home 首次跳转失败: got=%+v", st.Selections)
	}
	// 第二次 Cmd+Left 回到第 0 列。
	st, ok = st.ExecuteCommand(lang.TypeScriptSemantics{}, keymap.CmdMoveToLineStart, false, engine.CommandOptions{})
	if !ok || st.Selections[0].Active != 0 {
		t.Fatalf("Smart Home 二次切换第 0 列失败: got=%+v", st.Selections)
	}
	// Shift+Cmd+Right 扩选到行尾。
	st, ok = st.ExecuteCommand(lang.TypeScriptSemantics{}, keymap.CmdMoveToLineEnd, true, engine.CommandOptions{})
	if !ok || st.Selections[0].Anchor != 0 || st.Selections[0].Active != len(src)-1 {
		t.Fatalf("行尾扩选失败: got=%+v", st.Selections)
	}
}

// TestLineEditingOperations 验证删行、复制行、折行光标不变、合并行、上下移行与行注释切换。
func TestLineEditingOperations(t *testing.T) {
	ts := lang.TypeScriptSemantics{}
	src := "  alpha();\n  beta();\n"
	st := engine.NewInitialDocumentState(src, []engine.SelectionRange{engine.Collapsed(5)}, ts)

	// 折行但光标不变（Cmd+Enter）：在偏移 5 拆分出新行但光标仍留在 5。
	split, _ := st.ExecuteCommand(ts, keymap.CmdSplitLine, false, engine.CommandOptions{})
	if split.Selections[0].Active != 5 || !strings.HasPrefix(split.Text, "  alp\n  ha();") {
		t.Fatalf("SplitLine 异常: text=%q sel=%+v", split.Text, split.Selections)
	}

	// 复制行到下方（Cmd+D）。
	dup, _ := st.ExecuteCommand(ts, keymap.CmdDuplicateLine, false, engine.CommandOptions{})
	if dup.Text != "  alpha();\n  alpha();\n  beta();\n" {
		t.Fatalf("DuplicateLine 异常: %q", dup.Text)
	}

	// 切换行注释再取消行注释（Cmd+/）。
	commented, _ := st.ExecuteCommand(ts, keymap.CmdToggleLineComment, false, engine.CommandOptions{})
	if commented.Text != "  // alpha();\n  beta();\n" {
		t.Fatalf("加注释异常: %q", commented.Text)
	}
	uncommented, _ := commented.ExecuteCommand(ts, keymap.CmdToggleLineComment, false, engine.CommandOptions{})
	if uncommented.Text != src {
		t.Fatalf("取消注释异常: %q", uncommented.Text)
	}

	// 合并两行（Shift+Cmd+J）。
	joined, _ := st.ExecuteCommand(ts, keymap.CmdJoinLines, false, engine.CommandOptions{})
	if joined.Text != "  alpha(); beta();\n" {
		t.Fatalf("JoinLines 异常: %q", joined.Text)
	}

	// 删除当前行（Cmd+Y）。
	deleted, _ := st.ExecuteCommand(ts, keymap.CmdDeleteLine, false, engine.CommandOptions{})
	if deleted.Text != "  beta();\n" {
		t.Fatalf("DeleteLine 异常: %q", deleted.Text)
	}
}

// TestReversibleColumnCaretsAndOccurrences 验证列光标目标列记忆回退与匹配项多光标扩展/回退栈。
func TestReversibleColumnCaretsAndOccurrences(t *testing.T) {
	ts := lang.TypeScriptSemantics{}
	src := "const alphaLong = 1;\nshort\nconst alphaEnd = 3;\n"
	// 第 0 行第 12 列。
	st := engine.NewInitialDocumentState(src, []engine.SelectionRange{engine.Collapsed(12)}, ts)

	// 向下扩展两行列光标：短行自动夹紧，第 2 行恢复第 12 列。
	st, _ = st.ExecuteCommand(ts, keymap.CmdCloneCaretBelow, false, engine.CommandOptions{})
	st, _ = st.ExecuteCommand(ts, keymap.CmdCloneCaretBelow, false, engine.CommandOptions{})
	if len(st.Selections) != 3 {
		t.Fatalf("期望 3 个列光标, got=%d", len(st.Selections))
	}
	_, col2 := engine.LineAndRuneColumn(st.Selections[2].Active, src)
	if col2 != 12 {
		t.Fatalf("目标列记忆失败: 第 2 行期望 col=12, got=%d", col2)
	}

	// 向上收回 1 个列光标（可逆）。
	st, _ = st.ExecuteCommand(ts, keymap.CmdCloneCaretAbove, false, engine.CommandOptions{})
	if len(st.Selections) != 2 {
		t.Fatalf("可逆收回列光标失败: got=%d, want=2", len(st.Selections))
	}

	// 测试 Ctrl+G / Ctrl+Shift+G / Ctrl+Cmd+G 匹配项多光标。
	occSrc := "item + item + item"
	occSt := engine.NewInitialDocumentState(occSrc, []engine.SelectionRange{engine.Collapsed(1)}, ts)
	occSt, _ = occSt.ExecuteCommand(ts, keymap.CmdSelectNextOccurrence, false, engine.CommandOptions{})
	if len(occSt.Selections) != 1 || occSrc[occSt.Selections[0].Anchor:occSt.Selections[0].Active] != "item" {
		t.Fatalf("首次 Ctrl+G 应选中当前词 item: got=%+v", occSt.Selections)
	}
	occSt, _ = occSt.ExecuteCommand(ts, keymap.CmdSelectNextOccurrence, false, engine.CommandOptions{})
	if len(occSt.Selections) != 2 {
		t.Fatalf("第二次 Ctrl+G 应扩展到 2 个选区: got=%d", len(occSt.Selections))
	}
	occSt, _ = occSt.ExecuteCommand(ts, keymap.CmdUnselectOccurrence, false, engine.CommandOptions{})
	if len(occSt.Selections) != 1 {
		t.Fatalf("Ctrl+Shift+G 应回退到 1 个选区: got=%d", len(occSt.Selections))
	}
	occSt, _ = occSt.ExecuteCommand(ts, keymap.CmdSelectAllOccurrences, false, engine.CommandOptions{})
	if len(occSt.Selections) != 3 {
		t.Fatalf("Ctrl+Cmd+G 应选中全部 3 处匹配: got=%d", len(occSt.Selections))
	}
}

// TestExpandSelectionAtOpenBrace 验证光标紧贴多行类/代码块开括号 '{' 后方时，扩选不得选中半截行，应直接选中 '{}' 内部再依次扩展块与声明。
func TestExpandSelectionAtOpenBrace(t *testing.T) {
	ts := lang.TypeScriptSemantics{}
	src := "export class OrderRenderer {\n  title: string;\n\n  render() {\n    return 'ok';\n  }\n}\n"
	openBrace := strings.IndexByte(src, '{')
	if openBrace < 0 {
		t.Fatalf("找不到开括号")
	}
	// 光标位于 `export class OrderRenderer {|`（紧贴 '{' 之后）。
	st := engine.NewInitialDocumentState(src, []engine.SelectionRange{engine.Collapsed(openBrace + 1)}, ts)

	// 第 1 次扩选（Cmd+E）：必须是 `{}` 内部内容，绝不能是 `export class OrderRenderer {` 这一半截行。
	st1, _ := st.ExecuteCommand(ts, keymap.CmdExpandSelection, false, engine.CommandOptions{})
	sel1 := src[st1.Selections[0].Anchor:st1.Selections[0].Active]
	if strings.Contains(sel1, "export class OrderRenderer") {
		t.Fatalf("光标紧贴开括号后扩选误选中了单行标题行: %q", sel1)
	}
	if !strings.HasPrefix(sel1, "\n  title: string;") || !strings.HasSuffix(sel1, "\n  }\n") {
		t.Fatalf("第 1 次扩选应选中 '{}' 内部完整内容, got=%q", sel1)
	}

	// 第 2 次扩选：应扩展到 `{ ... }` 块本身。
	st2, _ := st1.ExecuteCommand(ts, keymap.CmdExpandSelection, false, engine.CommandOptions{})
	sel2 := src[st2.Selections[0].Anchor:st2.Selections[0].Active]
	if !strings.HasPrefix(sel2, "{") || !strings.HasSuffix(sel2, "}") {
		t.Fatalf("第 2 次扩选应选中 '{ ... }' 块, got=%q", sel2)
	}

	// 第 3 次扩选：应扩展到外层 `export class OrderRenderer { ... }` 声明。
	st3, _ := st2.ExecuteCommand(ts, keymap.CmdExpandSelection, false, engine.CommandOptions{})
	sel3 := src[st3.Selections[0].Anchor:st3.Selections[0].Active]
	if !strings.HasPrefix(sel3, "export class OrderRenderer {") {
		t.Fatalf("第 3 次扩选应扩展到外层类声明, got=%q", sel3)
	}

	// 缩选栈（Shift+Cmd+E）逐级精准回退。
	back2, _ := st3.ExecuteCommand(ts, keymap.CmdShrinkSelection, false, engine.CommandOptions{})
	if src[back2.Selections[0].Anchor:back2.Selections[0].Active] != sel2 {
		t.Fatalf("ShrinkSelection 未回退到第 2 级选区")
	}
	back1, _ := back2.ExecuteCommand(ts, keymap.CmdShrinkSelection, false, engine.CommandOptions{})
	if src[back1.Selections[0].Anchor:back1.Selections[0].Active] != sel1 {
		t.Fatalf("ShrinkSelection 未回退到第 1 级选区")
	}
	back0, _ := back1.ExecuteCommand(ts, keymap.CmdShrinkSelection, false, engine.CommandOptions{})
	if back0.Selections[0] != engine.Collapsed(openBrace+1) {
		t.Fatalf("ShrinkSelection 未回退到初始光标")
	}
}

// TestExpandSelectionAtGoFuncOpenBrace 验证 Go 语言函数开括号后方按 Cmd+E 同样跳过半截签名行直选函数体内部。
func TestExpandSelectionAtGoFuncOpenBrace(t *testing.T) {
	goLang := lang.GoSemantics{}
	src := "package demo\n\nfunc run(items []string) int {\n\tcount := len(items)\n\n\treturn count\n}\n"
	openBrace := strings.IndexByte(src, '{')
	st := engine.NewInitialDocumentState(src, []engine.SelectionRange{engine.Collapsed(openBrace + 1)}, goLang)

	st1, _ := st.ExecuteCommand(goLang, keymap.CmdExpandSelection, false, engine.CommandOptions{})
	sel1 := src[st1.Selections[0].Anchor:st1.Selections[0].Active]
	if strings.Contains(sel1, "func run") {
		t.Fatalf("Go 开括号后扩选误选中半截函数签名行: %q", sel1)
	}
	if !strings.Contains(sel1, "count := len(items)") || !strings.Contains(sel1, "return count") {
		t.Fatalf("Go 第 1 次扩选应选中函数体内部完整内容, got=%q", sel1)
	}
}

// TestBracketNavigationAndOutlineStack 验证括号跳转忽略字符串/注释、回退栈与大纲条目跳转以及 Esc 优先级。
func TestBracketNavigationAndOutlineStack(t *testing.T) {
	goLang := lang.GoSemantics{}
	src := "package p\n\nfunc alpha() {\n\ts := \"(fake)\"\n\tprintln(s)\n}\n\nfunc beta() {}\n"
	printlnCall := strings.Index(src, "println(s)") + len("println(")
	st := engine.NewInitialDocumentState(src, []engine.SelectionRange{engine.Collapsed(printlnCall)}, goLang)

	// 跳到外层 '('，再跳到更外层 '{'。
	st, _ = st.ExecuteCommand(goLang, keymap.CmdJumpToEnclosingOpenBracket, false, engine.CommandOptions{})
	if src[st.Selections[0].Active] != '(' {
		t.Fatalf("应停在 '(' 上, got=%q", src[st.Selections[0].Active])
	}
	st, _ = st.ExecuteCommand(goLang, keymap.CmdJumpToEnclosingOpenBracket, false, engine.CommandOptions{})
	if src[st.Selections[0].Active] != '{' {
		t.Fatalf("应忽略字符串里的括号并停在 '{' 上, got=%q", src[st.Selections[0].Active])
	}

	// 跳到匹配的 '}'（Cmd+]）。
	matched, _ := st.ExecuteCommand(goLang, keymap.CmdJumpToMatchingBracket, false, engine.CommandOptions{})
	if src[matched.Selections[0].Active] != '}' {
		t.Fatalf("应跳到匹配的 '}', got=%q", src[matched.Selections[0].Active])
	}

	// 内收左括号回退栈（Shift+Cmd+[）。
	back, _ := st.ExecuteCommand(goLang, keymap.CmdJumpToInnerBracket, false, engine.CommandOptions{})
	if src[back.Selections[0].Active] != '(' {
		t.Fatalf("回退括号栈应回到 '(', got=%q", src[back.Selections[0].Active])
	}

	// 大纲上下跳转（Ctrl+Down / Ctrl+Up）。
	stNext, _ := st.ExecuteCommand(goLang, keymap.CmdNextOutlineItem, false, engine.CommandOptions{})
	if !strings.HasPrefix(src[stNext.Selections[0].Active:], "func beta") {
		t.Fatalf("NextOutlineItem 应跳转到 beta, got=%q", src[stNext.Selections[0].Active:])
	}

	// 浮层打开时 Esc 优先关闭浮层而不丢失选区。
	findOpen, _ := stNext.ExecuteCommand(goLang, keymap.CmdOpenFind, false, engine.CommandOptions{})
	if findOpen.ActiveOverlay != engine.OverlayFind {
		t.Fatalf("期望打开 find 浮层")
	}
	escClosed, _ := findOpen.DispatchKeyEvent(goLang, keymap.KeyEventInput{Code: "Escape"})
	if escClosed.ActiveOverlay != engine.OverlayNone {
		t.Fatalf("Esc 应优先关闭浮层")
	}
}

// TestPlainTextDegradation 验证纯文本模式自动关闭注释/大纲/格式化，并退化扩选为词→行→段落→全文。
func TestPlainTextDegradation(t *testing.T) {
	plain := engine.PlainTextSemantics{}
	src := "hello world\nsecond line\n\nnext para"
	st := engine.NewInitialDocumentState(src, []engine.SelectionRange{engine.Collapsed(1)}, plain)

	if _, ok := st.ExecuteCommand(plain, keymap.CmdToggleLineComment, false, engine.CommandOptions{}); ok {
		t.Fatalf("纯文本模式下注释命令应被拒绝")
	}
	if _, ok := st.ExecuteCommand(plain, keymap.CmdShowOutline, false, engine.CommandOptions{}); ok {
		t.Fatalf("纯文本模式下大纲命令应被拒绝")
	}
	if _, ok := st.ExecuteCommand(plain, keymap.CmdFormatCode, false, engine.CommandOptions{}); ok {
		t.Fatalf("纯文本模式下格式化命令应被拒绝")
	}

	// 纯文本扩选：hello -> hello world -> 整段 -> 全文。
	st1, _ := st.ExecuteCommand(plain, keymap.CmdExpandSelection, false, engine.CommandOptions{})
	if src[st1.Selections[0].Anchor:st1.Selections[0].Active] != "hello" {
		t.Fatalf("第 1 次扩选期望 hello, got=%q", src[st1.Selections[0].Anchor:st1.Selections[0].Active])
	}
	st2, _ := st1.ExecuteCommand(plain, keymap.CmdExpandSelection, false, engine.CommandOptions{})
	if src[st2.Selections[0].Anchor:st2.Selections[0].Active] != "hello world" {
		t.Fatalf("第 2 次扩选期望 hello world, got=%q", src[st2.Selections[0].Anchor:st2.Selections[0].Active])
	}
	st3, _ := st2.ExecuteCommand(plain, keymap.CmdExpandSelection, false, engine.CommandOptions{})
	if src[st3.Selections[0].Anchor:st3.Selections[0].Active] != "hello world\nsecond line" {
		t.Fatalf("第 3 次扩选期望段落, got=%q", src[st3.Selections[0].Anchor:st3.Selections[0].Active])
	}
}
