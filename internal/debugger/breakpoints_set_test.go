package debugger_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// bpSetSrc is the program of the tests of the operations that set breakpoints: two
// functions, a blank line between them, and statements to bind to.
const bpSetSrc = `
func add(a, b) {
	var sum = a + b
	return sum
}

func main() {
	print(add(1, 2))
	print("done")
}
`

// bpLines are the lines of bpSetSrc that the tests use.
type bpLines struct {
	sum, ret, blank, call, done int
}

func bpSetLines(t *testing.T) bpLines {
	t.Helper()
	return bpLines{
		sum:   engineLineOf(t, bpSetSrc, "var sum = a + b"),
		ret:   engineLineOf(t, bpSetSrc, "return sum"),
		blank: engineLineOf(t, bpSetSrc, "return sum") + 2, // Between the two functions.
		call:  engineLineOf(t, bpSetSrc, "print(add(1, 2))"),
		done:  engineLineOf(t, bpSetSrc, `print("done")`),
	}
}

// bpSetLinesOf sets the source breakpoints of the main file at the lines, with no
// column, and returns them.
func bpSetLinesOf(t *testing.T, e *debugger.Engine, lines ...int) []debugger.Breakpoint {
	t.Helper()
	reqs := make([]debugger.SourceBreakpointRequest, len(lines))
	for i, line := range lines {
		reqs[i] = debugger.SourceBreakpointRequest{Line: line}
	}
	got, err := e.SetSourceBreakpoints(dbgtest.MainFile, reqs)
	require.NoError(t, err)
	require.Len(t, got, len(lines), "one result for each request")
	for i, bp := range got {
		require.Equal(t, lines[i], bp.ReqLine, "the results are in the order of the requests")
	}
	return got
}

// bpRequirePatchedExactly checks that the sites that hold an OpBreak are exactly the
// sites of the breakpoints, and that the table agrees.
func bpRequirePatchedExactly(t *testing.T, s *dbgtest.Session, bps ...debugger.Breakpoint) {
	t.Helper()
	want := bpSitesOf(bps...)
	require.Equal(t, want, bpPatched(s.Program()))
	require.Equal(t, len(want), s.Engine().PatchedSitesForTest())
}

// Replacing the breakpoints of a file keeps the id of a line that is asked for again,
// gives a new one to a line that is new, and deletes the others, and puts back the
// instructions of the ones that went. An id is never used twice.
func TestSetSourceBreakpointsKeepsTheIdsOfUnchangedLines(t *testing.T) {
	s := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	e := s.Engine()
	lines := bpSetLines(t)
	snap := bpSnapshot(s.Program())

	first := bpSetLinesOf(t, e, lines.sum, lines.ret)
	require.Equal(t, []debugger.BreakpointID{1, 2}, bpIDs(first))
	bpRequirePatchedExactly(t, s, first...)

	// The same lines, and a new one: the old ids stay.
	second := bpSetLinesOf(t, e, lines.sum, lines.ret, lines.call)
	require.Equal(t, []debugger.BreakpointID{1, 2, 3}, bpIDs(second))
	require.Equal(t, first[0].Sites, second[0].Sites)
	bpRequirePatchedExactly(t, s, second...)

	// A line goes, and the others stay. The site of the one that went is unpatched.
	third := bpSetLinesOf(t, e, lines.ret, lines.call)
	require.Equal(t, []debugger.BreakpointID{2, 3}, bpIDs(third))
	_, ok := e.Breakpoint(1)
	require.False(t, ok)
	bpRequirePatchedExactly(t, s, third...)

	// The order of the requests does not matter for the identity.
	reordered := bpSetLinesOf(t, e, lines.call, lines.ret)
	require.Equal(t, []debugger.BreakpointID{3, 2}, bpIDs(reordered))

	// A line that was deleted before gets a new id: ids are never reused.
	fourth := bpSetLinesOf(t, e, lines.sum, lines.call)
	require.Equal(t, []debugger.BreakpointID{4, 3}, bpIDs(fourth))
	bpRequirePatchedExactly(t, s, fourth...)
	require.Equal(t, []debugger.BreakpointID{3, 4}, bpIDs(e.Breakpoints()), "Breakpoints is sorted by id")

	// No request deletes them all.
	empty, err := e.SetSourceBreakpoints(dbgtest.MainFile, nil)
	require.NoError(t, err)
	require.Empty(t, empty)
	require.NotNil(t, empty, "an empty list and not nil, which a JSON encoder shows as []")
	require.Empty(t, e.Breakpoints())
	bpRequireUntouched(t, snap)
}

// The identity of a source breakpoint is the line and the column that were asked for,
// not where they bound: two requests for lines that bind to one statement are two
// breakpoints, sharing the patch, and each stays itself when the list is sent again. The
// same request twice is two breakpoints, matched in order with the two that exist.
func TestSetSourceBreakpointsIdentityIsWhatWasAskedFor(t *testing.T) {
	s := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	e := s.Engine()
	lines := bpSetLines(t)

	// The blank line binds to the first statement of main, which is lines.call.
	first := bpSetLinesOf(t, e, lines.blank, lines.call)
	require.Equal(t, []debugger.BreakpointID{1, 2}, bpIDs(first))
	require.Equal(t, lines.call, first[0].Line)
	require.Equal(t, lines.call, first[1].Line)
	require.Equal(t, first[0].Sites, first[1].Sites)
	require.Equal(t, 1, e.PatchedSitesForTest(), "one patch")

	again := bpSetLinesOf(t, e, lines.call, lines.blank)
	require.Equal(t, []debugger.BreakpointID{2, 1}, bpIDs(again))

	// Dropping one of them keeps the patch, which the other holds.
	one := bpSetLinesOf(t, e, lines.blank)
	require.Equal(t, []debugger.BreakpointID{1}, bpIDs(one))
	require.Equal(t, 1, e.PatchedSitesForTest())

	// The same line twice.
	twice := bpSetLinesOf(t, e, lines.done, lines.done)
	require.Equal(t, []debugger.BreakpointID{3, 4}, bpIDs(twice))
	again = bpSetLinesOf(t, e, lines.done, lines.done)
	require.Equal(t, []debugger.BreakpointID{3, 4}, bpIDs(again))
	once := bpSetLinesOf(t, e, lines.done)
	require.Equal(t, []debugger.BreakpointID{3}, bpIDs(once), "the first of the two matches")
	thrice := bpSetLinesOf(t, e, lines.done, lines.done, lines.done)
	require.Equal(t, []debugger.BreakpointID{3, 5, 6}, bpIDs(thrice))

	// A column is part of the identity: line and column 0 is not line and column 3.
	got, err := e.SetSourceBreakpoints(dbgtest.MainFile, []debugger.SourceBreakpointRequest{
		{Line: lines.done}, {Line: lines.done, Col: 3},
	})
	require.NoError(t, err)
	require.Equal(t, []debugger.BreakpointID{3, 7}, bpIDs(got))
}

// What a breakpoint has, besides its id, is kept when the list is sent again: it stays
// disabled, with its hit count. A disabled one is not patched by being sent again.
func TestSetSourceBreakpointsKeepsTheEnabledFlagAndTheHitCount(t *testing.T) {
	src := `
import "dbg"

func main() {
	var i = 0
	while i < 3 {
		dbg.tick()
		i = i + 1
	}
	print("done")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	line := engineLineOf(t, src, "dbg.tick()")
	lineDone := engineLineOf(t, src, `print("done")`)

	got, err := e.SetSourceBreakpoints(dbgtest.MainFile, []debugger.SourceBreakpointRequest{{Line: line}})
	require.NoError(t, err)
	id := got[0].ID
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, id)
	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, id)
	require.Equal(t, 2, bpMustGet(t, e, id).HitCount)

	// Sent again with another one: the hit count is kept, the new one starts at 0.
	got, err = e.SetSourceBreakpoints(dbgtest.MainFile, []debugger.SourceBreakpointRequest{
		{Line: line}, {Line: lineDone},
	})
	require.NoError(t, err)
	require.Equal(t, id, got[0].ID)
	require.Equal(t, 2, got[0].HitCount)
	require.True(t, got[0].Enabled)
	require.NotEqual(t, id, got[1].ID)
	require.Zero(t, got[1].HitCount)

	// Disabled, and sent again: still disabled, still unpatched, and still counted.
	require.NoError(t, e.SetBreakpointEnabled(id, false))
	got, err = e.SetSourceBreakpoints(dbgtest.MainFile, []debugger.SourceBreakpointRequest{{Line: line}})
	require.NoError(t, err)
	require.Equal(t, id, got[0].ID)
	require.False(t, got[0].Enabled)
	require.Equal(t, 2, got[0].HitCount)
	require.Zero(t, e.PatchedSitesForTest())

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "done\n", s.Output(), "the last iteration did not stop")
	require.Equal(t, 2, bpMustGet(t, e, id).HitCount)
}

// The breakpoints of a file are replaced without touching those of another file, or of
// another kind, and two spellings of one path are one file.
func TestSetSourceBreakpointsReplacesOneFileOnly(t *testing.T) {
	mainSrc := `import "//dep"

func main() {
	print(dep.get())
}
`
	depSrc := `func get() {
	return 42
}
`
	s := dbgtest.NewFiles(t, map[string]string{
		dbgtest.MainFile: mainSrc,
		"dep/a.b3":       depSrc,
	}, dbgtest.NoRun())
	e := s.Engine()

	inMain, err := e.SetSourceBreakpoints("main.b3", []debugger.SourceBreakpointRequest{{Line: 4}})
	require.NoError(t, err)
	inDep, err := e.SetSourceBreakpoints("dep/a.b3", []debugger.SourceBreakpointRequest{{Line: 2}})
	require.NoError(t, err)
	require.True(t, inMain[0].Verified, inMain[0].Message)
	require.True(t, inDep[0].Verified, inDep[0].Message)
	require.Equal(t, "dep/a.b3", inDep[0].File)
	require.Equal(t, "main/dep.get", inDep[0].Func)

	fn, err := e.SetFunctionBreakpoints([]string{"main"})
	require.NoError(t, err)
	instr, err := e.SetInstructionBreakpoints([]uint64{inMain[0].Addr})
	require.NoError(t, err)

	// The suffix of the path and a spelling of it that is not the recorded one are the
	// same file: the breakpoint of the file is replaced, and keeps its id.
	for _, name := range []string{"a.b3", "./dep/a.b3", "dep//a.b3"} {
		got, err := e.SetSourceBreakpoints(name, []debugger.SourceBreakpointRequest{{Line: 2}})
		require.NoError(t, err)
		require.Equal(t, inDep[0].ID, got[0].ID, "%q is the file dep/a.b3", name)
		require.Equal(t, name, got[0].ReqFile, "the request says how the client wrote it")
		require.Equal(t, "dep/a.b3", got[0].File)
	}

	// An empty list for one file leaves the other and the other kinds alone.
	_, err = e.SetSourceBreakpoints("dep/a.b3", nil)
	require.NoError(t, err)
	require.Equal(t, []debugger.BreakpointID{inMain[0].ID, fn[0].ID, instr[0].ID}, bpIDs(e.Breakpoints()))
	_, err = e.SetFunctionBreakpoints(nil)
	require.NoError(t, err)
	require.Equal(t, []debugger.BreakpointID{inMain[0].ID, instr[0].ID}, bpIDs(e.Breakpoints()))
	_, err = e.SetInstructionBreakpoints(nil)
	require.NoError(t, err)
	require.Equal(t, []debugger.BreakpointID{inMain[0].ID}, bpIDs(e.Breakpoints()))
}

// The incremental operations and the replacing ones act on one table: a replacement
// of a file replaces every source breakpoint the file has, whichever way it was made,
// and keeps the id of one that the list asks for.
func TestAddAndSetBreakpointsActOnOneTable(t *testing.T) {
	s := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	e := s.Engine()
	lines := bpSetLines(t)

	added, err := e.AddSourceBreakpoint(dbgtest.MainFile, lines.sum, 0)
	require.NoError(t, err)
	require.Equal(t, debugger.BreakpointID(1), added.ID)
	other, err := e.AddSourceBreakpoint(dbgtest.MainFile, lines.done, 0)
	require.NoError(t, err)
	require.Equal(t, debugger.BreakpointID(2), other.ID)

	// Adding at a place that has a breakpoint adds another one.
	dup, err := e.AddSourceBreakpoint(dbgtest.MainFile, lines.sum, 0)
	require.NoError(t, err)
	require.Equal(t, debugger.BreakpointID(3), dup.ID)
	require.Equal(t, 2, e.PatchedSitesForTest(), "two sites, three breakpoints")

	// The replacement keeps the first of the two at its line, and drops the rest.
	got := bpSetLinesOf(t, e, lines.sum)
	require.Equal(t, []debugger.BreakpointID{1}, bpIDs(got))
	require.Equal(t, []debugger.BreakpointID{1}, bpIDs(e.Breakpoints()))

	// Added after it, a breakpoint has a new id and joins the list.
	next, err := e.AddFunctionBreakpoint("main")
	require.NoError(t, err)
	require.Equal(t, debugger.BreakpointID(4), next.ID)
	ins, err := e.AddInstructionBreakpoint(next.Addr)
	require.NoError(t, err)
	require.Equal(t, debugger.BreakpointID(5), ins.ID)
	require.Equal(t, []debugger.BreakpointID{1, 4, 5}, bpIDs(e.Breakpoints()))

	// A function replacement keeps the one the name is for, and a second one with that
	// name made with Add is dropped.
	again, err := e.AddFunctionBreakpoint("main")
	require.NoError(t, err)
	require.Equal(t, debugger.BreakpointID(6), again.ID)
	fns, err := e.SetFunctionBreakpoints([]string{"main"})
	require.NoError(t, err)
	require.Equal(t, debugger.BreakpointID(4), fns[0].ID)
	require.Equal(t, []debugger.BreakpointID{1, 4, 5}, bpIDs(e.Breakpoints()))
}

// A breakpoint that cannot be bound is a result and not an error: not verified, with a
// message that says why, and with no binding at all. It is in the table, and can be
// enabled, disabled and deleted like any other, with no effect on the program.
func TestBreakpointsThatCannotBeBoundAreNotVerified(t *testing.T) {
	scriptSrc := `func helper(n) {
	return n + 1
}
func other() {
	func helper(n) { return n }
	return helper(1)
}
print(other(), helper(2))
`
	files := map[string]string{
		dbgtest.MainFile: `import "//a"
import "//b"

func main() {
	print(a.f(), b.f())
}
`,
		"a/x.b3": `func f() { return 1 }
`,
		"b/x.b3": `func f() { return 2 }
`,
	}
	two := dbgtest.NewFiles(t, files, dbgtest.NoRun())
	script := dbgtest.New(t, scriptSrc, dbgtest.NoRun())
	one := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	lines := bpSetLines(t)

	tests := []struct {
		name string
		s    *dbgtest.Session
		set  func(e *debugger.Engine) (debugger.Breakpoint, error)
		kind debugger.BreakpointKind
		msg  []string
	}{
		{
			"the file is not part of the program", one,
			func(e *debugger.Engine) (debugger.Breakpoint, error) {
				return e.AddSourceBreakpoint("nowhere.b3", 3, 0)
			},
			debugger.BreakpointSource,
			[]string{`file "nowhere.b3" is not part of the program`},
		},
		{
			"the name of the file is ambiguous, and the message lists the candidates", two,
			func(e *debugger.Engine) (debugger.Breakpoint, error) {
				return e.AddSourceBreakpoint("x.b3", 1, 0)
			},
			debugger.BreakpointSource,
			[]string{`"x.b3" is ambiguous`, "a/x.b3", "b/x.b3"},
		},
		{
			"the line is past the last statement", one,
			func(e *debugger.Engine) (debugger.Breakpoint, error) {
				return e.AddSourceBreakpoint(dbgtest.MainFile, 9999, 0)
			},
			debugger.BreakpointSource,
			[]string{"no statement at or after main.b3:9999"},
		},
		{
			"the column is past the last statement of the program", one,
			func(e *debugger.Engine) (debugger.Breakpoint, error) {
				return e.AddSourceBreakpoint(dbgtest.MainFile, lines.done, 9999)
			},
			debugger.BreakpointSource,
			[]string{"no statement at or after"},
		},
		{
			"the line is invalid", one,
			func(e *debugger.Engine) (debugger.Breakpoint, error) {
				return e.AddSourceBreakpoint(dbgtest.MainFile, 0, 0)
			},
			debugger.BreakpointSource,
			[]string{"invalid source position"},
		},
		{
			"the function is unknown", one,
			func(e *debugger.Engine) (debugger.Breakpoint, error) {
				return e.AddFunctionBreakpoint("nothing")
			},
			debugger.BreakpointFunction,
			[]string{`function "nothing" not found`},
		},
		{
			"the package of the function is unknown", one,
			func(e *debugger.Engine) (debugger.Breakpoint, error) {
				return e.AddFunctionBreakpoint("nopkg.f")
			},
			debugger.BreakpointFunction,
			[]string{`function "nopkg.f" not found`, `no package is called "nopkg"`},
		},
		{
			"the function name is ambiguous", script,
			func(e *debugger.Engine) (debugger.Breakpoint, error) {
				return e.AddFunctionBreakpoint("helper")
			},
			debugger.BreakpointFunction,
			[]string{`"helper" is ambiguous`, "main.helper"},
		},
		{
			"the function is native", one,
			func(e *debugger.Engine) (debugger.Breakpoint, error) {
				return e.AddFunctionBreakpoint("print")
			},
			debugger.BreakpointFunction,
			[]string{"native function breakpoints are not supported yet", "print"},
		},
		{
			"the address is not an address of the program", one,
			func(e *debugger.Engine) (debugger.Breakpoint, error) {
				return e.AddInstructionBreakpoint(0xffff_ffff_ffff_ffff)
			},
			debugger.BreakpointInstruction,
			[]string{"invalid instruction address"},
		},
		{
			"the address is that of a native function", one,
			func(e *debugger.Engine) (debugger.Breakpoint, error) {
				return e.AddInstructionBreakpoint(0)
			},
			debugger.BreakpointInstruction,
			[]string{"invalid instruction address"},
		},
		{
			"the ip is past the end of the function", one,
			func(e *debugger.Engine) (debugger.Breakpoint, error) {
				main := one.FnNamed("main")
				addr, err := e.Index().Addr(main, 0)
				if err != nil {
					return debugger.Breakpoint{}, err
				}
				return e.AddInstructionBreakpoint(addr + 100000)
			},
			debugger.BreakpointInstruction,
			[]string{"invalid instruction address", "outside the function"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := tc.s.Engine()
			before := len(e.Breakpoints())
			bp, err := tc.set(e)
			require.NoError(t, err, "the breakpoint is a result, not an error")

			require.False(t, bp.Verified)
			require.Equal(t, tc.kind, bp.Kind)
			require.True(t, bp.Enabled)
			for _, want := range tc.msg {
				require.Contains(t, bp.Message, want)
			}
			require.Positive(t, bp.ID)
			require.Zero(t, bp.HitCount)

			// Nothing is bound.
			require.Empty(t, bp.File)
			require.Zero(t, bp.Line)
			require.Zero(t, bp.Col)
			require.Empty(t, bp.Func)
			require.Zero(t, bp.Addr)
			require.Nil(t, bp.Sites)

			// It is in the table, and nothing is patched for it.
			require.Equal(t, before+1, len(e.Breakpoints()))
			require.Equal(t, bp, bpMustGet(t, e, bp.ID))
			require.Zero(t, e.PatchedSitesForTest())
			require.NoError(t, e.SetBreakpointEnabled(bp.ID, false))
			require.NoError(t, e.SetBreakpointEnabled(bp.ID, true))
			require.Zero(t, e.PatchedSitesForTest())
			require.NoError(t, e.DeleteBreakpoints(bp.ID))
			require.Equal(t, before, len(e.Breakpoints()))
		})
	}
}

// The request is kept in the result, and for a source breakpoint that moved to the
// next statement the bound position is the one that was adjusted to.
func TestSourceBreakpointReportsTheAdjustedPosition(t *testing.T) {
	s := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	e := s.Engine()
	lines := bpSetLines(t)
	main := s.FnNamed("main")

	// The blank line between the functions binds to the first statement of main.
	blank, err := e.AddSourceBreakpoint(dbgtest.MainFile, lines.blank, 0)
	require.NoError(t, err)
	require.True(t, blank.Verified, blank.Message)
	require.Equal(t, lines.blank, blank.ReqLine)
	require.Equal(t, lines.call, blank.Line, "adjusted to the next statement")
	require.Equal(t, 2, blank.Col)
	require.Equal(t, "main.main", blank.Func)
	require.Same(t, main, blank.Sites[0].Fn)

	// A column past the last statement start of the line moves to the next line.
	moved, err := e.AddSourceBreakpoint(dbgtest.MainFile, lines.call, 50)
	require.NoError(t, err)
	require.True(t, moved.Verified, moved.Message)
	require.Equal(t, 50, moved.ReqCol)
	require.Equal(t, lines.done, moved.Line)

	// The comment-and-blank prologue of the file binds to the first statement.
	first, err := e.AddSourceBreakpoint(dbgtest.MainFile, 1, 0)
	require.NoError(t, err)
	require.True(t, first.Verified, first.Message)
	require.Equal(t, 1, first.ReqLine)
	require.Equal(t, engineLineOf(t, bpSetSrc, "var sum = a + b"), first.Line)
}

// A result belongs to the caller: changing it does not change the table, and a result
// does not change when the breakpoint does.
func TestBreakpointResultsAreSnapshots(t *testing.T) {
	s := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	e := s.Engine()
	lines := bpSetLines(t)

	bp, err := e.AddSourceBreakpoint(dbgtest.MainFile, lines.call, 0)
	require.NoError(t, err)
	require.NotEmpty(t, bp.Sites)
	want := bp.Sites[0]
	bp.Sites[0].IP = -1
	bp.Message = "tampered"
	bp.Enabled = false

	got := bpMustGet(t, e, bp.ID)
	require.Equal(t, want, got.Sites[0], "the table does not share the slice")
	require.Empty(t, got.Message)
	require.True(t, got.Enabled)

	listed := e.Breakpoints()
	listed[0].Sites[0].IP = -2
	require.Equal(t, want, bpMustGet(t, e, bp.ID).Sites[0])

	// A result taken before a change keeps what it was.
	before := bpMustGet(t, e, bp.ID)
	require.NoError(t, e.SetBreakpointEnabled(bp.ID, false))
	require.True(t, before.Enabled)
	require.False(t, bpMustGet(t, e, bp.ID).Enabled)
}

// The function breakpoints are replaced as a set, keyed by the name as it was written:
// a name that was asked for again keeps its id, whether or not it verified.
func TestSetFunctionBreakpointsKeepsTheIdsOfUnchangedNames(t *testing.T) {
	s := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	e := s.Engine()

	set := func(names ...string) []debugger.Breakpoint {
		t.Helper()
		got, err := e.SetFunctionBreakpoints(names)
		require.NoError(t, err)
		require.Len(t, got, len(names))
		for i, bp := range got {
			require.Equal(t, names[i], bp.ReqFunc)
			require.Equal(t, debugger.BreakpointFunction, bp.Kind)
		}
		return got
	}

	first := set("add", "nothing")
	require.Equal(t, []debugger.BreakpointID{1, 2}, bpIDs(first))
	require.True(t, first[0].Verified, first[0].Message)
	require.False(t, first[1].Verified)
	require.Equal(t, 1, e.PatchedSitesForTest())

	second := set("nothing", "add", "main")
	require.Equal(t, []debugger.BreakpointID{2, 1, 3}, bpIDs(second))
	require.True(t, second[2].Verified, second[2].Message)
	require.Equal(t, 2, e.PatchedSitesForTest())

	// Another spelling of the same function is another breakpoint.
	third := set("add", "main.add")
	require.Equal(t, []debugger.BreakpointID{1, 4}, bpIDs(third))
	require.Equal(t, third[0].Sites, third[1].Sites)
	require.Equal(t, 1, e.PatchedSitesForTest(), "one patch for the two")

	require.Equal(t, []debugger.BreakpointID{1}, bpIDs(set("add")))
	require.Equal(t, 1, e.PatchedSitesForTest())
}

// The instruction breakpoints are replaced as a set, keyed by the address.
func TestSetInstructionBreakpointsKeepsTheIdsOfUnchangedAddresses(t *testing.T) {
	s := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	e := s.Engine()
	add := s.FnNamed("add")
	main := s.FnNamed("main")
	snap := bpSnapshot(s.Program())

	a0, err := e.Index().Addr(add, 0)
	require.NoError(t, err)
	a1, err := e.Index().Addr(add, 1)
	require.NoError(t, err)
	m0, err := e.Index().Addr(main, 0)
	require.NoError(t, err)

	set := func(addrs ...uint64) []debugger.Breakpoint {
		t.Helper()
		got, err := e.SetInstructionBreakpoints(addrs)
		require.NoError(t, err)
		require.Len(t, got, len(addrs))
		for i, bp := range got {
			require.Equal(t, addrs[i], bp.ReqAddr)
			require.Equal(t, debugger.BreakpointInstruction, bp.Kind)
			require.True(t, bp.Verified, bp.Message)
			require.Equal(t, addrs[i], bp.Addr)
		}
		return got
	}

	first := set(a0, a1)
	require.Equal(t, []debugger.BreakpointID{1, 2}, bpIDs(first))
	bpRequirePatchedExactly(t, s, first...)
	second := set(a1, m0, a0)
	require.Equal(t, []debugger.BreakpointID{2, 3, 1}, bpIDs(second))
	bpRequirePatchedExactly(t, s, second...)
	third := set(m0)
	require.Equal(t, []debugger.BreakpointID{3}, bpIDs(third))
	bpRequirePatchedExactly(t, s, third...)
	set()
	bpRequireUntouched(t, snap)
}

// Deleting breakpoints is all or nothing: an id that is not a breakpoint is an error
// that names it, and nothing is deleted. An id that is listed twice is deleted once.
// Enabling or disabling an id that is not a breakpoint is the same error.
func TestDeleteAndEnableOfBreakpointsThatDoNotExist(t *testing.T) {
	s := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	e := s.Engine()
	lines := bpSetLines(t)
	got := bpSetLinesOf(t, e, lines.sum, lines.ret, lines.call)

	err := e.DeleteBreakpoints(got[0].ID, 99)
	require.ErrorIs(t, err, debugger.ErrNoSuchBreakpoint)
	require.ErrorContains(t, err, "99")
	require.Len(t, e.Breakpoints(), 3, "nothing was deleted")
	bpRequirePatchedExactly(t, s, got...)

	err = e.DeleteBreakpoints(98, 99, 98)
	require.ErrorIs(t, err, debugger.ErrNoSuchBreakpoint)
	require.ErrorContains(t, err, "98")
	require.ErrorContains(t, err, "99")

	require.NoError(t, e.DeleteBreakpoints(got[0].ID, got[0].ID, got[1].ID))
	require.Equal(t, []debugger.BreakpointID{got[2].ID}, bpIDs(e.Breakpoints()))
	bpRequirePatchedExactly(t, s, got[2])

	require.NoError(t, e.DeleteBreakpoints(), "nothing to delete")
	require.ErrorIs(t, e.SetBreakpointEnabled(got[0].ID, true), debugger.ErrNoSuchBreakpoint, "it was deleted")
	require.ErrorIs(t, e.SetBreakpointEnabled(0, true), debugger.ErrNoSuchBreakpoint, "zero is none")

	_, ok := e.Breakpoint(0)
	require.False(t, ok)
	_, ok = e.Breakpoint(got[0].ID)
	require.False(t, ok)
}

// ClearBreakpoints deletes the breakpoints of every kind and puts every instruction
// back.
func TestClearBreakpointsOfEveryKind(t *testing.T) {
	s := dbgtest.New(t, bpSetSrc, dbgtest.NoRun())
	e := s.Engine()
	lines := bpSetLines(t)
	snap := bpSnapshot(s.Program())

	bpSetLinesOf(t, e, lines.sum, lines.call)
	_, err := e.AddFunctionBreakpoint("main")
	require.NoError(t, err)
	_, err = e.AddFunctionBreakpoint("nothing")
	require.NoError(t, err)
	addr, err := e.Index().Addr(s.FnNamed("add"), 2)
	require.NoError(t, err)
	_, err = e.AddInstructionBreakpoint(addr)
	require.NoError(t, err)
	require.Len(t, e.Breakpoints(), 5)
	require.NotEmpty(t, bpPatched(s.Program()))

	require.NoError(t, e.ClearBreakpoints())
	require.Empty(t, e.Breakpoints())
	require.Zero(t, e.PatchedSitesForTest())
	bpRequireUntouched(t, snap)

	// Ids are not reused after it.
	bp, err := e.AddSourceBreakpoint(dbgtest.MainFile, lines.sum, 0)
	require.NoError(t, err)
	require.Equal(t, debugger.BreakpointID(6), bp.ID)
}

// The kinds and their names.
func TestBreakpointKindNames(t *testing.T) {
	require.Equal(t, "source", debugger.BreakpointSource.String())
	require.Equal(t, "function", debugger.BreakpointFunction.String())
	require.Equal(t, "instruction", debugger.BreakpointInstruction.String())
	require.Contains(t, debugger.BreakpointKind(99).String(), "99")
}
