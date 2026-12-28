package viewer

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

const (
	outlineTitle  = "Outline"
	outlineIndent = 2 // The cells that each level of heading is further in.
)

// openOutline opens the outline of the page over the window: its declaration,
// labels and headings, one of which can be chosen to jump to (section 7.5 of
// specs/docs-tui.md).
func (v *Viewer) openOutline() {
	headings := func() []pageHeading { return v.window.Page().Headings() }
	v.setLayer(newOutlineLayer(v.theme, headings, v.window.Cursor().Line, v.jump))
}

// outlineLayer is the overlay of the outline: a row for each heading of the
// page, in a frame that is as high as they are, up to the room (section 7.5 of
// specs/docs-tui.md). Headings of level 1 that follow one another are the
// declaration of one thing, such as the signatures of a function, and have one
// row, that of the first.
type outlineLayer struct {
	theme *theme
	// headings gives those of the page as it is laid out now, since their lines
	// change when the screen takes another width. Their order does not.
	headings func() []pageHeading
	jump     func(line int)

	list          *rowList
	indexes       []int // For each row of list, the index of its heading in headings.
	width, height int   // The room, the frame included.
}

// newOutlineLayer returns the outline of the headings, which t paints, with the
// row selected of the last one at or above cursorLine. jump takes the line of
// the heading that is chosen. It has no room until Resize.
func newOutlineLayer(
	t *theme,
	headings func() []pageHeading,
	cursorLine int,
	jump func(line int),
) *outlineLayer {
	o := &outlineLayer{theme: t, headings: headings, jump: jump, list: newRowList(t)}

	var rows []listRow
	selected, level := 0, 0
	for i, h := range headings() {
		if h.Level != 1 || level != 1 {
			indent := strings.Repeat(" ", outlineIndent*(h.Level-1))
			rows = append(rows, listRow{Line: chromeLine(indent + h.Text), Selectable: true})
			o.indexes = append(o.indexes, i)
		}
		level = h.Level
		if h.Line <= cursorLine {
			selected = len(rows) - 1
		}
	}
	o.list.SetRows(rows)
	o.list.Select(selected)
	return o
}

// Resize implements layer.
func (o *outlineLayer) Resize(w, h int) {
	o.width, o.height = w, h
	// The sides of the frame and the space inside each take four cells.
	o.list.SetSize(w-4, min(len(o.indexes), h-2))
}

// Key implements layer.
func (o *outlineLayer) Key(name string, _ tea.KeyPressMsg) bool {
	switch name {
	case "k", "up", "ctrl+p":
		o.list.Move(-1)
	case "j", "down", "ctrl+n":
		o.list.Move(1)
	case "pgup":
		o.list.Page(-1)
	case "pgdown":
		o.list.Page(1)
	case "enter":
		i := o.list.Selected()
		if i < 0 {
			return true
		}
		o.choose(i)
		return false
	case "esc", "q", "o", "ctrl+c":
		return false
	}
	return true
}

// Paste implements layer. The outline takes no text.
func (o *outlineLayer) Paste(string) {}

// Click implements layer. A click on the frame does nothing.
func (o *outlineLayer) Click(x, y int) bool {
	// Two cells at each side are of the frame, and one row above the list.
	if x < 2 || x >= o.width-2 {
		return true
	}
	i := o.list.RowAt(y - 1)
	if i < 0 {
		return true
	}
	o.choose(i)
	return false
}

// Wheel implements layer.
func (o *outlineLayer) Wheel(rows int) {
	o.list.Scroll(rows)
}

// Cancel implements layer. The outline changes nothing that would be put back.
func (o *outlineLayer) Cancel() {}

// View implements layer. The keys that the status line names are those of the
// search of the documentation.
func (o *outlineLayer) View() layerView {
	box := o.theme.DrawBox(outlineTitle, o.list.Draw(), o.width)
	return layerView{
		Rows:   box[:min(len(box), o.height)],
		Status: searchStatus,
		Place:  o.list.Place(),
	}
}

// choose jumps to the heading of the row i.
func (o *outlineLayer) choose(i int) {
	o.jump(o.headings()[o.indexes[i]].Line)
}
