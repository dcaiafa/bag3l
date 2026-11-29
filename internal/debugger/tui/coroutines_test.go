package tui_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// coroutinesList is what the debuggee lists at the stop: the one that stopped, one blocked in a native
// function, one that is ready, and one that has exited, which the client keeps from its thread event.
func coroutinesList() []client.Coroutine {
	top := func(id, line int, name string) *dap.StackFrame {
		return &dap.StackFrame{Id: id, Name: name, Line: line, Source: stackWC}
	}
	return []client.Coroutine{
		{ID: 1, Name: "main", State: "running", Entry: "<program>", Top: top(1, 12, "count")},
		{ID: 2, Name: "co 2: worker", State: "blocked", BlockedIn: "sleep", Entry: "worker", Top: top(5, 31, "work")},
		{ID: 3, Name: "co 3: worker", State: "ready", Entry: "worker", Top: top(7, 31, "work")},
		{ID: 4, Name: "co 4: <lambda>", Entry: "<lambda>", Exited: true},
	}
}

// coroutinesStopped stops the program of the examples with the coroutines above, and brings the
// Coroutines tab to the front, with the focus.
func coroutinesStopped(t testing.TB) *tuitest.Harness {
	t.Helper()
	h := tuitest.New(t, stackConfig(), 120, 40)
	h.Session.SetCoroutines(coroutinesList()...)
	h.Session.SetStack(stackFrames()...)
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	h.Key("ctrl+w", "5")
	require.Equal(t, tui.PaneCoroutines, h.App.Focus())
	return h
}

// The rows of the Coroutines pane (spec 12.1, 16.2): the id, the name, the state with the native function
// that a blocked coroutine is in, and the top location; the selected coroutine has the mark, and one that
// has exited is dimmed and has no location. While the program runs the states are not known, which the
// rows say; a coroutine that exits then is shown as exited.
func TestCoroutinesRows(t *testing.T) {
	h := coroutinesStopped(t)
	area := stackArea(t, 120, 40)
	require.Equal(t, []string{
		" ▶ 1  main      running           wc.b3:12",
		"   2  worker    blocked in sleep  wc.b3:31",
		"   3  worker    ready             wc.b3:31",
		"   4  <lambda>  exited",
		"",
	}, stackLines(h, area)[:5])
	dim := tui.NewTheme(false).Dim
	styled := h.Styled()
	require.Contains(t, styled, dim.Apply("4  <lambda>  exited"))
	require.NotContains(t, styled, dim.Apply("3  worker    ready             wc.b3:31"))

	// The program runs: the session forgets the states, and the thread events say what happened since.
	h.Session.SetCoroutines(
		client.Coroutine{ID: 1, Name: "main"},
		client.Coroutine{ID: 2, Name: "co 2: worker"},
		client.Coroutine{ID: 3, Name: "co 3: worker"},
		client.Coroutine{ID: 4, Name: "co 4: <lambda>", Exited: true},
		client.Coroutine{ID: 5, Name: "co 5"},
	)
	h.Session.Run()
	h.Settle()
	require.Equal(t, []string{
		"   1  main      (running)",
		"   2  worker    (running)",
		"   3  worker    (running)",
		"   4  <lambda>  exited",
		"   5  co 5      (running)",
	}, stackLines(h, area)[:5])
	require.Contains(t, h.Styled(), dim.Apply("2  worker    (running)"), "what is not known is dimmed")

	h.Session.SetCoroutines(
		client.Coroutine{ID: 1, Name: "main"},
		client.Coroutine{ID: 2, Name: "co 2: worker", Exited: true},
	)
	h.Session.Emit(client.CoroutineExited{ID: 2})
	h.Settle()
	require.Equal(t, "   2  worker  exited", stackLines(h, area)[1])

	h.Session.SetCoroutines() // The session forgets them when the program exits.
	h.Session.Exit(0)
	h.Settle()
	require.Equal(t, "   exited", stackLines(h, area)[0])
}

// Selecting a coroutine in the pane, with Enter, selects it in the session, which fetches its stack and tells
// the other panes; the keys of the root that select a coroutine move the mark and the cursor. A coroutine
// that has exited, and the one that is selected, make no request, and a request that fails is shown.
func TestCoroutinesSelectionPropagates(t *testing.T) {
	h := coroutinesStopped(t)
	area := stackArea(t, 120, 40)
	h.Session.SetStack(dap.StackFrame{Id: 9, Name: "work", Line: 31, Source: stackWC})

	h.Key("j")
	require.Empty(t, h.Session.CallsOf("SelectCoroutine"), "moving the cursor selects nothing")
	h.Key("enter")
	require.Equal(t, [][]any{{2}}, stackCalls(h.Session.CallsOf("SelectCoroutine")))
	require.Equal(t, 2, h.Session.Selection().Coroutine)
	lines := stackLines(h, area)
	require.Equal(t, "   1  main      running           wc.b3:12", lines[0])
	require.Equal(t, " ▶ 2  worker    blocked in sleep  wc.b3:31", lines[1])
	require.Contains(t, h.Status(), "co 2: worker", "the status bar has the selected coroutine")
	require.Equal(t, 1, h.Executor.ViewCleared())
	h.Key("ctrl+w", "4")
	require.Equal(t, " ▶ work  wc.b3:31", stackLines(h, area)[0], "and the Stack pane has its stack")
	h.Key("ctrl+w", "5")

	h.Key("enter")
	require.Len(t, h.Session.CallsOf("SelectCoroutine"), 1, "it is selected already")
	h.Key("G", "enter")
	require.Len(t, h.Session.CallsOf("SelectCoroutine"), 1, "coroutine 4 has exited")
	require.Contains(t, h.Status(), "coroutine 4 has exited")

	// ]c and [c skip the coroutine that has exited, and wrap around.
	h.Key("]", "c")
	require.Equal(t, 3, h.Session.Selection().Coroutine)
	require.Equal(t, " ▶ 3  worker    ready             wc.b3:31", stackLines(h, area)[2])
	require.Contains(t, h.Status(), "Ln 3/4")
	h.Key("]", "c")
	require.Equal(t, 1, h.Session.Selection().Coroutine)
	require.Contains(t, h.Status(), "Ln 1/4")
	h.Key("[", "c")
	require.Equal(t, 3, h.Session.Selection().Coroutine)

	h.Session.Fail("SelectCoroutine", errors.New("the debuggee went away"))
	h.Key("g", "g", "enter")
	require.Contains(t, h.Status(), "the debuggee went away")
	require.Equal(t, 3, h.Session.Selection().Coroutine)
	require.Equal(t, "   1  main      running           wc.b3:12", stackLines(h, area)[0], "no mark is left on the row of a request that failed")
}

// While the request that selects a coroutine is in flight its row has the mark of a request, and the
// selected coroutine keeps its own; the answer takes the mark away, and so does the program running,
// which cancels the request and drops its answer.
func TestCoroutinesPendingSelection(t *testing.T) {
	h := coroutinesStopped(t)
	area := stackArea(t, 120, 40)
	h.AllowInFlight = true
	gate := h.Session.Gate("SelectCoroutine")
	h.Key("j", "enter")
	lines := stackLines(h, area)
	require.Equal(t, " ▶ 1  main      running           wc.b3:12", lines[0])
	require.Equal(t, " … 2  worker    blocked in sleep  wc.b3:31", lines[1])
	h.Key("enter")
	require.Len(t, h.Session.CallsOf("SelectCoroutine"), 1, "one request for a coroutine at a time")

	h.Release(gate)
	lines = stackLines(h, area)
	require.Equal(t, "   1  main      running           wc.b3:12", lines[0])
	require.Equal(t, " ▶ 2  worker    blocked in sleep  wc.b3:31", lines[1])

	h = coroutinesStopped(t)
	h.AllowInFlight = true
	h.Session.Gate("SelectCoroutine")
	h.Key("j", "enter")
	require.Contains(t, stackLines(h, area)[1], "…")
	h.Session.Run()
	h.Settle()
	require.NotContains(t, stackLines(h, area)[1], "…")
}

// A click on a row selects its coroutine, and the wheel scrolls the rows.
func TestCoroutinesMouse(t *testing.T) {
	h := coroutinesStopped(t)
	area := stackArea(t, 120, 40)
	h.Click(area.X+6, area.Y+2)
	require.Equal(t, [][]any{{3}}, stackCalls(h.Session.CallsOf("SelectCoroutine")))
	require.Equal(t, " ▶ 3  worker    ready             wc.b3:31", stackLines(h, area)[2])
	h.Click(area.X+6, area.Y+3)
	require.Len(t, h.Session.CallsOf("SelectCoroutine"), 1, "the coroutine that has exited has no stack")

	list := make([]client.Coroutine, 30)
	for i := range list {
		list[i] = client.Coroutine{ID: i + 1, Name: fmt.Sprintf("co %d: w%02d", i+1, i+1), State: "ready"}
	}
	h.Session.SetCoroutines(list...)
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	require.Equal(t, " ▶  1  w01  ready", stackLines(h, area)[0])
	h.WheelDown(area.X+4, area.Y+2)
	require.Equal(t, "    4  w04  ready", stackLines(h, area)[0])
	require.Len(t, h.Session.CallsOf("SelectCoroutine"), 1, "the wheel selects nothing")
}

// The Coroutines pane at the size of the plan.
func TestCoroutinesFrame(t *testing.T) {
	tuitest.RequireGolden(t, coroutinesStopped(t).Frame())
}
