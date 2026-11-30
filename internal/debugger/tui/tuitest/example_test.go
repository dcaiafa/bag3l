package tuitest_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// How a pane test goes: make the harness, put the fake session where the program is, press the
// keys, and look at the calls that the session got and at the screen. The panes that are not under
// test are TitlePanes, which stay as they are when the panes are written: a test of the Source
// pane would name it, TitlePanes(tui.PaneSource), and have the real one.
func TestHarnessExample(t *testing.T) {
	h := tuitest.New(t, tui.Config{Addr: "127.0.0.1:4711", Panes: tuitest.TitlePanes()}, 100, 30)

	// The program is stopped at line 12 of wc.b3, after a step.
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	h.Session.SetStack(dap.StackFrame{Id: 1, Name: "count", Line: 12, Source: &dap.Source{Name: "wc.b3", Path: "examples/wc.b3"}})
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle() // Delivers the notifications that the fake made.
	require.Equal(t, "STOPPED step │ main │ wc.b3:12 │ source │ 127.0.0.1:4711", h.Status())

	// "n" steps over: the call is the session's, and a line is the unit in source mode.
	h.Key("n")
	require.Equal(t, [][]any{{client.GranularityLine}}, argsOf(h.Session.CallsOf("Next")))
	require.Equal(t, "RUNNING │ source │ 127.0.0.1:4711", h.Status(), "the fake ran the program")

	// The program stops again, and the focus moves with keys.
	h.Session.SetStack(dap.StackFrame{Id: 2, Name: "count", Line: 13, Source: &dap.Source{Name: "wc.b3", Path: "examples/wc.b3"}})
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	h.Key("ctrl+w", "2")
	require.Equal(t, tui.PaneVariables, h.App.Focus())
	require.Contains(t, h.Frame(), "┬ 2 Variables")
	require.Contains(t, h.Status(), "wc.b3:13")
}

func argsOf(calls []tuitest.Call) [][]any {
	var out [][]any
	for _, c := range calls {
		out = append(out, c.Args)
	}
	return out
}
