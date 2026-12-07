package uiapp

import (
	"fmt"
	"time"

	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/engine"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/keymap"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// keymapInspectorPanel 构建右侧快捷键配置与状态检查面板（含 35 条命令分组、能力裁剪、冲突检测与录制器）。
func (a *appController) keymapInspectorPanel(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	selModOptions := []ui.Option[keymap.KeyModifier]{
		{Value: keymap.ModShift, Label: "Shift (⇧)"},
		{Value: keymap.ModAlt, Label: "Option (⌥)"},
		{Value: keymap.ModCtrl, Label: "Control (⌃)"},
		{Value: keymap.ModMeta, Label: "Command (⌘)"},
		{Value: "", Label: "禁用"},
	}

	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Width:        core.Pt(410),
				FlexShrink:   core.NoShrink,
				MinHeight:    core.Pt(0),
				Direction:    core.Column,
				Background:   colors.Surface(),
				BorderWidth:  1,
				BorderColor:  colors.Border(),
				CornerRadius: ui.RadiusInset,
				Overflow:     core.Hidden,
			}
		},
		Children: []core.Node{
			// 顶部配置控制栏：命令计数、跳转选中修饰键与一键重置默认。
			core.View{
				StyleFunc: func() core.Style {
					return core.Style{
						Direction:         core.Column,
						Gap:               8,
						Padding:           core.Symmetric(10, 12),
						Borders:     core.Edges{Bottom: 1},
						BorderColor: colors.Border(),
					}
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween},
						Children: []core.Node{
							ui.Textf(func() string {
								caps := a.registry.Get(a.langID.Get()).Capabilities()
								enabled := 0
								for _, spec := range keymap.CommandSpecs {
									if keymap.IsCommandEnabled(spec.ID, caps) {
										enabled++
									}
								}
								return fmt.Sprintf("快捷键映射 (%d/%d 启用)", enabled, len(keymap.CommandSpecs))
							}, 13, ui.Semibold, colors.Text),
							ui.Button{
								Text:    "重置默认",
								Icon:    lucide.RotateCcw,
								Variant: ui.ButtonGhost,
								Size:    ui.SizeSmall,
								OnPress: a.resetKeymapDefaults,
							},
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 8},
						Children: []core.Node{
							ui.Text("跳转扩展选区修饰键", 12, ui.Regular, colors.Muted),
							ui.Select[keymap.KeyModifier]{
								Options: selModOptions,
								Value: func() keymap.KeyModifier {
									return a.activeConfig().SelectionModifier
								},
								OnChange: a.setSelectionModifier,
								Style:    core.Style{Width: core.Pt(150)},
								TestID:   "selection-modifier-select",
							},
						},
					},
				},
			},
			// 可滚动的 35 条快捷键分组列表。
			ui.ScrollView{
				Style:        core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)},
				ContentStyle: core.Style{Padding: core.All(10), Gap: 12},
				Children:     a.buildKeymapGroups(cx),
			},
		},
	}
}

// buildKeymapGroups 按 6 个功能分组生成全部 35 条命令的交互配置卡片。
func (a *appController) buildKeymapGroups(cx *core.Scope) []core.Node {
	colors := ui.ColorsOf(cx)
	var nodes []core.Node
	for _, group := range keymap.GroupOrder {
		var rows []core.Node
		for _, spec := range keymap.CommandSpecs {
			if spec.Group == group {
				rows = append(rows, a.keymapCommandRow(cx, spec))
			}
		}
		nodes = append(nodes, core.View{
			Style: core.Style{Direction: core.Column, Gap: 4},
			Children: append([]core.Node{
				ui.Text(string(group), 11, ui.Semibold, colors.Muted),
			}, rows...),
		})
	}
	return nodes
}

// keymapCommandRow 渲染单条命令的启用状态、触发按钮、当前键位徽章、冲突告警与物理按键录制框。
func (a *appController) keymapCommandRow(cx *core.Scope, spec keymap.CommandSpec) core.Node {
	colors := ui.ColorsOf(cx)
	isEnabled := func() bool {
		caps := a.registry.Get(a.langID.Get()).Capabilities()
		return keymap.IsCommandEnabled(spec.ID, caps)
	}
	isRecording := func() bool {
		return a.recordingCmd.Get() == spec.ID
	}
	conflicts := func() []keymap.CommandID {
		caps := a.registry.Get(a.langID.Get()).Capabilities()
		return keymap.FindConflicts(a.activeConfig(), spec.ID, caps)
	}

	return core.View{
		StyleFunc: func() core.Style {
			opacity := float32(1)
			if !isEnabled() {
				opacity = 0.45
			}
			bg := colors.Inset()
			if a.docState.Get().LastTriggeredCommand == spec.ID {
				bg = ui.Alpha(colors.Accent(), 0.14)
			}
			return core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				JustifyContent: core.JustifySpaceBetween,
				Padding:      core.Symmetric(6, 8),
				Gap:          6,
				CornerRadius: ui.RadiusControl,
				Background:   bg,
				Opacity:      core.Alpha(opacity),
			}
		},
		Children: []core.Node{
			// 左侧：命令标题、语言能力裁剪状态与冲突标记。
			core.View{
				Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
				Children: []core.Node{
					ui.Button{
						Icon:     lucide.Play,
						Label:    "执行 " + spec.Title,
						Variant:  ui.ButtonGhost,
						Size:     ui.SizeSmall,
						Side:     22,
						IconSize: 11,
						Disabled: func() bool { return !isEnabled() },
						OnPress: func() {
							a.executeCommand(spec.ID, false, engine.CommandOptions{})
							a.focusEditorSoon()
						},
					},
					ui.Text(spec.Title, 12, ui.Medium, colors.Text),
					core.Show{
						When: func() bool { return !isEnabled() && spec.RequiredFeature != "" },
						Then: func(cx *core.Scope) core.Node {
							return ui.Badge{Text: string(spec.RequiredFeature), Variant: ui.BadgeNeutral}
						},
					},
					core.Show{
						When: func() bool { return len(conflicts()) > 0 },
						Then: func(cx *core.Scope) core.Node {
							return ui.Badge{Text: "冲突", Variant: ui.BadgeDanger}
						},
					},
				},
			},
			// 右侧：当前快捷键按钮，点击进入独占式物理按键录制态。
			core.Show{
				When: isRecording,
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						Ref:       a.recorderRef,
						Focusable: func() bool { return true },
						StyleFunc: func() core.Style {
							return core.Style{
								Direction:    core.Row,
								AlignItems:   core.AlignCenter,
								Gap:          4,
								Padding:      core.Symmetric(4, 8),
								CornerRadius: ui.RadiusControl,
								Background:   ui.Alpha(colors.Accent(), 0.22),
								BorderWidth:  1,
								BorderColor:  colors.Accent(),
							}
						},
						OnKeyDown: func(ev core.KeyEvent) bool {
							binding, ok := keymap.KeyBindingFromNSGo(ev.Key, ev.Code, keymap.ModifiersState{
								Control:  ev.Modifiers.Control,
								Alt:      ev.Modifiers.Alt,
								Shift:    ev.Modifiers.Shift,
								Platform: ev.Modifiers.Platform,
							})
							if !ok {
								return true
							}
							a.updateBinding(spec.ID, binding)
							a.recordingCmd.Set("")
							a.focusEditorSoon()
							return true
						},
						Children: []core.Node{
							ui.Text("请按键...", 11, ui.Semibold, colors.Accent),
							ui.Button{
								Icon:     lucide.X,
								Label:    "取消录制",
								Variant:  ui.ButtonGhost,
								Size:     ui.SizeSmall,
								Side:     18,
								IconSize: 11,
								OnPress: func() {
									a.recordingCmd.Set("")
									a.focusEditorSoon()
								},
							},
						},
					}
				},
				Else: func(cx *core.Scope) core.Node {
					return ui.Button{
						TextFunc: func() string {
							return keymap.FormatBinding(a.activeConfig().Bindings[spec.ID])
						},
						Variant: ui.ButtonOutline,
						Size:    ui.SizeSmall,
						OnPress: func() {
							a.recordingCmd.Set(spec.ID)
							a.cx.AfterFunc(15*time.Millisecond, func() {
								a.recorderRef.Focus()
							})
						},
					}
				},
			},
		},
	}
}
