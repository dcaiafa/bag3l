package viewer

import (
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/render"
)

// listEllipsis ends what is cut because it is too wide. It is one cell wide.
const listEllipsis = "…"

// listRow is one row of a list. A row that cannot be selected, such as a label
// or a blank row, is only there to be read.
type listRow struct {
	Line       render.Line
	Selectable bool
}

// rowList is a list of rows in a room of w by h cells, with one of them selected
// and a scroll: what an overlay chooses from (sections 7.4 and 7.5 of
// specs/docs-tui.md). Only a row that can be selected ever is, and the view never
// goes past the last row of a list that is longer than it. A change of the
// selection scrolls the least that shows it, but for the first row that can be
// selected, which takes the view to the top, or as near to it as the selection
// allows, so that what is above that row can be read.
type rowList struct {
	theme *theme
	rows  []listRow
	w, h  int
	// selected is the index of the selected row, and -1 when no row can be.
	selected int
	top      int // The first row in view.
}

// newRowList returns a list with no rows and no room, which t paints.
func newRowList(t *theme) *rowList {
	return &rowList{theme: t, selected: -1}
}

// SetRows replaces the rows. It selects the first that can be, and goes to the
// top, or as near to it as that row allows.
func (l *rowList) SetRows(rows []listRow) {
	l.rows = slices.Clone(rows)
	l.selected = l.next(-1, 1)
	l.top = 0
	l.reveal()
}

// SetSize changes the room of the list, and keeps the selection in view. A
// negative size is taken as 0.
func (l *rowList) SetSize(w, h int) {
	l.w, l.h = max(w, 0), max(h, 0)
	l.reveal()
}

// Selected returns the index of the selected row, and -1 when no row can be
// selected.
func (l *rowList) Selected() int {
	return l.selected
}

// Select selects the row i. It does nothing when there is no such row, or when it
// cannot be selected.
func (l *rowList) Select(i int) {
	if i < 0 || i >= len(l.rows) || !l.rows[i].Selectable {
		return
	}
	l.selected = i
	l.reveal()
}

// Move moves the selection by n rows that can be selected, up when negative,
// stops at the last and the first of them, and brings it into view. When no row
// can be selected it scrolls by n rows.
func (l *rowList) Move(n int) {
	if l.selected < 0 {
		l.Scroll(n)
		return
	}
	dir := 1
	if n < 0 {
		dir = -1
	}
	for ; n != 0; n -= dir {
		i := l.next(l.selected, dir)
		if i < 0 {
			break
		}
		l.selected = i
	}
	l.reveal()
}

// Page selects the farthest row that can be selected and is no more than the
// height of the list away, down when dir is 1 and up when it is -1, or the next
// one when all are farther. When no row can be selected it scrolls by the height.
func (l *rowList) Page(dir int) {
	if l.selected < 0 {
		l.Scroll(dir * l.h)
		return
	}
	to := l.selected
	for i := l.next(to, dir); i >= 0; i = l.next(i, dir) {
		if to != l.selected && (i-l.selected)*dir > l.h {
			break
		}
		to = i
	}
	l.selected = to
	l.reveal()
}

// Scroll moves the view by n rows, up when negative. The selection stays, in view
// or not.
func (l *rowList) Scroll(n int) {
	l.top = l.clampTop(l.top + n)
}

// Place returns where the view is in the rows, as scrollPlace says it.
func (l *rowList) Place() string {
	return scrollPlace(l.top, l.maxTop())
}

// RowAt returns the index of the row that is drawn at y, counted from the top of
// the list, and -1 when there is none.
func (l *rowList) RowAt(y int) int {
	if y < 0 || y >= l.h || l.top+y >= len(l.rows) {
		return -1
	}
	return l.top + y
}

// Draw returns the rows in view, with their looks: as many as the height of the
// list, each as wide as it, blank after the last row. A row that is too wide ends
// in an ellipsis, and the selected one is in reverse video.
func (l *rowList) Draw() []string {
	out := make([]string, l.h)
	for y := range out {
		var line render.Line
		selected := false
		i := l.RowAt(y)
		if i >= 0 {
			line = listCutLine(l.rows[i].Line, l.w)
			selected = i == l.selected
		}
		out[y] = l.theme.DrawLine(line, lineOptions{Width: l.w, Selected: selected})
	}
	return out
}

// next returns the first row after i, going by dir, that can be selected, and -1
// when there is none.
func (l *rowList) next(i, dir int) int {
	for i += dir; i >= 0 && i < len(l.rows); i += dir {
		if l.rows[i].Selectable {
			return i
		}
	}
	return -1
}

// reveal scrolls as a change of the selection or of the height asks for.
func (l *rowList) reveal() {
	top := l.top
	// A list with no height has nowhere to show the selection, and keeps its place
	// for when it has one.
	if l.selected >= 0 && l.h > 0 {
		if l.selected == l.next(-1, 1) {
			top = 0
		}
		top = max(min(top, l.selected), l.selected-l.h+1)
	}
	l.top = l.clampTop(top)
}

// clampTop returns the first row in view nearest to top that the list allows.
func (l *rowList) clampTop(top int) int {
	return min(max(top, 0), l.maxTop())
}

// maxTop returns the first row in view when the list is scrolled to its end.
func (l *rowList) maxTop() int {
	return max(0, len(l.rows)-l.h)
}

// listCutLine returns l as it is when it has no more than w cells. Otherwise it
// returns as much of l as leaves a cell for the ellipsis that ends it, which has
// the style of what is before it and is of no link. A character is kept whole, so
// the result can be narrower than w.
func listCutLine(l render.Line, w int) render.Line {
	// Not ansi.Truncate, which can return more cells than it is given.
	all := glyphs(l)
	if len(all) == 0 || all[len(all)-1].Col+all[len(all)-1].Width <= w {
		return l
	}
	var spans []render.Span
	span := -1
	for _, g := range all {
		if g.Col+g.Width > w-1 {
			break
		}
		if g.Span != span {
			span = g.Span
			s := l.Spans[span]
			s.Text = ""
			spans = append(spans, s)
		}
		spans[len(spans)-1].Text += g.Text
	}
	ellipsis := render.Span{Text: listEllipsis}
	if len(spans) > 0 {
		ellipsis.Style = spans[len(spans)-1].Style
	}
	return render.Line{Spans: append(spans, ellipsis)}
}

// DrawBox returns rows in the frame of an overlay, w cells wide, with title in
// its top edge (the second picture of section 1 of specs/docs-tui.md). Each of
// the rows has to be w-4 cells wide, and is taken as it is. The result has an
// edge above them and one below, and each of its rows is w cells wide. It is nil
// when w is less than the 4 cells that the sides take.
func (t *theme) DrawBox(title string, rows []string, w int) []string {
	if w < 4 {
		return nil
	}
	dim := t.Paint(look{Style: render.Dim})

	heading := render.Line{Spans: []render.Span{{Text: title, Style: render.Bold}}}
	width := min(newPageLine(heading).Width(), w-4)
	top := dim.Apply("┌")
	taken := 0 // The cells of the title and the space on each side of it.
	if width > 0 {
		top += " " + t.DrawLine(listCutLine(heading, width), lineOptions{Width: width}) + " "
		taken = width + 2
	}
	top += dim.Apply(strings.Repeat("─", w-2-taken) + "┐")

	side := dim.Apply("│")
	out := make([]string, 0, len(rows)+2)
	out = append(out, top)
	for _, row := range rows {
		out = append(out, side+" "+row+" "+side)
	}
	return append(out, dim.Apply("└"+strings.Repeat("─", w-2)+"┘"))
}
