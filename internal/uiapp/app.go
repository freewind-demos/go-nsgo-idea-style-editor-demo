// Package uiapp 实现基于 NSGo 的 IDEA 风格代码编辑器桌面界面、动态快捷键拦截与状态协调器。
package uiapp

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/engine"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/keymap"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/lang"
	"github.com/nsgo-dev/nsgo/base/editor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	uieditor "github.com/nsgo-dev/nsgo/ui/editor"
)

// appController 集中持有跨组件共享的响应式信号、语言注册表、持久化配置与编辑器引用。
type appController struct {
	cx              *core.Scope
	registry        *lang.Registry
	langID          *core.Signal[string]
	docTexts        map[string]string
	docState        *core.Signal[engine.DocumentState]
	keymapPath      string
	keymapCfg       *core.Signal[keymap.KeymapConfig]
	recordingCmd    *core.Signal[keymap.CommandID]
	showKeymapPanel *core.Signal[bool]
	darkTheme       *core.Signal[bool]

	searchQuery   *core.Signal[string]
	replaceText   *core.Signal[string]
	caseSensitive *core.Signal[bool]
	wholeWord     *core.Signal[bool]
	regexMode     *core.Signal[bool]
	searchResult  *core.Signal[editor.SearchResult]
	gotoInput     *core.Signal[string]

	editorRef      *editor.Ref
	editorHostRef  *core.Ref
	findInputRef   *core.Ref
	gotoInputRef   *core.Ref
	recorderRef    *core.Ref
	suppressSync   bool
	ignoreOnChange bool
}

// currentLanguage 返回当前激活语言对应的语义端口。
func (a *appController) currentLanguage() engine.LanguageSemantics {
	return a.registry.Get(a.langID.GetUntracked())
}

// activeConfig 读取并补全当前生效的快捷键配置（确保新增命令也有默认映射）。
func (a *appController) activeConfig() keymap.KeymapConfig {
	return keymap.NormalizeConfig(a.keymapCfg.Get())
}

// activeConfigUntracked 在非响应式读取场景下获取完整的快捷键配置。
func (a *appController) activeConfigUntracked() keymap.KeymapConfig {
	return keymap.NormalizeConfig(a.keymapCfg.GetUntracked())
}

// saveConfigAndSync 更新内存状态并将最新快捷键配置直接写入仓库根目录 keymap.json。
func (a *appController) saveConfigAndSync(cfg keymap.KeymapConfig, note string) {
	normalized := keymap.NormalizeConfig(cfg)
	a.keymapCfg.Set(normalized)
	st := a.docState.GetUntracked()
	st.Bindings = normalized
	if err := keymap.SaveKeymapConfigFile(a.keymapPath, normalized); err != nil {
		st.LastNote = "保存失败: " + err.Error()
	} else if note != "" {
		st.LastNote = note
	}
	a.docState.Set(st)
}

// updateBinding 更新单条命令的快捷键绑定并持久化保存至仓库 keymap.json。
func (a *appController) updateBinding(id keymap.CommandID, binding keymap.KeyBinding) {
	cfg := a.activeConfigUntracked()
	cfg.Bindings[id] = keymap.CloneBinding(binding)
	a.saveConfigAndSync(cfg, "已保存快捷键至 keymap.json")
}

// setSelectionModifier 更新“跳转时同时选中”的控制修饰键并写入仓库 keymap.json。
func (a *appController) setSelectionModifier(mod keymap.KeyModifier) {
	cfg := a.activeConfigUntracked()
	cfg.SelectionModifier = mod
	a.saveConfigAndSync(cfg, "已保存扩选修饰键至 keymap.json")
}

// resetKeymapDefaults 恢复全部 35 条快捷键到 macOS 默认方案并写回仓库 keymap.json。
func (a *appController) resetKeymapDefaults() {
	def := keymap.DefaultKeymapConfig()
	a.saveConfigAndSync(def, "已重置默认快捷键")
	a.recordingCmd.Set("")
}

// switchLanguage 切换当前编辑语言并保留原语言缓冲区内容。
func (a *appController) switchLanguage(nextID string) {
	curID := a.langID.GetUntracked()
	if curID == nextID {
		return
	}
	if a.editorRef != nil {
		a.docTexts[curID] = a.editorRef.Value()
	}
	nextLang := a.registry.Get(nextID)
	nextText, ok := a.docTexts[nextID]
	if !ok {
		nextText = nextLang.Sample()
		a.docTexts[nextID] = nextText
	}
	a.ignoreOnChange = true
	a.suppressSync = true
	a.langID.Set(nextID)
	if a.editorRef != nil {
		a.editorRef.SetValue(nextText)
		a.editorRef.ClearHistory()
		a.editorRef.SetSelections([]editor.Selection{{}})
	}
	a.ignoreOnChange = false
	a.suppressSync = false

	st := engine.NewInitialDocumentState(nextText, nil, nextLang)
	st.Bindings = a.activeConfigUntracked()
	st.LastNote = "切换语言: " + nextLang.Label()
	a.docState.Set(st)
	a.focusEditorSoon()
}

// focusEditorSoon 在当前提交Pass结束后把键盘焦点交回主编辑器。
func (a *appController) focusEditorSoon() {
	a.cx.AfterFunc(10*time.Millisecond, func() {
		a.editorRef.Focus()
	})
}

// editorSelsToEngine 将 NSGo 编辑器选区（主选区在末尾）转换为引擎选区（主选区在下标 0）。
func editorSelsToEngine(text string, edSels []editor.Selection) []engine.SelectionRange {
	if len(edSels) == 0 {
		return []engine.SelectionRange{engine.Collapsed(0)}
	}
	out := make([]engine.SelectionRange, 0, len(edSels))
	// NSGo base/editor 将主选区放在切片最后，因此优先写入下标 0。
	last := edSels[len(edSels)-1]
	out = append(out, engine.SelectionRange{
		Anchor: engine.PositionToByteOffset(text, last.Anchor.Line, last.Anchor.Column),
		Active: engine.PositionToByteOffset(text, last.Head.Line, last.Head.Column),
	})
	for i := 0; i < len(edSels)-1; i++ {
		s := edSels[i]
		out = append(out, engine.SelectionRange{
			Anchor: engine.PositionToByteOffset(text, s.Anchor.Line, s.Anchor.Column),
			Active: engine.PositionToByteOffset(text, s.Head.Line, s.Head.Column),
		})
	}
	return engine.NormalizeSelections(out, len(text))
}

// engineSelsToEditor 将引擎选区转换为 NSGo 编辑器选区（并保持主光标位于切片末尾）。
func engineSelsToEditor(text string, sels []engine.SelectionRange) []editor.Selection {
	if len(sels) == 0 {
		return []editor.Selection{{}}
	}
	toSel := func(s engine.SelectionRange) editor.Selection {
		aLine, aCol := engine.ByteOffsetToPosition(text, s.Anchor)
		hLine, hCol := engine.ByteOffsetToPosition(text, s.Active)
		return editor.Selection{
			Anchor: editor.Position{Line: aLine, Column: aCol},
			Head:   editor.Position{Line: hLine, Column: hCol},
		}
	}
	out := make([]editor.Selection, 0, len(sels))
	for i := 1; i < len(sels); i++ {
		out = append(out, toSel(sels[i]))
	}
	out = append(out, toSel(sels[0]))
	return out
}

// executeCommand 从底层编辑器读取最新文本与光标，驱动引擎执行命令并将结果回写至编辑器。
func (a *appController) executeCommand(cmdID keymap.CommandID, extendSelection bool, opts engine.CommandOptions) {
	langSem := a.currentLanguage()
	st := a.docState.GetUntracked()
	st.Bindings = a.activeConfigUntracked()

	if a.editorRef != nil {
		liveText := a.editorRef.Value()
		liveSels := editorSelsToEngine(liveText, a.editorRef.Selections())
		if liveText != st.Text {
			st = st.SyncExternalText(liveText, liveSels, langSem)
		} else if !slices.Equal(liveSels, st.Selections) {
			st = st.SyncExternalSelections(liveSels, langSem)
		}
	}

	next, ok := st.ExecuteCommand(langSem, cmdID, extendSelection, opts)
	if !ok {
		return
	}

	// Copy/Cut 命令把引擎算出的整行/选区文本交给界面层写入系统剪贴板，
	// 不再依赖 AppKit 菜单的无选区判定，保证 Cmd+C / Cmd+X 在折叠光标下也真能生效。
	if next.ClipboardReady {
		a.cx.SetClipboard(next.PendingClipboard)
		// 写完后立刻清空标记，避免这份文本随状态快照留在后续命令里被重复写入。
		next.PendingClipboard = ""
		next.ClipboardReady = false
	}

	a.applyEngineTransition(st, next, cmdID == keymap.CmdGotoLine || cmdID == keymap.CmdShowOutline || cmdID == keymap.CmdPrevOutlineItem || cmdID == keymap.CmdNextOutlineItem)
}

// triggerCursorUndo 执行一次光标历史位置回退并同步到编辑器视图。
func (a *appController) triggerCursorUndo() {
	langSem := a.currentLanguage()
	st := a.docState.GetUntracked()
	next, ok := st.UndoCursor(langSem)
	if !ok {
		return
	}
	a.applyEngineTransition(st, next, true)
}

// applyEngineTransition 把引擎输出的新文本、新选区与新浮层状态精准同步到 NSGo UI。
func (a *appController) applyEngineTransition(prev, next engine.DocumentState, centerReveal bool) {
	a.suppressSync = true
	a.ignoreOnChange = true
	if a.editorRef != nil {
		if next.Text != prev.Text {
			if startB, endB, rep, changed := engine.MinimalDiffEdit(prev.Text, next.Text); changed {
				sLine, sCol := engine.ByteOffsetToPosition(prev.Text, startB)
				eLine, eCol := engine.ByteOffsetToPosition(prev.Text, endB)
				a.editorRef.Edit([]editor.Edit{{
					Range: editor.Range{
						Start: editor.Position{Line: sLine, Column: sCol},
						End:   editor.Position{Line: eLine, Column: eCol},
					},
					Text: rep,
				}})
			}
			a.docTexts[a.langID.GetUntracked()] = next.Text
		}
		if !slices.Equal(next.Selections, prev.Selections) || next.Text != prev.Text {
			a.editorRef.SetSelections(engineSelsToEditor(next.Text, next.Selections))
			if len(next.Selections) > 0 {
				hLine, hCol := engine.ByteOffsetToPosition(next.Text, next.Selections[0].Active)
				a.editorRef.RevealPosition(editor.Position{Line: hLine, Column: hCol}, centerReveal)
			}
		}
	}
	a.ignoreOnChange = false
	a.suppressSync = false
	a.docState.Set(next)

	switch next.ActiveOverlay {
	case engine.OverlayFind, engine.OverlayReplace:
		if len(next.Selections) > 0 && next.Selections[0].Anchor != next.Selections[0].Active {
			ord := engine.ToOrderedRange(next.Selections[0], len(next.Text))
			selText := next.Text[ord.Start:ord.End]
			if !strings.Contains(selText, "\n") && selText != "" {
				a.searchQuery.Set(selText)
			}
		}
		a.cx.AfterFunc(15*time.Millisecond, func() {
			a.findInputRef.Focus()
		})
	case engine.OverlayGotoLine:
		if len(next.Selections) > 0 {
			line, _ := engine.LineAndColumn(next.Selections[0].Active, next.Text)
			a.gotoInput.Set(strconv.Itoa(line + 1))
		}
		a.cx.AfterFunc(15*time.Millisecond, func() {
			a.gotoInputRef.Focus()
		})
	case engine.OverlayNone:
		if prev.ActiveOverlay != engine.OverlayNone {
			a.focusEditorSoon()
		}
	}
}

// closeActiveOverlay 关闭当前激活浮层并将焦点还给编辑器。
func (a *appController) closeActiveOverlay() {
	st := a.docState.GetUntracked()
	if st.ActiveOverlay == engine.OverlayNone {
		return
	}
	next := st.CloseOverlay(a.currentLanguage())
	a.docState.Set(next)
	a.focusEditorSoon()
}

// Root 构建整个 IDEA 风格代码编辑器桌面应用的根组件树。
func Root(cx *core.Scope) core.Node {
	cx.SetTitle("IDEA Style Editor · NSGo")
	reg := lang.NewRegistry()
	initialLang := reg.Get("typescript")
	initialText := initialLang.Sample()

	keymapPath := keymap.ResolveRepoConfigPath(keymap.DefaultKeymapFileName)
	loadedCfg, err := keymap.LoadKeymapConfigFile(keymapPath)
	if err != nil {
		loadedCfg = keymap.DefaultKeymapConfig()
	}
	initialState := engine.NewInitialDocumentState(initialText, nil, initialLang)
	initialState.Bindings = loadedCfg

	app := &appController{
		cx:              cx,
		registry:        reg,
		langID:          core.NewSignal(cx, initialLang.ID()),
		docTexts:        map[string]string{initialLang.ID(): initialText},
		docState:        core.NewSignalFunc(cx, initialState, nil),
		keymapPath:      keymapPath,
		keymapCfg:       core.NewSignalFunc(cx, loadedCfg, nil),
		recordingCmd:    core.NewSignal(cx, keymap.CommandID("")),
		showKeymapPanel: core.NewSignal(cx, true),
		darkTheme:       core.NewSignal(cx, true),
		searchQuery:     core.NewSignal(cx, ""),
		replaceText:     core.NewSignal(cx, ""),
		caseSensitive:   core.NewSignal(cx, false),
		wholeWord:       core.NewSignal(cx, false),
		regexMode:       core.NewSignal(cx, false),
		searchResult:    core.NewSignal(cx, editor.SearchResult{Current: -1}),
		gotoInput:       core.NewSignal(cx, ""),
		editorRef:       &editor.Ref{},
		editorHostRef:   &core.Ref{},
		findInputRef:    &core.Ref{},
		gotoInputRef:    &core.Ref{},
		recorderRef:     &core.Ref{},
	}

	// 启动后自动将键盘焦点置于主编辑区，做到开箱即按快捷键。
	cx.AfterFunc(80*time.Millisecond, func() {
		app.editorRef.Focus()
	})

	colors := ui.ColorsOf(cx)
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Width:      core.Pct(100),
				Height:     core.Pct(100),
				Direction:  core.Column,
				Background: colors.Background(),
				Color:      colors.Text(),
			}
		},
		Children: []core.Node{
			app.dynamicKeyBindingsNode(),
			app.toolbarView(),
			core.View{
				Style: core.Style{
					FlexGrow:   1,
					FlexShrink: core.Shrink(1),
					MinHeight:  core.Pt(0),
					Direction:  core.Row,
					Gap:        10,
					Padding:    core.Edges{Left: 12, Right: 12, Top: 10, Bottom: 10},
				},
				Children: []core.Node{
					app.editorStageView(),
					core.Show{
						When: app.showKeymapPanel.Get,
						Then: func(cx *core.Scope) core.Node {
							return app.keymapInspectorPanel(cx)
						},
					},
				},
			},
			app.statusBarView(),
			app.outlineModalView(),
		},
	}
}

// dynamicKeyBindingsNode 根据最新自定义快捷键、跳转选中修饰键与当前语言能力动态注册物理按键拦截。
func (a *appController) dynamicKeyBindingsNode() core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if a.recordingCmd.Get() != "" {
			return core.Group{}
		}
		cfg := a.activeConfig()
		langSem := a.registry.Get(a.langID.Get())
		caps := langSem.Capabilities()
		overlay := a.docState.Get().ActiveOverlay

		boundStrokes := make(map[string]bool)
		bindEditorKey := func(stroke string, cmdID keymap.CommandID, extend bool) {
			if stroke == "" {
				return
			}
			boundStrokes[stroke] = true
			id := cmdID
			ext := extend
			cx.OnKeyWith(stroke, core.KeyOptions{
				When:        core.KeyAlways,
				FocusWithin: a.editorHostRef,
				Repeat:      true,
			}, func() {
				a.executeCommand(id, ext, engine.CommandOptions{})
			})
		}

		// 第一阶段：注册精确匹配快捷键（覆盖 base/editor 默认非 IDEA 行为）。
		for _, spec := range keymap.CommandSpecs {
			if !keymap.IsCommandEnabled(spec.ID, caps) {
				continue
			}
			b, ok := cfg.Bindings[spec.ID]
			if !ok {
				continue
			}
			stroke := keymap.ToNSGoStroke(b)
			if stroke == "" {
				continue
			}
			bindEditorKey(stroke, spec.ID, false)

			if !spec.RequiresEditorFocus {
				id := spec.ID
				cx.OnKeyWith(stroke, core.KeyOptions{
					When:       core.KeyAlways,
					OverModals: id == keymap.CmdShowOutline,
				}, func() {
					a.executeCommand(id, false, engine.CommandOptions{})
				})
			}
		}

		// 第二阶段：为支持跳转选中的命令注册叠加 SelectionModifier 的扩选键位（精确匹配优先）。
		if cfg.SelectionModifier != "" {
			for _, spec := range keymap.CommandSpecs {
				if !spec.SupportsShiftSelection || !keymap.IsCommandEnabled(spec.ID, caps) {
					continue
				}
				b, ok := cfg.Bindings[spec.ID]
				if !ok {
					continue
				}
				extBinding, ok := keymap.WithModifier(b, cfg.SelectionModifier)
				if !ok {
					continue
				}
				extStroke := keymap.ToNSGoStroke(extBinding)
				if extStroke == "" || boundStrokes[extStroke] {
					continue
				}
				bindEditorKey(extStroke, spec.ID, true)
			}
		}

		// 绑定光标撤销 Cmd+U（与 base/editor UndoSelection 对齐并同步引擎光标栈）。
		if !boundStrokes["meta+u"] {
			cx.OnKeyWith("meta+u", core.KeyOptions{
				When:        core.KeyAlways,
				FocusWithin: a.editorHostRef,
			}, a.triggerCursorUndo)
		}

		// 屏蔽 base/editor 与 IDEA 风格冲突且当前未被占用的内置快捷键，防止用户改键后误触发 VSCode 行为。
		conflictingBaseKeys := []string{
			"meta+d", "meta+e", "meta+[", "meta+]", "meta+l", "shift+meta+l",
			"shift+meta+k", "meta+g", "shift+meta+g", "ctrl+j",
		}
		for _, s := range conflictingBaseKeys {
			if !boundStrokes[s] {
				cx.OnKeyWith(s, core.KeyOptions{
					When:        core.KeyAlways,
					FocusWithin: a.editorHostRef,
				}, func() {})
			}
		}

		// 当查找/替换/跳行/大纲浮层打开时，Esc 优先关闭浮层。
		if overlay != engine.OverlayNone {
			cx.OnKeyWith("escape", core.KeyOptions{
				When:       core.KeyAlways,
				OverModals: true,
			}, a.closeActiveOverlay)
		}

		return core.Group{}
	})
}

// toolbarView 构建顶部极简功能工具栏：语言切换、核心浮层触发器、格式化与主题/面板切换。
func (a *appController) toolbarView() core.Node {
	colors := ui.ColorsOf(a.cx)
	var langOptions []ui.Option[string]
	for _, l := range a.registry.All() {
		langOptions = append(langOptions, ui.Option[string]{
			Value: l.ID(),
			Label: l.Label(),
		})
	}

	shortcutOf := func(id keymap.CommandID) string {
		b := a.activeConfig().Bindings[id]
		return keymap.FormatBinding(b)
	}
	featureDisabled := func(feat keymap.LanguageFeature) func() bool {
		return func() bool {
			caps := a.registry.Get(a.langID.Get()).Capabilities()
			return !caps[feat]
		}
	}

	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Direction:         core.Row,
				AlignItems:        core.AlignCenter,
				JustifyContent: core.JustifySpaceBetween,
				Padding:        core.Symmetric(8, 14),
				Gap:            10,
				Background:     colors.Surface(),
				Borders:        core.Edges{Bottom: 1},
				BorderColor:    colors.Border(),
			}
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10},
				Children: []core.Node{
					ui.Text("IDEA Editor", 14, ui.Semibold, colors.Text),
					ui.Select[string]{
						Options: langOptions,
						Value:   a.langID.Get,
						OnChange: func(v string) {
							a.switchLanguage(v)
						},
						Style:  core.Style{Width: core.Pt(140)},
						TestID: "lang-select",
					},
					ui.Badge{
						TextFunc: func() string {
							return a.registry.Get(a.langID.Get()).FileName()
						},
						Variant: ui.BadgeNeutral,
					},
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
				Children: []core.Node{
					ui.Button{
						TextFunc: func() string { return "查找 " + shortcutOf(keymap.CmdOpenFind) },
						Icon:     lucide.Search,
						Variant:  ui.ButtonSecondary,
						Size:     ui.SizeSmall,
						OnPress:  func() { a.executeCommand(keymap.CmdOpenFind, false, engine.CommandOptions{}) },
					},
					ui.Button{
						TextFunc: func() string { return "替换 " + shortcutOf(keymap.CmdOpenReplace) },
						Icon:     lucide.Replace,
						Variant:  ui.ButtonSecondary,
						Size:     ui.SizeSmall,
						OnPress:  func() { a.executeCommand(keymap.CmdOpenReplace, false, engine.CommandOptions{}) },
					},
					ui.Button{
						TextFunc: func() string { return "跳行 " + shortcutOf(keymap.CmdGotoLine) },
						Icon:     lucide.ArrowRight,
						Variant:  ui.ButtonSecondary,
						Size:     ui.SizeSmall,
						OnPress:  func() { a.executeCommand(keymap.CmdGotoLine, false, engine.CommandOptions{}) },
					},
					ui.Button{
						TextFunc: func() string { return "大纲 " + shortcutOf(keymap.CmdShowOutline) },
						Icon:     lucide.ListTree,
						Variant:  ui.ButtonSecondary,
						Size:     ui.SizeSmall,
						Disabled: featureDisabled(keymap.FeatureOutline),
						OnPress:  func() { a.executeCommand(keymap.CmdShowOutline, false, engine.CommandOptions{}) },
					},
					ui.Button{
						TextFunc: func() string { return "格式化 " + shortcutOf(keymap.CmdFormatCode) },
						Icon:     lucide.Sparkles,
						Variant:  ui.ButtonSecondary,
						Size:     ui.SizeSmall,
						Disabled: featureDisabled(keymap.FeatureFormat),
						OnPress:  func() { a.executeCommand(keymap.CmdFormatCode, false, engine.CommandOptions{}) },
					},
					ui.Button{
						Text:     "光标撤销 ⌘U",
						Icon:     lucide.Undo2,
						Variant:  ui.ButtonGhost,
						Size:     ui.SizeSmall,
						Disabled: func() bool { return len(a.docState.Get().CursorHistory) == 0 },
						OnPress:  a.triggerCursorUndo,
					},
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
				Children: []core.Node{
					ui.ToggleButton{
						Text:     "快捷键",
						Icon:     lucide.Keyboard,
						On:       a.showKeymapPanel.Get,
						OnChange: a.showKeymapPanel.Set,
					},
					ui.ToggleButton{
						Icon: func() *core.SVG {
							if a.darkTheme.Get() {
								return lucide.Moon()
							}
							return lucide.Sun()
						},
						Label: "切换明暗主题",
						On:    a.darkTheme.Get,
						OnChange: func(dark bool) {
							a.darkTheme.Set(dark)
							if dark {
								a.cx.SetAppearance(core.AppearanceDark)
							} else {
								a.cx.SetAppearance(core.AppearanceLight)
							}
						},
					},
				},
			},
		},
	}
}

// editorStageView 构建左侧主代码编辑区域（包含内联查找/跳行浮条与 ui/editor.Editor）。
func (a *appController) editorStageView() core.Node {
	colors := ui.ColorsOf(a.cx)
	return core.View{
		Ref: a.editorHostRef,
		StyleFunc: func() core.Style {
			return core.Style{
				FlexGrow:     1,
				FlexShrink:   core.Shrink(1),
				MinWidth:     core.Pt(0),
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
			a.inlineOverlayBarView(),
			uieditor.Editor{
				Ref:          a.editorRef,
				TestID:       "idea-code-editor",
				Label:        "代码编辑器",
				DefaultValue: a.docTexts[a.langID.GetUntracked()],
				LanguageFunc: a.langID.Get,
				FontSize:     13.5,
				LineHeight:   21,
				AutoFocus:    true,
				Search: func() editor.Search {
					ov := a.docState.Get().ActiveOverlay
					if ov != engine.OverlayFind && ov != engine.OverlayReplace {
						return editor.Search{}
					}
					return editor.Search{
						Query:         a.searchQuery.Get(),
						CaseSensitive: a.caseSensitive.Get(),
						WholeWord:     a.wholeWord.Get(),
						Regex:         a.regexMode.Get(),
					}
				},
				OnSearchChange: a.searchResult.Set,
				OnChange: func(text string) {
					if a.ignoreOnChange {
						return
					}
					a.docTexts[a.langID.GetUntracked()] = text
					st := a.docState.GetUntracked()
					sels := editorSelsToEngine(text, a.editorRef.Selections())
					a.docState.Set(st.SyncExternalText(text, sels, a.currentLanguage()))
				},
				OnSelectionChange: func(edSels []editor.Selection) {
					if a.suppressSync {
						return
					}
					st := a.docState.GetUntracked()
					liveText := a.editorRef.Value()
					if liveText != st.Text {
						st = st.SyncExternalText(liveText, editorSelsToEngine(liveText, edSels), a.currentLanguage())
					} else {
						st = st.SyncExternalSelections(editorSelsToEngine(liveText, edSels), a.currentLanguage())
					}
					a.docState.Set(st)
				},
				OnFocus: func() {
					st := a.docState.GetUntracked()
					if !st.EditorFocused {
						st.EditorFocused = true
						a.docState.Set(st)
					}
				},
				OnBlur: func() {
					st := a.docState.GetUntracked()
					if st.EditorFocused {
						st.EditorFocused = false
						a.docState.Set(st)
					}
				},
				StyleFunc: func() core.Style {
					return core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}
				},
			},
		},
	}
}

// statusBarView 构建底部实时状态栏：展示行列、多光标数、四大可逆栈深度、最近命令与语言能力状态。
func (a *appController) statusBarView() core.Node {
	colors := ui.ColorsOf(a.cx)
	capBadge := func(label string, feat keymap.LanguageFeature) core.Node {
		return ui.Badge{
			Text: label,
			VariantFunc: func() ui.BadgeVariant {
				caps := a.registry.Get(a.langID.Get()).Capabilities()
				if caps[feat] {
					return ui.BadgeSuccess
				}
				return ui.BadgeNeutral
			},
		}
	}

	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Direction:      core.Row,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifySpaceBetween,
				Padding:        core.Symmetric(6, 14),
				Gap:            10,
				Background:     colors.Surface(),
				Borders:        core.Edges{Top: 1},
				BorderColor:    colors.Border(),
			}
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12},
				Children: []core.Node{
					ui.Textf(func() string {
						st := a.docState.Get()
						if len(st.Selections) == 0 {
							return "Ln 1, Col 1"
						}
						line, col := engine.LineAndRuneColumn(st.Selections[0].Active, st.Text)
						return fmt.Sprintf("Ln %d, Col %d", line+1, col+1)
					}, 12, ui.Medium, colors.Text),
					ui.Textf(func() string {
						st := a.docState.Get()
						return fmt.Sprintf("光标 %d", len(st.Selections))
					}, 12, ui.Regular, colors.Muted),
					ui.Textf(func() string {
						st := a.docState.Get()
						return fmt.Sprintf("选区栈 %d · 括号栈 %d · 匹配栈 %d · 光标历史 %d",
							len(st.SelectionHistory), len(st.BracketHistory), len(st.OccurrenceHistory), len(st.CursorHistory))
					}, 12, ui.Regular, colors.Muted),
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{
					ui.Textf(func() string {
						st := a.docState.Get()
						if st.LastTriggeredCommand == "" {
							if st.LastNote != "" {
								return st.LastNote
							}
							return "就绪"
						}
						title := keymap.CommandSpecMap[st.LastTriggeredCommand].Title
						if st.LastExtendSelection {
							title += " + 选区"
						}
						if st.LastNote != "" {
							title += " (" + st.LastNote + ")"
						}
						return title
					}, 12, ui.Medium, colors.Accent),
					capBadge("Comment", keymap.FeatureComment),
					capBadge("Outline", keymap.FeatureOutline),
					capBadge("AST", keymap.FeatureAST),
					capBadge("Format", keymap.FeatureFormat),
				},
			},
		},
	}
}
