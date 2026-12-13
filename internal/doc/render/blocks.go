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
//     the head. When it is wider than the width, the widest column is wrapped,
//     and then the next one as long as it is not enough, never inside a word.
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
// as written, at indent (section 6.3 of specs/doc_cli.md).
func (p *pass) heading(b *model.Block, indent int) []Line {
	pieces := p.flatten(b.C, Bold, nil)
	if b.Level <= 2 {
		indent = 0
		for i := range pieces {
			pieces[i].Text = strings.ToUpper(pieces[i].Text)
		}
	}
	line := newLine(false, pieces...)
	if len(line.Spans) == 0 {
		return nil
	}
	return []Line{prefixLine(line, newSpan(spaces(indent), 0))}
}

// code lays out a code block at indent+4, and its output, when it has one,
// after the line Output: (section 6.3 of specs/doc_cli.md). Neither is wrapped
// or styled.
func (p *pass) code(b *model.Block, indent int) []Line {
	lines := codeLines(b.Text, indent+codeIndent)
	if b.Output == nil {
		return lines
	}
	if len(lines) > 0 {
		lines = append(lines, Line{})
	}
	lines = append(lines, newLine(false, newSpan(spaces(indent)+outputLabel, 0)))
	output := codeLines(*b.Output, indent+codeIndent)
	if len(output) > 0 {
		lines = append(lines, Line{})
		lines = append(lines, output...)
	}
	return lines
}

// codeLines returns the lines of the text of a code block, each at indent and
// as written. The blank lines at its ends are dropped, so that they do not double
// the blank line between blocks, and so is the white space at the end of a line;
// a blank line is empty, never spaces.
func codeLines(text string, indent int) []Line {
	rows := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for len(rows) > 0 && strings.TrimSpace(rows[0]) == "" {
		rows = rows[1:]
	}
	for len(rows) > 0 && strings.TrimSpace(rows[len(rows)-1]) == "" {
		rows = rows[:len(rows)-1]
	}
	lines := make([]Line, 0, len(rows))
	for _, row := range rows {
		row = strings.TrimRight(row, " \t")
		if row == "" {
			lines = append(lines, Line{})
			continue
		}
		lines = append(lines, newLine(false, newSpan(spaces(indent)+row, 0)))
	}
	return lines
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
// level 2 heading, at column 0, does not, gets with in front of it as it is.
func replaceIndent(l Line, n int, with string) Line {
	indent := spaces(n)
	if len(l.Spans) > 0 && l.Spans[0].Style == 0 && strings.HasPrefix(l.Spans[0].Text, indent) {
		first := newSpan(with+strings.TrimPrefix(l.Spans[0].Text, indent), 0)
		return newLine(l.Prose, append([]Span{first}, l.Spans[1:]...)...)
	}
	return prefixLine(l, newSpan(with, 0))
}

// table lays out a table at indent (section 6.3 of specs/doc_cli.md): each column
// is as wide as its widest cell, the head has a line of "-" under it, and the
// columns that make the table wider than the width are wrapped (fitColumns). The
// last column has no padding, so no line ends in a space. Every line is Prose when
// the table fits the width, and none is when it does not.
func (p *pass) table(b *model.Block, indent int) []Line {
	cols := len(b.Head)
	for _, row := range b.Rows {
		cols = max(cols, len(row))
	}
	if cols == 0 {
		return nil
	}

	// rows[0] is the head, when there is one. The cells are laid out in the order of
	// the text, so that the targets of their links are.
	hasHead := len(b.Head) > 0
	var rows [][][]word
	if hasHead {
		rows = append(rows, p.cellWords(b.Head, cols))
	}
	for _, row := range b.Rows {
		rows = append(rows, p.cellWords(row, cols))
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
	wrapAt := fitColumns(natural, longest, p.width-indent)

	// What a column is as wide as is its widest line, once its cells are wrapped.
	cellLines := make([][][]Line, len(rows))
	colWidth := make([]int, cols)
	for r, row := range rows {
		cellLines[r] = make([][]Line, cols)
		for j, words := range row {
			lines := wrap(words, 0, 0, wrapAt[j])
			cellLines[r][j] = lines
			for _, l := range lines {
				colWidth[j] = max(colWidth[j], lineCells(l))
			}
		}
	}
	prose := indent+sumInts(colWidth)+tableGap*(cols-1) <= p.width

	var out []Line
	for r := range rows {
		height := 1
		for _, lines := range cellLines[r] {
			height = max(height, len(lines))
		}
		for i := range height {
			spans := []Span{newSpan(spaces(indent), 0)}
			for j := range cols {
				var l Line
				if i < len(cellLines[r][j]) {
					l = cellLines[r][j][i]
				}
				spans = append(spans, l.Spans...)
				if j < cols-1 {
					spans = append(spans, newSpan(spaces(colWidth[j]-lineCells(l)+tableGap), 0))
				}
			}
			out = append(out, newLine(prose, spans...))
		}
		if hasHead && r == 0 {
			out = append(out, rule(colWidth, indent, prose))
		}
	}
	return out
}

// cellWords returns the words of the cells of a row of a table, cols of them: a
// row that has fewer cells than the table has empty ones.
func (p *pass) cellWords(row [][]*model.Inline, cols int) [][]word {
	out := make([][]word, cols)
	for j := 0; j < cols && j < len(row); j++ {
		out[j] = splitWords(p.flatten(row[j], 0, nil))
	}
	return out
}

// fitColumns returns the width that each column of a table is wrapped at, so that
// the table is room cells wide, two spaces between its columns: natural is the
// width of each column when none is wrapped, and longest the width of its longest
// word, below which a column is not narrowed, since a word is not broken. The
// widest column gives as many cells as the table is too wide by; when its longest
// word stops it, the next widest gives what is left, and so on. A table that is
// not too wide is returned as it is, and one that cannot fit is as narrow as the
// words allow.
func fitColumns(natural, longest []int, room int) []int {
	widths := slices.Clone(natural)
	over := sumInts(natural) + tableGap*(len(natural)-1) - room

	widest := make([]int, len(natural))
	for i := range widest {
		widest[i] = i
	}
	slices.SortStableFunc(widest, func(a, b int) int { return natural[b] - natural[a] })

	for _, j := range widest {
		if over <= 0 {
			break
		}
		cut := min(over, widths[j]-longest[j])
		widths[j] -= cut
		over -= cut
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
