//go:build go1.25

package fiber

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These tests run inside a synctest bubble. That makes "nothing else ran" a
// checkable statement: synctest.Wait returns once every other goroutine is
// durably blocked, so a fiber that the scheduler wrongly dispatched would have
// run by then. It also fails a test that hangs or leaks a goroutine, instead of
// leaving it to time out, and it makes timers deterministic.

// sleepBlock returns a Block function that sleeps for d of (synthetic) time.
func sleepBlock(d time.Duration) func(ctx context.Context) {
	return func(ctx context.Context) {
		timer := time.NewTimer(d)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
		}
	}
}

// newNamedFiber creates a fiber whose Data is its name, for visitedFibers.
func newNamedFiber(s *Scheduler, name string, fn func()) *Fiber {
	f := s.NewFiber(fn)
	f.Data = name
	return f
}

// visitedFibers returns the Data of every fiber that s.ForEachFiber visits.
func visitedFibers(s *Scheduler) []string {
	var names []string
	s.ForEachFiber(func(f *Fiber) {
		names = append(names, fmt.Sprint(f.Data))
	})
	return names
}

// A fiber whose blocking operation finishes while the scheduler is held queues
// as ready but does not run until Release. Hold itself returns at once, and
// with every fiber blocked the channel it returns is already closed.
func TestHoldKeepsReadyFibersWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		g := newGate()
		var log eventLog

		main := s.NewFiber(func() {
			s.Block(context.Background(), g.blockFn)
			log.Add("main:resumed")
		})
		done := startRun(s, main)

		<-g.entered
		idle := s.Hold()
		require.True(t, isClosed(idle), "no fiber is active, so the world is idle")

		close(g.release)
		synctest.Wait()
		require.Empty(t, log.Events())

		s.Release()
		<-done
		require.Equal(t, []string{"main:resumed"}, log.Events())
	})
}

// The same with a real timer: a sleep that expires while the world is stopped
// does not resume its fiber. The wall clock moves on during a stop.
func TestHoldKeepsFiberWhoseTimerExpired(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		var log eventLog

		main := s.NewFiber(func() {
			s.Block(context.Background(), sleepBlock(time.Second))
			log.Add("main:woke")
		})
		done := startRun(s, main)

		synctest.Wait() // main is asleep.
		idle := s.Hold()
		require.True(t, isClosed(idle))

		time.Sleep(time.Hour)
		synctest.Wait()
		require.Empty(t, log.Events(), "the timer expired, but main is held")

		s.Release()
		<-done
		require.Equal(t, []string{"main:woke"}, log.Events())
	})
}

// Hold does not wait for the active fiber, and does not interrupt it. The
// channel it returns stays open while the fiber is active, and the fiber's
// Block closes it. Without that, a debugger that stops a fiber which is about
// to enter a blocking call would wait forever for a trap that can only fire
// after a dispatch the hold forbids.
func TestHoldWhileFiberIsActive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		g := newGate()
		var log eventLog

		started := make(chan struct{})
		proceed := make(chan struct{})

		main := s.NewFiber(func() {
			close(started)
			<-proceed // Still active: this is not a Block.
			log.Add("main:before-block")
			s.Block(context.Background(), g.blockFn)
			log.Add("main:after-block")
		})
		done := startRun(s, main)

		<-started
		idle := s.Hold()
		synctest.Wait()
		require.False(t, isClosed(idle), "main is active")

		close(proceed)
		<-idle
		require.Equal(t, []string{"main:before-block"}, log.Events())

		// The blocking operation finishes while held: main queues, held.
		close(g.release)
		synctest.Wait()
		require.Equal(t, []string{"main:before-block"}, log.Events())

		s.Release()
		<-done
		require.Equal(t, []string{"main:before-block", "main:after-block"}, log.Events())
	})
}

// The channel is also closed when the last active fiber terminates, rather than
// blocks.
func TestIdleClosesWhenActiveFiberTerminates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		var log eventLog

		started := make(chan struct{})
		proceed := make(chan struct{})

		main := s.NewFiber(func() {
			child := s.NewFiber(func() {
				close(started)
				<-proceed
			})
			s.SwitchToNew(child)
			log.Add("main:resumed")
		})
		done := startRun(s, main)

		<-started
		idle := s.Hold()
		require.False(t, isClosed(idle), "child is active")

		close(proceed)
		<-idle // child terminates, main waits in the ready queue, held.
		synctest.Wait()
		require.Empty(t, log.Events())

		s.Release()
		<-done
		require.Equal(t, []string{"main:resumed"}, log.Events())
	})
}

// SwitchToNew is a direct hand-off from the active fiber, not a dispatch, so a
// hold requested while the fiber runs does not stop the new fiber from starting
// at once. What it does hold is everything that would be dispatched afterwards,
// including the fiber that did the switch.
func TestHoldDoesNotStopSwitchToNew(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		g := newGate()
		var log eventLog

		started := make(chan struct{})
		proceed := make(chan struct{})

		main := s.NewFiber(func() {
			close(started)
			<-proceed
			child := s.NewFiber(func() {
				log.Add("child:1")
				s.Block(context.Background(), g.blockFn)
				log.Add("child:2")
			})
			s.SwitchToNew(child)
			log.Add("main:after-switch")
		})
		done := startRun(s, main)

		<-started
		idle := s.Hold()
		close(proceed)

		// child starts although the scheduler is held. When it blocks the world
		// is idle: main is queued, but held.
		<-idle
		require.Equal(t, []string{"child:1"}, log.Events())

		// child's blocking operation finishes, queued behind main.
		close(g.release)
		synctest.Wait()
		require.Equal(t, []string{"child:1"}, log.Events())

		s.Release()
		<-done
		require.Equal(t, []string{"child:1", "main:after-switch", "child:2"}, log.Events())
	})
}

// Holds nest: the scheduler dispatches again only after the last Release.
func TestHoldNests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		g := newGate()
		var log eventLog

		main := s.NewFiber(func() {
			s.Block(context.Background(), g.blockFn)
			log.Add("main:resumed")
		})
		done := startRun(s, main)

		<-g.entered
		idle1 := s.Hold()
		idle2 := s.Hold()
		require.True(t, isClosed(idle1))
		require.True(t, isClosed(idle2))

		close(g.release)
		synctest.Wait()

		s.Release()
		synctest.Wait()
		require.Empty(t, log.Events(), "still held by the first Hold")

		s.Release()
		<-done
		require.Equal(t, []string{"main:resumed"}, log.Events())
	})
}

// Nested holds share the channel of the outermost one, which is closed once, by
// the first moment the scheduler is idle. A hold that starts after the last
// Release has a new channel: it is not closed just because the previous one
// was.
func TestNestedHoldsShareIdleChannel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		g := newGate()

		started := make(chan struct{})
		proceed := make(chan struct{})
		resumed := make(chan struct{})
		finish := make(chan struct{})

		main := s.NewFiber(func() {
			close(started)
			<-proceed
			s.Block(context.Background(), g.blockFn)
			close(resumed)
			<-finish
		})
		done := startRun(s, main)

		<-started
		outer := s.Hold()
		inner := s.Hold()
		synctest.Wait()
		require.False(t, isClosed(outer), "main is active")
		require.False(t, isClosed(inner), "main is active")

		close(proceed)
		<-outer // main blocks.
		require.True(t, isClosed(inner))
		late := s.Hold()
		require.True(t, isClosed(late), "the scheduler has been idle since the outermost Hold")

		s.Release()
		s.Release()
		s.Release()
		close(g.release)
		<-resumed // main is active again.

		fresh := s.Hold()
		require.False(t, isClosed(fresh), "a new hold does not reuse the closed channel")

		close(finish)
		<-fresh // main terminates.
		<-done
		s.Release()
	})
}

// The channel of a hold that is released while a fiber is active is never
// closed afterwards: it does not claim an idleness that no hold guarantees.
func TestIdleOfReleasedHoldStaysOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()

		started := make(chan struct{})
		proceed := make(chan struct{})
		main := s.NewFiber(func() {
			close(started)
			<-proceed
		})
		done := startRun(s, main)

		<-started
		idle := s.Hold()
		s.Release()

		close(proceed)
		<-done
		require.False(t, isClosed(idle))
	})
}

// Fibers whose blocking operations finish while held resume after Release in
// the order they finished, not the order they blocked.
func TestReleaseResumesFibersInCompletionOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		var log eventLog
		var gates [3]gate
		for i := range gates {
			gates[i] = newGate()
		}

		main := s.NewFiber(func() {
			for i := range gates {
				s.SwitchToNew(s.NewFiber(func() {
					s.Block(context.Background(), gates[i].blockFn)
					log.Add(fmt.Sprintf("w%d", i))
				}))
			}
		})
		done := startRun(s, main)

		for i := range gates {
			<-gates[i].entered
		}
		idle := s.Hold()
		<-idle

		for _, i := range []int{2, 0, 1} {
			close(gates[i].release)
			synctest.Wait()
		}
		require.Empty(t, log.Events())

		s.Release()
		<-done
		require.Equal(t, []string{"w2", "w0", "w1"}, log.Events())
	})
}

// A hold taken before Run starts does not delay Run's first fiber. It applies
// to everything after it.
func TestHoldBeforeRunDoesNotDelayFirstFiber(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		g := newGate()
		var log eventLog

		idle := s.Hold()
		require.True(t, isClosed(idle), "no fiber exists yet")

		main := s.NewFiber(func() {
			log.Add("main:1")
			s.Block(context.Background(), g.blockFn)
			log.Add("main:2")
		})
		done := startRun(s, main)

		<-g.entered
		require.Equal(t, []string{"main:1"}, log.Events())

		close(g.release)
		synctest.Wait()
		require.Equal(t, []string{"main:1"}, log.Events(), "main is held again")

		s.Release()
		<-done
		require.Equal(t, []string{"main:1", "main:2"}, log.Events())
	})
}

// A hold that is never released does not keep Run from returning once every
// fiber has terminated.
func TestHoldDoesNotKeepRunAlive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		s.Run(s.NewFiber(func() { s.Hold() }))
		s.Release()
	})
}

// RunExclusive with every fiber blocked, called from an unrelated goroutine.
// The exclusive fiber runs although the scheduler is held, may block, and
// nothing else is dispatched meanwhile. When its own blocking operation
// finishes it is dispatched ahead of the fiber that was queued earlier.
func TestRunExclusiveWhileIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		mainGate := newGate()
		exclGate := newGate()
		var log eventLog
		var visited []string

		main := newNamedFiber(s, "main", func() {
			s.Block(context.Background(), mainGate.blockFn)
			log.Add("main:resumed")
		})
		done := startRun(s, main)

		<-mainGate.entered
		idle := s.Hold()
		require.True(t, isClosed(idle))

		excl := newNamedFiber(s, "excl", func() {
			visited = visitedFibers(s)
			log.Add("excl:1")
			s.Block(context.Background(), exclGate.blockFn)
			log.Add("excl:2")
		})
		ran := make(chan bool, 1)
		go func() { ran <- s.RunExclusive(excl) }()

		// main's blocking operation finishes while excl is blocked: main queues
		// as ready, but nothing is dispatched.
		<-exclGate.entered
		close(mainGate.release)
		synctest.Wait()
		require.Equal(t, []string{"excl:1"}, log.Events())

		// excl's blocking operation finishes too, behind main in the ready
		// queue, yet excl is the one dispatched.
		close(exclGate.release)
		require.True(t, <-ran)
		log.Add("after-exclusive")
		synctest.Wait()
		require.Equal(t, []string{"excl:1", "excl:2", "after-exclusive"}, log.Events())
		require.True(t, isClosed(idle), "the world is idle again")
		require.ElementsMatch(t, []string{"main", "excl"}, visited)
		require.ElementsMatch(t, []string{"main"}, visitedFibers(s), "excl is gone")

		// A hold that overlaps is still told the world is idle.
		nested := s.Hold()
		require.True(t, isClosed(nested))
		s.Release() // The nested hold.

		s.Release() // The first.
		<-done
		require.Equal(t,
			[]string{"excl:1", "excl:2", "after-exclusive", "main:resumed"},
			log.Events())
	})
}

// RunExclusive called by the fiber that is parked, as a debugger hook does. The
// parked fiber stays visible to ForEachFiber, the channel returned by Hold
// stays open, and the parked fiber continues first after Release.
func TestRunExclusiveFromParkedFiber(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		childGate := newGate()
		var log eventLog
		var visited []string

		main := newNamedFiber(s, "main", func() {
			child := newNamedFiber(s, "child", func() {
				s.Block(context.Background(), childGate.blockFn)
				log.Add("child:resumed")
			})
			s.SwitchToNew(child) // child blocks, so main is dispatched again.

			// What a hook does: hold, stay parked (main remains the active
			// fiber), evaluate, continue.
			idle := s.Hold()
			excl := newNamedFiber(s, "excl", func() {
				visited = visitedFibers(s)
				log.Add("excl:1")
				s.Block(context.Background(), func(context.Context) {
					// child's blocking operation finishes: it queues, held.
					close(childGate.release)
					synctest.Wait()
				})
				log.Add("excl:2")
			})
			assert.True(t, s.RunExclusive(excl))
			log.Add("main:after-exclusive")
			assert.False(t, isClosed(idle), "main is still active, parked")
			assert.ElementsMatch(t, []string{"main", "child"}, visitedFibers(s),
				"excl is gone, and main is visited once")

			// A hold that overlaps is told that main is active.
			nested := s.Hold()
			assert.False(t, isClosed(nested))
			s.Release() // The nested hold.

			s.Release() // The hook's.
			log.Add("main:released")
		})

		s.Run(main)

		require.ElementsMatch(t, []string{"main", "child", "excl"}, visited)
		require.Equal(t, []string{
			"excl:1",
			"excl:2",
			"main:after-exclusive",
			"main:released",
			"child:resumed",
		}, log.Events())
	})
}

// RunExclusive called by an unrelated goroutine while a fiber is parked: the
// request handler of a debugger, say.
func TestRunExclusiveFromOtherGoroutine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		var log eventLog
		var visited []string
		var idle <-chan struct{}

		parked := make(chan struct{})
		resume := make(chan struct{})

		main := newNamedFiber(s, "main", func() {
			idle = s.Hold()
			close(parked)
			<-resume // Parked: still the active fiber, not a Block.
			s.Release()
			log.Add("main:resumed")
		})
		done := startRun(s, main)
		<-parked

		excl := newNamedFiber(s, "excl", func() {
			visited = visitedFibers(s)
			log.Add("excl:1")
			s.Block(context.Background(), sleepBlock(time.Second))
			log.Add("excl:2")
		})
		require.True(t, s.RunExclusive(excl))
		require.ElementsMatch(t, []string{"main", "excl"}, visited)
		require.False(t, isClosed(idle), "main is still active, parked")
		require.Equal(t, []string{"excl:1", "excl:2"}, log.Events())

		close(resume)
		<-done
		require.Equal(t, []string{"excl:1", "excl:2", "main:resumed"}, log.Events())
	})
}

// A fiber started by the exclusive fiber runs until it first blocks, or
// terminates, and then is held like any other fiber.
func TestRunExclusiveStartsFibers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		mainGate := newGate()
		blockerGate := newGate()
		var log eventLog

		main := s.NewFiber(func() {
			s.Block(context.Background(), mainGate.blockFn)
			log.Add("main:resumed")
		})
		done := startRun(s, main)

		<-mainGate.entered
		<-s.Hold()

		excl := s.NewFiber(func() {
			log.Add("excl:1")

			// A fiber that blocks: control returns to excl.
			blocker := s.NewFiber(func() {
				log.Add("blocker:1")
				s.Block(context.Background(), blockerGate.blockFn)
				log.Add("blocker:2")
			})
			s.SwitchToNew(blocker)
			log.Add("excl:2")

			// A fiber that terminates without blocking: control returns too.
			quick := s.NewFiber(func() {
				log.Add("quick")
			})
			s.SwitchToNew(quick)
			log.Add("excl:3")
		})
		require.True(t, s.RunExclusive(excl))
		require.Equal(t,
			[]string{"excl:1", "blocker:1", "excl:2", "quick", "excl:3"},
			log.Events())

		// Both blocking operations finish while held: blocker's first.
		close(blockerGate.release)
		synctest.Wait()
		close(mainGate.release)
		synctest.Wait()
		require.Len(t, log.Events(), 5)

		s.Release()
		<-done
		require.Equal(t,
			[]string{
				"excl:1", "blocker:1", "excl:2", "quick", "excl:3",
				"blocker:2", "main:resumed",
			},
			log.Events())
	})
}

// RunExclusive must not let Run conclude that every fiber has terminated while
// the only fiber is parked underneath the exclusive one: the active slot goes
// back to it in the same critical section as the exclusive fiber's termination.
//
// The window is small, so it is tried many times. The check is made on the test
// goroutine, not in main: main outlives the test if Run returns early.
func TestRunExclusiveKeepsRunAlive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const rounds = 20
		s := NewScheduler()

		afterExcl := make(chan struct{})
		proceed := make(chan struct{})

		main := s.NewFiber(func() {
			s.Hold()
			for range rounds {
				s.RunExclusive(s.NewFiber(func() {}))
				afterExcl <- struct{}{}
				<-proceed
			}
			s.Release()
		})
		done := startRun(s, main)

		var reported bool
		for round := range rounds {
			<-afterExcl
			// Let the Run loop observe the exclusive fiber's termination.
			synctest.Wait()
			if isClosed(done) && !reported {
				reported = true
				t.Errorf("Run returned while main was still alive (round %d)", round)
			}
			proceed <- struct{}{}
		}
		<-done
	})
}

// blockedExclusive is a scheduler in the middle of a RunExclusive, for the tests
// that misuse the API at that point. The scheduler is held (as many times as
// asked), main is blocked in MainGate, and an exclusive fiber is blocked in
// ExclGate, called from its own goroutine.
type blockedExclusive struct {
	Log      eventLog // "main:resumed" if main ever runs again.
	MainGate gate
	ExclGate gate
	Done     <-chan struct{} // Closed when Run returns.

	ran chan bool // Receives what RunExclusive returned.
}

func newBlockedExclusive(s *Scheduler, holds int) *blockedExclusive {
	b := &blockedExclusive{
		MainGate: newGate(),
		ExclGate: newGate(),
		ran:      make(chan bool, 1),
	}

	main := s.NewFiber(func() {
		s.Block(context.Background(), b.MainGate.blockFn)
		b.Log.Add("main:resumed")
	})
	b.Done = startRun(s, main)

	<-b.MainGate.entered
	for range holds {
		<-s.Hold()
	}

	excl := s.NewFiber(func() {
		s.Block(context.Background(), b.ExclGate.blockFn)
	})
	go func() { b.ran <- s.RunExclusive(excl) }()
	<-b.ExclGate.entered
	return b
}

// Finish lets the exclusive fiber end, and returns what RunExclusive returned.
func (b *blockedExclusive) Finish() bool {
	close(b.ExclGate.release)
	return <-b.ran
}

// A second RunExclusive while one is in progress panics, and leaves the first
// untouched.
func TestRunExclusiveIsNotConcurrent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		b := newBlockedExclusive(s, 1)

		second := s.NewFiber(func() { t.Error("the second fiber must not run") })
		require.PanicsWithValue(t, "fiber: RunExclusive is not reentrant",
			func() { s.RunExclusive(second) })

		require.True(t, b.Finish())

		// The scheduler is intact: another exclusive fiber runs.
		var ran bool
		require.True(t, s.RunExclusive(s.NewFiber(func() { ran = true })))
		require.True(t, ran)

		close(b.MainGate.release)
		s.Release()
		<-b.Done
		require.Equal(t, []string{"main:resumed"}, b.Log.Events())
	})
}

// Release panics if it would drop the last hold while RunExclusive is running,
// and leaves the scheduler as it was: still held, dispatching nothing.
func TestReleaseDuringRunExclusivePanics(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		b := newBlockedExclusive(s, 2)

		// main's blocking operation finishes: it queues, held.
		close(b.MainGate.release)
		synctest.Wait()

		s.Release() // Not the last hold.
		require.PanicsWithValue(t, "fiber: Release during RunExclusive", s.Release)
		synctest.Wait()
		require.Empty(t, b.Log.Events(), "the failed Release did not resume the world")

		require.True(t, b.Finish())
		synctest.Wait()
		require.Empty(t, b.Log.Events(), "the last hold is still there")

		s.Release()
		<-b.Done
		require.Equal(t, []string{"main:resumed"}, b.Log.Events())
	})
}

// CancelBlocked reaches the exclusive fiber like any blocked fiber. That is how
// an error injected into the whole program also aborts an evaluation that is
// blocked.
func TestCancelBlockedReachesExclusiveFiber(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()
		mainGate := newGate()
		main := s.NewFiber(func() {
			s.Block(context.Background(), mainGate.blockFn)
		})
		done := startRun(s, main)

		<-mainGate.entered
		<-s.Hold()

		entered := make(chan struct{})
		var cancelled atomic.Bool
		excl := s.NewFiber(func() {
			s.Block(context.Background(), func(ctx context.Context) {
				close(entered)
				<-ctx.Done()
				cancelled.Store(true)
			})
		})
		ran := make(chan bool, 1)
		go func() { ran <- s.RunExclusive(excl) }()

		<-entered
		s.CancelBlocked()
		require.True(t, <-ran)
		require.True(t, cancelled.Load())

		s.Release()
		<-done
	})
}
