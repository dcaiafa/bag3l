package tests

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The tests in this file run expressions compiled by compiler.CompileEval against
// real frames, through the harness of eval_harness_test.go: a program calls
// dbg.eval(text) and the harness plays the part of the debugger engine.

// captureSummary describes the captures of prog as "name:kind#index", with a * after
// the kind for a lifted variable and a ^ for one a lambda of the expression uses.
func captureSummary(prog *compiler.EvalProgram) string {
	var parts []string
	for _, c := range prog.Captures {
		mark := ""
		if c.Lifted {
			mark += "*"
		}
		if c.InLambda {
			mark += "^"
		}
		parts = append(parts, fmt.Sprintf("%s:%s%s#%d", c.Name, c.Kind, mark, c.Index))
	}
	return strings.Join(parts, " ")
}

// requireCapturesMatchTable checks that every capture of the record says what the
// debug table of the function it was compiled in says about the variable.
func requireCapturesMatchTable(t *testing.T, rec evalRecord) {
	t.Helper()

	require.NotNil(t, rec.Prog, "%q did not compile: %v", rec.Text, rec.Err)
	info := rec.Scope.Fn.DebugInfo()
	for _, c := range rec.Prog.Captures {
		switch c.Kind {
		case compiler.EvalVarParam:
			var found bool
			for _, p := range info.Params {
				if p.Name == c.Name {
					found = true
					require.Equal(t, p.Index, c.Index, "%q: %s", rec.Text, c.Name)
					require.Equal(t, p.Lifted, c.Lifted, "%q: %s", rec.Text, c.Name)
				}
			}
			require.True(t, found, "%q: no parameter %s", rec.Text, c.Name)

		case compiler.EvalVarLocal:
			var found bool
			for _, l := range info.Locals {
				if l.Name == c.Name && l.Slot == c.Index {
					found = true
					require.Equal(t, l.Lifted, c.Lifted, "%q: %s", rec.Text, c.Name)
				}
			}
			require.True(t, found, "%q: no local %s in slot %d", rec.Text, c.Name, c.Index)

		case compiler.EvalVarCapture:
			var found bool
			for _, cp := range info.Captures {
				if cp.Name == c.Name {
					found = true
					require.Equal(t, cp.Index, c.Index, "%q: %s", rec.Text, c.Name)
				}
			}
			require.True(t, found, "%q: no capture %s", rec.Text, c.Name)
			require.True(t, c.Lifted, "%q: %s", rec.Text, c.Name)

		case compiler.EvalVarPseudo:
			require.False(t, c.Lifted, "%q: %s", rec.Text, c.Name)
		}
	}

	// The closure of the program is built with as many captures as it has.
	require.Equal(t, len(rec.Prog.Captures), len(rec.Prog.Fn.DebugInfo().Captures))
}

// gateProg is a program that exercises every kind of name an expression can
// refer to. The function cl has a variable of each kind the expressions use, and the
// package has a global, a function and an import:
//
//	x      a local that is not lifted
//	ys     a local that is lifted: the closure f captures it
//	p      a parameter that is not lifted
//	q      a parameter that is lifted: the closure h captures it
//	outer  a capture: cl uses a variable of main
//	g      a global
const gateProg = `var g = 100

func helper(a) { return a * 2 }

func main() {
	var outer = 7
	var cl = func(p, q) {
		var x = 5
		var ys = [10, 20, 30]
		var f = func() { return ys }
		var h = func() { return q }
		print("0", outer)
		print("1 read", dbg.eval("x + len(ys) + g"))
		print("2 pkg func", dbg.eval("helper(x)"))
		print("3 imported func", dbg.eval("str.to_upper(\"abc\")"))
		print("4 params", dbg.eval("p + q"))
		print("5 capture", dbg.eval("outer"))
		print("6 mix", dbg.eval("x + p + q - 1"))

		dbg.eval("x = 99")
		print("7 x", x)
		dbg.eval("ys = [1]")
		print("8 ys", ys, f())
		dbg.eval("g = 123")
		print("9 g", g)
		dbg.eval("p = 41")
		print("10 p", p)
		dbg.eval("q = 77")
		print("11 q", q, h())
		dbg.eval("outer = 8")
		print("12 outer", outer)

		dbg.eval("x += 1")
		dbg.eval("x++")
		print("13 x", x)
		print("14 lambda", dbg.eval("(func() { x = 42; g = g + 1; return x })()"))
		print("15 after", x, g)

		dbg.eval("ys = [10, 20, 30]")
		print("16 pipeline", dbg.eval("ys | map(&v -> v + x) | sum"))
		print("17 pipeline", dbg.eval("[ys | map(&v -> v * 2)...]"))

		if true {
			var x = 50
			print("18 shadow", dbg.eval("x"))
			dbg.eval("x = 51")
			print("19 shadow write", x)
		}
		print("20 after block", dbg.eval("x"), x)
		print("21 before", dbg.err("later"))
		var later = 1
		print("22 after", dbg.eval("later"))
	}
	cl(1, 5)
	print("23 outer", outer)
}
`

const gateWant = `0 7
1 read 108
2 pkg func 10
3 imported func ABC
4 params 6
5 capture 7
6 mix 10
7 x 99
8 ys [1] [1]
9 g 123
10 p 41
11 q 77 77
12 outer 8
13 x 101
14 lambda 42
15 after 42 124
16 pipeline 186
17 pipeline [20 40 60]
18 shadow 50
19 shadow write 51
20 after block 42 42
21 before 1:1: Symbol "later" not found.
22 after 1
23 outer 8`

func TestEvalGate(t *testing.T) {
	h := newEvalHarness(t)
	require.Equal(t, gateWant, h.Run(gateProg))

	// The captures chosen for some of the expressions, which say how each kind of
	// variable is told apart. The function cl is the frame of every one of them.
	want := map[string]string{
		"x + len(ys) + g":       "x:local#0 ys:local*#2",
		"helper(x)":             "x:local#0",
		"str.to_upper(\"abc\")": "",
		"p + q":                 "p:param#0 q:param*#1",
		"outer":                 "outer:capture*#0",
		"g = 123":               "",
		"p = 41":                "p:param#0",
		"(func() { x = 42; g = g + 1; return x })()": "x:local^#0",
		"ys | map(&v -> v + x) | sum":                "ys:local*#2 x:local^#0",
		"x = 51":                                     "x:local#5",
	}
	seen := make(map[string]bool)
	for _, rec := range h.Evals {
		if rec.Prog == nil {
			// The one text that does not compile there, before the declaration.
			require.Equal(t, "later", rec.Text)
			continue
		}
		requireCapturesMatchTable(t, rec)
		expected, ok := want[rec.Text]
		if !ok {
			continue
		}
		seen[rec.Text] = true
		require.Equal(t, expected, captureSummary(rec.Prog), "%q", rec.Text)
	}
	for text := range want {
		require.True(t, seen[text], "%q was not evaluated", text)
	}

	// An expression is a function that returns its value, an assignment one that
	// returns none.
	for _, rec := range h.Evals {
		if rec.Text == "x + len(ys) + g" {
			require.Equal(t, 1, rec.Prog.NRet)
		}
		if rec.Text == "x = 99" {
			require.Equal(t, 0, rec.Prog.NRet)
		}
	}
}

// TestEvalNameResolution checks the order names are looked up in, innermost
// first, which is the language's own: what the frame declares, the imports of the
// file, the package's own globals and functions, the imports of the package scope,
// the builtins.
func TestEvalNameResolution(t *testing.T) {
	h := newEvalHarness(t)
	out := h.Run(`var g = 100

func helper(a) { return a * 2 }

func main() {
	print("1 builtin", dbg.eval("len(\"abc\")"))
	print("2 function", dbg.eval("helper(2)"))
	print("3 global", dbg.eval("g"))
	print("4 package import", dbg.eval("str.to_upper(\"a\")"))

	var lone = dbg.err("lone")
	print("5 local in its own initializer", lone)

	// A local variable shadows an import, a function and a builtin of the same
	// name, from the instruction after its initialization on.
	print("6 before", dbg.eval("str.to_upper(\"a\")"), dbg.eval("helper(2)"), dbg.eval("len(\"ab\")"))
	var str = 6
	var helper = 5
	var len = 7
	print("7 after", dbg.eval("str + helper + len"))
	var g = 1
	print("8 local global", dbg.eval("g"))
}
`)
	require.Equal(t, `1 builtin 3
2 function 4
3 global 100
4 package import A
5 local in its own initializer 1:1: Symbol "lone" not found.
6 before A 4 2
7 after 18
8 local global 1`, out)

	for _, rec := range h.Evals {
		if rec.Prog != nil {
			requireCapturesMatchTable(t, rec)
		}
	}
}

// TestEvalLocalScopes checks that what a name denotes depends on where the frame
// is: the innermost block's variable wins, and ends with its block.
func TestEvalLocalScopes(t *testing.T) {
	h := newEvalHarness(t)
	out := h.Run(`func shadow_param(a) {
	print("m", dbg.eval("a"))
	var a = 50
	print("n", dbg.eval("a"))
}

func main() {
	var x = 1
	print("a", dbg.eval("x"))
	if true {
		print("b", dbg.eval("x"))
		var x = 50
		print("c", dbg.eval("x"))
		if true {
			var x = 600
			print("d", dbg.eval("x"))
			dbg.eval("x = 601")
			print("e", x)
		}
		print("f", dbg.eval("x"))
		dbg.eval("x = 51")
		print("g", x)
	}
	print("h", dbg.eval("x"), x)

	for i in range(0, 2) {
		var y = i * 10
		print("i", dbg.eval("y + i"))
	}
	print("j", dbg.err("y"), dbg.err("i"))

	try {
		throw "boom"
	} catch e {
		print("k", dbg.eval("e.message"))
	}
	print("l", dbg.err("e"))

	shadow_param(1)

	var outer = 7
	var cl = func() {
		print("o", dbg.eval("outer"), outer)
		var outer = 8
		print("p", dbg.eval("outer"), outer)
	}
	cl()
}
`)
	require.Equal(t, `a 1
b 1
c 50
d 600
e 601
f 50
g 51
h 1 1
i 0
i 11
j 1:1: Symbol "y" not found. 1:1: Symbol "i" not found.
k boom
l 1:1: Symbol "e" not found.
m 1
n 50
o 7 7
p 8 8`, out)
}

// TestEvalAssignmentForms runs the kinds of assignment `set` needs, to the
// variables of the frame and through them.
func TestEvalAssignmentForms(t *testing.T) {
	h := newEvalHarness(t)
	out := h.Run(`var cfg = {retries: [1, 2, 3], name: "a"}

func main() {
	var n = 41
	var a = 1
	var b = 2
	dbg.eval("cfg.retries[0] = n + 1")
	dbg.eval("cfg.name = \"b\"")
	dbg.eval("cfg[\"other\"] = n")
	print("1", cfg.retries[0], cfg.name, cfg.other)

	dbg.eval("a, b = b, a")
	print("2", a, b)

	dbg.eval("a += 10")
	dbg.eval("a -= 1")
	dbg.eval("a *= 3")
	dbg.eval("a /= 2")
	print("3", a)

	dbg.eval("b++")
	dbg.eval("b--")
	dbg.eval("b--")
	print("4", b)

	dbg.eval("_ = n + 1")
	print("5", n)

	// A closure the expression creates keeps the copy of a variable that is not
	// lifted that it was bound to: it does not reach the variable of the frame,
	// which is the one visible difference from sharing the slot.
	var cb = nil
	dbg.eval("cb = func() { n = n + 1; return n }")
	print("6", cb(), cb(), n)
}
`)
	require.Equal(t, `1 42 b 41
2 2 1
3 16
4 0
5 41
6 42 43 41`, out)

	// An assignment returns nothing: all of the texts are assignments.
	for _, rec := range h.Evals {
		require.Equal(t, 0, rec.Prog.NRet, "%q", rec.Text)
	}
}

// TestEvalCompoundAssignmentOnElements runs compound assignments to the elements of
// the variables of the frame. As in a program, the target and the index are
// evaluated once.
func TestEvalCompoundAssignmentOnElements(t *testing.T) {
	h := newEvalHarness(t)
	out := h.Run(`var calls = 0

func pick(v) {
	calls = calls + 1
	return v
}

func main() {
	var ys = [1, 2, 3]
	var o = {n: 10}
	dbg.eval("ys[0] += 5")
	dbg.eval("ys[1]--")
	dbg.eval("o.n *= 2")
	dbg.eval("pick(ys)[pick(2)] += 1")
	dbg.eval("pick(o).n++")
	print(ys, o, calls)
}
`)
	require.Equal(t, `[6 1 4] {n: 21} 3`, out)

	for _, rec := range h.Evals {
		require.Equal(t, 0, rec.Prog.NRet, "%q", rec.Text)
	}
}

// TestEvalWithoutAFrame checks the scope of an evaluation that has no frame: the
// package scope, which has the globals, the functions and the imports that every
// file has, but no variable of a function and no import of a file.
func TestEvalWithoutAFrame(t *testing.T) {
	h := newEvalHarness(t)
	out := h.Run(`import up "str"

var g = 100

func helper(a) { return a * 2 }

func main() {
	var x = 5
	print("1", dbg.eval_pkg("g + helper(1) + len(\"ab\")"))
	dbg.eval_pkg("g = 7")
	print("2", g)
	print("3", dbg.eval_pkg("str.to_upper(\"a\")"))
	print("4", dbg.err_pkg("x"))
	print("5", dbg.err_pkg("up.to_upper(\"a\")"))
	print("6", dbg.eval("up.to_upper(\"a\")"), dbg.eval("x"))
}
`)
	require.Equal(t, `1 104
2 7
3 A
4 1:1: Symbol "x" not found.
5 1:1: Symbol "up" not found.
6 A 5`, out)

	// Nothing of a frame is captured.
	for _, rec := range h.Evals[:3] {
		require.NotNil(t, rec.Prog, "%q", rec.Text)
		require.Empty(t, rec.Prog.Captures, "%q", rec.Text)
	}
}

// TestEvalAtTheEpilogue checks a frame that has finished its last statement and is
// about to return, which is where a deferred call runs: its variables are still in
// scope, and so are its parameters.
func TestEvalAtTheEpilogue(t *testing.T) {
	h := newEvalHarness(t)
	out := h.Run(`func f(a) {
	var x = a + 1
	if a > 0 {
		var inner = 5
	}
	defer probe()
}

func probe() {
	print("epilogue", dbg.eval_up(2, "x + a"), dbg.err_up(2, "inner"))
	dbg.eval_up(2, "x = x * 10")
}

func main() {
	f(1)
}
`)
	require.Equal(t, `epilogue 3 1:1: Symbol "inner" not found.`, out)

	// The frame of f is stopped on the synthesized return that ends it: the last
	// instruction, which the scope of a variable of the function body includes.
	rec := h.Evals[0]
	f := rec.Scope.Fn
	require.Equal(t, "f", f.NameForTest())
	var x vm.LocalInfo
	for _, l := range f.DebugInfo().Locals {
		if l.Name == "x" {
			x = l
		}
	}
	require.Equal(t, "x", x.Name)
	require.Equal(t, x.ScopeEnd-1, rec.Scope.IP)
	requireCapturesMatchTable(t, rec)
	require.Equal(t, "x:local#0 a:param#0", captureSummary(rec.Prog))
}

// TestEvalInAGeneratorBody checks the frame of the body of a generator, which has
// the parameters of the function it came from as captures, only those the body
// uses, and runs on the stack of the iterator.
func TestEvalInAGeneratorBody(t *testing.T) {
	h := newEvalHarness(t)
	out := h.Run(`func gen(a, b, unused) {
	var local = a + b
	print("1", dbg.eval("a + b + local"))
	print("2", dbg.err("unused"))
	dbg.eval("a = 100")
	dbg.eval("local = local + 1")
	yield local
	yield a
	print("3", dbg.eval("local"))
}

func main() {
	for v in gen(1, 2, 3) {
		print("got", v)
	}
}
`)
	require.Equal(t, `1 6
2 1:1: Symbol "unused" not found.
got 4
got 100
3 4`, out)

	rec := h.Evals[0]
	require.Equal(t, vm.FnKindIterBody, rec.Scope.Fn.DebugInfo().Kind)
	requireCapturesMatchTable(t, rec)
	require.Equal(t, "a:capture*#0 b:capture*#1 local:local#0", captureSummary(rec.Prog))
}

// TestEvalInADeferThunk checks the frame of the call a `defer` wraps: it has the
// variables the call uses as captures, and only those.
func TestEvalInADeferThunk(t *testing.T) {
	h := newEvalHarness(t)
	out := h.Run(`import up "str"

func d(x, y) {
	var z = x + y
	defer print("deferred", dbg.eval("x + y"), x, y, dbg.err("z"), dbg.eval("up.to_upper(\"u\")"))
}

func main() {
	d(1, 2)
}
`)
	// The imports of the file are there although the instructions of the thunk have
	// no position: the thunk is where the `defer` is.
	require.Equal(t, `deferred 3 1 2 1:1: Symbol "z" not found. U`, out)

	rec := h.Evals[0]
	require.Equal(t, vm.FnKindDeferThunk, rec.Scope.Fn.DebugInfo().Kind)
	requireCapturesMatchTable(t, rec)
	require.Equal(t, "x:capture*#0 y:capture*#1", captureSummary(rec.Prog))
}

// TestEvalBelowANativeFrame checks a frame that is not the one that called the
// native function that evaluates: one below the frame of another native function.
func TestEvalBelowANativeFrame(t *testing.T) {
	h := newEvalHarness(t)
	out := h.Run(`func inner() {
	return dbg.eval_up(1, "secret")
}

func inner2() {
	dbg.eval_up(1, "secret = secret * 2")
}

func inner3() {
	dbg.eval_up(2, "secret = secret + 1")
}

func outer() {
	var secret = 21
	print("1", dbg.call(inner))
	dbg.call(inner2)
	print("2", secret)
	dbg.call(func() { dbg.call(inner3) })
	print("3", secret)
}

func main() {
	outer()
}
`)
	require.Equal(t, `1 21
2 42
3 43`, out)
}

// TestEvalCopyOutSurvivesStackGrowth checks the harness's way of binding a variable
// that is not lifted, which the engine will share: copied in and out, so that a call
// in the expression that grows the operand stack does not lose a write to it.
func TestEvalCopyOutSurvivesStackGrowth(t *testing.T) {
	h := newEvalHarness(t)
	out := h.Run(`func deep(n) {
	if n == 0 {
		return 0
	}
	return 1 + deep(n - 1)
}

func main() {
	var x = 1
	print("1", dbg.eval("deep(400) + (func() { x = 77; return 0 })()"))
	print("2", x)
}
`)
	require.Equal(t, `1 400
2 77`, out)
}

// evalImportFiles is a program of two packages. The package lib has three files,
// which import different things under different names, and two package-level
// initializers that evaluate, in the frame of the package initializer `$init`, which
// runs the initializers of every file:
//
//	a.b3  imports str as up, and declares ga
//	b.b3  imports str, and declares gb
//	c.b3  imports encoding/hex, and declares a global of the same name
//
// The main package has a global and an initializer that evaluates too.
func evalImportFiles() map[string]string {
	return map[string]string{
		"main.b3": `import "//lib"

var g = 10
var gm = dbg.eval("g + 1")

func main() {
	print("main", g, gm)
	lib.run_a()
	lib.run_b()
	lib.run_c()
}
`,
		"lib/a.b3": `import "dbg"
import up "str"

var ga = probe_a()

func probe_a() {
	return dbg.eval_up(1, "up.to_upper(\"a\")")
}

func run_a() {
	print("a", ga, dbg.eval("up.to_upper(\"x\")"), dbg.err("str.to_upper(\"x\")"), dbg.eval("hex"))
}
`,
		"lib/b.b3": `import "dbg"
import "str"

var gb = probe_b()

func probe_b() {
	return dbg.eval_up(1, "str.to_lower(\"B\")")
}

func run_b() {
	print("b", gb, dbg.eval("str.to_lower(\"Y\")"), dbg.err("up.to_upper(\"x\")"))
}
`,
		"lib/c.b3": `import "dbg"
import "encoding/hex"

var hex = "global"

func run_c() {
	print("c", dbg.eval("hex.encode(\"a\")"), dbg.err("hex"))
}
`,
	}
}

// TestEvalImportsOfTheFile checks that a name is looked up among the imports of the
// file the frame is in, which the position table says, also for the package
// initializer, which belongs to no one file: the imports of one file are not visible
// from another, and an import shadows a global of the package of the same name.
func TestEvalImportsOfTheFile(t *testing.T) {
	h := newEvalHarness(t)
	out := h.RunFiles(evalImportFiles())
	require.Equal(t, `main 10 11
a A X 1:1: Symbol "str" not found. global
b b y 1:1: Symbol "up" not found.
c 61 1:1: hex is an import, and cannot be used as a value`, out)

	// The initializers were evaluated in the frame of `$init`: a function that
	// belongs to no file, and has no position of its own to say which.
	var inits int
	for _, rec := range h.Evals {
		info := rec.Scope.Fn.DebugInfo()
		if info.Kind != vm.FnKindPkgMain {
			continue
		}
		inits++
		require.Equal(t, "$init", info.Name)
		require.Equal(t, vm.SourcePos{}, info.DeclPos)
	}
	require.Equal(t, 3, inits) // the initializers of a.b3 and b.b3, and the one of main.b3
}

// TestEvalPseudoVariables checks the variables of the debugger, which no program
// can name: they come first, in plain code and in a lambda, they are read-only, and
// the variable the expression keeps is not tied to the evaluation.
func TestEvalPseudoVariables(t *testing.T) {
	h := newEvalHarness(t)
	h.Pseudo["$ret"] = vm.NewInt(41)
	h.Pseudo["$error"] = vm.NewString("boom")
	out := h.Run(`var cb = nil

func f(x) {
	print("1", dbg.eval("$ret + x"))
	print("2", dbg.eval("f\"ret={$ret} err={$error}\""))
	print("3", dbg.eval("(func() { return $ret * 2 })()"))
	print("4", dbg.err("$ret = 5"))
	print("5", dbg.err("$nope"))
	print("6", dbg.err("$exec"), dbg.err("$global"))
	dbg.eval("cb = &-> $ret + 1")
}

func main() {
	f(1)
	print("7", cb())
}
`)
	require.Equal(t, `1 42
2 ret=41 err=boom
3 82
4 1:1: $ret is read-only and cannot be assigned to
5 1:1: unknown debugger variable $nope
6 1:1: unknown debugger variable $exec 1:1: unknown debugger variable $global
7 42`, out)

	require.Equal(t, "$ret:pseudo#0 x:param#0", captureSummary(h.Evals[0].Prog))
	require.Equal(t, "$ret:pseudo^#0", captureSummary(h.Evals[2].Prog))
	requireCapturesMatchTable(t, h.Evals[0])
}

// TestEvalWithoutPseudoVariables checks that a pseudo-variable the stop does not
// have is an error that says what it is, and not the lexical error of a program.
func TestEvalWithoutPseudoVariables(t *testing.T) {
	h := newEvalHarness(t)
	out := h.Run(`func main() {
	print(dbg.err("$ret"))
	print(dbg.err("[1, $error]"))
}
`)
	require.Equal(t, `1:1: unknown debugger variable $ret
1:5: unknown debugger variable $error`, out)
}

// TestDollarNamesAreStillAnErrorInPrograms checks that the pseudo-variables are
// a feature of the debugger only: in a program the `$` is the lexical error it has
// always been, whatever follows it, and the error is the one the compiler of the
// time gave, at the same position.
func TestDollarNamesAreStillAnErrorInPrograms(t *testing.T) {
	for _, test := range []struct {
		name string
		prog string
		want string
	}{
		{"name", "print($ret)", "main.b3:1:7: unexpected character '$'"},
		{"error", "print($error)", "main.b3:1:7: unexpected character '$'"},
		{"alone", "print($)", "main.b3:1:7: unexpected character '$'"},
		{"internal name", "print($exec)", "main.b3:1:7: unexpected character '$'"},
		{"second line", "print(1)\nprint($ret + $error)\n", "main.b3:2:7: unexpected character '$'"},
		{"in an f-string", "print(f\"{$ret}\")", "main.b3:1:10: unexpected character '$'"},
		{"assignment", "var $ret = 1", "main.b3:1:5: unexpected character '$'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.EqualError(t, err, test.want)
		})
	}

	// `$` in the text of a string, a raw string and a comment is not a name.
	RunO(t, "print(\"$ret\", `$error`, f\"$exec {1}\") // $ret", "$ret $error $exec 1")
}

// TestUnterminatedRawStringIsAnError checks that a program with a raw string that
// is not closed is rejected, where it used to hang the compiler.
func TestUnterminatedRawStringIsAnError(t *testing.T) {
	_, err := compile("print(`abc")
	require.EqualError(t, err, "main.b3:1:7: unexpected end of input")

	_, err = compile("var x = `abc\nprint(x)\n")
	require.EqualError(t, err, "main.b3:1:9: unexpected end of input")
}

// TestEvalIntLiteralRange checks that an expression of the debugger takes the
// same integer literals as a program: a minus is folded into the literal before
// its range is checked.
func TestEvalIntLiteralRange(t *testing.T) {
	h := newEvalHarness(t)
	out := h.Run(`func main() {
	print(dbg.err("9223372036854775808"))
	print(dbg.err("99999999999999999999"))
	print(dbg.eval("-9223372036854775808"))
}
`)
	require.Equal(t, `1:1: integer literal 9223372036854775808 is out of range
1:1: integer literal 99999999999999999999 is out of range
-9223372036854775808`, out)
}
