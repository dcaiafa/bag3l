package fiber

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// The tests of Hold, Release and RunExclusive that need a clock, or need to
// know that every goroutine has settled, are in hold_synctest_test.go. They
// need Go 1.25. What is here does not.

// eventLog records what the fibers did, in order. It is safe for concurrent
// use.
type eventLog struct {
	mu     sync.Mutex
	events []string
}

func (l *eventLog) Add(ev string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, ev)
}

func (l *eventLog) Events() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.events...)
}

// isClosed reports, without blocking, whether ch is closed.
func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// startRun runs s.Run(main) on a new goroutine. The returned channel is closed
// when Run returns.
func startRun(s *Scheduler, main *Fiber) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		s.Run(main)
		close(done)
	}()
	return done
}

// Release without a matching Hold panics, whether or not there ever was one.
func TestReleaseWithoutHoldPanics(t *testing.T) {
	s := NewScheduler()
	require.PanicsWithValue(t, "fiber: Release without Hold", s.Release)

	s.Hold()
	s.Hold()
	s.Release()
	s.Release()
	require.PanicsWithValue(t, "fiber: Release without Hold", s.Release)

	// The failed Release left the scheduler usable.
	s.Hold()
	s.Release()
}

// RunExclusive requires a hold, even when Run is not live.
func TestRunExclusiveWithoutHoldPanics(t *testing.T) {
	s := NewScheduler()
	f := s.NewFiber(func() { t.Error("f must not run") })
	require.PanicsWithValue(t, "fiber: RunExclusive requires a held scheduler",
		func() { s.RunExclusive(f) })

	// The same once a hold has come and gone.
	s.Hold()
	s.Release()
	require.PanicsWithValue(t, "fiber: RunExclusive requires a held scheduler",
		func() { s.RunExclusive(f) })
}

// RunExclusive returns false without running f when Run has not started, or
// has already returned because the program exited. An evaluation that races
// with the exit gets this answer.
func TestRunExclusiveReturnsFalseWhenRunIsNotLive(t *testing.T) {
	s := NewScheduler()

	s.Hold()
	f := s.NewFiber(func() { t.Error("f must not run before Run") })
	require.False(t, s.RunExclusive(f))
	s.Release()

	var ran bool
	s.Run(s.NewFiber(func() { ran = true }))
	require.True(t, ran)

	s.Hold()
	g := s.NewFiber(func() { t.Error("g must not run after Run") })
	require.False(t, s.RunExclusive(g))
	s.Release()
}

// Hold never waits, and when no fiber is active the channel it returns is
// already closed.
func TestHoldWithNoActiveFiberIsIdleAtOnce(t *testing.T) {
	s := NewScheduler()

	idle := s.Hold()
	require.True(t, isClosed(idle), "no fiber exists")
	nested := s.Hold()
	require.True(t, isClosed(nested))
	s.Release()
	s.Release()

	// Also once the program is over.
	s.Run(s.NewFiber(func() {}))
	idle = s.Hold()
	require.True(t, isClosed(idle), "Run has returned")
	s.Release()
}

// RunExclusive can be called again once it has returned: no state of the
// previous call is left behind.
func TestRunExclusiveRunsRepeatedly(t *testing.T) {
	s := NewScheduler()
	var log eventLog
	var ran []bool

	main := s.NewFiber(func() {
		s.Hold()
		for i := range 3 {
			ran = append(ran, s.RunExclusive(s.NewFiber(func() {
				log.Add(fmt.Sprintf("excl:%d", i))
				s.Block(context.Background(), func(context.Context) {})
				log.Add(fmt.Sprintf("excl:%d:end", i))
			})))
		}
		s.Release()
	})
	s.Run(main)

	require.Equal(t, []bool{true, true, true}, ran)
	require.Equal(t, []string{
		"excl:0", "excl:0:end",
		"excl:1", "excl:1:end",
		"excl:2", "excl:2:end",
	}, log.Events())
}

// Mutual exclusion under concurrent Hold, Release and RunExclusive. counter is
// deliberately unsynchronized: it may only be touched by the active fiber, by
// an exclusive fiber, or by the controller while the world is idle. The race
// detector fails the test if the scheduler lets two of them overlap, or lacks a
// happens-before edge between them.
//
// Six fibers loop, each hook-style (Hold, RunExclusive, Release) every few
// iterations, while a controller goroutine keeps stopping the idle world to
// run an exclusive fiber of its own. The controller also races the program's
// exit, which RunExclusive must survive.
func TestHoldStress(t *testing.T) {
	const (
		nFibers = 6
		nIter   = 400
		nCycles = 150
	)

	s := NewScheduler()

	var counter int
	var wantExclusive int

	yield := func(context.Context) { runtime.Gosched() }

	work := func(hookEvery int) {
		for i := range nIter {
			counter++
			if i%hookEvery == hookEvery-1 {
				// Like a debugger hook: stop the world, evaluate, continue.
				s.Hold()
				s.RunExclusive(s.NewFiber(func() {
					counter += 100
					s.Block(context.Background(), yield)
					counter += 100
				}))
				s.Release()
			}
			s.Block(context.Background(), yield)
		}
	}

	started := make(chan struct{})
	main := s.NewFiber(func() {
		close(started)
		for i := 1; i < nFibers; i++ {
			s.SwitchToNew(s.NewFiber(func() { work(7 + i) }))
		}
		work(7)
	})
	done := startRun(s, main)

	controllerDone := make(chan struct{})
	go func() {
		defer close(controllerDone)
		<-started // RunExclusive needs a live Run.
		for range nCycles {
			idle := s.Hold()
			<-idle

			// The world is idle, possibly because the last fiber just
			// terminated. Run may then be gone already, and RunExclusive says
			// so.
			before := counter
			ran := s.RunExclusive(s.NewFiber(func() {
				counter += 1000
				s.Block(context.Background(), yield)
				counter += 1000
			}))
			if !ran {
				s.Release()
				return
			}
			after := counter
			wantExclusive += 2000

			if after != before+2000 {
				t.Errorf("exclusive fiber saw interference: %v -> %v", before, after)
			}

			// While held and idle nothing else may run.
			runtime.Gosched()
			if counter != after {
				t.Errorf("a fiber ran while held: %v -> %v", after, counter)
			}
			s.Release()
			runtime.Gosched()
		}
	}()

	<-controllerDone
	<-done

	// Every hook-style evaluation adds 200.
	var hooks int
	for i := range nFibers {
		hooks += nIter / (7 + i)
	}
	require.Equal(t, nFibers*nIter+hooks*200+wantExclusive, counter)
}
