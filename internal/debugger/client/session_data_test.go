package client_test

import (
	"context"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// watchProgram has a global and a function whose local is watched: the frame of bump
// exits, and the watchpoint with it, while total goes on.
const watchProgram = `var total = 0

func bump() {
	var local = 1
	local = local + 1
	total = total + local
}

func main() {
	bump()
	bump()
	print(total)
}
`

// watchpointsOf returns the data breakpoints of the session's list, and watchpoints those
// of the debuggee's.
func watchpointsOf(s *client.Session) []client.Breakpoint {
	var list []client.Breakpoint
	for _, b := range s.Breakpoints() {
		if b.Kind == client.DataBreakpoint {
			list = append(list, b)
		}
	}
	return list
}

func watchpoints(eng *debugger.Engine) []debugger.Breakpoint {
	var list []debugger.Breakpoint
	for _, bp := range eng.Breakpoints() {
		if bp.Kind == debugger.BreakpointData {
			list = append(list, bp)
		}
	}
	return list
}

func ids(list []client.Breakpoint) []int {
	out := make([]int, len(list))
	for i, b := range list {
		out[i] = b.ID
	}
	return out
}

// hitsOf returns the hits that the list counts for the breakpoint.
func hitsOf(s *client.Session, id int) int {
	for _, b := range s.Breakpoints() {
		if b.ID == id {
			return b.Hits
		}
	}
	return -1
}

// watch asks the debuggee for the location of the lvalue in the selected frame, and adds a
// watchpoint for it, as the watch command does.
func watch(t *testing.T, s *client.Session, expr string) client.Breakpoint {
	t.Helper()
	ctx := t.Context()
	frame, ok := s.SelectedFrame()
	require.True(t, ok)

	var info dap.DataBreakpointInfoResponseBody
	err := s.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
		var err error
		info, err = conn.DataBreakpointInfo(ctx, dap.DataBreakpointInfoArguments{Name: expr, FrameId: frame.Id})
		return err
	})
	require.NoError(t, err)
	id, ok := info.DataId.(string)
	require.True(t, ok, "%s cannot be watched: %s", expr, info.Description)

	bp, err := s.AddDataBreakpoint(ctx, client.DataBreakpointRequest{Expr: expr, DataID: id, Description: info.Description})
	require.NoError(t, err)
	return bp
}

// A watchpoint is an entry of the breakpoint list like the others: it has an id of the same
// sequence, is told verified, counts its hits from the stops that name it, and a stop at it
// has what changed, with the id of the entry. The debuggee removes the one on a local when
// its frame exits, and the session drops the entry and says so, with its hit count. The
// others can be disabled, which sends the set without them, enabled and deleted.
func TestWatchpointsCountHitsAndAreRemovedWithTheirFrame(t *testing.T) {
	ctx := t.Context()
	d := startDebuggee(t, withFiles(map[string]string{dbgtest.MainFile: watchProgram}))
	s, sub := d.session(ctx)
	eng := d.sess.Engine()

	line := lineOf(t, watchProgram, "local = local + 1")
	source, err := s.AddSourceBreakpoint(ctx, dbgtest.MainFile, line, 0)
	require.NoError(t, err)
	require.NoError(t, s.Start(ctx))
	stopped := awaitNote[client.Stopped](t, sub)
	require.Equal(t, []int{source.ID}, stopped.Stop.Breakpoints)

	local := watch(t, s, "local")
	total := watch(t, s, "total")
	require.Equal(t, []int{source.ID + 1, source.ID + 2}, []int{local.ID, total.ID}, "the ids of the list are one sequence")
	require.Equal(t, client.DataBreakpoint, local.Kind)
	require.True(t, total.Verified, total.Message)
	require.Equal(t, "local", local.Expr)
	require.Equal(t, "total (global of main)", total.Description)
	require.Len(t, watchpointsOf(s), 2)

	// local changes first: the stop is for its watchpoint, which counts the hit, and has the
	// change, by the id of the list.
	require.NoError(t, s.Continue(ctx))
	stopped = awaitNoteWhere(t, sub, func(n client.Stopped) bool { return n.Stop.Reason == "data breakpoint" })
	require.NoError(t, stopped.Err)
	require.Equal(t, []int{local.ID}, stopped.Stop.Breakpoints)
	require.Equal(t, []client.DataChange{{
		Breakpoint: local.ID, Expr: "local",
		Old: client.DataValue{Value: "1", Type: "Int"}, New: client.DataValue{Value: "2", Type: "Int"},
	}}, stopped.Stop.Changes)
	require.Equal(t, "local changed", stopped.Stop.Description)
	require.Equal(t, "local: 1 → 2", stopped.Stop.Text)
	require.Equal(t, stopped.Stop.Changes, s.State().Stop.Changes, "the session keeps them while the program is stopped")
	require.Equal(t, 1, hitsOf(s, local.ID))
	require.Zero(t, hitsOf(s, total.ID))

	// Then total, and a program that is not stopped at one has no changes in its stop.
	require.NoError(t, s.Continue(ctx))
	stopped = awaitNoteWhere(t, sub, func(n client.Stopped) bool { return n.Stop.Reason == "data breakpoint" })
	require.Equal(t, []int{total.ID}, stopped.Stop.Breakpoints)
	require.Equal(t, "total", stopped.Stop.Changes[0].Expr)
	require.Equal(t, 1, hitsOf(s, total.ID))

	// The frame of bump exits, and with it the watchpoint on its local: the entry leaves
	// the list, with its hits, and the one on the global stays. The program stops at the
	// breakpoint in the second call, which has no change to tell.
	require.NoError(t, s.Continue(ctx))
	removed := awaitNote[client.WatchpointRemoved](t, sub)
	require.Equal(t, local.ID, removed.Breakpoint.ID)
	require.Equal(t, "local", removed.Breakpoint.Expr)
	require.Equal(t, 1, removed.Breakpoint.Hits)
	require.Equal(t, "the frame of the variable has exited", removed.Reason)
	awaitNote[client.BreakpointsChanged](t, sub)
	stopped = awaitNoteWhere(t, sub, func(n client.Stopped) bool { return n.Stop.Reason == "breakpoint" })
	require.Equal(t, []int{source.ID}, stopped.Stop.Breakpoints)
	require.Empty(t, stopped.Stop.Changes)
	require.Equal(t, []int{total.ID}, ids(watchpointsOf(s)))
	require.Len(t, watchpoints(eng), 1, "the debuggee has the one that is left")

	// Disabling sends the set without it, and the debuggee is not slowed any more; enabling
	// sends it again, and the entry has the hits it had.
	require.NoError(t, s.DisableBreakpoints(ctx, total.ID))
	require.Empty(t, watchpoints(eng))
	require.False(t, eng.TrapForTest())
	require.NoError(t, s.EnableBreakpoints(ctx, total.ID))
	require.Len(t, watchpoints(eng), 1)
	require.True(t, eng.TrapForTest())
	require.True(t, watchpointsOf(s)[0].Verified)
	require.Equal(t, 1, hitsOf(s, total.ID))

	require.NoError(t, s.DeleteBreakpoints(ctx, total.ID))
	require.Empty(t, watchpointsOf(s))
	require.Empty(t, watchpoints(eng))
	require.False(t, eng.TrapForTest())
}

// A watchpoint is tied to the program that runs, so a Reattach to another debuggee, which is
// what a restart is, does not carry it over: the entry stays in the list, not bound, with
// the message of the debuggee, which does not know the location, and the new debuggee has no
// watchpoint and is not slowed. The entry keeps its id and its hits, and is deleted like
// any other. A debuggee that kept its watchpoints, as one does when the connection to it
// is lost, still knows the location: the entry is bound to it again.
func TestWatchpointsAreNotCarriedToAnotherRun(t *testing.T) {
	ctx := t.Context()
	files := withFiles(map[string]string{dbgtest.MainFile: watchProgram})
	first, second := startDebuggee(t, files), startDebuggee(t, files)
	s, sub := first.session(ctx)

	_, err := s.AddSourceBreakpoint(ctx, dbgtest.MainFile, lineOf(t, watchProgram, "local = local + 1"), 0)
	require.NoError(t, err)
	require.NoError(t, s.Start(ctx))
	awaitNote[client.Stopped](t, sub)
	total := watch(t, s, "total")
	require.True(t, total.Verified, total.Message)
	require.NoError(t, s.Continue(ctx))
	awaitNoteWhere(t, sub, func(n client.Stopped) bool { return n.Stop.Reason == "data breakpoint" })
	require.Equal(t, 1, hitsOf(s, total.ID))

	// The same debuggee, over a new connection: it has the watchpoint still, and the set
	// that is sent names it again.
	require.NoError(t, s.Conn().Close())
	require.NoError(t, s.Reattach(ctx, first.connect(ctx)))
	require.Len(t, watchpoints(first.sess.Engine()), 1)
	kept := watchpointsOf(s)[0]
	require.True(t, kept.Verified, kept.Message)
	require.Equal(t, total.ID, kept.ID)
	require.Equal(t, 1, kept.Hits)

	// Another debuggee does not know it.
	require.NoError(t, s.Reattach(ctx, second.connect(ctx)))
	require.Empty(t, watchpoints(second.sess.Engine()))
	require.False(t, second.sess.Engine().TrapForTest())
	gone := watchpointsOf(s)
	require.Len(t, gone, 1)
	require.Equal(t, total.ID, gone[0].ID)
	require.False(t, gone[0].Verified)
	require.Contains(t, gone[0].Message, "does not know this data id")
	require.Equal(t, 1, gone[0].Hits)

	require.NoError(t, s.DeleteBreakpoints(ctx, total.ID))
	require.Empty(t, watchpointsOf(s))
}
