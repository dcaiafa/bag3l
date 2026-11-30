package tests

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These tests of the inspection API run in a synctest bubble, because a coroutine
// has to be blocked in sleep for them: the program's hour of sleep takes no time,
// and synctest.Wait says when every coroutine is blocked.

// A program that is blocked in sleep and stopped by nothing: the world is idle,
// every coroutine is blocked in a native function. The coroutine is reported as
// blocked, with the native function, and its frames are inspectable, the native
// one with its argument and the Bag3l ones with their variables.
func TestInspectCoroutineBlockedInSleep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		prog := compileOrFail(t, `
			func main() {
				var tag = "main-local"
				print("start")
				sleep(3600)
				print("done")
			}
		`)
		main := namedFn(t, prog, "main")
		out := &strings.Builder{}
		m := newHookVM(prog, out, nil)

		// The test ends the program itself, below. If an assertion fails first, this
		// does: a program left asleep would be a goroutine that the bubble cannot end.
		errStop := errors.New("stop")
		defer m.SignalError(errStop)

		done := make(chan error, 1)
		go func() { done <- m.Run(nil) }()
		synctest.Wait() // Everything is blocked: the program is in sleep.

		all := m.DebugCoroutines()
		require.Len(t, all, 1)
		co := all[0]
		info := co.Info()
		require.Equal(t, uint32(1), info.ID)
		require.Equal(t, vm.CoroutineBlocked, info.State)
		require.Equal(t, "$main", info.Entry.NameForTest())
		require.Equal(t, 3, info.NumFrames)

		// The native function the coroutine is blocked in.
		native, ok := info.BlockedIn.(*vm.NativeFn)
		require.True(t, ok, "%T", info.BlockedIn)
		require.Equal(t, "global._sleep", native.Name())

		// Its frames: the native function, with its argument, then main, at the call.
		require.Equal(t, []string{"[global._sleep]", "main", "$main"}, frameNames(co))
		top := mustFrame(co, 0)
		topInfo := mustInfo(top)
		require.True(t, topInfo.Native == info.BlockedIn)
		require.Equal(t, 1, topInfo.NArg)
		require.Equal(t, "3600", show(mustSlot(top, vm.SlotArg, 0)))

		mainFrame := mustFrame(co, 1)
		mainInfo := mustInfo(mainFrame)
		require.Same(t, main, mainInfo.Fn)
		require.Equal(t, vm.OpCall, main.Instrs()[mainInfo.IP].Op())
		require.Equal(t, "main-local", show(localValue(mainFrame, "tag")))
		require.Equal(t, topInfo.BP-topInfo.ArgSlots, mainInfo.SP)

		// Then the program is terminated, which is how a debugging session of a
		// program that sleeps ends. It is also what orders the reads above before the
		// coroutine goes on: the cancelled sleep wakes up through its context. The
		// engine does that with the scheduler's Release, whose lock the coroutine
		// takes when its blocking operation ends; the VM has no hold of its own yet. A
		// sleep that simply ran out would give the race detector no edge between what
		// the test read and what the coroutine writes when it resumes, and it would
		// be right to complain.
		m.SignalError(errStop)

		require.ErrorIs(t, <-done, errStop)
		require.Equal(t, "start", strings.TrimSpace(out.String()))
	})
}

// threeCoroutinesProgram makes three coroutines that are in three different states
// when stopper is stopped: main started slow, which blocked, and then started
// stopper, which is the one running, and main waits to be dispatched, inside co.start.
const threeCoroutinesProgram = `
	import "co"
	func slow() {
		var slowLocal = "slow-local"
		sleep(3600)
	}
	func stopper() {
		var marker = 1
		print("stopper")
	}
	func main() {
		var tag = "main-local"
		co.start(slow)
		co.start(stopper)
		print("main done", tag)
	}
`

// requireThreeCoroutines checks the coroutines of threeCoroutinesProgram at the
// stop in stopper: their ids, states, entry functions, the native function that
// the blocked one is blocked in, and their frames, which are inspectable whether
// or not the coroutine is the one running.
func requireThreeCoroutines(t *testing.T, all []vm.DebugCoroutine) {
	t.Helper()
	if !assert.Len(t, all, 3) {
		return
	}

	type summary struct {
		id        uint32
		state     vm.CoroutineState
		entry     string
		blockedIn string
		frames    []string
	}
	var got []summary
	for _, co := range all {
		info := co.Info()
		s := summary{id: info.ID, state: info.State, entry: info.Entry.NameForTest(), frames: frameNames(co)}
		if info.BlockedIn != nil {
			s.blockedIn = calleeName(info.BlockedIn)
		}
		got = append(got, s)
	}
	assert.Equal(t, []summary{
		// Main started the others. It is waiting inside co.start, a native function: it
		// is ready, not blocked, so it has no BlockedIn.
		{1, vm.CoroutineReady, "$main", "", []string{"[co._start]", "main", "$main"}},
		// slow is blocked in sleep.
		{2, vm.CoroutineBlocked, "slow", "global._sleep", []string{"[global._sleep]", "slow"}},
		// stopper is the one that hit the stop.
		{3, vm.CoroutineRunning, "stopper", "", []string{"stopper"}},
	}, got)

	// The frames of the coroutines that are not running can be read and used like
	// any other: the variables of main and slow, and the arguments of the native
	// functions they are inside.
	main, slow, stopper := all[0], all[1], all[2]
	if !assert.Equal(t, 3, main.NumFrames()) || !assert.Equal(t, 2, slow.NumFrames()) {
		return
	}
	assert.Equal(t, "main-local", show(localValue(mustFrame(main, 1), "tag")))
	assert.Equal(t, "fn stopper", show(mustSlot(mustFrame(main, 0), vm.SlotArg, 0)), "what main started")
	assert.Equal(t, "slow-local", show(localValue(mustFrame(slow, 1), "slowLocal")))
	assert.Equal(t, "3600", show(mustSlot(mustFrame(slow, 0), vm.SlotArg, 0)))
	assert.Equal(t, "1", show(localValue(mustFrame(stopper, 0), "marker")))
	for _, co := range all {
		for _, fr := range co.Frames() {
			_, err := fr.Slots()
			assert.NoError(t, err, "coroutine %d, frame %d", co.ID(), mustInfo(fr).Index)
		}
	}

	// Their registers are their own: slow's frame is on slow's stack, and main's on
	// main's, though they all have a frame at a call of a native function.
	assert.Equal(t, 0, mustInfo(mustFrame(main, 2)).BP, "$main starts at the bottom of main's stack")
	assert.Equal(t, 0, mustInfo(mustFrame(slow, 1)).BP, "and so does slow, on its own")
}

// Three coroutines in three states at one stop, as the hook of the running one sees
// them, and which of them is the current one.
func TestInspectCoroutineStatesInAHook(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		prog := compileOrFail(t, threeCoroutinesProgram)
		stopper := namedFn(t, prog, "stopper")

		res := inspectAt(t, prog, stopper, scopeStart(t, stopper, "marker"), 1, func(m *vm.VM) {
			requireThreeCoroutines(t, m.DebugCoroutines())

			// The current coroutine is the one that hit the stop, and it is the one that
			// is listed as running.
			cur := hookCoroutine(m)
			assert.Equal(t, uint32(3), cur.ID())
			assert.Equal(t, vm.CoroutineRunning, cur.Info().State)
		})
		require.NoError(t, res.err)
		require.Equal(t, "stopper\nmain done main-local", res.out)
	})
}

// The same stop, inspected by another goroutine while the hook's coroutine is
// parked: the way the engine does it, with the sleeping coroutine's goroutine
// still in its timer. The race detector has the last word.
func TestInspectCoroutineStatesFromAnotherGoroutine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		prog := compileOrFail(t, threeCoroutinesProgram)
		stopper := namedFn(t, prog, "stopper")
		stop := scopeStart(t, stopper, "marker")

		parked := make(chan struct{})
		resume := make(chan struct{})
		d := &recordingDebugger{}
		d.onBreak = func(m *vm.VM, fn *vm.Fn, ip int) {
			close(parked)
			<-resume
		}
		d.patch(stopper, stop)
		defer d.unpatch(stopper, stop)

		out := &strings.Builder{}
		m := newHookVM(prog, out, d)

		done := make(chan struct{})
		go func() {
			defer close(done)
			defer close(resume)
			<-parked
			runInspection(t, m, func(m *vm.VM) {
				requireThreeCoroutines(t, m.DebugCoroutines())

				// A write to a variable of a coroutine that is not running: main's
				// local, which the program prints afterwards.
				all := m.DebugCoroutines()
				mainFrame := mustFrame(all[0], 1)
				mustSetVar(mainFrame, vm.OriginLocal, localNamed(mustInfo(mainFrame).Fn, "tag").Slot, vm.NewString("written"))
			})
		}()

		require.NoError(t, m.Run(nil))
		<-done
		require.Empty(t, d.problemList())
		require.Equal(t, "stopper\nmain done written", strings.TrimSpace(out.String()),
			"main prints the local that the debugger wrote while main was waiting")
	})
}

// The state of a coroutine is not stable while the world is stopped: one that is
// blocked when the stop begins is ready once its native function returns, which
// holding the scheduler does not prevent (only the dispatch of the fiber after it
// is held). A later enumeration says so, and the native function is no longer the
// reason the coroutine is waiting.
func TestInspectBlockedCoroutineBecomesReadyWhileStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		prog := compileOrFail(t, threeCoroutinesProgram)
		stopper := namedFn(t, prog, "stopper")

		var before, after vm.DebugCoroutineInfo
		res := inspectAt(t, prog, stopper, scopeStart(t, stopper, "marker"), 1, func(m *vm.VM) {
			slowOf := func() vm.DebugCoroutine {
				for _, co := range m.DebugCoroutines() {
					if co.ID() == 2 {
						return co
					}
				}
				panic("coroutine 2 is not listed")
			}
			before = slowOf().Info()

			// Time passes while the program is stopped: the hour of sleep ends.
			time.Sleep(2 * time.Hour)
			after = slowOf().Info()
		})
		require.NoError(t, res.err)

		require.Equal(t, vm.CoroutineBlocked, before.State)
		require.NotNil(t, before.BlockedIn)
		require.Equal(t, vm.CoroutineReady, after.State)
		require.Nil(t, after.BlockedIn, "it is not blocked any more")
		// It is the same coroutine, in the same frames.
		require.Equal(t, before.NumFrames, after.NumFrames)
		require.Equal(t, before.Entry, after.Entry)
	})
}

// A coroutine that is blocked inside the body of a generator: its operand stack is
// the generator's, its native frame and the body are on that stack, and the frames
// below the body are on the stack of the coroutine's own, which is held by the
// body's frame while the coroutine sleeps. The generator is running, as far as
// anything else is concerned: its body is a frame of a coroutine that is blocked.
func TestInspectCoroutineBlockedInsideAGeneratorBody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		prog := compileOrFail(t, `
			import "co"
			func gen() {
				var g = 5
				sleep(3600)
				yield g
			}
			func worker() {
				var first = 100
				for v in gen() {
					first = first + v
				}
				print(first)
			}
			func stopper() {
				var marker = 1
				print("stopper")
			}
			func main() {
				co.start(worker)
				co.start(stopper)
			}
		`)
		stopper := namedFn(t, prog, "stopper")

		res := inspectAt(t, prog, stopper, scopeStart(t, stopper, "marker"), 1, func(m *vm.VM) {
			all := m.DebugCoroutines()
			if !assert.Len(t, all, 3) {
				return
			}
			worker := all[1]
			info := worker.Info()
			assert.Equal(t, uint32(2), info.ID)
			assert.Equal(t, vm.CoroutineBlocked, info.State)
			assert.Equal(t, "worker", info.Entry.NameForTest())
			assert.Equal(t, "global._sleep", calleeName(info.BlockedIn))
			assert.Equal(t, []string{"[global._sleep]", "$anon", "[global._next]", "worker"}, frameNames(worker))

			body := mustFrame(worker, 1)
			bodyInfo := mustInfo(body)
			if !assert.NotNil(t, bodyInfo.Iter) {
				return
			}
			assert.Equal(t, vm.ILIteratorRunning, bodyInfo.Iter.DebugInfo().State)
			assert.Equal(t, "5", show(localValue(body, "g")))
			assert.Equal(t, "3600", show(mustSlot(mustFrame(worker, 0), vm.SlotArg, 0)))

			// The frames below the body are on the coroutine's own stack.
			next := mustFrame(worker, 2)
			assert.Same(t, bodyInfo.Iter, mustSlot(next, vm.SlotArg, 0))
			w := mustFrame(worker, 3)
			assert.Equal(t, "100", show(localValue(w, "first")))
			assert.Same(t, bodyInfo.Iter, iteratorLocalOf(w))
			for _, fr := range worker.Frames() {
				_, err := fr.Slots()
				assert.NoError(t, err)
			}
		})
		require.NoError(t, res.err)
		require.Equal(t, "stopper\n105", res.out)
	})
}
