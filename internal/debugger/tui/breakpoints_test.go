package tui_test

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// breakpointsSource is a Source pane that keeps the places that it was told to show and the actions that
// the root offered it, to see what the Breakpoints pane makes of Enter and of the keys that are not its own.
type breakpointsSource struct {
	gotos   []tui.GotoMsg
	actions []tui.ActionID
}

func (*breakpointsSource) ID() tui.PaneID   { return tui.PaneSource }
func (*breakpointsSource) Title() string    { return "Source" }
func (*breakpointsSource) SetSize(int, int) {}
func (*breakpointsSource) SetFocused(bool)  {}
func (*breakpointsSource) View() string     { return "Source" }

func (s *breakpointsSource) Handle(a tui.Action) (bool, tea.Cmd) {
	s.actions = append(s.actions, a.ID)
	return true, nil
}

func (s *breakpointsSource) Update(msg tea.Msg) tea.Cmd {
	g, ok := msg.(tui.GotoMsg)
	if ok {
		s.gotos = append(s.gotos, g)
	}
	return nil
}

// breakpointsConfig puts the source in the place of the Source pane.
func breakpointsConfig(src *breakpointsSource) tui.Config {
	cfg := stackConfig()
	cfg.Panes = tuitest.TitlePanes(tui.PaneStack, tui.PaneCoroutines, tui.PaneBreakpoints, tui.PaneSource)
	cfg.Panes[tui.PaneSource] = func(*tui.Env) tui.Pane { return src }
	return cfg
}

// breakpointsStopped stops the program of the examples, with three breakpoints that the fake session
// has bound, and brings the Breakpoints tab to the front, with the focus.
func breakpointsStopped(t testing.TB) (*tuitest.Harness, *breakpointsSource) {
	t.Helper()
	src := &breakpointsSource{}
	h := tuitest.New(t, breakpointsConfig(src), 120, 40)
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main", State: "running"})
	h.Session.SetStack(stackFrames()...)
	h.Session.Stop(client.StopInfo{Reason: "step"})
	ctx := context.Background()
	for _, add := range []func() (client.Breakpoint, error){
		func() (client.Breakpoint, error) { return h.Session.AddSourceBreakpoint(ctx, "wc.b3", 11, 0) },
		func() (client.Breakpoint, error) { return h.Session.AddFunctionBreakpoint(ctx, "count") },
		func() (client.Breakpoint, error) { return h.Session.AddSourceBreakpoint(ctx, "wc.b3", 13, 7) },
	} {
		_, err := add()
		require.NoError(t, err)
	}
	h.Settle()
	h.Key("ctrl+w", "6")
	require.Equal(t, tui.PaneBreakpoints, h.App.Focus())
	return h, src
}

// The list follows the session, whoever changes it: what is added, with its kind and location, the state
// of a breakpoint that is disabled, one that is deleted, and the list that is emptied.
func TestBreakpointsListReflectsTheSession(t *testing.T) {
	h := tuitest.New(t, stackConfig(), 160, 50) // The pane is wide enough for the whole of the rows.
	area := stackArea(t, 160, 50)
	h.Key("ctrl+w", "6")
	require.Equal(t, "   no breakpoints", stackLines(h, area)[0])

	ctx := context.Background()
	must := func(_ client.Breakpoint, err error) {
		t.Helper()
		require.NoError(t, err)
		h.Settle()
	}
	must(h.Session.AddSourceBreakpoint(ctx, "wc.b3", 11, 0))
	require.Equal(t, " ● 1  line   wc.b3:11  hits 0", stackLines(h, area)[0])
	must(h.Session.AddFunctionBreakpoint(ctx, "count"))
	must(h.Session.AddSourceBreakpoint(ctx, "wc.b3", 13, 7))
	must(h.Session.AddInstructionBreakpoint(ctx, "0x0012"))
	must(h.Session.AddDataBreakpoint(ctx, client.DataBreakpointRequest{Expr: "n", Description: "n (local of count)"}))
	require.Equal(t, []string{
		" ● 1  line   wc.b3:11            hits 0",
		" ● 2  func   count               hits 0",
		" ● 3  line   wc.b3:13:7          hits 0",
		" ● 4  instr  *0x0012             hits 0",
		" ● 5  watch  n (local of count)  hits 0",
		"",
	}, stackLines(h, area)[:6])

	require.NoError(t, h.Session.DisableBreakpoints(ctx, 3))
	h.Settle()
	require.Equal(t, " ○ 3  line   wc.b3:13:7          hits 0  disabled", stackLines(h, area)[2])
	require.Contains(t, h.Styled(), tui.NewTheme(false).Dim.Apply("3  line   wc.b3:13:7          hits 0  disabled"))

	require.NoError(t, h.Session.DeleteBreakpoints(ctx, 1, 4))
	h.Settle()
	require.Equal(t, []string{
		" ● 2  func   count               hits 0",
		" ○ 3  line   wc.b3:13:7          hits 0  disabled",
		" ● 5  watch  n (local of count)  hits 0",
		"",
	}, stackLines(h, area)[:4])

	require.NoError(t, h.Session.ClearBreakpoints(ctx))
	h.Settle()
	require.Equal(t, "   no breakpoints", stackLines(h, area)[0])
}

// The keys of the pane on the breakpoint that the cursor is on: Space and B enable and disable it, d
// deletes it, with the requests that the session gets, and the cursor stays on its breakpoint when the list
// changes around it. A request that fails is shown. b is not the pane's: the code pane gets it.
func TestBreakpointsKeys(t *testing.T) {
	h, src := breakpointsStopped(t)
	area := stackArea(t, 120, 40)
	require.Contains(t, h.Status(), "Ln 1/3")

	h.Key("space")
	require.Equal(t, [][]any{{[]int{1}}}, stackCalls(h.Session.CallsOf("DisableBreakpoints")))
	require.Equal(t, " ○ 1  line   wc.b3:11    hits 0  disabled", stackLines(h, area)[0])
	h.Key("space")
	require.Equal(t, [][]any{{[]int{1}}}, stackCalls(h.Session.CallsOf("EnableBreakpoints")))
	require.Equal(t, " ● 1  line   wc.b3:11    hits 0", stackLines(h, area)[0])

	h.Key("j", "B")
	require.Equal(t, [][]any{{[]int{1}}, {[]int{2}}}, stackCalls(h.Session.CallsOf("DisableBreakpoints")), "B is the same key")
	require.Contains(t, stackLines(h, area)[1], "disabled")

	h.Key("j", "d")
	require.Equal(t, [][]any{{[]int{3}}}, stackCalls(h.Session.CallsOf("DeleteBreakpoints")))
	require.Equal(t, 2, len(h.Session.Breakpoints()))
	require.Equal(t, "", stackLines(h, area)[2])
	require.Contains(t, h.Status(), "Ln 2/2", "the cursor stays where it was, on the last row that is left")

	// Another breakpoint goes away above the cursor: the cursor stays on its own.
	require.NoError(t, h.Session.DeleteBreakpoints(context.Background(), 1))
	h.Settle()
	require.Contains(t, h.Status(), "Ln 1/1")
	require.Contains(t, stackLines(h, area)[0], "2  func")

	h.Session.Fail("EnableBreakpoints", errors.New("the debuggee went away"))
	h.Key("space")
	require.Contains(t, h.Status(), "enable breakpoint 2: the debuggee went away")

	// b sets and clears the breakpoint at the cursor of the code, which is not this pane's: the root offers
	// it to the code pane when this one declines it.
	adds := len(h.Session.CallsOf("AddSourceBreakpoint"))
	h.Key("b")
	require.Equal(t, []tui.ActionID{tui.ActBreakpointToggle}, src.actions)
	require.Len(t, h.Session.CallsOf("AddSourceBreakpoint"), adds)
}

// The cursor stays on its breakpoint, and not on its row, when the list changes around it; and the hits
// that a stop counts are shown, though the session tells of no change of the list for them.
func TestBreakpointsCursorAndHits(t *testing.T) {
	h, _ := breakpointsStopped(t)
	h.Key("j")
	require.NoError(t, h.Session.DeleteBreakpoints(context.Background(), 1))
	h.Settle()
	require.Contains(t, h.Status(), "Ln 1/2", "the breakpoint 2 is the first row now")
	h.Key("space")
	require.Equal(t, [][]any{{[]int{2}}}, stackCalls(h.Session.CallsOf("DisableBreakpoints")))

	h, s := stackScripted(t, 120, 40)
	area := stackArea(t, 120, 40)
	s.SetStack(stackFrames()...)
	s.setBreakpoints(client.Breakpoint{ID: 1, Kind: client.FunctionBreakpoint, Function: "count", Enabled: true, Verified: true})
	s.Stop(client.StopInfo{Reason: "step"})
	s.settle(h)
	h.Key("ctrl+w", "6")
	require.Equal(t, " ● 1  func   count  hits 0", stackLines(h, area)[0])
	s.mu.Lock()
	s.bps[0].Hits = 1
	s.mu.Unlock()
	s.Stop(client.StopInfo{Reason: "breakpoint", Breakpoints: []int{1}})
	s.settle(h)
	require.Equal(t, " ● 1  func   count  hits 1", stackLines(h, area)[0])
}

// Enter goes to the place of the breakpoint: the Source pane is told, and has the focus. The place is
// where the debuggee bound the breakpoint, or what was asked for if it did not, or the address of an
// instruction breakpoint, which the Disassembly pane takes in IL mode. A function breakpoint that is not
// bound and a watchpoint have no place, and the status bar says so.
func TestBreakpointsGoTo(t *testing.T) {
	src := &breakpointsSource{}
	h, s := stackScriptedWith(t, breakpointsConfig(src), 120, 40)
	s.SetStack(stackFrames()...)
	s.Stop(client.StopInfo{Reason: "step"})
	s.setBreakpoints(
		client.Breakpoint{ID: 1, Kind: client.SourceBreakpoint, Enabled: true, Verified: true, File: "wc.b3", Line: 10,
			Bound: client.Location{File: "wc.b3", Line: 11, Address: "count+2"}},
		client.Breakpoint{ID: 2, Kind: client.SourceBreakpoint, Enabled: true, File: "nosuch.b3", Line: 4, Column: 2, Message: "no such file"},
		client.Breakpoint{ID: 3, Kind: client.FunctionBreakpoint, Enabled: true, Function: "count", Message: "no such function"},
		client.Breakpoint{ID: 4, Kind: client.InstructionBreakpoint, Enabled: true, Verified: true, Address: "count+3",
			Bound: client.Location{File: "wc.b3", Line: 13, Address: "count+3"}},
		client.Breakpoint{ID: 5, Kind: client.DataBreakpoint, Enabled: true, Verified: true, Expr: "n"},
	)
	s.settle(h)
	h.Key("ctrl+w", "6")

	goTo := func(row int) {
		t.Helper()
		h.Key("g", "g")
		for range row {
			h.Key("j")
		}
		h.Key("enter")
	}
	goTo(0)
	require.Equal(t, []tui.GotoMsg{{File: "wc.b3", Line: 11, Address: "count+2"}}, src.gotos, "where it is bound")
	require.Equal(t, tui.PaneSource, h.App.Focus())

	h.Key("ctrl+w", "6")
	goTo(1)
	require.Equal(t, tui.GotoMsg{File: "nosuch.b3", Line: 4, Column: 2}, src.gotos[1], "what was asked for")

	h.Key("ctrl+w", "6")
	goTo(2)
	require.Len(t, src.gotos, 2)
	require.Contains(t, h.Status(), "breakpoint 3 has no place in the code")
	require.Equal(t, tui.PaneBreakpoints, h.App.Focus(), "the focus stays")
	goTo(4)
	require.Len(t, src.gotos, 2)
	require.Contains(t, h.Status(), "breakpoint 5 has no place in the code")

	goTo(3)
	require.Equal(t, tui.GotoMsg{File: "wc.b3", Line: 13, Address: "count+3"}, src.gotos[2])
	require.Equal(t, tui.PaneSource, h.App.Focus())

	// In IL mode the code pane is the Disassembly pane, for what has an address.
	h.Key("m")
	s.settle(h)
	require.Equal(t, tui.LayoutIL, h.App.LayoutName())
	h.Send(tui.FocusMsg{Pane: tui.PaneBreakpoints})
	goTo(3)
	require.Equal(t, tui.GotoMsg{File: "wc.b3", Line: 13, Address: "count+3"}, src.gotos[3])
	require.Equal(t, tui.PaneDisassembly, h.App.Focus())
	h.Send(tui.FocusMsg{Pane: tui.PaneBreakpoints})
	goTo(1)
	require.Equal(t, tui.PaneSource, h.App.Focus(), "an address is what the Disassembly pane needs")
}

// A click on a row puts the cursor on it, and does nothing else.
func TestBreakpointsMouse(t *testing.T) {
	h, src := breakpointsStopped(t)
	area := stackArea(t, 120, 40)
	h.Click(area.X+5, area.Y+2)
	require.Contains(t, h.Status(), "Ln 3/3")
	h.Click(area.X+5, area.Y+8) // Below the last row.
	require.Contains(t, h.Status(), "Ln 3/3")
	require.Empty(t, h.Session.CallsOf("DisableBreakpoints"))
	require.Empty(t, h.Session.CallsOf("DeleteBreakpoints"))
	require.Empty(t, src.gotos)
}

// The Breakpoints pane at the size of the plan, with what the fake session cannot make: hits, a
// breakpoint that is disabled, one that the debuggee could not bind, and a watchpoint; and the same
// zoomed, which has the room for the whole of each row.
func TestBreakpointsFrame(t *testing.T) {
	h, s := stackScripted(t, 120, 40)
	s.SetCoroutines(client.Coroutine{ID: 1, Name: "main", State: "running"})
	s.SetStack(stackFrames()...)
	s.Stop(client.StopInfo{Reason: "breakpoint", Breakpoints: []int{1}})
	s.setBreakpoints(
		client.Breakpoint{ID: 1, Kind: client.SourceBreakpoint, Enabled: true, Verified: true, File: "wc.b3", Line: 11, Hits: 2,
			Bound: client.Location{File: "wc.b3", Line: 11}},
		client.Breakpoint{ID: 2, Kind: client.FunctionBreakpoint, Enabled: true, Verified: true, Function: "count",
			Bound: client.Location{File: "wc.b3", Line: 10}},
		client.Breakpoint{ID: 3, Kind: client.SourceBreakpoint, Verified: true, File: "wc.b3", Line: 13, Column: 7, Hits: 1,
			Bound: client.Location{File: "wc.b3", Line: 13, Column: 7}},
		client.Breakpoint{ID: 4, Kind: client.SourceBreakpoint, Enabled: true, File: "nosuch.b3", Line: 4,
			Message: "nosuch.b3 is not a file of the program"},
		client.Breakpoint{ID: 5, Kind: client.DataBreakpoint, Enabled: true, Verified: true, Expr: "n", Description: "n (local of count)", Hits: 1},
	)
	s.settle(h)
	h.Key("ctrl+w", "6")
	t.Run("default_120x40", func(t *testing.T) {
		tuitest.RequireGolden(t, h.Frame())
	})
	h.Key("ctrl+w", "z")
	t.Run("zoomed_120x40", func(t *testing.T) {
		tuitest.RequireGolden(t, h.Frame())
	})
}
