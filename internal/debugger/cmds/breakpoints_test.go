package cmds_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/stretchr/testify/require"
)

// break takes a location in each of the forms of spec 15, and answers what was asked,
// where the debuggee bound it, and the function that place is in. The program is
// stopped at the first line of main, which is the current line.
func TestBreakLocations(t *testing.T) {
	d := startDebuggee(t, program)
	ex, _ := d.stoppedAtEntry(t.Context())
	source := func(l, col int) cmds.Target {
		return cmds.Target{Kind: cmds.TargetSource, File: "main.b3", Line: l, Column: col}
	}
	function := func(name string) cmds.Target { return cmds.Target{Kind: cmds.TargetFunction, Function: name} }

	tests := []struct {
		command string
		target  cmds.Target
		bound   cmds.Position // The place it was bound to: the file and line, and the column if it has one.
		in      string        // The function that has it.
	}{
		{"break", source(19, 0), cmds.Position{File: "main.b3", Line: 19}, "main"},
		{"break 22", source(22, 0), cmds.Position{File: "main.b3", Line: 22}, "main"},
		{"break +2", source(21, 0), cmds.Position{File: "main.b3", Line: 21}, "main"},
		{"b -1", source(18, 0), cmds.Position{File: "main.b3", Line: 19}, "main"}, // "func main" has no statement: the next line.
		{"break ./main.b3:10", source(10, 0), cmds.Position{File: "main.b3", Line: 10}, "twice"},
		{"break main.b3:21:13", source(21, 13), cmds.Position{File: "main.b3", Line: 21, Column: 13}, "main"}, // The second statement.
		{"break twice", function("twice"), cmds.Position{File: "main.b3", Line: 10}, "twice"},
		{"break main.add", function("main.add"), cmds.Position{File: "main.b3", Line: 5}, "add"},
	}
	for i, tt := range tests {
		bp := run[cmds.BreakpointAdded](t, ex, tt.command).Breakpoint
		require.Equal(t, i+1, bp.ID, tt.command)
		require.Equal(t, tt.target, bp.Target, tt.command)
		require.True(t, bp.Enabled && bp.Verified, "%s: %s", tt.command, bp.Message)
		require.Equal(t, tt.bound.File, bp.Bound.File, tt.command)
		require.Equal(t, tt.bound.Line, bp.Bound.Line, tt.command)
		if tt.bound.Column != 0 {
			require.Equal(t, tt.bound.Column, bp.Bound.Column, tt.command)
		}
		require.Equal(t, tt.in, bp.InFunction, tt.command)
	}

	// An address is an instruction breakpoint, whether it is written in hex or as an
	// instruction of a function.
	frame := run[cmds.SelectedFrame](t, ex, "frame").Frame
	bp := run[cmds.BreakpointAdded](t, ex, "break *"+frame.Address).Breakpoint
	require.Equal(t, cmds.Target{Kind: cmds.TargetInstruction, Address: frame.Address}, bp.Target)
	require.Equal(t, "main", bp.InFunction)
	require.Equal(t, frame.Line, bp.Bound.Line)

	bp = run[cmds.BreakpointAdded](t, ex, "break *add+2").Breakpoint
	require.Equal(t, cmds.TargetInstruction, bp.Target.Kind)
	require.True(t, strings.HasSuffix(bp.Target.Address, "000002"), bp.Target.Address)
	require.Equal(t, "add", bp.InFunction)
	require.Equal(t, 5, bp.Bound.Line)

	// What cannot be bound is listed all the same, unverified, and says why. What
	// cannot be resolved is an error.
	bp = run[cmds.BreakpointAdded](t, ex, "break nowhere.b3:3").Breakpoint
	require.False(t, bp.Verified)
	require.NotEmpty(t, bp.Message)
	require.ErrorContains(t, fail(t, ex, "break *add+99"), "instructions")
	require.ErrorContains(t, fail(t, ex, "break *nothing+1"), "no function")
	require.ErrorContains(t, fail(t, ex, "break -30"), "before the start")
}

// The list shows the hits, disable and enable toggle, and delete and clear remove, by
// id and by location. delete without an id asks to be confirmed.
func TestBreakpointListAndEdits(t *testing.T) {
	d := startDebuggee(t, program)
	ex, _ := d.stoppedAtEntry(t.Context())
	run[cmds.BreakpointAdded](t, ex, fmt.Sprintf("break %d", lineOf(t, program, "var n = twice(base)")))
	run[cmds.BreakpointAdded](t, ex, "break add")
	run[cmds.BreakpointAdded](t, ex, "break main.b3:8") // A blank line: it is bound to line 10.
	listed := func() []cmds.Breakpoint { return run[cmds.BreakpointList](t, ex, "breakpoints").Breakpoints }
	enabled := func() []bool {
		var got []bool
		for _, bp := range listed() {
			got = append(got, bp.Enabled)
		}
		return got
	}

	require.Equal(t, cmds.Toggled{Enabled: false, IDs: []int{2, 3}}, run[cmds.Toggled](t, ex, "disable 2 3"))
	require.Equal(t, []bool{true, false, false}, enabled())
	require.Equal(t, cmds.Toggled{Enabled: true, IDs: []int{3}}, run[cmds.Toggled](t, ex, "enable 3"))
	require.Equal(t, []bool{true, false, true}, enabled())
	require.ErrorIs(t, fail(t, ex, "enable 9"), client.ErrNoSuchBreakpoint)

	stop := run[cmds.Stop](t, ex, "continue")
	require.Equal(t, []int{1}, stop.Breakpoints)
	require.Equal(t, 1, listed()[0].Hits)
	require.Zero(t, listed()[2].Hits)

	require.Equal(t, cmds.Deleted{IDs: []int{1}}, run[cmds.Deleted](t, ex, "delete 1"))
	require.ErrorIs(t, fail(t, ex, "delete 1"), client.ErrNoSuchBreakpoint)
	require.ErrorIs(t, fail(t, ex, "delete 3 99"), client.ErrNoSuchBreakpoint)
	require.Len(t, listed(), 2, "a refusal deletes nothing")

	// clear deletes what is at a location: by a line, which is the one that was asked
	// for or the one that the breakpoint was bound to, or by function.
	require.Equal(t, cmds.Deleted{IDs: []int{3}}, run[cmds.Deleted](t, ex, "clear main.b3:10"))
	require.Equal(t, cmds.Deleted{IDs: []int{2}}, run[cmds.Deleted](t, ex, "clear add"))
	require.ErrorContains(t, fail(t, ex, "clear twice"), "no breakpoint at twice")
	require.Empty(t, listed())

	run[cmds.BreakpointAdded](t, ex, "break 23")
	run[cmds.BreakpointAdded](t, ex, "break 20")
	ask := run[cmds.ConfirmationNeeded](t, ex, "delete")
	require.Equal(t, cmds.ConfirmationNeeded{Command: "delete", Action: cmds.ConfirmDeleteAll, Count: 2}, ask)
	require.Len(t, listed(), 2, "nothing was done")
	res, err := ex.ExecuteConfirmed(t.Context(), parse(t, "delete"))
	require.NoError(t, err)
	require.Equal(t, cmds.Deleted{IDs: []int{4, 5}}, res)
	require.Empty(t, listed())
	require.Equal(t, cmds.Deleted{IDs: []int{}}, run[cmds.Deleted](t, ex, "delete"), "nothing to delete asks nothing")
}

// The breakpoints can be edited after the program has exited (spec 9: they are recorded
// and patch nothing), also when the debuggee is gone: it closes the connection at the end
// of the session of a program that was killed. The list has the change, which is all
// there is to make, so the commands succeed; a new breakpoint is listed unverified, and
// says that the program has exited. What a command cannot do for other reasons it still
// cannot.
func TestBreakpointsAreEditedAfterTheProgramHasExited(t *testing.T) {
	t.Run("the debuggee is gone", func(t *testing.T) {
		d := startDebuggee(t, blocking)
		ex, s := d.running(t.Context())
		run[cmds.BreakpointAdded](t, ex, "break main.b3:5")
		require.Equal(t, cmds.Exited{ExitCode: 1}, run[cmds.Exited](t, ex, "kill"))
		receive(t, s.Conn().Done())

		added := run[cmds.BreakpointAdded](t, ex, "break main.b3:4").Breakpoint
		require.Equal(t, 2, added.ID)
		require.False(t, added.Verified)
		require.Equal(t, "the program has exited", added.Message)
		listed := run[cmds.BreakpointList](t, ex, "breakpoints").Breakpoints
		require.Len(t, listed, 2)
		require.Equal(t, added, listed[1])

		require.Equal(t, cmds.Toggled{Enabled: false, IDs: []int{1}}, run[cmds.Toggled](t, ex, "disable 1"))
		require.Equal(t, cmds.Toggled{Enabled: true, IDs: []int{1}}, run[cmds.Toggled](t, ex, "enable 1"))
		require.Equal(t, cmds.Deleted{IDs: []int{2}}, run[cmds.Deleted](t, ex, "delete 2"))
		require.Equal(t, cmds.Deleted{IDs: []int{1}}, run[cmds.Deleted](t, ex, "clear main.b3:5"))
		require.ErrorIs(t, fail(t, ex, "delete 9"), client.ErrNoSuchBreakpoint)

		run[cmds.BreakpointAdded](t, ex, "break main.b3:5")
		ask := run[cmds.ConfirmationNeeded](t, ex, "delete")
		require.Equal(t, cmds.ConfirmationNeeded{Command: "delete", Action: cmds.ConfirmDeleteAll, Count: 1}, ask)
		res, err := ex.ExecuteConfirmed(t.Context(), parse(t, "delete"))
		require.NoError(t, err)
		require.Equal(t, cmds.Deleted{IDs: []int{3}}, res)
		require.Empty(t, run[cmds.BreakpointList](t, ex, "breakpoints").Breakpoints)
	})

	// After an exit that the debuggee is still there to hear, it answers.
	t.Run("the debuggee is there", func(t *testing.T) {
		d := startDebuggee(t, blocking)
		ex, _ := d.running(t.Context())
		run[cmds.Stop](t, ex, "pause")
		d.sess.Unblock()
		require.Equal(t, cmds.Exited{ExitCode: 0}, run[cmds.Exited](t, ex, "continue"))

		added := run[cmds.BreakpointAdded](t, ex, "break main.b3:5").Breakpoint
		require.True(t, added.Verified, added.Message)
		require.Equal(t, 5, added.Bound.Line)
	})
}
