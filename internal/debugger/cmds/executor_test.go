package cmds_test

import (
	"context"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/stretchr/testify/require"
)

// fakeLaunch is the Launch of a test. It records what it is asked to do, and restarts
// by attaching the session to the debuggee next, which has not started the program.
type fakeLaunch struct {
	sess    *client.Session
	next    *debuggee
	signals []string
	stdin   []string
}

func (l *fakeLaunch) Restart(ctx context.Context) error {
	err := l.sess.Reattach(ctx, l.next.connect(ctx, true))
	if err != nil {
		return err
	}
	return l.sess.Start(ctx)
}

func (l *fakeLaunch) Signal(ctx context.Context, name string) error {
	l.signals = append(l.signals, name)
	return nil
}

func (l *fakeLaunch) Stdin(ctx context.Context, text string) error {
	l.stdin = append(l.stdin, text)
	return nil
}

// While the program runs, the commands that need a stop fail with an error that says
// so, and the ones that do not, the breakpoint commands and pause, work (spec 14).
func TestCommandsThatNeedAStopFailWhileTheProgramRuns(t *testing.T) {
	d := startDebuggee(t, blocking)
	ex, _ := d.running(t.Context())

	for _, line := range []string{
		"continue", "next", "step", "finish", "nexts", "steps", "nexti", "stepi",
		"backtrace", "bt -a", "frame", "frame 1", "up", "down", "coroutines", "coroutine", "coroutine 1",
		"break", "break 4", "clear +1", // A line of the selected frame.
	} {
		err := fail(t, ex, line)
		require.ErrorIs(t, err, client.ErrNotStopped, line)
		require.ErrorContains(t, err, "running", line)
	}

	added := run[cmds.BreakpointAdded](t, ex, "break main.b3:5")
	require.True(t, added.Breakpoint.Verified, added.Breakpoint.Message)
	require.Len(t, run[cmds.BreakpointList](t, ex, "breakpoints").Breakpoints, 1)
	require.Equal(t, cmds.Toggled{Enabled: false, IDs: []int{1}}, run[cmds.Toggled](t, ex, "disable 1"))
	run[cmds.Toggled](t, ex, "enable 1")
	run[cmds.Deleted](t, ex, "delete 1")

	require.Equal(t, "pause", run[cmds.Stop](t, ex, "pause").Reason)
	run[cmds.Backtrace](t, ex, "bt") // Now it has a stack to show.
}

// A wait that the context ends returns at once with the error of the context, which is
// no failure of the session: the program still runs and the session is as it was, so
// the front end that cancels the wait on Ctrl-C goes on with pause.
func TestCancelledWaitLeavesTheSessionUsable(t *testing.T) {
	d := startDebuggee(t, blocking)
	ex, s := d.stoppedAtEntry(t.Context())
	sub := s.Subscribe()
	defer sub.Unsubscribe()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd := parse(t, "continue")
	waiting := make(chan error, 1)
	go func() {
		_, err := ex.Execute(ctx, cmd)
		waiting <- err
	}()
	for n := range sub.C() { // The program runs, and blocks.
		change, ok := n.(client.StateChanged)
		if ok && change.State.Kind == client.StateRunning {
			break
		}
	}
	d.sess.WaitBlocked(1)
	cancel()

	err := receive(t, waiting)
	require.ErrorIs(t, err, context.Canceled)
	var failure *cmds.Error
	require.ErrorAs(t, err, &failure)
	require.Equal(t, "continue", failure.Command)
	require.Equal(t, client.StateRunning, s.State().Kind, "the program was not told anything")

	// The session is usable: the program is paused, and then runs to its end.
	require.Equal(t, "pause", run[cmds.Stop](t, ex, "pause").Reason)
	d.sess.Unblock()
	require.Equal(t, cmds.Exited{ExitCode: 0}, run[cmds.Exited](t, ex, "continue"))
}

// The commands that wait for evaluation and for the error filters are not available
// yet, and neither are the ones of launch mode when nothing launched the debuggee.
func TestCommandsThatAreNotAvailable(t *testing.T) {
	d := startDebuggee(t, program)
	ex, _ := d.stoppedAtEntry(t.Context())

	for _, line := range []string{
		"print 1", "set x = 1", "whatis x", "display x", "undisplay", "watch x", "catch", "catch throw on",
	} {
		require.ErrorIs(t, fail(t, ex, line), cmds.ErrNotAvailableYet, line)
	}
	for _, line := range []string{"restart", "signal int", "stdin hello"} {
		require.ErrorIs(t, fail(t, ex, line), cmds.ErrLaunchOnly, line)
	}
}

// T4.3b replaces the placeholder that answers the commands that are left, and this
// test goes with it.
func TestPlaceholderCommands(t *testing.T) {
	d := startDebuggee(t, program)
	ex, _ := d.stoppedAtEntry(t.Context())

	for _, line := range []string{"locals", "globals", "list", "disassemble", "info sources", "status", "mode il", "help"} {
		require.ErrorIs(t, fail(t, ex, line), cmds.ErrNotAvailableYet, line)
	}
}

// The commands of launch mode go to the Launch, and restart waits for the new program
// to stop, as the commands that run the program do.
func TestLaunchCommands(t *testing.T) {
	first, second := startDebuggee(t, program), startDebuggee(t, program)
	launch := &fakeLaunch{next: second}
	ex, s := first.stoppedAtEntryWith(t.Context(), launch)
	launch.sess = s

	require.Equal(t, cmds.Signaled{Signal: "SIGINT"}, run[cmds.Signaled](t, ex, "signal int"))
	require.Equal(t, []string{"SIGINT"}, launch.signals)
	require.ErrorContains(t, fail(t, ex, "signal hup"), "SIGHUP")
	require.Equal(t, []string{"SIGINT"}, launch.signals, "a signal that is not supported is not sent")

	require.Equal(t, cmds.StdinSent{Bytes: 6}, run[cmds.StdinSent](t, ex, "stdin hello"))
	require.Equal(t, []string{"hello\n"}, launch.stdin)

	stop := run[cmds.Stop](t, ex, "restart")
	require.Equal(t, "entry", stop.Reason)
	requireAt(t, stop, "main", lineOf(t, program, "var base = 10"))
	status, err := s.Conn().Status(t.Context())
	require.NoError(t, err)
	require.Equal(t, "stopped", status.State, "the session is attached to the second debuggee")
}
