package engine_test

import (
	"testing"

	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/engine"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/keymap"
)

// runClipboardCommand 在纯文本语义下执行一条复制/剪切命令，命令未生效时直接失败。
func runClipboardCommand(t *testing.T, st engine.DocumentState, cmdID keymap.CommandID) engine.DocumentState {
	t.Helper()
	next, ok := st.ExecuteCommand(engine.PlainTextSemantics{}, cmdID, false, engine.CommandOptions{})
	if !ok {
		t.Fatalf("%s 命令未生效", cmdID)
	}
	return next
}

// TestCopyWithCollapsedCaretCopiesWholeLine 验证单光标无选区复制当前整行，且文本与光标位置都不变。
func TestCopyWithCollapsedCaretCopiesWholeLine(t *testing.T) {
	src := "alpha\nbeta\n"
	st := engine.NewInitialDocumentState(src, []engine.SelectionRange{engine.Collapsed(2)}, engine.PlainTextSemantics{})
	next := runClipboardCommand(t, st, keymap.CmdCopy)

	if !next.ClipboardReady || next.PendingClipboard != "alpha\n" {
		t.Fatalf("单光标无选区复制异常: ready=%v clipboard=%q", next.ClipboardReady, next.PendingClipboard)
	}
	if next.Text != src || next.Selections[0] != engine.Collapsed(2) {
		t.Fatalf("复制不应改动文档: text=%q sel=%+v", next.Text, next.Selections)
	}

	// 文档最后一行没有末尾换行符时同样补上，符合 IDEA 的整行复制习惯。
	single := engine.NewInitialDocumentState("alpha", []engine.SelectionRange{engine.Collapsed(2)}, engine.PlainTextSemantics{})
	if got := runClipboardCommand(t, single, keymap.CmdCopy).PendingClipboard; got != "alpha\n" {
		t.Fatalf("末行无换行时复制异常: %q", got)
	}
}

// TestCopyEmptyDocumentKeepsClipboardEmpty 验证完全空文档复制空串，而不是一个换行符。
func TestCopyEmptyDocumentKeepsClipboardEmpty(t *testing.T) {
	st := engine.NewInitialDocumentState("", []engine.SelectionRange{engine.Collapsed(0)}, engine.PlainTextSemantics{})
	next := runClipboardCommand(t, st, keymap.CmdCopy)

	if !next.ClipboardReady || next.PendingClipboard != "" {
		t.Fatalf("空文档复制异常: ready=%v clipboard=%q", next.ClipboardReady, next.PendingClipboard)
	}
}

// TestCopyDedupesLineCarets 验证多光标按文档行号升序去重后逐行复制，同一行只复制一次。
func TestCopyDedupesLineCarets(t *testing.T) {
	src := "a\nb\nc\nd\n"

	// 同一行的两个光标只产出一次该行内容。
	sameLine := engine.NewInitialDocumentState(src, []engine.SelectionRange{engine.Collapsed(0), engine.Collapsed(1)}, engine.PlainTextSemantics{})
	if got := runClipboardCommand(t, sameLine, keymap.CmdCopy).PendingClipboard; got != "a\n" {
		t.Fatalf("同一行多光标复制异常: %q", got)
	}

	// 跨行且光标给出顺序与行号相反时，仍按行号升序拼接，并跳过未被光标覆盖的中间行。
	crossLine := engine.NewInitialDocumentState(src, []engine.SelectionRange{engine.Collapsed(4), engine.Collapsed(0)}, engine.PlainTextSemantics{})
	if got := runClipboardCommand(t, crossLine, keymap.CmdCopy).PendingClipboard; got != "a\nc\n" {
		t.Fatalf("跨行多光标复制异常: %q", got)
	}
}

// TestCopyNonEmptySelectionsJoinInOrder 验证存在非空选区时按顺序拼接选区文本，折叠光标不参与。
func TestCopyNonEmptySelectionsJoinInOrder(t *testing.T) {
	src := "one two three"
	st := engine.NewInitialDocumentState(src, []engine.SelectionRange{
		{Anchor: 8, Active: 13},
		{Anchor: 0, Active: 3},
		engine.Collapsed(4),
	}, engine.PlainTextSemantics{})
	next := runClipboardCommand(t, st, keymap.CmdCopy)

	if got := next.PendingClipboard; got != "one\nthree" {
		t.Fatalf("多选区复制异常: %q", got)
	}
	if next.Text != src {
		t.Fatalf("复制不应改动文档: %q", next.Text)
	}
}

// TestCutWithCollapsedCaretRemovesWholeLine 验证无选区剪切先复制整行再删掉整行，并尽量保持原列。
func TestCutWithCollapsedCaretRemovesWholeLine(t *testing.T) {
	st := engine.NewInitialDocumentState("alpha\nbeta\n", []engine.SelectionRange{engine.Collapsed(2)}, engine.PlainTextSemantics{})
	next := runClipboardCommand(t, st, keymap.CmdCut)

	if got := next.PendingClipboard; got != "alpha\n" {
		t.Fatalf("无选区剪切剪贴板异常: %q", got)
	}
	if next.Text != "beta\n" {
		t.Fatalf("无选区剪切删行异常: %q", next.Text)
	}
	// 光标折叠到删除后同一列（第 2 列），而不是跳跃到行首。
	if len(next.Selections) != 1 || next.Selections[0] != engine.Collapsed(2) {
		t.Fatalf("无选区剪切后的光标异常: %+v", next.Selections)
	}
}

// TestCutSingleLineDocumentEmptiesLine 验证单行文档剪切后清空该行。
func TestCutSingleLineDocumentEmptiesLine(t *testing.T) {
	st := engine.NewInitialDocumentState("alpha", []engine.SelectionRange{engine.Collapsed(2)}, engine.PlainTextSemantics{})
	next := runClipboardCommand(t, st, keymap.CmdCut)

	if got := next.PendingClipboard; got != "alpha\n" {
		t.Fatalf("单行文档剪切剪贴板异常: %q", got)
	}
	if next.Text != "" || next.Selections[0] != engine.Collapsed(0) {
		t.Fatalf("单行文档剪切异常: text=%q sel=%+v", next.Text, next.Selections)
	}
}

// TestCutDedupesLineCarets 验证多光标无选区剪切按行号升序去重复制并删除对应整行。
func TestCutDedupesLineCarets(t *testing.T) {
	st := engine.NewInitialDocumentState("a\nb\nc\nd\n", []engine.SelectionRange{
		engine.Collapsed(0), engine.Collapsed(4), engine.Collapsed(1),
	}, engine.PlainTextSemantics{})
	next := runClipboardCommand(t, st, keymap.CmdCut)

	if got := next.PendingClipboard; got != "a\nc\n" {
		t.Fatalf("多光标剪切剪贴板异常: %q", got)
	}
	if next.Text != "b\nd\n" {
		t.Fatalf("多光标剪切删行异常: %q", next.Text)
	}
	if len(next.Selections) != 2 || next.Selections[0] != engine.Collapsed(0) || next.Selections[1] != engine.Collapsed(2) {
		t.Fatalf("多光标剪切后的光标异常: %+v", next.Selections)
	}
}

// TestCutNonEmptySelectionsOnlyRemovesRanges 验证存在非空选区时只移除选区区间，
// 混在多光标里的折叠光标不会多做一次退格删除，其所在行内容完整保留。
func TestCutNonEmptySelectionsOnlyRemovesRanges(t *testing.T) {
	st := engine.NewInitialDocumentState("abc def", []engine.SelectionRange{
		{Anchor: 0, Active: 3},
		engine.Collapsed(5),
	}, engine.PlainTextSemantics{})
	next := runClipboardCommand(t, st, keymap.CmdCut)

	if got := next.PendingClipboard; got != "abc" {
		t.Fatalf("选区剪切剪贴板异常: %q", got)
	}
	if next.Text != " def" {
		t.Fatalf("选区剪切只能删掉选区内容: %q", next.Text)
	}
	if len(next.Selections) != 2 || next.Selections[0] != engine.Collapsed(0) || next.Selections[1] != engine.Collapsed(2) {
		t.Fatalf("选区剪切后的光标异常: %+v", next.Selections)
	}
}
