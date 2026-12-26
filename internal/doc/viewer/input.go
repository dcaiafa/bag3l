package viewer

import (
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// lineBreaks makes a pasted text one line.
var lineBreaks = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ")

// lineInput is a line of text to edit, which the two searches are typed in (design 7.3 and 7.4).
// The terminal's cursor is meant to be put at CursorX: the line draws none.
//
// The text input of bubbles only edits the text, and lineInput scrolls and draws it. The window of
// the text input is not remade when its width changes, and it can be wider than the input after an
// edit inside a line that has wide characters.
type lineInput struct {
	in     textinput.Model // Has no width, and therefore no window of its own.
	width  int             // In cells, the one of the cursor included.
	offset int             // The first character that is drawn, as chars counts them.
}

// inputChar is a character of a line as a terminal draws it: a grapheme cluster.
type inputChar struct {
	Text  string
	Width int // In cells.
}

// newLineInput returns an empty line. It draws nothing until it is given a width.
func newLineInput() *lineInput {
	in := textinput.New()
	in.Prompt = ""
	in.SetVirtualCursor(false)
	// Pasting from the clipboard starts a program. What the terminal pastes comes in by Paste.
	in.KeyMap.Paste.Unbind()
	in.Focus()
	return &lineInput{in: in}
}

// Value returns the text.
func (l *lineInput) Value() string {
	return l.in.Value()
}

// SetValue replaces the text, and puts the cursor at its end.
func (l *lineInput) SetValue(text string) {
	l.in.SetValue(text)
	l.in.CursorEnd()
	l.scroll()
}

// SetWidth gives the line w cells, the one of the cursor included.
func (l *lineInput) SetWidth(w int) {
	l.width = max(w, 0)
	l.scroll()
}

// Key edits the line as the key says.
func (l *lineInput) Key(msg tea.KeyPressMsg) {
	l.update(msg)
}

// Paste puts the text in at the cursor, with each line break and tab made a space.
func (l *lineInput) Paste(text string) {
	l.update(tea.PasteMsg{Content: lineBreaks.Replace(text)})
}

// Draw returns the part of the line that is in view, with no style, filled with spaces to the
// width of the line.
func (l *lineInput) Draw() string {
	// ansi.Truncate is not used, since it can return more cells than it is given: to it an ASCII
	// character that a variation selector widens takes one cell, and to ansi.StringWidth two.
	chars, _ := l.chars()
	var shown strings.Builder
	cells := 0
	for _, c := range chars[l.offset:] {
		if cells+c.Width > l.width {
			break
		}
		shown.WriteString(c.Text)
		cells += c.Width
	}
	shown.WriteString(strings.Repeat(" ", l.width-cells))
	return shown.String()
}

// CursorX returns the cell of the cursor in what Draw returns.
func (l *lineInput) CursorX() int {
	chars, cursor := l.chars()
	x := 0
	for _, c := range chars[l.offset:cursor] {
		x += c.Width
	}
	return x
}

// update hands a message to the text input. The command that it returns is dropped, since a line
// that has no cursor of its own and does not read the clipboard needs none.
func (l *lineInput) update(msg tea.Msg) {
	l.in, _ = l.in.Update(msg)
	l.scroll()
}

// chars returns the characters of the line, and the index of the one that the cursor is on, which
// is their number when the cursor is at the end. The text input moves by runes, so its cursor can
// be inside a character.
func (l *lineInput) chars() (chars []inputChar, cursor int) {
	rest := l.in.Value()
	runes := 0
	for rest != "" {
		text, width := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
		rest = rest[len(text):]
		runes += utf8.RuneCountInString(text)
		if runes <= l.in.Position() {
			cursor++
		}
		chars = append(chars, inputChar{Text: text, Width: width})
	}
	return chars, cursor
}

// scroll moves the window as little as keeps the character under the cursor in it, and leaves no
// cell unused at its end while text is out of view at its start.
func (l *lineInput) scroll() {
	chars, cursor := l.chars()

	// The cursor takes one cell after the last character.
	under := 1
	if cursor < len(chars) {
		under = max(chars[cursor].Width, 1)
	}

	l.offset = max(min(l.offset, cursor, l.fit(chars, 1)), l.fit(chars[:cursor], under))
}

// fit returns where the longest end of chars starts that leaves free cells of the line unused.
func (l *lineInput) fit(chars []inputChar, free int) int {
	start, cells := len(chars), free
	for start > 0 && cells+chars[start-1].Width <= l.width {
		start--
		cells += chars[start].Width
	}
	return start
}
