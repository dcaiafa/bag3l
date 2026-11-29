package cmds_test

import (
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/stretchr/testify/require"
)

// requireAt requires the stop to be at a line of a function.
func requireAt(t *testing.T, stop cmds.Stop, function string, line int) {
	t.Helper()
	require.NotNil(t, stop.Frame, "%+v", stop)
	require.Equal(t, function, stop.Frame.Function, "%+v", stop.Frame)
	require.Equal(t, line, stop.Frame.Line, "%+v", stop.Frame)
}

// breakAndRun sets a breakpoint on the line of the program that has the text, and runs
// the program to it.
func breakAndRun(t *testing.T, ex *cmds.Executor, text string) cmds.Stop {
	t.Helper()
	run[cmds.BreakpointAdded](t, ex, fmt.Sprintf("break %d", lineOf(t, program, text)))
	return run[cmds.Stop](t, ex, "continue")
}

// continue, next, step and finish each wait for the stop that they end in, and answer
// it: the reason, the coroutine, the breakpoints that were hit and the frame. finish
// also answers $ret.
func TestContinueAndTheLineSteps(t *testing.T) {
	d := startDebuggee(t, program)
	ex, _ := d.stoppedAtEntry(t.Context())

	stop := breakAndRun(t, ex, "var n = twice(base)")
	require.Equal(t, "breakpoint", stop.Reason)
	require.Equal(t, 1, stop.Coroutine)
	require.Equal(t, []int{1}, stop.Breakpoints)
	requireAt(t, stop, "main", lineOf(t, program, "var n = twice(base)"))
	require.True(t, stop.Frame.Selected)

	stop = run[cmds.Stop](t, ex, "step") // Into the call.
	require.Equal(t, "step", stop.Reason)
	require.Empty(t, stop.Breakpoints)
	requireAt(t, stop, "twice", lineOf(t, program, "var y = add(x, x)"))

	stop = run[cmds.Stop](t, ex, "s")
	requireAt(t, stop, "add", lineOf(t, program, "var sum = a + b"))

	stop = run[cmds.Stop](t, ex, "next") // Over a line.
	requireAt(t, stop, "add", lineOf(t, program, "return sum"))
	require.Empty(t, stop.Ret, "only finish has $ret")

	stop = run[cmds.Stop](t, ex, "finish")
	require.Equal(t, "step", stop.Reason)
	requireAt(t, stop, "twice", lineOf(t, program, "var y = add(x, x)"))
	require.Equal(t, []cmds.Value{{Name: "$ret[0]", Value: "20", Type: "Int"}}, stop.Ret)

	stop = run[cmds.Stop](t, ex, "n")
	requireAt(t, stop, "twice", lineOf(t, program, "return y"))
	require.Empty(t, stop.Ret, "$ret is gone when the program has run again")
}

// nexts stops at every statement, also at the second of two on a line, and steps goes
// into a call as step does.
func TestStatementSteps(t *testing.T) {
	d := startDebuggee(t, program)
	ex, _ := d.stoppedAtEntry(t.Context())
	twoLine := lineOf(t, program, "var p = 1; var q = 2")

	first := breakAndRun(t, ex, "var p = 1; var q = 2")
	requireAt(t, first, "main", twoLine)
	second := run[cmds.Stop](t, ex, "nexts")
	requireAt(t, second, "main", twoLine)
	require.Greater(t, second.Frame.Column, first.Frame.Column, "the second statement of the line")

	requireAt(t, run[cmds.Stop](t, ex, "nexts"), "main", lineOf(t, program, "var n = twice(base)"))
	requireAt(t, run[cmds.Stop](t, ex, "steps"), "twice", lineOf(t, program, "var y = add(x, x)"))
}

// nexti and stepi move by one instruction, and the call of a line is one of them:
// nexti steps over it and stepi enters it.
func TestInstructionSteps(t *testing.T) {
	callLine := lineOf(t, program, "var n = twice(base)")
	for _, tt := range []struct {
		command string
		enters  bool
	}{
		{"nexti", false},
		{"stepi", true},
	} {
		t.Run(tt.command, func(t *testing.T) {
			d := startDebuggee(t, program)
			ex, _ := d.stoppedAtEntry(t.Context())
			breakAndRun(t, ex, "var n = twice(base)")

			entered, last := false, ""
			for range 10 {
				stop := run[cmds.Stop](t, ex, tt.command)
				require.Equal(t, "step", stop.Reason)
				require.NotEqual(t, last, stop.Frame.Address)
				last = stop.Frame.Address
				entered = stop.Frame.Function == "twice"
				if entered || stop.Frame.Line != callLine {
					break
				}
			}
			require.Equal(t, tt.enters, entered)
		})
	}
}

// A step with a count is repeated, and ends early at a stop that is not the end of a
// step: the second of three steps here runs into a breakpoint in the call that it
// steps over, and that is the stop that is reported.
func TestStepsWithACount(t *testing.T) {
	d := startDebuggee(t, program)
	ex, _ := d.stoppedAtEntry(t.Context())
	run[cmds.BreakpointAdded](t, ex, "break add")

	stop := run[cmds.Stop](t, ex, "next 2")
	require.Equal(t, "step", stop.Reason)
	requireAt(t, stop, "main", lineOf(t, program, "var p = 1; var q = 2"))

	stop = run[cmds.Stop](t, ex, "next 3")
	require.Equal(t, "function breakpoint", stop.Reason)
	require.Equal(t, []int{1}, stop.Breakpoints)
	requireAt(t, stop, "add", lineOf(t, program, "var sum = a + b"))
}

// pause stops a program that runs and answers the stop, and one that is stopped is
// the answer as it is. The program then runs to its end.
func TestPause(t *testing.T) {
	d := startDebuggee(t, blocking)
	ex, _ := d.running(t.Context())

	stop := run[cmds.Stop](t, ex, "pause")
	require.Equal(t, "pause", stop.Reason)
	require.Equal(t, 1, stop.Coroutine)
	requireAt(t, stop, "main", lineOf(t, blocking, "dbg.block()")) // The caller of the native function.
	require.Equal(t, stop, run[cmds.Stop](t, ex, "pause"))

	d.sess.Unblock()
	require.Equal(t, cmds.Exited{ExitCode: 0}, run[cmds.Exited](t, ex, "continue"))
	require.Equal(t, "done\n", d.sess.Output())
}

// kill ends a program that runs, which is an error, and waits for it to exit and for the
// debuggee to close the connection: when it returns the session is over, and a command
// that follows does not race with the close. What needs a program fails with the reason
// after that.
func TestKill(t *testing.T) {
	d := startDebuggee(t, blocking)
	ex, s := d.running(t.Context())

	require.Equal(t, cmds.Exited{ExitCode: 1}, run[cmds.Exited](t, ex, "kill"))
	select {
	case <-s.Conn().Done():
	default:
		t.Fatal("kill returned before the debuggee closed the connection")
	}
	require.ErrorIs(t, fail(t, ex, "kill"), client.ErrExited)
	require.ErrorIs(t, fail(t, ex, "bt"), client.ErrExited)
	require.ErrorContains(t, fail(t, ex, "continue"), "exited")
}

// detach leaves the program running, whether it is stopped or runs: it goes on to its
// end, without the breakpoints.
func TestDetach(t *testing.T) {
	t.Run("stopped", func(t *testing.T) {
		d := startDebuggee(t, program)
		ex, _ := d.stoppedAtEntry(t.Context())
		run[cmds.BreakpointAdded](t, ex, "break add")

		require.Equal(t, cmds.Detached{}, run[cmds.Detached](t, ex, "detach"))
		d.sess.Unblock()
		require.NoError(t, d.sess.WaitExit())
		require.Equal(t, "20 1 2\n", d.sess.Output())
	})

	t.Run("running", func(t *testing.T) {
		d := startDebuggee(t, blocking)
		ex, _ := d.running(t.Context())

		require.Equal(t, cmds.Detached{}, run[cmds.Detached](t, ex, "detach"))
		d.sess.Unblock()
		require.NoError(t, d.sess.WaitExit())
		require.Equal(t, "done\n", d.sess.Output())
	})
}

// quit in attach mode detaches, after the user agrees if the program is stopped, which
// detaching makes run. In launch mode it ends the program, and asks nothing.
func TestQuit(t *testing.T) {
	t.Run("attach, stopped", func(t *testing.T) {
		d := startDebuggee(t, program)
		ex, s := d.stoppedAtEntry(t.Context())

		ask := run[cmds.ConfirmationNeeded](t, ex, "quit")
		require.Equal(t, cmds.ConfirmationNeeded{Command: "quit", Action: cmds.ConfirmDetachStopped}, ask)
		require.Equal(t, client.StateStopped, s.State().Kind, "nothing was done")

		res, err := ex.ExecuteConfirmed(t.Context(), parse(t, "quit"))
		require.NoError(t, err)
		require.Equal(t, cmds.Quit{Detached: true}, res)
		d.sess.Unblock()
		require.NoError(t, d.sess.WaitExit())
	})

	t.Run("attach, running", func(t *testing.T) {
		d := startDebuggee(t, blocking)
		ex, _ := d.running(t.Context())

		require.Equal(t, cmds.Quit{Detached: true}, run[cmds.Quit](t, ex, "q"))
		d.sess.Unblock()
		require.NoError(t, d.sess.WaitExit())
	})

	t.Run("launch, stopped", func(t *testing.T) {
		d := startDebuggee(t, program)
		ex, _ := d.stoppedAtEntryWith(t.Context(), &fakeLaunch{})

		require.Equal(t, cmds.Quit{Killed: true}, run[cmds.Quit](t, ex, "quit"))
		require.Error(t, d.sess.WaitExit(), "the program was terminated")
	})

	t.Run("after the exit", func(t *testing.T) {
		d := startDebuggee(t, blocking)
		ex, _ := d.running(t.Context())
		run[cmds.Exited](t, ex, "kill")
		require.Equal(t, cmds.Quit{}, run[cmds.Quit](t, ex, "quit"))
	})
}
