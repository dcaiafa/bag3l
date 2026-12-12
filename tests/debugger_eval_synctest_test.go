package tests

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// These tests of DebugEval run in a synctest bubble, because an evaluation or a
// coroutine has to sleep for them: sleep(3600) costs nothing, synctest.Wait says
// when every coroutine is blocked, and the time that an evaluation takes is exact.
// They use the rig of debugger_eval_test.go.

// forEachEvalModeInBubble is forEachEvalMode with each subtest in a bubble.
func forEachEvalModeInBubble(t *testing.T, test func(t *testing.T, mode evalMode)) {
	t.Helper()
	forEachEvalMode(t, func(t *testing.T, mode evalMode) {
		synctest.Test(t, func(t *testing.T) { test(t, mode) })
	})
}

// The second scenario: the expression sleeps. The debugger waits exactly as
// long as it sleeps, and no program coroutine is scheduled meanwhile: the sleep of
// one that expires during the evaluation is over, but its result is held, and the
// coroutine goes on only after the stop. Where it goes on depends on the stop: a
// coroutine parked in a hook goes first, and after an idle stop the coroutines go
// in the order their blocking operations finished.
func TestDebugEvalSleep(t *testing.T) {
	forEachEvalModeInBubble(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			import "co"
			func work() {
				var x = 1
				co.start(func() {
					dbg.mark("bg:start")
					sleep(1)
					dbg.mark("bg:woke")
				})
				dbg.park(func() { sleep(2); x = x + 1; return x })
				dbg.mark("main:resumed", x)
			}
			work()
		`)
		start := time.Now()
		r.start()
		r.stop()
		before := r.world()
		require.Equal(t, vm.CoroutineBlocked, before.Cos[1].State, "bg is in its sleep")

		res := r.evalOffered(context.Background(), 0, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"2"}, res.rets)
		require.Equal(t, 2*time.Second, time.Since(start))

		// bg's sleep(1) expired meanwhile, and it logged nothing: it is ready, and held.
		require.Equal(t, []string{"bg:start"}, r.log())
		after := r.world()
		require.Equal(t, vm.CoroutineReady, after.Cos[1].State)
		after.Cos[1].State = vm.CoroutineBlocked
		for i := range after.Cos[0].Frames {
			// main's x is the variable the evaluation wrote.
			for j, slot := range after.Cos[0].Frames[i].Slots {
				if slot == "box(2)" {
					after.Cos[0].Frames[i].Slots[j] = "box(1)"
				}
			}
		}
		require.Equal(t, before, after, "nothing else changed")

		r.finish()
		if mode == modeIdle {
			require.Equal(t, []string{"bg:start", "bg:woke", "main:resumed 2"}, r.log())
		} else {
			require.Equal(t, []string{"bg:start", "main:resumed 2", "bg:woke"}, r.log())
		}
		require.Empty(t, r.loggedErrors())
	})
}

// The third scenario: the expression starts a coroutine. It runs until it
// first blocks or finishes, and then the evaluation goes on. It belongs to the
// program: it is held like the others, and what blocked it can end while the world
// is stopped without running it. It does not inherit the context of the
// evaluation, which is cancelled when the evaluation ends: after the stop it
// sleeps, and the sleep succeeds.
func TestDebugEvalStartsCoroutine(t *testing.T) {
	const program = `
		import "co"
		func work() {
			dbg.park(
				func() {
					co.start(func() {
						dbg.mark("child:start")
						dbg.gate("child")
						sleep(1)
						dbg.mark("child:end")
					})
					dbg.mark("eval:end")
					return 1
				},
				func() {
					co.start(func() {
						dbg.mark("child:start")
						dbg.mark("child:end")
					})
					dbg.mark("eval:end")
					return 2
				})
			dbg.mark("main:resumed")
		}
		work()
	`

	t.Run("blocks", func(t *testing.T) {
		forEachEvalModeInBubble(t, func(t *testing.T, mode evalMode) {
			r := newEvalRig(t, mode, program)
			start := time.Now()
			r.start()
			r.stop()

			// The child runs until it blocks, in its gate, and only then does the
			// evaluation go on.
			res := r.evalOffered(context.Background(), 0, 1)
			require.NoError(t, res.err)
			requireShown(t, []string{"1"}, res.rets)
			require.Equal(t, "child", r.waitAtGate())
			require.Equal(t, []string{"child:start", "eval:end"}, r.log())
			require.False(t, r.m.DebugEvaluating())

			// It is a coroutine of the program now, and shows as one.
			world := r.world()
			require.Len(t, world.Cos, 2)
			require.Equal(t, vm.CoroutineBlocked, world.Cos[1].State)
			require.Equal(t, []string{"[tests.(*evalRig).gateNative-fm]", "$anon"}, frameNamesOf(world.Cos[1]))

			// What blocked it ends while the world is stopped: it does not run.
			r.openGate("child")
			synctest.Wait()
			require.Equal(t, []string{"child:start", "eval:end"}, r.log(), "a held coroutine does not run")
			require.Equal(t, vm.CoroutineReady, r.world().Cos[1].State)

			// After the stop it goes on, and its sleep is not cancelled by the end of
			// the evaluation.
			r.finish()
			require.Equal(t, []string{"child:start", "eval:end", "main:resumed", "child:end"}, r.log())
			require.Equal(t, time.Second, time.Since(start))
			require.Empty(t, r.loggedErrors(), "the child's sleep did not fail")
		})
	})

	t.Run("finishes", func(t *testing.T) {
		forEachEvalModeInBubble(t, func(t *testing.T, mode evalMode) {
			r := newEvalRig(t, mode, program)
			r.start()
			r.stop()

			res := r.evalOffered(context.Background(), 1, 1)
			require.NoError(t, res.err)
			requireShown(t, []string{"2"}, res.rets)
			require.Equal(t, []string{"child:start", "child:end", "eval:end"}, r.log(),
				"the child ran to its end before the evaluation went on")
			require.Len(t, r.world().Cos, 1, "and it is gone")

			r.finish()
			require.Equal(t, []string{"child:start", "child:end", "eval:end", "main:resumed"}, r.log())
		})
	})
}

// frameNamesOf returns the names of the frames of the coroutine in the state, from
// the innermost.
func frameNamesOf(co coState) []string {
	var names []string
	for _, f := range co.Frames {
		names = append(names, f.Name)
	}
	return names
}

// The sixth scenario: an evaluation that is blocked is cancelled. The sleep
// of an hour ends when the context is cancelled, with no time passing, and the
// error says it was an abort and is not recoverable. The program's own coroutine,
// which is blocked in a sleep too, is not cancelled: it wakes up when its sleep is
// over, and the program ends as if nothing had happened.
func TestDebugEvalCancelBlocked(t *testing.T) {
	forEachEvalModeInBubble(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			import "co"
			func work() {
				co.start(func() {
					dbg.mark("bg:start")
					sleep(10)
					dbg.mark("bg:woke")
				})
				dbg.park(func() { sleep(3600); return 1 }, func() { return 9 })
				dbg.mark("main:resumed")
			}
			work()
		`)
		start := time.Now()
		r.start()
		r.stop()
		before := r.world()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		result := r.evalAsync(ctx, r.callable(0), 1)
		synctest.Wait() // The evaluation is in its sleep, and so is bg.
		require.True(t, r.m.DebugEvaluating())
		cancel()

		res := <-result
		require.ErrorIs(t, res.err, vm.ErrEvalAborted)
		require.ErrorIs(t, res.err, context.Canceled)
		require.NotErrorIs(t, res.err, context.DeadlineExceeded)
		require.Nil(t, res.rets)
		var rerr *vm.RuntimeError
		require.ErrorAs(t, res.err, &rerr)
		require.False(t, rerr.Recoverable())
		require.Zero(t, time.Since(start), "cancelled, not timed out")

		// The program's coroutine is still blocked in its sleep, and was not told
		// anything.
		require.Equal(t, before, r.world())

		res = r.evalOffered(context.Background(), 1, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"9"}, res.rets)

		r.finish()
		require.Equal(t, []string{"bg:start", "main:resumed", "bg:woke"}, r.log())
		require.Equal(t, 10*time.Second, time.Since(start), "bg slept its ten seconds")
		require.Empty(t, r.loggedErrors())
	})
}

// The seventh scenario: every coroutine is blocked when the world is held.
// Three coroutines are in native gates, the scheduler is held and reports itself
// idle, and the evaluations run on the test's goroutine: a pure one, one that
// sleeps, one that starts a coroutine and one that is cancelled. The three gates
// are then opened while the world is held, and nothing runs: the coroutines wait,
// and after the release they go on in the order their gates opened, the coroutine
// that the evaluation started last.
func TestDebugEvalAllCoroutinesBlocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newEvalRig(t, modeIdle, `
			import "co"
			func w1() {
				dbg.mark("w1:start")
				dbg.gate("w1")
				dbg.mark("w1:resumed")
			}
			func w2() {
				dbg.mark("w2:start")
				dbg.gate("w2")
				dbg.mark("w2:resumed")
			}
			func main() {
				co.start(w1)
				co.start(w2)
				dbg.offer(
					func() { return 1 },
					func() { sleep(2); return 2 },
					func() {
						co.start(func() {
							dbg.mark("child:start")
							dbg.gate("child")
							dbg.mark("child:resumed")
						})
						return 3
					},
					func() { sleep(3600); return 4 })
				dbg.gate("main")
				dbg.mark("main:resumed")
			}
		`)
		start := time.Now()
		r.start()

		var atGates []string
		for range 3 {
			atGates = append(atGates, r.waitAtGate())
		}
		require.Equal(t, []string{"w1", "w2", "main"}, atGates)

		idle := r.m.DebugHold()
		r.held = true
		require.True(t, isClosed(idle), "every coroutine is blocked: the idle channel is closed")
		world := r.world()
		require.Len(t, world.Cos, 3)
		for _, co := range world.Cos {
			require.Equal(t, vm.CoroutineBlocked, co.State)
		}
		ctx := context.Background()

		res := r.evalOffered(ctx, 0, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"1"}, res.rets)

		res = r.evalOffered(ctx, 1, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"2"}, res.rets)
		require.Equal(t, 2*time.Second, time.Since(start))

		res = r.evalOffered(ctx, 2, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"3"}, res.rets)
		require.Equal(t, "child", r.waitAtGate())

		cancelCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		result := r.evalAsync(cancelCtx, r.callable(3), 1)
		synctest.Wait()
		cancel()
		res = <-result
		require.ErrorIs(t, res.err, vm.ErrEvalAborted)
		require.Equal(t, 2*time.Second, time.Since(start), "cancelled, not timed out")

		// Everything the coroutines waited for happens, with the world held, one after
		// the other, and nothing runs.
		for _, gate := range []string{"w2", "main", "w1", "child"} {
			r.openGate(gate)
			synctest.Wait()
		}
		require.Equal(t, []string{"w1:start", "w2:start", "child:start"}, r.log())
		for _, co := range r.world().Cos {
			require.Equal(t, vm.CoroutineReady, co.State, "coroutine %d is waiting to be dispatched", co.ID)
		}

		// They go on in the order they finished.
		r.finish()
		require.Equal(t, []string{
			"w1:start", "w2:start", "child:start",
			"w2:resumed", "main:resumed", "w1:resumed", "child:resumed",
		}, r.log())
		require.Empty(t, r.loggedErrors())
	})
}

// The timeout of a watch or a hover is the context's deadline: it aborts a blocked
// evaluation after exactly that long, with the context's error in the chain.
func TestDebugEvalTimeout(t *testing.T) {
	forEachEvalModeInBubble(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			func work() {
				dbg.park(func() { sleep(3600); return 1 })
				dbg.mark("resumed")
			}
			work()
		`)
		start := time.Now()
		r.start()
		r.stop()
		before := r.world()

		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		res := r.evalOffered(ctx, 0, 1)
		require.ErrorIs(t, res.err, vm.ErrEvalAborted)
		require.ErrorIs(t, res.err, context.DeadlineExceeded)
		require.NotErrorIs(t, res.err, context.Canceled)
		require.Nil(t, res.rets)
		require.Equal(t, time.Second, time.Since(start))
		require.Equal(t, before, r.world())

		r.finish()
		require.Equal(t, []string{"resumed"}, r.log())
	})
}

// A try around a blocking call in the expression cannot swallow the abort, and the
// evaluation never ends in a success because of it: the catch block does not run,
// and a loop that catches the error of every sleep ends all the same.
func TestDebugEvalAbortCannotBeSwallowed(t *testing.T) {
	forEachEvalModeInBubble(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			func work() {
				dbg.park(
					func() {
						while true {
							try {
								sleep(1)
							} catch e {
								dbg.mark("caught")
							}
						}
					},
					func() {
						try {
							sleep(3600)
							return 1
						} catch e {
							dbg.mark("caught")
							return 7
						}
					})
				dbg.mark("resumed")
			}
			work()
		`)
		start := time.Now()
		r.start()
		r.stop()

		// The loop sleeps a second at a time: the abort lands in the middle of its
		// third.
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		result := r.evalAsync(ctx, r.callable(0), 1)
		time.Sleep(2500 * time.Millisecond)
		cancel()
		res := <-result
		require.ErrorIs(t, res.err, vm.ErrEvalAborted)
		require.Nil(t, res.rets)
		require.Equal(t, 2500*time.Millisecond, time.Since(start))

		// A try with a return in its catch block does not make it a success.
		ctx, cancel = context.WithCancel(context.Background())
		defer cancel()
		result = r.evalAsync(ctx, r.callable(1), 1)
		synctest.Wait()
		cancel()
		res = <-result
		require.ErrorIs(t, res.err, vm.ErrEvalAborted)
		require.Nil(t, res.rets, "7 is what the catch block returns")

		r.finish()
		require.Equal(t, []string{"resumed"}, r.log(), "no catch block ran")
	})
}

// A coroutine that the evaluation started, and that is blocked when the evaluation
// is aborted, is not touched by it: it is the program's, and after the stop its
// sleep goes on to its end.
func TestDebugEvalAbortLeavesTheCoroutinesItStartedAlone(t *testing.T) {
	forEachEvalModeInBubble(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			import "co"
			func work() {
				dbg.park(func() {
					co.start(func() {
						dbg.mark("child:start")
						sleep(5)
						dbg.mark("child:end")
					})
					sleep(3600)
					return 1
				})
				dbg.mark("main:resumed")
			}
			work()
		`)
		start := time.Now()
		r.start()
		r.stop()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		result := r.evalAsync(ctx, r.callable(0), 1)
		synctest.Wait() // The child is in its sleep, and so is the evaluation.
		require.Equal(t, []string{"child:start"}, r.log())
		cancel()
		res := <-result
		require.ErrorIs(t, res.err, vm.ErrEvalAborted)
		require.Zero(t, time.Since(start))

		// The child is a coroutine of the program, blocked in its sleep, with nothing
		// pending.
		world := r.world()
		require.Len(t, world.Cos, 2)
		require.Equal(t, vm.CoroutineBlocked, world.Cos[1].State)
		for _, co := range world.Cos {
			require.False(t, co.Pending)
		}

		r.finish()
		require.Equal(t, []string{"child:start", "main:resumed", "child:end"}, r.log())
		require.Equal(t, 5*time.Second, time.Since(start), "the child's sleep was not cancelled")
		require.Empty(t, r.loggedErrors())
	})
}

// An error injected while the evaluation sleeps ends it at once, with that error,
// and every coroutine of the program with it: the one blocked in a sleep of its own
// is cancelled too, and no time passes.
func TestDebugEvalTerminateWhileSleeping(t *testing.T) {
	forEachEvalModeInBubble(t, func(t *testing.T, mode evalMode) {
		errTerm := errors.New("terminated")

		r := newEvalRig(t, mode, `
			import "co"
			func work() {
				co.start(func() {
					dbg.mark("bg:start")
					sleep(10)
					dbg.mark("bg:woke")
				})
				dbg.park(func() { sleep(3600); dbg.mark("eval:continued"); return 1 })
				dbg.mark("main:resumed")
			}
			work()
		`)
		start := time.Now()
		r.start()
		r.stop()

		result := r.evalAsync(context.Background(), r.callable(0), 1)
		synctest.Wait()
		r.m.SignalError(errTerm)

		res := <-result
		require.ErrorIs(t, res.err, errTerm)
		require.Nil(t, res.rets)
		var rerr *vm.RuntimeError
		require.ErrorAs(t, res.err, &rerr)
		require.True(t, rerr.Injected())

		r.release()
		require.ErrorIs(t, r.wait(), errTerm)
		require.Zero(t, time.Since(start), "nothing waited for a sleep")
		require.Equal(t, []string{"bg:start"}, r.log())
	})
}

// stopper parks a coroutine inside a hook the way an engine does: it holds the
// scheduler, tells the test, and waits to be let go.
type stopper struct {
	parked chan struct{}
	resume chan struct{}
}

func newStopper() *stopper {
	return &stopper{parked: make(chan struct{}, 1), resume: make(chan struct{})}
}

// stop is called by the hook, on the coroutine's fiber.
func (s *stopper) stop(m *vm.VM) {
	m.DebugHold()
	s.parked <- struct{}{}
	<-s.resume
	m.DebugRelease()
}

// A coroutine that is stopped in a hook when the program is terminated does not
// finish what it was about to do if that is to block: the error was injected while
// nothing was blocked, so nothing was cancelled, and the coroutine goes on and calls
// the function that blocks (the instruction the trap stopped before runs). It must
// be cancelled when it blocks, and the program ends at once, not after the hour
// that sleep(3600) takes. A coroutine stopped before its first instruction gets the
// error there.
func TestSignalErrorWhileStoppedBeforeBlocking(t *testing.T) {
	const sleeper = `
		func main() {
			dbg.mark("main:start")
			sleep(3600)
			dbg.mark("main:end")
		}
	`
	const starter = `
		import "co"
		func main() {
			co.start(func() {
				dbg.mark("child:start")
				sleep(3600)
				dbg.mark("child:end")
			})
			dbg.mark("main:end")
		}
	`

	for _, tc := range []struct {
		name    string
		program string
		install func(t *testing.T, r *evalRig, st *stopper)
		want    []string // What the program logged.
	}{
		{"OnTrap", sleeper, func(t *testing.T, r *evalRig, st *stopper) {
			main := namedFn(t, r.prog, "main")
			site := opIPsOf(main, vm.OpCall)[1] // dbg.mark, sleep, dbg.mark.
			r.d.onTrap = func(m *vm.VM, n int64) {
				fn, ip := m.DebugCurrent()
				if fn == main && ip == site {
					m.SetDebugTrap(false)
					st.stop(m)
				}
			}
			r.m.SetDebugTrap(true)
		}, []string{"main:start"}},

		{"OnBreak", sleeper, func(t *testing.T, r *evalRig, st *stopper) {
			main := namedFn(t, r.prog, "main")
			site := opIPsOf(main, vm.OpCall)[1]
			r.d.patch(main, site)
			t.Cleanup(func() { r.d.unpatch(main, site) })
			r.d.onBreak = func(m *vm.VM, fn *vm.Fn, ip int) { st.stop(m) }
		}, []string{"main:start"}},

		{"OnNativeCall", sleeper, func(t *testing.T, r *evalRig, st *stopper) {
			r.d.onNativeCall = func(m *vm.VM, fn vm.Callable) {
				if calleeName(fn) == "global._sleep" {
					st.stop(m)
				}
			}
		}, []string{"main:start"}},

		{"OnCoroutineStart", starter, func(t *testing.T, r *evalRig, st *stopper) {
			r.d.onStart = func(m *vm.VM, id uint32) {
				if id == 2 {
					st.stop(m)
				}
			}
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				errTerm := errors.New("terminated")

				r := newEvalRig(t, modeParkedController, tc.program)
				st := newStopper()
				tc.install(t, r, st)

				start := time.Now()
				r.start()
				<-st.parked // The coroutine is stopped, and the world is held.
				r.m.SignalError(errTerm)
				close(st.resume)

				require.ErrorIs(t, r.wait(), errTerm)
				require.Zero(t, time.Since(start), "the program did not wait for the sleep")
				require.Equal(t, tc.want, r.log())
				require.NotEmpty(t, r.loggedErrors())
				for _, err := range r.loggedErrors() {
					require.ErrorIs(t, err, errTerm)
				}
			})
		})
	}
}

// Without an injected error nothing changes: a sleep takes as long as it says, also
// in a program that was injected an error earlier, which it caught (the error is
// gone, and it must not cancel the sleeps that come after it).
func TestSleepWithoutAnInjectedError(t *testing.T) {
	t.Run("plain", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			r := newEvalRig(t, modeParkedController, `
				func main() {
					dbg.mark("start")
					sleep(3)
					dbg.mark("end")
				}
			`)
			start := time.Now()
			r.start()
			require.NoError(t, r.wait())
			require.Equal(t, 3*time.Second, time.Since(start))
			require.Equal(t, []string{"start", "end"}, r.log())
		})
	})

	t.Run("after a caught error", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			r := newEvalRig(t, modeParkedController, `
				func main() {
					try {
						dbg.inject()
					} catch e {
						dbg.mark("caught")
					}
					sleep(3)
					dbg.mark("end")
				}
			`)
			start := time.Now()
			r.start()
			require.NoError(t, r.wait())
			require.Equal(t, 3*time.Second, time.Since(start))
			require.Equal(t, []string{"caught", "end"}, r.log())
		})
	})
}

// An injected error that another coroutine took for this one while it was not
// running cuts short the blocking operation it starts next. A native function that
// blocks twice (a read in chunks) is the case: the first operation is cancelled by
// SignalError, the program takes the error for every coroutine, and when the
// coroutine goes on, the second operation has nothing to cancel it, unless Block
// notices the error that waits for the coroutine.
func TestBlockWithAnErrorTakenForTheCoroutine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newEvalRig(t, modeParkedController, `
			import "co"
			func main() {
				co.start(func() {
					dbg.mark("f:start")
					dbg.twice()
					dbg.mark("f:end")
				})
				try {
					dbg.inject()
				} catch e {
					dbg.mark("main:caught")
				}
				sleep(1)
				dbg.mark("main:end")
			}
		`)
		start := time.Now()
		r.start()

		// f is the coroutine that the injected error ends. The hour of its second
		// operation is not waited for.
		require.ErrorIs(t, r.wait(), errInjectedByTheProgram)
		require.Equal(t, time.Second, time.Since(start), "only main's sleep")
		require.Equal(t, []string{"f:start", "main:caught", "main:end"}, r.log())
	})
}

// A program with five coroutines that run and sleep is stopped over and over, from
// a hook or when every coroutine is blocked, and evaluated against, until it
// exits: the pause protocol of the engine (Hold, the trap bit, wait for a hook to
// park or for the idle channel), each stop followed by one of five kinds of
// evaluation, with the controller racing the exit of the program. The final value
// of a counter that the program and the evaluations both update is exactly the sum
// of what each did, so an evaluation that was lost, repeated, or that disturbed the
// program shows. (The counter is updated by a native function, dbg.add. A global
// of the program would not do: a trap can stop the program between the load and the
// store of `total = total + 1`, and an evaluation that writes the global then has
// its write overwritten, as it would at a real stop.) Under -race it also checks
// that the hand-offs between the controller, the parked coroutine, the scratch
// coroutine and the held ones are ordered.
func TestDebugEvalStress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const workers, iterations = 5, 200

		r := newEvalRig(t, modeParkedController, `
			import "co"
			func worker() {
				var i = 0
				while i < 200 {
					dbg.add(1)
					if mod(i, 50) == 0 {
						sleep(1)
					}
					i = i + 1
				}
			}
			func peek() {
				return dbg.add(0)
			}
			func bump() {
				return dbg.add(1000)
			}
			func nap() {
				sleep(1)
				return dbg.add(100)
			}
			func spawn() {
				co.start(func() {
					dbg.add(10)
					sleep(1)
					dbg.add(10)
				})
				return dbg.add(0)
			}
			func main() {
				var k = 0
				while k < 5 {
					co.start(worker)
					k = k + 1
				}
			}
		`)
		started := make(chan struct{})
		r.d.onStart = func(m *vm.VM, id uint32) {
			if id == 1 {
				// The hook does not wait for the controller, so main would race it to
				// the end of its first run (and, with few CPUs, win, leaving every
				// coroutine asleep). The trap stops main at its first instruction
				// instead, as the engine does at the entry.
				m.SetDebugTrap(true)
				close(started)
			}
		}
		st := newStopper()
		r.d.onTrap = func(m *vm.VM, n int64) {
			// Parks without holding or releasing: the controller does both. The bit
			// stays set while the world is stopped, to check that an evaluation
			// is not trapped.
			st.parked <- struct{}{}
			<-st.resume
		}

		kinds := []struct {
			fn      *vm.Fn
			add     int64
			timeout time.Duration // Aborts the evaluation, which is then no effect.
		}{
			{namedFn(t, r.prog, "peek"), 0, 0},
			{namedFn(t, r.prog, "bump"), 1000, 0},
			{namedFn(t, r.prog, "nap"), 100, 0},
			{namedFn(t, r.prog, "spawn"), 20, 0},
			{namedFn(t, r.prog, "nap"), 0, 300 * time.Millisecond},
		}

		r.start()
		<-started

		var (
			expected  int64 = workers * iterations
			seen      int64
			runErr    error
			ended     bool // runErr is what Run returned.
			finished  bool
			stoppedIn = map[string]int{}
			cycles    int
			spawned   int
		)
		for ; !finished; cycles++ {
			idle := r.m.DebugHold()
			r.m.SetDebugTrap(true)

			parked := false
			select {
			case <-st.parked:
				parked = true
				stoppedIn["parked"]++
			case <-idle:
				stoppedIn["idle"]++
			case runErr = <-r.done:
				ended = true
				finished = true
			}
			if finished {
				r.m.SetDebugTrap(false)
				r.m.DebugRelease()
				break
			}

			kind := kinds[cycles%len(kinds)]
			if kind.add == 20 {
				// Every one adds a coroutine to the program: not so many that the
				// program cannot keep up with them.
				spawned++
				if spawned > 8 {
					kind = kinds[0]
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			if kind.timeout > 0 {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), kind.timeout)
			}
			rets, err := r.m.DebugEval(ctx, kind.fn, nil, 1)
			cancel()

			switch {
			case errors.Is(err, vm.ErrNotRunning):
				// The program exited while the controller was getting to it.
				stoppedIn["exited"]++
				finished = true
			case kind.timeout > 0:
				require.ErrorIs(t, err, vm.ErrEvalAborted)
				require.ErrorIs(t, err, context.DeadlineExceeded)
			default:
				require.NoError(t, err)
				require.Len(t, rets, 1)
				value := rets[0].(vm.Int).Int64()
				require.GreaterOrEqual(t, value, seen, "the counter only grows")
				seen = value
				expected += kind.add
			}

			r.m.SetDebugTrap(false)
			r.m.DebugRelease()
			if parked {
				st.resume <- struct{}{}
			}

			// Let the program run for a while before the next stop, so that the stops
			// land at different points of it, and it gets to the end: stepping it one
			// instruction at a time would never finish, since some evaluations start
			// coroutines.
			for range cycles % 64 {
				runtime.Gosched()
			}
		}
		if !ended {
			runErr = r.wait()
		}
		require.NoError(t, runErr)
		require.Empty(t, r.loggedErrors())
		t.Logf("%d cycles; stops: %v", cycles, stoppedIn)
		// The first stop is always in a hook (main has not run an instruction when the
		// first cycle begins), and the world must be idle once the workers are all
		// asleep. How many of the others are which depends on how fast the program
		// runs, and is not the test's business.
		require.GreaterOrEqual(t, stoppedIn["parked"], 1, "a coroutine was stopped in its hook")
		require.GreaterOrEqual(t, stoppedIn["idle"], 1, "every coroutine was blocked")

		require.Equal(t, expected, r.total(), "what the program and the evaluations did, each exactly once")
	})
}

// The callable of an evaluation can be any function, and takes arguments: a native
// function is one, and never runs the interpreter loop, which is what delivers the
// abort to the coroutine, so DebugEval delivers it itself, and the error is the
// same: ErrEvalAborted and what the context says.
func TestDebugEvalOfANativeFunctionWithArguments(t *testing.T) {
	forEachEvalModeInBubble(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			func work() {
				dbg.park(len, sleep)
				dbg.mark("resumed")
			}
			work()
		`)
		start := time.Now()
		r.start()
		r.stop()
		before := r.world()
		bg := context.Background()

		res := r.evalWith(bg, r.callable(0), []vm.Value{vm.NewString("abc")}, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"3"}, res.rets)

		res = r.evalWith(bg, r.callable(0), nil, 1)
		require.Error(t, res.err, "len wants an argument")
		var rerr *vm.RuntimeError
		require.ErrorAs(t, res.err, &rerr)

		res = r.evalWith(bg, r.callable(1), []vm.Value{vm.NewInt(2)}, 0)
		require.NoError(t, res.err)
		require.Empty(t, res.rets)
		require.Equal(t, 2*time.Second, time.Since(start))

		// An abort: the sleep returns at once with the error of the cancelled
		// context, and DebugEval returns the abort in its place.
		ctx, cancel := context.WithCancel(bg)
		defer cancel()
		result := make(chan evalOutcome, 1)
		callable := r.callable(1)
		go func() { result <- r.evalWith(ctx, callable, []vm.Value{vm.NewInt(3600)}, 0) }()
		synctest.Wait()
		cancel()
		res = <-result
		require.ErrorIs(t, res.err, vm.ErrEvalAborted)
		require.ErrorIs(t, res.err, context.Canceled)
		require.ErrorAs(t, res.err, &rerr)
		require.False(t, rerr.Recoverable())
		require.Equal(t, 2*time.Second, time.Since(start), "cancelled, not timed out")
		require.Equal(t, before, r.world())

		r.finish()
		require.Equal(t, []string{"resumed"}, r.log())
	})
}
