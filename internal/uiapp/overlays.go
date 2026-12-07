package uiapp

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/engine"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/keymap"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/editor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// inlineOverlayBarView 根据当前激活的浮层类型在编辑器顶部渲染查找/替换条或跳行条。
func (a *appController) inlineOverlayBarView() core.Node {
	colors := ui.ColorsOf(a.cx)
	return core.Show{
		When: func() bool {
			ov := a.docState.Get().ActiveOverlay
			return ov == engine.OverlayFind || ov == engine.OverlayReplace || ov == engine.OverlayGotoLine
		},
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				StyleFunc: func() core.Style {
					return core.Style{
						Direction:         core.Column,
						Gap:               6,
						Padding:           core.Symmetric(8, 12),
						Background:        colors.Inset(),
						Borders:     core.Edges{Bottom: 1},
						BorderColor: colors.Border(),
					}
				},
				Children: []core.Node{
					core.Show{
						When: func() bool {
							ov := a.docState.Get().ActiveOverlay
							return ov == engine.OverlayFind || ov == engine.OverlayReplace
						},
						Then: func(cx *core.Scope) core.Node {
							return a.findReplaceBarView(cx)
						},
					},
					core.Show{
						When: func() bool {
							return a.docState.Get().ActiveOverlay == engine.OverlayGotoLine
						},
						Then: func(cx *core.Scope) core.Node {
							return a.gotoLineBarView(cx)
						},
					},
				},
			}
		},
	}
}

// findReplaceBarView 构建查找与替换内联工具条（对接 NSGo editor.Search 与 Replace/ReplaceAll）。
func (a *appController) findReplaceBarView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	matchSummary := func() string {
		if a.searchQuery.Get() == "" {
			return "0 / 0"
		}
		res := a.searchResult.Get()
		if res.Error != "" {
			return "正则错误"
		}
		if res.Count == 0 {
			return "无匹配"
		}
		if res.Current < 0 {
			return fmt.Sprintf("%d 项", res.Count)
		}
		return fmt.Sprintf("%d / %d", res.Current+1, res.Count)
	}

	return core.View{
		Style: core.Style{Direction: core.Column, Gap: 6},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
				Children: []core.Node{
					core.View{
						Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(160)},
						Children: []core.Node{
							ui.Input{
								Ref:         a.findInputRef,
								Value:       a.searchQuery.Get,
								OnChange:    a.searchQuery.Set,
								OnSubmit:    func(string) { a.editorRef.Run(editor.FindNext) },
								Placeholder: "查找文本...",
								TestID:      "find-input",
							},
						},
					},
					ui.ToggleButton{Text: "Aa", Label: "区分大小写", On: a.caseSensitive.Get, OnChange: a.caseSensitive.Set},
					ui.ToggleButton{Text: "W", Label: "全词匹配", On: a.wholeWord.Get, OnChange: a.wholeWord.Set},
					ui.ToggleButton{Text: ".*", Label: "正则表达式", On: a.regexMode.Get, OnChange: a.regexMode.Set},
					ui.Textf(matchSummary, 12, ui.Medium, colors.Muted),
					ui.Button{
						Icon:    lucide.ChevronUp,
						Label:   "上一个匹配",
						Variant: ui.ButtonGhost,
						Size:    ui.SizeSmall,
						OnPress: func() { a.editorRef.Run(editor.FindPrevious) },
					},
					ui.Button{
						Icon:    lucide.ChevronDown,
						Label:   "下一个匹配",
						Variant: ui.ButtonGhost,
						Size:    ui.SizeSmall,
						OnPress: func() { a.editorRef.Run(editor.FindNext) },
					},
					ui.Button{
						Icon:    lucide.X,
						Label:   "关闭查找",
						Variant: ui.ButtonGhost,
						Size:    ui.SizeSmall,
						OnPress: a.closeActiveOverlay,
					},
				},
			},
			core.Show{
				When: func() bool {
					return a.docState.Get().ActiveOverlay == engine.OverlayReplace
				},
				Then: func(cx *core.Scope) core.Node {
					return core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
						Children: []core.Node{
							core.View{
								Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(160)},
								Children: []core.Node{
									ui.Input{
										Value:       a.replaceText.Get,
										OnChange:    a.replaceText.Set,
										OnSubmit:    func(string) { a.editorRef.Replace(a.replaceText.GetUntracked()) },
										Placeholder: "替换为...",
										TestID:      "replace-input",
									},
								},
							},
							ui.Button{
								Text:    "替换",
								Variant: ui.ButtonSecondary,
								Size:    ui.SizeSmall,
								OnPress: func() { a.editorRef.Replace(a.replaceText.GetUntracked()) },
							},
							ui.Button{
								Text:    "全部替换",
								Variant: ui.ButtonPrimary,
								Size:    ui.SizeSmall,
								OnPress: func() {
									n := a.editorRef.ReplaceAll(a.replaceText.GetUntracked())
									st := a.docState.GetUntracked()
									st.LastNote = fmt.Sprintf("替换 %d 处", n)
									a.docState.Set(st)
								},
							},
						},
					}
				},
			},
		},
	}
}

// gotoLineBarView 构建跳转到指定行（Cmd+G）输入条。
func (a *appController) gotoLineBarView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	submitGoto := func() {
		raw := strings.TrimSpace(a.gotoInput.GetUntracked())
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			n = 1
		}
		a.executeCommand(keymap.CmdGotoLine, false, engine.CommandOptions{
			LineNumber:    n,
			HasLineNumber: true,
		})
	}

	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
		Children: []core.Node{
			ui.Text("跳转行号", 12, ui.Medium, colors.Muted),
			core.View{
				Style: core.Style{Width: core.Pt(140)},
				Children: []core.Node{
					ui.Input{
						Ref:         a.gotoInputRef,
						Value:       a.gotoInput.Get,
						OnChange:    a.gotoInput.Set,
						OnSubmit:    func(string) { submitGoto() },
						Placeholder: "输入 1-based 行号",
						TestID:      "goto-line-input",
					},
				},
			},
			ui.Button{
				Text:    "跳转",
				Variant: ui.ButtonPrimary,
				Size:    ui.SizeSmall,
				OnPress: submitGoto,
			},
			ui.Button{
				Icon:    lucide.X,
				Label:   "取消",
				Variant: ui.ButtonGhost,
				Size:    ui.SizeSmall,
				OnPress: a.closeActiveOverlay,
			},
		},
	}
}

// outlineModalView 构建结构大纲弹窗（Cmd+F12），支持高亮当前符号并点击直达跳转。
func (a *appController) outlineModalView() core.Node {
	colors := ui.ColorsOf(a.cx)
	return ui.Dialog{
		Open: func() bool {
			return a.docState.Get().ActiveOverlay == engine.OverlayOutline
		},
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				a.closeActiveOverlay()
			}
		},
		TitleFunc: func() string {
			langSem := a.registry.Get(a.langID.Get())
			return "结构大纲 · " + langSem.FileName()
		},
		Style: core.Style{Width: core.Pt(460), MaxHeight: core.Pt(520)},
		Children: []core.Node{
			ui.ScrollView{
				Style:        core.Style{Height: core.Pt(320)},
				ContentStyle: core.Style{Gap: 4},
				Children: []core.Node{
					core.Show{
						When: func() bool { return len(a.docState.Get().Outline.Items) == 0 },
						Then: func(cx *core.Scope) core.Node {
							return ui.Text("当前文档暂无大纲条目", 13, ui.Regular, colors.Muted)
						},
						Else: func(cx *core.Scope) core.Node {
							return core.Each(
								func() []engine.OutlineItem {
									return a.docState.Get().Outline.Items
								},
								func(item engine.OutlineItem) string { return item.ID },
								func(cx *core.Scope, item func() engine.OutlineItem, idx func() int) core.Node {
									isActive := func() bool {
										return idx() == a.docState.Get().Outline.ActiveIndex
									}
									return core.View{
										StyleFunc: func() core.Style {
											it := item()
											bg := core.Color(0)
											if isActive() {
												bg = ui.Alpha(colors.Accent(), 0.16)
											}
											return core.Style{
												Direction:      core.Row,
												AlignItems:     core.AlignCenter,
												JustifyContent: core.JustifySpaceBetween,
												Padding:        core.Edges{Left: core.Points(10 + it.Depth*16), Right: 10, Top: 6, Bottom: 6},
												CornerRadius:   ui.RadiusControl,
												Background:     bg,
												Hover:          &core.Style{Background: colors.Hover()},
											}
										},
										OnPress: func(core.PressEvent) {
											a.executeCommand(keymap.CmdShowOutline, false, engine.CommandOptions{
												OutlineItemIndex: idx(),
												HasOutlineIndex:  true,
											})
										},
										Children: []core.Node{
											core.View{
												Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
												Children: []core.Node{
													ui.Badge{
														TextFunc: func() string { return string(item().Kind) },
														VariantFunc: func() ui.BadgeVariant {
															if isActive() {
																return ui.BadgeAccent
															}
															return ui.BadgeNeutral
														},
													},
													ui.Textf(func() string { return item().Name }, 13, ui.Medium, colors.Text),
												},
											},
											ui.Textf(func() string { return fmt.Sprintf("L%d", item().Line) }, 12, ui.Regular, colors.Muted),
										},
									}
								},
							)
						},
					},
				},
			},
		},
		Footer: []core.Node{
			ui.Button{
				Text:    "关闭",
				Variant: ui.ButtonSecondary,
				OnPress: a.closeActiveOverlay,
			},
		},
	}
}
