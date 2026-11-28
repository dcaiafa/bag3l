package client_test

import (
	"context"
	"net"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The tests of the session run a real engine behind a real server, as those of the
// connection do, and drive the session through its public API only.

// nativeProgram calls a callback from a native function (map), and then blocks in
// another native function, which is where a test pauses it.
const nativeProgram = `import "dbg"

func main() {
	var xs = [1, 2]
	xs | map(func(v) {
		return v * 10
	}) | print
	dbg.block()
}
`

// twoFiles is a program of two packages, so that breakpoints are in two files.
var twoFiles = map[string]string{
	dbgtest.MainFile: `import "//dep"

func main() {
	var a = 1
	var b = dep.get()
	print(a, b)
}
`,
	"dep/a.b3": `func get() {
	var x = 42
	return x
}
`,
}

// session makes a session over a connection to the debuggee, subscribes to it, and
// closes it when the test ends.
func (d *debuggee) session(ctx context.Context, tweak ...func(*client.Config)) (*client.Session, *client.Subscription) {
	d.t.Helper()
	s, err := client.NewSession(ctx, client.SessionConfig{Conn: d.connect(ctx, tweak...)})
	require.NoError(d.t, err)
	d.t.Cleanup(func() { _ = s.Close() })
	return s, s.Subscribe()
}

// awaitNoteWhere returns the next notification of type T that pred accepts, and leaves
// out the ones before it.
func awaitNoteWhere[T client.Notification](t testing.TB, sub *client.Subscription, pred func(T) bool) T {
	t.Helper()
	var want T
	timeout := time.After(waitTimeout)
	for {
		select {
		case n, ok := <-sub.C():
			require.True(t, ok, "the notifications ended (%v), and %T was expected", sub.Err(), want)
			got, isT := n.(T)
			if isT && pred(got) {
				return got
			}
		case <-timeout:
			t.Fatalf("no %T within %v", want, waitTimeout)
		}
	}
}

// awaitNote returns the next notification of type T.
func awaitNote[T client.Notification](t testing.TB, sub *client.Subscription) T {
	t.Helper()
	return awaitNoteWhere(t, sub, func(T) bool { return true })
}

// awaitState returns the first state of the kind that the session is told of.
func awaitState(t testing.TB, sub *client.Subscription, kind client.StateKind) client.RunState {
	t.Helper()
	return awaitNoteWhere(t, sub, func(n client.StateChanged) bool { return n.State.Kind == kind }).State
}

func frameIndex(frames []dap.StackFrame, pred func(dap.StackFrame) bool) int {
	return slices.IndexFunc(frames, pred)
}

// A session attaches, the program starts when it says so, and the stop at the entry
// brings in what it shows: the coroutines, the stack, the selection. The text of a
// source is fetched from the debuggee once, and is kept by its checksum.
func TestSessionReachesTheEntryStop(t *testing.T) {
	ctx := t.Context()
	d := startDebuggee(t)
	s, sub := d.session(ctx, func(cfg *client.Config) { cfg.StopOnEntry = true })

	require.Equal(t, client.StateNotStarted, s.State().Kind)
	require.Equal(t, client.ModeSource, s.Mode())
	require.Len(t, s.Sources(), 1)
	require.Equal(t, dbgtest.MainFile, s.Sources()[0].Path)
	require.ErrorIs(t, s.Continue(ctx), client.ErrNotStarted, "nothing runs before Start")

	require.NoError(t, s.Start(ctx))
	stopped := awaitNote[client.Stopped](t, sub)
	require.NoError(t, stopped.Err)
	require.Equal(t, "entry", stopped.Stop.Reason)
	require.Equal(t, 1, stopped.Stop.CoroutineID)
	require.Equal(t, client.StateStopped, s.State().Kind)

	cos := s.Coroutines()
	require.Len(t, cos, 1)
	require.Equal(t, "main", cos[0].Name)
	require.Equal(t, dapwire.CoroutineStateRunning, cos[0].State)
	require.Equal(t, client.Selection{Coroutine: 1, Frame: 0}, s.Selection())
	stack := s.Stack()
	require.Equal(t, 1, stack.Coroutine)
	require.Equal(t, len(stack.Frames), stack.Total)
	frame, ok := s.SelectedFrame()
	require.True(t, ok)
	require.Equal(t, "main", frame.Name)
	require.Equal(t, cos[0].Top.Id, frame.Id, "the coroutine's top frame is the selected one")

	text, err := s.SourceText(ctx, *frame.Source)
	require.NoError(t, err)
	require.Equal(t, program, text)

	// Detaching lets the program run to its end, and the session is told that the
	// connection ended as it was asked to. What was fetched stays: the source is not
	// asked of a debuggee that is gone.
	require.NoError(t, s.Detach(ctx))
	require.ErrorIs(t, awaitNote[client.Disconnected](t, sub).Err, client.ErrClosed)
	require.Equal(t, client.StateDisconnected, s.State().Kind)
	require.NoError(t, d.sess.WaitExit())
	again, err := s.SourceText(ctx, *frame.Source)
	require.NoError(t, err)
	require.Equal(t, program, again, "from the cache")
}

// A stop selects the innermost frame of Bag3l code, and a native function on top of the
// stack is skipped: a program paused inside a native function (here, one that blocks)
// has its caller selected. While the program runs, what needs a stop fails with a typed
// error, and a resume takes away what the stop showed.
func TestStopSkipsNativeFramesOnTop(t *testing.T) {
	ctx := t.Context()
	d := startDebuggee(t, withFiles(map[string]string{dbgtest.MainFile: nativeProgram}))
	s, sub := d.session(ctx)
	require.NoError(t, s.Start(ctx))
	d.sess.WaitBlocked(1)

	var stateErr *client.StateError
	require.ErrorAs(t, s.Continue(ctx), &stateErr)
	require.Equal(t, client.StateRunning, stateErr.State.Kind)
	require.ErrorIs(t, s.Continue(ctx), client.ErrNotStopped)
	require.ErrorIs(t, s.SelectFrame(0), client.ErrNotStopped)
	require.ErrorIs(t, s.SelectCoroutine(ctx, 1), client.ErrNotStopped)
	err := s.Query(ctx, func(context.Context, *client.Conn) error { return nil })
	require.ErrorIs(t, err, client.ErrNotStopped)
	require.Equal(t, client.Selection{}, s.Selection())

	require.NoError(t, s.Pause(ctx))
	require.Equal(t, "pause", awaitNote[client.Stopped](t, sub).Stop.Reason)
	frames := s.Stack().Frames
	require.Equal(t, "dbg.block", frames[0].Name)
	require.Equal(t, "subtle", frames[0].PresentationHint)
	require.Equal(t, client.Selection{Coroutine: 1, Frame: 1}, s.Selection())
	frame, _ := s.SelectedFrame()
	require.Equal(t, "main", frame.Name)
	cos := s.Coroutines()
	require.Equal(t, dapwire.CoroutineStateBlocked, cos[0].State)
	require.Equal(t, "dbg.block", cos[0].BlockedIn)
	require.Equal(t, frame.Id, cos[0].Top.Id, "the debuggee's own idea of where the coroutine is")

	require.NoError(t, s.Continue(ctx))
	require.Equal(t, client.StateRunning, s.State().Kind, "the program runs when the request has succeeded")
	require.Equal(t, client.Selection{}, s.Selection())
	require.Empty(t, s.Stack().Frames)
	require.Empty(t, s.Coroutines()[0].State, "what the coroutine was doing is not known any more")

	d.sess.Unblock()
	exited := awaitState(t, sub, client.StateExited)
	require.Zero(t, exited.ExitCode)
}

// The selected frame is the user's to move: a frame of a native function, and the one
// that called it, can be selected, and what is not a frame is refused and changes
// nothing. A new stop starts over from the default, and the breakpoint counts its hits.
func TestFrameSelection(t *testing.T) {
	ctx := t.Context()
	d := startDebuggee(t, withFiles(map[string]string{dbgtest.MainFile: nativeProgram}))
	s, sub := d.session(ctx)
	bp, err := s.AddSourceBreakpoint(ctx, dbgtest.MainFile, lineOf(t, nativeProgram, "return v * 10"), 0)
	require.NoError(t, err)
	require.True(t, bp.Verified, bp.Message)
	require.NoError(t, s.Start(ctx))

	// The callback is the innermost frame, with the frames of the native functions that
	// call it between it and main.
	stopped := awaitNote[client.Stopped](t, sub)
	require.Equal(t, "breakpoint", stopped.Stop.Reason)
	require.Equal(t, []int{bp.ID}, stopped.Stop.Breakpoints)
	frames := s.Stack().Frames
	require.Equal(t, "<lambda>", frames[0].Name)
	require.Equal(t, client.Selection{Coroutine: 1, Frame: 0}, s.Selection())
	native := frameIndex(frames, func(f dap.StackFrame) bool { return f.PresentationHint == "subtle" })
	mainFrame := frameIndex(frames, func(f dap.StackFrame) bool { return f.Name == "main" })
	require.Positive(t, native)
	require.Greater(t, mainFrame, native)

	require.NoError(t, s.SelectFrame(native))
	require.Equal(t, client.Selection{Coroutine: 1, Frame: native},
		awaitNote[client.SelectionChanged](t, sub).Selection)
	frame, _ := s.SelectedFrame()
	require.Equal(t, frames[native].Id, frame.Id)
	require.Nil(t, frame.Source, "a native function has no source")

	require.NoError(t, s.SelectFrame(mainFrame))
	frame, _ = s.SelectedFrame()
	require.Equal(t, "main", frame.Name)
	require.Equal(t, lineOf(t, nativeProgram, "xs | map"), frame.Line, "where main called the native function")

	require.ErrorIs(t, s.SelectFrame(len(frames)), client.ErrNoSuchFrame)
	require.ErrorIs(t, s.SelectFrame(-1), client.ErrNoSuchFrame)
	require.ErrorIs(t, s.SelectCoroutine(ctx, 99), client.ErrNoSuchCoroutine)
	require.Equal(t, mainFrame, s.Selection().Frame, "a refusal changes nothing")

	// Selecting the coroutine again fetches its stack, and its default frame is selected.
	require.NoError(t, s.SelectCoroutine(ctx, 1))
	require.Equal(t, client.Selection{Coroutine: 1, Frame: 0}, s.Selection())

	// The callback runs for the second element: that is a new stop, and the frame
	// that was selected in the first is not carried over to it.
	require.NoError(t, s.SelectFrame(mainFrame))
	require.NoError(t, s.Continue(ctx))
	require.Equal(t, []int{bp.ID}, awaitNote[client.Stopped](t, sub).Stop.Breakpoints)
	require.Equal(t, client.Selection{Coroutine: 1, Frame: 0}, s.Selection())
	require.Equal(t, 2, s.Breakpoints()[0].Hits)

	// Ending the program is the debuggee's doing, and ends the connection in its own
	// time, which is not a loss: the session shows the exit.
	require.NoError(t, s.Terminate(ctx))
	exited := awaitState(t, sub, client.StateExited)
	require.Equal(t, 1, exited.ExitCode, "an error, as ending a program is")
	require.ErrorIs(t, awaitNote[client.Disconnected](t, sub).Err, client.ErrClosed)
	require.Equal(t, client.StateExited, s.State().Kind)
}

// The breakpoint list holds what the user asked for, with ids of its own, and sends it
// to the debuggee as the whole sets that DAP has: one per file, one of the function
// breakpoints, one of the instruction breakpoints. A change to the set of one file
// does not touch another, and a disabled or deleted breakpoint no longer stops the
// program.
func TestBreakpointListAcrossFiles(t *testing.T) {
	ctx := t.Context()
	d := startDebuggee(t, withFiles(twoFiles))
	s, sub := d.session(ctx)
	require.Len(t, s.Sources(), 2)
	mainSrc, depSrc := twoFiles[dbgtest.MainFile], twoFiles["dep/a.b3"]

	addAt := func(file string, line int) client.Breakpoint {
		t.Helper()
		bp, err := s.AddSourceBreakpoint(ctx, file, line, 0)
		require.NoError(t, err)
		return bp
	}
	a := addAt("main.b3", lineOf(t, mainSrc, "var a = 1"))
	b := addAt("a.b3", lineOf(t, depSrc, "var x = 42")) // The end of dep/a.b3: the same file.
	c := addAt("./main.b3", lineOf(t, mainSrc, "print(a, b)"))
	require.Equal(t, []int{1, 2, 3}, []int{a.ID, b.ID, c.ID})
	require.Equal(t, "dep/a.b3", b.File, "listed under the file that the compiler recorded")
	for _, bp := range []client.Breakpoint{a, b, c} {
		require.True(t, bp.Enabled)
		require.True(t, bp.Verified, bp.Message)
		require.NotEmpty(t, bp.Bound.Address)
	}
	require.Equal(t, client.Location{File: "dep/a.b3", Line: b.Line, Column: b.Bound.Column, Address: b.Bound.Address}, b.Bound)

	// What the debuggee cannot bind is listed all the same, and says why.
	bad := addAt("nowhere.b3", 1)
	require.False(t, bad.Verified)
	require.NotEmpty(t, bad.Message)

	// The function and the instruction breakpoints are sets of their own.
	fn, err := s.AddFunctionBreakpoint(ctx, "dep.get")
	require.NoError(t, err)
	require.True(t, fn.Verified, fn.Message)
	require.Equal(t, "dep/a.b3", fn.Bound.File)
	ins, err := s.AddInstructionBreakpoint(ctx, a.Bound.Address)
	require.NoError(t, err)
	require.True(t, ins.Verified, ins.Message)

	require.NoError(t, s.DisableBreakpoints(ctx, c.ID))
	require.NoError(t, s.DeleteBreakpoints(ctx, bad.ID))
	require.ErrorIs(t, s.DeleteBreakpoints(ctx, c.ID, 99), client.ErrNoSuchBreakpoint)
	list := s.Breakpoints()
	require.Len(t, list, 5, "a refusal deletes nothing")
	require.False(t, list[2].Enabled)

	// The first statement of main has a source breakpoint and an instruction
	// breakpoint, which are both told.
	require.NoError(t, s.Start(ctx))
	stopped := awaitNote[client.Stopped](t, sub)
	require.Equal(t, "breakpoint", stopped.Stop.Reason)
	require.Equal(t, []int{a.ID, ins.ID}, stopped.Stop.Breakpoints)

	// The sets of main.b3 and of the instruction breakpoints are sent again without
	// them. The breakpoints of dep/a.b3 stay: the source breakpoint and the function
	// breakpoint stop the program in dep.get.
	require.NoError(t, s.DeleteBreakpoints(ctx, a.ID))
	require.NoError(t, s.DeleteBreakpoints(ctx, ins.ID))
	require.NoError(t, s.Continue(ctx))
	stopped = awaitNote[client.Stopped](t, sub)
	require.Equal(t, []int{b.ID, fn.ID}, stopped.Stop.Breakpoints)

	// What was disabled stops the program once it is enabled, whatever the program is doing.
	require.NoError(t, s.EnableBreakpoints(ctx, c.ID))
	require.NoError(t, s.DeleteBreakpoints(ctx, fn.ID))
	require.NoError(t, s.Continue(ctx))
	stopped = awaitNote[client.Stopped](t, sub)
	require.Equal(t, []int{c.ID}, stopped.Stop.Breakpoints)
	for _, bp := range s.Breakpoints() {
		require.Equal(t, 1, bp.Hits, "breakpoint %d", bp.ID)
	}

	require.NoError(t, s.ClearBreakpoints(ctx))
	require.Empty(t, s.Breakpoints())
	require.NoError(t, s.Continue(ctx))
	awaitState(t, sub, client.StateExited)
	require.Equal(t, "1 42\n", d.sess.Output())
}

// An answer to a request that was made before the program ran again, and that comes
// after, is dropped, and does not replace what the program's new stop shows. The test
// holds the answer of a request for the stack of the first stop until the program has
// stopped for the second time.
func TestStaleAnswerIsDropped(t *testing.T) {
	ctx := t.Context()
	d := startDebuggee(t)
	s, sub := d.session(ctx, func(cfg *client.Config) { cfg.StopOnEntry = true })
	_, err := s.AddSourceBreakpoint(ctx, dbgtest.MainFile, lineOf(t, program, "var sum = a + b"), 0)
	require.NoError(t, err)
	require.NoError(t, s.Start(ctx))
	awaitNote[client.Stopped](t, sub)
	require.Equal(t, "main", s.Stack().Frames[0].Name)

	reached, release := s.HoldNextApplyForTest()
	selected := make(chan error, 1)
	go func() { selected <- s.SelectCoroutine(ctx, 1) }()
	receive(t, reached) // The stack of the first stop is back, and waits to be applied.

	require.NoError(t, s.Continue(ctx))
	require.Equal(t, "breakpoint", awaitNote[client.Stopped](t, sub).Stop.Reason)
	require.Equal(t, "add", s.Stack().Frames[0].Name)

	release()
	require.ErrorIs(t, receive(t, selected), client.ErrStale)
	require.Equal(t, "add", s.Stack().Frames[0].Name, "the stack of the first stop did not overwrite the second's")
	require.Equal(t, client.Selection{Coroutine: 1, Frame: 0}, s.Selection())
	frame, _ := s.SelectedFrame()
	require.Equal(t, "add", frame.Name)

	// The same rule is for the requests that a front end makes about a stop.
	err = s.Query(ctx, func(ctx context.Context, c *client.Conn) error {
		require.NoError(t, s.Continue(ctx), "the program runs while the request is made")
		return nil
	})
	require.ErrorIs(t, err, client.ErrStale)
}

// A connection that is lost is reported, to the subscribers and in the state; what the
// session knew stays readable; and what needs the debuggee fails with an error that
// says so. The debuggee keeps its state, so a new connection takes it up: the
// breakpoints, including one that was added while disconnected, are sent to it.
func TestSessionReportsConnectionLoss(t *testing.T) {
	// The wait for the debuggee to let go of the lost client is in the bubble's time.
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		d := startDebuggee(t)
		var cut func() // Closes the transport, as a network that fails does.
		s, sub := d.session(ctx, func(cfg *client.Config) {
			cfg.StopOnEntry = true
			dial := cfg.Dial
			cfg.Dial = func(ctx context.Context) (net.Conn, error) {
				nc, err := dial(ctx)
				cut = func() { _ = nc.Close() }
				return nc, err
			}
		})
		sumLine := lineOf(t, program, "var sum = a + b")
		bp, err := s.AddSourceBreakpoint(ctx, dbgtest.MainFile, sumLine, 0)
		require.NoError(t, err)
		require.NoError(t, s.Start(ctx))
		awaitNote[client.Stopped](t, sub)

		cut()
		lost := awaitState(t, sub, client.StateDisconnected)
		require.ErrorIs(t, lost.Err, client.ErrConnectionLost)
		require.ErrorIs(t, awaitNote[client.Disconnected](t, sub).Err, client.ErrConnectionLost)
		require.Equal(t, client.StateDisconnected, s.State().Kind)
		require.NotErrorIs(t, s.State().Err, client.ErrClosed)
		require.Equal(t, "main", s.Stack().Frames[0].Name, "what the last stop showed can still be read")
		var stateErr *client.StateError
		err = s.Continue(ctx)
		require.ErrorAs(t, err, &stateErr)
		require.ErrorIs(t, err, client.ErrConnectionLost)

		offline, err := s.AddSourceBreakpoint(ctx, dbgtest.MainFile, lineOf(t, program, "return sum"), 0)
		require.ErrorIs(t, err, client.ErrConnectionLost)
		require.False(t, offline.Verified)
		require.NotEmpty(t, offline.Message)

		conn := d.connect(ctx, func(cfg *client.Config) {
			cfg.BusyRetries = 1000 // The debuggee lets go of the lost client when it finds out.
			cfg.BusyDelay = time.Millisecond
		})
		require.NoError(t, s.Reattach(ctx, conn))
		require.Equal(t, client.StateNotStarted, s.State().Kind)
		for _, b := range s.Breakpoints() {
			require.True(t, b.Verified, "breakpoint %d: %s", b.ID, b.Message)
		}
		require.NoError(t, s.Start(ctx))
		require.Equal(t, "entry", awaitNote[client.Stopped](t, sub).Stop.Reason, "the debuggee is as it was")
		require.NoError(t, s.Continue(ctx))
		require.Equal(t, []int{bp.ID}, awaitNote[client.Stopped](t, sub).Stop.Breakpoints)
	})
}
