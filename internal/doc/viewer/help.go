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

	// With less room than this, in cells, what a binding does is under its keys,
	// further in, and not beside them.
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
	rows          int // How many rows list has.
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
	l.rows = len(rows)
	l.list.SetRows(rows)
	l.list.SetSize(inner, l.inView())
	l.list.Scroll(top)
}

// inView returns how many rows there is room for, and no more than there are.
func (l *helpLayer) inView() int {
	return min(l.rows, l.height-2)
}

// Key implements layer. The keys that move over the lines of a page scroll the
// help too.
func (l *helpLayer) Key(name string, _ tea.KeyPressMsg) bool {
	switch name {
	case "esc", "q", "?", "f1", "ctrl+c":
		return false
	}

	half := max(l.inView()/2, 1)
	act, _ := actionOf(name)
	switch act {
	case actDown:
		l.list.Scroll(1)
	case actUp:
		l.list.Scroll(-1)
	case actHalfDown:
		l.list.Scroll(half)
	case actHalfUp:
		l.list.Scroll(-half)
	case actPageDown:
		l.list.Page(1)
	case actPageUp:
		l.list.Page(-1)
	case actTop:
		l.list.Scroll(-l.rows)
	case actBottom:
		l.list.Scroll(l.rows)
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
	return layerView{
		Rows:   box[:min(len(box), l.height)],
		Status: helpStatus,
		Place:  l.list.Place(),
	}
}

// helpRows returns the rows of the help for a room of w cells inside the frame. A
// text that is too wide goes on in the next row, under its start.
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
		indent := column
		if w < helpColumnsWidth {
			indent = helpIndent
			for _, line := range helpWrap(keys[i], w) {
				rows = append(rows, helpRow(line, 0))
			}
		}
		for j, line := range helpWrap(b.Help, w-indent) {
			before := ""
			if j == 0 && w >= helpColumnsWidth {
				before = keys[i]
			}
			pad := strings.Repeat(" ", indent-ansi.StringWidth(before))
			rows = append(rows, helpRow(before+pad+line, 0))
		}
	}

	rows = append(rows, helpRow("", 0), helpRow("MOUSE", render.Bold))
	for _, sentence := range helpMouse {
		for _, line := range helpWrap(sentence, w) {
			rows = append(rows, helpRow(line, 0))
		}
	}
	return rows
}

// helpWrap returns the text in lines of no more than w cells, broken at its spaces
// only, so that the name of a key such as Ctrl-o stays whole, which ansi.Wordwrap
// breaks after the hyphen. Only a word that is wider than w is broken inside.
func helpWrap(text string, w int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" && ansi.StringWidth(line+" "+word) <= w {
			line += " " + word
			continue
		}
		if line != "" {
			lines = append(lines, line)
		}
		parts := strings.Split(ansi.Hardwrap(word, w, false), "\n")
		lines = append(lines, parts[:len(parts)-1]...)
		line = parts[len(parts)-1]
	}
	return append(lines, line)
}

// helpRow returns a row of the text, in the style.
func helpRow(text string, style render.Style) listRow {
	return listRow{Line: render.Line{Spans: []render.Span{{Text: text, Style: style}}}}
}
