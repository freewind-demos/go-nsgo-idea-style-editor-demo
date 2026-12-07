package uiapp

import (
	"testing"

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
