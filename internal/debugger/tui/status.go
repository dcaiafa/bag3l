package tui

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

// This file is the status bar (spec 16.2): at the left the run state and the reason of the stop,
// the selected coroutine, the location, the mode and the connection; at the right the keys typed
// so far, or a message, or how to start the session again, or the hint of the focused pane, with the
// search of the pane that is active kept beside a message and beside how to start again (spec 16.3
// has the status bar show it), and then how to get help ("F1 help"). It reads the session when it
// is drawn, so it is right whatever notifications were missed. When the row is short the left is cut
// to make room for the right, which is what the user has just asked for or been told: the text of the
// debuggee that makes the left long (the message of an error) must not hide it.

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

	leftW := ansi.StringWidth(left)
	right := a.fitRight(a.statusRight(), w, leftW)
	rightW := ansi.StringWidth(right)
	switch {
	case rightW == 0:
		left = ansi.Truncate(left, w, "…")
	case leftW+rightW >= w:
		left = ansi.Truncate(left, max(w-rightW-1, 0), "…")
	}
	gap := max(w-ansi.StringWidth(left)-rightW, 0)
	return left + strings.Repeat(" ", gap) + right
}

// fitRight returns what is at the right of the status bar, for a row of w cells whose left is leftW cells
// wide: the text, what is kept beside it and, at the far right, how to get help, as many of them as the row
// has the room for. The help is the first to go, and then what is kept; but where the text is how to start
// the session again and what is kept is the active search, the text goes before the search does: a hint
// gives way to what is being read. The left is cut, down to minStatusLeft cells, for the text and for what
// is kept, and not for the help. What is alone on the row is cut if it is longer than the room that the
// left leaves.
func (a *App) fitRight(side statusSide, w, leftW int) string {
	text, kept := side.paint.Apply(side.text), a.theme.Dim.Apply(side.kept)
	least := min(leftW, minStatusLeft)
	room := w - least - 2 // For a text, after a space and before another.
	fits := func(right string) bool { return leftW+ansi.StringWidth(right) < w }
	cuts := func(right string) bool { return least+ansi.StringWidth(right) < w }
	cut := func(s string) string {
		if room <= 0 {
			return ""
		}
		return ansi.Truncate(s, room, "…")
	}

	right := joinRight(text, kept, a.theme.Dim.Apply(a.helpHint))
	if fits(right) {
		return right
	}
	if side.text == "" {
		return ""
	}
	if side.kept != "" {
		right = joinRight(text, kept)
		if cuts(right) {
			return right
		}
		if side.keptFirst {
			return joinRight(a.theme.Dim.Apply(cut(side.kept)))
		}
	}
	right = joinRight(text)
	if fits(right) {
		return right
	}
	return joinRight(side.paint.Apply(cut(side.text)))
}

// joinRight puts the parts of the right of the status bar that are not empty two spaces apart, with a
// space after the last, which is the cell before the border. It is empty if every part is.
func joinRight(parts ...string) string {
	parts = slices.DeleteFunc(parts, func(part string) bool { return part == "" })
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "  ") + " "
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

// statusSide is what the status bar says at its right, besides how to get help.
type statusSide struct {
	// text is what matters most: the keys typed so far, a message, how to start the session again, or the
	// hint of the pane, and paint is how it is drawn.
	text  string
	paint Paint

	// kept is what stays beside the text for as long as the row has the room: the search of the focused
	// pane that is active, beside a message, and its hint, which is the search or else the position,
	// beside how to start again.
	kept string

	// keptFirst says that the row gives up the text before it gives up what is kept: it is the search,
	// beside how to start again.
	keptFirst bool
}

// statusRight returns what is shown at the right of the status bar, in the order of what
// matters: the keys typed so far, a message, how to start the session again once it has ended (a
// program that exited, a connection that was lost), the hint of the focused pane. A message and how
// to start again do not take the place of the search that is active, which stays beside them (spec
// 16.3).
func (a *App) statusRight() statusSide {
	pending := a.parser.Pending()
	switch {
	case pending != "":
		return statusSide{text: pending, paint: a.theme.Bold}
	case a.flash.Text != "" && a.flash.Error:
		return statusSide{text: a.flash.Text, paint: a.theme.Error, kept: a.searchHint()}
	case a.flash.Text != "":
		return statusSide{text: a.flash.Text, paint: a.theme.Bold, kept: a.searchHint()}
	case a.input != InputNormal:
		return statusSide{}
	}
	hint := a.paneHint()
	command, ok := a.again()
	if ok && a.againKey != "" {
		return statusSide{text: a.againKey + " " + command, paint: a.theme.Bold, kept: hint, keptFirst: isSearchHint(hint)}
	}
	return statusSide{text: hint, paint: a.theme.Dim}
}

// paneHint returns what the focused pane has to say at the right of the status bar (StatusHinter): the
// position of its cursor, or its search if there is one.
func (a *App) paneHint() string {
	hinter, ok := a.panes[a.focus].(StatusHinter)
	if !ok {
		return ""
	}
	return SanitizeText(hinter.StatusHint())
}

// searchHint returns the hint of the focused pane if it is the search that is active, and nothing
// otherwise.
func (a *App) searchHint() string {
	hint := a.paneHint()
	if !isSearchHint(hint) {
		return ""
	}
	return hint
}

// isSearchHint reports whether the hint of a pane is its active search ("/pattern [2/10]") and not its
// position ("Ln 12/5000"): the search starts with a slash, as StatusHinter says.
func isSearchHint(hint string) bool {
	return strings.HasPrefix(hint, "/")
}
