package debugger_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests of the engine drive Bag3l programs through dbgtest. A test that
// needs a program to sleep, or to wait on a timer, runs in a synctest bubble,
// where time is fake; every other test waits for what the program does (dbg.tick,
// dbg.block) and for the engine's events, never for time.

// engineBusyProgram loops for ever, counting its iterations with dbg.tick, which a test
// waits on to know that the program is running. Its coroutine is always in main.
const engineBusyProgram = `
import "dbg"

func main() {
	while true {
		dbg.tick()
	}
}
`

// engineFlagProgram is engineBusyProgram with a local variable that ends the loop: the
// program prints the flag when it is set to something other than 0. A test sets
// it from a safepoint, which is how it shows that a write to a slot is seen.
const engineFlagProgram = `
import "dbg"

func main() {
	var flag = 0
	while flag == 0 {
		dbg.tick()
	}
	print("flag", flag)
}
`

// engineLineOf returns the 1-based line of src that contains text, which must be in it
// once.
func engineLineOf(t *testing.T, src, text string) int {
	t.Helper()
	require.Equal(t, 1, strings.Count(src, text), "%q must be in the program once", text)
	return strings.Count(src[:strings.Index(src, text)], "\n") + 1
}

// engineStoppedAt returns where the coroutine that the engine stopped is, read in the
// stop: the function and the instruction it is about to execute.
func engineStoppedAt(t *testing.T, s *dbgtest.Session) dbgtest.Where {
	t.Helper()
	var where dbgtest.Where
	err := s.Engine().WhileStopped(func(debugger.StopInfo) {
		fn, ip := s.VM().DebugCurrent()
		where = dbgtest.WhereIs(fn, ip)
	})
	require.NoError(t, err)
	return where
}

// engineExpectStopped expects the next event to be the Stopped that the arguments
// describe.
func engineExpectStopped(
	t *testing.T,
	s *dbgtest.Session,
	reason debugger.StopReason,
	co uint32,
	idle bool,
) {
	t.Helper()
	stop := dbgtest.Expect[debugger.Stopped](s)
	require.Equal(t, debugger.Stopped{Reason: reason, CoroutineID: co, Idle: idle}, stop)
}

// engineExpectStarted expects the CoroutineStarted of the main coroutine, which the
// program's first moment sends.
func engineExpectStarted(t *testing.T, s *dbgtest.Session) {
	t.Helper()
	started := dbgtest.Expect[debugger.CoroutineStarted](s)
	require.Equal(t, debugger.CoroutineStarted{ID: 1}, started)
}

// engineExpectStartedIDs expects a CoroutineStarted for each of ids, in order.
func engineExpectStartedIDs(t *testing.T, s *dbgtest.Session, ids ...uint32) {
	t.Helper()
	for _, id := range ids {
		started := dbgtest.Expect[debugger.CoroutineStarted](s)
		require.Equal(t, debugger.CoroutineStarted{ID: id}, started)
	}
}

// engineLocalOrigin returns the VarOrigin of the local variable of fn that is called
// name.
func engineLocalOrigin(t *testing.T, s *dbgtest.Session, fn *vm.Fn, name string) vm.VarOrigin {
	t.Helper()
	return vm.VarOrigin{Kind: vm.OriginLocal, Index: s.LocalSlot(fn, name)}
}

// engineTopFrame returns the innermost frame of the coroutine whose fiber is parked in
// the hook, which is the one the stop reports. It is for a function that runs in a
// stop whose owner is that fiber.
func engineTopFrame(m *vm.VM) (vm.DebugFrame, error) {
	co, ok := m.DebugCurrentCoroutine()
	if !ok {
		return vm.DebugFrame{}, assert.AnError
	}
	return co.Frame(0)
}

// engineCheckEventOrder checks the invariants that every sequence of events must have,
// whatever the program does: it starts with CoroutineStarted of the main
// coroutine; a coroutine exits once, after it started; Stopped and Continued
// alternate, and a Continued names the coroutine of the Stopped before it;
// Exited and then Terminated are the last two events and appear once; and nothing
// is stopped after the program's coroutines are all gone.
func engineCheckEventOrder(t *testing.T, events []debugger.Event) {
	t.Helper()
	require.GreaterOrEqual(t, len(events), 3, "events: %v", events)
	require.Equal(t, debugger.CoroutineStarted{ID: 1}, events[0], "events: %v", events)

	n := len(events)
	exited, ok := events[n-2].(debugger.Exited)
	require.True(t, ok, "the second to last event must be Exited: %v", events)
	_ = exited
	require.Equal(t, debugger.Terminated{}, events[n-1], "events: %v", events)

	live := map[uint32]bool{}
	liveCount := 0
	stopped := false
	var stoppedCo uint32
	for i, ev := range events[:n-2] {
		switch ev := ev.(type) {
		case debugger.CoroutineStarted:
			require.False(t, live[ev.ID], "coroutine %d started twice: %v", ev.ID, events)
			live[ev.ID] = true
			liveCount++
		case debugger.CoroutineExited:
			require.True(t, live[ev.ID], "coroutine %d exited without starting: %v", ev.ID, events)
			live[ev.ID] = false
			liveCount--
		case debugger.Stopped:
			require.False(t, stopped, "Stopped while stopped (event %d): %v", i, events)
			require.Positive(t, liveCount, "stopped when no coroutine was alive (event %d): %v", i, events)
			require.True(t, live[ev.CoroutineID], "stopped in coroutine %d, which is not alive (event %d): %v",
				ev.CoroutineID, i, events)
			stopped = true
			stoppedCo = ev.CoroutineID
		case debugger.Continued:
			require.True(t, stopped, "Continued while not stopped (event %d): %v", i, events)
			require.Equal(t, stoppedCo, ev.CoroutineID, "events: %v", events)
			stopped = false
		default:
			require.Fail(t, "unexpected event in the middle of the sequence", "event %d: %v", i, events)
		}
	}
	require.False(t, stopped, "the program ended while stopped: %v", events)
	require.Zero(t, liveCount, "coroutines alive at the end: %v", events)
}

// engineCountStops returns the number of Stopped events.
func engineCountStops(events []debugger.Event) int {
	n := 0
	for _, ev := range events {
		_, ok := ev.(debugger.Stopped)
		if ok {
			n++
		}
	}
	return n
}
