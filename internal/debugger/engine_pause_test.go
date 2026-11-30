package debugger_test

import (
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// A busy loop is paused, continued, and paused again. The debug trap is only set
// while a pause is on its way: while the program runs, OnTrap is not called.
func TestPauseBusyLoopContinuePauseAgain(t *testing.T) {
	s := dbgtest.New(t, engineBusyProgram)
	e := s.Engine()

	engineExpectStarted(t, s)
	s.WaitTicks(100)
	require.Equal(t, debugger.StateRunning, e.State())
	require.Zero(t, e.TrapsForTest(), "a program that runs freely is not trapped")

	require.NoError(t, e.Pause())
	engineExpectStopped(t, s, debugger.StopPause, 1, false)
	require.Equal(t, debugger.StateStopped, e.State())

	// The program is stopped: it does not tick, however often we look.
	var before, after int64
	require.NoError(t, e.WhileStopped(func(debugger.StopInfo) { before = s.Ticks() }))
	for range 20 {
		require.NoError(t, e.WhileStopped(func(debugger.StopInfo) { after = s.Ticks() }))
	}
	require.Equal(t, before, after)

	// It stopped in main, before an instruction, in a coroutine that is the one
	// the stop reports.
	var inMain, current bool
	require.NoError(t, e.WhileStopped(func(debugger.StopInfo) {
		fn, _ := s.VM().DebugCurrent()
		inMain = fn == s.FnNamed("main")
		co, ok := s.VM().DebugCurrentCoroutine()
		current = ok && co.ID() == 1
	}))
	require.True(t, inMain)
	require.True(t, current)

	require.NoError(t, e.Continue())
	require.Equal(t, debugger.StateRunning, e.State())
	require.Equal(t, debugger.Continued{CoroutineID: 1}, dbgtest.Expect[debugger.Continued](s))

	// The program runs again, with the trap clear: it makes progress and OnTrap is
	// not called, which is how the engine pays nothing for a program it does not
	// stop.
	traps := e.TrapsForTest()
	s.WaitTicks(before + 1000)
	require.Equal(t, traps, e.TrapsForTest(), "the trap was left set after the resume")

	require.NoError(t, e.Pause())
	engineExpectStopped(t, s, debugger.StopPause, 1, false)
	require.Greater(t, e.TrapsForTest(), traps)
	require.NoError(t, e.Continue())
	dbgtest.Expect[debugger.Continued](s)

	traps = e.TrapsForTest()
	s.WaitTicks(s.Ticks() + 1000)
	require.Equal(t, traps, e.TrapsForTest())
}

// A pause while the only coroutine sleeps takes effect at once, without waiting
// for the sleep to end: the world is idle, and the stop reports the coroutine
// that is blocked, inside the native function it is blocked in. The program
// finishes when it is continued.
func TestPauseWhileTheOnlyCoroutineSleeps(t *testing.T) {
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
		synctest.Wait() // The program is in sleep.
		require.Equal(t, "start\n", s.Output())
		require.Equal(t, debugger.StateRunning, e.State())

		start := time.Now()
		require.NoError(t, e.Pause())
		engineExpectStopped(t, s, debugger.StopPause, 1, true)
		require.Zero(t, time.Since(start), "the pause waited instead of taking effect at once")
		require.Equal(t, debugger.StateStopped, e.State())

		// The coroutine is blocked in the native function sleep, with its frames.
		var info vm.DebugCoroutineInfo
		var names []string
		var tag vm.Value
		err := e.AtSafepoint(func() {
			all := s.VM().DebugCoroutines()
			if len(all) != 1 {
				t.Errorf("want 1 coroutine, have %d", len(all))
				return
			}
			info = all[0].Info()
			for _, fr := range all[0].Frames() {
				frameInfo, err := fr.Info()
				if err != nil {
					t.Errorf("frame: %v", err)
					return
				}
				if frameInfo.Native != nil {
					names = append(names, "[native]")
				} else {
					names = append(names, frameInfo.Fn.DebugInfo().Name)
					if frameInfo.Fn.DebugInfo().Name == "main" {
						slot := frameInfo.Fn.DebugInfo().Locals[0].Slot
						tag, _ = fr.Var(vm.VarOrigin{Kind: vm.OriginLocal, Index: slot})
					}
				}
			}
		})
		require.NoError(t, err)
		require.Equal(t, uint32(1), info.ID)
		require.Equal(t, vm.CoroutineBlocked, info.State)
		native, ok := info.BlockedIn.(*vm.NativeFn)
		require.True(t, ok, "%T", info.BlockedIn)
		require.Equal(t, "global._sleep", native.Name())
		require.Equal(t, []string{"[native]", "main", "$main"}, names)
		require.Equal(t, "main-local", tag.String())
		require.Equal(t, "start\n", s.Output(), "the program has not gone on")

		require.NoError(t, e.Continue())
		dbgtest.Expect[debugger.Continued](s)
		dbgtest.Expect[debugger.CoroutineExited](s)
		require.NoError(t, s.ExpectExit())
		require.Equal(t, "start\ndone main-local\n", s.Output())
		require.Equal(t, 10*time.Second, time.Since(start), "the sleep took the time it takes")
	})
}

// A pause while one coroutine sleeps and another runs stops the one that runs, at
// its next instruction. It is not an idle stop, and the sleeping coroutine is
// listed as blocked, in its native function.
func TestPauseWithOneCoroutineBlockedAndOneBusy(t *testing.T) {
	s := dbgtest.New(t, `
import "co"
import "dbg"

func blocker() {
	dbg.block()
}

func main() {
	co.start(blocker)
	while true {
		dbg.tick()
	}
}
`)
	e := s.Engine()

	engineExpectStartedIDs(t, s, 1, 2)
	s.WaitBlocked(1)
	s.WaitTicks(1) // main is running its loop.

	require.NoError(t, e.Pause())
	engineExpectStopped(t, s, debugger.StopPause, 1, false)

	var infos []vm.DebugCoroutineInfo
	require.NoError(t, e.WhileStopped(func(debugger.StopInfo) {
		for _, co := range s.VM().DebugCoroutines() {
			infos = append(infos, co.Info())
		}
	}))
	require.Len(t, infos, 2)
	require.Equal(t, uint32(1), infos[0].ID)
	require.Equal(t, vm.CoroutineRunning, infos[0].State)
	require.Equal(t, uint32(2), infos[1].ID)
	require.Equal(t, vm.CoroutineBlocked, infos[1].State)
	native, ok := infos[1].BlockedIn.(*vm.NativeFn)
	require.True(t, ok)
	require.True(t, strings.HasSuffix(native.Name(), "nativeBlock"), native.Name())

	// The blocked coroutine can be released while the program is stopped: its
	// native function returns, and it waits for the dispatch the hold forbids.
	s.Unblock()
	require.NoError(t, e.Continue())
	dbgtest.Expect[debugger.Continued](s)
}

// The same with a sleep, in a bubble: the busy coroutine never blocks, so the
// bubble's time does not advance and the other stays asleep, and the pause stops
// the one that runs.
func TestPauseWithOneCoroutineSleepingAndOneBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := dbgtest.New(t, `
import "co"
import "dbg"

func sleeper() {
	sleep(3600)
}

func main() {
	co.start(sleeper)
	while true {
		dbg.tick()
	}
}
`)
		e := s.Engine()

		engineExpectStartedIDs(t, s, 1, 2)
		s.WaitTicks(1) // The sleeper started first, and is asleep by now.

		require.NoError(t, e.Pause())
		engineExpectStopped(t, s, debugger.StopPause, 1, false)

		var infos []vm.DebugCoroutineInfo
		require.NoError(t, e.WhileStopped(func(debugger.StopInfo) {
			for _, co := range s.VM().DebugCoroutines() {
				infos = append(infos, co.Info())
			}
		}))
		require.Len(t, infos, 2)
		require.Equal(t, vm.CoroutineRunning, infos[0].State)
		require.Equal(t, vm.CoroutineBlocked, infos[1].State)
		native, ok := infos[1].BlockedIn.(*vm.NativeFn)
		require.True(t, ok)
		require.Equal(t, "global._sleep", native.Name())

		require.NoError(t, e.Continue())
		dbgtest.Expect[debugger.Continued](s)
	})
}

// A pause while every coroutine is blocked, without a timer: the stop is idle and
// reports the coroutine that is blocked.
func TestPauseWhileTheCoroutineIsBlockedInANative(t *testing.T) {
	s := dbgtest.New(t, `
import "dbg"

func main() {
	dbg.block()
	print("released")
}
`)
	e := s.Engine()

	engineExpectStarted(t, s)
	s.WaitBlocked(1)
	require.NoError(t, e.Pause())
	engineExpectStopped(t, s, debugger.StopPause, 1, true)

	// The result of the native function is held: it returns, and the coroutine
	// waits.
	s.Unblock()
	var states []vm.CoroutineState
	require.NoError(t, e.WhileStopped(func(debugger.StopInfo) {
		for _, co := range s.VM().DebugCoroutines() {
			states = append(states, co.Info().State)
		}
	}))
	require.Len(t, states, 1)
	require.Empty(t, s.Output())

	require.NoError(t, e.Continue())
	require.NoError(t, s.WaitExit())
	require.Equal(t, "released\n", s.Output())
}

// A pause while several coroutines are blocked reports the one with the lowest id,
// whether or not it is the main one, and lists every one as blocked.
func TestPauseWhileAllCoroutinesAreBlocked(t *testing.T) {
	prelude := `
import "co"

func w1() {
	sleep(1)
}

func w2() {
	sleep(2)
}
`
	for _, tc := range []struct {
		name string
		main string
		want uint32
		ids  []uint32

		// exited is the coroutines that have ended by the time everything sleeps.
		exited []uint32
	}{
		{
			name: "main sleeps too",
			main: `
func main() {
	co.start(w1)
	co.start(w2)
	sleep(3)
}`,
			want: 1,
			ids:  []uint32{1, 2, 3},
		},
		{
			name: "main has ended",
			main: `
func main() {
	co.start(w1)
	co.start(w2)
}`,
			want:   2,
			ids:    []uint32{2, 3},
			exited: []uint32{1},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := dbgtest.New(t, prelude+tc.main)
				e := s.Engine()

				engineExpectStartedIDs(t, s, 1, 2, 3)
				for _, id := range tc.exited {
					exited := dbgtest.Expect[debugger.CoroutineExited](s)
					require.Equal(t, debugger.CoroutineExited{ID: id}, exited)
				}
				synctest.Wait() // Every coroutine is asleep.

				require.NoError(t, e.Pause())
				engineExpectStopped(t, s, debugger.StopPause, tc.want, true)

				var ids []uint32
				var states []vm.CoroutineState
				require.NoError(t, e.AtSafepoint(func() {
					for _, co := range s.VM().DebugCoroutines() {
						ids = append(ids, co.ID())
						states = append(states, co.Info().State)
					}
				}))
				require.Equal(t, tc.ids, ids)
				for _, state := range states {
					require.Equal(t, vm.CoroutineBlocked, state)
				}

				require.NoError(t, e.Continue())
				dbgtest.Expect[debugger.Continued](s)
				for {
					ev := s.NextEvent(0)
					exited, ok := ev.(debugger.Exited)
					if ok {
						require.NoError(t, exited.Err)
						break
					}
				}
				dbgtest.Expect[debugger.Terminated](s)
			})
		})
	}
}

// The stop only holds the results of native functions that are in flight: sleeps
// go on while the program is stopped, and a coroutine whose sleep ends then is
// ready, not blocked, and does not run until the program is continued. Then the
// coroutines run in the order their sleeps ended.
func TestIdleStopHoldsTheResultsOfNatives(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := dbgtest.New(t, `
import "co"

func a() {
	sleep(2)
	print("a")
}

func b() {
	sleep(1)
	print("b")
}

func main() {
	co.start(a)
	co.start(b)
	sleep(10)
	print("main")
}
`)
		e := s.Engine()

		engineExpectStartedIDs(t, s, 1, 2, 3)
		synctest.Wait()
		require.NoError(t, e.Pause())
		engineExpectStopped(t, s, debugger.StopPause, 1, true)

		// Five seconds go by while the program is stopped. The sleeps of a and b are
		// over, and main's is not.
		time.Sleep(5 * time.Second)

		var states []vm.CoroutineState
		require.NoError(t, e.WhileStopped(func(debugger.StopInfo) {
			for _, co := range s.VM().DebugCoroutines() {
				states = append(states, co.Info().State)
			}
		}))
		require.Equal(t, []vm.CoroutineState{
			vm.CoroutineBlocked, // main, 1: until 10 s.
			vm.CoroutineReady,   // a, 2: its sleep ended at 2 s, and it waits.
			vm.CoroutineReady,   // b, 3: its sleep ended at 1 s, and it waits.
		}, states)
		require.Empty(t, s.Output(), "nothing ran while the program was stopped")

		require.NoError(t, e.Continue())
		dbgtest.Expect[debugger.Continued](s)
		for {
			ev := s.NextEvent(0)
			_, ok := ev.(debugger.Exited)
			if ok {
				break
			}
		}
		require.Equal(t, "b\na\nmain\n", s.Output(), "b's sleep ended first, so b runs first")
	})
}

// A pause that arrives while a stop that only serves a safepoint is in progress
// turns it into a stop the user sees: it is not lost.
func TestPauseDuringASafepointBecomesAStop(t *testing.T) {
	s := dbgtest.New(t, engineBusyProgram)
	e := s.Engine()

	engineExpectStarted(t, s)
	s.WaitTicks(10)

	inFn := make(chan struct{})
	release := make(chan struct{})
	var wg sync.WaitGroup
	var safepointErr error
	wg.Go(func() {
		safepointErr = e.AtSafepoint(func() {
			close(inFn)
			<-release
		})
	})

	// The safepoint is running its function: the world is stopped, and nobody has
	// been told, so the engine is Stopping, not Stopped.
	<-inFn
	require.Equal(t, debugger.StateStopping, e.State())
	require.ErrorIs(t, e.Continue(), debugger.ErrNotStopped)
	require.Empty(t, s.Pending())

	require.NoError(t, e.Pause())
	close(release)
	wg.Wait()
	require.NoError(t, safepointErr)

	// The stop is reported now, and the program stays stopped until continued.
	engineExpectStopped(t, s, debugger.StopPause, 1, false)
	require.Equal(t, debugger.StateStopped, e.State())
	require.NoError(t, e.Continue())
	dbgtest.Expect[debugger.Continued](s)
}

// A Pause made by a function that runs in a stop whose resume has begun is honored:
// the function was accepted before the Continue, so it runs before the resume ends,
// and it cannot wait for the resume, which waits for it. The program stops again
// right after the resume, with reason pause, and the Continued comes before that
// Stopped. The test runs in a synctest bubble, so that "the Continue has begun the
// resume" is something it can wait for. The program blocks after its first
// statement instead of looping: if the stop never comes nothing is running, the
// bubble's clock advances, and the test fails on a timeout instead of hanging.
func TestPauseFromAFunctionOfAStopThatIsResuming(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := dbgtest.New(t, `
import "dbg"

func main() {
	dbg.tick()
	dbg.block()
}
`, dbgtest.WaitForStart())
		e := s.Engine()

		engineExpectStarted(t, s)
		require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
		engineExpectStopped(t, s, debugger.StopEntry, 1, false)

		release := make(chan struct{})
		var wg sync.WaitGroup
		var whileStoppedErr, pauseErr, continueErr error
		wg.Go(func() {
			whileStoppedErr = e.WhileStopped(func(debugger.StopInfo) {
				<-release
				pauseErr = e.Pause()
			})
		})
		synctest.Wait() // The function is running in the stop.
		wg.Go(func() { continueErr = e.Continue() })
		synctest.Wait() // The Continue has begun the resume, and waits for the function.
		_, stopped := e.CurrentStop()
		require.False(t, stopped, "the resume has begun")

		close(release)
		wg.Wait()
		require.NoError(t, whileStoppedErr)
		require.NoError(t, pauseErr)
		require.NoError(t, continueErr)

		require.Equal(t, debugger.Continued{CoroutineID: 1}, dbgtest.Expect[debugger.Continued](s))
		engineExpectStopped(t, s, debugger.StopPause, 1, false)
		require.Equal(t, debugger.StateStopped, e.State())
		require.Zero(t, s.Ticks(), "the program stopped right after the resume")

		require.NoError(t, e.Continue())
		dbgtest.Expect[debugger.Continued](s)
		s.WaitBlocked(1) // The program went on.
	})
}

// Pause says what it does in each state.
func TestPauseByState(t *testing.T) {
	t.Run("created", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.NoRun())
		require.ErrorIs(t, s.Engine().Pause(), debugger.ErrNotStarted)
	})

	t.Run("waiting", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart())
		engineExpectStarted(t, s)
		require.ErrorIs(t, s.Engine().Pause(), debugger.ErrNotStarted)
	})

	t.Run("stopped", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart())
		e := s.Engine()
		engineExpectStarted(t, s)
		require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
		engineExpectStopped(t, s, debugger.StopEntry, 1, false)

		// Already stopped: nothing to do, and no second stop.
		require.NoError(t, e.Pause())
		require.NoError(t, e.Pause())
		require.NoError(t, e.Continue())
		dbgtest.Expect[debugger.Continued](s)
		s.WaitTicks(10)
		s.Close()
		require.Equal(t, 1, engineCountStops(s.Events()), "the pauses of a stopped program made no stop: %v", s.Events())
	})

	t.Run("exited", func(t *testing.T) {
		s := dbgtest.New(t, `func main() {}`)
		require.NoError(t, s.WaitExit())
		require.ErrorIs(t, s.Engine().Pause(), debugger.ErrExited)
	})

	t.Run("terminating", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram)
		engineExpectStarted(t, s)
		s.WaitTicks(10)
		require.NoError(t, s.Engine().Terminate())
		require.ErrorIs(t, s.Engine().Pause(), debugger.ErrTerminating)
	})

	t.Run("a pause of a running program that is pending twice stops once", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram)
		e := s.Engine()
		engineExpectStarted(t, s)
		s.WaitTicks(10)
		require.NoError(t, e.Pause())
		require.NoError(t, e.Pause())
		engineExpectStopped(t, s, debugger.StopPause, 1, false)
		require.NoError(t, e.Continue())
		dbgtest.Expect[debugger.Continued](s)
		s.WaitTicks(s.Ticks() + 100)
		s.Close()
		require.Equal(t, 1, engineCountStops(s.Events()), "events: %v", s.Events())
	})
}
