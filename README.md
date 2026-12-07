## 简介

本 Demo 使用 Go 与跨平台原生 GUI 引擎 NSGo（`github.com/nsgo-dev/nsgo`）从零构建了一款对齐 JetBrains IDEA 操作习惯的桌面代码编辑器。应用内置 35 条核心快捷键协议、无选区按行复制/剪切、可逆多光标列扩展、AST 作用域扩缩选区、忽略字符串与注释的括号栈导航、多语言结构大纲以及单个快捷键物理录制与冲突检测面板。

## 快速开始

### 环境要求

1. macOS（AppKit / CoreText 原生桌面后端）
2. Go 1.27.4 及以上版本（`go.mod` 会通过 Go Toolchain 自动拉取匹配版本）

### 运行

```bash
# 拉取依赖并运行全量单元测试与 NSGo 无头界面测试
go test -v ./...

# 直接编译并启动 macOS 原生桌面程序
go run .
```

如本机已安装 `nsgo` CLI（`brew install nsgo-dev/tap/nsgo`），也可以通过 `go tool nsgo dev` 或 `go tool nsgo build -target macos` 启动热重载或打成 `.app` 安装包。

## 注意事项

1. 为遵守 NSGo 桌面构建禁用 CGO 的规范，本 Demo 全部采用纯 Go 生态解析库实现多语言支持：Go 使用标准库 `go/parser` + `go/ast` + `go/format`，TypeScript 使用 `github.com/alecthomas/chroma/v2` 词法分析与大括号结构扫描，JSON 使用标准库 `encoding/json`，Markdown 使用 `github.com/yuin/goldmark` AST。
2. `ui/editor` 自身绑定了一套偏 VSCode 习惯的快捷键（如 `Cmd+D` 选中下一个匹配、`Cmd+E` 用选区查找、`Cmd+[` / `Cmd+]` 缩进）。本 Demo 在外层容器上通过 `core.KeyOptions{FocusWithin: &editorHostRef, When: core.KeyAlways}` 注册全部 IDEA 快捷键，使其始终排在 `t.keymap()` 末尾优先命中；同时对未重新占用的冲突原生快捷键做了显式屏蔽。
3. 本程序内置单文件内存工作区与示例文档，快捷键自定义配置直接持久化在当前仓库根目录下的 `keymap.json` 中；运行时通过 `runtime.Caller(0)` 向上查找 `go.mod`（并依次回落可执行文件目录与 `os.Getwd()`），因此即使打包成 macOS `.app` 从 `/` 目录启动也能精准读写仓库内的 `keymap.json`，不会写入系统应用支持目录或 `~/.config`。
4. `⌘C` / `⌘X` 的语义完全由引擎决定：本地事件监控先按绑定匹配并吞掉事件，AppKit 菜单的复制/剪切项收不到这两个键，所以无选区时也不会落到原生菜单「无选区就清空剪贴板」的逻辑上。

## 教程

### 1. 关键概念与架构分层

1. **快捷键协议层（`internal/keymap`）**：作为 35 条 IDEA 快捷键的单一事实来源，定义物理键码、修饰键排序、精确匹配优先规则、“跳转时同时选中”修饰键剥离规则、语言能力裁剪开关以及冲突检测。
2. **文档与可逆栈状态机（`internal/engine`）**：完全与界面框架解耦的纯 Go 编辑核心，负责行首 Smart Home、删行/复制行/折行光标不变/合并行/移动行/行注释、无选区按行复制与剪切的剪贴板文本产出、带目标列记忆锚点的可逆列光标、匹配项扩展栈、AST 扩缩选区栈、括号栈、大纲状态同步与最小差异 `MinimalDiffEdit` 计算。
3. **纯 Go 语言端口（`internal/lang`）**：为不同语言暴露 `CommentPrefix`、`OutlineItems`、`AstScopes`、`NonCodeRanges` 与 `FormatDocument` 能力。当切换到纯文本或 JSON/Markdown 时，不支持的能力（如纯文本的注释、大纲、格式化）会自动禁用对应命令的按键拦截。
4. **NSGo 原生桌面层（`internal/uiapp`）**：基于 `ui/editor.Editor` 负责高性能行虚拟化渲染、词法着色、IME 输入法组合与滚动；所有 IDEA 命令经由 `FocusWithin` 热键拦截后交由 `engine` 演算，再通过 `editor.Ref.Edit` 与 `SetSelections` 回写原生编辑器，从而保留 `Cmd+Z` 单步撤销能力；复制/剪切命令额外把引擎算出的文本交给 `Scope.SetClipboard` 写入系统剪贴板。

### 2. 核心行为原理

1. **精确匹配优先与跳转扩选分离**：匹配物理按键时先遍历全量已启用命令的精确修饰键组合，例如 `⇧⌘[` 会直接命中「内收左括号」而非拆解为 `⌘[ + Shift`；只有精确匹配未命中时，才剥离用户配置的扩选修饰键（默认 `Shift`）去匹配支持扩选的导航命令（如 `⇧⌘]` 扩选至匹配括号）。
2. **开括号后扩选不截断语法块**：执行 `Cmd+E`（`ExpandSelection`）时，引擎将括号对内外区间与 AST 节点合并为结构边界集合，凡是与任意结构边界发生跨行部分重叠的行级或段落级候选均会被剔除。因此光标紧贴 `export class OrderRenderer {|` 之后按下 `Cmd+E` 时，会跳过半截行直接选中 `{}` 内部内容，再依次扩大到 `{ ... }` 块与完整类声明。
3. **四大可逆栈与相互隔离**：列光标（`Ctrl+Shift+Down/Up`）、AST 扩缩（`Cmd+E / Shift+Cmd+E`）、外层括号跳转（`Cmd+[ / Shift+Cmd+[`）与匹配项多光标（`Ctrl+G / Ctrl+Shift+G`）各自维护独立历史栈；跨类别跳转或文本编辑会自动清理不再有效的旧栈。
4. **独占式物理快捷键录制**：右侧快捷键面板点击任意键位徽章后，会挂载一个可聚焦且绑定 `View.OnKeyDown` 的录制视图。在 NSGo 事件管线中，`OnKeyDown` 优先于全局 `Keymap` 执行并可直接消费事件，从而允许安全录制 `Cmd+F`、`Escape` 等常用热键而不触发页面原有操作。
5. **无选区按行复制与剪切**：所有光标都是折叠态时，`Cmd+C` 把光标所在行按文档行号升序去重后整行取出，每行补一个末尾换行写入系统剪贴板；`Cmd+X` 先按同样规则写剪贴板，再按删行语义删掉整行（单行文档清空该行、光标尽量保持原列），随后 `Cmd+Z` 能把文本与多光标一起恢复。存在非空选区时退回选区级行为：复制按顺序拼接各选区文本，剪切只移除选区区间，混在多光标里的折叠光标不会额外多删一个字符。
