package debugger_test

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// engineRequireTerminated checks that the program ended because it was terminated: Run
// returned an error that is the sentinel, not recoverable, and marked as injected
// by the VM, and the events are in order.
func engineRequireTerminated(t *testing.T, s *dbgtest.Session, err error) {
	t.Helper()
	require.ErrorIs(t, err, debugger.ErrTerminated)

	var rerr *vm.RuntimeError
	require.ErrorAs(t, err, &rerr)
	require.False(t, rerr.Recoverable(), "a try/catch must not be able to catch the termination")
	require.True(t, rerr.Injected())

	events := s.Events()
	engineCheckEventOrder(t, events)
	exited, ok := events[len(events)-2].(debugger.Exited)
	require.True(t, ok)
	require.ErrorIs(t, exited.Err, debugger.ErrTerminated, "Exited says the program was terminated")
}

// A program that is stopped is terminated by resuming it, so that the error is
// delivered: it ends at its next instruction boundary, without running its
// statements. The stop is ended with a Continued, like any other.
func TestTerminateWhileStopped(t *testing.T) {
	s := dbgtest.New(t, `
func main() {
	print("not printed")
}
`, dbgtest.WaitForStart())
	e := s.Engine()

	engineExpectStarted(t, s)
	require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
	engineExpectStopped(t, s, debugger.StopEntry, 1, false)

	require.NoError(t, e.Terminate())
	require.NotEqual(t, debugger.StateStopped, e.State(), "Terminate resumed the program")
	require.Equal(t, debugger.Continued{CoroutineID: 1}, dbgtest.Expect[debugger.Continued](s))
	exited := dbgtest.Expect[debugger.CoroutineExited](s)
	require.ErrorIs(t, exited.Err, debugger.ErrTerminated)

	err := s.ExpectExit()
	engineRequireTerminated(t, s, err)
	require.Empty(t, s.Output())
}

// A program that is running is interrupted: the coroutine that runs gets the
// error at its next instruction.
func TestTerminateWhileRunning(t *testing.T) {
	s := dbgtest.New(t, engineBusyProgram)
	e := s.Engine()

	engineExpectStarted(t, s)
	s.WaitTicks(100)
	require.NoError(t, e.Terminate())

	err := s.WaitExit()
	engineRequireTerminated(t, s, err)
	require.Equal(t, debugger.StateExited, e.State())
}

// A program that is blocked in sleep is woken up, and ends at once, without
// waiting for the sleep.
func TestTerminateWhileBlockedInSleep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := dbgtest.New(t, `
func main() {
	print("start")
	sleep(3600)
	print("not printed")
}
`)
		e := s.Engine()

		engineExpectStarted(t, s)
		synctest.Wait()
		start := time.Now()
		require.NoError(t, e.Terminate())

		err := s.WaitExit()
		engineRequireTerminated(t, s, err)
		require.Zero(t, time.Since(start), "the program waited for the sleep")
		require.Equal(t, "start\n", s.Output())
	})
}

// A program that is stopped in an idle world, every coroutine blocked, is
// terminated too: the stop ends and the coroutines, woken by the cancellation,
// get the error.
func TestTerminateWhileIdleStopped(t *testing.T) {
	s := dbgtest.New(t, `
import "dbg"

func main() {
	dbg.block()
	print("not printed")
}
`)
	e := s.Engine()

	engineExpectStarted(t, s)
	s.WaitBlocked(1)
	require.NoError(t, e.Pause())
	engineExpectStopped(t, s, debugger.StopPause, 1, true)

	require.NoError(t, e.Terminate())
	dbgtest.Expect[debugger.Continued](s)
	err := s.WaitExit()
	engineRequireTerminated(t, s, err)
	require.Empty(t, s.Output())
}

// Before the start gate is open, Terminate makes the program end without running
// any of its code: the gate opens and the error is delivered before the first
// instruction.
func TestTerminateBeforeStart(t *testing.T) {
	s := dbgtest.New(t, `
func main() {
	print("not printed")
}
`, dbgtest.WaitForStart())
	e := s.Engine()

	engineExpectStarted(t, s)
	require.Equal(t, debugger.StateWaiting, e.State())
	require.NoError(t, e.Terminate())

	err := s.WaitExit()
	engineRequireTerminated(t, s, err)
	require.Empty(t, s.Output())
	for _, ev := range s.Events() {
		_, stopped := ev.(debugger.Stopped)
		require.False(t, stopped, "events: %v", s.Events())
	}
}

// Terminate before the VM runs: the error is waiting for the program, which ends
// at its first instruction boundary when it is run, without running its code, and
// the start gate does not hold it.
func TestTerminateBeforeRun(t *testing.T) {
	for _, wait := range []bool{false, true} {
		name := "no gate"
		var opts []dbgtest.Option
		if wait {
			name = "gate"
			opts = append(opts, dbgtest.WaitForStart())
		}
		t.Run(name, func(t *testing.T) {
			s := dbgtest.New(t, `
func main() {
	print("not printed")
}
`, append(opts, dbgtest.NoRun())...)
			e := s.Engine()

			require.NoError(t, e.Terminate())
			require.Equal(t, debugger.StateCreated, e.State())
			s.Run()

			err := s.WaitExit()
			engineRequireTerminated(t, s, err)
			require.Empty(t, s.Output())
		})
	}
}

// Terminate can be called any number of times, from any goroutine: the program
// ends once, and Exited and Terminated are sent once.
func TestTerminateIsIdempotent(t *testing.T) {
	s := dbgtest.New(t, engineBusyProgram)
	e := s.Engine()

	engineExpectStarted(t, s)
	s.WaitTicks(10)

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 5 {
				err := e.Terminate()
				if err != nil {
					t.Errorf("Terminate: %v", err)
				}
			}
		})
	}
	wg.Wait()

	err := s.WaitExit()
	engineRequireTerminated(t, s, err)

	// After the end it is still fine.
	require.NoError(t, e.Terminate())
	require.NoError(t, e.Terminate())
}

// The termination cannot be caught by the program, whether it is blocked in a
// native function or running: the try/catch is not given the error, and the
// code after it does not run.
func TestTerminateCannotBeCaught(t *testing.T) {
	t.Run("blocked", func(t *testing.T) {
		s := dbgtest.New(t, `
import "dbg"

func main() {
	try {
		dbg.block()
	} catch e {
		print("caught")
	}
	print("after")
}
`)
		engineExpectStarted(t, s)
		s.WaitBlocked(1)
		require.NoError(t, s.Engine().Terminate())

		err := s.WaitExit()
		engineRequireTerminated(t, s, err)
		require.Empty(t, s.Output())
	})

	t.Run("running", func(t *testing.T) {
		s := dbgtest.New(t, `
import "dbg"

func main() {
	try {
		while true {
			dbg.tick()
		}
	} catch e {
		print("caught")
	}
	print("after")
}
`)
		engineExpectStarted(t, s)
		s.WaitTicks(10)
		require.NoError(t, s.Engine().Terminate())

		err := s.WaitExit()
		engineRequireTerminated(t, s, err)
		require.Empty(t, s.Output())
	})
}

// A Terminate that arrives while a pause is on its way drops the pause: the
// program ends, and a stop that is made anyway (the pause won the race) is
// resumed, not left for ever. Every interleaving ends.
func TestTerminateWhilePauseIsInFlight(t *testing.T) {
	programs := map[string]string{
		"running": engineBusyProgram,
		"blocked": `
import "dbg"

func main() {
	dbg.block()
}
`,
	}
	for name, src := range programs {
		t.Run(name, func(t *testing.T) {
			prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: src})
			for range 40 {
				s := dbgtest.NewProgram(t, prog)
				e := s.Engine()
				engineExpectStarted(t, s)
				if name == "blocked" {
					s.WaitBlocked(1)
				} else {
					s.WaitTicks(1)
				}

				require.NoError(t, e.Pause())
				require.NoError(t, e.Terminate())

				err := s.WaitExit()
				engineRequireTerminated(t, s, err)
				s.Close()
			}
		})
	}
}

// A Terminate that arrives while a safepoint is running its function lets the
// function finish, and the program ends.
func TestTerminateWhileASafepointRuns(t *testing.T) {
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

	<-inFn
	require.NoError(t, e.Terminate())
	close(release)
	wg.Wait()
	require.NoError(t, safepointErr)

	err := s.WaitExit()
	engineRequireTerminated(t, s, err)
}

// Terminate that races with the natural end of the program: either the program
// ends by itself, or it is terminated; both are fine, and neither hangs. The
// program ticks as it goes, and Terminate is called when it has ticked k times, for
// every k up to the last one, which is when it is about to end.
func TestTerminateRacesWithNaturalExit(t *testing.T) {
	const iterations = 60
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: `
import "dbg"

func main() {
	var i = 0
	while i < 60 {
		dbg.tick()
		i = i + 1
	}
}
`})
	var natural, terminated int
	for k := 1; k <= iterations; k++ {
		for range 3 {
			s := dbgtest.NewProgram(t, prog)
			e := s.Engine()

			s.WaitTicks(int64(k))
			require.NoError(t, e.Terminate())
			err := s.WaitExit()

			engineCheckEventOrder(t, s.Events())
			if err == nil {
				natural++
			} else {
				require.ErrorIs(t, err, debugger.ErrTerminated)
				terminated++
			}
			s.Close()
		}
	}
	t.Logf("%d runs ended by themselves, %d were terminated", natural, terminated)
}

// Every call of Terminate injects the error again. A coroutine that has taken the
// first one runs its defers as ordinary code, with no error pending, so a defer
// that never returns keeps the program alive: the second Terminate is what ends
// it. main ticks once, after its defer, so that the test knows the defer is
// registered before it terminates; spin ticks for ever, so that the test knows
// the program is in the defer.
func TestTerminateAgainEndsAProgramStuckInADefer(t *testing.T) {
	s := dbgtest.New(t, `
import "dbg"

func spin() {
	while true {
		dbg.tick()
	}
}

func main() {
	defer spin()
	dbg.tick()
	while true {
		dbg.nap()
	}
}
`, dbgtest.WithTimeout(10*time.Second))
	e := s.Engine()

	engineExpectStarted(t, s)
	s.WaitTicks(1)
	require.NoError(t, e.Terminate())
	s.WaitTicks(2)
	require.Equal(t, debugger.StateRunning, e.State(), "the program is in the defer, not over")
	require.ErrorIs(t, e.Pause(), debugger.ErrTerminating, "the program is still being terminated")

	require.NoError(t, e.Terminate())
	err := s.WaitExit()
	engineRequireTerminated(t, s, err)
}

// An error injected while a coroutine is stopped in a hook is delivered at the
// next instruction boundary, so the instruction the coroutine was stopped before
// still runs. If it is a native call that blocks, the call does not wait: VM.Block
// looks for an error that was injected and has not been taken yet, and cancels the
// call it is entered with, so Terminate ends a program that is stopped right
// before sleep(3600) without the hour passing. The stop is an instruction
// breakpoint on the OpCall of the sleep: the entry stop is at a statement start, a
// few instructions before the call, and the error would be delivered before the call
// is reached.
func TestTerminateWhileStoppedBeforeABlockingCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := dbgtest.New(t, `
func main() {
	sleep(3600)
	print("not printed")
}
`, dbgtest.WaitForStart())
		e := s.Engine()
		main := s.FnNamed("main")

		// The first call in main is sleep(3600).
		callIP := -1
		for ip, in := range main.Instrs() {
			if in.Op() == vm.OpCall {
				callIP = ip
				break
			}
		}
		require.GreaterOrEqual(t, callIP, 0, "main has a call")
		addr, err := e.Index().Addr(main, callIP)
		require.NoError(t, err)

		engineExpectStarted(t, s)
		bp, err := e.AddInstructionBreakpoint(addr)
		require.NoError(t, err)
		require.True(t, bp.Verified, bp.Message)
		require.NoError(t, e.Start(debugger.StartOptions{}))
		bpExpectStopped(t, s, debugger.StopInstructionBreakpoint, 1, bp.ID)

		where := engineStoppedAt(t, s)
		require.Equal(t, callIP, where.IP, "the program is stopped before the call")
		require.Empty(t, s.Output())

		start := time.Now()
		require.NoError(t, e.Terminate())
		err = s.WaitExit()
		engineRequireTerminated(t, s, err)
		require.Zero(t, time.Since(start), "the program waited for the sleep that it was stopped before")
		require.Empty(t, s.Output())
	})
}
