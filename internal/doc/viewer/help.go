package viewer

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc/render"
)

const (
	helpTitle  = "Help"
	helpStatus = "↑↓ scroll   Esc close"

	// With less room than this, in cells, a binding takes two rows: its keys,
	// and then what it does, further in.
	helpColumnsWidth = 60
	helpColumnGap    = 3 // Between the widest keys and what they do.
	helpIndent       = 4
)

// helpMouse is what the help says of the mouse (section 6.3 of
// specs/docs-tui.md).
var helpMouse = []string{
	"Click a link to follow it, and the header to go back, forward or up.",
	"Hold Shift (Option in iTerm2) to select text.",
}

// openHelp opens the help over the window: the keys of a page, made from their
// bindings so that the two cannot differ, and what the mouse does (sections 6.3
// and 6.4 of specs/docs-tui.md).
func (v *Viewer) openHelp() {
	v.setLayer(newHelpLayer(v.theme))
}

// helpLayer is the help as it is open: rows that can only be scrolled, in a
// frame that is as high as they are, up to the room.
type helpLayer struct {
	theme         *theme
	list          *rowList
	width, height int // The room, the frame included.
}

// newHelpLayer returns the help, which t paints. It has no rows until it is
// given its room.
func newHelpLayer(t *theme) *helpLayer {
	return &helpLayer{theme: t, list: newRowList(t)}
}

// Resize implements layer. The rows are laid out again for the width, and the
// first one in view stays the same number of rows down.
func (l *helpLayer) Resize(w, h int) {
	l.width, l.height = w, h
	inner := w - 4 // The sides of the frame and the space inside each.
	rows := helpRows(inner)
	top := l.list.RowAt(0) // -1 before there are rows, which Scroll takes as 0.
	l.list.SetRows(rows)
	l.list.SetSize(inner, min(len(rows), h-2))
	l.list.Scroll(top)
}

// Key implements layer.
func (l *helpLayer) Key(name string, _ tea.KeyPressMsg) bool {
	switch name {
	case "esc", "q", "?", "f1", "ctrl+c":
		return false
	case "j", "down":
		l.list.Move(1)
	case "k", "up":
		l.list.Move(-1)
	case "space", "pgdown":
		l.list.Page(1)
	case "pgup":
		l.list.Page(-1)
	}
	return true
}

// Paste implements layer. The help takes no text.
func (l *helpLayer) Paste(string) {}

// Click implements layer. There is nothing to choose.
func (l *helpLayer) Click(int, int) bool {
	return true
}

// Wheel implements layer.
func (l *helpLayer) Wheel(rows int) {
	l.list.Scroll(rows)
}

// Cancel implements layer. The help changes nothing that would be put back.
func (l *helpLayer) Cancel() {}

// View implements layer.
func (l *helpLayer) View() layerView {
	box := l.theme.DrawBox(helpTitle, l.list.Draw(), l.width)
	return layerView{Rows: box[:min(len(box), l.height)], Status: helpStatus}
}

// helpRows returns the rows of the help for a room of w cells inside the frame.
func helpRows(w int) []listRow {
	keys := make([]string, len(bindings))
	column := 0
	for i, b := range bindings {
		labels := make([]string, len(b.Keys))
		for j, key := range b.Keys {
			labels[j] = keyLabel(key)
		}
		keys[i] = strings.Join(labels, " ")
		column = max(column, ansi.StringWidth(keys[i])+helpColumnGap)
	}

	var rows []listRow
	for i, b := range bindings {
		if w < helpColumnsWidth {
			indent := strings.Repeat(" ", helpIndent)
			rows = append(rows, helpRow(keys[i], 0), helpRow(indent+b.Help, 0))
			continue
		}
		pad := strings.Repeat(" ", column-ansi.StringWidth(keys[i]))
		rows = append(rows, helpRow(keys[i]+pad+b.Help, 0))
	}

	rows = append(rows, helpRow("", 0), helpRow("MOUSE", render.Bold))
	for _, sentence := range helpMouse {
		for _, line := range strings.Split(ansi.Wordwrap(sentence, w, ""), "\n") {
			rows = append(rows, helpRow(line, 0))
		}
	}
	return rows
}

// helpRow returns a row of the text, in the style.
func helpRow(text string, style render.Style) listRow {
	return listRow{Line: render.Line{Spans: []render.Span{{Text: text, Style: style}}}}
}
