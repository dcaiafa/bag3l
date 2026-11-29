package tui

import (
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

// This file is the status bar (spec 16.2): at the left the run state and the reason of the stop,
// the selected coroutine, the location, the mode and the connection; at the right the keys typed
// so far, or a message, or the hint of the focused pane, and then how to get help ("F1 help"). It
// reads the session when it is drawn, so it is right whatever notifications were missed. When the
// row is short the left is cut to make room for the right, which is what the user has just asked
// for or been told: the text of the debuggee that makes the left long (the message of an error)
// must not hide it.

// minStatusLeft is how many cells of the left of the status bar (the run state, to begin with)
// are kept when the right side needs the room.
const minStatusLeft = 16

// statusLine returns the status bar for a content area w cells wide: the question that is asked,
// if one is, or the state of the session.
func (a *App) statusLine(w int) string {
	if a.confirm != nil {
		return a.confirmLine(w)
	}
	state, paint := a.runState()
	segments := []string{paint.Apply(state)}
	st := a.session.State()
	if st.Kind == client.StateStopped {
		for _, s := range []string{a.coroutineText(), a.frameText()} {
			if s != "" {
				segments = append(segments, s)
			}
		}
	}
	segments = append(segments, a.session.Mode().String(), a.connectionText())
	left := " " + strings.Join(segments, a.theme.Dim.Apply(" │ "))

	// What is at the right: the keys typed so far, or a message, or the hint of the pane; and at
	// the far right how to get help. The hint of the help is the first to go when the row is short,
	// and then the left is cut, down to minStatusLeft cells, for the message; a message that is
	// longer than what that leaves is cut too.
	leftW := ansi.StringWidth(left)
	fits := func(right string) bool { return leftW+ansi.StringWidth(right) < w }
	text, paint := a.statusRight()
	hint := a.theme.Dim.Apply(a.helpHint)
	right := ""
	switch {
	case text != "":
		right = paint.Apply(text) + " "
		if a.helpHint != "" && fits(paint.Apply(text)+"  "+hint+" ") {
			right = paint.Apply(text) + "  " + hint + " "
		}
		if !fits(right) {
			room := w - min(leftW, minStatusLeft) - 2 // For the text, after a space and before another.
			right = ""
			if room > 0 {
				right = paint.Apply(ansi.Truncate(text, room, "…")) + " "
			}
		}
	case a.helpHint != "" && fits(hint+" "):
		right = hint + " "
	}
	rightW := ansi.StringWidth(right)
	switch {
	case rightW == 0:
		left = ansi.Truncate(left, w, "…")
	case !fits(right):
		left = ansi.Truncate(left, max(w-rightW-1, 0), "…")
	}
	gap := max(w-ansi.StringWidth(left)-rightW, 0)
	return left + strings.Repeat(" ", gap) + right
}

// confirmLine returns the status bar while a question is asked: the question, cut if it is long,
// and what answers it, which is never the part that is cut.
func (a *App) confirmLine(w int) string {
	const answer = " (y/n) "
	question := ansi.Truncate(" "+SanitizeText(a.confirm.question), max(w-ansi.StringWidth(answer), 0), "…")
	return ansi.Truncate(a.theme.Reverse.Apply(question+answer), w, "")
}

// runState returns the run state and the reason of the stop in words, with the paint that it is
// drawn in: "RUNNING", "STOPPED breakpoint 2", "EXITED 1". The words say it all: the color only
// helps.
func (a *App) runState() (string, Paint) {
	st := a.session.State()
	switch st.Kind {
	case client.StateNotStarted:
		return "NOT STARTED", a.theme.Dim
	case client.StateRunning:
		return "RUNNING", a.theme.Success
	case client.StateStopped:
		return "STOPPED " + stopText(sanitizeStop(st.Stop)), a.theme.Warning
	case client.StateExited:
		return "EXITED " + strconv.Itoa(st.ExitCode), a.theme.Dim
	}
	return "DISCONNECTED", a.theme.Error
}

// stopText says why the program stopped, from a stop whose text is sanitized already: the reason
// and the breakpoints that were hit, or the error, or what a watchpoint changed.
func stopText(s client.StopInfo) string {
	switch s.Reason {
	case "":
		return "stop"
	case "exception":
		kind, message := s.Description, s.Text
		if s.Exception != nil && s.Exception.Message != "" {
			message = s.Exception.Message
		}
		if kind == "" {
			kind = "error"
		}
		if message == "" {
			return kind
		}
		return kind + ": " + message
	case "data breakpoint":
		if len(s.Changes) == 0 {
			return "watch" + idsText(s.Breakpoints)
		}
		c := s.Changes[0]
		text := fmt.Sprintf("watch %d: %s %s → %s", c.Breakpoint, c.Expr, dataText(c.Old), dataText(c.New))
		if len(s.Changes) > 1 {
			text += fmt.Sprintf(" (+%d more)", len(s.Changes)-1)
		}
		return text
	case "breakpoint", "function breakpoint", "instruction breakpoint":
		return s.Reason + idsText(s.Breakpoints)
	}
	return s.Reason
}

// idsText returns the ids of breakpoints as " 2" or " 1, 3", and nothing for none.
func idsText(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	if len(parts) == 0 {
		return ""
	}
	return " " + strings.Join(parts, ", ")
}

// dataText returns a value of a watched location, which may not be there.
func dataText(v client.DataValue) string {
	if v.Absent {
		return "<absent>"
	}
	return v.Value
}

// coroutineText returns the name of the selected coroutine.
func (a *App) coroutineText() string {
	id := a.session.Selection().Coroutine
	if id == 0 {
		return ""
	}
	for _, c := range a.session.Coroutines() {
		if c.ID == id {
			return SanitizeText(c.Name)
		}
	}
	return "coroutine " + strconv.Itoa(id)
}

// frameText returns the place of the selected frame: the file and the line, or <native> for a
// frame that has no source.
func (a *App) frameText() string {
	f, ok := a.session.SelectedFrame()
	if !ok {
		return ""
	}
	if f.Source == nil || (f.Source.Name == "" && f.Source.Path == "") {
		return "<native>"
	}
	name := f.Source.Name
	if name == "" {
		name = path.Base(strings.ReplaceAll(f.Source.Path, `\`, "/"))
	}
	return SanitizeText(name) + ":" + strconv.Itoa(f.Line)
}

// connectionText returns the address of the debuggee, or says that the connection ended.
func (a *App) connectionText() string {
	st := a.session.State()
	switch {
	case st.Kind != client.StateDisconnected:
		return a.addr
	case errors.Is(st.Err, client.ErrConnectionLost):
		return "connection lost"
	}
	return "connection closed"
}

// statusRight returns what is shown at the right of the status bar, in the order of what
// matters: the keys typed so far, a message, how to start the session again once it has ended (a
// program that exited, a connection that was lost), the hint of the focused pane.
func (a *App) statusRight() (string, Paint) {
	pending := a.parser.Pending()
	switch {
	case pending != "":
		return pending, a.theme.Bold
	case a.flash.Text != "" && a.flash.Error:
		return a.flash.Text, a.theme.Error
	case a.flash.Text != "":
		return a.flash.Text, a.theme.Bold
	case a.input != InputNormal:
		return "", Paint{}
	}
	command, ok := a.again()
	if ok && a.againKey != "" {
		return a.againKey + " " + command, a.theme.Bold
	}
	hinter, ok := a.panes[a.focus].(StatusHinter)
	if ok {
		return SanitizeText(hinter.StatusHint()), a.theme.Dim
	}
	return "", Paint{}
}
