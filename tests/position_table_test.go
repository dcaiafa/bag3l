package tests

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The tests in this file compile a program and look at the position table of
// the functions the compiler produced.
//
// In the programs below a line number is 1-based, the first line being the one
// the raw string starts on, and a column is the 1-based byte offset of a token
// in its line: a tab is one column. Statements are indented with a tab, so a
// statement in a function body starts at column 2.

// compileFns compiles prog and returns a VM for it and the functions of its main
// package, in the order the compiler created them: a function before the
// functions nested in it, user code in source order, then the synthesized $init
// and $main.
func compileFns(t *testing.T, prog string) (*vm.VM, []*vm.Fn) {
	t.Helper()

	compiled, err := compile(prog)
	require.NoError(t, err)

	var fns []*vm.Fn
	for _, lit := range compiled.MainPackage().Literals {
		fn, ok := lit.(*vm.Fn)
		if ok {
			fns = append(fns, fn)
		}
	}
	return vm.NewVM(compiled), fns
}

// fnNamed returns the one function called name.
func fnNamed(t *testing.T, fns []*vm.Fn, name string) *vm.Fn {
	t.Helper()

	var found *vm.Fn
	for _, fn := range fns {
		if fn.NameForTest() != name {
			continue
		}
		require.Nil(t, found, "more than one function named %s", name)
		found = fn
	}
	require.NotNil(t, found, "no function named %s", name)
	return found
}

// requirePositionTable checks the structure every position table has, whatever
// the program.
func requirePositionTable(t *testing.T, fn *vm.Fn) {
	t.Helper()

	name := fn.NameForTest()
	locs := fn.Locations()
	instrs := fn.Instrs()

	if len(instrs) == 0 {
		require.Empty(t, locs, "%s: entries for a function without instructions", name)
		return
	}

	// ip 0 is the callee's own OpInitCallFrame. It is never a statement start,
	// not even when the function is a literal inside a statement.
	require.NotEmpty(t, locs, "%s", name)
	require.Equal(t, 0, locs[0].IP, "%s: first entry", name)
	require.False(t, locs[0].Stmt, "%s: ip 0 is a statement start", name)

	for i, loc := range locs {
		require.Less(t, loc.IP, len(instrs), "%s: entry %d", name, i)
		if i > 0 {
			require.Greater(t, loc.IP, locs[i-1].IP, "%s: entry %d not sorted", name, i)
		}

		if !loc.Stmt {
			require.Zero(t, loc.Col, "%s: entry %d records a column", name, i)
			continue
		}

		// A statement start has a real position and covers only its own
		// instruction, so the entry covering any ip says whether it is a
		// statement start.
		require.Equal(t, "main.b3", loc.File, "%s: entry %d", name, i)
		require.Positive(t, loc.Line, "%s: entry %d", name, i)
		require.Positive(t, loc.Col, "%s: entry %d", name, i)
		if i+1 < len(locs) {
			require.Equal(t, loc.IP+1, locs[i+1].IP,
				"%s: statement start at ip %d covers more than one instruction",
				name, loc.IP)
		} else {
			require.Equal(t, len(instrs)-1, loc.IP,
				"%s: statement start at ip %d is followed by an instruction "+
					"without an entry", name, loc.IP)
		}
	}
}

// stmtStarts returns "line:col" for each statement start of fn, in ip order.
func stmtStarts(fn *vm.Fn) []string {
	var starts []string
	for _, loc := range fn.Locations() {
		if loc.Stmt {
			starts = append(starts, fmt.Sprintf("%d:%d", loc.Line, loc.Col))
		}
	}
	return starts
}

// listStmtStarts compiles prog and describes the statement starts of its
// functions, one line per function in creation order:
//
//	name: line:col line:col ...
//
// A function without statement starts is listed with no positions. The
// synthesized $init and $main are left out when they have none.
func listStmtStarts(t *testing.T, prog string) string {
	t.Helper()

	_, fns := compileFns(t, prog)

	var lines []string
	for _, fn := range fns {
		requirePositionTable(t, fn)

		name := fn.NameForTest()
		starts := stmtStarts(fn)
		if len(starts) == 0 && (name == "$init" || name == "$main") {
			continue
		}
		lines = append(lines, strings.TrimSpace(name+": "+strings.Join(starts, " ")))
	}
	return strings.Join(lines, "\n")
}

func requireStmtStarts(t *testing.T, prog, expected string) {
	t.Helper()
	require.Equal(t, strings.TrimSpace(expected), listStmtStarts(t, prog))
}

// stmtEntriesAt returns the statement starts of fn at line:col, in ip order.
func stmtEntriesAt(fn *vm.Fn, line, col int) []vm.LocationInfo {
	var entries []vm.LocationInfo
	for _, loc := range fn.Locations() {
		if loc.Stmt && loc.Line == line && loc.Col == col {
			entries = append(entries, loc)
		}
	}
	return entries
}

// allStatementsProg has one of each statement.
const allStatementsProg = `!param count = 3;
var g1 = 10
var g2

func gen(a, b) {
	var i = 0
	defer print("bye", a)
	while i < b {
		yield a + i
		i++
	}
}

func empty() {}

func main() {
	var x = 1
	var u
	func nested(n) {
		return n + 1
	}
	var f = func(y) { return y + x }
	var g = &y -> y * 2
	var h = [1, 2] | map(&z -> z + 1) | filter(func(w) { return w > 2 })
	var r = [1, 2] | map(.name)
	for v in gen(1, 3) {
		if v == 2 {
			continue
		}
		if v > 5 {
			break
		}
		print(v)
	}
	try {
		throw "boom"
	} catch err {
		print(err)
	}
	if x {
		var inner
	}
	x += 1
	x++
	return
}
`

func TestStmtStartsAllStatements(t *testing.T) {
	requireStmtStarts(t, allStatementsProg, `
gen:
$anon: 6:2 7:2 8:2 9:3 10:3
$defer: 7:8
empty:
main: 17:2 19:2 22:2 23:2 24:2 25:2 26:2 27:3 28:4 30:3 31:4 33:3 26:2 35:2 36:3 38:3 40:2 43:2 44:2 45:2
nested: 20:3
$anon: 22:20
$anon: 23:16
$anon: 24:29
$anon: 24:55
$anon: 25:23
$init: 1:1 2:1
`)
}

func TestStmtStartsByKind(t *testing.T) {
	tests := []struct {
		name string
		prog string
		want string
	}{
		{
			name: "expr_stmt",
			prog: `func main() {
	print(1)
	[1, 2] | print()
}
`,
			want: `main: 2:2 3:2`,
		},
		{
			name: "assign_stmt",
			prog: `func main() {
	var a
	var b
	var m = {x: 1}
	a = 1
	a, b = 2, 3
	m["k"] = a
	m.f = b
}
`,
			want: `main: 4:2 5:2 6:2 7:2 8:2`,
		},
		{
			name: "assign_op_stmt_and_inc_dec_stmt",
			prog: `func main() {
	var x = 0
	x += 1
	x -= 1
	x *= 2
	x /= 2
	x++
	x--
}
`,
			want: `main: 2:2 3:2 4:2 5:2 6:2 7:2 8:2`,
		},
		{
			// The target and the index of an element are evaluated into variables the
			// compiler declares, and that is where the statement starts: it is one
			// statement start, not one for each statement the compiler makes of it.
			name: "assign_op_stmt_and_inc_dec_stmt_on_element",
			prog: `func main() {
	var a = [1]
	var o = {x: 1}
	a[0] += 1
	a[0]++
	o.x -= 1
	o.x--
	for i in a {
		a[0] *= 2
	}
}
`,
			want: `main: 2:2 3:2 4:2 5:2 6:2 7:2 8:2 9:3 8:2`,
		},
		{
			// Declarations without an initializer emit nothing and so have no
			// statement start.
			name: "var_decl_stmt",
			prog: `func main() {
	var a = 1
	var b, c = 2, 3
	var d
	var e, f
	var _
}
`,
			want: `main: 2:2 3:2`,
		},
		{
			// Package-level declarations are emitted into $init, not where they are
			// written. The functions themselves are not statements.
			name: "package_level_var_decl_stmt",
			prog: `var g1 = 1
var g2
var g3, g4 = 3, 4
func main() {}
`,
			want: `
main:
$init: 1:1 3:1`,
		},
		{
			name: "meta_param_init",
			prog: `!param p = 1;
!flag f = true;
!param q;
func main() {}
`,
			want: `
main:
$init: 1:1 2:1`,
		},
		{
			// The header is a statement start on entry and again at the top of
			// every iteration, after the body.
			name: "for_stmt",
			prog: `func main() {
	for i in [1, 2] {
		print(i)
	}
}
`,
			want: `main: 2:2 3:3 2:2`,
		},
		{
			name: "while_stmt",
			prog: `func main() {
	var x = 0
	while x < 3 {
		x++
	}
}
`,
			want: `main: 2:2 3:2 4:3`,
		},
		{
			// An else-if section starts at its `else` keyword. A plain else is not
			// a statement.
			name: "if_stmt",
			prog: `func main() {
	var x = 1
	if x == 1 {
		print(1)
	} else if x == 2 {
		print(2)
	} else {
		print(3)
	}
}
`,
			want: `main: 2:2 3:2 4:3 5:4 6:3 8:3`,
		},
		{
			// A clause is a statement start at its first pattern, and only there,
			// however many patterns it has. A `_` with no guard tests nothing, so
			// it has no code to start, unlike one with a guard.
			name: "match_stmt",
			prog: `func main() {
	var v = 1
	match v {
		0, 1, "one" {
			print("small")
		}
		[var x, var y] when x < y {
			print(x)
			print(y)
		}
		_ when v > 5 {
			print("big")
		}
		_ {
			print("other")
		}
	}
}
`,
			want: `main: 2:2 3:2 4:3 5:4 7:3 8:4 9:4 11:3 12:4 15:4`,
		},
		{
			// Only a nested function is a statement of its parent.
			name: "func_stmt",
			prog: `func main() {
	var x = 1
	func nested() {
		return x
	}
	func unused() {}
}
`,
			want: `
main: 2:2 3:2 6:2
nested: 4:3
unused:`,
		},
		{
			name: "return_stmt",
			prog: `func f() {
	return
}
func g() {
	return 1, 2
}
func main() {}
`,
			want: `
f: 2:2
g: 5:2
main:`,
		},
		{
			// The catch clause is not a statement of its own.
			name: "try_catch_stmt",
			prog: `func main() {
	try {
		print(1)
	} catch err {
		print(err)
	}
}
`,
			want: `main: 2:2 3:3 5:3`,
		},
		{
			name: "throw_stmt",
			prog: `func main() {
	try {
		throw "x"
	} catch {
	}
}
`,
			want: `main: 2:2 3:3`,
		},
		{
			// The deferred call is a statement of the thunk that runs it, which
			// is a function of its own.
			name: "defer_stmt",
			prog: `func main() {
	defer print(1)
}
`,
			want: `
main: 2:2
$defer: 2:8`,
		},
		{
			// A generator's body is moved into a function of its own. The
			// function the user wrote only returns it.
			name: "yield_stmt",
			prog: `func gen() {
	yield 1
	yield 2
}
func main() {}
`,
			want: `
gen:
$anon: 2:2 3:2
main:`,
		},
		{
			name: "break_stmt_and_continue_stmt",
			prog: `func main() {
	while true {
		if true {
			continue
		}
		break
	}
}
`,
			want: `main: 2:2 3:3 4:4 6:3`,
		},
		{
			// In a script without a main function every statement is in a
			// synthesized main, and the functions are nested in it.
			name: "simple_script",
			prog: `var x = 1
print(x)
func f() {
	return x
}
`,
			want: `
main: 1:1 2:1 3:1
f: 4:2`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStmtStarts(t, tt.prog, tt.want)
		})
	}
}

func TestStmtStartsLambdas(t *testing.T) {
	// A one-line lambda in a pipeline has a statement start of its own, on the
	// same line as the statement that contains it, in another function.
	requireStmtStarts(t, `func main() {
	[1, 2] | map(&x -> x * 2)
}
`, `
main: 2:2
$anon: 2:21`)

	requireStmtStarts(t, `func main() {
	[1, 2] | map(func(x) { return x * 2 })
}
`, `
main: 2:2
$anon: 2:25`)
}

func TestShortLambdaBodyParseError(t *testing.T) {
	// The synthesized return statement of a short lambda takes its position from
	// the body expression. A body that is an invalid exec expression must be
	// reported as the error it is, not crash the parser.
	_, err := compile("var f = &x -> e`ls {x...}y`\n")
	require.ErrorContains(t, err, "cannot expand complex argument")
}

func TestStmtStartsTwoStatementsOnOneLine(t *testing.T) {
	requireStmtStarts(t, `func main() {
	print(1); print(2)
}
`, `main: 2:2 2:12`)
}

func TestStmtStartsAdjacent(t *testing.T) {
	// Each of two adjacent single-instruction statements on one line has a
	// statement start, even though both are on the same line.
	requireStmtStarts(t, `func main() {
	while true {
		if true { break }
		break; break
	}
}
`, `main: 2:2 3:3 3:13 4:3 4:10`)
}

func TestStmtStartsVarWithoutInitializer(t *testing.T) {
	// A declaration that emits nothing must not leave its statement mark on
	// whatever is emitted next: not on the jump that ends an if body, and not on
	// the implicit return of a function whose body is only the declaration.
	requireStmtStarts(t, `func main() {
	var total = 0
	if total == 0 {
		var tail
	}
	print(total)
}
func late() {
	var last
}
`, `
main: 2:2 3:2 6:2
late:`)

	// In a loop a declaration without an initializer does emit an instruction
	// (it creates a fresh variable for each iteration), so it has a start.
	requireStmtStarts(t, `func main() {
	var n = 0
	while n < 3 {
		var tmp
		n++
	}
}
`, `main: 2:2 3:2 4:3 5:3`)
}

func TestStmtStartsNestedFunctionsDoNotFlagInitCallFrame(t *testing.T) {
	// The statements that contain a function literal (a nested func, a lambda
	// and a defer) get their start in the enclosing function. The first
	// instruction of the literal's own function, OpInitCallFrame, which is
	// emitted in the middle of the statement, must not be flagged.
	const prog = `func main() {
	var x = 1
	func nested() {
		return x
	}
	var f = func() { return x }
	defer print(x)
}
`
	_, fns := compileFns(t, prog)
	require.Len(t, fns, 6) // main, nested, $anon, $defer, $init, $main
	for _, fn := range fns {
		locs := fn.Locations()
		require.NotEmpty(t, locs, fn.NameForTest())
		require.False(t, locs[0].Stmt, "%s: ip 0 is a statement start", fn.NameForTest())
	}

	requireStmtStarts(t, prog, `
main: 2:2 3:2 6:2 7:2
nested: 4:3
$anon: 6:19
$defer: 7:8`)
}

func TestStmtStartsForHeader(t *testing.T) {
	const prog = `func main() {
	for i in [1, 2, 3] {
		if i == 1 {
			continue
		}
		if i == 3 {
			break
		}
		print(i)
	}
}
`
	// The header is a statement start on entry and once more at the top of each
	// iteration, after the body. An exception that unwinds the loop is not one:
	// the rethrow has no position.
	requireStmtStarts(t, prog, `main: 2:2 3:3 4:4 6:3 7:4 9:3 2:2`)

	m, fns := compileFns(t, prog)
	main := fnNamed(t, fns, "main")
	instrs := main.Instrs()

	headers := stmtEntriesAt(main, 2, 2)
	require.Len(t, headers, 2)
	iterHeader := headers[1]

	// `continue` lands on the per-iteration header.
	cont := stmtEntriesAt(main, 4, 4)
	require.Len(t, cont, 1)
	require.Equal(t, vm.OpJump, instrs[cont[0].IP].Op())
	require.Equal(t, iterHeader.IP, int(instrs[cont[0].IP].Op1()))

	// `break` leaves the loop, skipping the header and the code after it that
	// is not user code.
	brk := stmtEntriesAt(main, 7, 4)
	require.Len(t, brk, 1)
	require.Equal(t, vm.OpJump, instrs[brk[0].IP].Op())
	breakTarget := int(instrs[brk[0].IP].Op1())
	require.Greater(t, breakTarget, iterHeader.IP)
	loc, ok := m.GetLocationForTest(main, breakTarget)
	require.True(t, ok)
	require.False(t, loc.Stmt, "break lands on a statement start")

	// The calls the loop makes (iterate, next and close) are attributed to the
	// `for`, not to nowhere: a failure inside the iterator shows the `for` line
	// in the stack of the function that contains the loop.
	for ip, instr := range instrs {
		if instr.Op() != vm.OpCall {
			continue
		}
		loc, ok := m.GetLocationForTest(main, ip)
		require.True(t, ok)
		require.NotZero(t, loc.Line, "call at ip %d has no line", ip)
	}
}

func TestStmtStartsWhileHeader(t *testing.T) {
	const prog = `func main() {
	var x = 0
	while x < 3 {
		x++
	}
}
`
	requireStmtStarts(t, prog, `main: 2:2 3:2 4:3`)

	m, fns := compileFns(t, prog)
	main := fnNamed(t, fns, "main")
	instrs := main.Instrs()

	headers := stmtEntriesAt(main, 3, 2)
	require.Len(t, headers, 1)

	// The header is the first instruction of the predicate, which is where the
	// loop jumps back to. The jump itself is not a statement start.
	var backEdges []int
	for ip, instr := range instrs {
		if instr.Op() == vm.OpJump && int(instr.Op1()) <= ip {
			backEdges = append(backEdges, ip)
		}
	}
	require.Len(t, backEdges, 1)
	require.Equal(t, headers[0].IP, int(instrs[backEdges[0]].Op1()))
	loc, ok := m.GetLocationForTest(main, backEdges[0])
	require.True(t, ok)
	require.False(t, loc.Stmt, "the back edge is a statement start")
}

func TestStmtStartsEmptyScript(t *testing.T) {
	// Nothing in the program has a position, so no entry has a file or a line.
	// In particular the file must not be literal 0 of the package, which is the
	// name of a function.
	_, fns := compileFns(t, ``)
	require.NotEmpty(t, fns)
	for _, fn := range fns {
		requirePositionTable(t, fn)
		for _, loc := range fn.Locations() {
			require.Empty(t, loc.File, fn.NameForTest())
			require.Zero(t, loc.Line, fn.NameForTest())
			require.False(t, loc.Stmt, fn.NameForTest())
		}
	}
}

func TestLocationsReturnsCopy(t *testing.T) {
	_, fns := compileFns(t, allStatementsProg)
	main := fnNamed(t, fns, "main")

	locs := main.Locations()
	require.NotEmpty(t, locs)
	original := slices.Clone(locs)

	for i := range locs {
		locs[i] = vm.LocationInfo{IP: -1, File: "changed", Line: -1, Col: -1, Stmt: true}
	}

	require.Equal(t, original, main.Locations())
}

func TestLocations(t *testing.T) {
	_, fns := compileFns(t, `func main() {
	print(1)
}
`)

	// The prologue and the implicit return are at the `func`, and the statement
	// is at the call. The instructions after the statement start have an entry
	// of their own: a statement start covers only its own instruction. Column
	// is recorded for statement starts only.
	require.Equal(t, []vm.LocationInfo{
		{IP: 0, File: "main.b3", Line: 1},
		{IP: 1, File: "main.b3", Line: 2, Col: 2, Stmt: true},
		{IP: 2, File: "main.b3", Line: 2},
		{IP: 4, File: "main.b3", Line: 1},
	}, fnNamed(t, fns, "main").Locations())

	// Synthesized code has no position, hence no file.
	require.Equal(t, []vm.LocationInfo{
		{IP: 0},
	}, fnNamed(t, fns, "$init").Locations())
}

func TestGetLocation(t *testing.T) {
	m, fns := compileFns(t, allStatementsProg)

	// The entry that covers an ip is the last one that starts at or before it,
	// for every ip of every function and a little beyond both ends.
	for _, fn := range fns {
		locs := fn.Locations()
		n := len(fn.Instrs())
		for ip := -2; ip <= n+2; ip++ {
			var want *vm.LocationInfo
			for i := range locs {
				if locs[i].IP <= ip {
					want = &locs[i]
				}
			}

			got, ok := m.GetLocationForTest(fn, ip)
			if want == nil {
				require.False(t, ok, "%s: ip %d", fn.NameForTest(), ip)
				continue
			}
			require.True(t, ok, "%s: ip %d", fn.NameForTest(), ip)
			require.Equal(t, *want, got, "%s: ip %d", fn.NameForTest(), ip)
		}
	}

	main := fnNamed(t, fns, "main")
	locs := main.Locations()
	first, last := locs[0], locs[len(locs)-1]
	n := len(main.Instrs())

	// Before the first entry there is no location.
	_, ok := m.GetLocationForTest(main, -1)
	require.False(t, ok)

	// At the first entry, and after the last one.
	got, ok := m.GetLocationForTest(main, 0)
	require.True(t, ok)
	require.Equal(t, first, got)

	for _, ip := range []int{last.IP, n - 1, n, n + 1000} {
		got, ok = m.GetLocationForTest(main, ip)
		require.True(t, ok, "ip %d", ip)
		require.Equal(t, last, got, "ip %d", ip)
	}

	// Exactly at each entry and just before it.
	for i, loc := range locs {
		got, ok = m.GetLocationForTest(main, loc.IP)
		require.True(t, ok)
		require.Equal(t, loc, got)
		if i > 0 {
			got, ok = m.GetLocationForTest(main, loc.IP-1)
			require.True(t, ok)
			require.Equal(t, locs[i-1], got)
		}
	}

	// A function with no entries has no location.
	_, ok = m.GetLocationForTest(new(vm.Fn), 0)
	require.False(t, ok)
}
