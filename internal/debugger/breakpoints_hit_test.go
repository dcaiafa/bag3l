package debugger_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// bpStart creates a session whose program waits at the start gate, which is where
// the tests set the breakpoints, and consumes the CoroutineStarted of the main
// coroutine. A test opens the gate with Start.
func bpStart(t *testing.T, src string, opts ...dbgtest.Option) *dbgtest.Session {
	t.Helper()
	opts = append([]dbgtest.Option{dbgtest.WaitForStart()}, opts...)
	s := dbgtest.New(t, src, opts...)
	engineExpectStarted(t, s)
	return s
}

// bpRun opens the start gate and lets the program run.
func bpRun(t *testing.T, s *dbgtest.Session) {
	t.Helper()
	require.NoError(t, s.Engine().Start(debugger.StartOptions{}))
}

// A source breakpoint in a function stops the program before the statement, and
// reports it: the reason, the coroutine, the id. The statement has not run, and the
// program goes on to its end when it is continued.
func TestBreakpointOnALineInAFunction(t *testing.T) {
	src := `
func add(a, b) {
	var sum = a + b
	return sum
}

func main() {
	print("before")
	print(add(1, 2))
	print("after")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	line := engineLineOf(t, src, "var sum = a + b")

	bp := bpSetAt(t, e, src, "var sum = a + b")
	require.Equal(t, debugger.BreakpointID(1), bp.ID)
	require.Equal(t, debugger.BreakpointSource, bp.Kind)
	require.True(t, bp.Enabled)
	require.Zero(t, bp.HitCount)
	require.Empty(t, bp.Message)
	require.Equal(t, dbgtest.MainFile, bp.ReqFile)
	require.Equal(t, line, bp.ReqLine)
	require.Equal(t, dbgtest.MainFile, bp.File)
	require.Equal(t, line, bp.Line)
	require.Equal(t, 2, bp.Col, "after the tab")
	require.Equal(t, "main.add", bp.Func)
	require.Len(t, bp.Sites, 1)
	require.Equal(t, bp.Sites[0].Addr, bp.Addr)
	require.Same(t, s.FnNamed("add"), bp.Sites[0].Fn)
	require.Equal(t, 1, e.PatchedSitesForTest())

	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)

	where := engineStoppedAt(t, s)
	require.Equal(t, "add", where.Func)
	require.Equal(t, line, where.Line)
	require.True(t, where.Stmt)
	require.Equal(t, "before\n", s.Output(), "the statement has not run")
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)

	info, ok := e.CurrentStop()
	require.True(t, ok)
	require.Equal(t, debugger.StopInfo{
		Reason:           debugger.StopBreakpoint,
		CoroutineID:      1,
		HitBreakpointIDs: []debugger.BreakpointID{bp.ID},
	}, info)

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "before\n3\nafter\n", s.Output())
	require.Equal(t, 1, engineCountStops(s.Events()), "events: %v", s.Events())
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)
}

// A breakpoint in a loop stops at every iteration, and the hit count says how many.
// Resuming from a stop does not hit the breakpoint again at once: the program
// executes the statement and goes round to the next iteration.
func TestBreakpointInALoopCountsEveryHit(t *testing.T) {
	src := `
import "dbg"

func main() {
	var i = 0
	while i < 5 {
		dbg.tick()
		i = i + 1
	}
	print("done")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp := bpSetAt(t, e, src, "dbg.tick()")
	bpRun(t, s)

	for k := 1; k <= 5; k++ {
		bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
		require.Equal(t, int64(k-1), s.Ticks(), "stop %d is before the statement of the iteration", k)
		require.Equal(t, k, bpMustGet(t, e, bp.ID).HitCount)
		bpContinue(t, s)
	}
	require.NoError(t, s.WaitExit())
	require.Equal(t, int64(5), s.Ticks())
	require.Equal(t, "done\n", s.Output())
	require.Equal(t, 5, bpMustGet(t, e, bp.ID).HitCount)
	require.Equal(t, 5, engineCountStops(s.Events()), "events: %v", s.Events())
}

// The header of a `for` is a statement start at two instructions, where the loop is
// entered and where it goes for the next element, so a breakpoint on it is patched at
// both and stops N+1 times for N elements. One stop is one hit, whichever of the two
// sites it is at.
func TestBreakpointOnAForHeaderIsPatchedAtBothSites(t *testing.T) {
	src := `
func main() {
	var xs = [10, 20, 30]
	for x in xs {
		print(x)
	}
}
`
	s := bpStart(t, src)
	e := s.Engine()
	main := s.FnNamed("main")
	bp := bpSetAt(t, e, src, "for x in xs {")

	require.Len(t, bp.Sites, 2, "the entry of the loop and the next element")
	require.Equal(t, 2, e.PatchedSitesForTest())
	require.Equal(t, "main.main", bp.Func)
	require.Equal(t, bp.Sites[0].Addr, bp.Addr, "the address of the first site")
	for _, site := range bp.Sites {
		require.Same(t, main, site.Fn)
		w := dbgtest.WhereIs(main, site.IP)
		require.True(t, w.Stmt, "site %d is a statement start", site.IP)
		require.Equal(t, bp.Line, w.Line)
		require.Equal(t, vm.OpBreak, main.Instrs()[site.IP].Op())
	}
	require.Less(t, bp.Sites[0].IP, bp.Sites[1].IP)

	bpRun(t, s)
	wants := []string{"", "10\n", "10\n20\n", "10\n20\n30\n"}
	for k, want := range wants {
		bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
		require.Equal(t, want, s.Output(), "stop %d", k+1)
		require.Equal(t, k+1, bpMustGet(t, e, bp.ID).HitCount, "one stop is one hit, at either site")
		bpContinue(t, s)
	}
	require.NoError(t, s.WaitExit())
	require.Equal(t, 4, engineCountStops(s.Events()), "N+1 stops for N elements: %v", s.Events())
}

// An inline breakpoint: a column inside a lambda binds to its body, and the column of
// the statement to the statement. Both on one line are two breakpoints at two sites.
func TestBreakpointInALambdaByColumn(t *testing.T) {
	src := `
func main() {
	var xs = [1, 2, 3, 4]
	xs | filter(func(x) { return x > 2 }) | print_iter
}
`
	s := bpStart(t, src)
	e := s.Engine()
	line, colBody := bpPosOf(t, src, "return x > 2")

	got, err := e.SetSourceBreakpoints(dbgtest.MainFile, []debugger.SourceBreakpointRequest{
		{Line: line},
		{Line: line, Col: colBody},
	})
	require.NoError(t, err)
	require.Len(t, got, 2)
	outer, inner := got[0], got[1]
	require.True(t, outer.Verified, outer.Message)
	require.True(t, inner.Verified, inner.Message)
	require.Equal(t, []debugger.BreakpointID{1, 2}, []debugger.BreakpointID{outer.ID, inner.ID})

	require.Equal(t, line, outer.Line)
	require.Equal(t, line, inner.Line)
	require.Equal(t, "main.main", outer.Func)
	require.Equal(t, "main.$anon", inner.Func, "the body of the lambda")
	require.Equal(t, colBody, inner.Col)
	require.Less(t, outer.Col, inner.Col)
	require.Equal(t, 2, e.PatchedSitesForTest(), "two sites on one line")

	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, outer.ID)
	require.Equal(t, "main", engineStoppedAt(t, s).Func)
	require.Empty(t, s.Output())
	bpContinue(t, s)

	for k := 1; k <= 4; k++ {
		bpExpectStopped(t, s, debugger.StopBreakpoint, 1, inner.ID)
		where := engineStoppedAt(t, s)
		require.Equal(t, "$anon", where.Func, "the lambda, called once for each element")
		require.Equal(t, line, where.Line)
		bpContinue(t, s)
	}
	require.NoError(t, s.WaitExit())
	require.Equal(t, "3\n4\n", s.Output())
	require.Equal(t, 1, bpMustGet(t, e, outer.ID).HitCount)
	require.Equal(t, 4, bpMustGet(t, e, inner.ID).HitCount)
}

// A breakpoint in the body of a generator is hit at every resume, in the body: a
// function of its own that runs on top of the frame of the loop that resumes it.
func TestBreakpointInAGeneratorBody(t *testing.T) {
	src := `
func gen(n) {
	for i in range(n) {
		yield i * 10
	}
}

func main() {
	for v in gen(3) {
		print(v)
	}
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp := bpSetAt(t, e, src, "yield i * 10")
	require.Equal(t, "main.$anon", bp.Func, "the body of the generator, not the function that creates it")

	bpRun(t, s)
	wants := []string{"", "0\n", "0\n10\n"}
	for k, want := range wants {
		bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
		where := engineStoppedAt(t, s)
		require.Equal(t, "$anon", where.Func, "stop %d", k+1)
		require.True(t, where.Stmt)
		require.Equal(t, want, s.Output(), "stop %d", k+1)
		bpContinue(t, s)
	}
	require.NoError(t, s.WaitExit())
	require.Equal(t, "0\n10\n20\n", s.Output())
	require.Equal(t, 3, bpMustGet(t, e, bp.ID).HitCount)
}

// A breakpoint hit in a coroutine other than the main one is reported with that
// coroutine's id, and stops the whole program: the starter, which was handing over,
// does not go on.
func TestBreakpointInASecondCoroutine(t *testing.T) {
	src := `
import "co"

func worker() {
	print("in worker")
}

func main() {
	co.start(worker)
	print("in main")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp := bpSetAt(t, e, src, `print("in worker")`)
	bpRun(t, s)

	started := dbgtest.Expect[debugger.CoroutineStarted](s)
	require.NotEqual(t, uint32(1), started.ID)
	bpExpectStopped(t, s, debugger.StopBreakpoint, started.ID, bp.ID)
	require.Equal(t, "worker", engineStoppedAt(t, s).Func)
	require.Empty(t, s.Output(), "main did not go on")

	var inCurrent uint32
	require.NoError(t, e.WhileStopped(func(debugger.StopInfo) {
		co, ok := s.VM().DebugCurrentCoroutine()
		if ok {
			inCurrent = co.ID()
		}
	}))
	require.Equal(t, started.ID, inCurrent, "the hook is on the worker's fiber")

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "in worker\nin main\n", s.Output())
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)
}

// bpParams reads the first n parameters of the innermost frame of the coroutine
// that the program is stopped in.
func bpParams(t *testing.T, s *dbgtest.Session, n int) []vm.Value {
	t.Helper()
	vals := make([]vm.Value, n)
	err := s.Engine().WhileStopped(func(debugger.StopInfo) {
		frame, err := engineTopFrame(s.VM())
		if err != nil {
			t.Errorf("frame: %v", err)
			return
		}
		for i := range n {
			vals[i], err = frame.Var(vm.VarOrigin{Kind: vm.OriginParam, Index: i})
			if err != nil {
				t.Errorf("parameter %d: %v", i, err)
			}
		}
	})
	require.NoError(t, err)
	return vals
}

// A function breakpoint stops after the prologue: the parameters that the caller left
// out are padded, and a parameter that a closure captures is boxed, so all of them
// can be read.
func TestFunctionBreakpointStopsAfterTheParametersArePadded(t *testing.T) {
	src := `
func f(a, b, c) {
	var g = func() { return a }
	print(a, b, c, g())
}

func main() {
	f(1)
}
`
	s := bpStart(t, src)
	e := s.Engine()
	results, err := e.SetFunctionBreakpoints([]string{"f"})
	require.NoError(t, err)
	require.Len(t, results, 1)
	bp := results[0]
	require.True(t, bp.Verified, bp.Message)
	require.Equal(t, debugger.BreakpointFunction, bp.Kind)
	require.Equal(t, "f", bp.ReqFunc)
	require.Equal(t, "main.f", bp.Func)
	require.Equal(t, engineLineOf(t, src, "var g = func() { return a }"), bp.Line, "the first statement of f")

	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopFunctionBreakpoint, 1, bp.ID)
	where := engineStoppedAt(t, s)
	require.Equal(t, "f", where.Func)
	require.True(t, where.Stmt)
	require.Equal(t, bp.Line, where.Line)

	params := bpParams(t, s, 3)
	require.Equal(t, "1", params[0].String(), "a, which is lifted into a box")
	require.Nil(t, params[1], "b was not passed: it is nil")
	require.Nil(t, params[2], "c was not passed: it is nil")
	require.Empty(t, s.Output())

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "1 <nil> <nil> 1\n", s.Output())
}

// A function breakpoint on a generator is on the call, the outer function that makes
// the iterator, and not on the body, which runs at every resume: it stops once.
func TestFunctionBreakpointOnAGeneratorStopsOnceAtTheCall(t *testing.T) {
	src := `
func gen(n) {
	for i in range(n) {
		yield i
	}
}

func main() {
	for v in gen(3) {
		print(v)
	}
}
`
	s := bpStart(t, src)
	e := s.Engine()
	results, err := e.SetFunctionBreakpoints([]string{"gen"})
	require.NoError(t, err)
	bp := results[0]
	require.True(t, bp.Verified, bp.Message)
	require.Equal(t, "main.gen", bp.Func, "the outer function")

	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopFunctionBreakpoint, 1, bp.ID)
	require.Equal(t, "gen", engineStoppedAt(t, s).Func)
	require.Equal(t, "3", bpParams(t, s, 1)[0].String(), "n")
	require.Empty(t, s.Output(), "the body has not run")

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "0\n1\n2\n", s.Output())
	require.Equal(t, 1, engineCountStops(s.Events()), "once, not at every resume: %v", s.Events())
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)
}

// bpCallIPs returns the ips of the OpCall instructions of fn, in order.
func bpCallIPs(fn *vm.Fn) []int {
	var ips []int
	for ip, in := range fn.Instrs() {
		if in.Op() == vm.OpCall {
			ips = append(ips, ip)
		}
	}
	return ips
}

// An instruction breakpoint stops before the instruction: the stop is at exactly the
// function and ip that were asked for, and the instruction has not run, which its
// side effect shows.
func TestInstructionBreakpointStopsBeforeTheInstruction(t *testing.T) {
	src := `
func main() {
	print("one")
	print("two")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	main := s.FnNamed("main")
	calls := bpCallIPs(main)
	require.Len(t, calls, 2)
	ip := calls[1] // The call of the second print.
	addr, err := e.Index().Addr(main, ip)
	require.NoError(t, err)

	results, err := e.SetInstructionBreakpoints([]uint64{addr})
	require.NoError(t, err)
	bp := results[0]
	require.True(t, bp.Verified, bp.Message)
	require.Equal(t, debugger.BreakpointInstruction, bp.Kind)
	require.Equal(t, addr, bp.ReqAddr)
	require.Equal(t, addr, bp.Addr)
	require.Equal(t, "main.main", bp.Func)
	require.Equal(t, engineLineOf(t, src, `print("two")`), bp.Line, "the position that covers the instruction")
	require.Zero(t, bp.Col, "only a statement start has a column")
	require.Equal(t, []debugger.BreakpointSite{{Fn: main, IP: ip, Addr: addr}}, bp.Sites)

	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopInstructionBreakpoint, 1, bp.ID)
	var fn *vm.Fn
	var stoppedIP int
	require.NoError(t, e.WhileStopped(func(debugger.StopInfo) {
		fn, stoppedIP = s.VM().DebugCurrent()
	}))
	require.Same(t, main, fn)
	require.Equal(t, ip, stoppedIP, "the stop is at the instruction that was asked for")
	require.Equal(t, "one\n", s.Output(), "the instruction has not executed")

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "one\ntwo\n", s.Output())
}

// A disabled breakpoint is not hit and costs nothing: its site is not patched. It
// keeps its hit count, and enabling it patches the site again and makes it stop.
func TestDisableAndEnableABreakpoint(t *testing.T) {
	src := `
import "dbg"

func main() {
	while true {
		dbg.tick()
	}
}
`
	s := bpStart(t, src)
	e := s.Engine()
	main := s.FnNamed("main")
	snap := bpSnapshot(s.Program())
	bp := bpSetAt(t, e, src, "dbg.tick()")
	site := bp.Sites[0]
	bpRun(t, s)

	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)
	require.Equal(t, vm.OpBreak, main.Instrs()[site.IP].Op())

	require.NoError(t, e.SetBreakpointEnabled(bp.ID, false))
	got := bpMustGet(t, e, bp.ID)
	require.False(t, got.Enabled)
	require.True(t, got.Verified, "disabled is not unbound")
	require.Equal(t, bp.Sites, got.Sites)
	require.Zero(t, e.PatchedSitesForTest(), "a disabled breakpoint costs nothing")
	bpRequireUntouched(t, snap)
	_, patched := e.OriginalInstr(main, site.IP)
	require.False(t, patched)

	// The program runs, and passes the site many times without stopping.
	bpContinue(t, s)
	s.WaitTicks(s.Ticks() + 200)
	require.Equal(t, debugger.StateRunning, e.State())
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount, "not counted while disabled")
	require.Equal(t, 1, engineCountStops(s.Events()), "events: %v", s.Events())

	// Enabled while the program runs, in a safepoint, it is patched and hit.
	require.NoError(t, e.SetBreakpointEnabled(bp.ID, true))
	require.True(t, bpMustGet(t, e, bp.ID).Enabled)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Equal(t, 2, bpMustGet(t, e, bp.ID).HitCount)
	require.Equal(t, 1, e.PatchedSitesForTest())
	orig, patched := e.OriginalInstr(main, site.IP)
	require.True(t, patched)
	require.Equal(t, snap[main][site.IP], orig)

	// Changing it to what it is, is not an error and changes nothing.
	require.NoError(t, e.SetBreakpointEnabled(bp.ID, true))
	require.Equal(t, 1, e.PatchedSitesForTest())
}

// Several breakpoints at one site are one stop with all their ids, and each counts
// the hit. They share one patch: it stays while one of them is enabled, and the
// instruction is put back when the last goes. The reason is that of the most
// specific: a source breakpoint, then a function breakpoint, then an instruction
// breakpoint.
func TestSeveralBreakpointsAtOneSite(t *testing.T) {
	src := `
import "dbg"

func run() {
	dbg.tick()
}

func main() {
	var i = 0
	while i < 5 {
		run()
		i = i + 1
	}
}
`
	s := bpStart(t, src)
	e := s.Engine()
	run := s.FnNamed("run")
	snap := bpSnapshot(s.Program())

	source := bpSetAt(t, e, src, "dbg.tick()")
	funcs, err := e.SetFunctionBreakpoints([]string{"run"})
	require.NoError(t, err)
	function := funcs[0]
	require.True(t, function.Verified, function.Message)
	instrs, err := e.SetInstructionBreakpoints([]uint64{source.Addr})
	require.NoError(t, err)
	instr := instrs[0]
	require.True(t, instr.Verified, instr.Message)

	require.Equal(t, []debugger.BreakpointID{1, 2, 3},
		[]debugger.BreakpointID{source.ID, function.ID, instr.ID})
	require.Equal(t, source.Sites, function.Sites, "the entry of run is its first statement")
	require.Equal(t, source.Sites, instr.Sites)
	require.Equal(t, 1, e.PatchedSitesForTest(), "one patch for the three")
	site := source.Sites[0]
	require.Equal(t, vm.OpBreak, run.Instrs()[site.IP].Op())

	bpRun(t, s)
	all := []debugger.BreakpointID{source.ID, function.ID, instr.ID}
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, all...)
	for _, id := range all {
		require.Equal(t, 1, bpMustGet(t, e, id).HitCount, "breakpoint %d", id)
	}

	// Without the source breakpoint, the function breakpoint gives the reason.
	require.NoError(t, e.DeleteBreakpoints(source.ID))
	require.Equal(t, 1, e.PatchedSitesForTest(), "the patch stays")
	require.Equal(t, vm.OpBreak, run.Instrs()[site.IP].Op())
	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopFunctionBreakpoint, 1, function.ID, instr.ID)
	require.Equal(t, 2, bpMustGet(t, e, function.ID).HitCount)

	// Then the instruction breakpoint alone.
	require.NoError(t, e.DeleteBreakpoints(function.ID))
	require.Equal(t, 1, e.PatchedSitesForTest(), "the patch stays")
	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopInstructionBreakpoint, 1, instr.ID)
	require.Equal(t, 3, bpMustGet(t, e, instr.ID).HitCount)

	// The last one takes the patch with it.
	require.NoError(t, e.DeleteBreakpoints(instr.ID))
	require.Zero(t, e.PatchedSitesForTest())
	bpRequireUntouched(t, snap)
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, int64(5), s.Ticks())
	require.Equal(t, 3, engineCountStops(s.Events()), "events: %v", s.Events())
}

// Two requests for the same line are two breakpoints, two ids, with one stop for both.
func TestTwoRequestsForOneLineAreTwoBreakpoints(t *testing.T) {
	src := `
func main() {
	print("a")
	print("b")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	line := engineLineOf(t, src, `print("a")`)

	got, err := e.SetSourceBreakpoints(dbgtest.MainFile, []debugger.SourceBreakpointRequest{
		{Line: line}, {Line: line},
	})
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, []debugger.BreakpointID{1, 2}, []debugger.BreakpointID{got[0].ID, got[1].ID})
	require.Equal(t, got[0].Sites, got[1].Sites)
	require.Equal(t, 1, e.PatchedSitesForTest())

	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, 1, 2)
	require.Equal(t, 1, bpMustGet(t, e, 1).HitCount)
	require.Equal(t, 1, bpMustGet(t, e, 2).HitCount)

	// Deleting one keeps the patch; deleting both restores the instruction.
	require.NoError(t, e.DeleteBreakpoints(1))
	require.Equal(t, 1, e.PatchedSitesForTest())
	require.NoError(t, e.DeleteBreakpoints(2))
	require.Zero(t, e.PatchedSitesForTest())
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "a\nb\n", s.Output())
	require.Equal(t, 1, engineCountStops(s.Events()))
}

// The first statement of the program with a breakpoint on it, and stop-at-entry: there
// is one stop. OnTrap sees the instruction first and the stop is the entry's; the
// breakpoint is skipped when the program resumes from it, and not counted. A
// breakpoint on the next statement is a stop of its own.
func TestEntryStopAndABreakpointOnTheFirstStatement(t *testing.T) {
	src := `
func main() {
	print("first")
	print("second")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	first := bpSetAt(t, e, src, `print("first")`)
	second := bpSetAt(t, e, src, `print("second")`)
	require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))

	engineExpectStopped(t, s, debugger.StopEntry, 1, false)
	require.Equal(t, first.Line, engineStoppedAt(t, s).Line)
	require.Empty(t, s.Output())
	require.Zero(t, bpMustGet(t, e, first.ID).HitCount, "the entry stop is the report")
	bpContinue(t, s)

	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, second.ID)
	require.Equal(t, "first\n", s.Output(), "the breakpoint on the first statement did not stop")
	bpContinue(t, s)

	require.NoError(t, s.WaitExit())
	require.Equal(t, "first\nsecond\n", s.Output())
	require.Equal(t, 2, engineCountStops(s.Events()), "events: %v", s.Events())
	require.Zero(t, bpMustGet(t, e, first.ID).HitCount)
	require.Equal(t, 1, bpMustGet(t, e, second.ID).HitCount)
	require.Equal(t, int64(1), e.SkipsConsumedForTest())
}

// Without stop-at-entry, the same breakpoint on the first statement is hit.
func TestBreakpointOnTheFirstStatementWithoutStopOnEntry(t *testing.T) {
	src := `
func main() {
	print("first")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp := bpSetAt(t, e, src, `print("first")`)
	bpRun(t, s)

	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Empty(t, s.Output())
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "first\n", s.Output())
	require.Zero(t, e.SkipsConsumedForTest())
}

// A breakpoint in the initializer of a package that the program imports is hit while
// the package initializes, before main: dependencies run as ordinary code and are
// debuggable (spec 8, "Entry").
func TestBreakpointInADependencyInitializer(t *testing.T) {
	mainSrc := `
import "//dep"

func main() {
	print(dep.get())
}
`
	depSrc := `var value = 40 + 2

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

	got, err := e.SetSourceBreakpoints("dep/a.b3", []debugger.SourceBreakpointRequest{
		{Line: engineLineOf(t, depSrc, "var value = 40 + 2")},
	})
	require.NoError(t, err)
	bp := got[0]
	require.True(t, bp.Verified, bp.Message)
	require.Equal(t, "main/dep.$init", bp.Func)

	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	where := engineStoppedAt(t, s)
	require.Equal(t, "$init", where.Func)
	require.Equal(t, "dep/a.b3", where.File)
	require.Empty(t, s.Output(), "main has not started")

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "42\n", s.Output())
}

// A breakpoint on a deferred call is hit when the defer runs, at the end of the
// function, in the thunk the compiler wraps the call in.
func TestBreakpointOnADeferredCall(t *testing.T) {
	src := `
func main() {
	defer print("bye")
	print("hello")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	line, col := bpPosOf(t, src, `print("bye")`)
	bp, err := e.AddSourceBreakpoint(dbgtest.MainFile, line, col)
	require.NoError(t, err)
	require.True(t, bp.Verified, bp.Message)
	require.Equal(t, "main.$defer", bp.Func)

	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Equal(t, "$defer", engineStoppedAt(t, s).Func)
	require.Equal(t, "hello\n", s.Output(), "the function has finished: the defer runs last")
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "hello\nbye\n", s.Output())
}

// A recursive function reaches its breakpoint again from inside the call that the
// statement it stopped before makes: each depth is a hit, and none is skipped by the
// stop above it.
func TestBreakpointInARecursiveFunction(t *testing.T) {
	src := `
func fact(n) {
	if n <= 1 {
		return 1
	}
	return n * fact(n - 1)
}

func main() {
	print(fact(4))
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp := bpSetAt(t, e, src, "if n <= 1 {")
	bpRun(t, s)

	var depths []int
	for k := 1; k <= 4; k++ {
		bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
		require.Equal(t, k, bpMustGet(t, e, bp.ID).HitCount)
		require.NoError(t, e.WhileStopped(func(debugger.StopInfo) {
			co, ok := s.VM().DebugCurrentCoroutine()
			if !ok {
				t.Errorf("no current coroutine")
				return
			}
			depths = append(depths, co.NumFrames())
		}))
		bpContinue(t, s)
	}
	require.NoError(t, s.WaitExit())
	require.Equal(t, "24\n", s.Output())
	require.Len(t, depths, 4)
	for i := 1; i < len(depths); i++ {
		require.Equal(t, depths[i-1]+1, depths[i], "each hit is one call deeper: %v", depths)
	}
	require.Equal(t, 4, engineCountStops(s.Events()))
}
