package tui_test

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// One run of the application in a real Bubble Tea program, from the first stop to the end of the
// program (teatest, through tuitest.Program): the stop is shown, a command is typed at the console
// prompt, a step key is pressed, and the program is left with its confirmation. Nothing waits with a
// sleep. The test looks at the application only through Observe, Frame and WaitFor, which run on
// the goroutine of the program, and at the panes that it made only there and after the end.
func TestProgramEndToEnd(t *testing.T) {
	// The Variables pane asks for what it shows at each stop, as the real one does, and the Console
	// pane sees what a command ends with. Both record what they get.
	makeVariables, variables := record(tui.PaneVariables)
	makeConsole, console := record(tui.PaneConsole)
	variables.update = func(msg tea.Msg) tea.Cmd {
		_, ok := msg.(client.Stopped)
		if !ok {
			return nil
		}
		return variables.env.Async(tui.PaneVariables, "text", func(ctx context.Context) (any, error) {
			return variables.env.Session().SourceText(ctx, dap.Source{Path: "examples/wc.b3"})
		})
	}
	p := tuitest.NewProgram(t, tui.Config{
		Addr:  "127.0.0.1:4711",
		Panes: withTitlePanes(map[tui.PaneID]tui.PaneFactory{tui.PaneVariables: makeVariables, tui.PaneConsole: makeConsole}),
	}, 120, 40)
	p.Session.SetSource("examples/wc.b3", "var n = 0\n")
	p.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	p.Session.SetStack(stack()...)
	p.Executor.On("print", cmds.Printed{}, nil)
	p.Executor.On("quit", cmds.Quit{Killed: true}, nil)

	// The program stops at its entry. When the program is at rest the screen shows it, and the pane
	// has asked for its text and has the answer.
	p.Session.Stop(client.StopInfo{Reason: "entry"})
	p.Settle()
	require.Contains(t, p.Frame(), "STOPPED entry │ main │ wc.b3:12 │ source │ 127.0.0.1:4711")
	require.Contains(t, p.Frame(), "F1 help")
	answers := 0
	p.Observe(func(*tui.App) { answers = variables.count(tui.ResponseMsg{}) })
	require.Equal(t, 1, answers, "the pane has its answer")

	// A command at the console prompt: the executor ran it, and the console was told.
	p.Key(":")
	p.Type("print n")
	p.Key("enter")
	p.WaitFor("the console to be told that the command ended", func(*tui.App) bool {
		return console.count(tui.CommandResultMsg{}) == 1
	})
	require.Equal(t, []tuitest.Executed{{Name: "print", Raw: "print n"}}, p.Executor.Executed())
	p.Key("esc")
	input := tui.InputCommand
	p.Observe(func(app *tui.App) { input = app.Input() })
	require.Equal(t, tui.InputNormal, input)

	// A step key: the session is asked to step by a line, the program runs, and stops again.
	p.Key("f10")
	p.WaitForText("RUNNING │ source │ 127.0.0.1:4711")
	require.Equal(t, [][]any{{client.GranularityLine}}, argsOf(p.Session.CallsOf("Next")))
	p.Session.SetStack(stack()...)
	p.Session.Stop(client.StopInfo{Reason: "step"})
	p.Settle()
	require.Contains(t, p.Frame(), "STOPPED step │ main │ wc.b3:12 │ source │ 127.0.0.1:4711")
	p.Observe(func(*tui.App) { answers = variables.count(tui.ResponseMsg{}) })
	require.Equal(t, 2, answers, "the pane asked again, and has the answer")

	// Quit asks first, with the question of what it does to a program that is stopped and was not
	// launched, and the program ends when the answer is yes.
	p.Key("q")
	p.WaitForText("The program is stopped, and quitting lets it run. Quit anyway? (y/n)")
	require.Len(t, p.Executor.Executed(), 1, "nothing was run before the answer")
	p.Key("y")
	final := p.Finish()
	require.Equal(t, cmds.Quit{Killed: true}, final.QuitResult())
	require.Equal(t, "quit", p.Executor.Executed()[1].Name)
}

// argsOf returns the arguments of the calls.
func argsOf(calls []tuitest.Call) [][]any {
	var out [][]any
	for _, c := range calls {
		out = append(out, c.Args)
	}
	return out
}
