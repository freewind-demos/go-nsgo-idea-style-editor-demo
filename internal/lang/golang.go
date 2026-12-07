// Package lang 实现基于纯 Go 解析生态的多语言语义端口（Go AST、TypeScript/Chroma、JSON、Goldmark Markdown 与纯文本兜底）。
package lang

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"

	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/engine"
	"github.com/freewind-demos/go-nsgo-idea-style-editor-demo/internal/keymap"
)

// GoSemantics 基于 Go 标准库 go/parser、go/ast、go/scanner 与 go/format 提供真实 AST、大纲与格式化能力。
type GoSemantics struct{}

// ID 返回语言标识。
func (GoSemantics) ID() string { return "go" }

// Label 返回界面语言名称。
func (GoSemantics) Label() string { return "Go" }

// FileName 返回示例文件名。
func (GoSemantics) FileName() string { return "task_runner.go" }

// Sample 返回内置的 Go 演示代码，涵盖 struct、interface、方法、函数与注释字符串。
func (GoSemantics) Sample() string {
	return `package runner

import (
	"fmt"
	"strings"
)

// Priority 定义任务优先级。
type Priority string

const (
	PriorityHigh Priority = "high"
	PriorityLow  Priority = "low"
)

// TaskItem 描述单条待办任务结构。
type TaskItem struct {
	ID       string
	Title    string
	Priority Priority
	Done     bool
}

// Formatter 约束任务输出格式化器接口。
type Formatter interface {
	Format(items []TaskItem) string
}

// SummaryFormatter 实现带优先级分组的摘要渲染。
type SummaryFormatter struct {
	Prefix string
}

// Format 渲染全部未完成任务并按优先级标记前缀。
func (f SummaryFormatter) Format(items []TaskItem) string {
	var lines []string
	for _, item := range items {
		if item.Done {
			continue
		}
		// 跳过字符串里的伪括号 "(ignore)" 验证括号跳转精确性
		tag := "[LOW]"
		if item.Priority == PriorityHigh {
			tag = "[HIGH]"
		}
		lines = append(lines, fmt.Sprintf("%s %s %s", f.Prefix, tag, strings.TrimSpace(item.Title)))
	}
	return strings.Join(lines, "\n")
}
`
}

// Capabilities 声明 Go 语言支持的全部四项能力。
func (GoSemantics) Capabilities() map[keymap.LanguageFeature]bool {
	return map[keymap.LanguageFeature]bool{
		keymap.FeatureComment: true,
		keymap.FeatureOutline: true,
		keymap.FeatureAST:     true,
		keymap.FeatureFormat:  true,
	}
}

// CommentPrefix 返回 Go 的行注释前缀。
func (GoSemantics) CommentPrefix() string { return "//" }

// OutlineItems 利用 go/parser 解析 Go 源码并提取 type/struct/interface/func/method/const/var 大纲。
func (GoSemantics) OutlineItems(text string) []engine.OutlineItem {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample.go", text, parser.ParseComments|parser.AllErrors)
	if file == nil {
		return nil
	}
	_ = err

	var items []engine.OutlineItem
	seq := 0
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch sp := spec.(type) {
				case *ast.TypeSpec:
					kind := engine.OutlineStruct
					if _, isIface := sp.Type.(*ast.InterfaceType); isIface {
						kind = engine.OutlineInterface
					}
					pos := fset.Position(sp.Pos())
					seq++
					items = append(items, engine.OutlineItem{
						ID:     fmt.Sprintf("go-%d", seq),
						Name:   sp.Name.Name,
						Kind:   kind,
						Depth:  0,
						Offset: pos.Offset,
						Line:   pos.Line,
					})
					if st, ok := sp.Type.(*ast.StructType); ok && st.Fields != nil {
						for _, field := range st.Fields.List {
							for _, name := range field.Names {
								fp := fset.Position(name.Pos())
								seq++
								items = append(items, engine.OutlineItem{
									ID:     fmt.Sprintf("go-%d", seq),
									Name:   name.Name,
									Kind:   engine.OutlineProperty,
									Depth:  1,
									Offset: fp.Offset,
									Line:   fp.Line,
								})
							}
						}
					}
					if ifc, ok := sp.Type.(*ast.InterfaceType); ok && ifc.Methods != nil {
						for _, m := range ifc.Methods.List {
							for _, name := range m.Names {
								mp := fset.Position(name.Pos())
								seq++
								items = append(items, engine.OutlineItem{
									ID:     fmt.Sprintf("go-%d", seq),
									Name:   name.Name,
									Kind:   engine.OutlineMethod,
									Depth:  1,
									Offset: mp.Offset,
									Line:   mp.Line,
								})
							}
						}
					}
				case *ast.ValueSpec:
					for _, name := range sp.Names {
						if name.Name == "_" {
							continue
						}
						vp := fset.Position(name.Pos())
						seq++
						items = append(items, engine.OutlineItem{
							ID:     fmt.Sprintf("go-%d", seq),
							Name:   name.Name,
							Kind:   engine.OutlineVariable,
							Depth:  0,
							Offset: vp.Offset,
							Line:   vp.Line,
						})
					}
				}
			}
		case *ast.FuncDecl:
			kind := engine.OutlineFunction
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				kind = engine.OutlineMethod
				recv := exprTypeName(d.Recv.List[0].Type)
				if recv != "" {
					name = recv + "." + name
				}
			}
			fp := fset.Position(d.Pos())
			seq++
			items = append(items, engine.OutlineItem{
				ID:     fmt.Sprintf("go-%d", seq),
				Name:   name,
				Kind:   kind,
				Depth:  0,
				Offset: fp.Offset,
				Line:   fp.Line,
			})
		}
	}
	return items
}

// exprTypeName 提取方法接收者类型的简短名称。
func exprTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return exprTypeName(t.X)
	default:
		return ""
	}
}

// AstScopes 通过 go/parser 遍历全部 AST 节点，返回包含选区的语法树节点区间列表。
func (GoSemantics) AstScopes(text string, sel engine.TextRange) []engine.TextRange {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample.go", text, parser.ParseComments|parser.AllErrors)
	if file == nil {
		return nil
	}
	_ = err

	tf := fset.File(file.Pos())
	if tf == nil {
		return nil
	}
	base := tf.Base()

	var scopes []engine.TextRange
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil || !n.Pos().IsValid() || !n.End().IsValid() {
			return true
		}
		start := int(n.Pos()) - base
		end := int(n.End()) - base
		if start < 0 || end > len(text) || start >= end {
			return true
		}
		if start <= sel.Start && end >= sel.End {
			scopes = append(scopes, engine.TextRange{Start: start, End: end})
			// 对字符串字面量额外追加去引号内容区间，提升 Cmd+E 扩选颗粒度。
			if lit, ok := n.(*ast.BasicLit); ok && (lit.Kind == token.STRING || lit.Kind == token.CHAR) && end-start >= 2 {
				scopes = append(scopes, engine.TextRange{Start: start + 1, End: end - 1})
			}
			// 对块语句追加去大括号内部语句块范围。
			if _, ok := n.(*ast.BlockStmt); ok && end-start >= 2 {
				scopes = append(scopes, engine.TextRange{Start: start + 1, End: end - 1})
			}
		}
		return true
	})
	return scopes
}

// NonCodeRanges 利用 go/scanner 精确扫描注释、字符串和字符字面量的字节范围。
func (GoSemantics) NonCodeRanges(text string) []engine.TextRange {
	fset := token.NewFileSet()
	tf := fset.AddFile("sample.go", fset.Base(), len(text))
	var s scanner.Scanner
	s.Init(tf, []byte(text), nil, scanner.ScanComments)

	var ranges []engine.TextRange
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.COMMENT || tok == token.STRING || tok == token.CHAR {
			start := tf.Offset(pos)
			end := min(len(text), start+len(lit))
			if end > start {
				ranges = append(ranges, engine.TextRange{Start: start, End: end})
			}
		}
	}
	return ranges
}

// FormatDocument 调用标准库 go/format.Source 格式化 Go 源码并保持主光标大致位置。
func (GoSemantics) FormatDocument(text string, sels []engine.SelectionRange) (string, []engine.SelectionRange, string) {
	formatted, err := format.Source([]byte(text))
	if err != nil {
		// 存在语法错误时退化为清理行尾空白，避免破坏用户未完成输入。
		cleanText, cleanSels := trimTrailingWhitespace(text, sels)
		return cleanText, cleanSels, "gofmt 跳过（语法未闭合，已清理行尾空白）"
	}
	nextText := string(formatted)
	return nextText, remapSelectionsByLineCol(text, nextText, sels), "go/format (gofmt)"
}
