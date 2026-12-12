package tui_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// consoleNew makes the application with the real Console pane and the others quiet, with the console
// zoomed, so that the screen shows its scrollback and the console line and nothing else. The program
// has not started. factory, if there is one, makes the pane in place of NewConsolePane.
func consoleNew(t *testing.T, factory tui.PaneFactory) *tuitest.Harness {
	t.Helper()
	return consoleNewWith(t, tui.Config{}, factory)
}

// consoleNewWith is consoleNew for the config that the test needs (the address and the panes are set here).
func consoleNewWith(t *testing.T, cfg tui.Config, factory tui.PaneFactory) *tuitest.Harness {
	t.Helper()
	panes := tuitest.TitlePanes(tui.PaneConsole)
	panes[tui.PaneConsole] = tui.DefaultPanes()[tui.PaneConsole]
	if factory != nil {
		panes[tui.PaneConsole] = factory
	}
	cfg.Addr, cfg.Panes = "127.0.0.1:4711", panes
	h := tuitest.New(t, cfg, 120, 40)
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	h.Session.SetStack(stack()...)
	h.Key("ctrl+w", "7", "ctrl+w", "z")
	return h
}

// consoleLines returns the rows of the scrollback that the zoomed screen shows, without the border and
// the blanks at the right, and without the empty rows at the bottom.
func consoleLines(h *tuitest.Harness) []string {
	rows := strings.Split(h.Frame(), "\n")
	var out []string
	for _, row := range rows[1 : len(rows)-4] { // The title row at the top, and the console line and the status bar at the bottom.
		out = append(out, strings.TrimRight(strings.Trim(row, "│"), " "))
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// consoleLine returns the text on the console line, after the prompt.
func consoleLine(h *tuitest.Harness) string {
	rows := strings.Split(h.Frame(), "\n")
	return strings.TrimSpace(strings.TrimPrefix(strings.Trim(rows[len(rows)-4], "│ "), "(b3db)"))
}

// consoleRun types command lines at the prompt of the Command state, and runs them.
func consoleRun(h *tuitest.Harness, lines ...string) {
	for _, line := range lines {
		h.Type(line)
		h.Key("enter")
	}
}

// consoleExecuted returns the commands that the executor ran, as they were written.
func consoleExecuted(h *tuitest.Harness) []string {
	var raw []string
	for _, e := range h.Executor.Executed() {
		raw = append(raw, e.Raw)
	}
	return raw
}

// consoleCount returns how many rows of the scrollback have the text in them.
func consoleCount(h *tuitest.Harness, text string) int {
	n := 0
	for _, row := range consoleLines(h) {
		if strings.Contains(row, text) {
			n++
		}
	}
	return n
}

// The commands that are typed at the console go to the executor, and what it answers is in the
// scrollback after the line: the answer, the error, and a command that Ctrl-C ended.
func TestConsoleRunsCommandsAndWritesTheAnswers(t *testing.T) {
	h := consoleNew(t, nil)
	h.Executor.On("print", cmds.Printed{Expr: "n", Value: cmds.ValueNode{Value: "3"}}, nil)
	h.Executor.On("locals", cmds.VariableList{Scope: "Locals", Total: 2, Variables: []cmds.Variable{{Name: "path", Value: `"notes.txt"`}, {Name: "n", Value: "3"}}}, nil)
	h.Executor.On("frame", nil, errors.New("frame: no such frame: 9"))
	h.Executor.On("continue", nil, fmt.Errorf("continue: %w", context.Canceled))

	h.Key(":")
	consoleRun(h, "print n", "locals", "frame 9", "continue")
	require.Equal(t, []string{
		"(b3db) print n",
		"3",
		"(b3db) locals",
		`path = "notes.txt"`,
		"n    = 3",
		"(b3db) frame 9",
		"Error: frame: no such frame: 9",
		"(b3db) continue",
		"Interrupted",
	}, consoleLines(h))
	require.Equal(t, []string{"print n", "locals", "frame 9", "continue"}, consoleExecuted(h))

	// The pane that has it in the Normal state shows it all the same, and what the other panes post.
	h.Key("esc")
	h.Send(tui.EchoMsg{Text: "posted by a pane"})
	require.Equal(t, "posted by a pane", consoleLines(h)[9])
}

// A stop is written once, whoever made it, with the arguments of the function, the line of source
// and the display expressions after it: the command that waited for it answers with the stop, which
// the root does not pass on, and a stop that nobody waited for is written as it comes. The exit of
// the program is written once too.
func TestConsoleWritesAStopOnce(t *testing.T) {
	h := consoleNew(t, nil)
	h.Session.SetSource("examples/wc.b3", strings.Repeat("\n", 11)+"  for line in file.lines(path) {\n")
	h.Executor.On("frame", cmds.SelectedFrame{Frame: cmds.Frame{Index: 0, Function: "count", Position: cmds.Position{File: "examples/wc.b3", Line: 12}}}, nil)
	h.Executor.On("args", cmds.VariableList{Scope: "Locals", Variables: []cmds.Variable{{Name: "path", Value: `"notes.txt"`}}}, nil)
	h.Executor.SetDisplays(cmds.Display{ID: 1, Expr: "n", Value: "3"}, cmds.Display{ID: 2, Expr: "zz", Error: "undefined: zz"})
	h.Executor.OnFunc("next", func(context.Context, *cmdlang.Command, bool) (cmds.Result, error) {
		h.Session.Run()
		h.Session.Stop(client.StopInfo{Reason: "step"})
		return cmds.Stop{Reason: "step"}, nil
	})

	h.Key(":")
	consoleRun(h, "next")
	want := []string{
		"(b3db) next",
		`Step, count (path="notes.txt") at examples/wc.b3:12`,
		"12      for line in file.lines(path) {",
		"1: n = 3",
		"2: zz = <error: undefined: zz>",
	}
	require.Equal(t, want, consoleLines(h))

	// A breakpoint that was hit while the program ran: no command waited.
	h.Session.Run()
	h.Session.Stop(client.StopInfo{Reason: "breakpoint", Breakpoints: []int{2}})
	h.Settle()
	require.Equal(t, 1, consoleCount(h, "Step, count"))
	require.Equal(t, 1, consoleCount(h, "Breakpoint 2, count"))
	require.Equal(t, 2, consoleCount(h, "1: n = 3"), "the displays follow each stop")

	h.Session.Exit(3)
	h.Settle()
	require.Equal(t, "Program exited with code 3", consoleLines(h)[len(consoleLines(h))-1])
}

// consoleStopFixture gives the debuggee what a stop at line 12 of wc.b3 shows, which the console looks up:
// the function and its arguments (the executor) and the line of source (the session).
func consoleStopFixture(ex *tuitest.Executor, sess *tuitest.Session) {
	sess.SetSource("examples/wc.b3", strings.Repeat("\n", 11)+"  for line in file.lines(path) {\n")
	ex.On("frame", cmds.SelectedFrame{Frame: cmds.Frame{Index: 0, Function: "count", Position: cmds.Position{File: "examples/wc.b3", Line: 12}}}, nil)
	ex.On("args", cmds.VariableList{Scope: "Locals", Variables: []cmds.Variable{{Name: "path", Value: `"notes.txt"`}}}, nil)
}

// consoleStopLines are the rows of a stop at line 12 (consoleStopFixture) that the label says the reason of.
func consoleStopLines(label string) []string {
	return []string{
		label + `, count (path="notes.txt") at examples/wc.b3:12`,
		"12      for line in file.lines(path) {",
	}
}

// finish answers the values that the function returned, which are written after the stop, as line mode
// does, whether the answer of the command comes before the notification of the stop or after it: the stop
// is written once, and the values follow it.
func TestConsoleWritesTheValuesThatFinishReturnedAfterTheStop(t *testing.T) {
	finished := cmds.Stop{Reason: "step", Ret: []cmds.Value{{Name: "$ret[0]", Value: "3"}, {Name: "$ret[1]", Value: `"a b"`}}}
	want := slices.Concat(
		consoleStopLines("Paused"),
		[]string{"(b3db) finish"},
		consoleStopLines("Step"),
		[]string{"Value returned is $ret[0] = 3", `Value returned is $ret[1] = "a b"`},
	)
	stopped := func(t *testing.T) *tuitest.Harness {
		h := consoleNew(t, nil)
		consoleStopFixture(h.Executor, h.Session)
		h.Session.Stop(client.StopInfo{Reason: "pause"})
		h.Settle()
		return h
	}

	t.Run("the answer comes first", func(t *testing.T) {
		h := stopped(t)
		h.Executor.OnFunc("finish", func(context.Context, *cmdlang.Command, bool) (cmds.Result, error) {
			h.Session.Run()
			h.Session.Stop(client.StopInfo{Reason: "step"})
			return finished, nil // The harness hands the notifications to the application after the answer.
		})
		h.Key(":")
		consoleRun(h, "finish")
		require.Equal(t, want, consoleLines(h))
	})

	t.Run("the notification comes first", func(t *testing.T) {
		h := stopped(t)
		h.Key(":")
		h.Send(tui.CommandMsg{Line: "finish", Typed: true})
		h.Session.Run()
		h.Session.Stop(client.StopInfo{Reason: "step"})
		h.Settle()
		require.Equal(t, consoleStopLines("Step"), consoleLines(h)[3:], "the stop is written when it comes, and the command waits")
		h.Send(tui.CommandResultMsg{Line: "finish", Result: finished})
		require.Equal(t, want, consoleLines(h))
	})

	t.Run("a finish that returns nothing, and the other commands that wait", func(t *testing.T) {
		h := stopped(t)
		h.Executor.OnFunc("finish", func(context.Context, *cmdlang.Command, bool) (cmds.Result, error) {
			h.Session.Run()
			h.Session.Stop(client.StopInfo{Reason: "step"})
			return cmds.Stop{Reason: "step"}, nil
		})
		h.Key(":")
		consoleRun(h, "finish")
		require.Equal(t, slices.Concat(consoleStopLines("Paused"), []string{"(b3db) finish"}, consoleStopLines("Step")), consoleLines(h))
	})
}

// In a real program the answer of finish and the notification of its stop come from different goroutines,
// in any order: the stop is written once, and the values are after it.
func TestConsoleWritesTheValuesThatFinishReturnedInARealProgram(t *testing.T) {
	panes := tuitest.TitlePanes(tui.PaneConsole)
	panes[tui.PaneConsole] = tui.DefaultPanes()[tui.PaneConsole]
	p := tuitest.NewProgram(t, tui.Config{Addr: "127.0.0.1:4711", Panes: panes}, 120, 40)
	consoleStopFixture(p.Executor, p.Session)
	p.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	p.Session.SetStack(stack()...)
	p.Executor.OnFunc("finish", func(context.Context, *cmdlang.Command, bool) (cmds.Result, error) {
		p.Session.Run()
		p.Session.Stop(client.StopInfo{Reason: "step"})
		return cmds.Stop{Reason: "step", Ret: []cmds.Value{{Name: "$ret[0]", Value: "3"}}}, nil
	})

	p.Session.Stop(client.StopInfo{Reason: "pause"})
	p.Key("ctrl+w", "7", "ctrl+w", "z")
	p.Key(":")
	p.Settle()
	p.Type("finish")
	p.Key("enter")
	p.WaitForText("Value returned is $ret[0] = 3")
	p.Settle()

	frame := p.Frame()
	require.Equal(t, 1, strings.Count(frame, "Step, count"))
	require.Equal(t, 1, strings.Count(frame, "Value returned is"))
	require.Less(t, strings.Index(frame, "Step, count"), strings.Index(frame, "Value returned is"))
}

// pause of a program that is stopped answers the stop that it is in, which no notification tells again: the
// console writes it, as line mode does. A pause that stops a program that runs is the stop that the
// notification tells of, and it is written once.
func TestConsolePauseWritesTheStopOfAProgramThatIsStopped(t *testing.T) {
	h := consoleNew(t, nil)
	consoleStopFixture(h.Executor, h.Session)
	frame := &cmds.Frame{Function: "count", Position: cmds.Position{File: "examples/wc.b3", Line: 12}}

	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	h.Executor.On("pause", cmds.Stop{Reason: "step", Frame: frame}, nil)
	h.Key(":")
	consoleRun(h, "pause")
	require.Equal(t, slices.Concat(consoleStopLines("Step"), []string{"(b3db) pause"}, consoleStopLines("Step")), consoleLines(h))

	h.Session.Run()
	h.Settle()
	h.Executor.OnFunc("pause", func(context.Context, *cmdlang.Command, bool) (cmds.Result, error) {
		h.Session.Stop(client.StopInfo{Reason: "pause"})
		return cmds.Stop{Reason: "pause", Frame: frame}, nil
	})
	consoleRun(h, "pause")
	require.Equal(t, 1, consoleCount(h, "Paused, count"))
	require.Equal(t, 2, consoleCount(h, "Step, count"), "and the stops that were written are not written again")
}

// A program that is stopped when the application starts is written to the console when it starts, once: the
// notification of that stop was made before the application subscribed to the session. A stop that is told
// later by its notification is written as always, and a resync does not write the stop again.
func TestConsoleWritesTheStopThatTheProgramIsInWhenTheApplicationStarts(t *testing.T) {
	sess := tuitest.NewSession()
	ex := tuitest.NewExecutor()
	consoleStopFixture(ex, sess)
	sess.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	sess.SetStack(stack()...)
	sess.Stop(client.StopInfo{Reason: "breakpoint", Breakpoints: []int{1}}) // Before the application is made.

	panes := tuitest.TitlePanes(tui.PaneConsole)
	panes[tui.PaneConsole] = tui.DefaultPanes()[tui.PaneConsole]
	h := tuitest.New(t, tui.Config{Session: sess, Executor: ex, Addr: "127.0.0.1:4711", Panes: panes}, 120, 40)
	h.Key("ctrl+w", "7", "ctrl+w", "z")
	require.Equal(t, consoleStopLines("Breakpoint 1"), consoleLines(h))

	h.Send(tui.ResyncMsg{})
	require.Equal(t, consoleStopLines("Breakpoint 1"), consoleLines(h), "a later resync is not the start")

	sess.Run()
	sess.SetStack(stack()...)
	sess.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	require.Equal(t, slices.Concat(consoleStopLines("Breakpoint 1"), consoleStopLines("Step")), consoleLines(h))
}

// A launched program is started, and stops at its entry, after the application was made and before the
// program runs it: the subscription holds the notifications of that stop for the application, so the stop is
// written once, from them, and not again from the state that the first ResyncMsg finds.
func TestConsoleWritesTheStopOfAProgramThatStartedAfterTheApplicationWasMade(t *testing.T) {
	panes := tuitest.TitlePanes(tui.PaneConsole)
	panes[tui.PaneConsole] = tui.DefaultPanes()[tui.PaneConsole]
	h := tuitest.Prepare(t, tui.Config{Addr: "127.0.0.1:4711", Panes: panes}, 120, 40)
	consoleStopFixture(h.Executor, h.Session)
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	h.Session.SetStack(stack()...)
	h.Session.Stop(client.StopInfo{Reason: "entry"}) // Session.Start, before the program runs the application.
	h.Start()
	h.Key("ctrl+w", "7", "ctrl+w", "z")
	require.Equal(t, consoleStopLines("Entry"), consoleLines(h))
}

// A program that has not stopped when the application starts writes nothing at the start.
func TestConsoleWritesNothingAtTheStartOfAProgramThatIsNotStopped(t *testing.T) {
	h := consoleNew(t, nil)
	require.Empty(t, consoleLines(h))
}

// In a real program the stops, which come from the subscription to the session, and the ends of the
// commands that waited for them, which come from the goroutines of the commands, arrive in any
// order: each stop is written once all the same, and in the order of the commands.
func TestConsoleWritesEachStopOnceInARealProgram(t *testing.T) {
	panes := tuitest.TitlePanes(tui.PaneConsole)
	panes[tui.PaneConsole] = tui.DefaultPanes()[tui.PaneConsole]
	p := tuitest.NewProgram(t, tui.Config{Addr: "127.0.0.1:4711", Panes: panes}, 120, 40)
	p.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	p.Session.SetStack(stack()...)
	p.Executor.On("frame", cmds.SelectedFrame{Frame: cmds.Frame{Function: "count", Position: cmds.Position{File: "examples/wc.b3", Line: 12}}}, nil)
	p.Executor.OnFunc("next", func(context.Context, *cmdlang.Command, bool) (cmds.Result, error) {
		p.Session.Run()
		p.Session.Stop(client.StopInfo{Reason: "step"})
		return cmds.Stop{Reason: "step"}, nil
	})

	p.Key("ctrl+w", "7", "ctrl+w", "z")
	p.Key(":")
	for range 5 {
		p.Type("next")
		p.Key("enter")
	}
	// Settle does not wait for the last next, whose stop the session makes on the goroutine of the
	// command, maybe after Settle has counted the notifications.
	p.WaitFor("the fifth stop to be written", func(app *tui.App) bool {
		return strings.Count(ansi.Strip(app.View().Content), "Step, count at examples/wc.b3:12") >= 5
	})
	p.Settle()
	frame := p.Frame()
	require.Equal(t, 5, strings.Count(frame, "Step, count at examples/wc.b3:12"))
	require.Equal(t, 5, strings.Count(frame, "(b3db) next"))
}

// The loss of the connection is written; the end that was asked for is not news.
func TestConsoleSaysThatTheConnectionWasLost(t *testing.T) {
	t.Run("lost", func(t *testing.T) {
		h := consoleNew(t, nil)
		h.Session.Disconnect(fmt.Errorf("%w: EOF", client.ErrConnectionLost))
		h.Settle()
		lines := consoleLines(h)
		require.Len(t, lines, 1)
		require.Contains(t, lines[0], "Lost the connection to the debuggee: ")
	})
	t.Run("closed", func(t *testing.T) {
		h := consoleNew(t, nil)
		h.Session.Disconnect(client.ErrClosed)
		h.Settle()
		require.Empty(t, consoleLines(h))
	})
}

// What a stop shows is looked up in the debuggee, and what is written after the stop waits for it, so
// that the scrollback is in order; a debuggee that does not answer holds the console up for five
// seconds, and then the stop is written without what was not answered.
func TestConsoleWaitsForTheLookupsOfAStopAndThenGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := consoleNew(t, nil)
		h.Session.SetSource("examples/wc.b3", "a\nb\n")
		h.Executor.On("frame", cmds.SelectedFrame{Frame: cmds.Frame{Function: "count", Position: cmds.Position{File: "examples/wc.b3", Line: 2}}}, nil)
		h.Executor.On("print", cmds.Printed{Value: cmds.ValueNode{Value: "3"}}, nil)
		gate := h.Session.Gate("SourceText") // The debuggee does not send the text of the file.
		h.AllowInFlight = true

		h.Session.Stop(client.StopInfo{Reason: "step"})
		h.Settle()
		h.Key(":")
		consoleRun(h, "print x")
		require.Empty(t, consoleLines(h), "the command and its answer wait for the stop that came before them")

		time.Sleep(6 * time.Second)
		h.Release(gate)
		require.Equal(t, []string{"Step", "(b3db) print x", "3"}, consoleLines(h))
	})
}

// What comes from the debuggee is made safe before it is a row: a value, an error, and a frame.
func TestConsoleShowsTheTextOfTheDebuggeeSanitized(t *testing.T) {
	h := consoleNew(t, nil)
	h.Executor.On("print", cmds.Printed{Expr: "x", Value: cmds.ValueNode{Value: "\x1b]0;pwned\x07\x1b[31mred\x1b[0m\x1b[2J"}}, nil)
	h.Executor.On("whatis", nil, errors.New("bad \x1b[31mtype\x00\x1b[0m"))
	h.Executor.On("frame", cmds.SelectedFrame{Frame: cmds.Frame{Function: "evil\x1b[2Jfn", Position: cmds.Position{File: "a\x1b]0;b\x07.b3", Line: 1}}}, nil)

	h.Key(":")
	consoleRun(h, "print x", "whatis x", "frame")
	require.Equal(t, []string{
		"(b3db) print x", "red",
		"(b3db) whatis x", "Error: bad type",
		"(b3db) frame", "#0  evilfn at a.b3:1",
	}, consoleLines(h))
	for _, bad := range []string{"pwned", "\x07", "\x1b]", "\x1b[2J"} {
		require.NotContains(t, h.Styled(), bad)
	}
}

// Up and Down go through the lines that were typed, and give back the line that was being typed;
// Ctrl-r looks for the older lines that have the text on the line in them. A line that a pane asked to
// run, a blank one, and the one that was typed twice in a row are not in it.
func TestConsoleHistory(t *testing.T) {
	h := consoleNew(t, nil)
	h.Executor.On("print", cmds.Printed{Value: cmds.ValueNode{Value: "1"}}, nil)
	h.Executor.On("locals", cmds.VariableList{Scope: "Locals"}, nil)

	h.Key(":")
	consoleRun(h, "print a", "locals", "print b", "print b", "")
	h.Send(tui.ExecMsg{Line: "print z"})

	h.Type("pr")
	var seen []string
	for _, key := range []string{"up", "up", "up", "up", "down", "down", "down", "down"} {
		h.Key(key)
		seen = append(seen, consoleLine(h))
	}
	require.Equal(t, []string{
		"print b", "locals", "print a", "print a", // Up stops at the oldest.
		"locals", "print b", "pr", "pr", // Down gives back what was typed, and then does nothing.
	}, seen)

	h.Key("esc", ":")
	h.Type("pri")
	seen = nil
	for range 3 {
		h.Key("ctrl+r")
		seen = append(seen, consoleLine(h))
	}
	require.Equal(t, []string{"print b", "print a", "print a"}, seen)
	require.Contains(t, h.Status(), "no match in the history: pri")

	h.Key("up") // The search goes on with the keys that go through the history.
	require.Equal(t, "print a", consoleLine(h))
}

// Tab completes the word under the cursor: the only candidate is put on the line, and several are
// completed as far as they agree and listed in the scrollback, once.
func TestConsoleTabCompletesAndListsTheCandidates(t *testing.T) {
	h := consoleNew(t, nil)
	h.Key(":")

	h.Type("cont")
	h.Key("tab")
	require.Equal(t, "continue", consoleLine(h))
	require.Empty(t, consoleLines(h), "one candidate is not listed")

	h.Key("esc", ":")
	h.Type("mode i")
	h.Key("tab")
	require.Equal(t, "mode il", consoleLine(h), "the fixed words are completed too")

	h.Key("esc", ":")
	h.Type("b")
	h.Key("tab")
	require.Equal(t, "b", consoleLine(h), "the candidates have nothing more in common")
	require.Equal(t, []string{"backtrace", "break", "breakpoints"}, strings.Fields(strings.Join(consoleLines(h), " ")))

	h.Type("r")
	h.Key("tab")
	require.Equal(t, "break", consoleLine(h))
	listed := consoleLines(h)
	require.Len(t, listed, 2, "break and breakpoints are listed for the new place")
	h.Key("tab")
	require.Equal(t, listed, consoleLines(h), "the same place is not listed again")
}

// What only the session knows is asked of the completer in a request of its own, and the line is
// edited when it answers.
func TestConsoleTabAsksTheCompleterForWhatOnlyTheSessionKnows(t *testing.T) {
	var asked []cmdlang.ArgRequest
	completer := cmdlang.ArgCompleterFunc(func(req cmdlang.ArgRequest) []string {
		asked = append(asked, req)
		return []string{"total", "totals"}
	})
	h := consoleNew(t, func(env *tui.Env) tui.Pane { return tui.NewConsolePaneForTest(env, completer) })
	h.Key(":")
	h.Type("print to")
	h.Key("tab")
	require.Equal(t, []cmdlang.ArgRequest{{Command: "print", Kind: cmdlang.ArgExpr, Text: "to", Prefix: "to"}}, asked)
	require.Equal(t, "print total", consoleLine(h))
	require.Equal(t, []string{"total", "totals"}, strings.Fields(strings.Join(consoleLines(h), " ")))

	// The names of the commands are not the completer's.
	h.Key("esc", ":")
	h.Type("cont")
	h.Key("tab")
	require.Equal(t, "continue", consoleLine(h))
	require.Len(t, asked, 1)
}

// source reads the file and runs its commands one after the other, and ends at the first one that
// fails, unless it starts with "-". A command that fails ends the script that sourced it, too.
func TestConsoleSourceRunsTheCommandsUntilOneFails(t *testing.T) {
	// The console truncates a line to the width of the pane, and the errors that the test
	// looks for carry the path of a script: a long temp dir would cut them.
	dir := dbgtest.ShortTempDir(t)
	inner, fine, outer := filepath.Join(dir, "inner.cmds"), filepath.Join(dir, "fine.cmds"), filepath.Join(dir, "outer.cmds")
	require.NoError(t, os.WriteFile(inner, []byte("print inner1\nstep\nprint inner2\n"), 0o644))
	require.NoError(t, os.WriteFile(fine, []byte("print fine1\nprint fine2\n"), 0o644))
	require.NoError(t, os.WriteFile(outer, []byte("print outer1\n-source "+inner+"\n-frob\nprint outer2\nsource "+fine+"\nsource "+inner+"\nprint outer3\n"), 0o644))

	h := consoleNew(t, nil)
	h.Executor.On("print", cmds.Printed{Value: cmds.ValueNode{Value: "1"}}, nil)
	h.Executor.On("step", nil, errors.New("boom"))
	h.Executor.OnFunc("source", func(_ context.Context, cmd *cmdlang.Command, _ bool) (cmds.Result, error) {
		return cmds.RunScript{File: cmd.Args.(cmdlang.SourceArgs).File}, nil
	})

	h.Key(":")
	consoleRun(h, "source "+outer)
	require.Equal(t, []string{
		"source " + outer,
		"print outer1",
		"-source " + inner,
		"print inner1",
		"step",
		"print outer2",
		"source " + fine,
		"print fine1",
		"print fine2",
		"source " + inner,
		"print inner1",
		"step",
	}, consoleExecuted(h), "a script that ends goes on with the one that sourced it; one that fails ends that too, and the failure of -source is ignored; print outer3 never runs")

	text := strings.Join(consoleLines(h), "\n")
	require.Contains(t, text, "Error: "+inner+":2: boom")
	require.Contains(t, text, outer+":3: ", "a command that does not parse is an error of the script, and the - makes it go on")

	// A file that cannot be read is an error, which a typed command shows without a place.
	consoleRun(h, "source "+filepath.Join(dir, "missing.cmds"))
	lines := consoleLines(h)
	require.Contains(t, lines[len(lines)-1], "Error: open "+filepath.Join(dir, "missing.cmds"))

	// A line that the user types while a script runs ends it.
	require.NoError(t, os.WriteFile(inner, []byte("print a\nprint b\n"), 0o644))
	h.Executor.OnFunc("print", func(context.Context, *cmdlang.Command, bool) (cmds.Result, error) {
		h.Send(tui.CommandMsg{Line: "typed", Typed: true})
		return cmds.Printed{Value: cmds.ValueNode{Value: "1"}}, nil
	})
	before := len(consoleExecuted(h))
	consoleRun(h, "source "+inner)
	require.Equal(t, before+2, len(consoleExecuted(h)), "source, and print a: print b did not run")
	require.Contains(t, strings.Join(consoleLines(h), "\n"), "source: ended by the command that was typed")
}

// A script takes what asks for confirmation as agreed (spec 17), as the source command of line mode does:
// its commands run with the consent of the user given, and nothing is asked on the status bar, while the
// same command typed at the prompt asks.
func TestConsoleSourceTakesWhatNeedsConsentAsAgreed(t *testing.T) {
	script := filepath.Join(t.TempDir(), "clean.cmds")
	require.NoError(t, os.WriteFile(script, []byte("delete\nprint after\n"), 0o644))

	h := consoleNew(t, nil)
	h.Executor.OnFunc("delete", func(_ context.Context, _ *cmdlang.Command, confirmed bool) (cmds.Result, error) {
		if !confirmed {
			return cmds.ConfirmationNeeded{Command: "delete", Action: cmds.ConfirmDeleteAll, Count: 3}, nil
		}
		return cmds.Deleted{IDs: []int{1, 2, 3}}, nil
	})
	h.Executor.On("print", cmds.Printed{Value: cmds.ValueNode{Value: "1"}}, nil)
	h.Executor.OnFunc("source", func(_ context.Context, cmd *cmdlang.Command, _ bool) (cmds.Result, error) {
		return cmds.RunScript{File: cmd.Args.(cmdlang.SourceArgs).File}, nil
	})

	h.Key(":")
	consoleRun(h, "source "+script)
	require.Equal(t, []tuitest.Executed{
		{Name: "source", Raw: "source " + script},
		{Name: "delete", Raw: "delete", Confirmed: true},
		{Name: "print", Raw: "print after", Confirmed: true},
	}, h.Executor.Executed(), "the commands of the script were run with the consent given")
	require.NotContains(t, h.Frame(), "(y/n)", "nothing was asked")
	require.Equal(t, 1, consoleCount(h, "print after"), "and the script went on after the command that needs it")

	consoleRun(h, "delete")
	require.Contains(t, h.Status(), "Delete all 3 breakpoints? (y/n)", "a command that is typed asks")
	require.Len(t, h.Executor.Executed(), 4)
	h.Key("y")
	require.Equal(t, tuitest.Executed{Name: "delete", Raw: "delete", Confirmed: true}, h.Executor.Executed()[4])
}

// The commands of a script that is given as text, as the startup commands of the configuration are, which
// are not in a file, run as those of a source command do: one after the other, with what asks for consent
// taken as agreed, ending at the first that fails unless it starts with "-", and an error says the line of the
// text that it is on.
func TestConsoleRunsAScriptThatIsGivenAsText(t *testing.T) {
	h := consoleNew(t, nil)
	h.Executor.On("print", cmds.Printed{Value: cmds.ValueNode{Value: "1"}}, nil)
	h.Executor.On("step", nil, errors.New("boom"))

	h.Send(tui.ScriptMsg{Name: "startup", Text: "print a\n-step\nprint b\nstep\nprint c\n"})
	require.Equal(t, []tuitest.Executed{
		{Name: "print", Raw: "print a", Confirmed: true},
		{Name: "step", Raw: "-step", Confirmed: true},
		{Name: "print", Raw: "print b", Confirmed: true},
		{Name: "step", Raw: "step", Confirmed: true},
	}, h.Executor.Executed(), "the failure of -step is ignored, and print c never runs")
	text := strings.Join(consoleLines(h), "\n")
	require.Contains(t, text, "Error: startup:2: boom")
	require.Contains(t, text, "Error: startup:4: boom")
}

// The command is echoed after the prompt of the console line, which is the one that the config gave.
func TestConsoleEchoesCommandsAfterThePromptOfTheConfig(t *testing.T) {
	h := consoleNewWith(t, tui.Config{Prompt: "dbg> "}, nil)
	h.Executor.On("print", cmds.Printed{Expr: "n", Value: cmds.ValueNode{Value: "3"}}, nil)

	h.Key(":")
	consoleRun(h, "print n")
	require.Equal(t, []string{"dbg> print n", "3"}, consoleLines(h))
	require.Equal(t, "dbg>", consoleLine(h), "the line of the Command state has it too")
}

// The notice that the program runs slower is said when the first watchpoint is active, and again
// for the first one after there were none, and not for the others, nor at the stops.
func TestConsoleSaysOnceThatAWatchpointSlowsTheProgram(t *testing.T) {
	h := consoleNew(t, nil)
	h.Executor.OnFunc("watch", func(ctx context.Context, cmd *cmdlang.Command, _ bool) (cmds.Result, error) {
		b, err := h.Session.AddDataBreakpoint(ctx, client.DataBreakpointRequest{Expr: "n", Description: "n (local of main)"})
		if err != nil {
			return nil, err
		}
		return cmds.WatchpointAdded{Breakpoint: cmds.Breakpoint{ID: b.ID, Target: cmds.Target{Kind: cmds.TargetData, Expr: "n"}, Enabled: true, Verified: true, Description: b.Description}}, nil
	})
	const notice = "runs several times slower"

	h.Key(":")
	consoleRun(h, "watch n")
	require.Equal(t, []string{
		"(b3db) watch n",
		"Watchpoint 1: n (local of main)",
		"While a watchpoint is enabled, the program runs several times slower (ten times or more for a local variable).",
	}, consoleLines(h), "the notice follows the answer")

	consoleRun(h, "watch m")
	h.Session.Stop(client.StopInfo{Reason: "data breakpoint", Breakpoints: []int{1}})
	h.Settle()
	require.Equal(t, 1, consoleCount(h, notice))

	// The debuggee removes one of them: the other is still active.
	h.Session.Emit(client.WatchpointRemoved{Breakpoint: client.Breakpoint{ID: 1, Kind: client.DataBreakpoint, Expr: "n"}, Reason: "the frame of the variable has exited"})
	h.Settle()
	require.Equal(t, 1, consoleCount(h, "Watchpoint 1 (n) was removed: the frame of the variable has exited"))
	require.Equal(t, 1, consoleCount(h, notice))

	require.NoError(t, h.Session.DeleteBreakpoints(context.Background(), 1, 2))
	h.Settle()
	consoleRun(h, "watch k")
	require.Equal(t, 2, consoleCount(h, notice), "the first one after there were none")
}

// The scrollback keeps 10,000 rows, and follows its end unless it is scrolled up: the rows that are
// dropped at the head do not move what the window shows.
func TestConsoleKeepsTenThousandRowsAndFollowsItsEnd(t *testing.T) {
	h := consoleNew(t, nil)
	var text strings.Builder
	for i := 1; i <= 10500; i++ {
		fmt.Fprintf(&text, "line %05d\n", i)
	}
	h.Executor.On("help", cmds.Help{Text: text.String()}, nil)
	h.Executor.On("print", cmds.Printed{Value: cmds.ValueNode{Value: "again"}}, nil)

	h.Key(":")
	consoleRun(h, "help")
	h.Key("esc")
	lines := consoleLines(h)
	require.Equal(t, "line 10500", lines[len(lines)-1], "the end is in view")
	require.Contains(t, h.Status(), "Ln 10000/10000")
	h.Key("g", "g")
	require.Equal(t, "line 00501", consoleLines(h)[0], "the 501 oldest rows, the command line among them, were dropped")

	// Scrolled up, the rows that come do not move the window, and when rows are dropped it stays
	// over the same rows.
	h.Key("1", "0", "0", "G")
	before := consoleLines(h)
	require.Contains(t, before[0], "line 00")
	h.Key(":")
	consoleRun(h, "print x")
	h.Key("esc")
	require.Equal(t, before, consoleLines(h))
	require.Contains(t, h.Status(), "Ln 98/10000", "the cursor is on the same row, which is two rows nearer the head now")

	// G goes to the end, and the console follows it again.
	h.Key("G")
	h.Key(":")
	consoleRun(h, "print y")
	lines = consoleLines(h)
	require.Equal(t, "again", lines[len(lines)-1])
	h.Key("esc")
	require.Contains(t, h.Status(), "Ln 10000/10000")
}

// The rows that are dropped at the head take the matches of the search that are in them, and move the
// others up with their rows: the search goes on from the rows that are left, which are not looked at again.
func TestConsoleKeepsWhatItsSearchFoundWhenRowsAreDropped(t *testing.T) {
	h := consoleNew(t, nil)
	var first, second strings.Builder
	for i := 1; i <= 10000; i++ {
		mark := ""
		if i%2500 == 0 {
			mark = " needle"
		}
		fmt.Fprintf(&first, "line %05d%s\n", i, mark)
	}
	for i := 1; i <= 3000; i++ {
		fmt.Fprintf(&second, "more %05d\n", i)
	}
	texts := []string{first.String(), second.String()}
	h.Executor.OnFunc("help", func(context.Context, *cmdlang.Command, bool) (cmds.Result, error) {
		text := texts[0]
		texts = texts[1:]
		return cmds.Help{Text: text}, nil
	})

	h.Key(":")
	consoleRun(h, "help")
	h.Key("esc", "/")
	h.Type("needle")
	h.Key("enter", "ctrl+l") // Ctrl-l takes away the message that the search wrapped.
	require.Contains(t, h.Status(), "/needle [1/4]", "the needles of the lines 2500, 5000, 7500 and 10000")
	require.Contains(t, strings.Join(consoleLines(h), "\n"), "line 02500 needle")

	// 3,001 rows come, and the oldest go: the line 2500 is one of them, and the cursor was on it.
	h.Key(":")
	consoleRun(h, "help")
	h.Key("esc")
	require.Contains(t, h.Status(), "/needle [0/3]", "the first needle is gone, and the cursor is at the first row")
	h.Key("n")
	require.Contains(t, h.Status(), "/needle [1/3]")
	require.Contains(t, strings.Join(consoleLines(h), "\n"), "line 05000 needle", "the match moved up with its row")
	h.Key("n", "n")
	require.Contains(t, h.Status(), "/needle [3/3]")
	require.Contains(t, strings.Join(consoleLines(h), "\n"), "line 10000 needle")
}

// The wheel scrolls the scrollback without the focus, and a console that is scrolled up does not
// follow the rows that are posted.
func TestConsoleScrollsWithTheWheel(t *testing.T) {
	h := consoleNew(t, nil)
	for i := range 100 {
		h.Send(tui.EchoMsg{Text: fmt.Sprintf("posted %d", i)})
	}
	lines := consoleLines(h)
	require.Equal(t, "posted 99", lines[len(lines)-1])

	h.WheelUp(10, 10)
	lines = consoleLines(h)
	require.Equal(t, "posted 96", lines[len(lines)-1])
	h.Send(tui.EchoMsg{Text: "posted 100"})
	lines = consoleLines(h)
	require.Equal(t, "posted 96", lines[len(lines)-1], "it does not follow")
}
