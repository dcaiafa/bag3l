package tui

import (
	"strconv"
	"strings"
)

// This file is what the Source pane draws: the gutter, the line that says why there is no text, and the
// window of the Scroller under it.

// gutterWidth returns the width of the gutter of the file that is shown: a space, the mark, a space, the
// number and two spaces. It is 0 if there is no file.
func (p *SourcePane) gutterWidth() int {
	if p.file == nil {
		return 0
	}
	return p.file.NumWidth() + 5
}

// hasHead reports whether the first row of the pane is a line of its own: the one that says that the
// selected frame has no source, or, when there is no file, why.
func (p *SourcePane) hasHead() bool { return p.file == nil || p.noSource }

// headRows returns how many rows the head takes: the window of the Scroller has the others.
func (p *SourcePane) headRows() int {
	if p.hasHead() {
		return 1
	}
	return 0
}

// layout gives the window of the Scroller the rows that the head leaves it. It is called whenever the
// size, the file or the frame may have changed.
func (p *SourcePane) layout() {
	p.sc.SetSize(p.w, max(p.h-p.headRows(), 0))
}

// head returns the line that is the first row when there is one: what is said of the selected frame if it
// has no source, which is what the spec shows ("no source: native function map"), and else why no file
// is shown.
func (p *SourcePane) head() string {
	th := p.env.Theme()
	switch {
	case p.noSource && p.native:
		return th.Dim.Apply("no source: native function ") + th.Bold.Apply(SanitizeText(p.frameName))
	case p.noSource:
		return th.Dim.Apply("no source: ") + th.Bold.Apply(SanitizeText(p.frameName))
	case p.failed != "":
		return th.Error.Apply("cannot read " + p.want.Title + ": " + p.failed)
	case len(p.loading) > 0:
		return th.Dim.Apply("loading " + p.want.Title)
	}
	return th.Dim.Apply("no source to show")
}

// View draws the content: the head if there is one, and the rows of the file.
func (p *SourcePane) View() string {
	if p.w <= 0 || p.h <= 0 {
		return ""
	}
	if p.picker != nil && !p.picker.Ended() {
		return p.pickerView()
	}
	if !p.hasHead() {
		return p.sc.View()
	}
	head := fitLine(p.head(), p.w)
	body := p.sc.View()
	if body == "" {
		return head
	}
	return head + "\n" + body
}

// row draws row i of the file for the Scroller: the gutter, the code, and the inline values at the end of it.
func (p *SourcePane) row(i, w int) string {
	if p.file == nil || i < 0 || i >= p.file.Len() {
		return ""
	}
	return p.gutter(i) + p.file.Code(i, p.marks.Inline(i+1)) + p.inlineSuffix(i, w)
}

// text returns the text of row i for the search: the code as it is drawn, with no gutter.
func (p *SourcePane) text(i int) string {
	if p.file == nil || i < 0 || i >= p.file.Len() {
		return ""
	}
	return p.file.Text(i, p.marks.Inline(i+1))
}

// gutter draws the gutter of row i. The mark has the cell after the first space. A line that has a
// breakpoint and also an arrow, the execution point or the selected frame, has the arrow there, and the
// breakpoint takes the first space.
func (p *SourcePane) gutter(i int) string {
	th, line, path := p.env.Theme(), i+1, p.file.Path()
	var arrow string
	switch {
	case p.top.LineIn(path) == line:
		arrow = th.Accent.Apply("▶")
	case p.sel.LineIn(path) == line:
		arrow = th.Accent.Apply("▷")
	}
	state := p.marks.State(line)
	glyph, paint := sourceGlyph(th, state)
	left, mark := " ", paint.Apply(glyph)
	if arrow != "" {
		mark = arrow
		if state != 0 {
			left = paint.Apply(glyph)
		}
	}
	num := strconv.Itoa(line)
	num = strings.Repeat(" ", max(p.file.NumWidth()-len(num), 0)) + num
	return left + mark + " " + th.Dim.Apply(num) + "  "
}

// rowAt returns the row of the file that line y of the pane shows, and false if it shows none.
func (p *SourcePane) rowAt(y int) (int, bool) {
	lo, hi := p.sc.Visible()
	row := lo + y - p.headRows()
	return row, y >= p.headRows() && row < hi
}
