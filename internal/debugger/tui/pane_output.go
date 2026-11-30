package tui

import (
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// OutputPane is the Output pane (spec 16.2 "Output / Console", 16.3): what the debuggee writes to its
// standard output and its standard error, as a scrollback of lines.
//
// # Lines
//
// A program writes in pieces of any size, which may end in the middle of a line and of a character. The
// pane keeps every client.Output that it gets, whether it is on the screen or not (the session does not
// keep output), and joins the pieces: each stream, stdout, stderr and the notices of the debuggee that
// come as "console" (the report of a coroutine that ended in an error), has the line that it has not
// ended, as it was written, which waits for its newline, and a line is sanitized when it is whole. A
// line becomes a row when it ends, so the rows are in the order that the lines end, and no row is made
// of two streams. A line that has not ended is shown as it grows (below), so a prompt that the program
// writes with no newline, and then waits for its stdin, is on the screen. It becomes a row as it is when
// the program exits, when the connection ends, and when some output was missed (below), since its
// newline will not come.
//
// # The scrollback
//
// The rows are the last 10,000 lines (spec 16.2): when one comes and the scrollback is full the oldest
// is given up. A line of more than 8,192 bytes is split into rows of that length, and a line that has
// not ended is not waited for when it is that long, so the memory of the pane is bounded by its rows
// and not by what the program writes. Adding a line costs the line: the Scroller is told how many rows
// came (Grow) and how many went (DropHead), and its search looks at the new rows only, so a program that
// prints faster than the screen is drawn costs the pane the joining of what it prints, and nothing
// that grows with what the pane holds.
//
// # The live lines
//
// The line that a stream has not ended is drawn, with the gutter and the paint of its stream, right
// below the last row in view, one for each stream that has one (stdout, stderr, the notices), and
// the window of the rows has that much less room. It is not a row: the cursor, the search and the
// position that the status bar shows (Ln 4/4) leave it out. When its newline comes it is a row, which
// is drawn where the line was, and is not shown twice. They are shown only while the pane follows the
// tail: a reader who has scrolled up is looking at the past, and the rows that come do not move the
// view, so the live lines are not drawn until the cursor is on the last row again (G).
//
// # The view
//
// A row of stderr is tinted (Theme.Stderr) and has "!" in its gutter, so that it is told apart without
// color. The pane follows the tail: while the cursor is on the last row, as it is at the start, the
// view goes on to the new rows; moving the cursor off the last row, or the wheel up, stops it, and
// going to the bottom (G) starts it again. When it is stopped the rows that come, and the oldest that
// go, do not move the view: the same lines stay on the screen. The navigation, the search ("/", "n",
// "N") and the status hint are the Scroller's. The wheel scrolls the pane under the pointer, and a click
// focuses it and does no more: it would move the cursor off the last row, and stop the follow.
//
// # stdin
//
// "i" (output.stdin) asks for a line on the console line, and runs "stdin LINE" with Env.Exec, as if it
// was typed: the executor sends it to the debuggee if the debugger launched it. In the attach mode
// (Env.Launched is false) there is no stdin to send to, and the pane says so on the status bar and asks
// for no line. The result of the command is shown by the console, which may be behind this pane, so the
// pane says on the status bar what went wrong with a line that it sent (the executor's cmds.ErrLaunchOnly
// among it, for a debugger that was told that it launched a program that it did not), and only with those.
//
// # Missed output
//
// When the session drops the subscription for being slow, and the panes are told to read it all again
// (ResyncMsg), the output that was missed is gone: the pane makes a row of the lines that were not ended,
// and a row that says that some output was missed. The first ResyncMsg is the start, which is not that.
type OutputPane struct {
	env *Env
	sc  *Scroller
	log *outputLog

	w, h  int         // The size of the pane. The Scroller has h less the rows of shown.
	live  []outputRow // The lines that the streams have not ended, that have something to show.
	shown []outputRow // The live lines that are drawn: the last of them that fit, while the pane follows.

	synced bool // A ResyncMsg has come: the next one is a loss.

	// sent are the lines of the commands that "i" asked to run whose results have not come: the pane
	// says what went wrong with them, and with no other command.
	sent []string
}

var (
	_ Pane         = (*OutputPane)(nil)
	_ StatusHinter = (*OutputPane)(nil)
	_ MouseHandler = (*OutputPane)(nil)
)

// outputGutter is the width of the gutter of a row: the mark of its stream, and a space.
const outputGutter = 2

// outputSentMax is how many lines that "i" sent are remembered while their results have not come.
const outputSentMax = 16

// NewOutputPane makes the pane. env is what it has of the root: keep it.
func NewOutputPane(env *Env) *OutputPane {
	p := &OutputPane{env: env, log: newOutputLog(outputDefaultLimit)}
	p.sc = NewScroller(ScrollerConfig{Env: env, Row: p.row, Text: p.text, Follow: true})
	p.sc.SetGutter(outputGutter)
	return p
}

func (p *OutputPane) ID() PaneID              { return PaneOutput }
func (p *OutputPane) Title() string           { return "Output" }
func (p *OutputPane) SetFocused(focused bool) { p.sc.SetFocused(focused) }
func (p *OutputPane) StatusHint() string      { return p.sc.StatusHint() }

// SetSize gives the size of the pane: the rows have what the live lines leave of it.
func (p *OutputPane) SetSize(w, h int) {
	p.w, p.h = max(w, 0), max(h, 0)
	p.layout()
}

// View draws the rows in view, and the live lines right below the last of them: not at the bottom of the
// pane while the rows do not fill it.
func (p *OutputPane) View() string {
	p.layout() // The search, which is the Scroller's own, may have moved the cursor since.
	if p.w <= 0 || p.h <= 0 || len(p.shown) == 0 {
		return p.sc.View()
	}
	lines := make([]string, 0, p.h)
	lo, hi := p.sc.Visible()
	if hi > lo {
		lines = append(lines, strings.Split(p.sc.View(), "\n")[:hi-lo]...)
	}
	for _, r := range p.shown {
		lines = append(lines, fitLine(p.draw(r), p.w))
	}
	blank := strings.Repeat(" ", p.w)
	for len(lines) < p.h {
		lines = append(lines, blank)
	}
	return strings.Join(lines, "\n")
}

// Handle carries out output.stdin, and gives the navigation and the search to the Scroller, whose answer
// it returns: it declines the rest.
func (p *OutputPane) Handle(a Action) (bool, tea.Cmd) {
	if a.ID == ActStdin {
		return true, p.askStdin()
	}
	handled, cmd := p.sc.Handle(a)
	p.layout() // The cursor may have left the last row, or come back to it.
	return handled, cmd
}

// HandleMouse scrolls with the wheel. A click is the root's: it focuses the pane.
func (p *OutputPane) HandleMouse(ev PaneMouse) tea.Cmd {
	switch ev.Button {
	case tea.MouseWheelUp, tea.MouseWheelDown:
		p.sc.ScrollBy(ev.Delta)
		p.layout()
	}
	return nil
}

// Update takes the output of the program into the scrollback, ends its lines when the output ends,
// and says what became of the command that "i" ran.
func (p *OutputPane) Update(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case client.Output:
		p.log.Write(outputStreamOf(m.Category), m.Text)
		p.sync()
	case client.StateChanged:
		if m.State.Kind == client.StateExited {
			p.flush()
		}
	case client.Disconnected:
		p.flush()
	case ResyncMsg:
		if p.synced {
			p.log.Flush()
			p.log.Add(outputGap, outputGapText)
			p.sync()
		}
		p.synced = true
	case CommandResultMsg:
		return p.stdinResult(m)
	}
	return nil
}

// flush makes rows of the lines that have not ended.
func (p *OutputPane) flush() {
	p.log.Flush()
	p.sync()
}

// sync tells the Scroller what the log did since: the rows that were added at the end, and then the
// oldest that were pushed out at the head to make room (some of which may be of the new ones). In this
// order a reader who has scrolled up keeps the rows in view for as long as they are there, and, if
// they are gone, is at the oldest row that is left instead of at the end, and does not follow. Then the
// live lines are read again, and the room that they take is made.
func (p *OutputPane) sync() {
	added, dropped := p.log.Take()
	p.sc.Grow(added)
	p.sc.DropHead(dropped)
	p.live = p.log.Live()
	p.layout()
}

// layout decides which live lines are drawn, and gives the Scroller the rows that they leave. They are drawn
// while the pane follows the tail, which is when the cursor is on the last row (or there is none): the
// Scroller moves its window to keep the cursor in it, so the last row stays in view, above them. When
// there are more than the pane has rows, the last ones are drawn.
func (p *OutputPane) layout() {
	n := 0
	if p.sc.Cursor() >= p.log.Len()-1 {
		n = min(len(p.live), p.h)
	}
	p.shown = p.live[len(p.live)-n:]
	p.sc.SetSize(p.w, p.h-n)
}

// text returns the text of row i, which the search looks in: not the gutter.
func (p *OutputPane) text(i int) string { return p.log.Row(i).text }

// row draws row i, for the Scroller.
func (p *OutputPane) row(i, w int) string { return p.draw(p.log.Row(i)) }

// draw draws a row, or a live line: the gutter, which has "!" for stderr, and the text, in the paint
// of its stream.
func (p *OutputPane) draw(r outputRow) string {
	th := p.env.Theme()
	switch r.stream {
	case outputStderr:
		return th.Stderr.Apply("!") + " " + th.Stderr.Apply(r.text)
	case outputGap:
		return "  " + th.Dim.Apply(r.text)
	}
	return "  " + r.text
}

// outputLaunchOnly is what the status bar says of a stdin that the debugger has no way to send.
const outputLaunchOnly = "stdin: only in launch mode (the debugger did not start this program)"

// askStdin asks for the line to send to the debuggee, on the console line, if the debugger started the
// program: in the attach mode it says why there is nothing to ask for, and does not open the prompt.
func (p *OutputPane) askStdin() tea.Cmd {
	if !p.env.Launched() {
		return p.env.FlashError(outputLaunchOnly)
	}
	return p.env.PromptWith(PromptMsg{Label: "stdin: ", Submit: p.sendStdin})
}

// sendStdin runs the stdin command for the line that was typed, which is sent as it is.
func (p *OutputPane) sendStdin(text string) tea.Cmd {
	line := "stdin " + text
	p.sent = append(p.sent, SanitizeText(line))
	if len(p.sent) > outputSentMax {
		p.sent = slices.Delete(p.sent, 0, len(p.sent)-outputSentMax)
	}
	return p.env.Exec(line)
}

// stdinResult says on the status bar why a stdin command of this pane failed.
func (p *OutputPane) stdinResult(m CommandResultMsg) tea.Cmd {
	i := slices.Index(p.sent, m.Line)
	if i < 0 {
		return nil
	}
	p.sent = slices.Delete(p.sent, i, i+1)
	switch {
	case m.Err == nil:
		return nil
	case errors.Is(m.Err, cmds.ErrLaunchOnly):
		return p.env.FlashError(outputLaunchOnly)
	}
	return p.env.FlashError(m.Err.Error())
}
