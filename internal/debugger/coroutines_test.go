package debugger_test

import (
	"errors"
	"runtime"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The tests of the list of coroutines drive programs the way the tests of the data
// view do (the vars* helpers of variables_helpers_test.go, the bp* ones of the
// breakpoint tests). The helpers of this file start with coro.

// At a breakpoint in a worker the list has three coroutines in the three states: the
// worker, which hit the breakpoint, is running, the main coroutine, which was handing
// over to it, is ready, and one that waits in dbg.block is blocked. Each has its name,
// the function it started with and the frame it is in, which is a frame that Frames
// lists too.
func TestCoroutinesAtABreakpoint(t *testing.T) {
	src := `
import "co"
import "dbg"

func blocker(tag) {
	var local = tag * 2
	dbg.block()
	dbg.tick()
}

func worker() {
	var n = 7
	print("worker", n)
}

func main() {
	co.start(func() { blocker(21) })
	co.start(worker)
	print("main")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp := bpSetAt(t, e, src, `print("worker", n)`)
	bpRun(t, s)
	engineExpectStartedIDs(t, s, 2, 3)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 3, bp.ID)

	cos, err := e.Coroutines()
	require.NoError(t, err)
	require.Len(t, cos, 3)
	mainCo, blockedCo, runningCo := cos[0], cos[1], cos[2]

	require.Equal(t, uint32(1), mainCo.ID)
	require.Equal(t, "main", mainCo.Name)
	require.Equal(t, vm.CoroutineReady, mainCo.State)
	require.Empty(t, mainCo.BlockedIn)
	require.Equal(t, "<program>", mainCo.Entry)
	require.Equal(t, "main", mainCo.Top.Name, "the frame of the caller of co.start, which is ready inside it")
	require.Equal(t, 1, mainCo.Top.Index, "below the native frame of co.start")
	require.Equal(t, engineLineOf(t, src, "co.start(worker)"), mainCo.Top.Line)

	require.Equal(t, uint32(2), blockedCo.ID)
	require.Equal(t, "co 2: <lambda>", blockedCo.Name)
	require.Equal(t, vm.CoroutineBlocked, blockedCo.State)
	require.Equal(t, "dbg.block", blockedCo.BlockedIn)
	require.Equal(t, "<lambda>", blockedCo.Entry)
	require.Equal(t, "blocker", blockedCo.Top.Name, "where it is is not where it started")
	require.Equal(t, 1, blockedCo.Top.Index, "below the native frame of dbg.block")
	require.Equal(t, engineLineOf(t, src, "dbg.block()"), blockedCo.Top.Line)

	require.Equal(t, uint32(3), runningCo.ID)
	require.Equal(t, "co 3: worker", runningCo.Name)
	require.Equal(t, vm.CoroutineRunning, runningCo.State)
	require.Empty(t, runningCo.BlockedIn)
	require.Equal(t, "worker", runningCo.Entry)
	require.Equal(t, "worker", runningCo.Top.Name)
	require.Zero(t, runningCo.Top.Index)
	require.Equal(t, engineLineOf(t, src, `print("worker", n)`), runningCo.Top.Line)
	require.Equal(t, 2, runningCo.Top.Col, "the breakpoint is at the start of a statement")

	// The frame of each is the one that Frames lists, with the same id.
	for _, c := range cos {
		require.Equal(t, c.ID, c.Top.CoroutineID)
		frames, _, err := e.Frames(c.ID, 0, 0)
		require.NoError(t, err)
		require.Equal(t, frames[c.Top.Index], c.Top, "coroutine %d", c.ID)
	}

	// The list is as good as the stop is: not once the program runs again.
	bpContinue(t, s)
	_, err = e.Coroutines()
	require.ErrorIs(t, err, debugger.ErrNotStopped)
	s.Unblock()
	require.NoError(t, s.WaitExit())
}

// The names are main for the main coroutine and "co <id>: <entry function>" for the
// others, with the function named as a frame is. When the world stops idle no
// coroutine is running: every one is blocked, and the one the stop reports is the
// lowest.
func TestCoroutineNames(t *testing.T) {
	src := `
import "co"
import "dbg"

func worker() {
	dbg.block()
}

func main() {
	co.start(worker)
	co.start(func() { dbg.block() })
	dbg.block()
}
`
	env := varsLaunch(t, src)
	stopped := env.pauseWhenBlocked(3)
	require.Equal(t, uint32(1), stopped.CoroutineID)

	cos, err := env.e.Coroutines()
	require.NoError(t, err)

	var names, entries []string
	for _, c := range cos {
		names = append(names, c.Name)
		entries = append(entries, c.Entry)
		require.Equal(t, vm.CoroutineBlocked, c.State, "%s", c.Name)
		require.Equal(t, "dbg.block", c.BlockedIn, "%s", c.Name)
	}
	require.Equal(t, []string{"main", "co 2: worker", "co 3: <lambda>"}, names)
	require.Equal(t, []string{"<program>", "worker", "<lambda>"}, entries)

	env.s.Unblock()
	env.finish()
}

// An exit caused by an error carries the error, and with it the message: the one that
// a thrown value gives, and the one of a fault of the program. A coroutine that has
// exited is not in the list.
func TestCoroutineExitWithAnErrorCarriesTheMessage(t *testing.T) {
	src := `
import "co"
import "dbg"

func failing() {
	throw "boom"
}

func dividing() {
	var zero = 0
	print(1 / zero)
}

func main() {
	co.start(failing)
	co.start(dividing)
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	events := env.s.Events()

	thrown := coroExit(t, events, 2)
	require.Error(t, thrown.Err)
	require.Contains(t, thrown.Err.Error(), "boom")
	var rerr *vm.RuntimeError
	require.True(t, errors.As(thrown.Err, &rerr))
	require.Equal(t, "boom", rerr.Message())
	require.Equal(t, "CoroutineExited{2 boom}", thrown.String())

	fault := coroExit(t, events, 3)
	require.Error(t, fault.Err)
	require.ErrorIs(t, fault.Err, vm.ErrDivideByZero)
	require.Contains(t, fault.Err.Error(), "divide by zero")

	cos, err := env.e.Coroutines()
	require.NoError(t, err)
	require.Len(t, cos, 1, "the coroutines that failed are gone")
	require.Equal(t, "main", cos[0].Name)
	require.Equal(t, vm.CoroutineRunning, cos[0].State, "it stopped for the pause")

	// A coroutine that ends well says nothing. Run returns the first error.
	require.NoError(t, env.e.Continue())
	err = env.s.WaitExit()
	require.Same(t, thrown.Err, err)
	require.NoError(t, coroExit(t, env.s.Events(), 1).Err)
}

// coroExit returns the CoroutineExited of a coroutine.
func coroExit(t *testing.T, events []debugger.Event, id uint32) debugger.CoroutineExited {
	t.Helper()
	for _, ev := range events {
		exited, ok := ev.(debugger.CoroutineExited)
		if ok && exited.ID == id {
			return exited
		}
	}
	t.Fatalf("no CoroutineExited for coroutine %d in %v", id, events)
	return debugger.CoroutineExited{}
}

// The frames and variables of a coroutine that is blocked in a native function can be
// read, whichever it is the stop reports: the frame of the list leads to its scopes.
func TestCoroutinesInspectABlockedOne(t *testing.T) {
	src := `
import "co"
import "dbg"

func waits(n, text) {
	var doubled = n * 2
	var pair = [n, doubled]
	dbg.block()
	dbg.tick()
}

func main() {
	co.start(func() { waits(21, "hello") })
	dbg.block()
}
`
	env := varsLaunch(t, src)
	stopped := env.pauseWhenBlocked(2)
	require.Equal(t, uint32(1), stopped.CoroutineID, "the stop reports the lowest blocked coroutine")

	cos, err := env.e.Coroutines()
	require.NoError(t, err)
	require.Len(t, cos, 2)
	other := cos[1]
	require.Equal(t, uint32(2), other.ID)
	require.Equal(t, vm.CoroutineBlocked, other.State)

	locals := env.vars(other.Top, debugger.ScopeLocals)
	require.Equal(t, map[string]string{
		"n":       "21",
		"text":    `"hello"`,
		"doubled": "42",
		"pair":    "list(2) [21, 42]",
	}, varsValues(locals))

	// The native function it is blocked in is the innermost frame of its stack.
	require.Equal(t, []string{"dbg.block", "waits", "<lambda>"}, varsFrameNames(env.framesOf(other.ID)))

	env.s.Unblock()
	env.finish()
}

// A coroutine that is blocked in a native function can be ready, with the hold keeping
// it from running, by the time the list is made: the operation does not wait for the
// stop. Whatever the list says about each, it says in one instant: blocked with the
// native function it is in, or ready with none, and the frame it is in does not change.
// Listing while the operations complete is what the race detector judges.
func TestCoroutinesWhileBlockedOnesBecomeReady(t *testing.T) {
	const total = 8
	src := `
import "co"
import "dbg"

func blocker() {
	dbg.block()
	dbg.tick()
}

func main() {
	for i in range(7) {
		co.start(blocker)
	}
	dbg.block()
	dbg.tick()
}
`
	env := varsLaunch(t, src)
	env.pauseWhenBlocked(total)

	before, err := env.e.Coroutines()
	require.NoError(t, err)
	require.Len(t, before, total)
	for _, c := range before {
		require.Equal(t, vm.CoroutineBlocked, c.State, "%s", c.Name)
		require.Equal(t, "dbg.block", c.BlockedIn, "%s", c.Name)
	}

	// Every native function returns now, while the program is stopped.
	env.s.Unblock()

	ready := map[uint32]bool{}
	for range 1000000 {
		list, err := env.e.Coroutines()
		require.NoError(t, err)
		require.Len(t, list, total)
		for i, c := range list {
			require.Equal(t, before[i].ID, c.ID)
			require.Equal(t, before[i].Top, c.Top, "%s is where it was", c.Name)
			switch c.State {
			case vm.CoroutineBlocked:
				require.Equal(t, "dbg.block", c.BlockedIn, "%s", c.Name)
				require.False(t, ready[c.ID], "%s was ready and is blocked again", c.Name)
			case vm.CoroutineReady:
				require.Empty(t, c.BlockedIn, "%s is ready", c.Name)
				ready[c.ID] = true
			default:
				require.Fail(t, "a coroutine in an idle stop is blocked or ready", "%s is %v", c.Name, c.State)
			}
		}
		if len(ready) == total {
			break
		}
		runtime.Gosched()
	}
	require.Len(t, ready, total, "every coroutine became ready")

	env.finish()
}
