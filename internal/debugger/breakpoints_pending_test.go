package debugger_test

import (
	"context"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// These tests are about what a breakpoint does when something else is going on at the
// same instruction: a request for a stop that is in flight (a Pause, a safepoint), a
// stop of OnTrap that came first, the termination, and the evaluation of an
// expression. Each interleaving is built on purpose, not left to chance: the stress
// tests of breakpoints_race_test.go do the other half.

// bpWrapper is the debugger of a VM that wraps the engine, and does something right
// before the engine's OnBreak: what a test needs to make a request be in flight at the
// moment the interpreter calls the hook. Every other hook is the engine's.
type bpWrapper struct {
	*debugger.Engine
	beforeBreak func(m *vm.VM)
}

var _ vm.Debugger = (*bpWrapper)(nil)

func (w *bpWrapper) OnBreak(m *vm.VM) vm.Instr {
	if w.beforeBreak != nil {
		w.beforeBreak(m)
	}
	return w.Engine.OnBreak(m)
}

// bpNewWrapped creates a session of src, whose VM has not run, whose debugger is a
// bpWrapper. The test sets beforeBreak and runs the session.
func bpNewWrapped(t *testing.T, src string, opts ...dbgtest.Option) (*dbgtest.Session, *bpWrapper) {
	t.Helper()
	opts = append([]dbgtest.Option{dbgtest.NoRun()}, opts...)
	s := dbgtest.New(t, src, opts...)
	w := &bpWrapper{Engine: s.Engine()}
	s.VM().SetDebugger(w)
	return s, w
}

// bpWaitState spins until the engine is in the state, which is a way for a hook to be
// sure that a request made on another goroutine has been registered. It fails the
// test if that takes too long.
func bpWaitState(t *testing.T, e *debugger.Engine, want debugger.State) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for e.State() != want {
		if time.Now().After(deadline) {
			t.Errorf("the engine did not reach state %v: it is %v", want, e.State())
			return
		}
		runtime.Gosched()
	}
}

// A breakpoint that is reached while a Pause is in flight is the stop that the pause
// asks for: there is one stop, reported as the breakpoint with the pause satisfied, and
// when the program continues nothing stops it again.
func TestBreakpointHitWhileAPauseIsInFlight(t *testing.T) {
	src := `
import "dbg"

func main() {
	dbg.tick()
	print("target")
	dbg.tick()
	dbg.tick()
}
`
	s, w := bpNewWrapped(t, src)
	e := s.Engine()
	var once sync.Once
	w.beforeBreak = func(m *vm.VM) {
		once.Do(func() {
			// The request is registered, and the trap set, as the interpreter calls the
			// hook: the trap was not set when it looked at this instruction.
			err := e.Pause()
			if err != nil {
				t.Errorf("Pause: %v", err)
			}
			if e.State() != debugger.StateStopping {
				t.Errorf("the pause is not in flight: the state is %v", e.State())
			}
		})
	}
	bp := bpSetAt(t, e, src, `print("target")`) // Before the VM runs: patched directly.
	s.Run()
	engineExpectStarted(t, s)

	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Equal(t, debugger.StateStopped, e.State())
	require.Equal(t, int64(1), s.Ticks(), "stopped before the print")

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "target\n", s.Output())
	require.Equal(t, 1, engineCountStops(s.Events()), "one stop, whichever way the two raced: %v", s.Events())
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)
	require.Zero(t, e.SkipsConsumedForTest())
}

// A breakpoint that is reached while a safepoint is in flight is the stop that the
// safepoint runs in: the function runs in that stop, which is a stop the user sees, since
// it is the breakpoint's, and the program stays stopped until it is continued.
func TestBreakpointHitWhileASafepointIsInFlight(t *testing.T) {
	src := `
import "dbg"

func main() {
	dbg.tick()
	print("target")
}
`
	s, w := bpNewWrapped(t, src)
	e := s.Engine()

	type seen struct {
		state debugger.State
		fn    *vm.Fn
		ip    int
		out   string
	}
	var ran atomic.Int32
	var inFn seen
	fnDone := make(chan struct{})
	var once sync.Once
	w.beforeBreak = func(m *vm.VM) {
		once.Do(func() {
			go func() {
				err := e.AtSafepoint(func() {
					ran.Add(1)
					inFn.state = e.State()
					inFn.fn, inFn.ip = s.VM().DebugCurrent()
					inFn.out = s.Output()
				})
				if err != nil {
					t.Errorf("AtSafepoint: %v", err)
				}
				close(fnDone)
			}()
			bpWaitState(t, e, debugger.StateStopping)
		})
	}
	bp := bpSetAt(t, e, src, `print("target")`)
	s.Run()
	engineExpectStarted(t, s)

	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	<-fnDone
	require.Equal(t, int32(1), ran.Load(), "the function ran once")
	require.Equal(t, debugger.StateStopped, inFn.state, "in the stop of the breakpoint")
	require.Same(t, s.FnNamed("main"), inFn.fn)
	require.Equal(t, bp.Sites[0].IP, inFn.ip, "at the breakpoint")
	require.Empty(t, inFn.out)
	require.Equal(t, debugger.StateStopped, e.State(), "the program stays stopped")

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, 1, engineCountStops(s.Events()), "events: %v", s.Events())
	require.Equal(t, "target\n", s.Output())
}

// A safepoint that lands on a patched site must not swallow the breakpoint there. The
// stop of the safepoint is in OnTrap, before the instruction, and the OnBreak that
// follows its resume is a hit the user has not been told about: nothing the user could
// see stopped there. (The skip-once mark is for the stops that were reported.)
func TestSafepointAtAPatchedSiteDoesNotSwallowTheBreakpoint(t *testing.T) {
	src := `
import "dbg"

func main() {
	dbg.sync()
	print("after")
}
`
	var e *debugger.Engine
	var ran atomic.Int32
	// dbg.sync registers a safepoint request and returns, so the trap is set before
	// the instruction that follows the call, and OnTrap gets it.
	syncNative := func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		go func() {
			err := e.AtSafepoint(func() { ran.Add(1) })
			if err != nil {
				t.Errorf("AtSafepoint: %v", err)
			}
		}()
		bpWaitState(t, e, debugger.StateStopping)
		return nil, nil
	}
	s := dbgtest.New(t, src, dbgtest.WaitForStart(), dbgtest.WithNative("sync", syncNative),
		dbgtest.WithTimeout(10*time.Second))
	e = s.Engine()
	engineExpectStarted(t, s)

	main := s.FnNamed("main")
	calls := bpCallIPs(main)
	require.NotEmpty(t, calls)
	after := calls[0] + 1 // The instruction after the call of dbg.sync.
	addr, err := e.Index().Addr(main, after)
	require.NoError(t, err)
	bp, err := e.AddInstructionBreakpoint(addr)
	require.NoError(t, err)
	require.True(t, bp.Verified, bp.Message)

	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopInstructionBreakpoint, 1, bp.ID)
	require.Equal(t, int32(1), ran.Load(), "the safepoint ran, in its own stop, before the breakpoint")
	require.Equal(t, int64(0), e.SkipsConsumedForTest(), "an invisible stop leaves no mark")
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)
	require.Empty(t, s.Output())

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "after\n", s.Output())
	require.Equal(t, 1, engineCountStops(s.Events()), "events: %v", s.Events())
}

// A pause that lands on a patched site is a stop of OnTrap that the user is told
// about, so it wins: when the program continues, the breakpoint at that instruction is
// skipped, and not counted, as it is for the entry stop. The reverse of the safepoint.
func TestPauseAtAPatchedSiteIsReportedAsThePause(t *testing.T) {
	src := `
import "dbg"

func main() {
	dbg.pause()
	print("after")
}
`
	var e *debugger.Engine
	pauseNative := func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		err := e.Pause()
		if err != nil {
			t.Errorf("Pause: %v", err)
		}
		return nil, nil
	}
	s := dbgtest.New(t, src, dbgtest.WaitForStart(), dbgtest.WithNative("pause", pauseNative),
		dbgtest.WithTimeout(10*time.Second))
	e = s.Engine()
	engineExpectStarted(t, s)

	main := s.FnNamed("main")
	after := bpCallIPs(main)[0] + 1
	addr, err := e.Index().Addr(main, after)
	require.NoError(t, err)
	bp, err := e.AddInstructionBreakpoint(addr)
	require.NoError(t, err)

	bpRun(t, s)
	engineExpectStopped(t, s, debugger.StopPause, 1, false)
	require.Equal(t, after, engineStoppedAt(t, s).IP, "the pause is at the patched instruction")
	require.Zero(t, bpMustGet(t, e, bp.ID).HitCount)

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "after\n", s.Output())
	require.Equal(t, 1, engineCountStops(s.Events()), "one stop, the pause's: %v", s.Events())
	require.Equal(t, int64(1), e.SkipsConsumedForTest())
	require.Zero(t, bpMustGet(t, e, bp.ID).HitCount, "the skipped breakpoint is not counted")
}

// A hit while the engine is terminating does not stop the program, and is not
// counted: nobody would resume the stop.
func TestBreakpointHitWhileTerminatingDoesNotStop(t *testing.T) {
	src := `
func main() {
	print("target")
}
`
	s, w := bpNewWrapped(t, src)
	e := s.Engine()
	var once sync.Once
	w.beforeBreak = func(m *vm.VM) {
		once.Do(func() {
			err := e.Terminate()
			if err != nil {
				t.Errorf("Terminate: %v", err)
			}
		})
	}
	bp := bpSetAt(t, e, src, `print("target")`)
	s.Run()
	engineExpectStarted(t, s)

	err := s.WaitExit()
	engineRequireTerminated(t, s, err)
	require.Zero(t, engineCountStops(s.Events()), "events: %v", s.Events())
	require.Zero(t, bpMustGet(t, e, bp.ID).HitCount)
}

// While the program is stopped, the user can delete the breakpoint that it stopped at:
// the instruction goes back, and the program still executes the one that it was about
// to, which OnBreak got before the stop.
func TestBreakpointDeletedWhileStoppedAtIt(t *testing.T) {
	src := `
func main() {
	print("one")
	print("two")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	snap := bpSnapshot(s.Program())
	bp := bpSetAt(t, e, src, `print("one")`)
	bpRun(t, s)

	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.NoError(t, e.DeleteBreakpoints(bp.ID))
	require.Zero(t, e.PatchedSitesForTest())
	bpRequireUntouched(t, snap)
	_, ok := e.Breakpoint(bp.ID)
	require.False(t, ok)

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "one\ntwo\n", s.Output(), "the instruction that was patched ran")
}

// The same, with a breakpoint that is deleted and made again, at the same place, in the
// stop: the site is unpatched and patched again, and the program still runs the right
// instruction, and stops at the new breakpoint the next time it gets there.
func TestBreakpointReplacedWhileStoppedAtIt(t *testing.T) {
	src := `
import "dbg"

func main() {
	var i = 0
	while i < 3 {
		dbg.tick()
		i = i + 1
	}
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp := bpSetAt(t, e, src, "dbg.tick()")
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)

	require.NoError(t, e.DeleteBreakpoints(bp.ID))
	again := bpSetAt(t, e, src, "dbg.tick()")
	require.NotEqual(t, bp.ID, again.ID)
	bpContinue(t, s)

	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, again.ID)
	require.Equal(t, int64(1), s.Ticks(), "the first statement ran")
	require.NoError(t, e.ClearBreakpoints())
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, int64(3), s.Ticks())
}

// Breakpoints are disabled while a debugger evaluation runs (spec 11.2): the closure,
// which calls a function that has a breakpoint, returns its value, with no stop, no
// event and no hit counted. OnBreak still returns the original instruction at the
// patched site, which is what lets the evaluation go on. After the evaluation the
// breakpoint is hit as it was.
func TestBreakpointsAreDisabledDuringAnEvaluation(t *testing.T) {
	src := `
func helper(n) {
	var r = n * 2
	return r
}

func main() {
	var cb = func() { return helper(21) }
	var marker = 1
	print(helper(1), marker)
}
`
	s := bpStart(t, src)
	e := s.Engine()
	inHelper := bpSetAt(t, e, src, "var r = n * 2")
	atMarker := bpSetAt(t, e, src, "var marker = 1")
	bpRun(t, s)

	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, atMarker.ID)

	var rets []vm.Value
	var evalErr error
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
		cb, err := frame.Var(engineLocalOrigin(t, s, info.Fn, "cb"))
		if err != nil {
			t.Errorf("cb: %v", err)
			return
		}
		rets, evalErr = s.VM().DebugEval(context.Background(), cb, nil, 1)
	}))
	require.NoError(t, evalErr)
	require.Len(t, rets, 1)
	require.Equal(t, "42", rets[0].String(), "the closure ran helper through the patched site")

	require.Empty(t, s.Pending(), "no stop, no event: %v", s.Events())
	require.Equal(t, debugger.StateStopped, e.State())
	require.Zero(t, bpMustGet(t, e, inHelper.ID).HitCount, "not counted during the evaluation")
	require.Equal(t, 1, bpMustGet(t, e, atMarker.ID).HitCount)
	require.Equal(t, 2, e.PatchedSitesForTest(), "the breakpoints are in place")

	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, inHelper.ID)
	require.Equal(t, 1, bpMustGet(t, e, inHelper.ID).HitCount, "hit for real, in the program")
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "2 1\n", s.Output())
}

// A coroutine that the expression starts runs inside the evaluation, until it ends or
// blocks, and a breakpoint in it does not stop it: OnCoroutineStart and
// OnCoroutineExit announce it and do not park it.
func TestBreakpointsInACoroutineStartedByAnEvaluation(t *testing.T) {
	src := `
import "co"

func helper(n) {
	var r = n * 2
	return r
}

func worker() {
	helper(5)
}

func main() {
	var cb = func() {
		co.start(worker)
		return 1
	}
	var marker = 1
	print(marker)
}
`
	s := bpStart(t, src)
	e := s.Engine()
	inHelper := bpSetAt(t, e, src, "var r = n * 2")
	atMarker := bpSetAt(t, e, src, "var marker = 1")
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, atMarker.ID)

	var rets []vm.Value
	var evalErr error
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
		cb, err := frame.Var(engineLocalOrigin(t, s, info.Fn, "cb"))
		if err != nil {
			t.Errorf("cb: %v", err)
			return
		}
		rets, evalErr = s.VM().DebugEval(context.Background(), cb, nil, 1)
	}))
	require.NoError(t, evalErr)
	require.Equal(t, "1", rets[0].String())

	started := dbgtest.Expect[debugger.CoroutineStarted](s)
	require.NotEqual(t, uint32(1), started.ID)
	exited := dbgtest.Expect[debugger.CoroutineExited](s)
	require.Equal(t, started.ID, exited.ID)
	require.NoError(t, exited.Err)
	require.Empty(t, s.Pending(), "the evaluation stopped nothing: %v", s.Events())
	require.Zero(t, bpMustGet(t, e, inHelper.ID).HitCount)
	require.Equal(t, debugger.StateStopped, e.State())

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "1\n", s.Output())
	require.Equal(t, 1, engineCountStops(s.Events()), "events: %v", s.Events())
}

// OnBreak allocates nothing on the paths that do not stop. The evaluation path is
// measured: the closure that the evaluation runs calls a function through a patched
// site, and a wrapper around OnBreak measures the engine's own call.
func TestOnBreakDoesNotAllocateDuringAnEvaluation(t *testing.T) {
	src := `
func helper(n) {
	var r = n * 2
	return r
}

func main() {
	var cb = func() { return helper(21) }
	var marker = 1
	print(helper(1), marker)
}
`
	s, w := bpNewWrapped(t, src, dbgtest.WaitForStart())
	e := s.Engine()
	var measured atomic.Int32
	var allocs atomic.Int64
	allocs.Store(-1)
	w.beforeBreak = func(m *vm.VM) {
		if !m.DebugEvaluating() {
			return
		}
		measured.Add(1)
		a := testing.AllocsPerRun(100, func() { w.Engine.OnBreak(m) })
		allocs.Store(int64(a))
	}
	s.Run()
	engineExpectStarted(t, s)
	inHelper := bpSetAt(t, e, src, "var r = n * 2")
	atMarker := bpSetAt(t, e, src, "var marker = 1")
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, atMarker.ID)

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
		cb, err := frame.Var(engineLocalOrigin(t, s, info.Fn, "cb"))
		if err != nil {
			t.Errorf("cb: %v", err)
			return
		}
		_, err = s.VM().DebugEval(context.Background(), cb, nil, 1)
		if err != nil {
			t.Errorf("DebugEval: %v", err)
		}
	}))
	require.Equal(t, int32(1), measured.Load(), "OnBreak was called once, at the patched site")
	require.Equal(t, int64(0), allocs.Load(), "OnBreak allocated during the evaluation")
	require.Zero(t, bpMustGet(t, e, inHelper.ID).HitCount)

	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, inHelper.ID)
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
}

// The mark that skips a breakpoint after a pause stopped the program at it is used
// once: when the program comes back to the site, in the next iteration, the breakpoint
// is hit. The native pauses the program the first time only, with the request in flight
// as the instruction after the call, which has the breakpoint, is reached.
func TestSkippedBreakpointIsHitAtTheNextPass(t *testing.T) {
	src := `
import "dbg"

func main() {
	var i = 0
	while i < 3 {
		dbg.pause()
		print("pass", i)
		i = i + 1
	}
}
`
	var e *debugger.Engine
	var calls atomic.Int32
	pauseOnce := func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		if calls.Add(1) == 1 {
			err := e.Pause()
			if err != nil {
				t.Errorf("Pause: %v", err)
			}
		}
		return nil, nil
	}
	s := dbgtest.New(t, src, dbgtest.WaitForStart(), dbgtest.WithNative("pause", pauseOnce),
		dbgtest.WithTimeout(10*time.Second))
	e = s.Engine()
	engineExpectStarted(t, s)

	main := s.FnNamed("main")
	after := bpCallIPs(main)[0] + 1 // The instruction after dbg.pause().
	addr, err := e.Index().Addr(main, after)
	require.NoError(t, err)
	bp, err := e.AddInstructionBreakpoint(addr)
	require.NoError(t, err)

	bpRun(t, s)
	engineExpectStopped(t, s, debugger.StopPause, 1, false)
	require.Equal(t, after, engineStoppedAt(t, s).IP)
	bpContinue(t, s)

	// The first pass went through the site without a hit. The next two are hit.
	for pass := 1; pass <= 2; pass++ {
		bpExpectStopped(t, s, debugger.StopInstructionBreakpoint, 1, bp.ID)
		require.Equal(t, pass, bpMustGet(t, e, bp.ID).HitCount)
		bpContinue(t, s)
	}
	require.NoError(t, s.WaitExit())
	require.Equal(t, "pass 0\npass 1\npass 2\n", s.Output())
	require.Equal(t, int64(1), e.SkipsConsumedForTest())
	require.Equal(t, 3, engineCountStops(s.Events()), "events: %v", s.Events())
}

// OnBreak follows the rule of the evaluation (spec 11.2) by itself, and not because the
// engine happens to have a stop established: here the test holds the scheduler and
// calls vm.DebugEval directly, with every coroutine blocked, so the engine knows
// nothing of it and has no stop. The closure calls a function through a patched site,
// and the other starts a coroutine that does: neither may stop, or park the scratch
// coroutine, and the evaluation returns.
func TestEvaluationOutsideAStopOfTheEngineIsNotStoppedByBreakpoints(t *testing.T) {
	src := `
import "co"
import "dbg"

func helper(n) {
	var r = n * 2
	return r
}

func worker() {
	helper(5)
}

func main() {
	var direct = func() { return helper(21) }
	var spawn = func() {
		co.start(worker)
		return 7
	}
	dbg.offer(direct)
	dbg.offer(spawn)
	dbg.block()
	print(helper(1))
}
`
	var mu sync.Mutex
	var offered []vm.Value
	offer := func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		mu.Lock()
		defer mu.Unlock()
		offered = append(offered, args[0])
		return nil, nil
	}
	s := dbgtest.New(t, src, dbgtest.WaitForStart(), dbgtest.WithNative("offer", offer),
		dbgtest.WithTimeout(20*time.Second))
	e := s.Engine()
	engineExpectStarted(t, s)
	inHelper := bpSetAt(t, e, src, "var r = n * 2")
	bpRun(t, s)

	s.WaitBlocked(1)
	idle := s.VM().DebugHold()
	<-idle // Every coroutine is blocked: the world is stopped.

	mu.Lock()
	callables := slices.Clone(offered)
	mu.Unlock()
	require.Len(t, callables, 2)

	type result struct {
		rets []vm.Value
		err  error
	}
	eval := func(callable vm.Value) result {
		done := make(chan result, 1)
		go func() {
			rets, err := s.VM().DebugEval(context.Background(), callable, nil, 1)
			done <- result{rets, err}
		}()
		select {
		case r := <-done:
			return r
		case <-time.After(10 * time.Second):
			// OnBreak stopped the evaluation. Let it go, so that the test can end.
			t.Errorf("the evaluation did not return: a breakpoint stopped it")
			_ = e.Continue()
			return <-done
		}
	}

	direct := eval(callables[0])
	require.NoError(t, direct.err)
	require.Len(t, direct.rets, 1)
	require.Equal(t, "42", direct.rets[0].String())

	spawn := eval(callables[1])
	require.NoError(t, spawn.err)
	require.Len(t, spawn.rets, 1)
	require.Equal(t, "7", spawn.rets[0].String())
	s.VM().DebugRelease()

	started := dbgtest.Expect[debugger.CoroutineStarted](s)
	require.NotEqual(t, uint32(1), started.ID, "the coroutine the evaluation started")
	exited := dbgtest.Expect[debugger.CoroutineExited](s)
	require.Equal(t, started.ID, exited.ID)
	require.Empty(t, s.Pending(), "nothing was stopped or reported: %v", s.Events())
	require.Equal(t, debugger.StateRunning, e.State(), "the engine never stopped")
	require.Zero(t, bpMustGet(t, e, inHelper.ID).HitCount)

	// The program goes on, and the breakpoint is a breakpoint again.
	s.Unblock()
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, inHelper.ID)
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "2\n", s.Output())
}
