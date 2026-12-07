package engine

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// ClampOffset 将字节偏移限制在 [0, limit] 范围内。
func ClampOffset(offset, limit int) int {
	if offset < 0 {
		return 0
	}
	if offset > limit {
		return limit
	}
	return offset
}

// snapToRuneStart 将任意字节偏移向左对齐到合法的 UTF-8 字符起始边界。
func snapToRuneStart(text string, offset int) int {
	off := ClampOffset(offset, len(text))
	for off > 0 && off < len(text) && !utf8.RuneStart(text[off]) {
		off--
	}
	return off
}

// Collapsed 构造位于指定偏移的折叠单光标选区。
func Collapsed(offset int) SelectionRange {
	return SelectionRange{Anchor: offset, Active: offset}
}

// ToOrderedRange 返回起点不大于终点的有序闭开区间。
func ToOrderedRange(sel SelectionRange, limit int) TextRange {
	a := ClampOffset(sel.Anchor, limit)
	b := ClampOffset(sel.Active, limit)
	if a <= b {
		return TextRange{Start: a, End: b}
	}
	return TextRange{Start: b, End: a}
}

// NormalizeSelections 对多光标/多选区执行边界裁剪、按起始位置排序以及重叠/相邻折叠光标合并。
func NormalizeSelections(selections []SelectionRange, limit int) []SelectionRange {
	if len(selections) == 0 {
		return []SelectionRange{Collapsed(0)}
	}
	clamped := make([]SelectionRange, len(selections))
	for i, s := range selections {
		clamped[i] = SelectionRange{
			Anchor: ClampOffset(s.Anchor, limit),
			Active: ClampOffset(s.Active, limit),
		}
	}
	slices.SortStableFunc(clamped, func(a, b SelectionRange) int {
		ra := ToOrderedRange(a, limit)
		rb := ToOrderedRange(b, limit)
		if ra.Start != rb.Start {
			return ra.Start - rb.Start
		}
		return ra.End - rb.End
	})

	merged := make([]SelectionRange, 0, len(clamped))
	for _, cur := range clamped {
		if len(merged) == 0 {
			merged = append(merged, cur)
			continue
		}
		last := merged[len(merged)-1]
		prevR := ToOrderedRange(last, limit)
		curR := ToOrderedRange(cur, limit)
		prevEmpty := prevR.Start == prevR.End
		curEmpty := curR.Start == curR.End

		var overlaps bool
		switch {
		case prevEmpty && curEmpty:
			overlaps = prevR.Start == curR.Start
		case prevEmpty || curEmpty:
			overlaps = curR.Start >= prevR.Start && curR.End <= prevR.End
		default:
			overlaps = curR.Start <= prevR.End
		}

		if !overlaps {
			merged = append(merged, cur)
			continue
		}

		start := min(prevR.Start, curR.Start)
		end := max(prevR.End, curR.End)
		backward := last.Active < last.Anchor || cur.Active < cur.Anchor
		if backward {
			merged[len(merged)-1] = SelectionRange{Anchor: end, Active: start}
		} else {
			merged[len(merged)-1] = SelectionRange{Anchor: start, Active: end}
		}
	}
	return merged
}

// ComputeLineBounds 计算文档每一行（不含 '\n'）的字节起止区间。
func ComputeLineBounds(text string) []TextRange {
	var bounds []TextRange
	lineStart := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			bounds = append(bounds, TextRange{Start: lineStart, End: i})
			lineStart = i + 1
		}
	}
	bounds = append(bounds, TextRange{Start: lineStart, End: len(text)})
	return bounds
}

// LineAndColumn 计算字节偏移对应的 0-based 行号与字节列号。
func LineAndColumn(offset int, text string) (line int, colBytes int) {
	safe := snapToRuneStart(text, offset)
	bounds := ComputeLineBounds(text)
	for i, b := range bounds {
		if safe >= b.Start && safe <= b.End {
			return i, safe - b.Start
		}
	}
	last := len(bounds) - 1
	return last, bounds[last].End - bounds[last].Start
}

// LineAndRuneColumn 计算字节偏移对应的 0-based 行号与字符列号（用于多行记忆列光标）。
func LineAndRuneColumn(offset int, text string) (line int, colRunes int) {
	safe := snapToRuneStart(text, offset)
	bounds := ComputeLineBounds(text)
	for i, b := range bounds {
		if safe >= b.Start && safe <= b.End {
			return i, utf8.RuneCountInString(text[b.Start:safe])
		}
	}
	last := len(bounds) - 1
	return last, utf8.RuneCountInString(text[bounds[last].Start:bounds[last].End])
}

// OffsetAt 根据 0-based 行号与字节列号计算合法字节偏移。
func OffsetAt(line, colBytes int, text string) int {
	bounds := ComputeLineBounds(text)
	safeLine := max(0, min(line, len(bounds)-1))
	b := bounds[safeLine]
	if colBytes < 0 {
		colBytes = 0
	}
	return snapToRuneStart(text, ClampOffset(b.Start+colBytes, b.End))
}

// OffsetAtRuneColumn 根据 0-based 行号与 Unicode 字符列号计算对应字节偏移。
func OffsetAtRuneColumn(line, colRunes int, text string) int {
	bounds := ComputeLineBounds(text)
	safeLine := max(0, min(line, len(bounds)-1))
	b := bounds[safeLine]
	pos := b.Start
	count := 0
	for pos < b.End && count < colRunes {
		_, size := utf8.DecodeRuneInString(text[pos:b.End])
		pos += size
		count++
	}
	return pos
}

// PositionToByteOffset 将 (0-based 行号, UTF-16 列号) 转换为 UTF-8 字节偏移，用于与 NSGo 编辑器对接。
func PositionToByteOffset(text string, line, utf16Col int) int {
	bounds := ComputeLineBounds(text)
	if len(bounds) == 0 {
		return 0
	}
	safeLine := max(0, min(line, len(bounds)-1))
	b := bounds[safeLine]
	pos := b.Start
	units := 0
	for pos < b.End && units < utf16Col {
		r, size := utf8.DecodeRuneInString(text[pos:b.End])
		u := utf16.RuneLen(r)
		if u < 0 {
			u = 1
		}
		if units+u > utf16Col {
			break
		}
		units += u
		pos += size
	}
	return pos
}

// ByteOffsetToPosition 将 UTF-8 字节偏移转换为 (0-based 行号, UTF-16 列号)。
func ByteOffsetToPosition(text string, offset int) (line int, utf16Col int) {
	safe := snapToRuneStart(text, offset)
	bounds := ComputeLineBounds(text)
	for i, b := range bounds {
		if safe >= b.Start && safe <= b.End {
			for pos := b.Start; pos < safe; {
				r, size := utf8.DecodeRuneInString(text[pos:safe])
				u := utf16.RuneLen(r)
				if u < 0 {
					u = 1
				}
				utf16Col += u
				pos += size
			}
			return i, utf16Col
		}
	}
	return 0, 0
}

// leadingIndentLen 返回指定行前导空白（空格或制表符）的字节长度。
func leadingIndentLen(text string, b TextRange) int {
	pos := b.Start
	for pos < b.End && (text[pos] == ' ' || text[pos] == '\t') {
		pos++
	}
	return pos - b.Start
}

// uniqueSelectedLines 返回当前选区集合覆盖到的全部去重行号（升序排列）。
func uniqueSelectedLines(text string, selections []SelectionRange) []int {
	bounds := ComputeLineBounds(text)
	seen := make(map[int]bool)
	for _, sel := range NormalizeSelections(selections, len(text)) {
		r := ToOrderedRange(sel, len(text))
		startLine, _ := LineAndColumn(r.Start, text)
		endLine, _ := LineAndColumn(r.End, text)
		if r.End > r.Start && endLine < len(bounds) && r.End == bounds[endLine].Start {
			endLine--
		}
		for l := startLine; l <= max(startLine, endLine); l++ {
			seen[l] = true
		}
	}
	lines := make([]int, 0, len(seen))
	for l := range seen {
		lines = append(lines, l)
	}
	slices.Sort(lines)
	return lines
}

// isWordRune 判断字符是否属于标识符或 CJK 词字符。
func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$'
}

// runeCategory 将字符分类为 space / word / punct，用于词边界跳转。
func runeCategory(r rune) int {
	if unicode.IsSpace(r) {
		return 0
	}
	if isWordRune(r) {
		return 1
	}
	return 2
}

// WordRangeAt 返回指定字节偏移所在的完整单词区间，未命中词字符时返回 false。
func WordRangeAt(offset int, text string) (TextRange, bool) {
	if len(text) == 0 {
		return TextRange{}, false
	}
	safe := snapToRuneStart(text, offset)
	anchor := safe
	if anchor >= len(text) {
		_, size := utf8.DecodeLastRuneInString(text)
		anchor = len(text) - size
	}
	r, _ := utf8.DecodeRuneInString(text[anchor:])
	if !isWordRune(r) && anchor > 0 {
		prevR, prevSize := utf8.DecodeLastRuneInString(text[:anchor])
		if isWordRune(prevR) {
			anchor -= prevSize
			r = prevR
		}
	}
	if !isWordRune(r) {
		return TextRange{}, false
	}
	start := anchor
	for start > 0 {
		prevR, prevSize := utf8.DecodeLastRuneInString(text[:start])
		if !isWordRune(prevR) {
			break
		}
		start -= prevSize
	}
	_, curSize := utf8.DecodeRuneInString(text[anchor:])
	end := anchor + curSize
	for end < len(text) {
		nextR, nextSize := utf8.DecodeRuneInString(text[end:])
		if !isWordRune(nextR) {
			break
		}
		end += nextSize
	}
	return TextRange{Start: start, End: end}, true
}

// SearchRanges 查找文档中全部精确匹配子串的字节区间。
func SearchRanges(query, text string) []TextRange {
	if query == "" {
		return nil
	}
	var results []TextRange
	pos := 0
	for pos <= len(text)-len(query) {
		idx := strings.Index(text[pos:], query)
		if idx < 0 {
			break
		}
		abs := pos + idx
		results = append(results, TextRange{Start: abs, End: abs + len(query)})
		pos = abs + max(1, len(query))
	}
	return results
}

// MoveToLineStart 执行 IDEA Smart Home：在首个非空白字符与第 0 列之间切换。
func MoveToLineStart(text string, selections []SelectionRange, extendSelection bool) []SelectionRange {
	bounds := ComputeLineBounds(text)
	norm := NormalizeSelections(selections, len(text))
	out := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		line, _ := LineAndColumn(sel.Active, text)
		b := bounds[line]
		smartOffset := b.Start + leadingIndentLen(text, b)
		target := smartOffset
		if sel.Active == smartOffset {
			target = b.Start
		}
		if extendSelection {
			out[i] = SelectionRange{Anchor: sel.Anchor, Active: target}
		} else {
			out[i] = Collapsed(target)
		}
	}
	return out
}

// MoveToLineEnd 将各光标移动到当前行行尾。
func MoveToLineEnd(text string, selections []SelectionRange, extendSelection bool) []SelectionRange {
	bounds := ComputeLineBounds(text)
	norm := NormalizeSelections(selections, len(text))
	out := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		line, _ := LineAndColumn(sel.Active, text)
		target := bounds[line].End
		if extendSelection {
			out[i] = SelectionRange{Anchor: sel.Anchor, Active: target}
		} else {
			out[i] = Collapsed(target)
		}
	}
	return out
}

// MoveToFileStart 跳转到文件起始偏移 0。
func MoveToFileStart(text string, selections []SelectionRange, extendSelection bool) []SelectionRange {
	if !extendSelection {
		return []SelectionRange{Collapsed(0)}
	}
	norm := NormalizeSelections(selections, len(text))
	return []SelectionRange{{Anchor: norm[0].Anchor, Active: 0}}
}

// MoveToFileEnd 跳转到文件末尾。
func MoveToFileEnd(text string, selections []SelectionRange, extendSelection bool) []SelectionRange {
	if !extendSelection {
		return []SelectionRange{Collapsed(len(text))}
	}
	norm := NormalizeSelections(selections, len(text))
	return []SelectionRange{{Anchor: norm[len(norm)-1].Anchor, Active: len(text)}}
}

// stepWordLeft 从 offset 向左跨越空白与同类别词字符。
func stepWordLeft(text string, offset int) int {
	pos := snapToRuneStart(text, offset)
	for pos > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:pos])
		if !unicode.IsSpace(r) {
			break
		}
		pos -= size
	}
	if pos > 0 {
		r, _ := utf8.DecodeLastRuneInString(text[:pos])
		cat := runeCategory(r)
		for pos > 0 {
			pr, size := utf8.DecodeLastRuneInString(text[:pos])
			if runeCategory(pr) != cat {
				break
			}
			pos -= size
		}
	}
	return pos
}

// stepWordRight 从 offset 向右跨越空白与同类别词字符。
func stepWordRight(text string, offset int) int {
	pos := snapToRuneStart(text, offset)
	for pos < len(text) {
		r, size := utf8.DecodeRuneInString(text[pos:])
		if !unicode.IsSpace(r) {
			break
		}
		pos += size
	}
	if pos < len(text) {
		r, _ := utf8.DecodeRuneInString(text[pos:])
		cat := runeCategory(r)
		for pos < len(text) {
			nr, size := utf8.DecodeRuneInString(text[pos:])
			if runeCategory(nr) != cat {
				break
			}
			pos += size
		}
	}
	return pos
}

// MoveWordLeft 向左跳转一个词边界。
func MoveWordLeft(text string, selections []SelectionRange, extendSelection bool) []SelectionRange {
	norm := NormalizeSelections(selections, len(text))
	out := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		next := stepWordLeft(text, sel.Active)
		if extendSelection {
			out[i] = SelectionRange{Anchor: sel.Anchor, Active: next}
		} else {
			out[i] = Collapsed(next)
		}
	}
	return out
}

// MoveWordRight 向右跳转一个词边界。
func MoveWordRight(text string, selections []SelectionRange, extendSelection bool) []SelectionRange {
	norm := NormalizeSelections(selections, len(text))
	out := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		next := stepWordRight(text, sel.Active)
		if extendSelection {
			out[i] = SelectionRange{Anchor: sel.Anchor, Active: next}
		} else {
			out[i] = Collapsed(next)
		}
	}
	return out
}

// GotoLine 跳转到指定 1-based 行号的首个非空白字符位置。
func GotoLine(text string, lineNumber1Based int) []SelectionRange {
	bounds := ComputeLineBounds(text)
	targetIdx := max(0, min(lineNumber1Based-1, len(bounds)-1))
	b := bounds[targetIdx]
	return []SelectionRange{Collapsed(b.Start + leadingIndentLen(text, b))}
}

// DeleteLines 删除当前所有选区覆盖的行，并尽量保持原光标列位置。
func DeleteLines(text string, selections []SelectionRange) TextEditResult {
	lines := strings.Split(text, "\n")
	norm := NormalizeSelections(selections, len(text))
	targetLines := uniqueSelectedLines(text, norm)
	_, primaryCol := LineAndRuneColumn(norm[0].Active, text)

	for i := len(targetLines) - 1; i >= 0; i-- {
		lineIdx := targetLines[i]
		if len(lines) == 1 {
			lines[0] = ""
		} else {
			lines = append(lines[:lineIdx], lines[lineIdx+1:]...)
		}
	}

	newText := strings.Join(lines, "\n")
	removedBefore := 0
	nextSels := make([]SelectionRange, 0, len(targetLines))
	for _, origLine := range targetLines {
		adjustedLine := min(origLine-removedBefore, len(lines)-1)
		removedBefore++
		nextSels = append(nextSels, Collapsed(OffsetAtRuneColumn(adjustedLine, primaryCol, newText)))
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSels, len(newText)),
	}
}

// DuplicateLines 复制当前覆盖的每一行到紧邻下方，并将光标下移到新复制行。
func DuplicateLines(text string, selections []SelectionRange) TextEditResult {
	lines := strings.Split(text, "\n")
	norm := NormalizeSelections(selections, len(text))
	targetLines := uniqueSelectedLines(text, norm)
	type caretPos struct {
		line, col int
	}
	var nextCarets []caretPos
	inserted := 0

	for _, origLine := range targetLines {
		curIdx := origLine + inserted
		col := 0
		for _, sel := range norm {
			l, c := LineAndRuneColumn(sel.Active, text)
			if l == origLine {
				col = c
				break
			}
		}
		dup := lines[curIdx]
		lines = slices.Insert(lines, curIdx+1, dup)
		inserted++
		nextCarets = append(nextCarets, caretPos{line: curIdx + 1, col: col})
	}

	newText := strings.Join(lines, "\n")
	nextSels := make([]SelectionRange, len(nextCarets))
	for i, c := range nextCarets {
		nextSels[i] = Collapsed(OffsetAtRuneColumn(c.line, c.col, newText))
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSels, len(newText)),
	}
}

// SplitLines 在光标处插入换行并沿用当前行缩进，同时保持光标留在折行前位置（Cmd+Enter）。
func SplitLines(text string, selections []SelectionRange) TextEditResult {
	norm := NormalizeSelections(selections, len(text))
	bounds := ComputeLineBounds(text)
	var sb strings.Builder
	cursorPos := 0
	newCarets := make([]int, 0, len(norm))

	for _, sel := range norm {
		r := ToOrderedRange(sel, len(text))
		line, _ := LineAndColumn(r.Start, text)
		indent := text[bounds[line].Start : bounds[line].Start+leadingIndentLen(text, bounds[line])]
		sb.WriteString(text[cursorPos:r.Start])
		newCarets = append(newCarets, sb.Len())
		sb.WriteByte('\n')
		sb.WriteString(indent)
		cursorPos = r.End
	}
	sb.WriteString(text[cursorPos:])

	newText := sb.String()
	nextSels := make([]SelectionRange, len(newCarets))
	for i, c := range newCarets {
		nextSels[i] = Collapsed(c)
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSels, len(newText)),
	}
}

// JoinLines 合并当前行与下一行（清理接缝空白并在非空拼接处保留单空格）。
func JoinLines(text string, selections []SelectionRange) TextEditResult {
	lines := strings.Split(text, "\n")
	targetLines := uniqueSelectedLines(text, selections)
	type caretPos struct {
		line, col int
	}
	var newCarets []caretPos
	mergedCount := 0

	for _, origLine := range targetLines {
		idx := origLine - mergedCount
		if idx < 0 || idx >= len(lines)-1 {
			safeIdx := max(0, min(idx, len(lines)-1))
			newCarets = append(newCarets, caretPos{line: safeIdx, col: len(lines[safeIdx])})
			continue
		}
		first := strings.TrimRight(lines[idx], " \t\r")
		second := strings.TrimLeft(lines[idx+1], " \t\r")
		sep := ""
		if len(first) > 0 && len(second) > 0 {
			sep = " "
		}
		caretCol := len(first)
		lines[idx] = first + sep + second
		lines = slices.Delete(lines, idx+1, idx+2)
		mergedCount++
		newCarets = append(newCarets, caretPos{line: idx, col: caretCol})
	}

	newText := strings.Join(lines, "\n")
	nextSels := make([]SelectionRange, len(newCarets))
	for i, c := range newCarets {
		nextSels[i] = Collapsed(OffsetAt(c.line, c.col, newText))
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSels, len(newText)),
	}
}

// leadingIndentStr 提取行首空白缩进字符串。
func leadingIndentStr(line string) string {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return line[:i]
}

// InsertLineBelow 在当前行下方插入同缩进空行并移动光标至新行缩进末尾。
func InsertLineBelow(text string, selections []SelectionRange) TextEditResult {
	lines := strings.Split(text, "\n")
	targetLines := uniqueSelectedLines(text, selections)
	type caretPos struct {
		line, col int
	}
	var nextCarets []caretPos
	inserted := 0
	for _, origLine := range targetLines {
		idx := origLine + inserted
		indent := leadingIndentStr(lines[idx])
		lines = slices.Insert(lines, idx+1, indent)
		inserted++
		nextCarets = append(nextCarets, caretPos{line: idx + 1, col: len(indent)})
	}
	newText := strings.Join(lines, "\n")
	nextSels := make([]SelectionRange, len(nextCarets))
	for i, c := range nextCarets {
		nextSels[i] = Collapsed(OffsetAt(c.line, c.col, newText))
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSels, len(newText)),
	}
}

// InsertLineAbove 在当前行上方插入同缩进空行并移动光标至新行缩进末尾。
func InsertLineAbove(text string, selections []SelectionRange) TextEditResult {
	lines := strings.Split(text, "\n")
	targetLines := uniqueSelectedLines(text, selections)
	type caretPos struct {
		line, col int
	}
	var nextCarets []caretPos
	inserted := 0
	for _, origLine := range targetLines {
		idx := origLine + inserted
		indent := leadingIndentStr(lines[idx])
		lines = slices.Insert(lines, idx, indent)
		inserted++
		nextCarets = append(nextCarets, caretPos{line: idx, col: len(indent)})
	}
	newText := strings.Join(lines, "\n")
	nextSels := make([]SelectionRange, len(nextCarets))
	for i, c := range nextCarets {
		nextSels[i] = Collapsed(OffsetAt(c.line, c.col, newText))
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSels, len(newText)),
	}
}

// MoveLines 向上或向下整体移动选定行区间，同时保持选区相对偏移。
func MoveLines(dir int, text string, selections []SelectionRange) TextEditResult {
	lines := strings.Split(text, "\n")
	norm := NormalizeSelections(selections, len(text))
	if len(lines) <= 1 || dir == 0 {
		return TextEditResult{Text: text, Selections: norm}
	}
	selectedLines := uniqueSelectedLines(text, norm)
	startLine := selectedLines[0]
	endLine := selectedLines[len(selectedLines)-1]
	lineDelta := 0

	if dir < 0 {
		if startLine <= 0 {
			return TextEditResult{Text: text, Selections: norm}
		}
		moving := slices.Clone(lines[startLine : endLine+1])
		lines = slices.Delete(lines, startLine, endLine+1)
		lines = slices.Insert(lines, startLine-1, moving...)
		lineDelta = -1
	} else {
		if endLine >= len(lines)-1 {
			return TextEditResult{Text: text, Selections: norm}
		}
		moving := slices.Clone(lines[startLine : endLine+1])
		lines = slices.Delete(lines, startLine, endLine+1)
		lines = slices.Insert(lines, startLine+1, moving...)
		lineDelta = 1
	}

	newText := strings.Join(lines, "\n")
	nextSels := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		aLine, aCol := LineAndRuneColumn(sel.Anchor, text)
		hLine, hCol := LineAndRuneColumn(sel.Active, text)
		nextSels[i] = SelectionRange{
			Anchor: OffsetAtRuneColumn(aLine+lineDelta, aCol, newText),
			Active: OffsetAtRuneColumn(hLine+lineDelta, hCol, newText),
		}
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSels, len(newText)),
	}
}

// ToggleLineComments 按公共最小缩进列切换行注释或取消行注释。
func ToggleLineComments(text string, selections []SelectionRange, commentPrefix string) TextEditResult {
	norm := NormalizeSelections(selections, len(text))
	if commentPrefix == "" {
		return TextEditResult{Text: text, Selections: norm}
	}
	lines := strings.Split(text, "\n")
	targetLines := uniqueSelectedLines(text, norm)
	var nonEmpty []int
	for _, idx := range targetLines {
		if strings.TrimSpace(lines[idx]) != "" {
			nonEmpty = append(nonEmpty, idx)
		}
	}
	checkLines := targetLines
	if len(nonEmpty) > 0 {
		checkLines = nonEmpty
	}

	markerWithSpace := commentPrefix + " "
	allCommented := true
	for _, idx := range checkLines {
		trimmed := strings.TrimLeft(lines[idx], " \t")
		if !strings.HasPrefix(trimmed, commentPrefix) {
			allCommented = false
			break
		}
	}

	type lineAdj struct {
		threshold int
		delta     int
	}
	adjustments := make(map[int]lineAdj)

	if allCommented {
		for _, idx := range checkLines {
			line := lines[idx]
			indentLen := len(leadingIndentStr(line))
			removeLen := len(commentPrefix)
			if strings.HasPrefix(line[indentLen:], markerWithSpace) {
				removeLen = len(markerWithSpace)
			}
			lines[idx] = line[:indentLen] + line[indentLen+removeLen:]
			adjustments[idx] = lineAdj{threshold: indentLen, delta: -removeLen}
		}
	} else {
		minIndent := -1
		for _, idx := range checkLines {
			indentLen := len(leadingIndentStr(lines[idx]))
			if minIndent < 0 || indentLen < minIndent {
				minIndent = indentLen
			}
		}
		if minIndent < 0 {
			minIndent = 0
		}
		for _, idx := range targetLines {
			line := lines[idx]
			pad := ""
			if len(line) < minIndent {
				pad = strings.Repeat(" ", minIndent-len(line))
			}
			insertAt := min(minIndent, len(line))
			lines[idx] = line[:insertAt] + pad + markerWithSpace + line[insertAt:]
			adjustments[idx] = lineAdj{threshold: minIndent, delta: len(pad) + len(markerWithSpace)}
		}
	}

	newText := strings.Join(lines, "\n")
	adjustOffset := func(off int) int {
		line, col := LineAndColumn(off, text)
		adj, ok := adjustments[line]
		if !ok {
			return OffsetAt(line, col, newText)
		}
		nextCol := col
		if adj.delta > 0 {
			if col >= adj.threshold {
				nextCol = col + adj.delta
			}
		} else {
			if col > adj.threshold {
				nextCol = max(adj.threshold, col+adj.delta)
			}
		}
		return OffsetAt(line, nextCol, newText)
	}

	nextSels := make([]SelectionRange, len(norm))
	for i, sel := range norm {
		nextSels[i] = SelectionRange{
			Anchor: adjustOffset(sel.Anchor),
			Active: adjustOffset(sel.Active),
		}
	}
	return TextEditResult{
		Text:       newText,
		Selections: NormalizeSelections(nextSels, len(newText)),
	}
}

// UpdateColumnCarets 基于可逆列锚点向上/向下扩展或收缩列光标，短行自动夹紧并保留目标列号记忆。
func UpdateColumnCarets(dir int, text string, currentSelections []SelectionRange, anchorState *ColumnCaretAnchor) ([]SelectionRange, *ColumnCaretAnchor) {
	bounds := ComputeLineBounds(text)
	primary := Collapsed(0)
	if len(currentSelections) > 0 {
		primary = currentSelections[0]
	}
	pLine, pCol := LineAndRuneColumn(primary.Active, text)

	base := ColumnCaretAnchor{
		AnchorLine:   pLine,
		HeadLine:     pLine,
		TargetColumn: pCol,
	}
	if anchorState != nil {
		base = *anchorState
	}

	nextHead := base.HeadLine
	if dir > 0 {
		nextHead = min(len(bounds)-1, base.HeadLine+1)
	} else if dir < 0 {
		nextHead = max(0, base.HeadLine-1)
	}

	lower := min(base.AnchorLine, nextHead)
	upper := max(base.AnchorLine, nextHead)
	sels := make([]SelectionRange, 0, upper-lower+1)
	for lineIdx := lower; lineIdx <= upper; lineIdx++ {
		sels = append(sels, Collapsed(OffsetAtRuneColumn(lineIdx, base.TargetColumn, text)))
	}
	nextAnchor := &ColumnCaretAnchor{
		AnchorLine:   base.AnchorLine,
		HeadLine:     nextHead,
		TargetColumn: base.TargetColumn,
	}
	return sels, nextAnchor
}

// SelectNextOccurrence 首次触发选中光标所在词，后续触发循环向后追加下一个匹配选区。
func SelectNextOccurrence(text string, selections []SelectionRange) []SelectionRange {
	norm := NormalizeSelections(selections, len(text))
	first := norm[0]
	firstOrd := ToOrderedRange(first, len(text))
	if len(norm) == 1 && firstOrd.Start == firstOrd.End {
		if word, ok := WordRangeAt(firstOrd.Start, text); ok {
			return []SelectionRange{{Anchor: word.Start, Active: word.End}}
		}
		return norm
	}

	var needle string
	for _, sel := range norm {
		if sel.Anchor != sel.Active {
			r := ToOrderedRange(sel, len(text))
			needle = text[r.Start:r.End]
			break
		}
	}
	if needle == "" {
		return norm
	}

	matches := SearchRanges(needle, text)
	if len(matches) == 0 {
		return norm
	}

	existing := make(map[TextRange]bool, len(norm))
	for _, sel := range norm {
		existing[ToOrderedRange(sel, len(text))] = true
	}

	lastOrd := ToOrderedRange(norm[len(norm)-1], len(text))
	var candidates []TextRange
	for _, m := range matches {
		if m.Start >= lastOrd.End {
			candidates = append(candidates, m)
		}
	}
	for _, m := range matches {
		if m.Start < lastOrd.End {
			candidates = append(candidates, m)
		}
	}

	for _, c := range candidates {
		if !existing[c] {
			combined := append(slices.Clone(norm), SelectionRange{Anchor: c.Start, Active: c.End})
			return NormalizeSelections(combined, len(text))
		}
	}
	return norm
}

// SelectAllOccurrences 一次性选中文档内与当前选区/光标词相同的全部匹配项。
func SelectAllOccurrences(text string, selections []SelectionRange) []SelectionRange {
	norm := NormalizeSelections(selections, len(text))
	primary := norm[0]
	ord := ToOrderedRange(primary, len(text))
	var needle string
	if ord.End > ord.Start {
		needle = text[ord.Start:ord.End]
	} else if word, ok := WordRangeAt(ord.Start, text); ok {
		needle = text[word.Start:word.End]
	}
	if needle == "" {
		return norm
	}
	matches := SearchRanges(needle, text)
	if len(matches) == 0 {
		return norm
	}
	out := make([]SelectionRange, len(matches))
	for i, m := range matches {
		out[i] = SelectionRange{Anchor: m.Start, Active: m.End}
	}
	return NormalizeSelections(out, len(text))
}

// isNonCode 判断指定字节偏移是否位于注释或字符串区间内。
func isNonCode(idx int, nonCodeRanges []TextRange) bool {
	for _, r := range nonCodeRanges {
		if idx >= r.Start && idx < r.End {
			return true
		}
	}
	return false
}

// matchBracketPair 返回配对括号字符。
func matchBracketPair(ch byte) (partner byte, isOpen, isBracket bool) {
	switch ch {
	case '(':
		return ')', true, true
	case '[':
		return ']', true, true
	case '{':
		return '}', true, true
	case ')':
		return '(', false, true
	case ']':
		return '[', false, true
	case '}':
		return '{', false, true
	default:
		return 0, false, false
	}
}

// FindEnclosingOpenBracket 跳过非代码区间，向左寻找包裹当前光标的最内层未闭合左括号偏移。
func FindEnclosingOpenBracket(offset int, source string, nonCodeRanges []TextRange) (int, bool) {
	var closeStack []byte
	i := min(offset, len(source)) - 1
	for i >= 0 {
		if isNonCode(i, nonCodeRanges) {
			i--
			continue
		}
		ch := source[i]
		partner, isOpen, isBracket := matchBracketPair(ch)
		if isBracket {
			if !isOpen {
				closeStack = append(closeStack, ch)
			} else {
				if len(closeStack) > 0 && closeStack[len(closeStack)-1] == partner {
					closeStack = closeStack[:len(closeStack)-1]
				} else {
					return i, true
				}
			}
		}
		i--
	}
	return 0, false
}

// FindMatchingBracketOffset 跳过非代码区间，查找当前位置或前一个字符处括号的配对括号偏移。
func FindMatchingBracketOffset(offset int, source string, nonCodeRanges []TextRange) (int, bool) {
	for _, pos := range []int{offset, offset - 1} {
		if pos < 0 || pos >= len(source) || isNonCode(pos, nonCodeRanges) {
			continue
		}
		ch := source[pos]
		partner, isOpen, isBracket := matchBracketPair(ch)
		if !isBracket {
			continue
		}
		step := 1
		if !isOpen {
			step = -1
		}
		depth := 0
		idx := pos + step
		for idx >= 0 && idx < len(source) {
			if !isNonCode(idx, nonCodeRanges) {
				cur := source[idx]
				if cur == ch {
					depth++
				} else if cur == partner {
					if depth == 0 {
						return idx, true
					}
					depth--
				}
			}
			idx += step
		}
	}
	return 0, false
}

// collectBracketPairRanges 收集全部成对括号的内外范围，供扩选候选合并。
func collectBracketPairRanges(source string, nonCodeRanges []TextRange) []TextRange {
	type item struct {
		ch    byte
		start int
	}
	var stack []item
	var ranges []TextRange
	for i := 0; i < len(source); i++ {
		if isNonCode(i, nonCodeRanges) {
			continue
		}
		ch := source[i]
		partner, isOpen, isBracket := matchBracketPair(ch)
		if !isBracket {
			continue
		}
		if isOpen {
			stack = append(stack, item{ch: ch, start: i})
		} else {
			for s := len(stack) - 1; s >= 0; s-- {
				if stack[s].ch == partner {
					openStart := stack[s].start
					stack = stack[:s]
					ranges = append(ranges, TextRange{Start: openStart, End: i + 1})
					if i > openStart+1 {
						ranges = append(ranges, TextRange{Start: openStart + 1, End: i})
					}
					break
				}
			}
		}
	}
	return ranges
}

// collectLineHierarchyRanges 提取当前行（去缩进与整行）和当前段落范围，供跨边界过滤后作为候选。
func collectLineAndParagraphRanges(text string, sel SelectionRange) []TextRange {
	var ranges []TextRange
	ord := ToOrderedRange(sel, len(text))
	bounds := ComputeLineBounds(text)
	line, _ := LineAndColumn(ord.Start, text)
	if line < len(bounds) {
		b := bounds[line]
		trimmedStart := b.Start + leadingIndentLen(text, b)
		if trimmedStart < b.End {
			ranges = append(ranges, TextRange{Start: trimmedStart, End: b.End})
		}
		ranges = append(ranges, b)
	}
	paraStart := line
	for paraStart > 0 && strings.TrimSpace(text[bounds[paraStart-1].Start:bounds[paraStart-1].End]) != "" {
		paraStart--
	}
	paraEnd := line
	for paraEnd < len(bounds)-1 && strings.TrimSpace(text[bounds[paraEnd+1].Start:bounds[paraEnd+1].End]) != "" {
		paraEnd++
	}
	if paraEnd >= paraStart && paraEnd < len(bounds) {
		ranges = append(ranges, TextRange{Start: bounds[paraStart].Start, End: bounds[paraEnd].End})
	}
	return ranges
}

// crossesAnyBoundary 判断行/段落级候选区间是否与任意语法节点或括号对区间发生跨边界部分重叠。
func crossesAnyBoundary(line TextRange, structural []TextRange) bool {
	for _, r := range structural {
		if (r.Start >= line.Start && r.Start < line.End && r.End > line.End) ||
			(r.Start < line.Start && r.End > line.Start && r.End <= line.End) {
			return true
		}
	}
	return false
}

// collectTextHierarchyRanges 生成词与全文基础文本候选（行级与段落级候选单独经过跨边界校验后加入）。
func collectTextHierarchyRanges(text string, sel SelectionRange) []TextRange {
	var candidates []TextRange
	ord := ToOrderedRange(sel, len(text))
	if word, ok := WordRangeAt(ord.Start, text); ok {
		candidates = append(candidates, word)
	}
	if len(text) > 0 {
		candidates = append(candidates, TextRange{Start: 0, End: len(text)})
	}
	return candidates
}

// ComputeExpandedSelection 从当前选区向外扩张到严格更大的最小语法/文本单元。
func ComputeExpandedSelection(text string, sel SelectionRange, lang LanguageSemantics) SelectionRange {
	ord := ToOrderedRange(sel, len(text))
	var nonCode []TextRange
	if lang != nil {
		nonCode = lang.NonCodeRanges(text)
	}
	bracketPairs := collectBracketPairRanges(text, nonCode)
	var astScopes []TextRange
	if lang != nil {
		astScopes = lang.AstScopes(text, ord)
	}

	// 将括号对与 AST 节点合集作为结构边界基准，过滤掉跨块边界的半截行级或段落级候选。
	structural := make([]TextRange, 0, len(bracketPairs)+len(astScopes))
	structural = append(structural, bracketPairs...)
	structural = append(structural, astScopes...)

	var candidates []TextRange
	candidates = append(candidates, collectTextHierarchyRanges(text, sel)...)
	for _, lr := range collectLineAndParagraphRanges(text, sel) {
		if !crossesAnyBoundary(lr, structural) {
			candidates = append(candidates, lr)
		}
	}
	candidates = append(candidates, structural...)

	curLen := ord.End - ord.Start
	var larger []TextRange
	for _, c := range candidates {
		cStart := ClampOffset(c.Start, len(text))
		cEnd := ClampOffset(c.End, len(text))
		if cStart <= ord.Start && cEnd >= ord.End && (cEnd-cStart) > curLen && (cStart < ord.Start || cEnd > ord.End) {
			larger = append(larger, TextRange{Start: cStart, End: cEnd})
		}
	}
	if len(larger) == 0 {
		return sel
	}
	slices.SortFunc(larger, func(a, b TextRange) int {
		da := a.End - a.Start
		db := b.End - b.Start
		if da != db {
			return da - db
		}
		return a.Start - b.Start
	})
	best := larger[0]
	if sel.Active < sel.Anchor {
		return SelectionRange{Anchor: best.End, Active: best.Start}
	}
	return SelectionRange{Anchor: best.Start, Active: best.End}
}

// ComputeActiveOutlineIndex 根据光标偏移计算当前命中的最后一个大纲条目索引（无命中返回 -1）。
func ComputeActiveOutlineIndex(items []OutlineItem, cursorOffset int) int {
	activeIdx := -1
	for i, item := range items {
		if item.Offset <= cursorOffset {
			activeIdx = i
		} else {
			break
		}
	}
	return activeIdx
}

// SyncOutlineState 根据当前文本、光标集合与语言端口同步大纲列表和激活项。
func SyncOutlineState(text string, selections []SelectionRange, lang LanguageSemantics, open bool) OutlineState {
	var items []OutlineItem
	if lang != nil {
		items = lang.OutlineItems(text)
	}
	primary := Collapsed(0)
	if len(selections) > 0 {
		primary = selections[0]
	}
	effectiveOpen := open && len(items) > 0
	return OutlineState{
		Open:        effectiveOpen,
		Items:       items,
		ActiveIndex: ComputeActiveOutlineIndex(items, primary.Active),
	}
}

// MinimalDiffEdit 计算旧文本与新文本之间的最小公共前后缀差异，便于通过编辑器 Ref.Edit 应用单步撤销。
func MinimalDiffEdit(oldText, newText string) (startByte, endByte int, replacement string, changed bool) {
	if oldText == newText {
		return 0, 0, "", false
	}
	prefix := 0
	limit := min(len(oldText), len(newText))
	for prefix < limit && oldText[prefix] == newText[prefix] {
		prefix++
	}
	for prefix > 0 && (!utf8.RuneStart(oldText[prefix]) || !utf8.RuneStart(newText[prefix])) {
		prefix--
	}

	oldSuffix := len(oldText)
	newSuffix := len(newText)
	for oldSuffix > prefix && newSuffix > prefix && oldText[oldSuffix-1] == newText[newSuffix-1] {
		oldSuffix--
		newSuffix--
	}
	for oldSuffix < len(oldText) && (!utf8.RuneStart(oldText[oldSuffix]) || !utf8.RuneStart(newText[newSuffix])) {
		oldSuffix++
		newSuffix++
	}

	return prefix, oldSuffix, newText[prefix:newSuffix], true
}
