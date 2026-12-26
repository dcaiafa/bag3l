package tests

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/vm"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// The tests in this file compile expressions and look at the result, or at the
// error, without running them: what CompileEval says about a scope and a text.

// evalFixtureProg is the program of most of the tests of this file. Its main has
// variables of every kind, and the package a global, a function and an import.
const evalFixtureProg = `var g = 100

func helper(a) { return a * 2 }

func main() {
	var x = 1
	var ys = [1, 2]
	var f = func() { return ys }
	if x > 0 {
		var inner = 2
		print(inner)
	}
	print(x, f, g, helper)
}
`

// evalFixture is a compiled program with a VM, which the globals of its packages need.
type evalFixture struct {
	t    *testing.T
	prog *vm.Program
	main *vm.CompiledPackage
}

func newEvalFixture(t *testing.T, src string) *evalFixture {
	t.Helper()

	prog := newEvalHarness(t).compile(map[string]string{"main.b3": src})
	vm.NewVM(prog)
	return &evalFixture{t: t, prog: prog, main: prog.MainPackage()}
}

// fn returns the one function of the main package called name.
func (f *evalFixture) fn(name string) *vm.Fn {
	f.t.Helper()

	var found *vm.Fn
	for _, lit := range f.main.Fns() {
		if lit.Fn.NameForTest() != name {
			continue
		}
		require.Nil(f.t, found, "more than one function named %s", name)
		found = lit.Fn
	}
	require.NotNil(f.t, found, "no function named %s", name)
	return found
}

// atEpilogue returns the scope of the function name stopped on the return the
// compiler adds to the end of its body, where every variable of the function body
// is in scope.
func (f *evalFixture) atEpilogue(name string) compiler.EvalScope {
	f.t.Helper()

	fn := f.fn(name)
	end := 0
	for _, l := range fn.DebugInfo().Locals {
		end = max(end, l.ScopeEnd)
	}
	require.Positive(f.t, end)
	return compiler.EvalScope{Pkg: f.main, Fn: fn, IP: end - 1}
}

// requireEvalError requires text not to compile in sc, and returns the diagnostics.
func requireEvalError(t *testing.T, sc compiler.EvalScope, text string) []compiler.EvalDiag {
	t.Helper()

	prog, err := compiler.CompileEval(sc, text)
	require.Nil(t, prog, "%q", text)
	var evalErr *compiler.EvalError
	require.ErrorAs(t, err, &evalErr, "%q", text)
	require.NotEmpty(t, evalErr.Diags, "%q", text)
	for _, d := range evalErr.Diags {
		require.GreaterOrEqual(t, d.Line, 1, "%q: %v", text, d)
		require.GreaterOrEqual(t, d.Col, 1, "%q: %v", text, d)
	}
	return evalErr.Diags
}

// evalDiagStrings returns the diagnostics as "line:col: message".
func evalDiagStrings(diags []compiler.EvalDiag) []string {
	var lines []string
	for _, d := range diags {
		lines = append(lines, fmt.Sprintf("%d:%d: %s", d.Line, d.Col, d.Msg))
	}
	return lines
}

func TestCompileEvalWithoutAFrame(t *testing.T) {
	f := newEvalFixture(t, evalFixtureProg)

	// An expression that uses only what the package has compiles with no frame,
	// and needs nothing bound.
	prog, err := compiler.CompileEval(compiler.EvalScope{Pkg: f.main}, `g + helper(1) + len("ab")`)
	require.NoError(t, err)
	require.Empty(t, prog.Captures)
	require.Equal(t, 1, prog.NRet)
	require.NotSame(t, f.main, prog.Fn.Pkg())
	require.Equal(t, "$eval", prog.Fn.Pkg().Name)

	// An assignment to a global too.
	prog, err = compiler.CompileEval(compiler.EvalScope{Pkg: f.main}, "g = 1")
	require.NoError(t, err)
	require.Empty(t, prog.Captures)
	require.Equal(t, 0, prog.NRet)

	// The variables of a function are not there.
	diags := requireEvalError(t, compiler.EvalScope{Pkg: f.main}, "x")
	require.Equal(t, []string{`1:1: Symbol "x" not found.`}, evalDiagStrings(diags))

	// The pseudo-variables of the stop are there.
	prog, err = compiler.CompileEval(compiler.EvalScope{Pkg: f.main, Pseudo: []string{"$ret"}}, "[$ret, g]")
	require.NoError(t, err)
	require.Equal(t, "$ret:pseudo#0", captureSummary(prog))
}

// TestCompileEvalLocalScopeBoundaries checks at which ip a local variable is in
// scope, to the instruction, and that the parameters are not before the prologue
// is over while the package level names are.
func TestCompileEvalLocalScopeBoundaries(t *testing.T) {
	f := newEvalFixture(t, `var g = 100

func main() {
	var before = 0
	if true {
		var inner = 1
		print(inner)
	}
	var after = 2
	print(before, after)
}

func param(p, q) {
	var local = p + q
	var lifted = func() { return q }
	print(local, lifted)
}
`)

	compiles := func(sc compiler.EvalScope, text string) bool {
		_, err := compiler.CompileEval(sc, text)
		if err != nil {
			var evalErr *compiler.EvalError
			require.ErrorAs(t, err, &evalErr)
		}
		return err == nil
	}

	local := func(info vm.FnDebugInfo, name string) vm.LocalInfo {
		for _, l := range info.Locals {
			if l.Name == name {
				return l
			}
		}
		t.Fatalf("no local %s", name)
		return vm.LocalInfo{}
	}

	main := f.fn("main")
	info := main.DebugInfo()
	at := func(ip int) compiler.EvalScope {
		return compiler.EvalScope{Pkg: f.main, Fn: main, IP: ip}
	}

	// A variable is in scope from the instruction after the last store of its
	// declaration, to the end of its block.
	for _, name := range []string{"before", "inner", "after"} {
		l := local(info, name)
		require.Less(t, l.ScopeStart, l.ScopeEnd, name)
		require.False(t, compiles(at(l.ScopeStart-1), name), "%s one before", name)
		require.True(t, compiles(at(l.ScopeStart), name), "%s at the start", name)
		require.True(t, compiles(at(l.ScopeEnd-1), name), "%s at the end", name)
		if name == "inner" {
			require.False(t, compiles(at(l.ScopeEnd), name), "%s after its block", name)
		}
	}

	// The variables that are in scope come back as captures of the right kind.
	after := local(info, "after")
	prog, err := compiler.CompileEval(at(after.ScopeEnd-1), "before + after + g")
	require.NoError(t, err)
	require.Equal(t, "before:local#0 after:local#2", captureSummary(prog))

	// A frame that has not finished its prologue has no parameters, but the names
	// of the package are all there.
	param := f.fn("param")
	pinfo := param.DebugInfo()
	require.Positive(t, pinfo.PrologueEnd)
	inParam := func(ip int) compiler.EvalScope {
		return compiler.EvalScope{Pkg: f.main, Fn: param, IP: ip}
	}
	for _, text := range []string{"p", "q + 1", "p = 2"} {
		require.False(t, compiles(inParam(pinfo.PrologueEnd-1), text), "%q in the prologue", text)
		require.False(t, compiles(inParam(0), text), "%q at 0", text)
		require.False(t, compiles(inParam(-1), text), "%q at -1", text)
	}
	prog, err = compiler.CompileEval(inParam(pinfo.PrologueEnd), "p + q")
	require.NoError(t, err)
	require.Equal(t, "p:param#0 q:param*#1", captureSummary(prog))
	for _, ip := range []int{0, pinfo.PrologueEnd - 1} {
		prog, err = compiler.CompileEval(inParam(ip), `g + len("a")`)
		require.NoError(t, err, "ip %d", ip)
		require.Empty(t, prog.Captures, "ip %d", ip)
	}
}

// TestCompileEvalFileOfAnInstructionWithoutAPosition checks which file's imports an
// expression sees when the position table does not say: the beginning of the thunk
// of a `defer`, which the compiler synthesizes and does not position, is in the file
// of the `defer`, and the beginning of `$init`, which belongs to no file, is in none.
func TestCompileEvalFileOfAnInstructionWithoutAPosition(t *testing.T) {
	f := newEvalFixture(t, `import up "str"

func d() {
	defer print(1)
}

func main() { d() }
`)

	var thunk, init *vm.Fn
	for _, lit := range f.main.Fns() {
		switch {
		case lit.Fn.DebugInfo().Kind == vm.FnKindDeferThunk:
			thunk = lit.Fn
		case lit.Fn.NameForTest() == "$init":
			init = lit.Fn
		}
	}
	require.NotNil(t, thunk)
	require.NotNil(t, init)

	// The first instruction of the thunk has no position, and the declaration of
	// the thunk is the `defer`, in main.b3, which has the import.
	require.Empty(t, thunk.Locations()[0].File)
	require.Equal(t, "main.b3", thunk.DebugInfo().DeclPos.File)
	_, err := compiler.CompileEval(compiler.EvalScope{Pkg: f.main, Fn: thunk, IP: 0}, `up.to_upper("a")`)
	require.NoError(t, err)

	// The first instruction of `$init` has no position either, and `$init` is
	// declared nowhere: the imports of a file are not there, those of the package
	// are.
	require.Empty(t, init.Locations()[0].File)
	require.Equal(t, vm.SourcePos{}, init.DebugInfo().DeclPos)
	diags := requireEvalError(t, compiler.EvalScope{Pkg: f.main, Fn: init, IP: 0}, `up.to_upper("a")`)
	require.Equal(t, []string{`1:1: Symbol "up" not found.`}, evalDiagStrings(diags))
	_, err = compiler.CompileEval(compiler.EvalScope{Pkg: f.main, Fn: init, IP: 0}, `str.to_upper("a")`)
	require.NoError(t, err)
}

// TestCompileEvalFunctionWithoutADebugTable checks that a function that was created
// and never emitted, which has no table, is a scope with no variables.
func TestCompileEvalFunctionWithoutADebugTable(t *testing.T) {
	// The compiler used to create such functions (see
	// TestFnDebugInfoToleratesFunctionsWithoutOne), and no longer does, so the
	// package is made by hand: a function the emitter creates and nothing pushes is
	// never emitted. Like every package that has code, it depends on the builtins.
	f := newEvalFixture(t, evalFixtureProg)
	var global *vm.CompiledPackage
	for _, dep := range f.main.Deps[1:] {
		if dep.Name == "$global" {
			global = dep
		}
	}
	require.NotNil(t, global)

	emitter := vm.NewEmitter()
	orphanLit := emitter.NewFn("orphan")
	pkg := emitter.ToCompiledPackage()
	pkg.Name = "orphans"
	pkg.Deps = []*vm.CompiledPackage{pkg, global}
	orphan := pkg.Literals[orphanLit].(*vm.Fn)
	require.Equal(t, vm.FnKindUnknown, orphan.DebugInfo().Kind)

	sc := compiler.EvalScope{Pkg: pkg, Fn: orphan, IP: 3}
	prog, err := compiler.CompileEval(sc, `len("ab") + 1`)
	require.NoError(t, err)
	require.Empty(t, prog.Captures)

	diags := requireEvalError(t, sc, "a")
	require.Equal(t, []string{`1:1: Symbol "a" not found.`}, evalDiagStrings(diags))
}

func TestCompileEvalErrors(t *testing.T) {
	f := newEvalFixture(t, evalFixtureProg)
	sc := f.atEpilogue("main")

	tests := []struct {
		name string
		text string
		want []string
	}{
		{"unknown name", "nosuch + 1", []string{`1:1: Symbol "nosuch" not found.`}},
		{"unknown name, later in the line", "x + nosuch", []string{`1:5: Symbol "nosuch" not found.`}},
		{"unknown name, second line", "x +\n  nosuch2", []string{`2:3: Symbol "nosuch2" not found.`}},
		{"unknown name in a lambda", "(func() { return nosuch })()", []string{`1:18: Symbol "nosuch" not found.`}},
		{"unknown member of a package", `str.nosuch("a")`, []string{`1:1: nosuch not declared by package str`}},
		{"import as a value", "str", []string{`1:1: str is an import, and cannot be used as a value`}},
		{"unknown pseudo-variable", "$ret", []string{`1:1: unknown debugger variable $ret`}},
		{"underscore", "_", []string{`1:1: _ cannot be used as a value`}},

		{"syntax error", "x +", []string{`1:4: unexpected EOF`}},
		{"unbalanced", "(1 + 2", []string{`1:7: unexpected SEMICOLON`}},
		{"unexpected token", "x = = 1", []string{`1:5: unexpected ASSIGN`}},
		{"lexical error", "x @ 1", []string{`1:3: unexpected character '@'`}},
		{"syntax error, second line", "x +\n)", []string{`2:1: unexpected CPAREN`}},

		{"no text", "", []string{`1:1: expected an expression or an assignment`}},
		{"blank text", "  \n\t ", []string{`1:1: expected an expression or an assignment`}},
		{"only a comment", "// x", []string{`1:1: expected an expression or an assignment`}},
		{"two statements", "1; 2", []string{`1:4: only an expression or an assignment can be evaluated: there is more than one statement`}},
		{"two lines", "1\n2", []string{`2:1: only an expression or an assignment can be evaluated: there is more than one statement`}},
		{"declaration", "var z = 1", []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"function", "func z() {}", []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"return", "return 1", []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"if", "if true { x }", []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"for", "for i in range(1, 3) { }", []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"while", "while false { }", []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"match", "match 1 { }", []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"throw", "throw 1", []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"defer", "defer print(1)", []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"break", "break", []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"yield", "yield 1", []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"try", "try { } catch { }", []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"import", `import "str"`, []string{`1:1: only an expression or an assignment can be evaluated`}},
		{"directive", "!param p", []string{`1:1: only an expression or an assignment can be evaluated`}},

		// The name is not reported a second time, as one that is declared twice.
		{"match, a name in each of several patterns", "(func() { match ys { [1, var a], [2, var a] { return a } } })()",
			[]string{`1:26: a clause with several patterns cannot declare variables`}},
		{"assignment count", "x = 1, 2", []string{`1:1: Left side of assignment expects 1 values, but right side produces 2 values`}},
		{"compound assignment, two targets", "x, ys += 1", []string{`1:7: Compound assignment requires a single target and value`}},
		{"not an lvalue", "1++", []string{`1:1: Expression is not lvalue`}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			diags := requireEvalError(t, sc, test.text)
			require.Equal(t, test.want, evalDiagStrings(diags))
		})
	}
}

// TestCompileEvalReportsEveryErrorOfThePass checks that all the errors of the pass
// that fails are returned, with the position of each in the text.
func TestCompileEvalReportsEveryErrorOfThePass(t *testing.T) {
	f := newEvalFixture(t, evalFixtureProg)
	sc := f.atEpilogue("main")

	diags := requireEvalError(t, sc, "nosuch1 + nosuch2")
	require.Equal(t, []string{
		`1:1: Symbol "nosuch1" not found.`,
		`1:11: Symbol "nosuch2" not found.`,
	}, evalDiagStrings(diags))

	diags = requireEvalError(t, sc, "x +\n  nosuch1 * \n  (nosuch2 + str)")
	require.Equal(t, []string{
		`2:3: Symbol "nosuch1" not found.`,
		`3:4: Symbol "nosuch2" not found.`,
		`3:14: str is an import, and cannot be used as a value`,
	}, evalDiagStrings(diags))

	// A note the compiler attaches to an error is part of it.
	diags = requireEvalError(t, sc, "(func() { var a = 1; var a = 2 })()")
	require.Equal(t, []string{
		`1:26: there is already something named "a" in the current scope. (1:15: "a" was previously declared here.)`,
	}, evalDiagStrings(diags))

	// The error is the diagnostics, one to a line.
	_, err := compiler.CompileEval(sc, "nosuch1 + nosuch2")
	require.EqualError(t, err, "1:1: Symbol \"nosuch1\" not found.\n1:11: Symbol \"nosuch2\" not found.")
}

// TestCompileEvalReadOnlyRefusals checks that the symbols that cannot be assigned to
// are refused: functions, imports, members of a package, and the pseudo-variables.
func TestCompileEvalReadOnlyRefusals(t *testing.T) {
	f := newEvalFixture(t, evalFixtureProg)
	sc := f.atEpilogue("main")
	sc.Pseudo = []string{"$ret", "$error"}

	tests := []struct {
		name string
		text string
		want string
	}{
		{"package function", "helper = 1", `1:1: helper is read-only and cannot be assigned to`},
		{"builtin function", "len = 1", `1:1: len is read-only and cannot be assigned to`},
		{"import", "str = 1", `1:1: str is an import, and cannot be used as a value`},
		{"member of a package", "str.to_upper = 1", `1:1: cannot assign to module`},
		{"pseudo-variable", "$ret = 5", `1:1: $ret is read-only and cannot be assigned to`},
		{"another pseudo-variable", "$error = nil", `1:1: $error is read-only and cannot be assigned to`},
		{"compound", "helper += 1", `1:1: helper is read-only and cannot be assigned to`},
		{"increment", "$ret++", `1:1: $ret is read-only and cannot be assigned to`},
		{"in a lambda", "(func() { helper = 2 })()", `1:11: helper is read-only and cannot be assigned to`},
		{"pseudo-variable in a lambda", "(func() { $ret = 2 })()", `1:11: $ret is read-only and cannot be assigned to`},
		{"pseudo-variable in a lambda in a lambda", "(func() { return func() { $error++ } })()", `1:27: $error is read-only and cannot be assigned to`},
		{"among several targets", "x, helper = 1, 2", `1:4: helper is read-only and cannot be assigned to`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			diags := requireEvalError(t, sc, test.text)
			require.Equal(t, []string{test.want}, evalDiagStrings(diags))
		})
	}

	// What can be assigned to can still be: a global, a variable, and what a
	// pseudo-variable holds.
	for _, text := range []string{"g = 1", "x = 1", "ys[0] = 1", "$ret.field = 1", "$ret[0] = 1"} {
		_, err := compiler.CompileEval(sc, text)
		require.NoError(t, err, "%q", text)
	}
}

// requireNothingWritten runs f and requires that it writes nothing to the standard
// error, the standard output or the default logger.
func requireNothingWritten(t *testing.T, f func()) {
	t.Helper()

	captured := func(file **os.File) (restore func() string) {
		r, w, err := os.Pipe()
		require.NoError(t, err)
		saved := *file
		*file = w
		var out bytes.Buffer
		done := make(chan struct{})
		go func() {
			io.Copy(&out, r)
			close(done)
		}()
		return func() string {
			*file = saved
			w.Close()
			<-done
			r.Close()
			return out.String()
		}
	}

	var logOut bytes.Buffer
	log.SetOutput(&logOut)
	defer log.SetOutput(os.Stderr)

	stderr := captured(&os.Stderr)
	stdout := captured(&os.Stdout)
	f()
	gotStdout := stdout()
	gotStderr := stderr()

	require.Empty(t, gotStderr, "standard error")
	require.Empty(t, gotStdout, "standard output")
	require.Empty(t, logOut.String(), "the default logger")
}

// TestCompileEvalWritesNothingWhenItFails checks that errors are values: nothing
// reaches the standard error, as the compiler's own do, nor a logger.
func TestCompileEvalWritesNothingWhenItFails(t *testing.T) {
	f := newEvalFixture(t, evalFixtureProg)
	sc := f.atEpilogue("main")

	texts := []string{
		"nosuch + 1", "nosuch1 + nosuch2", "x +", "x @ 1", "", "1; 2", "var z = 1",
		"helper = 1", "str = 1", "str.to_upper = 1", "$ret", "$", "str", "_",
		"(func() { var a = 1; var a = 2 })()", "x = = 1", `"unterminated`,
		"f\"{nosuch}\"", "e`echo {nosuch}`", "(func(a, a) { })()", "x + `",
	}

	var failed int
	requireNothingWritten(t, func() {
		for _, text := range texts {
			_, err := compiler.CompileEval(sc, text)
			if err != nil {
				failed++
			}
		}
	})
	require.Equal(t, len(texts), failed)

	// The capture works: the compiler of a program writes what it finds wrong to the
	// standard error.
	output := captureStderr(t, func() {
		_, err := compile("print(nosuch)")
		require.Error(t, err)
	})
	require.Contains(t, output, `Symbol "nosuch" not found`)
}

// captureStderr returns what f writes to the standard error.
func captureStderr(t *testing.T, f func()) string {
	t.Helper()

	r, w, err := os.Pipe()
	require.NoError(t, err)
	saved := os.Stderr
	os.Stderr = w
	var out bytes.Buffer
	done := make(chan struct{})
	go func() {
		io.Copy(&out, r)
		close(done)
	}()

	f()

	os.Stderr = saved
	w.Close()
	<-done
	r.Close()
	return out.String()
}

// packageSnapshot is what describes a compiled package and its functions, to see if
// anything changed it.
type packageSnapshot struct {
	literals   int
	symbols    map[string]int
	deps       []*vm.CompiledPackage
	debugInfo  string
	fnInfos    []string
	locations  []int
	numGlobals int
}

func snapshotPackage(pkg *vm.CompiledPackage) packageSnapshot {
	s := packageSnapshot{
		literals:  len(pkg.Literals),
		symbols:   maps.Clone(pkg.Symbols),
		deps:      append([]*vm.CompiledPackage(nil), pkg.Deps...),
		debugInfo: fmt.Sprintf("%+v", pkg.DebugInfo()),
	}
	for _, lit := range pkg.Fns() {
		s.fnInfos = append(s.fnInfos, fmt.Sprintf("%d %+v", lit.Index, lit.Fn.DebugInfo()))
		s.locations = append(s.locations, len(lit.Fn.Locations()))
	}
	return s
}

// TestCompileEvalLeavesThePackageAlone checks that compiling, whether it succeeds or
// fails, changes nothing of the package of the frame, its functions or the program.
func TestCompileEvalLeavesThePackageAlone(t *testing.T) {
	f := newEvalFixture(t, evalFixtureProg)
	sc := f.atEpilogue("main")

	var before []packageSnapshot
	for _, pkg := range f.prog.Packages {
		before = append(before, snapshotPackage(pkg))
	}
	packages := append([]*vm.CompiledPackage(nil), f.prog.Packages...)

	for _, text := range []string{
		"x + len(ys) + g + helper(1)",
		"(func() { x = x + 1; g = g + 1; return ys })()",
		`str.to_upper("a") + "b"`,
		"ys | map(&v -> v + x) | sum",
		"x = 5",
		"nosuch + 1",
		"x +",
		"helper = 1",
		"str.to_upper = 1",
		"(func() { var a = 1; var a = 2 })()",
		"1; 2",
	} {
		_, _ = compiler.CompileEval(sc, text)
	}

	require.Equal(t, packages, f.prog.Packages)
	for i, pkg := range f.prog.Packages {
		require.Equal(t, before[i], snapshotPackage(pkg), pkg.Name)
	}
}

// TestCompileEvalDoesNotGrowThePackage checks that the thousandth evaluation does
// not leave anything in the package of the frame, the way evaluations that were
// compiled into it would: the code of an evaluation is in the eval package, which
// goes with it.
func TestCompileEvalDoesNotGrowThePackage(t *testing.T) {
	f := newEvalFixture(t, evalFixtureProg)
	sc := f.atEpilogue("main")
	literals := len(f.main.Literals)
	symbols := len(f.main.Symbols)

	for i := 0; i < 1000; i++ {
		prog, err := compiler.CompileEval(sc, `x + helper(1) + (func() { return len("ab") + g })()`)
		require.NoError(t, err)
		require.NotSame(t, f.main, prog.Fn.Pkg())
		require.Len(t, prog.Captures, 1)
	}
	require.Equal(t, literals, len(f.main.Literals))
	require.Equal(t, symbols, len(f.main.Symbols))
}

// TestCompileEvalProgramOwnsItsCode checks the eval package: it is its own package,
// not the frame's, which reaches the frame's package through its dependencies, so
// the functions of the frame's package and its imports are the ones it has.
func TestCompileEvalProgramOwnsItsCode(t *testing.T) {
	f := newEvalFixture(t, evalFixtureProg)
	sc := f.atEpilogue("main")

	prog, err := compiler.CompileEval(sc, `helper(x) + g`)
	require.NoError(t, err)

	pkg := prog.Fn.Pkg()
	require.Equal(t, "$eval", pkg.Name)
	require.Same(t, pkg, pkg.Deps[0])
	require.Same(t, f.main, pkg.Deps[len(pkg.Deps)-1])
	require.Equal(t, len(f.main.Deps)+1, len(pkg.Deps))
	for i := 1; i < len(f.main.Deps); i++ {
		require.Same(t, f.main.Deps[i], pkg.Deps[i], "dependency %d", i)
	}

	// The function is the one function of the package that is not nested: it takes
	// no arguments, and its captures are the ones that were listed.
	info := prog.Fn.DebugInfo()
	require.Equal(t, "$eval", info.Name)
	require.Nil(t, info.Parent)
	require.Empty(t, info.Params)
	require.Len(t, info.Captures, len(prog.Captures))
	for i, c := range info.Captures {
		require.Equal(t, prog.Captures[i].Name, c.Name)
		require.Equal(t, i, c.Index)
		require.Equal(t, vm.VarOrigin{}, c.Origin) // Nothing it is a part of.
	}
	require.Equal(t, vm.SourcePos{File: "<eval>", Line: 1, Col: 1}, info.DeclPos)
}

func TestCompileEvalRejectsAnUnusableScope(t *testing.T) {
	f := newEvalFixture(t, `var g = 100
func main() { print(g) }
`)
	mainFn := f.fn("main")

	// A package of another program, and a builtin one.
	other := newEvalFixture(t, `var g = 5
func main() { print(g) }
`)
	var builtin *vm.CompiledPackage
	for _, pkg := range f.prog.Packages {
		if pkg.Builtin && pkg.Name == "str" {
			builtin = pkg
		}
	}
	require.NotNil(t, builtin)

	// A package that was compiled and has no VM has no globals to share.
	noVM := newEvalHarness(t).compile(map[string]string{"main.b3": "var g = 5\nfunc main() { print(g) }\n"})

	tests := []struct {
		name string
		sc   compiler.EvalScope
		text string
		want string
	}{
		{"no package", compiler.EvalScope{}, "1", "no package"},
		{"no package, with a function", compiler.EvalScope{Fn: mainFn}, "1", "no package"},
		{"builtin package", compiler.EvalScope{Pkg: builtin}, "1", "package str is a builtin package"},
		{"function of another package", compiler.EvalScope{Pkg: other.main, Fn: mainFn}, "1", "the function is not in package main"},
		{"function with no package", compiler.EvalScope{Pkg: f.main, Fn: new(vm.Fn)}, "1", "the function is not in package main"},
		{"package with no dependencies", compiler.EvalScope{Pkg: new(vm.CompiledPackage)}, "1", "has not been compiled"},
		{"program with no VM", compiler.EvalScope{Pkg: noVM.MainPackage()}, "g", "NewVM has not been called"},
		{"program with no VM, bad text", compiler.EvalScope{Pkg: noVM.MainPackage()}, "g +", "NewVM has not been called"},
		{"pseudo-variable with no $", compiler.EvalScope{Pkg: f.main, Pseudo: []string{"ret"}}, "1", `"ret" is not a name for a pseudo-variable`},
		{"empty pseudo-variable", compiler.EvalScope{Pkg: f.main, Pseudo: []string{"$"}}, "1", `"$" is not a name for a pseudo-variable`},
		{"pseudo-variable with a dash", compiler.EvalScope{Pkg: f.main, Pseudo: []string{"$a-b"}}, "1", `"$a-b" is not a name for a pseudo-variable`},
		{"pseudo-variable with a space", compiler.EvalScope{Pkg: f.main, Pseudo: []string{"$a b"}}, "1", `"$a b" is not a name for a pseudo-variable`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var prog *compiler.EvalProgram
			var err error
			require.NotPanics(t, func() { prog, err = compiler.CompileEval(test.sc, test.text) })
			require.Nil(t, prog)
			require.ErrorContains(t, err, test.want)

			// It is not about the text.
			var evalErr *compiler.EvalError
			require.False(t, errors.As(err, &evalErr), "%v", err)
		})
	}

	// A package that declares no globals needs no VM. It is a script: its
	// variables are the locals of a function the compiler made.
	scriptNoVM := newEvalHarness(t).compile(map[string]string{"main.b3": "var x = 1\nprint(x)\n"})
	_, err := compiler.CompileEval(compiler.EvalScope{Pkg: scriptNoVM.MainPackage()}, "len(\"a\")")
	require.NoError(t, err)
}

// TestCompileEvalPanicBecomesAnError checks that a bug of the compiler is not allowed
// to take the debugger down: the panic is returned as an error with the diagnostics
// a failure has.
func TestCompileEvalPanicBecomesAnError(t *testing.T) {
	f := newEvalFixture(t, `var g = 100
func main() { print(g) }
`)
	main := f.main

	// A package with a hole in its dependencies is something the compiler has no
	// way to get wrong, and the scope check has no reason to look for: whatever
	// breaks, it breaks inside CompileEval.
	broken := &vm.CompiledPackage{Name: "broken", Deps: []*vm.CompiledPackage{nil, nil, main.Deps[1]}}
	broken.Deps[0] = broken

	var prog *compiler.EvalProgram
	var err error
	require.NotPanics(t, func() {
		prog, err = compiler.CompileEval(compiler.EvalScope{Pkg: broken}, "1 + 1")
	})
	require.Nil(t, prog)

	var evalErr *compiler.EvalError
	require.ErrorAs(t, err, &evalErr)
	require.NotEmpty(t, evalErr.Diags)
	last := evalErr.Diags[len(evalErr.Diags)-1]
	require.Equal(t, 1, last.Line)
	require.Equal(t, 1, last.Col)
	require.True(t, strings.HasPrefix(last.Msg, "internal compiler error: "), last.Msg)
}

// evalSweepTexts are expressions of every shape the language has, some of which the
// compiler is likely to be unhappy with. None may panic or fail to compile in a
// scope that has the variables they use, but those that are meant to fail.
var evalSweepTexts = []string{
	"1", "1.5", "1 + 2 * 3 - 4 / 2", "-x", "+x", "not x", "x == 1 and ys[0] == 1 or false",
	`"a" + "b"`, "'a'", "`raw`", `f"x={x} {ys[0]}"`, `f"{x}" + f"{g}"`, "e`echo {x}`", "e`echo {ys...}`",
	"r`a+b`", "nil", "true", "false", "[1, 2, 3]", "[x, ys...]", "[]", "{}", "{a: 1, b: x}", `{["k"]: 1}`,
	"{a: {b: [1, {c: 2}]}}", "ys[0]", "ys[0:1]", "ys[:1]", "ys[0:]", "ys?[0]", "ys?.x", "ys[5]?", "x ?? 1 : 2",
	"x > 0 ?? 1 : 2", "len(ys)", "len(ys...)", "helper(x)", "helper(x) | helper", "ys | map(&v -> v * 2)",
	"ys | map(&v -> v * x) | sum", "ys | filter(&v -> v > 1)", "ys | map(.a)", ".name", ".a.b", ".[0]", ".a?", ".a[0].b",
	"&v -> v", "&-> x", "&a, b -> a + b", "func() { return x }", "func(a) { return a + x }",
	"(func() { return x })()", "(func() { var z = x; return z })()", "(func() { x = 2; return x })()",
	"(func() { for i in range(0, 3) { x = x + i }; return x })()",
	`(func() { try { throw "x" } catch e { return e.message } })()`,
	"(func() { defer print(1); return 1 })()", "(func() { yield 1; yield 2 })", "(func() { yield 1 })() | sum",
	"(func() { while x < 5 { x = x + 1 }; return x })()", "(func() { if x > 0 { return 1 } else { return 2 } })()",
	"(func() { match x { 1 { return 1 }; _ { return 2 } } })()",
	"(func() { func inner() { return x }; return inner() })()", "(func() { return func() { return func() { return x } } })()()()",
	"(func() { var a, b = 1, 2; return a + b })()", "(func(a, b) { return a + b })(x, 2)",
	"(func() { return 1, 2 })()", "(func() { return })()", "x = 2", "x = x + 1", "x += 1", "x -= 1", "x *= 2",
	"x /= 1", "x++", "x--", "ys[0] = 5", "ys[0] += 1", "ys[0]++", "g = x", "a, b = 1, 2", "x, g = g, x",
	"_ = x", "x, _ = 1, 2", "ys = [x]", "(func() { g = g + x })()", "ys[x - 1] = (func() { return 3 })()",
	"x\n+ 1", "x +\n1", "x // comment", "x # comment", "(x)", "((x))", "x;", "x ;", ";", "()", "[", "{",
	"x.y", "x.y.z", `x["a"]`, "str.to_upper", `str.to_upper("a")`, `str.to_upper("a").x`, "str", "str.nosuch",
	"len", "len = 1", "helper", "main", "$ret", "$", "$1", "g.x", "g[0]", "g()", "x()", "nil()", "1()",
	"print(x)", "print", "x ?? y : z", "x?", "?", "...", "ys...", "[ys...]...", "x |", "| x", "x | | x",
	"x |> y", "&", "&->", "&a ->", "func", "func()", "func() {", "var", "var x", "for", "if", "(func() {})",
	"(func() { yield })()", "(func() { return yield })()", "(func() { break })()", "(func() { continue })()",
	"(func() { throw })()", "(func() { defer })()", "(func() { defer 1 })()", "(func() { defer x })()",
	"(func() { import })()", "func() { var x = x; return x }", "func(x) { x = x + 1; return x }",
	"func(a, a) {}", "func(_) {}", "&_ -> 1", "var _ = 1", "_ + 1", "[_]", "{_: 1}", "{x: 1, x: 2}",
	"{1: 2}", "{[1]: 2}", "{[x]: [x]}", "f\"{\"", "f\"{x\"", "f\"}\"", "f\"\\x\"", "\"\\q\"", "'ab'", "''",
	"0x10", "1e5", "1.", ".5", "1..2", "--x", "- -x", "not not x", "x == == 1", "x < > 1",
	"x ?? 1", "x ?? 1 :", "x ?? : 2", "%d", "x %d", "x%", "x % 2", "x %= 2", "x <> 2", "x != 2", "x >= 2", "x <= 2",
	"@", "x @", "x $", "x `", "`", "`abc", "x + `", "f\"{`abc}\"", "(func() { return ` })()", "\x00", "\xff", "é", "x é", "(func() { é })()", "\r\n", "x\r\ny", "\t",
}

// TestCompileEvalNeverPanics compiles a wide sweep of texts and requires that none
// of them panics the compiler: those that fail must fail with an error.
func TestCompileEvalNeverPanics(t *testing.T) {
	f := newEvalFixture(t, evalFixtureProg)
	sc := f.atEpilogue("main")
	sc.Pseudo = []string{"$ret", "$error"}

	var compiled int
	for _, text := range evalSweepTexts {
		prog, err := compiler.CompileEval(sc, text)
		if err == nil {
			compiled++
			require.NotNil(t, prog, "%q", text)
			continue
		}
		var evalErr *compiler.EvalError
		require.ErrorAs(t, err, &evalErr, "%q", text)
		for _, d := range evalErr.Diags {
			require.NotContains(t, d.Msg, "internal compiler error", "%q: %v", text, d)
			require.GreaterOrEqual(t, d.Line, 1, "%q", text)
			require.GreaterOrEqual(t, d.Col, 1, "%q", text)
		}
	}
	require.Greater(t, compiled, 100)
}

// TestCompileEvalWhileTheProgramRuns checks the claim that compiling reads only data
// that does not change, so it can be done while the program runs, from other
// goroutines. Run with -race: the interpreter reads the same packages, and writes
// the globals the eval package shares.
func TestCompileEvalWhileTheProgramRuns(t *testing.T) {
	h := newEvalHarness(t)
	var stop atomic.Bool
	h.Extra = export.Exports{
		{N: "stop", T: export.Func, F: func(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
			return []vm.Value{vm.NewBool(stop.Load())}, nil
		}},
	}
	prog := h.compile(map[string]string{"main.b3": `var g = 0

func helper(a) { return a + 1 }

func main() {
	var x = 0
	var ys = [1, 2, 3]
	var f = func() { return ys }
	while not dbg.stop() {
		g = helper(g)
		x = x + len(f())
		print_nothing(x)
	}
	print("done", g > 0)
}

func print_nothing(a) {}
`})
	m := vm.NewVM(prog)
	var out strings.Builder
	libio.SetStdout(m, &out)

	// The frame to compile in: main, at its epilogue.
	f := &evalFixture{t: t, prog: prog, main: prog.MainPackage()}
	sc := f.atEpilogue("main")

	var wg sync.WaitGroup
	var compiles atomic.Int64
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			for j := 0; j < 200; j++ {
				p, err := compiler.CompileEval(sc, `x + len(ys) + g + helper(1) + (func() { return ys[0] })() + len("ab")`)
				if err != nil || len(p.Captures) != 2 {
					t.Errorf("compile failed: %v", err)
					return
				}
				_, err = compiler.CompileEval(sc, "nosuch + 1")
				if err == nil {
					t.Errorf("compile of a bad text succeeded")
					return
				}
				compiles.Add(2)
			}
		})
	}

	runDone := make(chan error, 1)
	go func() { runDone <- m.Run(nil) }()

	wg.Wait()
	stop.Store(true)
	require.NoError(t, <-runDone)
	require.Equal(t, int64(8*200*2), compiles.Load())
	require.Contains(t, out.String(), "done true")
}
