package tui

import (
	"errors"
	"slices"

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
// of two streams. A line that has not ended is not shown: a prompt that the program writes with no
// newline appears when the line ends. It becomes a row as it is when the program exits, when the
// connection ends, and when some output was missed (below), since its newline will not come.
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
// was typed: the executor sends it to the debuggee if the debugger launched it, and answers with
// cmds.ErrLaunchOnly if it did not (attach mode). The result is shown by the console, which may be behind
// this pane, so the pane says on the status bar what went wrong with a line that it sent, and only
// with those. It is not told before the line is typed whether there is a stdin to send to.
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
func (p *OutputPane) SetSize(w, h int)        { p.sc.SetSize(w, h) }
func (p *OutputPane) SetFocused(focused bool) { p.sc.SetFocused(focused) }
func (p *OutputPane) View() string            { return p.sc.View() }
func (p *OutputPane) StatusHint() string      { return p.sc.StatusHint() }

// Handle carries out output.stdin, and gives the navigation and the search to the Scroller, whose answer
// it returns: it declines the rest.
func (p *OutputPane) Handle(a Action) (bool, tea.Cmd) {
	if a.ID == ActStdin {
		return true, p.askStdin()
	}
	return p.sc.Handle(a)
}

// HandleMouse scrolls with the wheel. A click is the root's: it focuses the pane.
func (p *OutputPane) HandleMouse(ev PaneMouse) tea.Cmd {
	switch ev.Button {
	case tea.MouseWheelUp, tea.MouseWheelDown:
		p.sc.ScrollBy(ev.Delta)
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
// they are gone, is at the oldest row that is left instead of at the end, and does not follow.
func (p *OutputPane) sync() {
	added, dropped := p.log.Take()
	p.sc.Grow(added)
	p.sc.DropHead(dropped)
}

// text returns the text of row i, which the search looks in: not the gutter.
func (p *OutputPane) text(i int) string { return p.log.Row(i).text }

// row draws row i: the gutter, which has "!" for stderr, and the text, in the paint of its stream.
func (p *OutputPane) row(i, w int) string {
	r := p.log.Row(i)
	th := p.env.Theme()
	switch r.stream {
	case outputStderr:
		return th.Stderr.Apply("!") + " " + th.Stderr.Apply(r.text)
	case outputGap:
		return "  " + th.Dim.Apply(r.text)
	}
	return "  " + r.text
}

// askStdin asks for the line to send to the debuggee, on the console line.
func (p *OutputPane) askStdin() tea.Cmd {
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
		return p.env.FlashError("stdin: only in launch mode (the debugger did not start this program)")
	}
	return p.env.FlashError(m.Err.Error())
}
