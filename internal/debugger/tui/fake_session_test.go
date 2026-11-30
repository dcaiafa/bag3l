package tui_test

import (
	"context"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// The tests of what the fake session of package tuitest makes, which the tests of the panes that show them
// used to do with a session of their own: the hits that a stop counts, a breakpoint that the debuggee could
// not bind, and a stack that has more frames than it was given. They look at the panes of the tabbed area.

// A stop that names breakpoints counts a hit for each of them, as the real session does, and the Breakpoints
// pane shows it at the stop, though no notification says that the list changed; Unbind makes the entry that
// the debuggee could not bind, which the pane marks and says why.
func TestTheFakeSessionCountsHitsAndLeavesBreakpointsUnbound(t *testing.T) {
	h := tuitest.New(t, stackConfig(), 160, 50) // The pane is wide enough for the whole of the rows.
	area := stackArea(t, 160, 50)
	ctx := context.Background()
	_, err := h.Session.AddSourceBreakpoint(ctx, "wc.b3", 11, 0)
	require.NoError(t, err)
	_, err = h.Session.AddFunctionBreakpoint(ctx, "nosuch")
	require.NoError(t, err)
	_, err = h.Session.AddSourceBreakpoint(ctx, "wc.b3", 13, 7)
	require.NoError(t, err)
	require.NoError(t, h.Session.Unbind(2, "no function"))
	require.ErrorIs(t, h.Session.Unbind(9, "no such breakpoint"), client.ErrNoSuchBreakpoint)
	h.Settle()
	h.Key("ctrl+w", "6")
	require.Equal(t, []string{
		" ● 1  line   wc.b3:11    hits 0",
		" ◌ 2  func   nosuch      hits 0  not bound: no function",
		" ● 3  line   wc.b3:13:7  hits 0",
	}, stackLines(h, area)[:3])
	require.False(t, h.Session.Breakpoints()[1].Verified)
	require.Equal(t, client.Location{}, h.Session.Breakpoints()[1].Bound)

	h.Session.SetStack(stackFrames()...)
	h.Session.Stop(client.StopInfo{Reason: "breakpoint", Breakpoints: []int{1, 3}})
	h.Settle()
	require.Equal(t, []string{
		" ● 1  line   wc.b3:11    hits 1",
		" ◌ 2  func   nosuch      hits 0  not bound: no function",
		" ● 3  line   wc.b3:13:7  hits 1",
	}, stackLines(h, area)[:3])

	h.Session.Run()
	h.Settle()
	h.Session.SetStack(stackFrames()...)
	h.Session.Stop(client.StopInfo{Reason: "breakpoint", Breakpoints: []int{1}})
	h.Settle()
	h.Session.Run()
	h.Settle()
	h.Session.SetStack(stackFrames()...)
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	require.Equal(t, []string{
		" ● 1  line   wc.b3:11    hits 2",
		" ◌ 2  func   nosuch      hits 0  not bound: no function",
		" ● 3  line   wc.b3:13:7  hits 1",
	}, stackLines(h, area)[:3], "a stop that names none counts none")
}

// A stack that has more frames than the session was given says so: the Stack pane has the row of the frames
// that are not loaded, as it does for the real session, which fetches a page of them. The total is the
// stop's, as the frames are: the next stop has the frames that it is given.
func TestTheFakeSessionHasAStackThatIsLongerThanItsFrames(t *testing.T) {
	h := tuitest.New(t, stackConfig(), 120, 40)
	area := stackArea(t, 120, 40)
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})

	h.Session.SetStackTotal(12) // Before the frames, or after them: it is the same.
	h.Session.SetStack(stackFrames()...)
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	require.Equal(t, 12, h.Session.Stack().Total)
	require.Len(t, h.Session.Stack().Frames, 4)
	require.Equal(t, "   … 8 more frames (not loaded)", stackLines(h, area)[4])

	h.Session.Run()
	h.Settle()
	require.Zero(t, h.Session.Stack().Total, "the stack went with the stop")
	h.Session.SetStack(stackFrames()...)
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	require.Equal(t, 4, h.Session.Stack().Total)
	require.Equal(t, "", stackLines(h, area)[4])

	h.Session.SetStackTotal(2) // Fewer than the frames that it has: they are the stack.
	require.Equal(t, 4, h.Session.Stack().Total)
}
