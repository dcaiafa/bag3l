package cmds_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/stretchr/testify/require"
)

// watch adds a watchpoint to the breakpoint list, as an entry whose target is of the kind
// data, and the stop at it has the old and the new value, with the id of the entry, and
// counts a hit. A location that cannot be watched is an error of its own class, and sets
// nothing; and the command needs a stop, which a program that runs does not have.
func TestWatch(t *testing.T) {
	src := `var g = 0

func main() {
	g = g + 1
	g = g + 1
	print(g)
}
`
	d := startDebuggee(t, src)
	ex, _ := d.stoppedAtEntry(t.Context())

	added := run[cmds.WatchpointAdded](t, ex, "watch g").Breakpoint
	require.Equal(t, cmds.Breakpoint{
		ID:          1,
		Target:      cmds.Target{Kind: cmds.TargetData, Expr: "g"},
		Enabled:     true,
		Verified:    true,
		Description: "g (global of main)",
	}, added)

	// What cannot be watched is refused, with the reason, and what does not compile is an
	// error of the evaluation; neither adds an entry.
	refused := fail(t, ex, "watch 1 + 2")
	require.ErrorIs(t, refused, cmds.ErrNotWatchable)
	require.ErrorContains(t, refused, "1 + 2 is not a variable")
	require.ErrorIs(t, fail(t, ex, "watch nosuch"), client.ErrEvalCompile)
	require.Len(t, run[cmds.BreakpointList](t, ex, "breakpoints").Breakpoints, 1)

	// The first change is the initialization of the global. The next is the program's: the
	// stop has the id of the entry and the values, and the list counts the hit.
	require.Equal(t, "data breakpoint", run[cmds.Stop](t, ex, "continue").Reason)
	stop := run[cmds.Stop](t, ex, "continue")
	require.Equal(t, "data breakpoint", stop.Reason)
	require.Equal(t, []int{1}, stop.Breakpoints)
	require.Equal(t, []cmds.StopChange{{
		Breakpoint: 1,
		Expr:       "g",
		Old:        cmds.DataValue{Value: "0", Type: "Int"},
		New:        cmds.DataValue{Value: "1", Type: "Int"},
	}}, stop.Changes)
	listed := run[cmds.BreakpointList](t, ex, "breakpoints").Breakpoints
	require.Equal(t, 2, listed[0].Hits)

	// A watchpoint is deleted, disabled and enabled like any breakpoint.
	require.Equal(t, cmds.Toggled{Enabled: false, IDs: []int{1}}, run[cmds.Toggled](t, ex, "disable 1"))
	require.Equal(t, cmds.Toggled{Enabled: true, IDs: []int{1}}, run[cmds.Toggled](t, ex, "enable 1"))
	require.Equal(t, cmds.Deleted{IDs: []int{1}}, run[cmds.Deleted](t, ex, "delete 1"))
	require.Equal(t, cmds.Exited{ExitCode: 0}, run[cmds.Exited](t, ex, "continue"))

	// A program that runs has no frame to look in.
	running := startDebuggee(t, blocking)
	rex, _ := running.running(t.Context())
	require.ErrorIs(t, fail(t, rex, "watch x"), client.ErrNotStopped)
}
