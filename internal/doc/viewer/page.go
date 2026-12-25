package viewer

import (
	"sort"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/render"
)

// pageLink is a link of a page, and the first cell of it.
type pageLink struct {
	Link  *render.Link
	Start cellPos
}

// pageHeading is a line of a page that is a heading.
type pageHeading struct {
	Line, Level int
	Text        string // Without the indent.
	Anchor      string
}

// textLine is where a line of a page is in the text of the page.
type textLine struct {
	Start, End int // The bytes of the text that are of the line.
	Skip       int // How many bytes at the start of the line the text leaves out.
}

// place is a position of a page in a form that holds at every width that the page
// can be laid out for (section 7.2 of specs/docs-tui.md). It counts the
// characters that are not blank from the heading above, since wrapping moves
// them between lines and keeps their order. The cells of a table wrap on their
// own, so that in one a place can be found a line off.
type place struct {
	Heading int // The index in Headings of the last one at or above the line; -1: none.
	Chars   int // How many characters that are not blank are between the start of that heading's line and the position.
	Up      int // For a line with no text: how many lines it is above the next line with text. Otherwise 0.
	Col     int // The column, when the position is in the blank at the start of its line, or on a line with no text; -1 otherwise.
}

// page is the lines of a thing, laid out for one width, and what a viewer asks of
// them (section 9.1 of specs/docs-tui.md): the cells, the links, the headings,
// and the text that is searched with the cell of each of its bytes. It does not
// change after newPage.
type page struct {
	id    string
	width int
	lines []render.Line

	cells       []pageLine // One for each line.
	textLines   []textLine // One for each line.
	charsBefore []int      // The characters before each line, and then all of them.
	text        string
	links       []pageLink
	linkIndex   map[*render.Link]int // The index in links of each link.
	headings    []pageHeading
}

// newPage returns the page of the lines, which are those of the thing with the
// canonical id ("" is the home page), laid out for width. The page keeps the
// lines, which neither it nor the caller changes afterwards.
func newPage(id string, width int, lines []render.Line) *page {
	p := &page{
		id:          id,
		width:       width,
		lines:       lines,
		cells:       make([]pageLine, len(lines)),
		textLines:   make([]textLine, len(lines)),
		charsBefore: make([]int, len(lines)+1),
		linkIndex:   make(map[*render.Link]int),
	}

	var text strings.Builder
	for i, l := range lines {
		line := newPageLine(l)
		p.cells[i] = line
		p.charsBefore[i+1] = p.charsBefore[i] + line.Chars()

		s := lineText(l)
		skip := 0
		switch {
		case i == 0:
		case l.Continued:
			// A search reads the line and the one above it as they were before
			// wrapping (section 7.3 of specs/docs-tui.md).
			text.WriteByte(' ')
			skip = len(s) - len(strings.TrimLeft(s, " "))
		default:
			text.WriteByte('\n')
		}
		start := text.Len()
		text.WriteString(s[skip:])
		p.textLines[i] = textLine{Start: start, End: text.Len(), Skip: skip}

		for _, g := range line.Glyphs() {
			link := l.Spans[g.Span].Link
			if link == nil {
				continue
			}
			_, seen := p.linkIndex[link]
			if seen {
				continue
			}
			p.linkIndex[link] = len(p.links)
			p.links = append(p.links, pageLink{Link: link, Start: cellPos{Line: i, Col: g.Col}})
		}

		if l.Heading > 0 {
			p.headings = append(p.headings, pageHeading{
				Line:   i,
				Level:  l.Heading,
				Text:   strings.TrimLeft(s, " \t"),
				Anchor: l.Anchor,
			})
		}
	}
	p.text = text.String()
	return p
}

// ID returns the canonical id of the thing of the page; "" is the home page.
func (p *page) ID() string {
	return p.id
}

// Width returns the width that the page was laid out for.
func (p *page) Width() int {
	return p.width
}

// Len returns the number of lines.
func (p *page) Len() int {
	return len(p.lines)
}

// Line returns the line i, and the zero Line when the page has no such line. The
// caller must not change its spans.
func (p *page) Line(i int) render.Line {
	if !p.hasLine(i) {
		return render.Line{}
	}
	return p.lines[i]
}

// LineWidth returns the number of cells of the line i.
func (p *page) LineWidth(i int) int {
	if !p.hasLine(i) {
		return 0
	}
	return p.cells[i].Width()
}

// Indent returns the column of the first cell of the line i that is not blank,
// and 0 for a line with no text.
func (p *page) Indent(i int) int {
	if !p.hasLine(i) {
		return 0
	}
	return p.cells[i].Indent()
}

// Snap returns the position nearest to pos that is the start of a glyph, and
// column 0 of an empty line.
func (p *page) Snap(pos cellPos) cellPos {
	if len(p.lines) == 0 {
		return cellPos{}
	}
	i := min(max(pos.Line, 0), len(p.lines)-1)
	line := p.cells[i]
	g, ok := line.GlyphAtCol(min(max(pos.Col, 0), line.Width()-1))
	if !ok {
		return cellPos{Line: i}
	}
	return cellPos{Line: i, Col: g.Col}
}

// Links returns the links of the page, in the order that they start. The slice is
// the page's own, and the caller must not change it.
func (p *page) Links() []pageLink {
	return p.links
}

// LinkAt returns the index in Links of the link that covers pos, and -1 when
// there is none.
func (p *page) LinkAt(pos cellPos) int {
	if !p.hasLine(pos.Line) {
		return -1
	}
	g, ok := p.cells[pos.Line].GlyphAtCol(pos.Col)
	if !ok {
		return -1
	}
	i, ok := p.linkIndex[p.lines[pos.Line].Spans[g.Span].Link]
	if !ok {
		return -1
	}
	return i
}

// CurrentLink returns the index in Links of the current link when the cursor is
// at pos (section 5.2 of specs/docs-tui.md): the link that covers pos or, when
// pos is in the blank at the start of a line, the link that the line starts with.
// It returns -1 when there is none.
func (p *page) CurrentLink(pos cellPos) int {
	i := p.LinkAt(pos)
	indent := p.Indent(pos.Line)
	if i >= 0 || pos.Col < 0 || pos.Col >= indent {
		return i
	}
	return p.LinkAt(cellPos{Line: pos.Line, Col: indent})
}

// Headings returns the headings of the page, in order. The slice is the page's
// own, and the caller must not change it.
func (p *page) Headings() []pageHeading {
	return p.headings
}

// AnchorLine returns the line of the heading that has the anchor. It returns
// false when there is none, and for "".
func (p *page) AnchorLine(anchor string) (int, bool) {
	if anchor == "" {
		return 0, false
	}
	for _, h := range p.headings {
		if h.Anchor == anchor {
			return h.Line, true
		}
	}
	return 0, false
}

// CodeAt returns the code block that the line is of, and nil when it is of none.
func (p *page) CodeAt(line int) *render.CodeBlock {
	return p.Line(line).Code
}

// Text returns the text of the page, which is what a search looks in: its lines
// joined with "\n" or, where wrapping made a line, with one space in place of the
// break and of the indent of the line.
func (p *page) Text() string {
	return p.text
}

// Pos returns the cell of the byte of Text at offset. The cell of what joins two
// lines is the one after the last of the line above, and len(Text()) gives the
// one after the last of the page. An offset outside of that is taken as the
// nearest one inside.
func (p *page) Pos(offset int) cellPos {
	if len(p.lines) == 0 {
		return cellPos{}
	}
	offset = min(max(offset, 0), len(p.text))
	i := p.lineOfByte(offset)
	t := p.textLines[i]
	if offset >= t.End {
		return cellPos{Line: i, Col: p.cells[i].Width()}
	}
	g, ok := p.cells[i].GlyphAtByte(offset - t.Start + t.Skip)
	if !ok {
		return cellPos{Line: i}
	}
	return cellPos{Line: i, Col: g.Col}
}

// Cells returns the cells of Text()[start:end], one range for each line that has
// some of them. A glyph that the text covers in part is covered whole. What joins
// two lines has no cells.
func (p *page) Cells(start, end int) []cellRange {
	start = max(start, 0)
	end = min(end, len(p.text))
	if start >= end {
		return nil
	}
	var out []cellRange
	for i := p.lineOfByte(start); i < len(p.lines) && p.textLines[i].Start < end; i++ {
		t := p.textLines[i]
		from, to := max(start, t.Start), min(end, t.End)
		if from >= to {
			continue
		}
		first, ok := p.cells[i].GlyphAtByte(from - t.Start + t.Skip)
		if !ok {
			continue
		}
		// There is a last glyph, since there is a first one at or before it.
		last, _ := p.cells[i].GlyphAtByte(to - 1 - t.Start + t.Skip)
		out = append(out, cellRange{Line: i, From: first.Col, To: last.Col + last.Width})
	}
	return out
}

// Place returns the place of pos, and the zero place when the page has no line
// pos.Line.
func (p *page) Place(pos cellPos) place {
	if !p.hasLine(pos.Line) {
		return place{}
	}
	pos = p.Snap(pos)
	line := p.cells[pos.Line]
	heading := sort.Search(len(p.headings), func(i int) bool { return p.headings[i].Line > pos.Line }) - 1
	out := place{
		Heading: heading,
		Chars:   p.charsBefore[pos.Line] + line.CharsBefore(pos.Col) - p.charsBeforeHeading(heading),
		Col:     -1,
	}
	if line.Chars() == 0 {
		out.Col = pos.Col
		next := pos.Line + 1
		for next < len(p.lines) && p.cells[next].Chars() == 0 {
			next++
		}
		if next < len(p.lines) {
			out.Up = next - pos.Line
		}
		return out
	}
	if pos.Col < line.Indent() {
		out.Col = pos.Col
	}
	return out
}

// Find returns the position of pl in this page. When the page does not have the
// character of the place, its last one stands for it, and when it does not have
// the heading, its last heading does.
func (p *page) Find(pl place) cellPos {
	total := p.charsBefore[len(p.lines)]
	if total == 0 {
		return cellPos{}
	}
	heading := min(pl.Heading, len(p.headings)-1)
	n := min(p.charsBeforeHeading(heading)+max(pl.Chars, 0), total-1)
	i := sort.Search(len(p.lines), func(i int) bool { return p.charsBefore[i+1] > n })
	if pl.Col < 0 {
		return cellPos{Line: i, Col: p.cells[i].CharCol(n - p.charsBefore[i])}
	}
	i = max(i-max(pl.Up, 0), 0)
	return p.Snap(cellPos{Line: i, Col: min(pl.Col, p.cells[i].Indent())})
}

// hasLine reports whether the page has the line i.
func (p *page) hasLine(i int) bool {
	return i >= 0 && i < len(p.lines)
}

// lineOfByte returns the line that the byte of the text at offset is of, or that
// it is the end of. The page has at least one line.
func (p *page) lineOfByte(offset int) int {
	return sort.Search(len(p.textLines), func(i int) bool { return p.textLines[i].Start > offset }) - 1
}

// charsBeforeHeading returns the number of characters before the line of the
// heading with the index, and 0 for a negative one, which is no heading.
func (p *page) charsBeforeHeading(index int) int {
	if index < 0 {
		return 0
	}
	return p.charsBefore[p.headings[index].Line]
}
