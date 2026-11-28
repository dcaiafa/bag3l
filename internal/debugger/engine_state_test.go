package debugger_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// New checks its configuration, and attaches the engine to the VM.
func TestNewValidatesTheConfig(t *testing.T) {
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: `func main() {}`})
	m := vm.NewVM(prog)

	_, err := debugger.New(debugger.Config{Program: prog})
	require.ErrorIs(t, err, debugger.ErrInvalidConfig)
	_, err = debugger.New(debugger.Config{VM: m})
	require.ErrorIs(t, err, debugger.ErrInvalidConfig)

	e, err := debugger.New(debugger.Config{VM: m, Program: prog})
	require.NoError(t, err)
	require.Equal(t, debugger.StateCreated, e.State())
	require.Same(t, prog, e.Program())

	// The engine is the VM's debugger: running the VM calls its hooks.
	require.NoError(t, m.Run(nil))
	require.Equal(t, debugger.StateExited, e.State())
}

// The wrappers the engine uses to hold the scheduler: a VM that nothing runs on is
// idle at once, holds nest and share the channel, and a release without a hold is
// a bug that panics.
func TestVMHoldAndRelease(t *testing.T) {
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: `func main() {}`})
	m := vm.NewVM(prog)

	idle := m.DebugHold()
	select {
	case <-idle:
	default:
		t.Fatalf("the world is idle when nothing runs: the channel must be closed")
	}

	nested := m.DebugHold()
	require.Equal(t, idle, nested, "a nested hold shares the channel of the first")
	m.DebugRelease()
	m.DebugRelease()
	require.PanicsWithValue(t, "fiber: Release without Hold", m.DebugRelease)

	// A hold that was released does not carry over: the next one is a new channel.
	again := m.DebugHold()
	require.NotEqual(t, idle, again)
	m.DebugRelease()
}

// Continue is valid only when the program is stopped, and says what is wrong
// otherwise: it has not started, it is not stopped, it has exited.
func TestContinueByState(t *testing.T) {
	t.Run("created", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.NoRun())
		require.ErrorIs(t, s.Engine().Continue(), debugger.ErrNotStarted)
	})

	t.Run("waiting", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart())
		engineExpectStarted(t, s)
		require.ErrorIs(t, s.Engine().Continue(), debugger.ErrNotStarted)
		require.Equal(t, debugger.StateWaiting, s.Engine().State(), "it did not open the gate")
	})

	t.Run("running", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram)
		engineExpectStarted(t, s)
		s.WaitTicks(10)
		require.ErrorIs(t, s.Engine().Continue(), debugger.ErrNotStopped)
	})

	t.Run("stopped twice", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart())
		e := s.Engine()
		engineExpectStarted(t, s)
		require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
		engineExpectStopped(t, s, debugger.StopEntry, 1, false)

		require.NoError(t, e.Continue())
		require.ErrorIs(t, e.Continue(), debugger.ErrNotStopped, "the program is running again")
	})

	t.Run("exited", func(t *testing.T) {
		s := dbgtest.New(t, `func main() {}`)
		require.NoError(t, s.WaitExit())
		require.ErrorIs(t, s.Engine().Continue(), debugger.ErrExited)
	})
}

// The engine goes through its states in order, and State reports each.
func TestStateLifecycle(t *testing.T) {
	s := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart(), dbgtest.NoRun())
	e := s.Engine()
	require.Equal(t, debugger.StateCreated, e.State())

	s.Run()
	engineExpectStarted(t, s)
	require.Equal(t, debugger.StateWaiting, e.State())

	require.NoError(t, e.Start(debugger.StartOptions{}))
	require.Equal(t, debugger.StateRunning, e.State())

	s.WaitTicks(10)
	require.NoError(t, e.Pause())
	engineExpectStopped(t, s, debugger.StopPause, 1, false)
	require.Equal(t, debugger.StateStopped, e.State())

	require.NoError(t, e.Continue())
	require.Equal(t, debugger.StateRunning, e.State())
	dbgtest.Expect[debugger.Continued](s)

	require.NoError(t, e.Terminate())
	require.ErrorIs(t, s.WaitExit(), debugger.ErrTerminated)
	require.Equal(t, debugger.StateExited, e.State())
}

// engineFirstStmtIP returns the ip of the first statement start of fn.
func engineFirstStmtIP(t *testing.T, fn *vm.Fn) int {
	t.Helper()
	for _, loc := range fn.Locations() {
		if loc.Stmt {
			return loc.IP
		}
	}
	require.Fail(t, "the function has no statement")
	return 0
}

// OnBreak consults the table of patched sites, and fails loudly for a site it
// does not know: an OpBreak that the engine did not patch is a bug, and running
// anything else than the original instruction would be worse.
func TestOnBreakOfAnUnknownSitePanics(t *testing.T) {
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: `func main() {}`})
	m := vm.NewVM(prog)
	e, err := debugger.New(debugger.Config{VM: m, Program: prog})
	require.NoError(t, err)
	require.Zero(t, e.PatchedSitesForTest())

	defer func() {
		r := recover()
		require.NotNil(t, r, "OnBreak must panic for a site that is not patched")
		msg, ok := r.(string)
		require.True(t, ok, "%T", r)
		require.Contains(t, msg, "OnBreak")
		require.Contains(t, msg, "not a site the engine patched")
	}()
	e.OnBreak(m)
}

// A site that the engine patched is executed as the original instruction when the
// interpreter reaches it, and the program is not changed by it. At the site where
// the program had stopped before the instruction, the skip-once mark is what
// marks the break that follows the resume. (The sites are patched by instruction
// breakpoints.)
func TestPatchedSiteRunsTheOriginalInstruction(t *testing.T) {
	src := `
func main() {
	print("one")
	print("two")
}
`
	t.Run("at the site of the stop", func(t *testing.T) {
		s := dbgtest.New(t, src, dbgtest.WaitForStart())
		e := s.Engine()
		main := s.FnNamed("main")
		ip := engineFirstStmtIP(t, main)
		addr, err := e.Index().Addr(main, ip)
		require.NoError(t, err)

		engineExpectStarted(t, s)
		bp, err := e.AddInstructionBreakpoint(addr)
		require.NoError(t, err)
		require.True(t, bp.Verified, bp.Message)
		require.Equal(t, 1, e.PatchedSitesForTest())
		require.Equal(t, vm.OpBreak, main.Instrs()[ip].Op())

		// A second breakpoint at the site shares the one patch.
		second, err := e.AddInstructionBreakpoint(addr)
		require.NoError(t, err)
		require.Equal(t, 1, e.PatchedSitesForTest())

		// The entry stop is before the instruction that holds the OpBreak. When the
		// program resumes, the interpreter fetches the OpBreak and calls OnBreak for
		// the same ip: the mark is for that, and the breakpoints are not hit.
		require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
		engineExpectStopped(t, s, debugger.StopEntry, 1, false)
		where := engineStoppedAt(t, s)
		require.Equal(t, ip, where.IP)
		require.Zero(t, e.SkipsConsumedForTest())

		require.NoError(t, e.Continue())
		require.NoError(t, s.WaitExit())
		require.Equal(t, "one\ntwo\n", s.Output())
		require.Equal(t, int64(1), e.SkipsConsumedForTest())
		for _, id := range []debugger.BreakpointID{bp.ID, second.ID} {
			got, ok := e.Breakpoint(id)
			require.True(t, ok)
			require.Zero(t, got.HitCount, "the entry stop was the report: breakpoint %d was not hit", id)
		}

		// The program has exited: the engine put every instruction back, and the
		// breakpoints are still in the table.
		require.Zero(t, e.PatchedSitesForTest())
		require.NotEqual(t, vm.OpBreak, main.Instrs()[ip].Op())
		require.NoError(t, e.DeleteBreakpoints(bp.ID, second.ID))
		require.ErrorIs(t, e.DeleteBreakpoints(bp.ID), debugger.ErrNoSuchBreakpoint)
	})

	t.Run("at another site", func(t *testing.T) {
		s := dbgtest.New(t, src, dbgtest.NoRun())
		e := s.Engine()
		main := s.FnNamed("main")

		// The second statement. Nothing stopped there, so there is no mark.
		var ip int
		seen := 0
		for _, loc := range main.Locations() {
			if loc.Stmt {
				seen++
				if seen == 2 {
					ip = loc.IP
				}
			}
		}
		require.NotZero(t, ip)
		addr, err := e.Index().Addr(main, ip)
		require.NoError(t, err)
		bp, err := e.AddInstructionBreakpoint(addr)
		require.NoError(t, err, "a safepoint before the program runs")
		require.True(t, bp.Verified, bp.Message)

		s.Run()
		engineExpectStarted(t, s)
		bpExpectStopped(t, s, debugger.StopInstructionBreakpoint, 1, bp.ID)
		require.Equal(t, "one\n", s.Output(), "stopped before the second statement")
		require.NoError(t, e.Continue())
		require.NoError(t, s.WaitExit())
		require.Equal(t, "one\ntwo\n", s.Output(), "the program ran as if there were no patch")
		require.Zero(t, e.SkipsConsumedForTest(), "the stop was OnBreak's own: there is no mark")
		require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)
		require.False(t, strings.Contains(main.Instrs()[ip].Op().String(), "Break"))
		require.NoError(t, e.DeleteBreakpoints(bp.ID), "a safepoint after the program exited")
	})
}
