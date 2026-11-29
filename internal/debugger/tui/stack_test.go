package tui_test

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The tests of the Stack, Coroutines and Breakpoints panes share this file's helpers. They stop the
// program of the spec (16.1) at line 12 of wc.b3, in the coroutine main, with the frames of its
// mock-up, and look at the tabbed area at the right of the default layout at 120x40.

var stackWC = &dap.Source{Name: "wc.b3", Path: "examples/wc.b3"}

// stackFrames are the frames of the stack in the mock-up of the spec: map is a native function.
func stackFrames() []dap.StackFrame {
	return []dap.StackFrame{
		{Id: 1, Name: "count", Line: 12, Source: stackWC},
		{Id: 2, Name: "<lambda>", Line: 21, Source: stackWC},
		{Id: 3, Name: "map", PresentationHint: "subtle"},
		{Id: 4, Name: "main", Line: 21, Source: stackWC},
	}
}

// stackConfig has the real panes of the tabbed area, and the others only draw their titles.
func stackConfig() tui.Config {
	return tui.Config{Addr: "127.0.0.1:4711", Panes: tuitest.TitlePanes(tui.PaneStack, tui.PaneCoroutines, tui.PaneBreakpoints)}
}

// stackStopped makes the application and stops the program in the frames above.
func stackStopped(t testing.TB, w, h int) *tuitest.Harness {
	t.Helper()
	hn := tuitest.New(t, stackConfig(), w, h)
	hn.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main", State: "running"})
	hn.Session.SetStack(stackFrames()...)
	hn.Session.Stop(client.StopInfo{Reason: "step"})
	hn.Settle()
	return hn
}

// stackArea returns the content area of the slot of the three panes in the default layout.
func stackArea(t testing.TB, w, h int) tui.Rect {
	t.Helper()
	scr, err := tui.Arrange(tui.LayoutDefault, w, h)
	require.NoError(t, err)
	i, ok := scr.SlotOf(tui.PaneStack)
	require.True(t, ok)
	return scr.Slots()[i].Content()
}

// stackLines returns the lines of the area as the frame draws them, without the spaces at the end.
func stackLines(h *tuitest.Harness, area tui.Rect) []string {
	var lines []string
	for y := area.Y; y < area.Y+area.H; y++ {
		lines = append(lines, strings.TrimRight(ansi.Cut(h.Line(y), area.X, area.X+area.W), " "))
	}
	return lines
}

// stackCalls returns the arguments of the calls that the session got to a method.
func stackCalls(calls []tuitest.Call) [][]any {
	var out [][]any
	for _, c := range calls {
		out = append(out, c.Args)
	}
	return out
}

// stackScript is the fake session with what the fake does not make: a stack that has more frames than
// the session was given, and a breakpoint list that the test writes (the fake lists only entries that are
// bound, and have no hits). The harness delivers the notifications of the fake session that it makes
// itself, and not of this one: settle does.
type stackScript struct {
	*tuitest.Session
	mu    sync.Mutex
	total int
	bps   []client.Breakpoint
}

// stackScripted makes the application on a stackScript.
func stackScripted(t testing.TB, w, h int) (*tuitest.Harness, *stackScript) {
	t.Helper()
	return stackScriptedWith(t, stackConfig(), w, h)
}

// stackScriptedWith makes the application of the config on a stackScript.
func stackScriptedWith(t testing.TB, cfg tui.Config, w, h int) (*tuitest.Harness, *stackScript) {
	t.Helper()
	fake := tuitest.NewSession()
	s := &stackScript{Session: fake}
	cfg.Session, cfg.Subscribe = s, fake.SubscribeManual
	return tuitest.New(t, cfg, w, h), s
}

func (s *stackScript) Stack() client.Stack {
	st := s.Session.Stack()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.total > 0 {
		st.Total = s.total
	}
	return st
}

func (s *stackScript) Breakpoints() []client.Breakpoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.bps)
}

// setBreakpoints replaces the breakpoint list, and tells the subscribers.
func (s *stackScript) setBreakpoints(list ...client.Breakpoint) {
	s.mu.Lock()
	s.bps = slices.Clone(list)
	s.mu.Unlock()
	s.Emit(client.BreakpointsChanged{})
}

// settle delivers the notifications that the session made.
func (s *stackScript) settle(h *tuitest.Harness) {
	h.Send(tui.NotificationMsg{Notifications: s.TakeNotifications()})
}

// The rows of the Stack pane (spec 16.1): the selected frame has the mark, and a frame of a native
// function is dimmed, with <native> where the location is, and no file or line.
func TestStackNativeFramesAreDimmedWithoutALocation(t *testing.T) {
	h := stackStopped(t, 120, 40)
	lines := stackLines(h, stackArea(t, 120, 40))
	require.Equal(t, []string{
		" ▶ count     wc.b3:12",
		"   <lambda>  wc.b3:21",
		"   map       <native>",
		"   main      wc.b3:21",
		"",
	}, lines[:5])
	require.NotContains(t, lines[2], "wc.b3", "a native frame has no location")

	dim := tui.NewTheme(false).Dim
	styled := h.Styled()
	require.Contains(t, styled, dim.Apply("map       <native>"), "the native frame is dimmed")
	for _, text := range []string{"count     wc.b3:12", "<lambda>  wc.b3:21", "main      wc.b3:21"} {
		require.NotContains(t, styled, dim.Apply(text), "a frame of Bag3l code is not")
	}
}

// Selecting a frame in the pane, with Enter, selects it in the session, which tells the other panes
// and the status bar; the keys of the root that select a frame move the mark and the cursor.
func TestStackSelectionPropagates(t *testing.T) {
	h := stackStopped(t, 120, 40)
	area := stackArea(t, 120, 40)
	h.Key("ctrl+w", "4")
	require.Equal(t, tui.PaneStack, h.App.Focus())
	require.Contains(t, h.Status(), "Ln 1/4")

	// j moves the cursor, and selects nothing.
	h.Key("j", "j")
	require.Contains(t, h.Status(), "Ln 3/4")
	require.Empty(t, h.Session.CallsOf("SelectFrame"))
	require.Equal(t, 0, h.Session.Selection().Frame)

	h.Key("enter")
	require.Equal(t, [][]any{{2}}, stackCalls(h.Session.CallsOf("SelectFrame")))
	require.Equal(t, 2, h.Session.Selection().Frame)
	lines := stackLines(h, area)
	require.Equal(t, "   count     wc.b3:12", lines[0])
	require.Equal(t, " ▶ map       <native>", lines[2])
	require.Contains(t, h.Status(), "<native>", "the status bar has the selected frame")
	require.Equal(t, 1, h.Executor.ViewCleared(), "the commands go back to the selected frame")

	// Enter on the frame that is selected asks for nothing.
	h.Key("enter")
	require.Len(t, h.Session.CallsOf("SelectFrame"), 1)

	// K and J are the root's: the pane follows, mark and cursor.
	h.Key("K")
	require.Equal(t, " ▶ main      wc.b3:21", stackLines(h, area)[3])
	require.Contains(t, h.Status(), "Ln 4/4")
	h.Key("J", "J")
	require.Equal(t, " ▶ <lambda>  wc.b3:21", stackLines(h, area)[1])
	require.Contains(t, h.Status(), "Ln 2/4")

	// The cursor moves on its own: only the selection brings it back.
	h.Key("G")
	require.Contains(t, h.Status(), "Ln 4/4")
	require.Equal(t, 1, h.Session.Selection().Frame)
	h.Key("K")
	require.Equal(t, 2, h.Session.Selection().Frame)
	require.Contains(t, h.Status(), "Ln 3/4")
}

// Another coroutine has another stack: the pane shows it when the session selects the coroutine.
func TestStackFollowsTheCoroutine(t *testing.T) {
	h := stackStopped(t, 120, 40)
	area := stackArea(t, 120, 40)
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"}, client.Coroutine{ID: 2, Name: "co 2: worker"})
	h.Session.SetStack(dap.StackFrame{Id: 9, Name: "work", Line: 31, Source: stackWC}, dap.StackFrame{Id: 10, Name: "<lambda>", Line: 30, Source: stackWC})
	h.Key("]", "c")
	require.Equal(t, [][]any{{2}}, stackCalls(h.Session.CallsOf("SelectCoroutine")))
	lines := stackLines(h, area)
	require.Equal(t, " ▶ work      wc.b3:31", lines[0])
	require.Equal(t, "   <lambda>  wc.b3:30", lines[1])
}

// A click on a row selects its frame, and puts the focus on the pane; the wheel scrolls the rows and
// leaves the selection where it is.
func TestStackMouse(t *testing.T) {
	h := stackStopped(t, 120, 40)
	area := stackArea(t, 120, 40)
	h.Click(area.X+4, area.Y+3)
	require.Equal(t, tui.PaneStack, h.App.Focus())
	require.Equal(t, [][]any{{3}}, stackCalls(h.Session.CallsOf("SelectFrame")))
	require.Equal(t, " ▶ main      wc.b3:21", stackLines(h, area)[3])
	h.Click(area.X+4, area.Y+8) // Below the last frame.
	require.Len(t, h.Session.CallsOf("SelectFrame"), 1)

	// Thirty frames in the eleven rows of the area.
	frames := make([]dap.StackFrame, 30)
	for i := range frames {
		frames[i] = dap.StackFrame{Id: i + 1, Name: fmt.Sprintf("fn%02d", i), Line: i + 1, Source: stackWC}
	}
	h.Session.SetStack(frames...)
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	require.Equal(t, " ▶ fn00  wc.b3:1", stackLines(h, area)[0])
	h.WheelDown(area.X+4, area.Y+2)
	require.Equal(t, "   fn03  wc.b3:4", stackLines(h, area)[0])
	require.Equal(t, 0, h.Session.Selection().Frame, "the wheel selects nothing")
	h.WheelUp(area.X+4, area.Y+2)
	require.Equal(t, " ▶ fn00  wc.b3:1", stackLines(h, area)[0])
}

// With no stack the pane says why: the program has not started, runs, or has exited. A stack that the
// session was given only the first frames of ends with a row that says so, which selects nothing.
func TestStackWithoutFramesAndWithMore(t *testing.T) {
	h := tuitest.New(t, stackConfig(), 120, 40)
	area := stackArea(t, 120, 40)
	require.Equal(t, "   not started", stackLines(h, area)[0])

	h = stackStopped(t, 120, 40)
	h.Session.Run()
	h.Settle()
	require.Equal(t, "   running", stackLines(h, area)[0])
	require.Equal(t, "", stackLines(h, area)[1])
	h.Session.SetStack(stackFrames()...)
	h.Session.Stop(client.StopInfo{Reason: "pause"})
	h.Settle()
	require.Equal(t, " ▶ count     wc.b3:12", stackLines(h, area)[0])
	h.Session.Exit(0)
	h.Settle()
	require.Equal(t, "   exited", stackLines(h, area)[0])

	h, s := stackScripted(t, 120, 40)
	s.total = 12
	s.SetStack(stackFrames()...)
	s.Stop(client.StopInfo{Reason: "step"})
	s.settle(h)
	lines := stackLines(h, area)
	require.Equal(t, "   … 8 more frames (not loaded)", lines[4])
	h.Key("ctrl+w", "4", "G", "enter")
	require.Contains(t, h.Status(), "8 more frames")
	require.Empty(t, s.CallsOf("SelectFrame"))
}

// The search of the Scroller looks in the text of the frames, which is what the pane draws after the mark.
func TestStackSearch(t *testing.T) {
	h := stackStopped(t, 120, 40)
	h.Key("ctrl+w", "4", "/")
	h.Type("native")
	h.Key("enter")
	require.Contains(t, h.Status(), "/native [1/1]")
	h.Key("esc")
	require.Contains(t, h.Status(), "Ln 3/4", "the cursor stays on the match")
}

// What the debuggee calls its frames, files and coroutines, and what it says of a breakpoint, cannot
// change the title or the colors of the terminal, or move its cursor (spec 16.4), in any of the panes.
// The text is in the second row of each, since the Scroller draws the row of the cursor without any
// escape sequence, and the first row has the cursor.
func TestStackHostileTextInTheTabbedPanes(t *testing.T) {
	const evil = "x\x1b]0;pwned\x07\x1b[31my\x1b[2Jz\x1b[8;1;1t"
	h, s := stackScripted(t, 120, 40)
	file := &dap.Source{Name: evil, Path: evil}
	s.SetCoroutines(
		client.Coroutine{ID: 1, Name: "main"},
		client.Coroutine{ID: 2, Name: evil, State: evil, BlockedIn: evil, Top: &dap.StackFrame{Name: evil, Line: 1, Source: file}},
	)
	s.SetStack(dap.StackFrame{Id: 1, Name: "ok", Line: 1, Source: stackWC}, dap.StackFrame{Id: 2, Name: evil, Line: 1, Source: file})
	s.setBreakpoints(
		client.Breakpoint{ID: 1, Kind: client.FunctionBreakpoint, Function: "ok", Enabled: true, Verified: true},
		client.Breakpoint{ID: 2, Kind: client.FunctionBreakpoint, Function: evil, Enabled: true, Message: evil},
	)
	s.Stop(client.StopInfo{Reason: "step"})
	s.settle(h)

	area := stackArea(t, 120, 40)
	for i, pane := range []string{"4", "5", "6"} {
		h.Key("ctrl+w", pane)
		require.Contains(t, stackLines(h, area)[1], "xyz", "pane %d", i)
		for _, bad := range []string{"pwned", "\x1b]", "\x1b[31m", "\x1b[2J", "\x1b[8;"} {
			require.NotContains(t, h.Styled(), bad, "pane %d", i)
		}
	}
}

// The Stack pane at the size of the plan, with the frames of the mock-up of the spec.
func TestStackFrame(t *testing.T) {
	h := stackStopped(t, 120, 40)
	h.Key("ctrl+w", "4")
	tuitest.RequireGolden(t, h.Frame())
}
