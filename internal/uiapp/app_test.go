package uiapp

import (
	"strings"
	"testing"

	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/lang"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestMain 将测试主线程交由 nsgotest 托管，保证跨平台无头 UI 测试正常运行。
func TestMain(m *testing.M) {
	nsgotest.Main(m)
}

// TestEditorAppSmoke 验证桌面编辑器组件树在无头环境中可正常挂载、渲染并执行基础快捷键动作。
func TestEditorAppSmoke(t *testing.T) {
	app := nsgotest.Start(t, Root, nsgotest.Size(1340, 840))
	if !app.Exists("id:idea-code-editor") {
		t.Fatalf("未找到主代码编辑器组件")
	}
	if !app.Exists("id:lang-select") {
		t.Fatalf("未找到语言切换下拉控件")
	}
	// 触发 Cmd+F 打开查找条并验证查找输入框出现。
	app.Key("meta+f")
	if !app.Exists("id:find-input") {
		t.Fatalf("按下 meta+f 后未显示查找输入框")
	}
	// 按 Esc 关闭查找条。
	app.Key("escape")
	if app.Exists("id:find-input") {
		t.Fatalf("按下 escape 后查找条未关闭")
	}
}

// TestClipboardLineCommands 验证无选区时 ⌘C 与 ⌘X 经引擎命令写入系统剪贴板，且 ⌘X 可被 ⌘Z 完整撤销。
func TestClipboardLineCommands(t *testing.T) {
	app := nsgotest.Start(t, Root, nsgotest.Size(1340, 840))
	app.Settle()

	// 开箱光标位于文档首行首列，整行内容就是 TypeScript 示例的第一行。
	firstLine := strings.Split(lang.TypeScriptSemantics{}.Sample(), "\n")[0]
	if firstLine == "" {
		t.Fatalf("示例首行为空，无法验证整行复制")
	}
	lineText := firstLine + "\n"

	// 无选区 ⌘C：剪贴板拿到整行文本与末尾换行，文档保持不变。
	app.Key("meta+c")
	if app.Clipboard != lineText {
		t.Fatalf("无选区 ⌘C 剪贴板异常: %q", app.Clipboard)
	}
	if !app.Exists("id:idea-code-editor >> text:\"" + firstLine + "\"") {
		t.Fatalf("⌘C 不应改动文档内容")
	}

	// 无选区 ⌘X：剪贴板同样拿到整行文本，同时该行从文档里消失。
	app.Key("meta+x")
	if app.Clipboard != lineText {
		t.Fatalf("无选区 ⌘X 剪贴板异常: %q", app.Clipboard)
	}
	if app.Exists("id:idea-code-editor >> text:\"" + firstLine + "\"") {
		t.Fatalf("⌘X 后该行应被移除")
	}

	// 无头测试环境按非 Apple 修饰键运行，编辑器的 mod+z 落为 ctrl+z；真实 macOS 上同一个绑定就是 ⌘Z。
	app.Key("ctrl+z")
	if !app.Exists("id:idea-code-editor >> text:\"" + firstLine + "\"") {
		t.Fatalf("撤销后应恢复被剪切的整行")
	}
}

// TestClipboardCutWithMultiCaretUndo 验证多光标整行剪切后撤销能把文本与多光标一起恢复。
func TestClipboardCutWithMultiCaretUndo(t *testing.T) {
	app := nsgotest.Start(t, Root, nsgotest.Size(1340, 840))
	app.Settle()

	sample := lang.TypeScriptSemantics{}.Sample()
	lines := strings.Split(sample, "\n")
	if len(lines) < 4 || lines[0] == "" || lines[1] == "" || lines[2] == "" {
		t.Fatalf("示例前 4 行不可用：%q", lines[:4])
	}

	// 两次 Ctrl+Shift+Down 造出跨 3 行的列光标。
	app.Key("ctrl+shift+down")
	app.Key("ctrl+shift+down")
	if !app.Exists("text:光标 3") {
		t.Fatalf("未造出 3 个列光标")
	}

	// 无选区复制：三行按行号升序拼接，每行都带末尾换行。
	want := lines[0] + "\n" + lines[1] + "\n" + lines[2] + "\n"
	app.Key("meta+c")
	if app.Clipboard != want {
		t.Fatalf("多光标整行复制异常: %q", app.Clipboard)
	}

	// 无选区剪切：同样写剪贴板，并把这三行从文档里删掉。
	app.Key("meta+x")
	if app.Clipboard != want {
		t.Fatalf("多光标整行剪切异常: %q", app.Clipboard)
	}
	if app.Exists("id:idea-code-editor >> text:\"" + lines[0] + "\"") {
		t.Fatalf("剪切后该行应被移除")
	}

	// 剪切后再复制，拿到的是删行后的新首行，说明剪贴板与文档同步推进。
	app.Key("meta+c")
	if app.Clipboard != lines[3]+"\n" {
		t.Fatalf("剪切后再复制应为新首行: got=%q want=%q", app.Clipboard, lines[3]+"\n")
	}

	// 撤销同时恢复文本与多光标。
	app.Key("ctrl+z")
	if !app.Exists("id:idea-code-editor >> text:\"" + lines[0] + "\"") {
		t.Fatalf("撤销后应恢复被剪切的行")
	}
	if !app.Exists("text:光标 3") {
		t.Fatalf("撤销后应恢复 3 个光标")
	}
}
