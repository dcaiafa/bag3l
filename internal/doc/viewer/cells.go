package viewer

import (
	"sort"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc/render"
)

// tabText is what a tab is drawn as (section 9.1 of specs/docs-tui.md). A tab
// written as it is would move the cursor of the terminal by more than the cells
// that the viewer counts for it.
const tabText = "    "

// cellPos is a cell of a page: a line, counted from 0, and a column of display
// cells in it.
type cellPos struct{ Line, Col int }

// Before reports whether a comes before b in the order that a page is read.
func (a cellPos) Before(b cellPos) bool {
	if a.Line != b.Line {
		return a.Line < b.Line
	}
	return a.Col < b.Col
}

// cellRange is a run of cells of one line: those from the column From up to the
// column To, which is not one of them.
type cellRange struct{ Line, From, To int }

// glyph is a character as it is drawn.
type glyph struct {
	Text       string // A tab is four spaces.
	Col, Width int
	Start      int // The byte of the text of the line where it starts.
	Span       int // The index in Line.Spans.
}

// Blank reports whether the glyph is white space.
func (g glyph) Blank() bool {
	return strings.TrimSpace(g.Text) == ""
}

// glyphs returns the characters of l, in order. Their columns start at 0 and
// each is past the one before it: a cluster that takes no cell, such as a
// combining accent on its own, is part of the glyph before it, or of the one
// after it when it starts the line.
func glyphs(l render.Line) []glyph {
	var out []glyph
	var pending string // The clusters of no width that have no glyph before them.
	col, at := 0, 0
	for i, span := range l.Spans {
		rest := span.Text
		for rest != "" {
			cluster, width := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
			rest = rest[len(cluster):]
			start := at
			at += len(cluster)

			text := cluster
			// A tab has no width of its own, so it is told apart before the clusters
			// that have none.
			if cluster == "\t" {
				text, width = tabText, len(tabText)
			}
			if width == 0 {
				if len(out) > 0 {
					out[len(out)-1].Text += text
				} else {
					pending += text
				}
				continue
			}
			out = append(out, glyph{
				Text:  pending + text,
				Col:   col,
				Width: width,
				Start: start - len(pending),
				Span:  i,
			})
			pending = ""
			col += width
		}
	}
	return out
}

// lineText returns the text of l, without its styles.
func lineText(l render.Line) string {
	var b strings.Builder
	for _, s := range l.Spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

// pageLine is the cells of one line of a page. Its characters are the glyphs
// that a place counts: those that are not white space. A line with no
// characters has no text, and neither does the rule of a table, whose "-" are as
// many as the columns of the table are wide at one width.
type pageLine struct {
	glyphs []glyph
	indent int
	chars  int
}

// newPageLine returns the cells of l.
func newPageLine(l render.Line) pageLine {
	line := pageLine{glyphs: glyphs(l)}
	// The dashes of an example, and one that wrapping left alone on a line, are the
	// same at every width.
	rule := l.Code == nil && !l.Continued
	for _, g := range line.glyphs {
		if g.Blank() {
			continue
		}
		if line.chars == 0 {
			line.indent = g.Col
		}
		rule = rule && g.Text == "-"
		line.chars++
	}
	if rule {
		line.chars = 0
	}
	return line
}

// Glyphs returns the glyphs of the line. They are the line's own, and the caller
// must not change them.
func (l pageLine) Glyphs() []glyph {
	return l.glyphs
}

// Width returns the number of cells of the line.
func (l pageLine) Width() int {
	if len(l.glyphs) == 0 {
		return 0
	}
	last := l.glyphs[len(l.glyphs)-1]
	return last.Col + last.Width
}

// Indent returns the column of the first cell that is not blank, and 0 when
// every cell is.
func (l pageLine) Indent() int {
	return l.indent
}

// Chars returns the number of characters of the line, which is 0 when the line
// has no text.
func (l pageLine) Chars() int {
	return l.chars
}

// CharsBefore returns the number of characters of the line that start before the
// column col.
func (l pageLine) CharsBefore(col int) int {
	if l.chars == 0 {
		return 0
	}
	n := 0
	for _, g := range l.glyphs {
		if g.Col < col && !g.Blank() {
			n++
		}
	}
	return n
}

// CharCol returns the column of the character number n of the line, counted from
// 0, and 0 when the line has no such character.
func (l pageLine) CharCol(n int) int {
	for _, g := range l.glyphs {
		if g.Blank() {
			continue
		}
		if n == 0 {
			return g.Col
		}
		n--
	}
	return 0
}

// GlyphAtCol returns the glyph that covers the column col. It returns false for
// a column outside the line.
func (l pageLine) GlyphAtCol(col int) (glyph, bool) {
	if col < 0 || col >= l.Width() {
		return glyph{}, false
	}
	i := sort.Search(len(l.glyphs), func(i int) bool { return l.glyphs[i].Col > col })
	return l.glyphs[i-1], true
}

// GlyphAtByte returns the last glyph that starts at or before the byte b of the
// text of the line. It returns false when there is none.
func (l pageLine) GlyphAtByte(b int) (glyph, bool) {
	i := sort.Search(len(l.glyphs), func(i int) bool { return l.glyphs[i].Start > b })
	if i == 0 {
		return glyph{}, false
	}
	return l.glyphs[i-1], true
}
