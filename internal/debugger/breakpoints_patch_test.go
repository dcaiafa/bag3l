package debugger_test

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The patching discipline of the table: a site holds an OpBreak if and only if an
// enabled breakpoint is bound to it, the instruction it replaced is kept, and putting
// every breakpoint away puts every instruction back.

// OriginalInstr gives the instruction that a patch replaced, and only at patched sites:
// the disassembler uses it to show the original.
func TestOriginalInstrOfAPatchedSite(t *testing.T) {
	s := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	e := s.Engine()
	lines := bpSetLines(t)
	add := s.FnNamed("add")
	snap := bpSnapshot(s.Program())

	bp, err := e.AddSourceBreakpoint(dbgtest.MainFile, lines.sum, 0)
	require.NoError(t, err)
	ip := bp.Sites[0].IP

	require.Equal(t, vm.OpBreak, add.Instrs()[ip].Op())
	orig, ok := e.OriginalInstr(add, ip)
	require.True(t, ok)
	require.Equal(t, snap[add][ip], orig, "what the compiler emitted")
	require.NotEqual(t, vm.OpBreak, orig.Op())

	_, ok = e.OriginalInstr(add, ip+1)
	require.False(t, ok, "an instruction that is not patched has no original")
	_, ok = e.OriginalInstr(s.FnNamed("main"), ip)
	require.False(t, ok, "the same ip in another function")
	_, ok = e.OriginalInstr(nil, 0)
	require.False(t, ok)

	// It is what a disassembly takes: the line shows the original, and says it is patched.
	lns := vm.Disassemble(add, ip, 1, vm.DisasmOptions{Original: e.OriginalInstr})
	require.Len(t, lns, 1)
	require.True(t, lns[0].Patched)
	require.Equal(t, snap[add][ip], lns[0].Instr)
	require.NotEqual(t, "Break", lns[0].Mnemonic)

	require.NoError(t, e.SetBreakpointEnabled(bp.ID, false))
	_, ok = e.OriginalInstr(add, ip)
	require.False(t, ok, "not patched while disabled")
}

// A breakpoint on a site that a function holds more than once, in a loop, is patched
// once per instruction, and the originals of two sites that hold the same kind of
// instruction are not mixed up.
func TestEachSiteKeepsItsOwnOriginal(t *testing.T) {
	s := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	e := s.Engine()
	add := s.FnNamed("add")
	snap := bpSnapshot(s.Program())

	var addrs []uint64
	for ip := range snap[add] {
		addr, err := e.Index().Addr(add, ip)
		require.NoError(t, err)
		addrs = append(addrs, addr)
	}
	got, err := e.SetInstructionBreakpoints(addrs)
	require.NoError(t, err)
	require.Len(t, got, len(snap[add]))
	require.Equal(t, len(snap[add]), e.PatchedSitesForTest(), "every instruction of the function")

	for ip, want := range snap[add] {
		require.Equal(t, vm.OpBreak, add.Instrs()[ip].Op(), "ip %d", ip)
		orig, ok := e.OriginalInstr(add, ip)
		require.True(t, ok, "ip %d", ip)
		require.Equal(t, want, orig, "ip %d", ip)
	}

	require.NoError(t, e.ClearBreakpoints())
	bpRequireUntouched(t, snap)
}

// The program is not changed by patching and unpatching: a program that runs with every
// instruction of a function patched and with the breakpoints continued at once,
// computes what it computed, and the breakpoints are hit once per executed instruction.
func TestEveryInstructionOfAFunctionCanBePatched(t *testing.T) {
	s := bpStart(t, bpSetSrc)
	e := s.Engine()
	add := s.FnNamed("add")
	snap := bpSnapshot(s.Program())

	var addrs []uint64
	for ip := range snap[add] {
		addr, err := e.Index().Addr(add, ip)
		require.NoError(t, err)
		addrs = append(addrs, addr)
	}
	got, err := e.SetInstructionBreakpoints(addrs)
	require.NoError(t, err)
	bpRun(t, s)

	// Every instruction of add that is executed is a stop, in order, once. (Neither
	// breakpoint is hit twice for one instruction, and none is skipped.)
	executed := 0
	for {
		ev := s.NextEvent(0)
		stop, ok := ev.(debugger.Stopped)
		if !ok {
			// Not a stop: the program ended.
			_, isExit := ev.(debugger.CoroutineExited)
			require.True(t, isExit, "unexpected event %v", ev)
			break
		}
		require.Equal(t, debugger.StopInstructionBreakpoint, stop.Reason)
		require.Len(t, stop.HitBreakpointIDs, 1)
		fn, ip := currentOf(t, s)
		require.Same(t, add, fn)
		require.Equal(t, got[ip].ID, stop.HitBreakpointIDs[0], "the breakpoint of ip %d", ip)
		executed++
		bpContinue(t, s)
	}
	require.NoError(t, s.WaitExit())
	require.Equal(t, "3\ndone\n", s.Output())
	require.Positive(t, executed)
	total := 0
	for _, bp := range e.Breakpoints() {
		total += bp.HitCount
	}
	require.Equal(t, executed, total)
	bpRequireUntouched(t, snap)
}

// currentOf returns the function and the ip that the stopped program is at.
func currentOf(t *testing.T, s *dbgtest.Session) (*vm.Fn, int) {
	t.Helper()
	var fn *vm.Fn
	var ip int
	require.NoError(t, s.Engine().WhileStopped(func(debugger.StopInfo) {
		fn, ip = s.VM().DebugCurrent()
	}))
	return fn, ip
}

// bpPropertyFiles is the program of the property test: two files, functions of every
// kind (a plain one, a closure, a generator, an initializer), loops, and a `for`
// header, which has two sites.
func bpPropertyFiles() map[string]string {
	return map[string]string{
		dbgtest.MainFile: `import "//dep"

func square(x) {
	var r = x * x
	return r
}

func main() {
	var total = 0
	for i in range(3) {
		total = total + square(i)
	}
	var f = func(y) { return y + dep.get() }
	print(total, f(1))
	while total > 100 {
		total = total - 1
	}
}
`,
		"dep/a.b3": `var base = 40

func get() {
	var v = base + 2
	return v
}

func gen(n) {
	for i in range(n) {
		yield i
	}
}
`,
	}
}

// bpModelKey is what a request asks for, as the identity of a breakpoint sees it.
type bpModelKey struct {
	line, col int
	name      string
	addr      uint64
}

// bpModelEntry is a breakpoint in the reference model of the property test.
type bpModelEntry struct {
	id      debugger.BreakpointID
	kind    debugger.BreakpointKind
	scope   string
	key     bpModelKey
	enabled bool
}

// bpModel is a reference implementation of the identity rules and of the enabled
// flags, written separately from the engine's: the property test checks the engine
// against it after every operation.
type bpModel struct {
	last debugger.BreakpointID
	bps  map[debugger.BreakpointID]*bpModelEntry
}

func newBPModel() *bpModel {
	return &bpModel{bps: map[debugger.BreakpointID]*bpModelEntry{}}
}

func (m *bpModel) add(kind debugger.BreakpointKind, scope string, key bpModelKey) debugger.BreakpointID {
	m.last++
	m.bps[m.last] = &bpModelEntry{id: m.last, kind: kind, scope: scope, key: key, enabled: true}
	return m.last
}

// replace is the replacement of the breakpoints of a kind and scope by the requests,
// and returns the ids that the results must have.
func (m *bpModel) replace(kind debugger.BreakpointKind, scope string, keys []bpModelKey) []debugger.BreakpointID {
	var old []*bpModelEntry
	for _, b := range m.bps {
		if b.kind == kind && b.scope == scope {
			old = append(old, b)
		}
	}
	slices.SortFunc(old, func(a, b *bpModelEntry) int { return cmp.Compare(a.id, b.id) })
	kept := make([]bool, len(old))

	ids := make([]debugger.BreakpointID, len(keys))
	for i, key := range keys {
		found := -1
		for j, b := range old {
			if !kept[j] && b.key == key {
				found = j
				break
			}
		}
		if found >= 0 {
			kept[found] = true
			ids[i] = old[found].id
		} else {
			ids[i] = m.add(kind, scope, key)
		}
	}
	for j, b := range old {
		if !kept[j] {
			delete(m.bps, b.id)
		}
	}
	return ids
}

// bpPropertyRun runs the randomized sequence of operations against an engine, and
// checks the engine after each one: the breakpoints and their ids, kinds and enabled
// flags against the model; every unverified breakpoint has no binding; the sites that
// hold an OpBreak are exactly those of the enabled breakpoints; the originals the
// table gives are what the compiler emitted. At the end ClearBreakpoints must leave
// the bytecode of every function as it was.
func bpPropertyRun(t *testing.T, s *dbgtest.Session, seed uint64, steps int) {
	t.Helper()
	e := s.Engine()
	prog := s.Program()
	snap := bpSnapshot(prog)
	rng := rand.New(rand.NewPCG(seed, seed*7919+1))
	model := newBPModel()

	funcs := e.Index().Funcs("")
	require.NotEmpty(t, funcs)
	mainLines := strings.Count(bpPropertyFiles()[dbgtest.MainFile], "\n") + 1

	// The spellings of the two files, and what they resolve to: the scope of the model.
	type spelling struct{ name, scope string }
	spellings := []spelling{
		{"main.b3", "main.b3"},
		{"./main.b3", "main.b3"},
		{"dep/a.b3", "dep/a.b3"},
		{"a.b3", "dep/a.b3"},
		{"nowhere.b3", "nowhere.b3"},
	}
	names := []string{
		"square", "main.square", "main", "main.main", "dep.get", "dep.gen", "main/dep.get",
		"gen", "get", "print", "len", "nothing", "$anon",
	}

	randomLine := func() int { return rng.IntN(mainLines + 4) } // Including 0 and past the end.
	randomCol := func() int { return []int{0, 0, 0, 1, 2, 3, 5, 9, 30, 300}[rng.IntN(10)] }
	randomAddr := func() uint64 {
		switch rng.IntN(10) {
		case 0:
			return 0
		case 1:
			return math.MaxUint64
		}
		f := funcs[rng.IntN(len(funcs))]
		ip := rng.IntN(f.NumInstrs + 1) // One past the end is not an address.
		return f.Addr + uint64(ip)
	}
	randomID := func() debugger.BreakpointID {
		all := e.Breakpoints()
		if len(all) == 0 || rng.IntN(12) == 0 {
			return debugger.BreakpointID(rng.IntN(int(model.last) + 5))
		}
		return all[rng.IntN(len(all))].ID
	}

	// What the run exercised, so that the seeds cannot silently stop covering the
	// interesting cases: see the assertions at the end.
	var verifiedSeen, unverifiedSeen, multiSiteSeen, sharedSeen, disabledSeen, peakPatched int

	// nativeBound says that the breakpoint is a function breakpoint whose name is a
	// native function: it is verified, and bound to no instruction (native_bp.go).
	nativeBound := func(bp debugger.Breakpoint) bool {
		if bp.Kind != debugger.BreakpointFunction {
			return false
		}
		ref, err := e.Index().LookupFunc(bp.ReqFunc)
		return err == nil && ref.IsNative()
	}

	check := func(step int, op string) {
		t.Helper()
		got := e.Breakpoints()

		wantIDs := []debugger.BreakpointID{}
		for id := range model.bps {
			wantIDs = append(wantIDs, id)
		}
		slices.Sort(wantIDs)
		require.Equal(t, wantIDs, bpIDs(got), "step %d (%s): the breakpoints", step, op)

		expected := map[bpSite]bool{}
		holders := map[bpSite]int{}
		for _, bp := range got {
			entry := model.bps[bp.ID]
			require.Equal(t, entry.kind, bp.Kind, "step %d (%s): kind of %d", step, op, bp.ID)
			require.Equal(t, entry.enabled, bp.Enabled, "step %d (%s): enabled of %d", step, op, bp.ID)
			native := nativeBound(bp)
			require.Equal(t, len(bp.Sites) > 0 || native, bp.Verified, "step %d (%s): verified of %d", step, op, bp.ID)
			if bp.Verified {
				require.Empty(t, bp.Message, "step %d (%s)", step, op)
				if native {
					require.Nil(t, bp.Sites, "step %d (%s): a native function has no instruction", step, op)
					require.Zero(t, bp.Addr, "step %d (%s)", step, op)
				} else {
					require.Equal(t, bp.Sites[0].Addr, bp.Addr, "step %d (%s)", step, op)
				}
				require.NotEmpty(t, bp.Func, "step %d (%s)", step, op)
				for _, site := range bp.Sites {
					addr, err := e.Index().Addr(site.Fn, site.IP)
					require.NoError(t, err)
					require.Equal(t, addr, site.Addr, "step %d (%s)", step, op)
					if bp.Enabled {
						expected[bpSite{site.Fn, site.IP}] = true
						holders[bpSite{site.Fn, site.IP}]++
					}
				}
				verifiedSeen++
				if len(bp.Sites) > 1 {
					multiSiteSeen++
				}
				if !bp.Enabled {
					disabledSeen++
				}
			} else {
				unverifiedSeen++
				require.NotEmpty(t, bp.Message, "step %d (%s): an unverified breakpoint says why", step, op)
				require.Empty(t, bp.File)
				require.Zero(t, bp.Line)
				require.Empty(t, bp.Func)
				require.Zero(t, bp.Addr)
				require.Nil(t, bp.Sites)
			}
		}

		for _, n := range holders {
			if n > 1 {
				sharedSeen++
			}
		}
		peakPatched = max(peakPatched, len(expected))
		require.Equal(t, expected, bpPatched(prog), "step %d (%s): the patched sites are those of the enabled breakpoints", step, op)
		require.Equal(t, len(expected), e.PatchedSitesForTest(), "step %d (%s)", step, op)
		for site := range expected {
			orig, ok := e.OriginalInstr(site.fn, site.ip)
			require.True(t, ok, "step %d (%s)", step, op)
			require.Equal(t, snap[site.fn][site.ip], orig, "step %d (%s): the original of %s+%d",
				step, op, site.fn.NameForTest(), site.ip)
		}
		// Every instruction that is not a patched site is as the compiler emitted it.
		for fn, instrs := range snap {
			now := fn.Instrs()
			for ip, in := range instrs {
				if !expected[bpSite{fn, ip}] {
					require.Equal(t, in, now[ip], "step %d (%s): %s+%d", step, op, fn.NameForTest(), ip)
				}
			}
		}
	}

	for step := 0; step < steps; step++ {
		var op string
		n := rng.IntN(100)
		switch {
		case n < 24: // Replace the source breakpoints of a file.
			sp := spellings[rng.IntN(len(spellings))]
			count := rng.IntN(5)
			reqs := make([]debugger.SourceBreakpointRequest, count)
			keys := make([]bpModelKey, count)
			for i := range reqs {
				reqs[i] = debugger.SourceBreakpointRequest{Line: randomLine(), Col: randomCol()}
				keys[i] = bpModelKey{line: reqs[i].Line, col: reqs[i].Col}
			}
			op = fmt.Sprintf("SetSourceBreakpoints(%q, %v)", sp.name, reqs)
			got, err := e.SetSourceBreakpoints(sp.name, reqs)
			require.NoError(t, err)
			require.Equal(t, model.replace(debugger.BreakpointSource, sp.scope, keys), bpIDs(got), op)
			for i, bp := range got {
				require.Equal(t, reqs[i].Line, bp.ReqLine, op)
				require.Equal(t, reqs[i].Col, bp.ReqCol, op)
				require.Equal(t, sp.name, bp.ReqFile, op)
			}

		case n < 36: // Add one.
			sp := spellings[rng.IntN(len(spellings))]
			line, col := randomLine(), randomCol()
			op = fmt.Sprintf("AddSourceBreakpoint(%q, %d, %d)", sp.name, line, col)
			bp, err := e.AddSourceBreakpoint(sp.name, line, col)
			require.NoError(t, err)
			require.Equal(t, model.add(debugger.BreakpointSource, sp.scope, bpModelKey{line: line, col: col}), bp.ID, op)

		case n < 46: // Replace the function breakpoints.
			count := rng.IntN(4)
			list := make([]string, count)
			keys := make([]bpModelKey, count)
			for i := range list {
				list[i] = names[rng.IntN(len(names))]
				keys[i] = bpModelKey{name: list[i]}
			}
			op = fmt.Sprintf("SetFunctionBreakpoints(%q)", list)
			got, err := e.SetFunctionBreakpoints(list)
			require.NoError(t, err)
			require.Equal(t, model.replace(debugger.BreakpointFunction, "", keys), bpIDs(got), op)

		case n < 51:
			name := names[rng.IntN(len(names))]
			op = fmt.Sprintf("AddFunctionBreakpoint(%q)", name)
			bp, err := e.AddFunctionBreakpoint(name)
			require.NoError(t, err)
			require.Equal(t, model.add(debugger.BreakpointFunction, "", bpModelKey{name: name}), bp.ID, op)

		case n < 60: // Replace the instruction breakpoints.
			count := rng.IntN(5)
			list := make([]uint64, count)
			keys := make([]bpModelKey, count)
			for i := range list {
				list[i] = randomAddr()
				keys[i] = bpModelKey{addr: list[i]}
			}
			op = fmt.Sprintf("SetInstructionBreakpoints(%x)", list)
			got, err := e.SetInstructionBreakpoints(list)
			require.NoError(t, err)
			require.Equal(t, model.replace(debugger.BreakpointInstruction, "", keys), bpIDs(got), op)

		case n < 66:
			addr := randomAddr()
			op = fmt.Sprintf("AddInstructionBreakpoint(%x)", addr)
			bp, err := e.AddInstructionBreakpoint(addr)
			require.NoError(t, err)
			require.Equal(t, model.add(debugger.BreakpointInstruction, "", bpModelKey{addr: addr}), bp.ID, op)

		case n < 86: // Enable or disable.
			id, on := randomID(), rng.IntN(2) == 0
			op = fmt.Sprintf("SetBreakpointEnabled(%d, %v)", id, on)
			err := e.SetBreakpointEnabled(id, on)
			entry := model.bps[id]
			if entry == nil {
				require.ErrorIs(t, err, debugger.ErrNoSuchBreakpoint, op)
			} else {
				require.NoError(t, err, op)
				entry.enabled = on
			}

		case n < 98: // Delete some.
			ids := make([]debugger.BreakpointID, rng.IntN(4))
			missing := false
			for i := range ids {
				ids[i] = randomID()
				missing = missing || model.bps[ids[i]] == nil
			}
			op = fmt.Sprintf("DeleteBreakpoints(%v)", ids)
			err := e.DeleteBreakpoints(ids...)
			if missing {
				require.ErrorIs(t, err, debugger.ErrNoSuchBreakpoint, op)
			} else {
				require.NoError(t, err, op)
				for _, id := range ids {
					delete(model.bps, id)
				}
			}

		default:
			op = "ClearBreakpoints()"
			require.NoError(t, e.ClearBreakpoints())
			clear(model.bps)
		}
		check(step, op)
	}

	t.Logf("verified %d, unverified %d, with several sites %d, sites shared %d, disabled %d, peak patched sites %d",
		verifiedSeen, unverifiedSeen, multiSiteSeen, sharedSeen, disabledSeen, peakPatched)
	require.Positive(t, verifiedSeen)
	require.Positive(t, unverifiedSeen)
	require.Positive(t, multiSiteSeen, "a `for` header has two sites")
	require.Positive(t, sharedSeen, "breakpoints share patches")
	require.Positive(t, disabledSeen)
	require.Greater(t, peakPatched, 3)

	require.NoError(t, e.ClearBreakpoints())
	clear(model.bps)
	check(steps, "the end")
	bpRequireUntouched(t, snap)
	require.Zero(t, e.PatchedSitesForTest())
}

// A randomized sequence of operations, with a fixed seed, against a program that has a
// function of every kind in two files: the engine agrees with a model of the identity
// rules and the enabled flags after every step, the patched sites are exactly those of
// the enabled breakpoints, and clearing puts every instruction back. The engine is
// not started in the first run: the operations patch directly, with nothing running.
func TestBreakpointOperationsRandomizedBeforeTheProgramRuns(t *testing.T) {
	for seed := uint64(1); seed <= 4; seed++ {
		t.Run(fmt.Sprintf("seed %d", seed), func(t *testing.T) {
			s := dbgtest.NewFiles(t, bpPropertyFiles(), dbgtest.NoRun())
			bpPropertyRun(t, s, seed, 400)
		})
	}
}

// The same sequence at the start gate, where every operation is a safepoint in a stop
// of the program, which is parked before its first instruction.
func TestBreakpointOperationsRandomizedAtTheStartGate(t *testing.T) {
	for seed := uint64(11); seed <= 12; seed++ {
		t.Run(fmt.Sprintf("seed %d", seed), func(t *testing.T) {
			s := dbgtest.NewFiles(t, bpPropertyFiles(), dbgtest.WaitForStart())
			engineExpectStarted(t, s)
			require.Equal(t, debugger.StateWaiting, s.Engine().State())
			bpPropertyRun(t, s, seed, 300)
			require.Equal(t, debugger.StateWaiting, s.Engine().State(), "the gate is still closed")
		})
	}
}
