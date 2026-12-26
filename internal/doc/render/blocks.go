package render

import (
	"slices"
	"strconv"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

const (
	// codeIndent is how much further in than the doc a code block is (section 6.1
	// of specs/doc_cli.md: the doc is at 4 and its code blocks at 8).
	codeIndent = 4

	// bullet is the marker of the items of a bullet list (section 6.3).
	bullet = "-"

	// tableGap is the number of spaces between two columns of a table.
	tableGap = 2

	// outputLabel is the line that comes before the output of a code block, as Go
	// prints its examples (section 6.3).
	outputLabel = "Output:"
)

// Blocks renders blocks as a doc at indent, a number of columns from column 0.
// It returns the lines, and the ids of the targets of the links that are not shown
// as their key (section 6.4 of specs/doc_cli.md), in the order of the text and each
// once: what a page lists under SEE ALSO, once it has left out the thing that it is
// of, which Blocks does not know. The lines have no blank line at either end, and
// one blank line between two blocks (section 6.3):
//
//   - A paragraph is wrapped at the width of the Renderer, and starts at indent.
//   - A heading of level 2 is upper case at column 0, bold, like a label such as
//     PARAMETERS; one of level 3 or below is as written, bold, at indent.
//   - Code is at indent+4 and never wrapped, with no label. When it has an
//     output, a blank line and the line Output: at indent follow it, then a blank
//     line and the output at indent+4.
//   - A list has "- ", or the number and a "." from its start, at indent, then
//     the item, whose wrapped lines hang under its text. The text of every item
//     starts at the same column, so the markers of a list that goes from 9 to 10
//     are padded. A nested list is at the column where the text of its item
//     starts, which is 2 more for a bullet. A list whose items have blocks of
//     their own that need a blank line between them has one between its items too.
//   - A table has its columns aligned, two spaces apart, and a line of "-" under
//     the head, when it has one. When it is wider than the width, the widest
//     column is wrapped, and then the next one as long as that is not enough,
//     never inside a word; when wrapping the widest columns together makes the
//     table shorter, they are. A row of empty cells is left out.
//
// A block of a type that the model does not have is left out.
func (r *Renderer) Blocks(blocks []*model.Block, indent int) ([]Line, []string) {
	p := r.newPass()
	lines := p.Blocks(blocks, max(indent, 0))
	return lines, p.Targets()
}

// Blocks lays the blocks out as Renderer.Blocks says.
func (p *pass) Blocks(blocks []*model.Block, indent int) []Line {
	return p.blocks(blocks, indent, false)
}

// blocks lays out blocks one after the other, a blank line between them. A block
// that has no line is not there at all, so a blank line is never doubled. inItem
// is true for the blocks of an item of a list: a list that follows the paragraph
// of its item has no blank line before it, as the items of a list have none
// between them.
func (p *pass) blocks(blocks []*model.Block, indent int, inItem bool) []Line {
	var out []Line
	prev := ""
	for _, b := range blocks {
		if b == nil {
			continue
		}
		lines := p.block(b, indent)
		if len(lines) == 0 {
			continue
		}
		tight := inItem && prev == model.BlockPara && b.T == model.BlockList
		if len(out) > 0 && !tight {
			out = append(out, Line{})
		}
		out = append(out, lines...)
		prev = b.T
	}
	return out
}

// block lays out one block (section 6.3 of specs/doc_cli.md).
func (p *pass) block(b *model.Block, indent int) []Line {
	switch b.T {
	case model.BlockPara:
		return p.paragraph(b, indent)
	case model.BlockHeading:
		return p.heading(b, indent)
	case model.BlockCode:
		return p.code(b, indent)
	case model.BlockList:
		return p.list(b, indent)
	case model.BlockTable:
		return p.table(b, indent)
	}
	return nil
}

// paragraph wraps a paragraph at the width, at indent.
func (p *pass) paragraph(b *model.Block, indent int) []Line {
	lines := p.Inlines(b.C, indent, indent)
	if len(lines) > 0 {
		lines[0] = prefixLine(lines[0], newSpan(spaces(indent), 0))
	}
	return lines
}

// heading lays out a heading, which is bold and is never wrapped: a heading of
// level 2 is a label, in upper case at column 0, and one of level 3 or below is
// as written, at indent (section 6.3 of specs/doc_cli.md). Its line has the level
// of the block as its Heading, and the anchor of the block. In upper case no link
// is shown as its key (STR.TO_UPPER is not one), so every link of a label is a
// target (section 6.4).
func (p *pass) heading(b *model.Block, indent int) []Line {
	label := b.Level <= 2
	if label {
		p.addLinkTargets(b.C)
	}
	pieces := p.flatten(b.C, Bold, nil, nil)
	if label {
		indent = 0
		for i := range pieces {
			pieces[i].Text = strings.ToUpper(pieces[i].Text)
		}
	}
	line := newLine(false, pieces...)
	if len(line.Spans) == 0 {
		return nil
	}
	line.Heading, line.Anchor = b.Level, b.Anchor
	return []Line{prefixLine(line, newSpan(spaces(indent), 0))}
}

// code lays out a code block at indent+4, and its output, when it has one,
// after the line Output: (section 6.3 of specs/doc_cli.md). Neither is wrapped.
// Code of b3 is highlighted (section 7.6 of specs/docs-tui.md); the output, and
// code of another language, is not styled. The lines of the code have one
// CodeBlock as their Code, and those of the output another; the line Output: and
// the blank lines around it have none.
func (p *pass) code(b *model.Block, indent int) []Line {
	lines := codeLines(&CodeBlock{Text: b.Text}, indent+codeIndent, b.Lang == "b3")
	if b.Output == nil {
		return lines
	}
	if len(lines) > 0 {
		lines = append(lines, Line{})
	}
	lines = append(lines, newLine(false, newSpan(spaces(indent)+outputLabel, 0)))
	output := codeLines(&CodeBlock{Text: *b.Output}, indent+codeIndent, false)
	if len(output) > 0 {
		lines = append(lines, Line{})
		lines = append(lines, output...)
	}
	return lines
}

// codeLines returns the lines of the text of a code block, each at indent, as
// written, and with block as its Code. When b3 is true the text is a program, and
// its tokens have their styles, unless it does not lex; else it is plain, as the
// indent always is. The blank lines at the ends of the text are dropped, so that
// they do not double the blank line between blocks, and so is the white space at
// the end of a line; a blank line has no spans, never spaces.
func codeLines(block *CodeBlock, indent int, b3 bool) []Line {
	text := strings.ReplaceAll(block.Text, "\r\n", "\n")
	var rows [][]Span
	highlighted := false
	if b3 {
		rows, highlighted = highlight(text)
	}
	if !highlighted {
		for _, row := range strings.Split(text, "\n") {
			rows = append(rows, []Span{newSpan(row, 0)})
		}
	}
	for len(rows) > 0 && isBlankRow(rows[0]) {
		rows = rows[1:]
	}
	for len(rows) > 0 && isBlankRow(rows[len(rows)-1]) {
		rows = rows[:len(rows)-1]
	}

	lines := make([]Line, 0, len(rows))
	for _, row := range rows {
		row = trimRow(row)
		if len(row) == 0 {
			lines = append(lines, Line{Code: block})
			continue
		}
		spans := append([]Span{newSpan(spaces(indent), 0)}, row...)
		line := newLine(false, spans...)
		line.Code = block
		lines = append(lines, line)
	}
	return lines
}

// isBlankRow reports whether the row of a code block is only white space.
func isBlankRow(row []Span) bool {
	return !slices.ContainsFunc(row, func(s Span) bool { return strings.TrimSpace(s.Text) != "" })
}

// trimRow returns the row of a code block without the spaces and tabs at its end,
// and without the spans that this leaves with no text. It changes the spans of
// row. newLine does not do it: it drops only spaces, and only from the last span.
func trimRow(row []Span) []Span {
	for len(row) > 0 {
		last := &row[len(row)-1]
		last.Text = strings.TrimRight(last.Text, " \t")
		if last.Text != "" {
			break
		}
		row = row[:len(row)-1]
	}
	return row
}

// list lays out a list at indent (section 6.3 of specs/doc_cli.md). The blocks of
// each item are laid out where its text starts, the column after its marker, and
// the marker takes the place of the indent of the first line.
func (p *pass) list(b *model.Block, indent int) []Line {
	n := len(b.Items)
	if n == 0 {
		return nil
	}
	markers := make([]string, n)
	markerCells := cells(bullet) + 1 // The marker, and the space after it.
	for i := range markers {
		markers[i] = bullet
		if b.Ordered {
			markers[i] = strconv.Itoa(b.Start+i) + "."
		}
		markerCells = max(markerCells, cells(markers[i])+1)
	}
	text := indent + markerCells

	items := make([][]Line, n)
	loose := false
	for i, item := range b.Items {
		items[i] = p.blocks(item, text, true)
		if slices.ContainsFunc(items[i], func(l Line) bool { return len(l.Spans) == 0 }) {
			loose = true
		}
	}

	var out []Line
	for i, lines := range items {
		if i > 0 && loose {
			out = append(out, Line{})
		}
		if len(lines) == 0 {
			out = append(out, newLine(false, newSpan(spaces(indent)+markers[i], 0)))
			continue
		}
		marker := spaces(indent) + padTo(markers[i], markerCells)
		lines[0] = replaceIndent(lines[0], text, marker)
		out = append(out, lines...)
	}
	return out
}

// replaceIndent returns l with the n spaces that it starts with replaced by with,
// which is n cells wide: the marker of an item takes the place of the indent of
// the first line of the item. A line that does not start with n spaces, which a
// level 2 heading, at column 0, does not, gets with in front of it as it is. What
// else l says of the line is kept.
func replaceIndent(l Line, n int, with string) Line {
	indent := spaces(n)
	if len(l.Spans) > 0 && l.Spans[0].Style == 0 && strings.HasPrefix(l.Spans[0].Text, indent) {
		first := newSpan(with+strings.TrimPrefix(l.Spans[0].Text, indent), 0)
		return withSpans(l, append([]Span{first}, l.Spans[1:]...)...)
	}
	return prefixLine(l, newSpan(with, 0))
}

// table lays out a table at indent (section 6.3 of specs/doc_cli.md): each column
// is as wide as its widest cell, the head has a line of "-" under it, and the
// columns that make the table wider than the width are wrapped: the widest one
// (fitWidest), or the widest ones together when that makes the table shorter
// (fitEvenly). Every line is Prose when the table fits the width, and none is
// when it does not.
func (p *pass) table(b *model.Block, indent int) []Line {
	cols := len(b.Head)
	for _, row := range b.Rows {
		cols = max(cols, len(row))
	}
	if cols == 0 {
		return nil
	}

	// rows[0] is the head, when there is one. The cells are laid out in the order of
	// the text, so that the targets of their links are. A row whose cells are all
	// empty is left out: it would be a blank line, which separates two blocks. A
	// head of empty cells (a table written without one) is no head, and has no
	// line under it.
	head := p.cellWords(b.Head, cols)
	hasHead := rowHasWords(head)
	var rows [][][]word
	if hasHead {
		rows = append(rows, head)
	}
	for _, row := range b.Rows {
		words := p.cellWords(row, cols)
		if rowHasWords(words) {
			rows = append(rows, words)
		}
	}
	if len(rows) == 0 {
		return nil
	}

	natural := make([]int, cols) // The width of a column when no cell wraps.
	longest := make([]int, cols) // The width of its longest word.
	for _, row := range rows {
		for j, words := range row {
			natural[j] = max(natural[j], wordsCells(words))
			for _, w := range words {
				longest[j] = max(longest[j], w.Width())
			}
		}
	}
	room := p.width - indent
	layout := newTableLayout(rows, natural, fitWidest(natural, longest, room), room)
	if sumInts(natural)+tableGap*(cols-1) > room {
		// Narrowing the widest column alone can leave it a word or two wide beside
		// a wide one, and narrowing the columns together can wrap cells that had no
		// need to. The table is laid out both ways, and the shorter one is taken.
		even := newTableLayout(rows, natural, fitEvenly(natural, longest, room), room)
		if even.Height() < layout.Height() {
			layout = even
		}
	}
	return layout.Lines(indent, hasHead, indent+layout.Width() <= p.width)
}

// tableLayout is the cells of a table, wrapped: one way of narrowing its columns
// to the width.
type tableLayout struct {
	cells    [][][]Line // The lines of each cell, by row and by column.
	colWidth []int      // The width of each column: that of its widest line.
}

// newTableLayout wraps the cells of rows, those of column j at wrapAt[j] cells.
// natural is the width of each column when no cell is wrapped. A wrapped column
// is seldom as wide as what it was wrapped at, since its lines end at a word: the
// cells that this leaves of room go to the columns that are wrapped, the widest
// of natural first, which may then take one more word on a line.
func newTableLayout(rows [][][]word, natural, wrapAt []int, room int) *tableLayout {
	cols := len(natural)
	l := &tableLayout{cells: make([][][]Line, len(rows)), colWidth: make([]int, cols)}
	for r := range rows {
		l.cells[r] = make([][]Line, cols)
	}
	for j := range cols {
		l.wrapColumn(rows, j, wrapAt[j])
	}

	slack := room - l.Width()
	for _, j := range widestFirst(natural) {
		if slack <= 0 {
			break
		}
		if l.colWidth[j] == natural[j] {
			continue // No cell of the column is wrapped.
		}
		before := l.colWidth[j]
		l.wrapColumn(rows, j, before+slack)
		slack -= l.colWidth[j] - before
	}
	return l
}

// wrapColumn wraps the cells of column j of rows at at cells, and makes the
// column as wide as its widest line.
func (l *tableLayout) wrapColumn(rows [][][]word, j, at int) {
	l.colWidth[j] = 0
	for r, row := range rows {
		lines := wrap(row[j], 0, 0, at)
		l.cells[r][j] = lines
		for _, line := range lines {
			l.colWidth[j] = max(l.colWidth[j], lineCells(line))
		}
	}
}

// Width returns the width of the table: its columns, and the spaces between them.
func (l *tableLayout) Width() int {
	return sumInts(l.colWidth) + tableGap*(len(l.colWidth)-1)
}

// Height returns the number of lines of the rows of the table.
func (l *tableLayout) Height() int {
	n := 0
	for r := range l.cells {
		n += l.rowHeight(r)
	}
	return n
}

// rowHeight returns the number of lines of row r: that of its tallest cell.
func (l *tableLayout) rowHeight(r int) int {
	height := 1
	for _, lines := range l.cells[r] {
		height = max(height, len(lines))
	}
	return height
}

// Lines returns the lines of the table at indent: its rows and, when the first
// one is the head, a line of "-" under it. The last column has no padding, so no
// line ends in a space. Every line is Prose when prose is true.
func (l *tableLayout) Lines(indent int, hasHead, prose bool) []Line {
	cols := len(l.colWidth)
	var out []Line
	for r := range l.cells {
		for i := range l.rowHeight(r) {
			spans := []Span{newSpan(spaces(indent), 0)}
			for j := range cols {
				var line Line
				if i < len(l.cells[r][j]) {
					line = l.cells[r][j][i]
				}
				spans = append(spans, line.Spans...)
				if j < cols-1 {
					spans = append(spans, newSpan(spaces(l.colWidth[j]-lineCells(line)+tableGap), 0))
				}
			}
			out = append(out, newLine(prose, spans...))
		}
		if hasHead && r == 0 {
			out = append(out, rule(l.colWidth, indent, prose))
		}
	}
	return out
}

// cellWords returns the words of the cells of a row of a table, cols of them: a
// row that has fewer cells than the table has empty ones.
func (p *pass) cellWords(row [][]*model.Inline, cols int) [][]word {
	out := make([][]word, cols)
	for j := 0; j < cols && j < len(row); j++ {
		out[j] = splitWords(p.flatten(row[j], 0, nil, nil))
	}
	return out
}

// rowHasWords reports whether a cell of the row of a table has something to
// show.
func rowHasWords(row [][]word) bool {
	return slices.ContainsFunc(row, func(words []word) bool { return len(words) > 0 })
}

// widestFirst returns the columns of a table, as their positions, from the one
// with the largest of widths to the one with the smallest; two that are as wide
// are in the order of the table.
func widestFirst(widths []int) []int {
	cols := make([]int, len(widths))
	for j := range cols {
		cols[j] = j
	}
	slices.SortStableFunc(cols, func(a, b int) int { return widths[b] - widths[a] })
	return cols
}

// fitWidest returns the width that each column of a table is wrapped at, so that
// the table is room cells wide, two spaces between its columns: natural is the
// width of each column when none is wrapped, and longest the width of its longest
// word, below which a column is not narrowed, since a word is not broken. The
// widest column gives as many cells as the table is too wide by (section 6.3 of
// specs/doc_cli.md); when its longest word stops it, the next widest gives what
// is left, and so on. A table that is not too wide is returned as it is, and one
// that cannot fit is as narrow as the words allow.
func fitWidest(natural, longest []int, room int) []int {
	widths := slices.Clone(natural)
	over := sumInts(natural) + tableGap*(len(natural)-1) - room
	for _, j := range widestFirst(natural) {
		if over <= 0 {
			break
		}
		cut := min(over, widths[j]-longest[j])
		widths[j] -= cut
		over -= cut
	}
	return widths
}

// fitEvenly is fitWidest for a table whose widest column would be left too
// narrow: the table gives the cells that it is too wide by one at a time, each
// from the column that is the widest then (the first of them, when several are).
// So the widest column narrows until it is as wide as the next widest, and then
// the two narrow together. A column that is down to its longest word gives no
// more.
func fitEvenly(natural, longest []int, room int) []int {
	widths := slices.Clone(natural)
	over := sumInts(natural) + tableGap*(len(natural)-1) - room
	for ; over > 0; over-- {
		widest := -1
		for j, w := range widths {
			if w > longest[j] && (widest < 0 || w > widths[widest]) {
				widest = j
			}
		}
		if widest < 0 {
			break // Every column is down to its longest word.
		}
		widths[widest]--
	}
	return widths
}

// rule returns the line of "-" that goes under the head of a table: one run for
// each column, as wide as the column.
func rule(colWidth []int, indent int, prose bool) Line {
	var b strings.Builder
	b.WriteString(spaces(indent))
	for j, w := range colWidth {
		if j > 0 {
			b.WriteString(spaces(tableGap))
		}
		b.WriteString(strings.Repeat("-", w))
	}
	return newLine(prose, newSpan(b.String(), 0))
}

// sumInts returns the sum of the numbers.
func sumInts(numbers []int) int {
	n := 0
	for _, x := range numbers {
		n += x
	}
	return n
}
