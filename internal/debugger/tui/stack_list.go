package tui

import (
	"path"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/google/go-dap"
)

// This file is what the three panes of the tabbed area (Stack, Coroutines and Breakpoints, T7.4) have
// in common: a list of rows over a Scroller. The names start with "stack", the first of the three, as
// the rules for the pane tasks say; the other two panes use them.

// stackGutter is the width of the gutter of the lists, which does not scroll sideways: the mark of a
// row (the selected frame or coroutine, the state of a breakpoint) with a space on each side, as the
// mock-ups of spec 16.1 have it.
const stackGutter = 3

// stackNoMark is the gutter of a row that has no mark.
const stackNoMark = "   "

// stackMark returns the gutter of a row that has the mark, a glyph that is painted already.
func stackMark(glyph string) string { return " " + glyph + " " }

// stackColumnCap is the widest that a column of a list is made for. The column is as wide as the widest
// of its cells, and a cell that is wider still is not cut (a row can be scrolled sideways), but it
// does not push the next column away for every other row.
const stackColumnCap = 32

// stackList is the part of a pane that is a list of rows. The pane that embeds it makes the rows,
// draws one (row) and reads its text (text) for the search; the list keeps the Scroller, the size,
// and the line that says why there are no rows, and carries out the mouse.
type stackList struct {
	id    PaneID
	title string
	env   *Env
	sc    *Scroller

	w, h  int
	rows  int    // How many rows the Scroller was told that there are.
	empty string // What to say while there are no rows: nothing if it is "".
}

// setup makes the Scroller of the pane. row draws a row, with the gutter, and text is the text of a
// row after the gutter, which the search looks in.
func (l *stackList) setup(env *Env, id PaneID, title string, row func(i, w int) string, text func(i int) string) {
	l.id, l.title, l.env = id, title, env
	l.sc = NewScroller(ScrollerConfig{Env: env, Row: row, Text: text})
	l.sc.SetGutter(stackGutter)
}

func (l *stackList) ID() PaneID         { return l.id }
func (l *stackList) Title() string      { return l.title }
func (l *stackList) StatusHint() string { return l.sc.StatusHint() }

func (l *stackList) SetFocused(focused bool) { l.sc.SetFocused(focused) }

func (l *stackList) SetSize(w, h int) {
	l.w, l.h = max(w, 0), max(h, 0)
	l.sc.SetSize(w, h)
}

// setRows says how many rows the list has now, and that any of them may have changed.
func (l *stackList) setRows(n int) {
	l.rows = n
	l.sc.SetRows(n)
}

// View draws the rows in view, or, while there are none, the line that says why.
func (l *stackList) View() string {
	if l.rows > 0 || l.empty == "" {
		return l.sc.View()
	}
	if l.w <= 0 || l.h <= 0 {
		return ""
	}
	blank := strings.Repeat(" ", l.w)
	lines := make([]string, l.h)
	for i := range lines {
		lines[i] = blank
	}
	text := ansi.Truncate(l.empty, max(l.w-stackGutter, 0), "…")
	lines[0] = fitLine(stackNoMark+l.env.Theme().Dim.Apply(text), l.w)
	return strings.Join(lines, "\n")
}

// mouse carries out the mouse on the list: a step of the wheel scrolls it, and a click puts the cursor
// on the row that it is on and gives the row to choose, if there is one; a click below the last row
// does nothing.
func (l *stackList) mouse(ev PaneMouse, choose func(row int) tea.Cmd) tea.Cmd {
	switch ev.Button {
	case tea.MouseWheelUp, tea.MouseWheelDown:
		l.sc.ScrollBy(ev.Delta)
	case tea.MouseLeft:
		lo, hi := l.sc.Visible()
		row := lo + ev.Y
		if ev.Y < 0 || row >= hi {
			return nil
		}
		l.sc.SetCursor(row)
		if choose != nil {
			return choose(row)
		}
	}
	return nil
}

// stackEmptyText says why a list of what ("frames", "coroutines") has no rows, from the state of the
// program: that it has not started, runs, or has exited; that the stop is being read; or that it has
// nothing. fetched says that what a stop shows has been read (client.Stopped), and err is why it
// could not be, if it could not.
func stackEmptyText(st client.RunState, fetched bool, err error, what string) string {
	switch st.Kind {
	case client.StateNotStarted:
		return "not started"
	case client.StateRunning:
		return "running"
	case client.StateStopped:
		switch {
		case !fetched:
			return "reading the stop…"
		case err != nil:
			return "no " + what + ": " + err.Error()
		}
		return "no " + what
	case client.StateExited:
		return "exited"
	}
	return "disconnected"
}

// stackPad returns s padded with spaces on the right to w cells. It does not cut.
func stackPad(s string, w int) string {
	n := ansi.StringWidth(s)
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

// stackWidest returns the width of the widest of the cells, at most stackColumnCap.
func stackWidest(cells []string) int {
	w := 0
	for _, c := range cells {
		w = max(w, ansi.StringWidth(c))
	}
	return min(w, stackColumnCap)
}

// stackPlace returns where a line of a file of the program is, "wc.b3:12", the way the status bar
// writes it: the name of the file, and the base name of its path if it has no name. It is "" if the
// frame has no file. The text is the debuggee's, and is made safe.
func stackPlace(src *dap.Source, line int) string {
	if src == nil {
		return ""
	}
	name := SanitizeText(src.Name)
	if name == "" {
		file := SanitizeText(src.Path)
		if file != "" {
			name = path.Base(strings.ReplaceAll(file, `\`, "/"))
		}
	}
	if name == "" || line <= 0 {
		return name
	}
	return name + ":" + strconv.Itoa(line)
}
