package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
)

// This file is what the Console pane does with the answer of a command that waits for the program,
// which is a stop (cmds.Stop), and with a program that is stopped when the application starts.
//
// A stop is written once, whoever made it, from its notification (client.Stopped), which the session
// makes for every stop: the answer of the command that waited for it comes from another goroutine, in
// any order with the notification, and is not written as well. The pane takes from the answer what the
// notification does not have, in two cases:
//
//   - finish answers the values that the function returned ($ret), which are written after the stop,
//     as line mode writes them. If the answer comes first the values wait for the notification
//     (ConsolePane.after), so that they follow the stop whichever comes first.
//   - pause answers the stop that the program is in, when it was stopped already, and no notification
//     tells of that stop again: it is written as the answer of the command, as line mode writes it.
//
// What tells the two apart from a stop that the notification writes is whether a client.Stopped came
// while the command ran, and whether the program was stopped when it began: the pane notes that when
// it echoes the command (consoleRun).

// consoleRun is a command whose answer has what the notification of a stop does not, as the pane saw
// it begin: what it needs, when the answer comes, to tell whether the stop was written already.
type consoleRun struct {
	stops   int  // How many stops the pane had written (client.Stopped that came).
	stopped bool // The program was stopped.
	pause   bool // The command is pause.
}

// begin notes a command that was echoed, if its answer may have what its stop does not: finish and
// pause, and an empty line, which repeats the last stepping command, finish among them. The runs are
// kept by the line that was typed, and end with the answer.
func (p *ConsolePane) begin(line string) {
	cmd, _ := cmdlang.ParseLine(line)
	switch {
	case cmd == nil && strings.TrimSpace(line) != "":
		return // A comment, or a line that does not parse.
	case cmd != nil && cmd.Name != "finish" && cmd.Name != "pause":
		return
	}
	if p.runs == nil {
		p.runs = make(map[string]consoleRun)
	}
	p.runs[line] = consoleRun{
		stops:   p.stops,
		stopped: p.env.Session().State().Kind == client.StateStopped,
		pause:   cmd != nil && cmd.Name == "pause",
	}
}

// end returns the run of the command whose line ended, and forgets it. It reports false for a command
// that was not noted, or that the pane did not see begin.
func (p *ConsolePane) end(line string) (consoleRun, bool) {
	run, ok := p.runs[line]
	delete(p.runs, line)
	return run, ok
}

// answeredStop writes what the answer of a command that waits for the program has, which is the stop
// that the program is in (see above). It returns the command that looks up what the stop shows, if it
// writes the stop.
func (p *ConsolePane) answeredStop(run consoleRun, known bool, res cmds.Stop) tea.Cmd {
	// A command that the pane did not see begin has no way to tell: the stop is taken as written.
	written := !known || p.stops > run.stops
	if !written && run.pause && run.stopped {
		return p.lookup(consoleStopped, p.stopExecutor(), func(ctx context.Context, ex linemode.LookExecutor, sess linemode.LookSession) string {
			return linemode.ResultText(ctx, ex, sess, res)
		})
	}
	rows := consoleReturned(res.Ret)
	switch {
	case len(rows) == 0:
	case written:
		p.add(rows...) // Behind the stop, whose rows are in the queue until its lookups are here.
	default:
		p.after = append(p.after, rows...) // The notification of the stop is on its way: they follow it.
	}
	return nil
}

// stopped is the notification of a stop: it is written, with what it shows looked up in the debuggee, and
// what a command that waited for it has to add follows it.
func (p *ConsolePane) stopped(n client.Stopped) tea.Cmd {
	p.stops++
	cmd := p.writeStop(n)
	p.add(p.after...)
	p.after = nil
	return cmd
}

// writeStop returns the command that writes the stop that the notification tells of.
func (p *ConsolePane) writeStop(n client.Stopped) tea.Cmd {
	return p.lookup(consoleStopped, p.stopExecutor(), func(ctx context.Context, ex linemode.LookExecutor, sess linemode.LookSession) string {
		return linemode.StopText(ctx, ex, sess, n)
	})
}

// resynced handles a ResyncMsg. The first is the start of the application, where the program may be
// stopped already (stopAtStart). A later one says that the pane missed notifications, and what waits for
// the stop of one of them is written now, since the notification may be one of those that are gone.
func (p *ConsolePane) resynced(m ResyncMsg) tea.Cmd {
	var cmd tea.Cmd
	if p.synced {
		p.add(p.after...)
		p.after = nil
	} else if m.Stopped {
		cmd = p.stopAtStart()
	}
	p.synced = true
	p.noticeSlowdown()
	return cmd
}

// stopAtStart writes the stop that the program was in when the application subscribed to the session, if
// it is in it still, which no notification tells of, since it was made before. A stop that is still being
// fetched is told by its notification, when it is.
func (p *ConsolePane) stopAtStart() tea.Cmd {
	s := p.env.Session()
	st := s.State()
	if st.Kind != client.StateStopped || s.Selection().Coroutine == 0 {
		return nil
	}
	return p.writeStop(client.Stopped{Stop: sanitizeStop(st.Stop)})
}

// stopExecutor returns the executor that the text of a stop is looked up with. The display expressions are a
// part of a stop (spec 15: they are shown at every stop), and the Watch pane shows them as well, evaluated for
// the stop, while it is on the screen: then the stop does not evaluate them again, and the console does not
// repeat what the pane says. Without the pane (another layout, a small terminal, a pane that is behind a tab
// or under a zoom) the console shows them, as line mode does.
func (p *ConsolePane) stopExecutor() linemode.LookExecutor {
	if p.env.Visible(PaneWatch) {
		return consoleNoDisplays{p.env.Executor()}
	}
	return p.env.Executor()
}

// consoleNoDisplays is an executor that has no display expressions to evaluate.
type consoleNoDisplays struct{ linemode.LookExecutor }

func (consoleNoDisplays) Displays(context.Context) ([]cmds.Display, error) { return nil, nil }

// consoleReturned makes the rows that tell the values that finish returned, as line mode does: "Value
// returned is $ret[0] = 3".
func consoleReturned(ret []cmds.Value) []consoleRow {
	var text strings.Builder
	for _, v := range ret {
		fmt.Fprintf(&text, "Value returned is %s = %s\n", v.Name, v.Value)
	}
	return consoleRows(text.String(), consolePlain, consolePlain)
}
