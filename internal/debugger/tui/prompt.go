package tui

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// InputState is what the keys do (spec 16.3).
type InputState int

const (
	// InputNormal: the keys go to the key parser, which makes actions of them: the root model
	// carries out the global ones, and the focused pane gets the others.
	InputNormal InputState = iota

	// InputCommand: the console prompt has the focus. The keys edit the line, Enter runs it and the
	// state stays, Esc leaves; the function keys keep their global meaning, and so does Ctrl-C.
	InputCommand

	// InputPrompt: a pane asked for a one-shot prompt on the console line (search, edit a value, a
	// new watch expression, a line for the stdin of the debuggee). The keys edit the line, Enter
	// hands the text to the pane, and Enter and Esc both return to InputNormal.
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

// promptLine is the console line, which the root model owns: a label and the text typed after it,
// edited by a text input that has no cursor of its own (the terminal's cursor is put on it by
// App.View).
type promptLine struct {
	in     textinput.Model
	label  string
	submit func(text string) tea.Cmd // Of a one-shot prompt; nil for the Command state.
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
func (l *promptLine) reset(label, text string, submit func(string) tea.Cmd) {
	l.label, l.submit = label, submit
	l.in.SetValue(text)
	l.in.CursorEnd()
}

// setWidth gives the width that is left for the text, after the label.
func (l *promptLine) setWidth(w int) {
	l.in.SetWidth(max(w-1, 1)) // The width of the text input does not count the cell of the cursor.
}

func (l *promptLine) value() string { return l.in.Value() }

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
