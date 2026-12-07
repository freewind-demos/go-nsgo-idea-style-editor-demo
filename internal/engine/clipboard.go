package engine

import "strings"

// hasAnySelection 判断选区集合中是否存在非空（未折叠）选区。
func hasAnySelection(selections []SelectionRange) bool {
	for _, sel := range selections {
		if sel.Anchor != sel.Active {
			return true
		}
	}
	return false
}

// ExtractClipboardText 按 IDEA 习惯算出应写入系统剪贴板的文本。
// 存在非空选区时按选区顺序提取其内容并以 '\n' 拼接，折叠光标不参与；
// 全部为折叠光标时复制光标所在整行，行号升序去重、每行都带末尾 '\n'，完全空文档复制空串。
func ExtractClipboardText(text string, selections []SelectionRange) string {
	norm := NormalizeSelections(selections, len(text))

	// 有非空选区时按顺序拼接各选区内容，这是选区级复制的原有行为。
	parts := make([]string, 0, len(norm))
	for _, sel := range norm {
		if sel.Anchor == sel.Active {
			continue
		}
		r := ToOrderedRange(sel, len(text))
		parts = append(parts, text[r.Start:r.End])
	}
	if len(parts) > 0 {
		return strings.Join(parts, "\n")
	}

	// 完全空文档没有任何字符可复制，IDEA 会留下空剪贴板，而不是一个换行符。
	if len(text) == 0 {
		return ""
	}

	// 折叠光标落在整行上：去重后按行号升序逐行写出内容与行尾换行符。
	bounds := ComputeLineBounds(text)
	var sb strings.Builder
	for _, line := range uniqueSelectedLines(text, norm) {
		sb.WriteString(text[bounds[line].Start:bounds[line].End])
		sb.WriteByte('\n')
	}
	return sb.String()
}

// CutSelections 按 IDEA 习惯剪切选区，同时返回剪贴板文本与删除后的文档状态。
// 全部为折叠光标时沿用 DeleteLines 删掉整行（单行文档清空该行、光标尽量保持原列）；
// 存在非空选区时只移除这些非空区间，并把每个光标折叠到移除后的位置，折叠光标不会再多删一个字符。
func CutSelections(text string, selections []SelectionRange) (string, TextEditResult) {
	norm := NormalizeSelections(selections, len(text))
	clipboard := ExtractClipboardText(text, norm)

	if !hasAnySelection(norm) {
		return clipboard, DeleteLines(text, norm)
	}

	// 逐段搬运未删除的文本，每搬完一段就把对应光标折叠到当前写入末尾。
	var sb strings.Builder
	written := 0
	nextSels := make([]SelectionRange, 0, len(norm))
	for _, sel := range norm {
		r := ToOrderedRange(sel, len(text))
		start := max(r.Start, written)
		sb.WriteString(text[written:start])
		nextSels = append(nextSels, Collapsed(sb.Len()))
		written = max(written, r.End)
	}
	sb.WriteString(text[written:])

	newText := sb.String()
	return clipboard, TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSels, len(newText)),
	}
}
