package debugger_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The events of a program with two coroutines and a stop at entry come in the
// order the things happened, and Terminated is last.
func TestEventOrder(t *testing.T) {
	s := dbgtest.New(t, `
import "co"

func worker() {
	print("worker")
}

func main() {
	co.start(worker)
	print("main")
}
`, dbgtest.WaitForStart())
	e := s.Engine()

	engineExpectStarted(t, s)
	require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
	engineExpectStopped(t, s, debugger.StopEntry, 1, false)
	require.NoError(t, e.Continue())
	require.NoError(t, s.WaitExit())

	require.Equal(t, []debugger.Event{
		debugger.CoroutineStarted{ID: 1},
		debugger.Stopped{Reason: debugger.StopEntry, CoroutineID: 1},
		debugger.Continued{CoroutineID: 1},
		debugger.CoroutineStarted{ID: 2},
		debugger.CoroutineExited{ID: 2},
		debugger.CoroutineExited{ID: 1},
		debugger.Exited{},
		debugger.Terminated{},
	}, s.Events())
	require.Equal(t, "worker\nmain\n", s.Output())
}

// An error that ends a coroutine is in its CoroutineExited and in Exited.
func TestEventsCarryTheErrorOfTheProgram(t *testing.T) {
	s := dbgtest.New(t, `
func main() {
	throw "boom"
}
`)
	err := s.WaitExit()
	require.Error(t, err)

	events := s.Events()
	engineCheckEventOrder(t, events)
	exited := events[len(events)-2].(debugger.Exited)
	require.Same(t, err, exited.Err, "Exited has the error that Run returned")
	coExited := events[len(events)-3].(debugger.CoroutineExited)
	require.Same(t, err, coExited.Err)
	require.NotErrorIs(t, err, debugger.ErrTerminated)
}

// A consumer reacts to an event by calling the engine, from its handler: it reads
// the stop and continues, and nothing deadlocks.
func TestConsumerCallsTheEngineFromItsHandler(t *testing.T) {
	src := `
func main() {
	print("first")
	print("second")
}
`
	var s *dbgtest.Session
	var mu sync.Mutex
	var wheres []dbgtest.Where
	var failures []error
	handler := func(ev debugger.Event) {
		_, ok := ev.(debugger.Stopped)
		if !ok {
			return
		}
		err := s.Engine().WhileStopped(func(debugger.StopInfo) {
			fn, ip := s.VM().DebugCurrent()
			mu.Lock()
			wheres = append(wheres, dbgtest.WhereIs(fn, ip))
			mu.Unlock()
		})
		if err != nil {
			mu.Lock()
			failures = append(failures, err)
			mu.Unlock()
		}
		err = s.Engine().Continue()
		if err != nil {
			mu.Lock()
			failures = append(failures, err)
			mu.Unlock()
		}
	}
	s = dbgtest.New(t, src, dbgtest.WaitForStart(), dbgtest.NoRun(), dbgtest.WithEventHandler(handler))
	e := s.Engine()
	s.Run()

	engineExpectStarted(t, s)
	require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
	require.NoError(t, s.WaitExit())

	mu.Lock()
	defer mu.Unlock()
	require.Empty(t, failures)
	require.Len(t, wheres, 1)
	require.Equal(t, engineLineOf(t, src, `print("first")`), wheres[0].Line)
	require.Equal(t, "first\nsecond\n", s.Output())
	require.Equal(t, []debugger.Event{
		debugger.CoroutineStarted{ID: 1},
		debugger.Stopped{Reason: debugger.StopEntry, CoroutineID: 1},
		debugger.Continued{CoroutineID: 1},
		debugger.CoroutineExited{ID: 1},
		debugger.Exited{},
		debugger.Terminated{},
	}, s.Events())
}

// A consumer that does not keep up does not stall the VM: events queue, the
// program stops and continues and ends, and Run returns, while the handler is
// still stuck on the first event. Nothing is lost: when the consumer goes on, it
// gets every event, in order.
func TestSlowConsumerDoesNotStallTheVM(t *testing.T) {
	const cycles = 20

	release := make(chan struct{})
	var once sync.Once
	handler := func(debugger.Event) {
		once.Do(func() { <-release })
	}
	s := dbgtest.New(t, engineBusyProgram, dbgtest.NoRun(), dbgtest.WithEventHandler(handler))
	e := s.Engine()
	s.Run()

	// The handler is stuck on the first event from here on. The test drives the
	// program without events: a safepoint in the stop is the barrier that says the
	// pause has taken effect.
	s.WaitTicks(10)
	for range cycles {
		require.NoError(t, e.Pause())
		require.NoError(t, e.AtSafepoint(func() {}))
		require.Equal(t, debugger.StateStopped, e.State())
		require.NoError(t, e.Continue())
		s.WaitTicks(s.Ticks() + 10)
	}

	require.NoError(t, e.Terminate())
	require.ErrorIs(t, s.WaitRun(), debugger.ErrTerminated, "Run returned although nobody read the events")

	select {
	case <-e.Done():
		t.Fatalf("the engine says it is done, but the consumer has not seen Terminated")
	default:
	}
	require.Len(t, s.Events(), 1, "the handler is stuck on the first event")

	close(release)
	require.ErrorIs(t, s.WaitExit(), debugger.ErrTerminated)

	events := s.Events()
	engineCheckEventOrder(t, events)
	stops := 0
	for _, ev := range events {
		_, ok := ev.(debugger.Stopped)
		if ok {
			stops++
		}
	}
	require.Equal(t, cycles, stops)
}

// The engine works without a handler: nothing is queued and nothing is
// delivered, and Done is closed at the end of the run.
func TestEngineWithoutAHandler(t *testing.T) {
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: `
func main() {
	var i = 0
	while i < 1000 {
		i = i + 1
	}
}
`})
	m := vm.NewVM(prog)
	e, err := debugger.New(debugger.Config{VM: m, Program: prog, WaitForStart: true})
	require.NoError(t, err)

	var runErr error
	var wg sync.WaitGroup
	wg.Go(func() { runErr = m.Run(nil) })

	require.NoError(t, e.Start(debugger.StartOptions{}))
	<-e.Done()
	wg.Wait()
	require.NoError(t, runErr)
	require.Equal(t, debugger.StateExited, e.State())
	require.NoError(t, e.Wait())
}

// VM.Run can fail before any coroutine starts (more arguments than an operand stack
// holds): it still calls OnExit, and the engine ends as it does for any run, with
// no coroutine events and no gate.
func TestRunThatFailsBeforeStartingStillExits(t *testing.T) {
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: `func main() {}`})
	m := vm.NewVM(prog)

	var mu sync.Mutex
	var events []debugger.Event
	e, err := debugger.New(debugger.Config{
		VM:           m,
		Program:      prog,
		WaitForStart: true,
		OnEvent: func(ev debugger.Event) {
			mu.Lock()
			defer mu.Unlock()
			events = append(events, ev)
		},
	})
	require.NoError(t, err)

	runErr := m.Run(make([]vm.Value, 1<<20+1))
	require.ErrorIs(t, runErr, vm.ErrStackOverflow)
	require.NoError(t, e.Wait())

	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, []debugger.Event{debugger.Exited{Err: runErr}, debugger.Terminated{}}, events)
	require.Equal(t, debugger.StateExited, e.State())
}

// Wait is called from the handler would wait for itself: it fails.
func TestWaitFromTheHandlerFails(t *testing.T) {
	var s *dbgtest.Session
	var mu sync.Mutex
	var waitErr error
	handler := func(ev debugger.Event) {
		_, ok := ev.(debugger.Terminated)
		if !ok {
			return
		}
		err := s.Engine().Wait()
		mu.Lock()
		waitErr = err
		mu.Unlock()
	}
	s = dbgtest.New(t, `func main() {}`, dbgtest.NoRun(), dbgtest.WithEventHandler(handler))
	s.Run()
	require.NoError(t, s.WaitExit())

	mu.Lock()
	defer mu.Unlock()
	require.True(t, errors.Is(waitErr, debugger.ErrReentrant), "Wait from the handler returned %v", waitErr)
}

// The events have text that says what they are, for the failures of tests.
func TestEventStrings(t *testing.T) {
	require.Equal(t, "Stopped{pause co=3}", debugger.Stopped{Reason: debugger.StopPause, CoroutineID: 3}.String())
	require.Equal(t, "Stopped{entry co=1 idle}", debugger.Stopped{Reason: debugger.StopEntry, CoroutineID: 1, Idle: true}.String())
	require.Equal(t, "Continued{co=2}", debugger.Continued{CoroutineID: 2}.String())
	require.Equal(t, "CoroutineStarted{4}", debugger.CoroutineStarted{ID: 4}.String())
	require.Equal(t, "CoroutineExited{4 ok}", debugger.CoroutineExited{ID: 4}.String())
	require.Equal(t, "CoroutineExited{4 boom}",
		debugger.CoroutineExited{ID: 4, Err: errors.New("boom\nstack")}.String())
	require.Equal(t, "Exited{ok}", debugger.Exited{}.String())
	require.Equal(t, "Terminated{}", debugger.Terminated{}.String())

	require.Equal(t, debugger.StopInfo{Reason: debugger.StopPause, CoroutineID: 2, Idle: true},
		debugger.Stopped{Reason: debugger.StopPause, CoroutineID: 2, Idle: true}.Info())
}

func TestStopReasonStrings(t *testing.T) {
	for reason, want := range map[debugger.StopReason]string{
		debugger.StopEntry:                 "entry",
		debugger.StopPause:                 "pause",
		debugger.StopStep:                  "step",
		debugger.StopBreakpoint:            "breakpoint",
		debugger.StopFunctionBreakpoint:    "function breakpoint",
		debugger.StopInstructionBreakpoint: "instruction breakpoint",
		debugger.StopDataBreakpoint:        "data breakpoint",
		debugger.StopException:             "exception",
		debugger.StopReason(99):            "StopReason(99)",
	} {
		require.Equal(t, want, reason.String())
	}
}

func TestStateStrings(t *testing.T) {
	for state, want := range map[debugger.State]string{
		debugger.StateCreated:  "created",
		debugger.StateWaiting:  "waiting",
		debugger.StateRunning:  "running",
		debugger.StateStopping: "stopping",
		debugger.StateStopped:  "stopped",
		debugger.StateExited:   "exited",
		debugger.State(99):     "State(99)",
	} {
		require.Equal(t, want, state.String())
	}
}
