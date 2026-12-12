package doc

import "strings"

// This file has what the block parser needs to recognize about one line of
// Markdown (or two, for a table): the rules of section 6 of specs/docs.md, as
// far as CommonMark states them.

// mdLine is a line of Markdown source.
type mdLine struct {
	Num  int    // The line number in the file.
	Text string // Without the line ending.
}

// mdSplitLines splits src into lines, the first of which is numbered first. A
// line ending at the end of src does not start another line.
func mdSplitLines(src string, first int) []mdLine {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	src = strings.TrimSuffix(src, "\n")
	parts := strings.Split(src, "\n")
	lines := make([]mdLine, len(parts))
	for i, s := range parts {
		lines[i] = mdLine{Num: first + i, Text: s}
	}
	return lines
}

// mdBlank reports whether s has nothing but spaces and tabs.
func mdBlank(s string) bool {
	return strings.Trim(s, " \t") == ""
}

// mdIndent returns the width in columns of the white space that starts s, and
// its length in bytes. A tab advances to the next multiple of 4 columns.
func mdIndent(s string) (cols, n int) {
	return mdIndentAt(s, 0)
}

// mdIndentAt is mdIndent for a s that starts at column col, which is what the
// width of a tab depends on.
func mdIndentAt(s string, col int) (cols, n int) {
	for n < len(s) {
		switch s[n] {
		case ' ':
			cols++
		case '\t':
			cols += 4 - (col+cols)%4
		default:
			return cols, n
		}
		n++
	}
	return cols, n
}

// mdDedent removes up to cols columns of white space from the start of s. A tab
// that is removed in part leaves the spaces of the rest of it.
func mdDedent(s string, cols int) string {
	col, n := 0, 0
	for n < len(s) && col < cols {
		switch s[n] {
		case ' ':
			col++
		case '\t':
			w := 4 - col%4
			if col+w > cols {
				return strings.Repeat(" ", col+w-cols) + s[n+1:]
			}
			col += w
		default:
			return s[n:]
		}
		n++
	}
	return s[n:]
}

// mdFence is the opening line of a fenced code block.
type mdFence struct {
	Indent int    // In columns, 0 to 3.
	Len    int    // The number of backticks, 3 or more.
	Info   string // What follows them, trimmed: the language.
}

// mdFenceOpen reports whether s opens a fenced code block.
func mdFenceOpen(s string) (mdFence, bool) {
	cols, n := mdIndent(s)
	if cols > 3 {
		return mdFence{}, false
	}
	k := n
	for k < len(s) && s[k] == '`' {
		k++
	}
	if k-n < 3 {
		return mdFence{}, false
	}
	info := strings.Trim(s[k:], " \t")
	if strings.Contains(info, "`") {
		// Three backticks and more text of the line is a code span, not a fence.
		return mdFence{}, false
	}
	return mdFence{Indent: cols, Len: k - n, Info: info}, true
}

// mdFenceClose reports whether s closes the fence f.
func mdFenceClose(s string, f mdFence) bool {
	cols, n := mdIndent(s)
	if cols > 3 {
		return false
	}
	k := n
	for k < len(s) && s[k] == '`' {
		k++
	}
	return k-n >= f.Len && mdBlank(s[k:])
}

// mdATXHeading reports whether s is an ATX heading (# Title), and returns its
// level and its text, without the closing sequence of #.
func mdATXHeading(s string) (level int, text string, ok bool) {
	cols, n := mdIndent(s)
	if cols > 3 {
		return 0, "", false
	}
	k := n
	for k < len(s) && s[k] == '#' {
		k++
	}
	level = k - n
	if level < 1 || level > 6 {
		return 0, "", false
	}
	rest := s[k:]
	if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return 0, "", false
	}
	text = strings.Trim(rest, " \t")
	kept := strings.TrimRight(text, "#")
	switch {
	case kept == "":
		text = ""
	case kept != text && (kept[len(kept)-1] == ' ' || kept[len(kept)-1] == '\t'):
		// "## Title ##": the closing sequence is a # run that follows a space.
		text = strings.TrimRight(kept, " \t")
	}
	return level, text, true
}

// mdListItem is a line that starts a list item.
type mdListItem struct {
	Ordered    bool
	Number     int    // Of an ordered item.
	Empty      bool   // Nothing follows the marker.
	ContentCol int    // The column that the content of the item starts at.
	Content    string // What follows the marker, on the first line.
}

// mdListItemStart reports whether s starts a list item: a bullet (- or *) or a
// number and a dot, indented by 3 columns at most and followed by a space or
// the end of the line.
func mdListItemStart(s string) (mdListItem, bool) {
	var it mdListItem
	cols, n := mdIndent(s)
	if cols > 3 || n >= len(s) {
		return it, false
	}
	width := 1
	c := s[n]
	switch {
	case c == '-' || c == '*':
	case c >= '0' && c <= '9':
		k := n
		for k < len(s) && s[k] >= '0' && s[k] <= '9' {
			it.Number = it.Number*10 + int(s[k]-'0')
			k++
			if k-n > 9 {
				return mdListItem{}, false
			}
		}
		if k >= len(s) || s[k] != '.' {
			return mdListItem{}, false
		}
		it.Ordered = true
		width = k - n + 1
	default:
		return mdListItem{}, false
	}
	rest := s[n+width:]
	if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return mdListItem{}, false
	}
	col := cols + width
	sp, m := mdIndentAt(rest, col)
	switch {
	case m == len(rest):
		it.Empty = true
		it.ContentCol = col + 1
	case sp > 4:
		// More than 4 spaces: the content is an indented code block, which the
		// parser reports, and the item's content starts one space after the marker.
		it.ContentCol = col + 1
		it.Content = strings.Repeat(" ", sp-1) + rest[m:]
	default:
		it.ContentCol = col + sp
		it.Content = rest[m:]
	}
	return it, true
}

// mdSetextUnderline reports whether s can underline a setext heading: it is
// nothing but = or nothing but -.
func mdSetextUnderline(s string) bool {
	cols, n := mdIndent(s)
	if cols > 3 {
		return false
	}
	t := strings.TrimRight(s[n:], " \t")
	if t == "" || (t[0] != '=' && t[0] != '-') {
		return false
	}
	return strings.Trim(t, t[:1]) == ""
}

// mdInterrupts reports whether the line s, in the middle of a paragraph, starts
// another block instead of continuing the paragraph: a fence, a heading, or a
// list item that has content (and, a numbered one, starts at 1, so that a line
// of prose that happens to start with "2019." is not a list).
func mdInterrupts(s string) bool {
	_, ok := mdFenceOpen(s)
	if ok {
		return true
	}
	_, _, ok = mdATXHeading(s)
	if ok {
		return true
	}
	it, ok := mdListItemStart(s)
	return ok && !it.Empty && (!it.Ordered || it.Number == 1)
}

// mdContinuesTable reports whether the line s, which follows the lines of a
// table, is another row of it. A table ends where CommonMark ends it: at a blank
// line, at a line that starts another block (a fence, a heading, a list item of
// any number), and at a line indented by 4 columns or more, which is an indented
// code block.
func mdContinuesTable(s string) bool {
	if mdBlank(s) {
		return false
	}
	cols, _ := mdIndent(s)
	if cols >= 4 {
		return false
	}
	_, ok := mdFenceOpen(s)
	if ok {
		return false
	}
	_, _, ok = mdATXHeading(s)
	if ok {
		return false
	}
	_, ok = mdListItemStart(s)
	return !ok
}

// mdTableStart reports whether the two lines head and delim are the first two
// lines of a table: a row, and the row of delimiters under it (| --- | :---: |)
// with as many cells.
func mdTableStart(head, delim string) bool {
	if !strings.Contains(head, "|") || !strings.Contains(delim, "|") {
		return false
	}
	cells := mdSplitRow(delim)
	if len(cells) == 0 || len(cells) != len(mdSplitRow(head)) {
		return false
	}
	for _, c := range cells {
		c = strings.TrimSuffix(strings.TrimPrefix(c, ":"), ":")
		if c == "" || strings.Trim(c, "-") != "" {
			return false
		}
	}
	return true
}

// mdSplitRow splits a row of a table into its cells, trimmed. A | escaped with a
// backslash is part of the cell, as a |.
func mdSplitRow(s string) []string {
	s = strings.Trim(s, " \t")
	var cells []string
	var cur strings.Builder
	endsWithPipe := false
	for i := 0; i < len(s); i++ {
		endsWithPipe = false
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && s[i+1] == '|':
			cur.WriteByte('|')
			i++
		case c == '\\' && i+1 < len(s):
			cur.WriteByte(c)
			cur.WriteByte(s[i+1])
			i++
		case c == '|':
			cells = append(cells, strings.Trim(cur.String(), " \t"))
			cur.Reset()
			endsWithPipe = true
		default:
			cur.WriteByte(c)
		}
	}
	cells = append(cells, strings.Trim(cur.String(), " \t"))
	if strings.HasPrefix(s, "|") {
		cells = cells[1:]
	}
	if endsWithPipe {
		cells = cells[:len(cells)-1]
	}
	return cells
}
