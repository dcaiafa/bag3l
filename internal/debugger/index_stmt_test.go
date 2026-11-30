package debugger_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// indexWant is what a source breakpoint is expected to bind to.
type indexWant struct {
	// Line and Col are the position that was bound.
	Line, Col int

	// Fn is the display name of the function of every site, and Sites the number
	// of sites. Sites 0 means one.
	Fn    string
	Sites int
}

// indexRequireBound resolves file:line:col and checks the position that it binds
// to and its sites. It also checks what every binding promises: each site is a
// statement start with exactly this position, and the sites are ordered.
func indexRequireBound(
	t *testing.T,
	ix *debugger.ProgramIndex,
	file string,
	line, col int,
	want indexWant,
) debugger.StmtPos {
	t.Helper()

	pos, err := ix.ResolveLine(file, line, col)
	require.NoError(t, err, "%s:%d:%d", file, line, col)

	require.Equal(t, [2]int{want.Line, want.Col}, [2]int{pos.Line, pos.Col},
		"%s:%d:%d binds to %d:%d", file, line, col, pos.Line, pos.Col)
	nsites := max(want.Sites, 1)
	require.Len(t, pos.Sites, nsites, "%s:%d:%d", file, line, col)

	for i, site := range pos.Sites {
		require.Equal(t, want.Fn, indexFnName(site.Fn), "%s:%d:%d site %d", file, line, col, i)

		loc, ok := ix.LocationOf(site.Fn, site.IP)
		require.True(t, ok, "site %d", i)
		require.True(t, loc.Stmt, "site %d is not a statement start", i)
		require.Equal(t, [3]any{pos.File, pos.Line, pos.Col},
			[3]any{loc.File, loc.Line, loc.Col}, "site %d", i)
		require.Equal(t, site.IP, loc.IP, "site %d", i)

		if i > 0 {
			prev := pos.Sites[i-1]
			if prev.Fn == site.Fn {
				require.Greater(t, site.IP, prev.IP, "the sites of a function are in ip order")
			}
		}
	}
	return pos
}

func TestIndexResolveLineBindingRules(t *testing.T) {
	src := indexSrcSingle
	prog, ix := indexBuildSource(t, src)
	_ = prog
	const file = btesting.MainFile

	// The statements of `var a = 0; var b = 0` and of `a = 1; b = 2`, which are two
	// on a line.
	lineVars, colVarA := indexPosOf(t, src, "var a = 0")
	_, colVarB := indexPosOf(t, src, "var b = 0")
	lineAssign, colAssignA := indexPosOf(t, src, "a = 1; b = 2")
	_, colAssignB := indexPosOf(t, src, "b = 2")

	// The one-line lambda: the pipeline statement and, inside it, the statement of
	// the body of the lambda.
	lineInline, colPipe := indexPosOf(t, src, "xs | filter(func(x) { return x > 2 })")
	_, colInlineBody := indexPosOf(t, src, "return x > 2")
	_, colInlineFunc := indexPosOf(t, src, "func(x) { return x > 2 }")

	// The lambda of several lines.
	lineMulti, colMultiPipe := indexPosOf(t, src, "xs | filter(func(x) {\n")
	_, colMultiFunc := indexPosOf(t, src, "func(x) {\n")
	lineMultiVar, colMultiVar := indexPosOf(t, src, "var y = x")
	lineMultiRet, colMultiRet := indexPosOf(t, src, "return y > 2")
	lineMultiEnd := indexLineOf(t, src, "\t}) | print\n")

	// The loops on one line each.
	lineFor, colFor := indexPosOf(t, src, "for x in xs { print(x) }")
	_, colForBody := indexPosOf(t, src, "print(x) }")
	lineWhile, colWhile := indexPosOf(t, src, "while n < 2 { n++ }")
	_, colWhileBody := indexPosOf(t, src, "n++")

	lineIf, colIf := indexPosOf(t, src, "if a == 1 {")
	lineElseIf, colElseIf := indexPosOf(t, src, "else if a == 2 {")
	lineElse := indexLineOf(t, src, "} else {\n")
	linePrintOther, colPrintOther := indexPosOf(t, src, `print("other")`)
	lineDefer, colDefer := indexPosOf(t, src, `defer print("bye")`)
	_, colDeferCall := indexPosOf(t, src, `print("bye")`)

	lineG, colG := indexPosOf(t, src, "var g = 5")
	lineH := indexLineOf(t, src, "var h")
	lineAdd := indexLineOf(t, src, "return a + b")
	lineDecls := indexLineOf(t, src, "func decls() {")
	lineGen, colGen := indexPosOf(t, src, "for i in range(n) {")
	lineYield, colYield := indexPosOf(t, src, "yield i")
	lineLifted, colLifted := indexPosOf(t, src, "var f = func() { return p }")
	_, colLiftedBody := indexPosOf(t, src, "return p")
	lineEmpty := indexLineOf(t, src, "func empty() {}")

	tests := []struct {
		name      string
		line, col int
		want      indexWant
	}{
		// Without a column, the statement start on the line with the smallest column.
		{"first of two statements on a line", lineVars, 0, indexWant{lineVars, colVarA, "main", 0}},
		{"first of two assignments", lineAssign, 0, indexWant{lineAssign, colAssignA, "main", 0}},
		{"a statement inside a function", lineAdd, 0, indexWant{lineAdd, 2, "add", 0}},
		{"a statement of the package", lineG, 0, indexWant{lineG, colG, "$init", 0}},

		// With a column, the statement start at or after it, on the line.
		{"column 1 is at or before the first", lineVars, 1, indexWant{lineVars, colVarA, "main", 0}},
		{"the column of the first", lineVars, colVarA, indexWant{lineVars, colVarA, "main", 0}},
		{"inside the first selects the second", lineVars, colVarA + 1, indexWant{lineVars, colVarB, "main", 0}},
		{"the column of the second", lineVars, colVarB, indexWant{lineVars, colVarB, "main", 0}},
		{"the column of the first assignment", lineAssign, colAssignA, indexWant{lineAssign, colAssignA, "main", 0}},
		{"the column of the second assignment", lineAssign, colAssignB, indexWant{lineAssign, colAssignB, "main", 0}},
		{"between the assignments", lineAssign, colAssignA + 3, indexWant{lineAssign, colAssignB, "main", 0}},

		// A column past the last statement of the line binds to the next line that has
		// one, at its smallest column. The position that was bound is reported.
		{"past the last of the line", lineVars, colVarB + 1, indexWant{lineAssign, colAssignA, "main", 0}},
		{"far past the end of the line", lineAssign, 10000, indexWant{lineInline, colPipe, "main", 0}},
		{"the largest column", lineAssign, math.MaxInt, indexWant{lineInline, colPipe, "main", 0}},

		// Inline breakpoints: a column inside the lambda binds to its body.
		{"the pipeline, with no column", lineInline, 0, indexWant{lineInline, colPipe, "main", 0}},
		{"the pipeline, from its column", lineInline, colPipe, indexWant{lineInline, colPipe, "main", 0}},
		{"before the lambda, up to its body", lineInline, colPipe + 1, indexWant{lineInline, colInlineBody, "$anon", 0}},
		{"on the lambda", lineInline, colInlineFunc, indexWant{lineInline, colInlineBody, "$anon", 0}},
		{"on the body of the lambda", lineInline, colInlineBody, indexWant{lineInline, colInlineBody, "$anon", 0}},
		{"past the body of the lambda", lineInline, colInlineBody + 1, indexWant{lineMulti, colMultiPipe, "main", 0}},

		// A lambda of several lines: a column in its header, past the pipeline, binds
		// to the first statement of the body, on the next line.
		{"the pipeline of the long lambda", lineMulti, 0, indexWant{lineMulti, colMultiPipe, "main", 0}},
		{"the header of the long lambda", lineMulti, colMultiFunc, indexWant{lineMultiVar, colMultiVar, "$anon", 0}},
		{"the first line of the body", lineMultiVar, 0, indexWant{lineMultiVar, colMultiVar, "$anon", 0}},
		{"a column of the first line of the body", lineMultiVar, colMultiVar, indexWant{lineMultiVar, colMultiVar, "$anon", 0}},
		{"a column inside the first line of the body", lineMultiVar, colMultiVar + 2, indexWant{lineMultiRet, colMultiRet, "$anon", 0}},
		{"a column of the last line of the body", lineMultiRet, colMultiRet, indexWant{lineMultiRet, colMultiRet, "$anon", 0}},
		{"the last line of the body", lineMultiRet, 1, indexWant{lineMultiRet, colMultiRet, "$anon", 0}},
		{"inside the last line of the body", lineMultiRet, colMultiRet + 1, indexWant{lineFor, colFor, "main", 2}},
		{"the end of the long lambda", lineMultiEnd, 0, indexWant{lineFor, colFor, "main", 2}},

		// A `for` header is a statement start at two ips, where the loop is entered and
		// where `continue` lands, and a breakpoint on it stops at both.
		{"the header of a for", lineFor, 0, indexWant{lineFor, colFor, "main", 2}},
		{"the header of a for, from its column", lineFor, colFor, indexWant{lineFor, colFor, "main", 2}},
		{"the body of a for", lineFor, colFor + 1, indexWant{lineFor, colForBody, "main", 0}},
		{"the body of a for, from its column", lineFor, colForBody, indexWant{lineFor, colForBody, "main", 0}},

		// A `while` header is reached from the back edge of the loop, at one ip.
		{"the header of a while", lineWhile, 0, indexWant{lineWhile, colWhile, "main", 0}},
		{"the body of a while", lineWhile, colWhile + 1, indexWant{lineWhile, colWhileBody, "main", 0}},

		// An `else if` is a statement of its own, which starts at the `else`.
		{"if", lineIf, 0, indexWant{lineIf, colIf, "main", 0}},
		{"else if", lineElseIf, 0, indexWant{lineElseIf, colElseIf, "main", 0}},
		{"else has no statement", lineElse, 0, indexWant{linePrintOther, colPrintOther, "main", 0}},

		// A defer is a statement of the function and its deferred call a statement of
		// the thunk, on one line.
		{"the defer", lineDefer, 0, indexWant{lineDefer, colDefer, "main", 0}},
		{"the deferred call", lineDefer, colDefer + 1, indexWant{lineDefer, colDeferCall, "$defer", 0}},

		// A generator's body is a function of its own, entered by a for header like any
		// other.
		{"the for of a generator", lineGen, 0, indexWant{lineGen, colGen, "$anon", 2}},
		{"the yield", lineYield, 0, indexWant{lineYield, colYield, "$anon", 0}},

		// A lambda in a statement.
		{"the statement of a lambda", lineLifted, 0, indexWant{lineLifted, colLifted, "lifted", 0}},
		{"the body of a lambda", lineLifted, colLifted + 1, indexWant{lineLifted, colLiftedBody, "$anon", 0}},

		// A line with no statement start binds to the next line that has one.
		{"a comment before the code", 1, 0, indexWant{lineG, colG, "$init", 0}},
		{"a blank line before the code", 2, 0, indexWant{lineG, colG, "$init", 0}},
		{"a variable without an initializer", lineH, 0, indexWant{lineAdd, 2, "add", 0}},
		{"the line of a package-level function", lineAdd - 1, 0, indexWant{lineAdd, 2, "add", 0}},
		{"an empty function", lineEmpty, 0, indexWant{lineGen, colGen, "$anon", 2}},
		{"a function of declarations", lineDecls, 0, indexWant{lineGen, colGen, "$anon", 2}},
		{"a column on a line with no statement", lineH, 50, indexWant{lineAdd, 2, "add", 0}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			indexRequireBound(t, ix, file, tc.line, tc.col, tc.want)
		})
	}
}

func TestIndexResolveLineForHeaderSites(t *testing.T) {
	src := indexSrcSingle
	prog, ix := indexBuildSource(t, src)

	line, col := indexPosOf(t, src, "for x in xs { print(x) }")
	pos, err := ix.ResolveLine(btesting.MainFile, line, col)
	require.NoError(t, err)
	require.Len(t, pos.Sites, 2)

	// Both are in main, at different ips, and both are reached by the header: the
	// first by the entry of the loop, the second by `continue` and the end of the
	// body. What both start is the call that fetches the next element or makes the
	// iterator, the load of a function from the global package.
	main := indexFnNamed(t, prog, "main", vm.FnKindFunc)
	entry, next := pos.Sites[0], pos.Sites[1]
	require.Same(t, main, entry.Fn)
	require.Same(t, main, next.Fn)
	require.Less(t, entry.IP, next.IP)
	instrs := main.Instrs()
	require.Equal(t, vm.OpLoadLiteral, instrs[entry.IP].Op())
	require.Equal(t, vm.OpLoadLiteral, instrs[next.IP].Op())

	// The body of the loop is between them.
	body, err := ix.ResolveLine(btesting.MainFile, line, col+1)
	require.NoError(t, err)
	require.Len(t, body.Sites, 1)
	require.Greater(t, body.Sites[0].IP, entry.IP)
	require.Less(t, body.Sites[0].IP, next.IP)

	// The while header is one ip: the back edge jumps to it.
	line, col = indexPosOf(t, src, "while n < 2 { n++ }")
	pos, err = ix.ResolveLine(btesting.MainFile, line, col)
	require.NoError(t, err)
	require.Len(t, pos.Sites, 1)
}

func TestIndexResolveLineNoStatement(t *testing.T) {
	src := indexSrcSingle
	_, ix := indexBuildSource(t, src)
	const file = btesting.MainFile

	lastStmt := indexLineOf(t, src, "print(add(a, b), g, h)")
	closing := indexLineOf(t, src, "print(add(a, b), g, h)") + 1
	blank := closing + 1

	// Nothing follows the last statement: the closing brace, the blank line at the
	// end of the file, the lines past it, and a column past the last statement.
	for _, tc := range []struct {
		name      string
		line, col int
	}{
		{"the closing brace of the last function", closing, 0},
		{"the blank line at the end of the file", blank, 0},
		{"past the end of the file", blank + 100, 0},
		{"a huge line", math.MaxInt, 0},
		{"past the last statement, with a column", lastStmt, 1000},
		{"past the last statement, with the largest column", lastStmt, math.MaxInt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pos, err := ix.ResolveLine(file, tc.line, tc.col)
			require.Error(t, err)
			require.Zero(t, pos)
			require.ErrorIs(t, err, debugger.ErrNoStatement)

			var noStmt *debugger.NoStatementError
			require.ErrorAs(t, err, &noStmt)
			require.Equal(t, file, noStmt.File)
			require.Equal(t, tc.line, noStmt.Line)
			require.Equal(t, tc.col, noStmt.Col)
			require.Contains(t, err.Error(), file)
		})
	}

	// The last statement itself binds.
	indexRequireBound(t, ix, file, lastStmt, 0, indexWant{lastStmt, 2, "main", 0})
}

func TestIndexResolveLineInvalidPosition(t *testing.T) {
	_, ix := indexBuildSource(t, indexSrcSingle)

	// A line below 1 and a negative column are errors, not clamped. A file that is
	// not part of the program is the first thing reported.
	for _, tc := range []struct {
		name      string
		line, col int
	}{
		{"line 0", 0, 0},
		{"a negative line", -1, 0},
		{"a very negative line", math.MinInt, 0},
		{"a negative column", 3, -1},
		{"a very negative column", 3, math.MinInt},
		{"both", -4, -4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pos, err := ix.ResolveLine(btesting.MainFile, tc.line, tc.col)
			require.Zero(t, pos)
			require.ErrorIs(t, err, debugger.ErrInvalidPosition)
			require.NotErrorIs(t, err, debugger.ErrNoStatement)
		})
	}

	_, err := ix.ResolveLine("nothing.b3", 0, 0)
	require.ErrorIs(t, err, debugger.ErrFileNotFound)
}

func TestIndexResolveLineSuffixAndCandidateOfAFile(t *testing.T) {
	_, ix := indexBuild(t, indexTwoPackageFiles(), "main.b3")

	// a.b3 is greet/a.b3 and the position is reported with the recorded path.
	lineHello := indexLineOf(t, indexSrcGreetA, "return prefix + name")
	for _, name := range []string{"a.b3", "greet/a.b3", "./greet/a.b3", "/home/me/proj/greet/a.b3"} {
		pos := indexRequireBound(t, ix, name, lineHello, 0, indexWant{lineHello, 2, "hello", 0})
		require.Equal(t, indexGreetA, pos.File, name)
	}

	// The initializers of the variables of every file of the package are statements
	// of $init, each in the position of its file.
	lineA, colA := indexPosOf(t, indexSrcGreetA, "var prefix")
	posA := indexRequireBound(t, ix, "a.b3", lineA, 0, indexWant{lineA, colA, "$init", 0})
	require.Equal(t, indexGreetA, posA.File)

	lineB, colB := indexPosOf(t, indexSrcGreetB, "var suffix")
	posB := indexRequireBound(t, ix, "b.b3", lineB, 0, indexWant{lineB, colB, "$init", 0})
	require.Equal(t, indexGreetB, posB.File)
	require.Same(t, posA.Sites[0].Fn, posB.Sites[0].Fn, "one $init for the package")
	require.NotEqual(t, posA.Sites[0].IP, posB.Sites[0].IP)

	// A line of b.b3 is bound within b.b3, never to the next line of another file.
	lineBye := indexLineOf(t, indexSrcGreetB, "return name + suffix")
	indexRequireBound(t, ix, "b.b3", lineB+1, 0, indexWant{lineBye, 2, "bye", 0})
	_, err := ix.ResolveLine("b.b3", lineBye+1, 0)
	require.ErrorIs(t, err, debugger.ErrNoStatement)

	// An empty file has no statement.
	_, err = ix.ResolveLine("empty.b3", 1, 0)
	require.ErrorIs(t, err, debugger.ErrNoStatement)
	var noStmt *debugger.NoStatementError
	require.ErrorAs(t, err, &noStmt)
	require.Equal(t, indexGreetEmpty, noStmt.File)

	// The main file.
	lineMain, colMain := indexPosOf(t, indexSrcTwoMain, "print(greet")
	indexRequireBound(t, ix, "main.b3", lineMain, 0, indexWant{lineMain, colMain, "main", 0})
}

func TestIndexResolveLineScript(t *testing.T) {
	src := indexSrcScript
	_, ix := indexBuildSource(t, src)
	const file = btesting.MainFile

	// The statements of the script, and the ones of its functions, which are closures
	// of the main the compiler wraps the script in.
	lineVar, colVar := indexPosOf(t, src, "var xs")
	lineHelper := indexLineOf(t, src, "return n + 1")
	lineFor, colFor := indexPosOf(t, src, "for x in xs { total += helper(x) }")
	_, colForBody := indexPosOf(t, src, "total += helper(x)")
	lineLambda, colLambda := indexPosOf(t, src, "xs | map(.name)")
	_, colShort := indexPosOf(t, src, ".name")
	lineLast := indexLineOf(t, src, "print(other(), total)")

	indexRequireBound(t, ix, file, 1, 0, indexWant{lineVar, colVar, "main", 0})
	indexRequireBound(t, ix, file, lineHelper, 0, indexWant{lineHelper, 2, "helper", 0})
	indexRequireBound(t, ix, file, lineFor, 0, indexWant{lineFor, colFor, "main", 2})
	indexRequireBound(t, ix, file, lineFor, colFor+1, indexWant{lineFor, colForBody, "main", 0})
	indexRequireBound(t, ix, file, lineLambda, 0, indexWant{lineLambda, colLambda, "main", 0})
	indexRequireBound(t, ix, file, lineLambda, colLambda+1, indexWant{lineLambda, colShort, "$anon", 0})

	// The blank line and the comment after the last statement have nothing after
	// them.
	_, err := ix.ResolveLine(file, lineLast+1, 0)
	require.ErrorIs(t, err, debugger.ErrNoStatement)
}

func TestIndexLineCandidates(t *testing.T) {
	src := indexSrcSingle
	prog, ix := indexBuildSource(t, src)
	const file = btesting.MainFile

	type cand struct {
		line, col int
		fn        string
		sites     int
	}
	check := func(t *testing.T, got []debugger.StmtPos, want []cand) {
		t.Helper()
		require.Len(t, got, len(want), "%+v", got)
		for i, w := range want {
			require.Equal(t, file, got[i].File)
			require.Equal(t, [2]int{w.line, w.col}, [2]int{got[i].Line, got[i].Col}, "candidate %d", i)
			require.Len(t, got[i].Sites, max(w.sites, 1), "candidate %d", i)
			for _, site := range got[i].Sites {
				require.Equal(t, w.fn, indexFnName(site.Fn), "candidate %d", i)
			}
		}
	}

	lineVars, colVarA := indexPosOf(t, src, "var a = 0")
	_, colVarB := indexPosOf(t, src, "var b = 0")
	lineInline, colPipe := indexPosOf(t, src, "xs | filter(func(x) { return x > 2 })")
	_, colInlineBody := indexPosOf(t, src, "return x > 2")
	lineMulti, colMultiPipe := indexPosOf(t, src, "xs | filter(func(x) {\n")
	lineMultiVar, colMultiVar := indexPosOf(t, src, "var y = x")
	lineMultiRet, colMultiRet := indexPosOf(t, src, "return y > 2")
	lineFor, colFor := indexPosOf(t, src, "for x in xs { print(x) }")
	_, colForBody := indexPosOf(t, src, "print(x) }")
	lineG, colG := indexPosOf(t, src, "var g = 5")

	t.Run("two statements on a line", func(t *testing.T) {
		got, err := ix.LineCandidates(file, lineVars, lineVars)
		require.NoError(t, err)
		check(t, got, []cand{{lineVars, colVarA, "main", 0}, {lineVars, colVarB, "main", 0}})
	})

	t.Run("a lambda on the line", func(t *testing.T) {
		got, err := ix.LineCandidates(file, lineInline, lineInline)
		require.NoError(t, err)
		require.Len(t, got, 2)
		check(t, got[:1], []cand{{lineInline, colPipe, "main", 0}})
		check(t, got[1:], []cand{{lineInline, colInlineBody, "$anon", 0}})
	})

	t.Run("a for header has one candidate with two sites", func(t *testing.T) {
		got, err := ix.LineCandidates(file, lineFor, lineFor)
		require.NoError(t, err)
		require.Len(t, got, 2)
		check(t, got[:1], []cand{{lineFor, colFor, "main", 2}})
		check(t, got[1:], []cand{{lineFor, colForBody, "main", 0}})
	})

	t.Run("a range of lines", func(t *testing.T) {
		got, err := ix.LineCandidates(file, lineMulti, lineMultiRet+1)
		require.NoError(t, err)
		check(t, got, []cand{
			{lineMulti, colMultiPipe, "main", 0},
			{lineMultiVar, colMultiVar, "$anon", 0},
			{lineMultiRet, colMultiRet, "$anon", 0},
		})
	})

	t.Run("lines with nothing", func(t *testing.T) {
		got, err := ix.LineCandidates(file, 1, 2)
		require.NoError(t, err)
		require.Empty(t, got)
		require.Nil(t, got)
	})

	t.Run("a range that starts below the first line", func(t *testing.T) {
		got, err := ix.LineCandidates(file, -5, lineG)
		require.NoError(t, err)
		check(t, got, []cand{{lineG, colG, "$init", 0}})

		got, err = ix.LineCandidates(file, math.MinInt, lineG)
		require.NoError(t, err)
		check(t, got, []cand{{lineG, colG, "$init", 0}})
	})

	t.Run("an empty range", func(t *testing.T) {
		got, err := ix.LineCandidates(file, lineG+1, lineG)
		require.NoError(t, err)
		require.Nil(t, got)

		got, err = ix.LineCandidates(file, 10, -10)
		require.NoError(t, err)
		require.Nil(t, got)
	})

	t.Run("a range past the end", func(t *testing.T) {
		got, err := ix.LineCandidates(file, 10000, math.MaxInt)
		require.NoError(t, err)
		require.Nil(t, got)
	})

	t.Run("a suffix of the file", func(t *testing.T) {
		got, err := ix.LineCandidates("./main.b3", lineVars, lineVars)
		require.NoError(t, err)
		require.Len(t, got, 2)
	})

	// The candidates of the whole file are the statement starts of every function:
	// no statement is lost and none is made up, whatever the order they are in.
	t.Run("the whole file", func(t *testing.T) {
		got, err := ix.LineCandidates(file, 1, math.MaxInt)
		require.NoError(t, err)

		type site struct {
			fn *vm.Fn
			ip int
		}
		have := map[site][3]int{}
		for i, c := range got {
			if i > 0 {
				prev := got[i-1]
				require.True(t, prev.Line < c.Line || (prev.Line == c.Line && prev.Col < c.Col),
					"sorted, and distinct positions: %d:%d then %d:%d", prev.Line, prev.Col, c.Line, c.Col)
			}
			for _, s := range c.Sites {
				_, dup := have[site{s.Fn, s.IP}]
				require.False(t, dup)
				have[site{s.Fn, s.IP}] = [3]int{c.Line, c.Col, 0}
			}
		}

		want := map[site][3]int{}
		for _, f := range indexAllFns(prog) {
			for _, loc := range f.Fn.Locations() {
				if loc.Stmt && loc.File == file {
					want[site{f.Fn, loc.IP}] = [3]int{loc.Line, loc.Col, 0}
				}
			}
		}
		require.NotEmpty(t, want)
		require.Equal(t, want, have)
	})
}

func TestIndexLineCandidatesAgreeWithResolveLine(t *testing.T) {
	// A breakpoint on any line binds to a position that the candidates of that line,
	// or of the lines after it, list; and the candidates of a line are what
	// ResolveLine binds to when it is asked for each of their columns.
	src := indexSrcSingle
	_, ix := indexBuildSource(t, src)
	const file = btesting.MainFile

	for line := 1; line <= 60; line++ {
		cands, err := ix.LineCandidates(file, line, line)
		require.NoError(t, err)

		for _, c := range cands {
			bound, err := ix.ResolveLine(file, line, c.Col)
			require.NoError(t, err)
			require.Equal(t, c, bound, "line %d", line)
		}
		if len(cands) > 0 {
			first, err := ix.ResolveLine(file, line, 0)
			require.NoError(t, err)
			require.Equal(t, cands[0], first, "line %d", line)
		}
	}
}

func TestIndexLocationOf(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"single": {btesting.MainFile: indexSrcSingle},
		"script": {btesting.MainFile: indexSrcScript},
		"two":    indexTwoPackageFiles(),
	} {
		t.Run(name, func(t *testing.T) {
			prog, ix := indexBuild(t, files, btesting.MainFile)

			checked := 0
			for _, f := range indexAllFns(prog) {
				locs := f.Fn.Locations()
				n := len(f.Fn.Instrs())
				stmts := map[int]bool{}
				for _, l := range locs {
					if l.Stmt {
						stmts[l.IP] = true
					}
				}

				for ip := 0; ip < n; ip++ {
					// The position table rule: the last entry at or before ip.
					var want *vm.LocationInfo
					for i := range locs {
						if locs[i].IP <= ip {
							want = &locs[i]
						}
					}

					got, ok := ix.LocationOf(f.Fn, ip)
					if want == nil {
						require.False(t, ok, "%s ip %d", indexFnName(f.Fn), ip)
						continue
					}
					require.True(t, ok, "%s ip %d", indexFnName(f.Fn), ip)
					require.Equal(t, *want, got, "%s ip %d", indexFnName(f.Fn), ip)
					require.Equal(t, stmts[ip], got.Stmt, "%s ip %d", indexFnName(f.Fn), ip)
					checked++
				}

				// Not an instruction of the function.
				for _, ip := range []int{-1, n, n + 1, math.MaxInt, math.MinInt} {
					_, ok := ix.LocationOf(f.Fn, ip)
					require.False(t, ok, "%s ip %d", indexFnName(f.Fn), ip)
				}
			}
			require.Greater(t, checked, 30)
		})
	}
}

func TestIndexLocationOfNotInProgram(t *testing.T) {
	prog, ix := indexBuildSource(t, indexSrcSingle)
	other := btesting.CompileSource(t, indexSrcSingle)

	// A function of another program, even one compiled from the same text.
	foreign := indexFnNamed(t, other, "add", vm.FnKindFunc)
	_, ok := ix.LocationOf(foreign, 1)
	require.False(t, ok)

	// Nil, and one that is no function of the program, such as a zero one.
	_, ok = ix.LocationOf(nil, 0)
	require.False(t, ok)
	_, ok = ix.LocationOf(new(vm.Fn), 0)
	require.False(t, ok)

	mine := indexFnNamed(t, prog, "add", vm.FnKindFunc)
	_, ok = ix.LocationOf(mine, 1)
	require.True(t, ok)
}

func TestIndexLocationOfSynthesizedCode(t *testing.T) {
	// The code the compiler synthesizes has an entry without a position, which is
	// an entry all the same.
	prog, ix := indexBuildSource(t, indexSrcSingle)
	mainFn := prog.MainFn()
	require.Equal(t, "$main", indexFnName(mainFn))

	loc, ok := ix.LocationOf(mainFn, 0)
	require.True(t, ok)
	require.Equal(t, "", loc.File)
	require.Equal(t, 0, loc.Line)
	require.False(t, loc.Stmt)
}

// PlaceOf is LocationOf for an instruction that has a position, and puts one that the
// compiler synthesized (the code after the call of next in a for, the end of a defer
// thunk) at the nearest position of its function before it, with no column. An
// instruction with none before it, the whole of $main, has no place.
func TestIndexPlaceOf(t *testing.T) {
	prog, ix := indexBuildSource(t, indexSrcSingle)

	placed, unplaced := 0, 0
	for _, f := range indexAllFns(prog) {
		locs := f.Fn.Locations()
		n := len(f.Fn.Instrs())
		for ip := range n {
			where := fmt.Sprintf("%s ip %d", indexFnName(f.Fn), ip)
			got, ok := ix.PlaceOf(f.Fn, ip)
			covering, _ := ix.LocationOf(f.Fn, ip)
			if covering.Line > 0 {
				require.True(t, ok, where)
				require.Equal(t, covering, got, where)
				continue
			}

			var want *vm.LocationInfo
			for i := range locs {
				if locs[i].IP <= ip && locs[i].Line > 0 {
					want = &locs[i]
				}
			}
			if want == nil {
				require.False(t, ok, where)
				unplaced++
				continue
			}
			require.True(t, ok, where)
			require.Equal(t, want.File, got.File, where)
			require.Equal(t, want.Line, got.Line, where)
			require.Zero(t, got.Col, where)
			require.False(t, got.Stmt, where)
			placed++
		}

		for _, ip := range []int{-1, n, n + 1} {
			_, ok := ix.PlaceOf(f.Fn, ip)
			require.False(t, ok, "%s ip %d", indexFnName(f.Fn), ip)
		}
	}
	require.Positive(t, placed, "the program has synthesized code that follows a position")
	require.Positive(t, unplaced, "$main has no position at all")

	_, ok := ix.PlaceOf(nil, 0)
	require.False(t, ok)
}

func TestIndexLocationOfDoesNotAllocate(t *testing.T) {
	prog, ix := indexBuildSource(t, indexSrcSingle)
	fn := indexFnNamed(t, prog, "main", vm.FnKindFunc)
	n := len(fn.Instrs())

	allocs := testing.AllocsPerRun(100, func() {
		for ip := 0; ip < n; ip++ {
			_, _ = ix.LocationOf(fn, ip)
		}
	})
	require.Zero(t, allocs, "LocationOf allocates: it must search the cached table")
}

func TestIndexResolveLineSitesAreACopy(t *testing.T) {
	src := indexSrcSingle
	_, ix := indexBuildSource(t, src)

	line, col := indexPosOf(t, src, "for x in xs { print(x) }")
	first, err := ix.ResolveLine(btesting.MainFile, line, col)
	require.NoError(t, err)
	require.Len(t, first.Sites, 2)

	// Changing what a call returned changes nothing for the next.
	first.Sites[0].IP = -7
	first.Sites[1].Fn = nil
	first.Line = -1
	cands, err := ix.LineCandidates(btesting.MainFile, line, line)
	require.NoError(t, err)
	cands[0].Sites[0].IP = -8
	cands = cands[:0]

	again, err := ix.ResolveLine(btesting.MainFile, line, col)
	require.NoError(t, err)
	require.Equal(t, line, again.Line)
	require.Len(t, again.Sites, 2)
	require.Greater(t, again.Sites[0].IP, 0)
	require.NotNil(t, again.Sites[1].Fn)
	require.Empty(t, cands)
}

func TestIndexResolveLineIsDeterministic(t *testing.T) {
	// The same program compiled twice gives the same answers.
	one := fmt.Sprint(indexBindings(t))
	two := fmt.Sprint(indexBindings(t))
	require.Equal(t, one, two)
}

// indexBindings binds every line of the single-file program, as a list of strings.
func indexBindings(t *testing.T) []string {
	t.Helper()
	_, ix := indexBuildSource(t, indexSrcSingle)

	var out []string
	for line := 1; line <= 52; line++ {
		pos, err := ix.ResolveLine(btesting.MainFile, line, 0)
		if err != nil {
			out = append(out, fmt.Sprintf("%d: %v", line, err))
			continue
		}
		var ips []int
		for _, s := range pos.Sites {
			ips = append(ips, s.IP)
		}
		out = append(out, fmt.Sprintf("%d: %d:%d %v", line, pos.Line, pos.Col, ips))
	}
	return out
}
