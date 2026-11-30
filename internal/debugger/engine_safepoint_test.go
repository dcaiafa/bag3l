package debugger_test

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// engineNoStopEvents fails the test if the events contain a stop: a safepoint is not
// reported, and neither is the pause that did not happen.
func engineNoStopEvents(t *testing.T, events []debugger.Event) {
	t.Helper()
	for _, ev := range events {
		switch ev.(type) {
		case debugger.Stopped, debugger.Continued:
			require.Fail(t, "a safepoint was reported", "events: %v", events)
		}
	}
}

// A safepoint in a program that runs: the world stops, the function sees it
// consistently (it is the running coroutine's, parked, and nothing moves while
// the function runs), the program goes on, and nothing is reported.
func TestSafepointWhileRunning(t *testing.T) {
	s := dbgtest.New(t, engineBusyProgram)
	e := s.Engine()

	engineExpectStarted(t, s)
	s.WaitTicks(10)

	var coroutineID uint32
	var inMain bool
	var ticks [2]int64
	var state debugger.State
	err := e.AtSafepoint(func() {
		co, ok := s.VM().DebugCurrentCoroutine()
		if !ok {
			t.Errorf("there is no current coroutine in the hook")
			return
		}
		coroutineID = co.ID()
		fn, _ := s.VM().DebugCurrent()
		inMain = fn == s.FnNamed("main")

		// Nothing moves while the function runs.
		ticks[0] = s.Ticks()
		for range 20 {
			runtime.Gosched()
		}
		ticks[1] = s.Ticks()
		state = e.State()
	})
	require.NoError(t, err)
	require.Equal(t, uint32(1), coroutineID)
	require.True(t, inMain)
	require.Equal(t, ticks[0], ticks[1], "the program ran during the safepoint")
	require.Equal(t, debugger.StateStopping, state, "a safepoint is not a stop the user sees")

	// The program goes on, with the trap clear again.
	s.WaitTicks(ticks[1] + 1000)
	traps := e.TrapsForTest()
	require.Equal(t, int64(1), traps, "the one trap that parked the program")
	s.WaitTicks(s.Ticks() + 1000)
	require.Equal(t, traps, e.TrapsForTest())
	require.Equal(t, debugger.StateRunning, e.State())

	s.Close()
	engineNoStopEvents(t, s.Events())
}

// A safepoint in a program that is stopped runs in the stop, without resuming
// anything, and the stop goes on.
func TestSafepointWhileStopped(t *testing.T) {
	s := dbgtest.New(t, engineBusyProgram)
	e := s.Engine()

	engineExpectStarted(t, s)
	s.WaitTicks(10)
	require.NoError(t, e.Pause())
	engineExpectStopped(t, s, debugger.StopPause, 1, false)

	var ticks, states []int64
	for range 3 {
		var state debugger.State
		var tick int64
		require.NoError(t, e.AtSafepoint(func() {
			state = e.State()
			tick = s.Ticks()
		}))
		ticks = append(ticks, tick)
		states = append(states, int64(state))
	}
	require.Equal(t, []int64{ticks[0], ticks[0], ticks[0]}, ticks)
	for _, state := range states {
		require.Equal(t, int64(debugger.StateStopped), state)
	}
	require.Equal(t, debugger.StateStopped, e.State(), "the stop goes on")
	require.Empty(t, s.Pending(), "the safepoints sent nothing")

	require.NoError(t, e.Continue())
	require.Equal(t, debugger.Continued{CoroutineID: 1}, dbgtest.Expect[debugger.Continued](s))
	s.WaitTicks(ticks[0] + 100)
}

// A safepoint in a program whose coroutines are all blocked runs at once, on the
// engine's side, without waiting for the sleep, and the program goes on.
func TestSafepointWhileEveryCoroutineIsBlocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := dbgtest.New(t, `
func main() {
	var tag = "main-local"
	print("start")
	sleep(10)
	print("done", tag)
}
`)
		e := s.Engine()

		engineExpectStarted(t, s)
		synctest.Wait()

		var state vm.CoroutineState
		var blockedIn string
		var tag vm.Value
		start := time.Now()
		err := e.AtSafepoint(func() {
			all := s.VM().DebugCoroutines()
			if len(all) != 1 {
				t.Errorf("want one coroutine, have %d", len(all))
				return
			}
			info := all[0].Info()
			state = info.State
			native, ok := info.BlockedIn.(*vm.NativeFn)
			if ok {
				blockedIn = native.Name()
			}
			frame, err := all[0].Frame(1)
			if err != nil {
				t.Errorf("frame: %v", err)
				return
			}
			fnInfo, err := frame.Info()
			if err != nil {
				t.Errorf("frame info: %v", err)
				return
			}
			tag, err = frame.Var(engineLocalOrigin(t, s, fnInfo.Fn, "tag"))
			if err != nil {
				t.Errorf("var: %v", err)
			}
		})
		require.NoError(t, err)
		require.Zero(t, time.Since(start), "the safepoint waited for the sleep")
		require.Equal(t, vm.CoroutineBlocked, state)
		require.Equal(t, "global._sleep", blockedIn)
		require.Equal(t, "main-local", tag.String())

		// Everything is blocked again, and the engine is Running: nothing is left of
		// the safepoint.
		synctest.Wait()
		require.Equal(t, debugger.StateRunning, e.State())
		require.Empty(t, s.Pending())

		dbgtest.Expect[debugger.CoroutineExited](s)
		require.NoError(t, s.ExpectExit())
		require.Equal(t, "start\ndone main-local\n", s.Output())
		engineNoStopEvents(t, s.Events())
	})
}

// A safepoint before the program starts runs on the caller's goroutine, with
// nothing running: the program cannot start until the function has returned. The
// function patches an OpBreak into main, which the program would stumble on, and
// which the engine's OnBreak does not know, if it were running meanwhile: it
// restores the instruction before it returns. It runs in a synctest bubble, so
// that "the program is waiting" is something the test can wait for: once every
// goroutine is blocked, nothing more will happen until the function returns.
func TestSafepointBeforeRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := dbgtest.New(t, `
func main() {
	print("hello")
}
`, dbgtest.NoRun())
		e := s.Engine()
		require.Equal(t, debugger.StateCreated, e.State())
		main := s.FnNamed("main")

		inFn := make(chan struct{})
		release := make(chan struct{})
		var wg sync.WaitGroup
		var safepointErr error
		wg.Go(func() {
			safepointErr = e.AtSafepoint(func() {
				orig := main.PatchBreak(0)
				close(inFn)
				<-release
				main.RestoreInstr(0, orig)
			})
		})

		<-inFn
		s.Run() // The program wants to start, and has to wait for the function.
		synctest.Wait()
		require.Equal(t, debugger.StateCreated, e.State(), "the program started during a safepoint")
		require.Empty(t, s.Pending())
		require.Empty(t, s.Output())

		close(release)
		wg.Wait()
		require.NoError(t, safepointErr)

		engineExpectStarted(t, s)
		require.NoError(t, s.WaitExit())
		require.Equal(t, "hello\n", s.Output())
	})
}

// A safepoint after the program has exited runs on the caller's goroutine too.
// There are no coroutines then, and the globals are as the program left them.
func TestSafepointAfterExit(t *testing.T) {
	s := dbgtest.New(t, `
var counter = 5

func main() {
	counter = counter + 1
}
`)
	e := s.Engine()
	require.NoError(t, s.WaitExit())
	require.Equal(t, debugger.StateExited, e.State())

	var coroutines int
	var counter vm.Value
	err := e.AtSafepoint(func() {
		coroutines = len(s.VM().DebugCoroutines())
		pkg := s.Program().MainPackage()
		for _, g := range pkg.DebugInfo().Globals {
			if g.Name == "counter" {
				counter, _ = pkg.DebugGlobal(g.Index)
			}
		}
	})
	require.NoError(t, err)
	require.Zero(t, coroutines)
	require.Equal(t, "6", counter.String())
}

// A function that writes to a variable of the stopped program is seen by the
// program when it goes on: the write is to the slot the interpreter reads, from
// the goroutine that owns the stop, and the race detector checks the order.
func TestSafepointWritesASlotTheProgramSees(t *testing.T) {
	s := dbgtest.New(t, engineFlagProgram)
	e := s.Engine()

	engineExpectStarted(t, s)
	s.WaitTicks(10)

	var before, after vm.Value
	err := e.AtSafepoint(func() {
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
		flag := engineLocalOrigin(t, s, info.Fn, "flag")
		before, err = frame.Var(flag)
		if err != nil {
			t.Errorf("read: %v", err)
			return
		}
		err = frame.SetVar(flag, vm.NewInt(7))
		if err != nil {
			t.Errorf("write: %v", err)
			return
		}
		after, _ = frame.Var(flag)
	})
	require.NoError(t, err)
	require.Equal(t, "0", before.String())
	require.Equal(t, "7", after.String())

	require.NoError(t, s.WaitExit())
	require.Equal(t, "flag 7\n", s.Output(), "the loop ended: the program saw the write")
}

// The same write, to a coroutine that is blocked in a native function, from the
// goroutine that the engine makes the stop on when every coroutine is blocked: it
// has not run anything, and the coroutine reads the slot after it is released.
func TestSafepointWritesASlotOfABlockedCoroutine(t *testing.T) {
	s := dbgtest.New(t, `
import "dbg"

func main() {
	var v = 1
	dbg.block()
	print("v", v)
}
`)
	e := s.Engine()

	engineExpectStarted(t, s)
	s.WaitBlocked(1)

	err := e.AtSafepoint(func() {
		all := s.VM().DebugCoroutines()
		if len(all) != 1 {
			t.Errorf("want one coroutine, have %d", len(all))
			return
		}
		// Frame 0 is the native function, and frame 1 main, at the call.
		frame, err := all[0].Frame(1)
		if err != nil {
			t.Errorf("frame: %v", err)
			return
		}
		info, err := frame.Info()
		if err != nil {
			t.Errorf("frame info: %v", err)
			return
		}
		err = frame.SetVar(engineLocalOrigin(t, s, info.Fn, "v"), vm.NewInt(9))
		if err != nil {
			t.Errorf("write: %v", err)
		}
	})
	require.NoError(t, err)

	s.Unblock()
	require.NoError(t, s.WaitExit())
	require.Equal(t, "v 9\n", s.Output())
}

// Concurrent safepoints are serialized: the functions never overlap, each runs
// once, and what they share needs no lock (the race detector checks).
func TestConcurrentSafepointsAreSerialized(t *testing.T) {
	const callers, perCaller = 8, 25

	s := dbgtest.New(t, engineBusyProgram)
	e := s.Engine()
	engineExpectStarted(t, s)
	s.WaitTicks(10)

	var inFn atomic.Int32
	var overlapped atomic.Bool
	runs := 0 // Not atomic: the functions are serialized.

	var wg sync.WaitGroup
	for range callers {
		wg.Go(func() {
			for range perCaller {
				err := e.AtSafepoint(func() {
					if inFn.Add(1) != 1 {
						overlapped.Store(true)
					}
					runs++
					runtime.Gosched()
					inFn.Add(-1)
				})
				if err != nil {
					t.Errorf("AtSafepoint: %v", err)
				}
			}
		})
	}
	wg.Wait()

	require.False(t, overlapped.Load(), "two safepoint functions ran at once")
	require.Equal(t, callers*perCaller, runs)
	s.WaitTicks(s.Ticks() + 100)
}

// A panic in the function is recovered and returned, and the engine is as it was:
// the program goes on and the next safepoint, pause and stop work.
func TestSafepointPanicIsRecovered(t *testing.T) {
	s := dbgtest.New(t, engineBusyProgram)
	e := s.Engine()
	engineExpectStarted(t, s)
	s.WaitTicks(10)

	err := e.AtSafepoint(func() { panic("boom") })
	var panicErr *debugger.PanicError
	require.ErrorAs(t, err, &panicErr)
	require.Equal(t, "boom", panicErr.Value)
	require.NotEmpty(t, panicErr.Stack)
	require.Contains(t, err.Error(), "boom")

	// The program was resumed, and the engine is Running, not stuck in a stop.
	s.WaitTicks(s.Ticks() + 100)
	ran := false
	require.NoError(t, e.AtSafepoint(func() { ran = true }))
	require.True(t, ran)

	// A stop that the user sees survives a panic too, in WhileStopped.
	require.NoError(t, e.Pause())
	engineExpectStopped(t, s, debugger.StopPause, 1, false)
	err = e.WhileStopped(func(debugger.StopInfo) { panic(errors.New("again")) })
	require.ErrorAs(t, err, &panicErr)
	require.Equal(t, debugger.StateStopped, e.State())
	require.NoError(t, e.Continue())
	dbgtest.Expect[debugger.Continued](s)
	s.WaitTicks(s.Ticks() + 100)
}

// A panic in the function of a safepoint that runs directly, before the program
// starts and after it ends, is recovered too, and does not keep the program from
// starting.
func TestSafepointPanicBeforeRunAndAfterExit(t *testing.T) {
	s := dbgtest.New(t, `func main() {}`, dbgtest.NoRun())
	e := s.Engine()

	var panicErr *debugger.PanicError
	require.ErrorAs(t, e.AtSafepoint(func() { panic("before") }), &panicErr)
	require.Equal(t, "before", panicErr.Value)

	s.Run()
	require.NoError(t, s.WaitExit())
	require.ErrorAs(t, e.AtSafepoint(func() { panic("after") }), &panicErr)
	require.Equal(t, "after", panicErr.Value)
	require.NoError(t, e.AtSafepoint(func() {}))
}

// WhileStopped runs only in a stop the user sees, and says why it does not.
func TestWhileStoppedByState(t *testing.T) {
	noop := func(debugger.StopInfo) { t.Errorf("the function must not run") }

	t.Run("created", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.NoRun())
		require.ErrorIs(t, s.Engine().WhileStopped(noop), debugger.ErrNotStarted)
	})

	t.Run("waiting", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart())
		engineExpectStarted(t, s)
		require.ErrorIs(t, s.Engine().WhileStopped(noop), debugger.ErrNotStarted)
	})

	t.Run("running", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram)
		engineExpectStarted(t, s)
		s.WaitTicks(10)
		require.ErrorIs(t, s.Engine().WhileStopped(noop), debugger.ErrNotStopped)
	})

	t.Run("stopped", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart())
		e := s.Engine()
		engineExpectStarted(t, s)
		require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
		engineExpectStopped(t, s, debugger.StopEntry, 1, false)

		var got debugger.StopInfo
		require.NoError(t, e.WhileStopped(func(info debugger.StopInfo) { got = info }))
		require.Equal(t, debugger.StopInfo{Reason: debugger.StopEntry, CoroutineID: 1}, got)
	})

	t.Run("exited", func(t *testing.T) {
		s := dbgtest.New(t, `func main() {}`)
		require.NoError(t, s.WaitExit())
		require.ErrorIs(t, s.Engine().WhileStopped(noop), debugger.ErrExited)
	})
}

// The methods that wait for the stopped world fail, instead of deadlocking, when a
// function that runs in the stop calls them; the ones that do not wait are fine,
// and so is Terminate, which ends the program when the function returns.
func TestReentrantCallsFail(t *testing.T) {
	probe := func(e *debugger.Engine) map[string]error {
		return map[string]error{
			"AtSafepoint":  e.AtSafepoint(func() {}),
			"WhileStopped": e.WhileStopped(func(debugger.StopInfo) {}),
			"Continue":     e.Continue(),
			"Start":        e.Start(debugger.StartOptions{}),
			"Wait":         e.Wait(),
		}
	}
	requireReentrant := func(t *testing.T, got map[string]error, names ...string) {
		t.Helper()
		for _, name := range names {
			require.ErrorIs(t, got[name], debugger.ErrReentrant, name)
		}
	}

	t.Run("a safepoint of a running program", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram)
		e := s.Engine()
		engineExpectStarted(t, s)
		s.WaitTicks(10)

		var got map[string]error
		require.NoError(t, e.AtSafepoint(func() { got = probe(e) }))
		requireReentrant(t, got, "AtSafepoint", "Wait")
		require.ErrorIs(t, got["WhileStopped"], debugger.ErrNotStopped, "the stop is not one the user sees")
		require.ErrorIs(t, got["Continue"], debugger.ErrNotStopped, "the stop is not one the user sees")
	})

	t.Run("a stop the user sees", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart())
		e := s.Engine()
		engineExpectStarted(t, s)
		require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
		engineExpectStopped(t, s, debugger.StopEntry, 1, false)

		var got map[string]error
		require.NoError(t, e.WhileStopped(func(debugger.StopInfo) { got = probe(e) }))
		requireReentrant(t, got, "AtSafepoint", "WhileStopped", "Continue", "Wait")
		require.ErrorIs(t, got["Start"], debugger.ErrAlreadyStarted)
	})

	t.Run("an idle world", func(t *testing.T) {
		s := dbgtest.New(t, `
import "dbg"

func main() {
	dbg.block()
}
`)
		e := s.Engine()
		engineExpectStarted(t, s)
		s.WaitBlocked(1)

		var got map[string]error
		require.NoError(t, e.AtSafepoint(func() { got = probe(e) }))
		requireReentrant(t, got, "AtSafepoint", "Wait")
		require.ErrorIs(t, got["Continue"], debugger.ErrNotStopped)
	})

	t.Run("the start gate", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart())
		e := s.Engine()
		engineExpectStarted(t, s)

		var got map[string]error
		require.NoError(t, e.AtSafepoint(func() { got = probe(e) }))
		requireReentrant(t, got, "AtSafepoint", "Start", "Wait")
	})

	t.Run("a function that runs directly", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.NoRun())
		e := s.Engine()

		var got map[string]error
		require.NoError(t, e.AtSafepoint(func() { got = probe(e) }))
		requireReentrant(t, got, "AtSafepoint", "Wait")
	})

	t.Run("Terminate from a function ends the program", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart())
		e := s.Engine()
		engineExpectStarted(t, s)
		require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
		engineExpectStopped(t, s, debugger.StopEntry, 1, false)

		require.NoError(t, e.WhileStopped(func(debugger.StopInfo) {
			err := e.Terminate()
			if err != nil {
				t.Errorf("Terminate: %v", err)
			}
		}))
		require.ErrorIs(t, s.WaitExit(), debugger.ErrTerminated)
	})
}
