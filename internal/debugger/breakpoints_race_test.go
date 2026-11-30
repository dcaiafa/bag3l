package debugger_test

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// The stress tests of the breakpoints. Several goroutines hit them, pause the
// program, run safepoints, and change the breakpoints, at the same time, and what
// must hold whatever the order is checked: no request hangs, one hold is one stop
// and one Stopped event, no hit is lost, and the program is left as it was compiled.
// The race detector judges the memory: the table is read by the VM's goroutine and
// changed in safepoints, and the safepoint functions read the stopped program. The
// pacing is by runtime.Gosched, and the deadlines are safety nets.

// bpStressProgram has two coroutines that loop through work, where the breakpoint is,
// and block for no time between the passes, so that the world is idle at unpredictable
// moments, with coroutines blocked and ready. dbg.tick is what the breakpoint is
// before.
const bpStressProgram = `
import "co"
import "dbg"

func work() {
	dbg.tick()
}

func loop() {
	while true {
		work()
		dbg.nap()
	}
}

func main() {
	co.start(loop)
	loop()
}
`

// bpStressHandler is the consumer of a stress test: it resumes every stop, as a client
// that presses continue, and checks what every stop must be. It reports with t.Errorf,
// never with a call that ends the goroutine: it runs on the engine's event goroutine.
//
// The invariant that catches a lost hit: the breakpoint A is before dbg.tick in work,
// which every pass of every coroutine goes through exactly once, and A is never deleted
// or disabled. A coroutine runs from the site to the tick without a chance for another to
// run, so when the program stops at A the number of ticks is the number of passes that
// have completed. That is the number of hits so far, less this one, plus the passes
// that went through without a hit. The only passes that do are the ones after a pause
// that landed on the site: the user was told about the stop there, and the hit is
// skipped. So ticks == hits - 1 + pauses at the site, at every stop at A. A hit that is
// swallowed (by a safepoint that landed on the site, say) breaks it.
type bpStressHandler struct {
	t       *testing.T
	session **dbgtest.Session
	a       atomic.Int64 // The id of A, once it is set.

	// ending is set by the test before it terminates the program. Terminate resumes the
	// stop that the handler may be looking at, so from then on the handler's view of the
	// world can be cut short, and it must not be taken for a fault of the engine.
	ending atomic.Bool

	aStops    atomic.Int64
	allStops  atomic.Int64
	idleStops atomic.Int64
	pausesAtA atomic.Int64
	violation atomic.Int64
}

func (h *bpStressHandler) fail(format string, args ...any) {
	h.violation.Add(1)
	h.t.Errorf(format, args...)
}

func (h *bpStressHandler) handle(ev debugger.Event) {
	stop, ok := ev.(debugger.Stopped)
	if !ok {
		return
	}
	s := *h.session
	e := s.Engine()
	h.allStops.Add(1)

	switch stop.Reason {
	case debugger.StopPause:
		if len(stop.HitBreakpointIDs) != 0 {
			h.fail("a pause with breakpoints: %v", stop)
		}
		if stop.Idle {
			h.idleStops.Add(1)
			break
		}
		// A pause that lands on A's site is the one that makes its hit skipped.
		bp, found := e.Breakpoint(debugger.BreakpointID(h.a.Load()))
		if !found || len(bp.Sites) == 0 {
			h.fail("A is gone: %v", bp)
			break
		}
		err := e.WhileStopped(func(debugger.StopInfo) {
			fn, ip := s.VM().DebugCurrent()
			if fn == bp.Sites[0].Fn && ip == bp.Sites[0].IP {
				h.pausesAtA.Add(1)
			}
		})
		if err != nil && !h.ending.Load() {
			h.fail("WhileStopped on %v: %v (the engine is %v)", stop, err, e.State())
		}

	case debugger.StopBreakpoint, debugger.StopFunctionBreakpoint:
		if len(stop.HitBreakpointIDs) == 0 || !slices.IsSorted(stop.HitBreakpointIDs) {
			h.fail("a breakpoint stop with ids %v", stop.HitBreakpointIDs)
			break
		}
		a := debugger.BreakpointID(h.a.Load())
		if !slices.Contains(stop.HitBreakpointIDs, a) {
			break // A stop at another breakpoint.
		}
		h.aStops.Add(1)
		bp, found := e.Breakpoint(a)
		if !found {
			h.fail("A was deleted")
			break
		}
		want := int64(bp.HitCount) - 1 + h.pausesAtA.Load()
		got := s.Ticks()
		if got != want && !h.ending.Load() {
			h.fail("stop at A with %d ticks, want %d (hits %d, pauses at A %d)",
				got, want, bp.HitCount, h.pausesAtA.Load())
		}

	default:
		h.fail("unexpected stop %v", stop)
	}

	err := e.Continue()
	if err != nil && !errors.Is(err, debugger.ErrNotStopped) && !errors.Is(err, debugger.ErrExited) {
		h.fail("Continue from the handler: %v", err)
	}
}

// Breakpoint hits race with pauses and with safepoints, and with other breakpoints
// that are set, replaced, disabled and deleted all the time, in a program with two
// coroutines that block and become ready. Every hit is reported once, no stop is
// doubled, nothing hangs, and the events are in order.
func TestBreakpointHitsRaceWithPausesSafepointsAndChanges(t *testing.T) {
	var s *dbgtest.Session
	h := &bpStressHandler{t: t, session: &s}
	s = dbgtest.New(t, bpStressProgram, dbgtest.NoRun(), dbgtest.WithEventHandler(h.handle))
	e := s.Engine()
	counters := &engineStressCounters{t: t}

	lineTick := engineLineOf(t, bpStressProgram, "dbg.tick()")
	lineWork := engineLineOf(t, bpStressProgram, "work()\n\t\tdbg.nap()")
	a, err := e.AddSourceBreakpoint(dbgtest.MainFile, lineTick, 0)
	require.NoError(t, err)
	require.True(t, a.Verified, a.Message)
	h.a.Store(int64(a.ID))

	s.Run()
	engineExpectStarted(t, s)

	stop := make(chan struct{})
	var wg sync.WaitGroup
	loop := func(f func(k int)) {
		wg.Go(func() {
			for k := 0; ; k++ {
				select {
				case <-stop:
					return
				default:
				}
				f(k)
				runtime.Gosched()
			}
		})
	}

	loop(func(int) { // Pauses.
		err := e.Pause()
		if err != nil && !errors.Is(err, debugger.ErrTerminating) {
			t.Errorf("Pause: %v", err)
		}
	})
	loop(func(int) { // Safepoints that read the world.
		err := e.AtSafepoint(counters.readTheWorld(s))
		if err != nil {
			t.Errorf("AtSafepoint: %v", err)
			return
		}
		counters.returned.Add(1)
	})
	loop(func(k int) {
		// Source breakpoints of the file are replaced: A's line is in every list, so A
		// is kept, with its id and its hit count, and a breakpoint on the call in the
		// loop comes and goes.
		reqs := []debugger.SourceBreakpointRequest{{Line: lineTick}}
		if k%3 != 2 {
			reqs = append(reqs, debugger.SourceBreakpointRequest{Line: lineWork})
		}
		got, err := e.SetSourceBreakpoints(dbgtest.MainFile, reqs)
		if err != nil {
			t.Errorf("SetSourceBreakpoints: %v", err)
			return
		}
		if got[0].ID != a.ID {
			t.Errorf("A's id changed from %d to %d", a.ID, got[0].ID)
		}
	})
	loop(func(k int) { // A function breakpoint at the same site as A, there and not.
		var names []string
		if k%2 == 0 {
			names = []string{"work"}
		}
		_, err := e.SetFunctionBreakpoints(names)
		if err != nil {
			t.Errorf("SetFunctionBreakpoints: %v", err)
		}
	})
	loop(func(k int) { // The function breakpoints, disabled and enabled.
		all := e.Breakpoints()
		for _, bp := range all {
			if bp.Kind == debugger.BreakpointFunction {
				err := e.SetBreakpointEnabled(bp.ID, k%2 == 0)
				if err != nil && !errors.Is(err, debugger.ErrNoSuchBreakpoint) {
					t.Errorf("SetBreakpointEnabled: %v", err)
				}
			}
		}
	})
	loop(func(int) { // Readers of the table.
		all := e.Breakpoints()
		if !slices.IsSortedFunc(all, func(x, y debugger.Breakpoint) int { return int(x.ID) - int(y.ID) }) {
			t.Errorf("Breakpoints is not sorted: %v", bpIDs(all))
		}
		for _, bp := range all {
			again, ok := e.Breakpoint(bp.ID)
			if ok && again.HitCount < bp.HitCount {
				t.Errorf("the hit count of %d went back from %d to %d", bp.ID, bp.HitCount, again.HitCount)
			}
		}
	})

	// Run until A has been hit many times, with all of it going on.
	deadline := time.Now().Add(60 * time.Second)
	for h.aStops.Load() < 400 && h.violation.Load() == 0 && !t.Failed() {
		if time.Now().After(deadline) {
			t.Errorf("A was hit only %d times, and %d stops in all", h.aStops.Load(), h.allStops.Load())
			break
		}
		runtime.Gosched()
	}
	close(stop)
	wg.Wait()

	h.ending.Store(true)
	require.NoError(t, e.Terminate())
	err = s.WaitExit()
	engineRequireTerminated(t, s, err)

	require.Zero(t, h.violation.Load())
	counters.check(t)
	engineCheckEventOrder(t, s.Events())
	require.Equal(t, 0, e.PatchedSitesForTest(), "everything was put back when the program ended")
	t.Logf("%d stops, %d of them at A, %d idle, %d pauses on A's site",
		h.allStops.Load(), h.aStops.Load(), h.idleStops.Load(), h.pausesAtA.Load())
}

// Operations on the breakpoints race with the whole life of the program, from before it
// runs to after it has exited: set, replaced and cleared while it starts, stops, ends and
// is terminated. Nothing hangs, the functions that were waiting when the program ended
// run, the events are in order, and the program is left as it was compiled however it
// ended: the engine puts the instructions back when the program exits, and does not
// patch after it.
func TestBreakpointOperationsRaceWithTheWholeLife(t *testing.T) {
	src := `
import "dbg"

func work(i) {
	dbg.tick()
	return i + 1
}

func main() {
	var i = 0
	while i < 200 {
		i = work(i)
	}
}
`
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: src})
	snap := bpSnapshot(prog)
	lineTick := engineLineOf(t, src, "dbg.tick()")
	lineRet := engineLineOf(t, src, "return i + 1")
	lineCall := engineLineOf(t, src, "i = work(i)")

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

	var ended, terminated, stops, lateOps int
	for iter := range 80 {
		var s *dbgtest.Session
		opts := []dbgtest.Option{dbgtest.NoRun(), dbgtest.WithEventHandler(engineContinueOnStop(t, &s))}
		if iter%2 == 0 {
			opts = append(opts, dbgtest.WaitForStart())
		}
		s = dbgtest.NewProgram(t, prog, opts...)
		e := s.Engine()

		var wg sync.WaitGroup
		wg.Go(func() { // Breakpoints, to the end and after it.
			after := 0
			for k := 0; after < 3; k++ {
				var err error
				switch k % 5 {
				case 0:
					_, err = e.SetSourceBreakpoints(dbgtest.MainFile, []debugger.SourceBreakpointRequest{
						{Line: lineTick}, {Line: lineRet},
					})
				case 1:
					_, err = e.SetFunctionBreakpoints([]string{"work"})
				case 2:
					_, err = e.AddSourceBreakpoint(dbgtest.MainFile, lineCall, 0)
				case 3:
					err = e.ClearBreakpoints()
				default:
					for _, bp := range e.Breakpoints() {
						err = e.SetBreakpointEnabled(bp.ID, k%2 == 0)
						if errors.Is(err, debugger.ErrNoSuchBreakpoint) {
							err = nil
						}
					}
				}
				if err != nil {
					t.Errorf("breakpoint operation %d: %v", k%5, err)
					return
				}
				if e.State() == debugger.StateExited {
					after++
				}
				runtime.Gosched()
				for range (k + iter) % 7 {
					runtime.Gosched()
				}
			}
		})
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
		wg.Go(func() { // Start, once.
			for range iter % 13 {
				runtime.Gosched()
			}
			err := e.Start(debugger.StartOptions{StopOnEntry: iter%3 == 0})
			if !tolerate(err, debugger.ErrAlreadyStarted, debugger.ErrExited) {
				t.Errorf("Start: %v", err)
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

		events := s.Events()
		engineCheckEventOrder(t, events)
		stops += engineCountStops(events)
		if errors.Is(err, debugger.ErrTerminated) {
			terminated++
		} else {
			require.NoError(t, err)
			ended++
		}
		require.Equal(t, debugger.StateExited, e.State())
		bpRequireUntouched(t, snap)
		require.Zero(t, e.PatchedSitesForTest(), "iteration %d", iter)

		// After the end the table still works, and nothing is patched.
		bp, err := e.AddSourceBreakpoint(dbgtest.MainFile, lineTick, 0)
		require.NoError(t, err)
		require.True(t, bp.Verified)
		lateOps++
		bpRequireUntouched(t, snap)
		require.NoError(t, e.ClearBreakpoints())
		s.Close()
	}
	t.Logf("%d runs ended by themselves, %d were terminated; %d stops; %d operations after the end",
		ended, terminated, stops, lateOps)
}

// Terminate races with the hits of a breakpoint: a hit is counted and reported, or it is
// neither. The hit count at the end is the number of Stopped events that name the
// breakpoint, whenever Terminate comes. (Terminate that came between OnBreak looking at
// the flag and taking the lock found the hit counted and its stop silently made
// invisible, which is what this caught: it happens in about one run in a thousand.)
// The program has two coroutines that hit the breakpoint over and over, and the handler
// resumes every stop. The moment of the Terminate is moved by what the program has done
// (the number of passes it has made before it comes, and a few yields), and not by
// yields alone: with one CPU a yield gives it to a coroutine that runs for a time slice.
// The runs are in subtests of two hundred, so that the sessions of a batch, which the
// test's cleanup functions keep alive, are freed when the batch ends. The race needs two
// CPUs: with one the test is a short check that the counts and the reports agree.
func TestTerminateRacingWithHitsCountsOnlyWhatItReports(t *testing.T) {
	batches, perBatch := 8, 200
	if runtime.GOMAXPROCS(0) < 2 {
		batches, perBatch = 1, 60
	}
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: bpStressProgram})
	lineTick := engineLineOf(t, bpStressProgram, "dbg.tick()")

	var hits atomic.Int64
	for batch := range batches {
		t.Run(fmt.Sprintf("batch %d", batch), func(t *testing.T) {
			for k := range perBatch {
				iter := batch*perBatch + k

				var s *dbgtest.Session
				var reported, id atomic.Int64
				handler := func(ev debugger.Event) {
					stop, ok := ev.(debugger.Stopped)
					if !ok {
						return
					}
					if slices.Contains(stop.HitBreakpointIDs, debugger.BreakpointID(id.Load())) {
						reported.Add(1)
					}
					err := s.Engine().Continue()
					if err != nil && !errors.Is(err, debugger.ErrNotStopped) && !errors.Is(err, debugger.ErrExited) {
						t.Errorf("Continue from the handler: %v", err)
					}
				}
				s = dbgtest.NewProgram(t, prog, dbgtest.NoRun(), dbgtest.WithEventHandler(handler))
				e := s.Engine()
				bp, err := e.AddSourceBreakpoint(dbgtest.MainFile, lineTick, 0)
				require.NoError(t, err)
				id.Store(int64(bp.ID))

				s.Run()
				s.WaitTicks(int64(1 + iter%40))
				for range iter % 9 {
					runtime.Gosched()
				}
				require.NoError(t, e.Terminate())
				require.ErrorIs(t, s.WaitExit(), debugger.ErrTerminated)

				// Every Stopped event has been delivered by now: Terminated is the last
				// event, and WaitExit waits for the engine to have delivered it.
				got := bpMustGet(t, e, bp.ID).HitCount
				hits.Add(int64(got))
				if int64(got) != reported.Load() {
					t.Errorf("run %d: the hit count is %d and %d stops were reported", iter, got, reported.Load())
				}
				s.Close()
			}
		})
	}
	t.Logf("%d hits in %d runs", hits.Load(), batches*perBatch)
}
