package debugger_test

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// The tests of this file are the stress tests of the engine's races: the requests
// that arrive while the program ends, while it is resumed, while it is starting.
// They run the same short programs many times, from several goroutines, with the
// moment of each request varied, and check what must hold whatever the order: no
// request hangs, a function runs once and only while the world is stopped (the
// race detector is the judge of that: the functions read the stopped program's
// frames, which the running program writes), and the events are in order.
//
// The pacing is by runtime.Gosched, not by time: no test here waits for time to
// pass.

// engineStressProgram runs for a while and ends: a loop of a few thousand instructions,
// which ticks, so that a test can see it run.
const engineStressProgram = `
import "dbg"

func main() {
	var i = 0
	while i < 300 {
		dbg.tick()
		i = i + 1
	}
}
`

// engineStressCounters collects what the goroutines of a stress test report, because
// they cannot fail the test themselves except with t.Errorf.
type engineStressCounters struct {
	t *testing.T

	// ran counts the functions that ran; returned the AtSafepoint calls that
	// returned nil. They must be equal: a function that ran and was not reported,
	// or reported and did not run, is a bug.
	ran      atomic.Int64
	returned atomic.Int64

	// overlapped is set when two functions were running at once, and moved when
	// the program made progress while a function ran.
	inFn       atomic.Int32
	overlapped atomic.Bool
	moved      atomic.Bool
}

// readTheWorld is the function of a safepoint in the stress tests: it reads
// everything the program writes while it runs, the frames and slots of every
// coroutine, so that the race detector reports it if the world is not stopped,
// and it checks that the program makes no progress while it runs.
func (c *engineStressCounters) readTheWorld(s *dbgtest.Session) func() {
	return func() {
		if c.inFn.Add(1) != 1 {
			c.overlapped.Store(true)
		}
		c.ran.Add(1)

		before := s.Ticks()
		for _, co := range s.VM().DebugCoroutines() {
			for _, fr := range co.Frames() {
				_, err := fr.Slots()
				if err != nil {
					c.t.Errorf("slots: %v", err)
				}
			}
		}
		runtime.Gosched()
		if s.Ticks() != before {
			c.moved.Store(true)
		}
		c.inFn.Add(-1)
	}
}

func (c *engineStressCounters) check(t *testing.T) {
	t.Helper()
	require.False(t, c.overlapped.Load(), "two functions ran at once")
	require.False(t, c.moved.Load(), "the program ran while a function did")
	require.Equal(t, c.ran.Load(), c.returned.Load(), "a function ran without being reported, or the reverse")
}

// engineContinueOnStop is the handler of a consumer that resumes every stop at once, as
// a client that presses continue. It tolerates the errors that a resume that loses
// a race with the end of the program has.
func engineContinueOnStop(t *testing.T, session **dbgtest.Session) func(debugger.Event) {
	return func(ev debugger.Event) {
		_, ok := ev.(debugger.Stopped)
		if !ok {
			return
		}
		err := (*session).Engine().Continue()
		if err != nil && !errors.Is(err, debugger.ErrNotStopped) && !errors.Is(err, debugger.ErrExited) {
			t.Errorf("Continue from the handler: %v", err)
		}
	}
}

// Pauses that race with the end of the program: each resolves to a stop that is
// resumed at once, or, if the program ended first, to nothing. No Stopped is sent
// after the last coroutine is gone, and nothing hangs.
func TestPauseRacesWithExit(t *testing.T) {
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: engineStressProgram})

	stops := 0
	for iter := range 120 {
		var s *dbgtest.Session
		s = dbgtest.NewProgram(t, prog, dbgtest.NoRun(),
			dbgtest.WithEventHandler(engineContinueOnStop(t, &s)))
		e := s.Engine()

		var wg sync.WaitGroup
		wg.Go(func() {
			for k := 0; ; k++ {
				err := e.Pause()
				switch {
				case err == nil, errors.Is(err, debugger.ErrNotStarted):
				case errors.Is(err, debugger.ErrExited):
					return
				default:
					t.Errorf("Pause: %v", err)
					return
				}
				// The pauses get sparser, from every instruction to every few
				// hundred, and the gaps differ from run to run, so that some land
				// as the program ends.
				runtime.Gosched()
				for range (k * (iter%7 + 1)) / 2 {
					runtime.Gosched()
				}
			}
		})
		s.Run()
		require.NoError(t, s.WaitExit())
		wg.Wait()

		events := s.Events()
		engineCheckEventOrder(t, events)
		for _, ev := range events {
			_, ok := ev.(debugger.Stopped)
			if ok {
				stops++
			}
		}
		s.Close()
	}
	t.Logf("%d stops in all", stops)
}

// Safepoints that race with the end of the program: each runs its function once,
// at a safepoint if the program is still running, and directly if it has ended,
// and none is lost or left waiting.
func TestSafepointRacesWithExit(t *testing.T) {
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: engineStressProgram})

	for iter := range 120 {
		s := dbgtest.NewProgram(t, prog, dbgtest.NoRun())
		e := s.Engine()
		counters := &engineStressCounters{t: t}

		var wg sync.WaitGroup
		for caller := range 3 {
			wg.Go(func() {
				// Each caller goes on after the program has exited, a few more times.
				after := 0
				for k := 0; after < 3; k++ {
					err := e.AtSafepoint(counters.readTheWorld(s))
					if err != nil {
						t.Errorf("AtSafepoint: %v", err)
						return
					}
					counters.returned.Add(1)
					if e.State() == debugger.StateExited {
						after++
					}
					runtime.Gosched()
					for range (k * (iter%5 + caller)) / 2 {
						runtime.Gosched()
					}
				}
			})
		}
		s.Run()
		require.NoError(t, s.WaitExit())
		wg.Wait()

		counters.check(t)
		engineCheckEventOrder(t, s.Events())
		s.Close()
	}
}

// Safepoints and pauses that race with Continue, from several goroutines, on a
// program that runs until it is told to stop: whatever the order, a safepoint
// function runs once, in a stop, and the engine ends in a state it can leave.
func TestSafepointsRaceWithPauseAndContinue(t *testing.T) {
	var s *dbgtest.Session
	s = dbgtest.New(t, engineBusyProgram, dbgtest.NoRun(), dbgtest.WithEventHandler(engineContinueOnStop(t, &s)))
	e := s.Engine()
	counters := &engineStressCounters{t: t}
	s.Run()
	engineExpectStarted(t, s)
	s.WaitTicks(10)

	var wg sync.WaitGroup
	wg.Go(func() {
		for range 150 {
			err := e.AtSafepoint(counters.readTheWorld(s))
			if err != nil {
				t.Errorf("AtSafepoint: %v", err)
				return
			}
			counters.returned.Add(1)
		}
	})
	wg.Go(func() {
		for range 150 {
			err := e.Pause()
			if err != nil {
				t.Errorf("Pause: %v", err)
				return
			}
			runtime.Gosched()
		}
	})
	wg.Go(func() {
		// A second consumer that continues, which races with the handler's: one of
		// them finds the program running already.
		for range 150 {
			err := e.Continue()
			if err != nil && !errors.Is(err, debugger.ErrNotStopped) {
				t.Errorf("Continue: %v", err)
				return
			}
			runtime.Gosched()
		}
	})
	wg.Go(func() {
		for range 150 {
			err := e.WhileStopped(func(debugger.StopInfo) {
				before := s.Ticks()
				runtime.Gosched()
				if s.Ticks() != before {
					counters.moved.Store(true)
				}
			})
			if err != nil && !errors.Is(err, debugger.ErrNotStopped) {
				t.Errorf("WhileStopped: %v", err)
				return
			}
			runtime.Gosched()
		}
	})
	wg.Wait()

	counters.check(t)
	require.NoError(t, e.Terminate())
	require.ErrorIs(t, s.WaitExit(), debugger.ErrTerminated)
	engineCheckEventOrder(t, s.Events())
}

// engineStartersProgram starts a coroutine many times, each of which ends at once. A
// coroutine that another one starts begins to run before its starter goes on (the
// scheduler hands over to it directly, and the hold does not stop that), so a stop
// that is on its way has to catch it at its first instruction.
const engineStartersProgram = `
import "co"
import "dbg"

func worker() {
	dbg.tick()
}

func main() {
	var i = 0
	while i < 100 {
		co.start(worker)
		i = i + 1
	}
}
`

// engineNappersProgram runs three coroutines that block for no time, over and over: at
// any moment each is running, blocked or ready, so the world goes idle at
// unpredictable moments, with coroutines that are blocked and with coroutines that
// are ready.
const engineNappersProgram = `
import "co"
import "dbg"

func worker() {
	var i = 0
	while i < 100 {
		dbg.nap()
		dbg.tick()
		i = i + 1
	}
}

func main() {
	co.start(worker)
	co.start(worker)
	worker()
}
`

// Every kind of request at once, at every moment of the program's life, from
// before it runs to after it ends: Start, with and without stop at entry, Pause,
// safepoints, and sometimes Terminate. What must hold is that nothing hangs, no
// function is lost or run in a running world, and the events are in order. The
// programs differ in what the world looks like when a request lands: a single
// coroutine, coroutines that are started all the time, coroutines that are blocked
// and ready by turns.
func TestRequestsRaceWithTheWholeLife(t *testing.T) {
	for _, tc := range []struct {
		name       string
		src        string
		iterations int
	}{
		{"one coroutine", engineStressProgram, 120},
		{"coroutines started", engineStartersProgram, 80},
		{"coroutines nap", engineNappersProgram, 60},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engineRunWholeLife(t, tc.src, tc.iterations)
		})
	}
}

func engineRunWholeLife(t *testing.T, src string, iterations int) {
	t.Helper()
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: src})

	tolerate := func(err error, allowed ...error) bool {
		if err == nil {
			return true
		}
		for _, a := range allowed {
			if errors.Is(err, a) {
				return true
			}
		}
		return false
	}

	terminated, ended, stops, idleStops := 0, 0, 0, 0
	for iter := range iterations {
		opts := []dbgtest.Option{dbgtest.NoRun()}
		if iter%2 == 0 {
			opts = append(opts, dbgtest.WaitForStart())
		}
		var s *dbgtest.Session
		opts = append(opts, dbgtest.WithEventHandler(engineContinueOnStop(t, &s)))
		s = dbgtest.NewProgram(t, prog, opts...)
		e := s.Engine()
		counters := &engineStressCounters{t: t}

		var wg sync.WaitGroup
		wg.Go(func() { // Pauses.
			for k := 0; ; k++ {
				err := e.Pause()
				if !tolerate(err, debugger.ErrNotStarted, debugger.ErrTerminating) {
					if errors.Is(err, debugger.ErrExited) {
						return
					}
					t.Errorf("Pause: %v", err)
					return
				}
				runtime.Gosched()
				for range (k + iter) % 11 {
					runtime.Gosched()
				}
			}
		})
		wg.Go(func() { // Safepoints, to the end and after it.
			after := 0
			for after < 2 {
				err := e.AtSafepoint(counters.readTheWorld(s))
				if err != nil {
					t.Errorf("AtSafepoint: %v", err)
					return
				}
				counters.returned.Add(1)
				if e.State() == debugger.StateExited {
					after++
				}
				runtime.Gosched()
				for range iter % 7 {
					runtime.Gosched()
				}
			}
		})
		wg.Go(func() { // Start, once, then again to see that it is an error.
			for range iter % 13 {
				runtime.Gosched()
			}
			err := e.Start(debugger.StartOptions{StopOnEntry: iter%3 == 0})
			if !tolerate(err, debugger.ErrAlreadyStarted, debugger.ErrExited) {
				t.Errorf("Start: %v", err)
			}
			err = e.Start(debugger.StartOptions{})
			if !tolerate(err, debugger.ErrAlreadyStarted, debugger.ErrExited) {
				t.Errorf("second Start: %v", err)
			}
		})
		if iter%4 == 0 {
			wg.Go(func() { // Terminate, at some point.
				for range (iter * 3) % 31 {
					runtime.Gosched()
				}
				err := e.Terminate()
				if err != nil {
					t.Errorf("Terminate: %v", err)
				}
			})
		}

		for range iter % 9 {
			runtime.Gosched()
		}
		s.Run()

		err := s.WaitExit()
		wg.Wait()
		counters.check(t)
		events := s.Events()
		engineCheckEventOrder(t, events)
		for _, ev := range events {
			stop, ok := ev.(debugger.Stopped)
			if ok {
				stops++
				if stop.Idle {
					idleStops++
				}
			}
		}
		require.Equal(t, debugger.StateExited, e.State())
		if errors.Is(err, debugger.ErrTerminated) {
			terminated++
		} else {
			require.NoError(t, err)
			ended++
		}
		s.Close()
	}
	t.Logf("%d runs ended by themselves, %d were terminated; %d stops, %d of them idle",
		ended, terminated, stops, idleStops)
}
