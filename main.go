// Package main 启动基于 Go 与 NSGo 的 IDEA 风格桌面代码编辑器 Demo。
package main

import (
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/uiapp"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

// main 初始化桌面主窗口并以深色 IDE 主题运行 NSGo 应用事件循环。
func main() {
	nsgo.Run(
		uiapp.Root,
		nsgo.WindowSize(1340, 840),
		nsgo.Appearance(core.AppearanceDark),
	)
}
