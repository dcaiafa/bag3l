package debugger_test

import (
	"sync"
	"testing"
	"testing/synctest"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The stop at entry is at the first statement of the program, and the program
// goes on to its end when it is continued.
func TestStopAtEntryThenContinue(t *testing.T) {
	src := `
func main() {
	print("first")
	print("second")
}
`
	s := dbgtest.New(t, src, dbgtest.WaitForStart())
	e := s.Engine()

	engineExpectStarted(t, s)
	require.Equal(t, debugger.StateWaiting, e.State())
	require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))

	engineExpectStopped(t, s, debugger.StopEntry, 1, false)
	require.Equal(t, debugger.StateStopped, e.State())
	info, ok := e.CurrentStop()
	require.True(t, ok)
	require.Equal(t, debugger.StopInfo{Reason: debugger.StopEntry, CoroutineID: 1}, info)

	// The first statement of the program is the first print, in main: not ip 0 of
	// $main, which calls $init and then main.
	where := engineStoppedAt(t, s)
	require.True(t, where.Stmt, "the stop is at a statement start")
	require.Equal(t, "main", where.Func)
	require.Equal(t, dbgtest.MainFile, where.File)
	require.Equal(t, engineLineOf(t, src, `print("first")`), where.Line)
	require.Empty(t, s.Output(), "the program has not printed yet")

	require.NoError(t, e.Continue())
	require.Equal(t, debugger.Continued{CoroutineID: 1}, dbgtest.Expect[debugger.Continued](s))
	require.Equal(t, debugger.CoroutineExited{ID: 1}, dbgtest.Expect[debugger.CoroutineExited](s))
	require.NoError(t, s.ExpectExit())
	require.Equal(t, "first\nsecond\n", s.Output())
	require.Equal(t, debugger.StateExited, e.State())
	_, ok = e.CurrentStop()
	require.False(t, ok)
}

// The first statement the program executes can be before main: the initializer of
// a package-level variable runs first, in $init, and is where the entry stop is.
func TestStopAtEntryAtPackageInitializer(t *testing.T) {
	src := `
var greeting = "hi"

func main() {
	print(greeting)
}
`
	s := dbgtest.New(t, src, dbgtest.WaitForStart())
	e := s.Engine()

	engineExpectStarted(t, s)
	require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
	engineExpectStopped(t, s, debugger.StopEntry, 1, false)

	where := engineStoppedAt(t, s)
	require.True(t, where.Stmt)
	require.Equal(t, "$init", where.Func)
	require.Equal(t, dbgtest.MainFile, where.File)
	require.Equal(t, engineLineOf(t, src, `var greeting`), where.Line)
	require.Empty(t, s.Output())

	require.NoError(t, e.Continue())
	require.NoError(t, s.WaitExit())
	require.Equal(t, "hi\n", s.Output())
}

// A package that is imported initializes before the main package, and the entry
// stop is at its initializer: dependencies run as ordinary code, and are
// debuggable.
func TestStopAtEntryAtDependencyInitializer(t *testing.T) {
	mainSrc := `
import "//dep"

var local = 1

func main() {
	print(dep.get(), local)
}
`
	depSrc := `
var value = 40 + 2

func get() {
	return value
}
`
	s := dbgtest.NewFiles(t, map[string]string{
		dbgtest.MainFile: mainSrc,
		"dep/a.b3":       depSrc,
	}, dbgtest.WaitForStart())
	e := s.Engine()

	engineExpectStarted(t, s)
	require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
	engineExpectStopped(t, s, debugger.StopEntry, 1, false)

	where := engineStoppedAt(t, s)
	require.True(t, where.Stmt)
	require.Equal(t, "$init", where.Func)
	require.Equal(t, "dep/a.b3", where.File, "the dependency's initializer, not the main package's")
	require.Equal(t, engineLineOf(t, depSrc, `var value`), where.Line)
	require.Empty(t, s.Output())

	require.NoError(t, e.Continue())
	require.NoError(t, s.WaitExit())
	require.Equal(t, "42 1\n", s.Output())
}

// Without stop-at-entry, Start lets the program run to its end.
func TestStartWithoutStopOnEntryRunsToExit(t *testing.T) {
	s := dbgtest.New(t, `
func main() {
	print("ran")
}
`, dbgtest.WaitForStart())
	e := s.Engine()

	engineExpectStarted(t, s)
	require.NoError(t, e.Start(debugger.StartOptions{}))
	require.NoError(t, s.WaitExit())

	require.Equal(t, "ran\n", s.Output())
	engineCheckEventOrder(t, s.Events())
	for _, ev := range s.Events() {
		require.NotErrorIs(t, engineErrorOf(ev), debugger.ErrTerminated)
		_, stopped := ev.(debugger.Stopped)
		require.False(t, stopped, "no stop was asked for: %v", s.Events())
	}
}

// engineErrorOf returns the error an event carries, or nil.
func engineErrorOf(ev debugger.Event) error {
	switch ev := ev.(type) {
	case debugger.CoroutineExited:
		return ev.Err
	case debugger.Exited:
		return ev.Err
	default:
		return nil
	}
}

// With WaitForStart nothing runs before Start: the program is parked before its
// first instruction, in its main coroutine, with the first statement's side effect
// not yet made.
func TestWaitForStartRunsNothingBeforeStart(t *testing.T) {
	s := dbgtest.New(t, `
func main() {
	print("side effect")
}
`, dbgtest.WaitForStart())
	e := s.Engine()

	engineExpectStarted(t, s)
	require.Equal(t, debugger.StateWaiting, e.State())

	// The program is at the first instruction of $main, in coroutine 1: the stop is
	// inspectable like any other.
	var where dbgtest.Where
	var coroutines []vm.DebugCoroutineInfo
	err := e.AtSafepoint(func() {
		fn, ip := s.VM().DebugCurrent()
		where = dbgtest.WhereIs(fn, ip)
		for _, co := range s.VM().DebugCoroutines() {
			coroutines = append(coroutines, co.Info())
		}
	})
	require.NoError(t, err)
	require.Equal(t, "$main", where.Func)
	require.Equal(t, 0, where.IP)
	require.Len(t, coroutines, 1)
	require.Equal(t, uint32(1), coroutines[0].ID)
	require.Equal(t, vm.CoroutineRunning, coroutines[0].State)
	require.Equal(t, 1, coroutines[0].NumFrames)

	require.Empty(t, s.Output(), "nothing ran before Start")
	require.Equal(t, debugger.StateWaiting, e.State(), "a safepoint at the gate does not open it")
	require.Empty(t, s.Pending(), "and sends no event")

	require.NoError(t, e.Start(debugger.StartOptions{}))
	require.NoError(t, s.WaitExit())
	require.Equal(t, "side effect\n", s.Output())
}

// Start can be called before the VM runs: it is honored when the program starts,
// without a gate to wait at, and so is StopOnEntry.
func TestStartBeforeRun(t *testing.T) {
	src := `
func main() {
	print("hello")
}
`
	s := dbgtest.New(t, src, dbgtest.WaitForStart(), dbgtest.NoRun())
	e := s.Engine()
	require.Equal(t, debugger.StateCreated, e.State())

	require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
	require.Equal(t, debugger.StateCreated, e.State(), "the program has not started")
	s.Run()

	engineExpectStarted(t, s)
	engineExpectStopped(t, s, debugger.StopEntry, 1, false)
	where := engineStoppedAt(t, s)
	require.Equal(t, engineLineOf(t, src, `print("hello")`), where.Line)
	require.Empty(t, s.Output(), "WaitForStart did not make the program wait: Start came first")

	require.NoError(t, e.Continue())
	require.NoError(t, s.WaitExit())
	require.Equal(t, "hello\n", s.Output())
}

// Start twice is an error, and so is Start after the end.
func TestStartTwice(t *testing.T) {
	// The program runs until it is terminated, so that it has not ended when the
	// second Start comes.
	s := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart())
	e := s.Engine()

	engineExpectStarted(t, s)
	require.NoError(t, e.Start(debugger.StartOptions{}))
	require.ErrorIs(t, e.Start(debugger.StartOptions{}), debugger.ErrAlreadyStarted)
	require.ErrorIs(t, e.Start(debugger.StartOptions{StopOnEntry: true}), debugger.ErrAlreadyStarted)

	require.NoError(t, e.Terminate())
	require.Error(t, s.WaitExit())
	require.ErrorIs(t, e.Start(debugger.StartOptions{}), debugger.ErrExited)
}

// A program that runs without a gate accepts one Start, which changes nothing:
// StopOnEntry is ignored, since the program has started (spec 13.1). A second one
// is an error.
func TestStartOfARunningProgramIsIgnored(t *testing.T) {
	s := dbgtest.New(t, engineBusyProgram)
	e := s.Engine()

	engineExpectStarted(t, s)
	s.WaitTicks(10)
	require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
	require.ErrorIs(t, e.Start(debugger.StartOptions{}), debugger.ErrAlreadyStarted)

	// The program was not stopped: it goes on.
	ticks := s.Ticks()
	s.WaitTicks(ticks + 100)
	require.Equal(t, debugger.StateRunning, e.State())
	s.Close()
	require.Zero(t, engineCountStops(s.Events()), "events: %v", s.Events())
}

// The stop at entry satisfies a Pause that is made while the entry is pending:
// there is one stop, with the reason entry.
func TestPauseDuringEntrySearchIsSatisfiedByTheEntryStop(t *testing.T) {
	s := dbgtest.New(t, `
func main() {
	print("hello")
}
`, dbgtest.WaitForStart())
	e := s.Engine()

	engineExpectStarted(t, s)
	require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))

	// Whether Pause finds the program still looking for its first statement or
	// stopped there already, it succeeds, and there is one stop and its reason is
	// the entry.
	require.NoError(t, e.Pause())
	engineExpectStopped(t, s, debugger.StopEntry, 1, false)
	require.NoError(t, e.Continue())
	require.NoError(t, s.WaitExit())
	require.Equal(t, "hello\n", s.Output())

	require.Equal(t, 1, engineCountStops(s.Events()), "events: %v", s.Events())
}

// engineHoldFirstTrap is the debugger of a VM that wraps the engine and holds the
// program at its first trap, before the engine's OnTrap has seen it: with the entry
// pending, that is a few instructions before the first statement, and the test has
// the program there for as long as it wants. Every other hook is the engine's.
type engineHoldFirstTrap struct {
	*debugger.Engine
	once    sync.Once
	reached chan struct{}
	release chan struct{}
}

var _ vm.Debugger = (*engineHoldFirstTrap)(nil)

func (h *engineHoldFirstTrap) OnTrap(m *vm.VM) {
	h.once.Do(func() {
		close(h.reached)
		<-h.release
	})
	h.Engine.OnTrap(m)
}

// A Pause does nothing while the entry stop is pending, also when the engine is
// Stopping: the first stop of the program is the entry, and not a stop for the
// pause at an instruction before the first statement, which has no source position.
// The scenario is built on purpose: the program is held at its first instruction, a
// safepoint is asked for there, and its function, which runs in the stop that
// serves it, calls Pause.
func TestPauseDuringASafepointBeforeTheEntryStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := `
func main() {
	print("hello")
}
`
		s := dbgtest.New(t, src, dbgtest.NoRun())
		e := s.Engine()
		h := &engineHoldFirstTrap{Engine: e, reached: make(chan struct{}), release: make(chan struct{})}
		s.VM().SetDebugger(h)

		require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
		s.Run()
		<-h.reached // The program is at its first instruction, the engine is Running.

		var wg sync.WaitGroup
		var safepointErr, pauseErr error
		var stateInFn debugger.State
		wg.Go(func() {
			safepointErr = e.AtSafepoint(func() {
				stateInFn = e.State()
				pauseErr = e.Pause()
			})
		})
		synctest.Wait() // The safepoint is asked for, and waits for the world to stop.
		require.Equal(t, debugger.StateStopping, e.State())

		close(h.release)
		wg.Wait()
		require.NoError(t, safepointErr)
		require.Equal(t, debugger.StateStopping, stateInFn, "the function ran in the stop of the safepoint")
		require.NoError(t, pauseErr)

		engineExpectStarted(t, s)
		engineExpectStopped(t, s, debugger.StopEntry, 1, false)
		where := engineStoppedAt(t, s)
		require.True(t, where.Stmt, "the stop is at a statement start")
		require.Equal(t, engineLineOf(t, src, `print("hello")`), where.Line)

		require.NoError(t, e.Continue())
		dbgtest.Expect[debugger.Continued](s)
		require.NoError(t, s.WaitExit())
		require.Equal(t, "hello\n", s.Output())
		require.Equal(t, 1, engineCountStops(s.Events()), "the pause made no stop of its own: %v", s.Events())
	})
}
