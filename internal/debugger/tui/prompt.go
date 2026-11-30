package tui

import (
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// InputState is what the keys do (spec 16.3).
type InputState int

const (
	// InputNormal: the keys go to the key parser, which makes actions of them: the root model
	// carries out the global ones, and the focused pane gets the others.
	InputNormal InputState = iota

	// InputCommand: the console prompt has the focus. The keys edit the line, Enter runs it and the
	// state stays, Esc leaves; the function keys keep their global meaning, and so does Ctrl-C,
	// which pauses (spec 16.3 has no other pause while the user types). Up, Down, Ctrl-r and Tab
	// are the Console pane's, if it takes them (LineHandler).
	InputCommand

	// InputPrompt: a pane asked for a one-shot prompt on the console line (search, edit a value, a
	// new watch expression, a line for the stdin of the debuggee). The keys edit the line, Enter
	// hands the text to the pane, and Enter and Esc both return to InputNormal. The function keys do
	// nothing in it (spec 16.3 gives them their meaning in the Command state), and Ctrl-C is Esc.
	InputPrompt
)

func (s InputState) String() string {
	switch s {
	case InputNormal:
		return "normal"
	case InputCommand:
		return "command"
	case InputPrompt:
		return "prompt"
	}
	return "InputState(?)"
}

// promptHooks are what a one-shot prompt calls back (see PromptMsg): the Command state has none.
type promptHooks struct {
	submit func(text string) tea.Cmd
	cancel func() tea.Cmd
	change func(text string) tea.Cmd
}

// promptLine is the console line, which the root model owns: a label and the text typed after it,
// edited by a text input that has no cursor of its own (the terminal's cursor is put on it by
// App.View).
type promptLine struct {
	in    textinput.Model
	label string // As the prompt asked for it.
	shown string // As it is drawn: the label, cut if it is too long for the line (fit).
	hooks promptHooks
}

func newPromptLine() *promptLine {
	in := textinput.New()
	in.Prompt = ""
	in.SetVirtualCursor(false)
	in.SetStyles(textinput.Styles{Cursor: textinput.CursorStyle{Shape: tea.CursorBlock, Blink: true}})
	in.Focus()
	return &promptLine{in: in}
}

// reset starts a line with the label and the text, which the cursor is at the end of.
func (l *promptLine) reset(label, text string, hooks promptHooks) {
	l.label, l.shown, l.hooks = label, label, hooks
	l.in.SetValue(text)
	l.in.CursorEnd()
}

// fit gives the line the w cells that it has after the space that comes before the label: the label
// is cut, with an ellipsis, to at most half of them, and the text has what is left. A line that has
// no room (w is not positive: the console is not on the screen) keeps its label whole.
func (l *promptLine) fit(w int) {
	l.shown = l.label
	if w <= 0 {
		return
	}
	l.shown = ansi.Truncate(l.label, max(w/2, 1), "…")
	l.setWidth(w - ansi.StringWidth(l.shown))
}

// setWidth gives the width that is left for the text, after the label.
func (l *promptLine) setWidth(w int) {
	l.in.SetWidth(max(w-1, 1)) // The width of the text input does not count the cell of the cursor.
}

func (l *promptLine) value() string { return l.in.Value() }

// cursorByte returns where the cursor is as a byte offset into the text: the text input counts
// in runes.
func (l *promptLine) cursorByte() int {
	text := []rune(l.in.Value())
	return len(string(text[:min(max(l.in.Position(), 0), len(text))]))
}

// setText replaces the text with text, and puts the cursor at the byte offset cursor, which is
// clamped to the text and moved back to the start of a character. The text is made safe as the
// text of the debuggee is: the cursor stays after the same characters.
func (l *promptLine) setText(text string, cursor int) {
	cursor = min(max(cursor, 0), len(text))
	for cursor > 0 && cursor < len(text) && !utf8.RuneStart(text[cursor]) {
		cursor--
	}
	before := SanitizeText(text[:cursor])
	l.in.SetValue(SanitizeText(text))
	l.in.SetCursor(utf8.RuneCountInString(before))
}

func (l *promptLine) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	l.in, cmd = l.in.Update(msg)
	return cmd
}

// view returns the text as it is drawn, after the label.
func (l *promptLine) view() string { return l.in.View() }

// cursorX returns the column of the cursor, counted from the start of the text.
func (l *promptLine) cursorX() int {
	c := l.in.Cursor()
	if c == nil {
		return 0
	}
	return c.Position.X
}
