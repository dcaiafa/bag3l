package debugger_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The tests of the breakpoints drive programs through dbgtest, like those of the
// engine, and share its helpers (engine*). The helpers of this file and of the
// breakpoint tests start with bp.

// bpMustGet returns the breakpoint with the given id, which must exist.
func bpMustGet(t *testing.T, e *debugger.Engine, id debugger.BreakpointID) debugger.Breakpoint {
	t.Helper()
	bp, ok := e.Breakpoint(id)
	require.True(t, ok, "breakpoint %d", id)
	return bp
}

// bpExpectStopped expects the next event to be the Stopped of a breakpoint hit: the
// reason, the coroutine and the ids of the breakpoints that were hit, which are
// sorted.
func bpExpectStopped(
	t *testing.T,
	s *dbgtest.Session,
	reason debugger.StopReason,
	co uint32,
	ids ...debugger.BreakpointID,
) debugger.Stopped {
	t.Helper()
	stop := dbgtest.Expect[debugger.Stopped](s)
	require.Equal(t, debugger.Stopped{Reason: reason, CoroutineID: co, HitBreakpointIDs: ids}, stop)
	return stop
}

// bpPosOf returns the line and the column, both 1-based, of the first byte of text
// in src, which must occur in it once.
func bpPosOf(t *testing.T, src, text string) (line, col int) {
	t.Helper()
	require.Equal(t, 1, strings.Count(src, text), "%q must be in the program once", text)
	at := strings.Index(src, text)
	line = strings.Count(src[:at], "\n") + 1
	col = at - strings.LastIndex(src[:at], "\n")
	return line, col
}

// bpSetAt adds a source breakpoint, in the main file, on the line that has text,
// and returns it. It must verify.
func bpSetAt(t *testing.T, e *debugger.Engine, src, text string) debugger.Breakpoint {
	t.Helper()
	line := engineLineOf(t, src, text)
	bp, err := e.AddSourceBreakpoint(dbgtest.MainFile, line, 0)
	require.NoError(t, err)
	require.True(t, bp.Verified, "line %d (%q): %s", line, text, bp.Message)
	return bp
}

// bpContinue resumes the program, which is stopped, and consumes the Continued
// event.
func bpContinue(t *testing.T, s *dbgtest.Session) {
	t.Helper()
	require.NoError(t, s.Engine().Continue())
	dbgtest.Expect[debugger.Continued](s)
}

// bpSite is an instruction of a function.
type bpSite struct {
	fn *vm.Fn
	ip int
}

// bpSnapshot returns the bytecode of every function of the program, by function.
func bpSnapshot(prog *vm.Program) map[*vm.Fn][]vm.Instr {
	snap := map[*vm.Fn][]vm.Instr{}
	for _, pkg := range prog.Packages {
		for _, lit := range pkg.Fns() {
			snap[lit.Fn] = lit.Fn.Instrs()
		}
	}
	return snap
}

// bpRequireUntouched checks that no instruction of the program differs from the
// snapshot: nothing is patched.
func bpRequireUntouched(t *testing.T, snap map[*vm.Fn][]vm.Instr) {
	t.Helper()
	for fn, want := range snap {
		require.Equal(t, want, fn.Instrs(), "the code of %s is not as the compiler emitted it", fn.NameForTest())
	}
}

// bpPatched returns the sites that hold an OpBreak.
func bpPatched(prog *vm.Program) map[bpSite]bool {
	patched := map[bpSite]bool{}
	for _, pkg := range prog.Packages {
		for _, lit := range pkg.Fns() {
			for ip, in := range lit.Fn.Instrs() {
				if in.Op() == vm.OpBreak {
					patched[bpSite{lit.Fn, ip}] = true
				}
			}
		}
	}
	return patched
}

// bpSitesOf returns the sites that the given breakpoints are bound to.
func bpSitesOf(bps ...debugger.Breakpoint) map[bpSite]bool {
	sites := map[bpSite]bool{}
	for _, bp := range bps {
		for _, s := range bp.Sites {
			sites[bpSite{s.Fn, s.IP}] = true
		}
	}
	return sites
}
