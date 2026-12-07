package debugger_test

import (
	"context"
	"errors"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// The tests of how long a watchpoint lives, of what it costs, and of how it meets the
// other users of the debug trap and the debugger's own writes. They use the helpers of
// data_bp_test.go.

// dbpGlobalOf returns the target of a global, from the innermost frame of a coroutine of a
// program that is stopped.
func dbpGlobalOf(t *testing.T, e *debugger.Engine, co uint32, name string) debugger.WatchTarget {
	t.Helper()
	frame, _ := stepFrame(t, e, co)
	scopes, err := e.Scopes(frame.ID)
	require.NoError(t, err)
	for _, sc := range scopes {
		if sc.Kind == debugger.ScopeGlobals {
			target, err := e.WatchTargetOfChild(sc.Handle, name)
			require.NoError(t, err)
			return target
		}
	}
	require.Fail(t, "no Globals scope")
	return debugger.WatchTarget{}
}

// A local that no closure captured goes with its frame: when the function returns the
// watchpoint is removed, the client is told with an event, and the program no longer pays for
// the trap.
func TestWatchFrameExitRemovesALocal(t *testing.T) {
	src := `
import "dbg"

func work() {
	var x = 1
	dbg.pause()
	dbg.tick()
	print("in work", x)
}

func main() {
	work()
	print("after work")
	dbg.block()
	print("end")
}
`
	env := varsStart(t, src)
	bp := dbpWatch(t, env, dbpLocalTarget(t, env, "x"))[0]
	require.True(t, env.e.TrapForTest())

	require.NoError(t, env.e.Continue())
	dbgtest.Expect[debugger.Continued](env.s)
	removed := dbgtest.Expect[debugger.WatchpointRemoved](env.s)
	require.Equal(t, bp.ID, removed.Breakpoint.ID)
	require.Equal(t, debugger.BreakpointData, removed.Breakpoint.Kind)
	require.Equal(t, &debugger.WatchInfo{
		Kind: debugger.WatchLocal, Description: "x", Scope: "local of work",
	}, removed.Breakpoint.Watch)
	require.Equal(t, "the frame of the variable has exited", removed.Reason)

	env.s.WaitBlocked(1)
	require.Equal(t, "in work 1\nafter work\n", env.s.Output(), "the program was not stopped")
	_, ok := env.e.Breakpoint(bp.ID)
	require.False(t, ok, "it is not in the table any more")
	require.Empty(t, env.e.Breakpoints())
	require.False(t, env.e.TrapForTest(), "the last watchpoint went, and nothing else wants the trap")

	env.s.Unblock()
	require.NoError(t, env.s.WaitExit())
	require.Equal(t, 1, engineCountStops(env.s.Events()), "only the pause")
}

// The variable of a coroutine that ends goes with it, and the event comes before the one of
// the coroutine's end.
func TestWatchCoroutineEndRemovesALocal(t *testing.T) {
	src := `
import "co"
import "dbg"

func worker() {
	var y = 1
	dbg.pause()
	dbg.tick()
	print("in worker", y)
}

func main() {
	co.start(worker)
	print("main")
}
`
	env := varsStart(t, src)
	require.Equal(t, uint32(2), env.co)
	bp := dbpWatch(t, env, dbpLocalTarget(t, env, "y"))[0]

	require.NoError(t, env.e.Continue())
	dbgtest.Expect[debugger.Continued](env.s)
	removed := dbgtest.Expect[debugger.WatchpointRemoved](env.s)
	require.Equal(t, bp.ID, removed.Breakpoint.ID)
	require.Equal(t, "the coroutine of the variable has ended", removed.Reason)
	require.Equal(t, debugger.CoroutineExited{ID: 2}, dbgtest.Expect[debugger.CoroutineExited](env.s))

	require.NoError(t, env.s.WaitExit())
	require.Empty(t, env.e.Breakpoints())
	require.False(t, env.e.TrapForTest())
}

// A variable that a closure captured is in a box that outlives its frame, and so does the
// watchpoint: it is not removed when the function returns, and it finds the change that the
// closure makes later.
func TestWatchLiftedVariableAfterItsFrameReturned(t *testing.T) {
	src := `
import "dbg"

func counter() {
	var n = 0
	var inc = func() { n = n + 1 }
	dbg.pause()
	dbg.tick()
	return inc
}

func main() {
	var inc = counter()
	dbg.block()
	inc()
	print("after")
}
`
	env := varsStart(t, src)
	bp := dbpWatch(t, env, dbpLocalTarget(t, env, "n"))[0]

	require.NoError(t, env.e.Continue())
	env.s.WaitBlocked(1)
	left := env.e.Breakpoints()
	require.Len(t, left, 1, "the frame is gone, and the watchpoint is not")
	require.Equal(t, bp.ID, left[0].ID)
	require.True(t, env.e.TrapForTest())
	for _, ev := range env.s.Events() {
		_, isRemoved := ev.(debugger.WatchpointRemoved)
		require.False(t, isRemoved, "events: %v", env.s.Events())
	}

	env.s.Unblock()
	stop := dbpNextStop(t, env.s)
	dbpRequireChange(t, env.e, stop, 1, dbpChange(bp.ID, "n", "0", "1"))
	env.finish()
}

// A watchpoint that is disabled costs nothing: the trap is clear when it is the only one,
// and the program does not run the hook at any instruction. Enabling it reads the location
// afresh, so the change that was made while it was off is not reported.
func TestWatchDisabledLeavesTheTrapClear(t *testing.T) {
	src := `
import "dbg"

var g = 0

func main() {
	var i = 0
	dbg.pause()
	dbg.tick()
	g = 1
	while i < 500 {
		i = i + 1
	}
	dbg.pause()
	dbg.tick()
	g = 2
	print("end")
}
`
	env := varsStart(t, src)
	e := env.e
	bp := dbpWatch(t, env, dbpTarget(t, env, debugger.ScopeGlobals, "g"))[0]
	require.True(t, e.TrapForTest())

	require.NoError(t, e.SetBreakpointEnabled(bp.ID, false))
	require.False(t, e.TrapForTest(), "no enabled watchpoint, no trap")
	require.False(t, bpMustGet(t, e, bp.ID).Enabled)

	traps := e.TrapsForTest()
	stop := dbpResume(t, env)
	require.Equal(t, debugger.StopPause, stop.Reason, "the change of g did not stop the program")
	require.Equal(t, traps+1, e.TrapsForTest(), "the loop ran with no hook: only the pause was trapped")
	require.Zero(t, bpMustGet(t, e, bp.ID).HitCount)

	require.NoError(t, e.SetBreakpointEnabled(bp.ID, true))
	require.True(t, e.TrapForTest())
	stop = dbpResume(t, env)
	dbpRequireChange(t, e, stop, 1, dbpChange(bp.ID, "g", "1", "2"))

	require.NoError(t, e.DeleteBreakpoints(bp.ID))
	require.False(t, e.TrapForTest(), "a watchpoint that is deleted does not hold the trap")
	env.finish()
}

// A step that ends while a watchpoint is enabled leaves the trap set, and the watchpoint
// still stops the program afterwards.
func TestWatchStepEndsUnderALiveWatchpoint(t *testing.T) {
	src := `
var g = 0

func main() {
	print("one")
	print("two")
	g = 1
	print("three")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	first := bpSetAt(t, e, src, `print("one")`)
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, first.ID)
	require.NoError(t, e.DeleteBreakpoints(first.ID))

	bp, err := e.AddDataBreakpoint(dbpGlobalOf(t, e, 1, "g"))
	require.NoError(t, err)
	require.True(t, bp.Verified, bp.Message)

	got := stepOver(t, s, src, debugger.GranularityLine)
	require.Equal(t, `print("two")`, got.Text)
	require.False(t, e.SteppingForTest())
	require.True(t, e.TrapForTest(), "the step is over, and the watchpoint holds the trap")
	require.Zero(t, bpMustGet(t, e, bp.ID).HitCount)

	bpContinue(t, s)
	stop := dbgtest.Expect[debugger.Stopped](s)
	dbpRequireChange(t, e, stop, 1, dbpChange(bp.ID, "g", "0", "1"))
	require.Equal(t, `print("three")`, stepWhere(t, e, src, 1).Text)
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
}

// Deleting the last watchpoint while a step is in progress leaves the trap set for the
// step, which goes on and ends where it should; the trap is clear when it has.
func TestWatchDeleteDuringAStep(t *testing.T) {
	src := `
import "dbg"

var g = 0

func main() {
	dbg.block()
	print("after block")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	first := bpSetAt(t, e, src, "dbg.block()")
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, first.ID)
	require.NoError(t, e.DeleteBreakpoints(first.ID))
	bp, err := e.AddDataBreakpoint(dbpGlobalOf(t, e, 1, "g"))
	require.NoError(t, err)

	// The step over dbg.block() is in progress while the coroutine is blocked in it.
	require.NoError(t, e.StepOver(1, debugger.GranularityLine))
	dbgtest.Expect[debugger.Continued](s)
	s.WaitBlocked(1)
	require.True(t, e.SteppingForTest())
	require.True(t, e.TrapForTest())

	require.NoError(t, e.DeleteBreakpoints(bp.ID))
	require.Empty(t, e.Breakpoints())
	require.True(t, e.SteppingForTest(), "the step is still in progress")
	require.True(t, e.TrapForTest(), "and holds the trap, with no watchpoint")

	s.Unblock()
	stop := dbgtest.Expect[debugger.Stopped](s)
	require.Equal(t, debugger.Stopped{Reason: debugger.StopStep, CoroutineID: 1}, stop)
	require.Equal(t, `print("after block")`, stepWhere(t, e, src, 1).Text)
	require.False(t, e.SteppingForTest())
	require.False(t, e.TrapForTest(), "the step ended, and no watchpoint is left")
}

// A change found at the instruction boundary where a step ends is one stop, the step's
// (spec 9: the stop that was reached first is the one reported, and the hit is neither
// reported nor counted), and it is not found a second time afterwards.
func TestWatchChangeAtTheEndOfAStepIsTheStepsStop(t *testing.T) {
	src := `
func main() {
	var x = 1
	x = 2
	print("after")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	first := bpSetAt(t, e, src, "x = 2")
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, first.ID)
	require.NoError(t, e.DeleteBreakpoints(first.ID))

	frame, _ := stepFrame(t, e, 1)
	scopes, err := e.Scopes(frame.ID)
	require.NoError(t, err)
	target, err := e.WatchTargetOfChild(scopes[0].Handle, "x")
	require.NoError(t, err)
	bp, err := e.AddDataBreakpoint(target)
	require.NoError(t, err)

	got := stepOver(t, s, src, debugger.GranularityStatement)
	require.Equal(t, `print("after")`, got.Text)
	require.Zero(t, bpMustGet(t, e, bp.ID).HitCount, "the change was found where the step ended")

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, 2, engineCountStops(s.Events()), "the breakpoint and the step, and the change was not reported afterwards: %v", s.Events())
}

// What the debugger changes while the program is stopped is not a change that the program
// made: an evaluation that assigns the watched variable, and a variable that is set. The
// program's own change after them is found, with the value the debugger left as the old one.
func TestWatchChangeByTheDebuggerIsNotReported(t *testing.T) {
	src := `
import "dbg"

func main() {
	var x = 1
	dbg.pause()
	dbg.tick()
	print("a", x)
	x = x + 1
	print("b", x)
}
`
	env := varsStart(t, src)
	bp := dbpWatch(t, env, dbpLocalTarget(t, env, "x"))[0]

	require.NoError(t, env.e.Assign(context.Background(), env.top().ID, "x", "5"))
	require.Equal(t, "5", env.local("x").Value)
	env.set(env.scopeHandle(debugger.ScopeLocals), "x", varsInt(7))

	stop := dbpResume(t, env)
	dbpRequireChange(t, env.e, stop, 1, dbpChange(bp.ID, "x", "7", "8"))
	require.Equal(t, "a 7\n", env.s.Output(), "the program saw the debugger's value, and the call after it did not stop")
	env.finish()
}

// The comparison is made only after an instruction that stores or calls: a long run of
// instructions that load and add, with a watchpoint enabled, makes a few comparisons for
// each hundred hook calls.
func TestWatchComparesOnlyAfterStoresAndCalls(t *testing.T) {
	src := `
import "dbg"

var g = 0

func main() {
	var a = 1
	dbg.pause()
	dbg.tick()
	var t = a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a + a
	print("t", t)
}
`
	env := varsStart(t, src)
	e := env.e
	dbpWatch(t, env, dbpTarget(t, env, debugger.ScopeGlobals, "g"))

	traps, compares := e.TrapsForTest(), e.WatchComparisonsForTest()
	env.finish()
	traps, compares = e.TrapsForTest()-traps, e.WatchComparisonsForTest()-compares
	require.Positive(t, compares)
	require.Greater(t, traps, 4*compares, "%d hook calls, %d comparisons", traps, compares)
}

// What cannot be watched says why: it is an error that matches ErrNotWatchable, with a
// reason a client can show. A text that does not compile fails as an expression does.
func TestWatchTargetsThatAreRefused(t *testing.T) {
	src := `
import "dbg"

func gen() {
	var inner = 7
	yield 1
	yield 2
}

func helper() {
}

func main() {
	var g = gen()
	next(g)
	var s = "text"
	var xs = [1]
	var nothing = nil
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	e := env.e

	refused := func(t *testing.T, err error, reason string) {
		t.Helper()
		require.ErrorIs(t, err, debugger.ErrNotWatchable)
		var nw *debugger.NotWatchableError
		require.True(t, errors.As(err, &nw))
		require.Contains(t, nw.Reason, reason)
	}

	_, err := e.WatchTargetOfChild(env.local("g").Handle, "inner")
	refused(t, err, "generator")

	regs := env.scope(env.top(), debugger.ScopeRegisters)
	_, err = e.WatchTargetOfChild(regs.Handle, "ip")
	refused(t, err, "register")

	for text, reason := range map[string]string{
		"helper":    "function",
		"print":     "builtin",
		"s[0]":      "string",
		"1 + 2":     "not a variable",
		"len(xs)":   "not a variable",
		"xs[0] = 2": "not a variable",
		"xs[-9]":    "out of range",
		`xs["a"]`:   "an int",
		"nothing.k": "nil",
		"":          "no expression",
	} {
		_, err = e.WatchTargetOfExpr(context.Background(), env.top().ID, text)
		refused(t, err, reason)
	}

	for _, text := range []string{"nosuchvariable", "dbg", "xs["} {
		_, err = e.WatchTargetOfExpr(context.Background(), env.top().ID, text)
		var compileErr *compiler.EvalError
		require.ErrorAs(t, err, &compileErr, text)
		require.NotErrorIs(t, err, debugger.ErrNotWatchable, text)
	}

	_, err = e.WatchTargetOfChild(env.local("xs").Handle, "[9]")
	require.ErrorIs(t, err, debugger.ErrNoSuchChild)
	_, err = e.WatchTargetOfChild(debugger.Handle(env.top().ID), "xs")
	require.ErrorIs(t, err, debugger.ErrInvalidHandle)
}

// Setting the watchpoints again replaces them with the rules of spec 9: a target that is
// watched already keeps its id and its hit count, one that is new gets a new id, and
// one that is not asked for again is deleted. ClearBreakpoints deletes them all, and the trap
// goes with them. A target in a frame that has been left is not verified.
func TestWatchReplaceAndClear(t *testing.T) {
	src := `
import "dbg"

var g = 0
var h = 0
var k = 0

func main() {
	var x = 1
	dbg.pause()
	dbg.tick()
	h = 1
	dbg.pause()
	dbg.tick()
	g = 5
	k = 5
	print("end", x)
}
`
	env := varsStart(t, src)
	e := env.e
	gt := dbpTarget(t, env, debugger.ScopeGlobals, "g")
	ht := dbpTarget(t, env, debugger.ScopeGlobals, "h")
	kt := dbpTarget(t, env, debugger.ScopeGlobals, "k")
	xt := dbpLocalTarget(t, env, "x")
	bps := dbpWatch(t, env, gt, ht)
	require.Equal(t, []debugger.BreakpointID{1, 2}, []debugger.BreakpointID{bps[0].ID, bps[1].ID})

	stop := dbpResume(t, env)
	dbpRequireChange(t, e, stop, 1, dbpChange(bps[1].ID, "h", "0", "1"))
	require.Equal(t, debugger.StopPause, dbpResume(t, env).Reason)

	// h again, which is the second watchpoint, and k, which is new. g goes. The target
	// of x was found in a stop that is over.
	again := dbpTarget(t, env, debugger.ScopeGlobals, "h")
	got, err := e.SetDataBreakpoints([]debugger.WatchTarget{again, kt, xt})
	require.NoError(t, err)
	require.Len(t, got, 3)
	require.Equal(t, bps[1].ID, got[0].ID, "kept")
	require.Equal(t, 1, got[0].HitCount, "with its hit count")
	require.True(t, got[1].Verified)
	require.Greater(t, got[1].ID, bps[1].ID, "new ids are never reused")
	require.False(t, got[2].Verified)
	require.Contains(t, got[2].Message, "program has run")
	require.Equal(t, "x", got[2].Watch.Description)
	require.Len(t, e.Breakpoints(), 3)
	_, ok := e.Breakpoint(bps[0].ID)
	require.False(t, ok, "g was not asked for again")

	stop = dbpResume(t, env)
	dbpRequireChange(t, e, stop, 1, dbpChange(got[1].ID, "k", "0", "5"))

	require.NoError(t, e.ClearBreakpoints())
	require.Empty(t, e.Breakpoints())
	require.False(t, e.TrapForTest())
	env.finish()
}

// A watchpoint can be set while the program runs: the request waits for a safepoint, reads
// the location, and the program, which was running with no trap, is stopped by the next change.
func TestWatchSetWhileTheProgramRuns(t *testing.T) {
	src := `
import "dbg"

var g = 0

func main() {
	dbg.pause()
	dbg.tick()
	while true {
		g = g + 1
		dbg.tick()
	}
}
`
	env := varsStart(t, src)
	target := dbpTarget(t, env, debugger.ScopeGlobals, "g")
	require.NoError(t, env.e.Continue())
	dbgtest.Expect[debugger.Continued](env.s)
	env.s.WaitTicks(env.s.Ticks() + 100)
	require.False(t, env.e.TrapForTest(), "running freely")

	bps, err := env.e.SetDataBreakpoints([]debugger.WatchTarget{target})
	require.NoError(t, err)
	require.True(t, bps[0].Verified, bps[0].Message)

	stop := dbpNextStop(t, env.s)
	require.Equal(t, debugger.StopDataBreakpoint, stop.Reason)
	require.Equal(t, []debugger.BreakpointID{bps[0].ID}, stop.HitBreakpointIDs)
	require.Len(t, stop.Data, 1)
	require.Equal(t, "g", stop.Data[0].Description)
	require.NotEqual(t, stop.Data[0].Old, stop.Data[0].New)
}

// A variable of a frame that is not the innermost is watched, and the callee that runs
// meanwhile cannot change it: the change that the caller makes after the call is found.
func TestWatchLocalOfACallerFrame(t *testing.T) {
	src := `
import "dbg"

func callee() {
	dbg.pause()
	dbg.tick()
}

func main() {
	var x = 1
	callee()
	x = 2
	print("after")
}
`
	env := varsStart(t, src)
	frame := env.frameNamed("main")
	require.Equal(t, 1, frame.Index)
	target, err := env.e.WatchTargetOfChild(env.scope(frame, debugger.ScopeLocals).Handle, "x")
	require.NoError(t, err)
	require.Equal(t, "local of main", target.Scope())
	bp := dbpWatch(t, env, target)[0]

	stop := dbpResume(t, env)
	dbpRequireChange(t, env.e, stop, 1, dbpChange(bp.ID, "x", "1", "2"))
	require.Equal(t, varsLine(t, src, `print("after")`), engineStoppedAt(t, env.s).Line)
	env.finish()
}

// A frame is not told apart from the next one that a native function makes of the same
// function at the same depth by anything but the instruction it starts at: the variable of the
// first call of a callback is not that of the second, whose frame has the same slots.
func TestWatchFrameOfACallbackIsNotTheNextOne(t *testing.T) {
	src := `
import "dbg"

func main() {
	var out = map([1, 2, 3], func(x) {
		var y = x * 10
		if x == 1 {
			dbg.pause()
			dbg.tick()
		}
		y = y + 1
		return y
	})
	print_iter(out)
}
`
	env := varsStart(t, src)
	bp := dbpWatch(t, env, dbpLocalTarget(t, env, "y"))[0]

	stop := dbpResume(t, env)
	dbpRequireChange(t, env.e, stop, 1, dbpChange(bp.ID, "y", "10", "11"))

	require.NoError(t, env.e.Continue())
	dbgtest.Expect[debugger.Continued](env.s)
	removed := dbgtest.Expect[debugger.WatchpointRemoved](env.s)
	require.Equal(t, bp.ID, removed.Breakpoint.ID)
	require.NoError(t, env.s.WaitExit())
	require.Equal(t, 2, engineCountStops(env.s.Events()), "the pause and the change: the other calls are other frames")
	require.Equal(t, "11\n21\n31\n", env.s.Output())
}

// The body of a generator is a frame, and leaves at a yield: the watchpoint of its variable
// goes then, and the generator's later runs are not watched.
func TestWatchVariableOfAGeneratorBodyEndsAtTheYield(t *testing.T) {
	src := `
import "dbg"

func gen() {
	var i = 0
	while i < 3 {
		i = i + 1
		if i == 1 {
			dbg.pause()
			dbg.tick()
		}
		yield i
	}
}

func main() {
	for v in gen() {
		print("v", v)
	}
}
`
	env := varsStart(t, src)
	require.Contains(t, env.top().Name, "iterator")
	bp := dbpWatch(t, env, dbpLocalTarget(t, env, "i"))[0]

	require.NoError(t, env.e.Continue())
	dbgtest.Expect[debugger.Continued](env.s)
	removed := dbgtest.Expect[debugger.WatchpointRemoved](env.s)
	require.Equal(t, bp.ID, removed.Breakpoint.ID)
	require.NoError(t, env.s.WaitExit())
	require.Equal(t, 1, engineCountStops(env.s.Events()), "only the pause: i = i + 1 ran again, unwatched")
	require.Equal(t, "v 1\nv 2\nv 3\n", env.s.Output())
}

// A change found where a breakpoint is is the watchpoint's stop, which comes first (spec 9),
// and the breakpoint is neither reported nor counted: the program goes on past it.
func TestWatchChangeAtABreakpointIsTheWatchpointsStop(t *testing.T) {
	src := `
var g = 0

func main() {
	g = 1
	print("after")
	g = 2
}
`
	s := bpStart(t, src)
	e := s.Engine()
	first := bpSetAt(t, e, src, "g = 1")
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, first.ID)
	require.NoError(t, e.DeleteBreakpoints(first.ID))

	watch, err := e.AddDataBreakpoint(dbpGlobalOf(t, e, 1, "g"))
	require.NoError(t, err)
	site := bpSetAt(t, e, src, `print("after")`)

	bpContinue(t, s)
	stop := dbgtest.Expect[debugger.Stopped](s)
	dbpRequireChange(t, e, stop, 1, dbpChange(watch.ID, "g", "0", "1"))
	require.Zero(t, bpMustGet(t, e, site.ID).HitCount, "the breakpoint is not counted")

	bpContinue(t, s)
	stop = dbgtest.Expect[debugger.Stopped](s)
	dbpRequireChange(t, e, stop, 1, dbpChange(watch.ID, "g", "1", "2"))
	require.Equal(t, "after\n", s.Output(), "the program went on past the breakpoint")
	require.Zero(t, bpMustGet(t, e, site.ID).HitCount)
}

// A watchpoint that was disabled is not looked at, so its frame can exit with nobody
// noticing. Enabling it finds out: it is removed, with the event, and the call fails as it
// does for an id that is not a breakpoint.
func TestWatchEnableAfterItsFrameExited(t *testing.T) {
	src := `
import "dbg"

func work() {
	var x = 1
	dbg.pause()
	dbg.tick()
	x = 2
}

func main() {
	work()
	dbg.pause()
	dbg.tick()
	print("end")
}
`
	env := varsStart(t, src)
	bp := dbpWatch(t, env, dbpLocalTarget(t, env, "x"))[0]
	require.NoError(t, env.e.SetBreakpointEnabled(bp.ID, false))

	stop := dbpResume(t, env)
	require.Equal(t, debugger.StopPause, stop.Reason)
	require.Len(t, env.e.Breakpoints(), 1, "nobody noticed that the frame exited")

	err := env.e.SetBreakpointEnabled(bp.ID, true)
	require.ErrorIs(t, err, debugger.ErrNoSuchBreakpoint)
	require.Empty(t, env.e.Breakpoints())
	require.False(t, env.e.TrapForTest())
	removed := dbgtest.Expect[debugger.WatchpointRemoved](env.s)
	require.Equal(t, bp.ID, removed.Breakpoint.ID)
	env.finish()
}

// A program that calls a function twice at the same depth: the frame of the second call has
// the coroutine, the depth, the function and the slots of the frame of the first.
const dbpTwoCalls = `
import "dbg"

func work(n) {
	var x = n
	dbg.pause()
	dbg.tick()
	x = x + 100
	dbg.tick()
}

func main() {
	work(1)
	work(2)
}
`

// A watchpoint on a variable in a frame that is disabled is not looked at, and the frame of
// the next call of the function cannot be told from the one it was made for. So it can be
// enabled again only in the stop that disabled it: after the program has run it is removed,
// with the event, the call fails as it does for an id that is not a breakpoint, and the
// variable of the other call is not watched.
func TestWatchDisabledInAFrameCannotBeEnabledAfterTheProgramRan(t *testing.T) {
	env := varsStart(t, dbpTwoCalls)
	bp := dbpWatch(t, env, dbpLocalTarget(t, env, "x"))[0]
	require.NoError(t, env.e.SetBreakpointEnabled(bp.ID, false))

	// In the stop that disabled it, it can be enabled again, and disabled again.
	require.NoError(t, env.e.SetBreakpointEnabled(bp.ID, true))
	require.NoError(t, env.e.SetBreakpointEnabled(bp.ID, false))

	stop := dbpResume(t, env)
	require.Equal(t, debugger.StopPause, stop.Reason, "x = x + 100 of the first call was not watched")
	require.Equal(t, "2", env.local("x").Value, "the second call")

	err := env.e.SetBreakpointEnabled(bp.ID, true)
	require.ErrorIs(t, err, debugger.ErrNoSuchBreakpoint)
	removed := dbgtest.Expect[debugger.WatchpointRemoved](env.s)
	require.Equal(t, bp.ID, removed.Breakpoint.ID)
	require.Contains(t, removed.Reason, "its frame cannot be recognized")
	require.Empty(t, env.e.Breakpoints())
	require.False(t, env.e.TrapForTest())

	env.finish()
	require.Equal(t, 2, engineCountStops(env.s.Events()), "the two pauses, and no change of the second call's x: %v", env.s.Events())
}

// A fresh target for the variable takes the place of a disabled watchpoint that the program has
// run since: the id, the enabled flag and the hit count stay, the location is the target's,
// and it is a disabled watchpoint of this stop, which can be enabled in it.
func TestWatchFreshTargetTakesThePlaceOfAStaleDisabledWatchpoint(t *testing.T) {
	env := varsStart(t, dbpTwoCalls)
	bp := dbpWatch(t, env, dbpLocalTarget(t, env, "x"))[0]
	stop := dbpResume(t, env)
	dbpRequireChange(t, env.e, stop, 1, dbpChange(bp.ID, "x", "1", "101"))
	require.NoError(t, env.e.SetBreakpointEnabled(bp.ID, false))

	stop = dbpResume(t, env)
	require.Equal(t, debugger.StopPause, stop.Reason, "the second call")

	got, err := env.e.SetDataBreakpoints([]debugger.WatchTarget{dbpLocalTarget(t, env, "x")})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, bp.ID, got[0].ID, "the id is kept")
	require.False(t, got[0].Enabled, "and the enabled flag")
	require.Equal(t, 1, got[0].HitCount, "and the hit count")
	require.True(t, got[0].Verified, got[0].Message)
	require.False(t, env.e.TrapForTest(), "it is disabled still")

	require.NoError(t, env.e.SetBreakpointEnabled(bp.ID, true))
	require.True(t, env.e.TrapForTest())
	stop = dbpResume(t, env)
	dbpRequireChange(t, env.e, stop, 1, dbpChange(bp.ID, "x", "2", "102"))
	require.Equal(t, 2, bpMustGet(t, env.e, bp.ID).HitCount)
	env.finish()
}

// A request whose target was found in a stop that is over is not verified, but it is a
// watchpoint, with an id. Asking again with a target found in this stop makes that
// watchpoint verified, whatever else it has, and binds it if it is enabled: the next change
// stops the program. A disabled one is verified but stays disabled, with no trap held.
func TestWatchFreshTargetVerifiesAStaleRequest(t *testing.T) {
	src := `
import "dbg"

func main() {
	var x = 1
	dbg.pause()
	dbg.tick()
	dbg.pause()
	dbg.tick()
	x = 2
	dbg.tick()
}
`
	for _, disabled := range []bool{false, true} {
		name := "enabled"
		if disabled {
			name = "disabled"
		}
		t.Run(name, func(t *testing.T) {
			env := varsStart(t, src)
			stale := dbpLocalTarget(t, env, "x")
			stop := dbpResume(t, env)
			require.Equal(t, debugger.StopPause, stop.Reason)

			got, err := env.e.SetDataBreakpoints([]debugger.WatchTarget{stale})
			require.NoError(t, err)
			require.False(t, got[0].Verified)
			require.Contains(t, got[0].Message, "program has run")
			id := got[0].ID
			if disabled {
				require.NoError(t, env.e.SetBreakpointEnabled(id, false))
			}

			got = dbpWatch(t, env, dbpLocalTarget(t, env, "x"))
			require.Equal(t, id, got[0].ID, "the same watchpoint")
			require.Empty(t, got[0].Message)
			require.Equal(t, !disabled, got[0].Enabled, "the enabled flag is kept")
			require.Equal(t, !disabled, env.e.TrapForTest())

			if disabled {
				require.NoError(t, env.e.SetBreakpointEnabled(id, true))
				require.True(t, env.e.TrapForTest())
			}
			stop = dbpResume(t, env)
			dbpRequireChange(t, env.e, stop, 1, dbpChange(id, "x", "1", "2"))
			env.finish()
		})
	}
}
