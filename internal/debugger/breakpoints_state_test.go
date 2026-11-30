package debugger_test

import (
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The breakpoints can be set whatever the state of the engine. This file has the
// states: before the VM runs, at the start gate, while the program runs, while every
// coroutine is blocked, while it is stopped, and after it has exited.

// A breakpoint set before the VM runs is patched at once, with nothing running, and is
// hit when the program starts.
func TestBreakpointSetBeforeTheVMRuns(t *testing.T) {
	src := `
func main() {
	print("one")
	print("two")
}
`
	s := dbgtest.New(t, src, dbgtest.NoRun())
	e := s.Engine()
	main := s.FnNamed("main")
	require.Equal(t, debugger.StateCreated, e.State())

	bp := bpSetAt(t, e, src, `print("two")`)
	require.Equal(t, 1, e.PatchedSitesForTest())
	require.Equal(t, vm.OpBreak, main.Instrs()[bp.Sites[0].IP].Op(), "patched before anything runs")
	require.Equal(t, debugger.StateCreated, e.State(), "setting a breakpoint does not start anything")

	s.Run()
	engineExpectStarted(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Equal(t, "one\n", s.Output())
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "one\ntwo\n", s.Output())
}

// A breakpoint set at the start gate is patched before the program has run an
// instruction, which is what a debugger does between the program's creation and
// configurationDone.
func TestBreakpointSetAtTheStartGate(t *testing.T) {
	src := `
func main() {
	print("one")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	require.Equal(t, debugger.StateWaiting, e.State())

	results, err := e.SetSourceBreakpoints(dbgtest.MainFile, []debugger.SourceBreakpointRequest{
		{Line: engineLineOf(t, src, `print("one")`)},
	})
	require.NoError(t, err)
	require.True(t, results[0].Verified, results[0].Message)
	require.Equal(t, debugger.StateWaiting, e.State(), "the gate is still closed")
	require.Empty(t, s.Output())
	require.Empty(t, s.Pending(), "setting a breakpoint is not reported")

	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, results[0].ID)
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "one\n", s.Output())
}

// A breakpoint set while the program runs takes effect when it reaches its next
// instruction: the program stops at it. Clearing it, from the stop, lets the program go
// on without it, and it ends.
func TestBreakpointSetWhileRunningThenCleared(t *testing.T) {
	s := dbgtest.New(t, engineFlagProgram)
	e := s.Engine()
	snap := bpSnapshot(s.Program())
	engineExpectStarted(t, s)
	s.WaitTicks(10)

	bp := bpSetAt(t, e, engineFlagProgram, "dbg.tick()")
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)

	require.NoError(t, e.ClearBreakpoints())
	require.Empty(t, e.Breakpoints())
	require.Zero(t, e.PatchedSitesForTest())
	bpRequireUntouched(t, snap)

	// Set the flag the loop tests, so that it ends, and go on.
	require.NoError(t, e.WhileStopped(func(debugger.StopInfo) {
		frame, err := engineTopFrame(s.VM())
		if err != nil {
			t.Errorf("frame: %v", err)
			return
		}
		info, err := frame.Info()
		if err != nil {
			t.Errorf("frame info: %v", err)
			return
		}
		err = frame.SetVar(engineLocalOrigin(t, s, info.Fn, "flag"), vm.NewInt(7))
		if err != nil {
			t.Errorf("set flag: %v", err)
		}
	}))
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "flag 7\n", s.Output())
	require.Equal(t, 1, engineCountStops(s.Events()), "events: %v", s.Events())
}

// A breakpoint set while every coroutine is blocked is applied at once, by the
// engine, without waiting for the coroutine, and is hit when it goes on.
func TestBreakpointSetWhileEveryCoroutineIsBlocked(t *testing.T) {
	src := `
import "dbg"

func main() {
	dbg.block()
	print("after")
}
`
	s := dbgtest.New(t, src)
	e := s.Engine()
	engineExpectStarted(t, s)
	s.WaitBlocked(1)

	bp := bpSetAt(t, e, src, `print("after")`)
	require.Equal(t, 1, e.PatchedSitesForTest())
	require.Empty(t, s.Pending(), "an idle safepoint is not reported")

	s.Unblock()
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Empty(t, s.Output())
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "after\n", s.Output())
}

// A program that runs with breakpoints that it does not hit runs with the debug trap
// clear: setting them costs no trap beyond the safepoint that patches, and in a
// program that has not started, none at all.
func TestBreakpointsThatAreNotHitLeaveTheTrapClear(t *testing.T) {
	src := `
import "dbg"

func never() {
	print("never")
}

func alsoNever() {
	print("also never")
}

func main() {
	while true {
		dbg.tick()
	}
}
`
	s := dbgtest.New(t, src, dbgtest.NoRun())
	e := s.Engine()
	bpSetAt(t, e, src, `print("never")`)

	s.Run()
	engineExpectStarted(t, s)
	s.WaitTicks(1000)
	require.Zero(t, e.TrapsForTest(), "set before the program ran: it was never trapped")

	// Each change made while the program runs is a safepoint that traps the program once,
	// to park it, and then the trap is clear again. The program is let run on between
	// them: a request that arrives while the stop of the one before is still ending
	// joins that stop, and would not trap again.
	oneTrap := func(what string, change func()) {
		t.Helper()
		before := e.TrapsForTest()
		change()
		s.WaitTicks(s.Ticks() + 1000)
		require.Equal(t, before+1, e.TrapsForTest(), "%s: the one trap that parked the program", what)
		require.Equal(t, debugger.StateRunning, e.State())
	}
	var second debugger.Breakpoint
	oneTrap("set", func() { second = bpSetAt(t, e, src, `print("also never")`) })
	oneTrap("disable", func() { require.NoError(t, e.SetBreakpointEnabled(second.ID, false)) })
	oneTrap("enable", func() { require.NoError(t, e.SetBreakpointEnabled(second.ID, true)) })

	traps := e.TrapsForTest()
	s.WaitTicks(s.Ticks() + 1000)
	require.Equal(t, traps, e.TrapsForTest(), "the trap was left clear")
	require.Zero(t, engineCountStops(s.Events()), "events: %v", s.Events())
}

// After the program has exited the operations go on working on the table, so that the
// breakpoints stay listed. The engine put back every instruction when the program
// exited and does not patch again: nothing can run, and a patched program that
// another VM, without a debugger, ran would crash.
func TestBreakpointsAfterTheProgramHasExited(t *testing.T) {
	src := `
func main() {
	print("one")
	print("two")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	main := s.FnNamed("main")
	snap := bpSnapshot(s.Program())

	first := bpSetAt(t, e, src, `print("one")`)
	second := bpSetAt(t, e, src, `print("two")`)
	require.NoError(t, e.SetBreakpointEnabled(second.ID, false))
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, first.ID)
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())

	// The instruction is back, though a breakpoint was enabled when the program ended.
	require.Equal(t, 1, bpMustGet(t, e, first.ID).HitCount)
	require.True(t, bpMustGet(t, e, first.ID).Enabled)
	require.Zero(t, e.PatchedSitesForTest())
	bpRequireUntouched(t, snap)
	_, patched := e.OriginalInstr(main, first.Sites[0].IP)
	require.False(t, patched)

	// New breakpoints are recorded and bound, with no effect on the bytecode.
	after, err := e.AddSourceBreakpoint(dbgtest.MainFile, first.Line, 0)
	require.NoError(t, err)
	require.True(t, after.Verified, after.Message)
	require.Greater(t, after.ID, second.ID, "ids go on")
	require.Equal(t, first.Sites, after.Sites)
	require.True(t, after.Enabled)
	require.Zero(t, e.PatchedSitesForTest())
	bpRequireUntouched(t, snap)

	results, err := e.SetSourceBreakpoints(dbgtest.MainFile, []debugger.SourceBreakpointRequest{
		{Line: second.Line},
	})
	require.NoError(t, err)
	require.True(t, results[0].Verified, results[0].Message)
	require.Equal(t, second.ID, results[0].ID, "the identity rules hold after the exit")
	require.False(t, results[0].Enabled)
	require.Equal(t, []debugger.BreakpointID{second.ID}, bpIDs(e.Breakpoints()), "the others were replaced")

	require.NoError(t, e.SetBreakpointEnabled(second.ID, true))
	require.True(t, bpMustGet(t, e, second.ID).Enabled)
	require.Zero(t, e.PatchedSitesForTest())
	require.NoError(t, e.SetBreakpointEnabled(second.ID, false))

	require.NoError(t, e.DeleteBreakpoints(second.ID))
	require.Empty(t, e.Breakpoints())
	require.NoError(t, e.ClearBreakpoints())
	bpRequireUntouched(t, snap)
}

// bpIDs returns the ids of the breakpoints, in their order.
func bpIDs(bps []debugger.Breakpoint) []debugger.BreakpointID {
	ids := make([]debugger.BreakpointID, len(bps))
	for i, bp := range bps {
		ids[i] = bp.ID
	}
	return ids
}

// A program that is terminated with breakpoints set ends with every instruction put
// back, whether it was stopped at one or running.
func TestBreakpointsAreRestoredWhenTheProgramIsTerminated(t *testing.T) {
	src := `
import "dbg"

func main() {
	while true {
		dbg.tick()
	}
}
`
	s := dbgtest.New(t, src)
	e := s.Engine()
	snap := bpSnapshot(s.Program())
	engineExpectStarted(t, s)
	s.WaitTicks(10)
	bp := bpSetAt(t, e, src, "dbg.tick()")
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.NotEmpty(t, bpPatched(s.Program()))

	require.NoError(t, e.Terminate())
	require.ErrorIs(t, s.WaitExit(), debugger.ErrTerminated)
	bpRequireUntouched(t, snap)
	require.Zero(t, e.PatchedSitesForTest())
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)
}

// The operations that change breakpoints wait for a safepoint, so they cannot be called
// from a function that a safepoint is running: they fail with ErrReentrant, as the
// other methods of the engine that wait do. Reading the table is not a wait, and works
// there.
func TestBreakpointOperationsInsideASafepointFunction(t *testing.T) {
	s := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	e := s.Engine()
	lines := bpSetLines(t)
	bp, err := e.AddSourceBreakpoint(dbgtest.MainFile, lines.sum, 0)
	require.NoError(t, err)

	errs := map[string]error{}
	var listed []debugger.Breakpoint
	var got debugger.Breakpoint
	require.NoError(t, e.AtSafepoint(func() {
		_, errs["add"] = e.AddSourceBreakpoint(dbgtest.MainFile, lines.ret, 0)
		_, errs["addFunction"] = e.AddFunctionBreakpoint("main")
		_, errs["addInstruction"] = e.AddInstructionBreakpoint(bp.Addr)
		_, errs["setSource"] = e.SetSourceBreakpoints(dbgtest.MainFile, nil)
		_, errs["setFunction"] = e.SetFunctionBreakpoints(nil)
		_, errs["setInstruction"] = e.SetInstructionBreakpoints(nil)
		errs["delete"] = e.DeleteBreakpoints(bp.ID)
		errs["clear"] = e.ClearBreakpoints()
		errs["enable"] = e.SetBreakpointEnabled(bp.ID, false)

		listed = e.Breakpoints()
		got, _ = e.Breakpoint(bp.ID)
	}))
	for name, err := range errs {
		require.ErrorIs(t, err, debugger.ErrReentrant, name)
	}
	require.Len(t, errs, 9)
	require.Equal(t, []debugger.BreakpointID{bp.ID}, bpIDs(listed), "nothing changed")
	require.Equal(t, bp, got)
	require.True(t, bpMustGet(t, e, bp.ID).Enabled)
}

// The event handler can set, change and delete breakpoints from inside a stop: the
// operations are safepoints in the stop, and complete while the handler is called. Here
// the handler sets a breakpoint ahead of the program at every stop, and deletes the one
// the program stopped at.
func TestBreakpointOperationsFromTheEventHandler(t *testing.T) {
	src := `
func main() {
	print("a")
	print("b")
	print("c")
	print("d")
}
`
	lineA := engineLineOf(t, src, `print("a")`)
	lineB := engineLineOf(t, src, `print("b")`)
	lineC := engineLineOf(t, src, `print("c")`)

	var s *dbgtest.Session
	var mu sync.Mutex
	var handlerErrs []error
	handler := func(ev debugger.Event) {
		stop, ok := ev.(debugger.Stopped)
		if !ok {
			return
		}
		e := s.Engine()
		var err error
		switch len(stop.HitBreakpointIDs) {
		case 1:
			// Delete the breakpoint the program is stopped at and, at the first stop, add
			// one on c.
			err = e.DeleteBreakpoints(stop.HitBreakpointIDs...)
			if err == nil && stop.HitBreakpointIDs[0] == 1 {
				_, err = e.AddSourceBreakpoint(dbgtest.MainFile, lineC, 0)
			}
		}
		if err == nil {
			err = e.Continue()
		}
		if err != nil {
			mu.Lock()
			handlerErrs = append(handlerErrs, err)
			mu.Unlock()
		}
	}
	s = bpStart(t, src, dbgtest.WithEventHandler(handler))
	e := s.Engine()

	// Breakpoints on a and b. The handler deletes each breakpoint at its stop, and at
	// the first stop it adds one on c, so the stops are at a, b and c, and never d.
	first, err := e.AddSourceBreakpoint(dbgtest.MainFile, lineA, 0)
	require.NoError(t, err)
	second, err := e.AddSourceBreakpoint(dbgtest.MainFile, lineB, 0)
	require.NoError(t, err)
	require.Equal(t, debugger.BreakpointID(1), first.ID)
	require.Equal(t, debugger.BreakpointID(2), second.ID)
	bpRun(t, s)

	require.NoError(t, s.WaitExit())
	mu.Lock()
	defer mu.Unlock()
	require.Empty(t, handlerErrs)
	require.Equal(t, "a\nb\nc\nd\n", s.Output())
	var hits [][]debugger.BreakpointID
	for _, ev := range s.Events() {
		stop, ok := ev.(debugger.Stopped)
		if ok {
			hits = append(hits, stop.HitBreakpointIDs)
		}
	}
	require.Equal(t, [][]debugger.BreakpointID{{1}, {2}, {3}}, hits, "the stops at a, b and the one the handler added")
	require.Empty(t, e.Breakpoints(), "the handler deleted each one at its stop")
}

// A breakpoint set in a stop of an idle world, which the engine makes on a goroutine of
// its own because no coroutine is running, is patched there and is hit when the
// coroutine that was blocked goes on after the program is continued.
func TestBreakpointSetWhileStoppedWithEveryCoroutineBlocked(t *testing.T) {
	src := `
import "dbg"

func main() {
	dbg.block()
	print("after")
}
`
	s := dbgtest.New(t, src)
	e := s.Engine()
	engineExpectStarted(t, s)
	s.WaitBlocked(1)
	require.NoError(t, e.Pause())
	engineExpectStopped(t, s, debugger.StopPause, 1, true)

	bp := bpSetAt(t, e, src, `print("after")`)
	require.Equal(t, 1, e.PatchedSitesForTest())
	require.Equal(t, debugger.StateStopped, e.State(), "setting a breakpoint does not resume")

	s.Unblock()
	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Empty(t, s.Output())
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "after\n", s.Output())
	require.Equal(t, 2, engineCountStops(s.Events()), "events: %v", s.Events())
}
