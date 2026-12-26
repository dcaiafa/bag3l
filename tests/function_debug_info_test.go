package tests

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/ast"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The tests in this file compile a program and look at the debug table of the
// functions the compiler produced, (*vm.Fn).DebugInfo. They use the helpers of
// position_table_test.go.
//
// Line and column numbers in expectations are those of the program text. An ip
// is an index into the function's bytecode: where an expectation spells one
// out, it was read off the code the compiler produces for the program, and the
// comment says what is at that ip.

// srcPos is a position in main.b3, the file compile gives the program.
func srcPos(line, col int) vm.SourcePos {
	return vm.SourcePos{File: "main.b3", Line: line, Col: col}
}

// fnWhere returns the one function whose debug table satisfies match. what
// describes it in the failure message.
func fnWhere(
	t *testing.T,
	fns []*vm.Fn,
	what string,
	match func(info vm.FnDebugInfo) bool,
) *vm.Fn {
	t.Helper()

	var found *vm.Fn
	for _, fn := range fns {
		if !match(fn.DebugInfo()) {
			continue
		}
		require.Nil(t, found, "more than one function: %s", what)
		found = fn
	}
	require.NotNil(t, found, "no function: %s", what)
	return found
}

// fnsNamed returns the functions called name, in creation order.
func fnsNamed(fns []*vm.Fn, name string) []*vm.Fn {
	var found []*vm.Fn
	for _, fn := range fns {
		if fn.NameForTest() == name {
			found = append(found, fn)
		}
	}
	return found
}

// fnOfKind returns the one function of the given kind.
func fnOfKind(t *testing.T, fns []*vm.Fn, kind vm.FnKind) *vm.Fn {
	t.Helper()
	return fnWhere(t, fns, kind.String(), func(info vm.FnDebugInfo) bool {
		return info.Kind == kind
	})
}

func liftedMark(lifted bool) string {
	if lifted {
		return "*"
	}
	return ""
}

// paramsOf describes the parameters of fn as "name:index", with a * after the
// name when the parameter is lifted.
func paramsOf(fn *vm.Fn) string {
	var parts []string
	for _, p := range fn.DebugInfo().Params {
		parts = append(parts, fmt.Sprintf("%s%s:%d", p.Name, liftedMark(p.Lifted), p.Index))
	}
	return strings.Join(parts, " ")
}

// localsOf describes the locals of fn as "name@slot[scopeStart,scopeEnd)", with
// a * after the name when the local is lifted.
func localsOf(fn *vm.Fn) string {
	var parts []string
	for _, l := range fn.DebugInfo().Locals {
		parts = append(parts, fmt.Sprintf("%s%s@%d[%d,%d)",
			l.Name, liftedMark(l.Lifted), l.Slot, l.ScopeStart, l.ScopeEnd))
	}
	return strings.Join(parts, " ")
}

func originString(o vm.VarOrigin) string {
	switch o.Kind {
	case vm.OriginParam:
		return fmt.Sprintf("param#%d", o.Index)
	case vm.OriginLocal:
		return fmt.Sprintf("local#%d", o.Index)
	case vm.OriginCapture:
		return fmt.Sprintf("capture#%d", o.Index)
	default:
		return "none"
	}
}

// capturesOf describes the captures of fn as "name<-origin".
func capturesOf(fn *vm.Fn) string {
	var parts []string
	for _, c := range fn.DebugInfo().Captures {
		parts = append(parts, fmt.Sprintf("%s<-%s", c.Name, originString(c.Origin)))
	}
	return strings.Join(parts, " ")
}

// resolveName finds what name denotes at ip in the function described by info,
// reading the table the way the documentation of vm.FnDebugInfo says to: innermost
// first, among the locals whose range contains ip the one with the greatest
// ScopeStart, then the parameters if the prologue is over, then the captures.
func resolveName(info vm.FnDebugInfo, name string, ip int) (vm.VarOrigin, bool) {
	var best *vm.LocalInfo
	for i := range info.Locals {
		l := &info.Locals[i]
		if l.Name != name || ip < l.ScopeStart || ip >= l.ScopeEnd {
			continue
		}
		if best == nil || l.ScopeStart > best.ScopeStart {
			best = l
		}
	}
	if best != nil {
		return vm.VarOrigin{Kind: vm.OriginLocal, Index: best.Slot}, true
	}

	if ip >= info.PrologueEnd {
		for _, p := range info.Params {
			if p.Name == name {
				return vm.VarOrigin{Kind: vm.OriginParam, Index: p.Index}, true
			}
		}
	}

	for _, c := range info.Captures {
		if c.Name == name {
			return vm.VarOrigin{Kind: vm.OriginCapture, Index: c.Index}, true
		}
	}
	return vm.VarOrigin{}, false
}

// followOrigin finds the variable the user sees behind the capture c of fn,
// following the chain of origins through the wrappers the compiler synthesized,
// as the documentation of vm.CaptureInfo says to. It returns a function and a
// variable of it.
func followOrigin(fn *vm.Fn, c vm.CaptureInfo) (*vm.Fn, vm.VarOrigin) {
	cur := fn.DebugInfo().Parent
	o := c.Origin
	for o.Kind == vm.OriginCapture {
		info := cur.DebugInfo()
		if info.Kind != vm.FnKindIterBody && info.Kind != vm.FnKindDeferThunk {
			break
		}
		o = info.Captures[o.Index].Origin
		cur = info.Parent
	}
	return cur, o
}

// opIPs returns the ips of the instructions of fn that satisfy match.
func opIPs(fn *vm.Fn, match func(instr vm.Instr) bool) []int {
	var ips []int
	for ip, instr := range fn.Instrs() {
		if match(instr) {
			ips = append(ips, ip)
		}
	}
	return ips
}

// storeIPs returns the ips of the instructions that store into local slot.
func storeIPs(fn *vm.Fn, slot int) []int {
	return opIPs(fn, func(instr vm.Instr) bool {
		return (instr.Op() == vm.OpStoreLocal || instr.Op() == vm.OpStoreLocalDeref) &&
			int(instr.Op1()) == slot
	})
}

// requireDebugInfoInvariants checks what is true of the debug table of every
// function the compiler emits, and that the table agrees with the code and with
// the table of the enclosing function.
func requireDebugInfoInvariants(t *testing.T, fn *vm.Fn) {
	t.Helper()

	info := fn.DebugInfo()
	name := info.Name
	instrs := fn.Instrs()
	n := len(instrs)

	require.NotEqual(t, vm.FnKindUnknown, info.Kind, "%s", name)
	require.NotEmpty(t, instrs, "%s", name)

	// The frame is set up by the first instruction, whose operand is the number of
	// locals. The lifted parameters are boxed by the instructions that follow it,
	// and they are all there is in the prologue.
	require.Equal(t, vm.OpInitCallFrame, instrs[0].Op(), "%s", name)
	require.Equal(t, info.NumLocals, int(instrs[0].Op1()), "%s", name)
	require.GreaterOrEqual(t, info.PrologueEnd, 1, "%s", name)
	require.LessOrEqual(t, info.PrologueEnd, n, "%s", name)
	for ip := 1; ip < info.PrologueEnd; ip++ {
		require.Equal(t, vm.OpLiftArg, instrs[ip].Op(), "%s: ip %d", name, ip)
	}
	lifted := map[int]bool{}
	for _, p := range info.Params {
		if p.Lifted {
			lifted[p.Index] = true
		}
	}
	for ip := 1; ip < info.PrologueEnd; ip++ {
		require.True(t, lifted[int(instrs[ip].Op1())], "%s: OpLiftArg of an unlifted parameter", name)
		delete(lifted, int(instrs[ip].Op1()))
	}
	require.Empty(t, lifted, "%s: lifted parameters the prologue does not box", name)

	// Parameters are listed in declaration order.
	for i, p := range info.Params {
		require.Equal(t, i, p.Index, "%s: parameter %s", name, p.Name)
		require.NotEmpty(t, p.Name, "%s", name)
	}

	// Slots are never reused, so a slot is one variable. No temporary is listed.
	// A scope is inside the function and begins after the prologue. A lifted
	// local is the one whose declaration emitted OpInitLiftedLocal.
	slots := map[int]string{}
	for _, l := range info.Locals {
		require.NotEmpty(t, l.Name, "%s", name)
		require.False(t, strings.HasPrefix(l.Name, "$"), "%s: temporary %s", name, l.Name)
		require.Less(t, l.Slot, info.NumLocals, "%s: local %s", name, l.Name)
		require.NotContains(t, slots, l.Slot, "%s: %s and %s share a slot", name, slots[l.Slot], l.Name)
		slots[l.Slot] = l.Name

		require.GreaterOrEqual(t, l.ScopeStart, info.PrologueEnd, "%s: local %s", name, l.Name)
		require.LessOrEqual(t, l.ScopeStart, l.ScopeEnd, "%s: local %s", name, l.Name)
		require.LessOrEqual(t, l.ScopeEnd, n, "%s: local %s", name, l.Name)

		boxes := opIPs(fn, func(instr vm.Instr) bool {
			return instr.Op() == vm.OpInitLiftedLocal && int(instr.Op1()) == l.Slot
		})
		require.Equal(t, l.Lifted, len(boxes) > 0, "%s: local %s", name, l.Name)
	}

	// Captures are numbered in order, and each one says where it comes from in the
	// enclosing function. What it comes from is lifted, and has the same name.
	for i, c := range info.Captures {
		require.Equal(t, i, c.Index, "%s: capture %s", name, c.Name)
		require.NotNil(t, info.Parent, "%s: capture %s of a function with no parent", name, c.Name)

		parent := info.Parent.DebugInfo()
		switch c.Origin.Kind {
		case vm.OriginParam:
			require.Less(t, c.Origin.Index, len(parent.Params), "%s: capture %s", name, c.Name)
			p := parent.Params[c.Origin.Index]
			require.Equal(t, c.Name, p.Name, "%s: capture %s", name, c.Name)
			require.True(t, p.Lifted, "%s: capture %s of an unlifted parameter", name, c.Name)

		case vm.OriginLocal:
			var found []vm.LocalInfo
			for _, l := range parent.Locals {
				if l.Slot == c.Origin.Index {
					found = append(found, l)
				}
			}
			require.NotEmpty(t, found, "%s: capture %s of no local of %s", name, c.Name, parent.Name)
			require.Equal(t, c.Name, found[0].Name, "%s: capture %s", name, c.Name)
			require.True(t, found[0].Lifted, "%s: capture %s of an unlifted local", name, c.Name)

		case vm.OriginCapture:
			require.Less(t, c.Origin.Index, len(parent.Captures), "%s: capture %s", name, c.Name)
			require.Equal(t, c.Name, parent.Captures[c.Origin.Index].Name, "%s: capture %s", name, c.Name)

		default:
			require.Fail(t, "capture without an origin", "%s: capture %s", name, c.Name)
		}
	}

	// A function the user declares inside another function is a closure, and the
	// only functions without a parent are at package level.
	switch info.Kind {
	case vm.FnKindFunc, vm.FnKindPkgMain:
		require.Nil(t, info.Parent, "%s", name)
	case vm.FnKindClosure, vm.FnKindIterBody, vm.FnKindDeferThunk:
		require.NotNil(t, info.Parent, "%s", name)
	}
}

// Programs that have a bit of everything, like allStatementsProg in
// position_table_test.go.

// wrapProg has a generator, defers, and closures that capture through closures.
// It has no main function, so it is a simple script: every function in it is
// declared in the main function the compiler synthesizes.
const wrapProg = `func gen(a, b, unused) {
	var i = 0
	defer print("bye", a)
	while i < b {
		yield a + i
		i++
	}
}

func outer(z) {
	func inner(w) {
		defer print(z, w)
		var l = 1
		return func() { return l + z + w }
	}
	return inner(1)
}
`

// scopesProg has blocks of every kind.
const scopesProg = `func gen2(n) {
	for i in [1, 2] {
		var sq = i * i
		yield sq
	}
}

func main() {
	var a = 1
	if a {
		var b = 2
		print(b)
	} else {
		var c = 3
		print(c)
	}
	while a < 3 {
		var w = a
		a++
	}
	for i, j in pairs() {
		var inner = i + j
	}
	try {
		var t1 = 1
	} catch err {
		var c1 = err
		print(c1)
	}
	var arr = [1, 2]
	print(a)
}
func pairs() { yield 1, 2 }
`

// slotsProg has a function whose locals are in sibling blocks, loops, two
// try/catch with the same catch variable name, nested functions and literals.
// Like wrapProg, it is a simple script.
const slotsProg = `func pairs() { yield 1, 2 }
func xs() { return [1] }
func f(p, q) {
	var a = 1
	if p {
		var b = 2
		var arr = [1, [2, 3], {k: [4]}]
		print(b, arr)
	} else {
		var c = 3
		print(c)
	}
	if q {
		var d = 4
		print(d)
	}
	while a < 3 {
		var w = a
		a++
	}
	for i, j in pairs() {
		var inner = i + j
		for k in xs() {
			var deep = k
		}
	}
	try {
		var t1 = 1
	} catch err {
		var c1 = err
	}
	try {
		var t2 = 1
	} catch err {
		var c2 = err
	}
	func nested(n) {
		var m = n + a
		return func() { return m + p }
	}
	var o = {x: 1, y: {z: 2}}
	return nested(1)
}
`

// matchProg has a match in a loop, with nested patterns, a guard and variables of
// clauses that closures capture.
const matchProg = `func values() { return [[1, [2, {c: 3}]], {kind: "point", pos: [4, 5]}, 6] }
func main() {
	for v in values() {
		match v {
			[var a, [var b, {c: var c}]] when a < b {
				var sum = func() { return a + c }
				print(sum(), b)
			}
			{kind: "point", pos: [var x, var y]} {
				var sum = func() { return x + y }
				print(sum())
			}
			var other {
				print(other)
			}
		}
	}
}
`

func TestFnDebugInfoInvariantsOnReferencePrograms(t *testing.T) {
	progs := []struct {
		name string
		prog string
	}{
		{"all_statements", allStatementsProg},
		{"wrap", wrapProg},
		{"scopes", scopesProg},
		{"slots", slotsProg},
		{"match", matchProg},
	}
	for _, tt := range progs {
		t.Run(tt.name, func(t *testing.T) {
			_, fns := compileFns(t, tt.prog)
			require.NotEmpty(t, fns)
			for _, fn := range fns {
				requireDebugInfoInvariants(t, fn)
			}
		})
	}
}

func TestFnDebugInfoParamsAndLocals(t *testing.T) {
	_, fns := compileFns(t, `func add(a, b) {
	var s = a + b
	var t = s * 2
	return t
}
func main() {}
`)
	add := fnNamed(t, fns, "add")
	info := add.DebugInfo()
	instrs := add.Instrs()

	require.Equal(t, "add", info.Name)
	require.Equal(t, vm.FnKindFunc, info.Kind)
	require.Nil(t, info.Parent)
	require.Empty(t, info.Captures)
	require.Equal(t, 1, info.PrologueEnd)

	require.Equal(t, []vm.ParamInfo{
		{Name: "a", Index: 0, DeclPos: srcPos(1, 10)},
		{Name: "b", Index: 1, DeclPos: srcPos(1, 13)},
	}, info.Params)

	// The variables are declared in order, at their names. Each comes into scope
	// right after the store of its initial value, and is in scope until the end
	// of the function: the return that is the last instruction is the statement
	// that uses `t`.
	require.Equal(t, 2, info.NumLocals)
	require.Len(t, info.Locals, 2)
	s, tt := info.Locals[0], info.Locals[1]
	require.Equal(t, "s", s.Name)
	require.Equal(t, 0, s.Slot)
	require.Equal(t, srcPos(2, 6), s.DeclPos)
	require.Equal(t, "t", tt.Name)
	require.Equal(t, 1, tt.Slot)
	require.Equal(t, srcPos(3, 6), tt.DeclPos)

	require.Equal(t, []int{s.ScopeStart - 1}, storeIPs(add, s.Slot))
	require.Equal(t, []int{tt.ScopeStart - 1}, storeIPs(add, tt.Slot))
	require.Equal(t, len(instrs), s.ScopeEnd)
	require.Equal(t, len(instrs), tt.ScopeEnd)
}

func TestFnDebugInfoLocalScopeStart(t *testing.T) {
	_, fns := compileFns(t, `func pair() {
	return 1, 2
}
func main() {
	var x = 1
	var u
	var p, q = pair()
	var z = x + 1
}
func loop() {
	var n = 0
	while n < 3 {
		var tmp
		n++
	}
}
func lifted() {
	var a = 1
	var g = func() { return a }
	return g
}
`)

	// A variable is in scope from the instruction after the last store of its
	// declaration, so none of the code that computes the initial value sees it.
	main := fnNamed(t, fns, "main")
	locals := map[string]vm.LocalInfo{}
	for _, l := range main.DebugInfo().Locals {
		locals[l.Name] = l
	}
	require.Len(t, locals, 5)
	instrs := main.Instrs()

	x, u, p, q, z := locals["x"], locals["u"], locals["p"], locals["q"], locals["z"]
	require.Equal(t, []int{x.ScopeStart - 1}, storeIPs(main, x.Slot))
	require.Equal(t, []int{z.ScopeStart - 1}, storeIPs(main, z.Slot))

	// `var u` emits no instruction, so it comes into scope where `x` did.
	require.Equal(t, x.ScopeStart, u.ScopeStart)

	// The values of `var p, q = pair()` are stored right to left: `q`, then `p`.
	// The variables are in scope after the last store, which is `p`'s.
	require.Equal(t, p.ScopeStart, q.ScopeStart)
	require.Equal(t, []int{q.ScopeStart - 2}, storeIPs(main, q.Slot))
	require.Equal(t, []int{p.ScopeStart - 1}, storeIPs(main, p.Slot))

	// The code that computes the value of `z` comes before its scope. Reading `x`
	// is part of it.
	var loadsX []int
	for ip := q.ScopeStart; ip < z.ScopeStart; ip++ {
		if instrs[ip].Op() == vm.OpLoadLocal && int(instrs[ip].Op1()) == x.Slot {
			loadsX = append(loadsX, ip)
		}
	}
	require.Len(t, loadsX, 1)
	info := main.DebugInfo()
	_, found := resolveName(info, "z", loadsX[0])
	require.False(t, found, "z is visible in its own initializer")
	_, found = resolveName(info, "z", z.ScopeStart)
	require.True(t, found)

	// In a loop, a declaration without an initial value does emit an instruction:
	// it creates a new variable for each iteration. The scope starts after it.
	loop := fnNamed(t, fns, "loop")
	var tmp vm.LocalInfo
	for _, l := range loop.DebugInfo().Locals {
		if l.Name == "tmp" {
			tmp = l
		}
	}
	require.Equal(t, "tmp", tmp.Name)
	require.Equal(t, vm.OpInitLocal, loop.Instrs()[tmp.ScopeStart-1].Op())
	require.Equal(t, tmp.Slot, int(loop.Instrs()[tmp.ScopeStart-1].Op1()))

	// A lifted variable is stored through its box, which is made before the value
	// is computed.
	lifted := fnNamed(t, fns, "lifted")
	a := lifted.DebugInfo().Locals[0]
	require.Equal(t, "a", a.Name)
	require.True(t, a.Lifted)
	require.Equal(t, vm.OpInitLiftedLocal, lifted.Instrs()[1].Op())
	require.Equal(t, vm.OpStoreLocalDeref, lifted.Instrs()[a.ScopeStart-1].Op())
	require.Equal(t, a.Slot, int(lifted.Instrs()[a.ScopeStart-1].Op1()))
}

func TestFnDebugInfoNameLookup(t *testing.T) {
	_, fns := compileFns(t, `func f(x) {
	var y = x
	if y {
		var x = x + 1
		print(x)
	}
	print(x)
}
func main() {}
`)
	f := fnNamed(t, fns, "f")
	info := f.DebugInfo()
	instrs := f.Instrs()

	require.Equal(t, "x:0", paramsOf(f))
	var inner vm.LocalInfo
	for _, l := range info.Locals {
		if l.Name == "x" {
			inner = l
		}
	}
	require.Equal(t, "x", inner.Name)

	param := vm.VarOrigin{Kind: vm.OriginParam, Index: 0}
	local := vm.VarOrigin{Kind: vm.OriginLocal, Index: inner.Slot}

	// Parameters can be read once the prologue is over, not before.
	_, found := resolveName(info, "x", info.PrologueEnd-1)
	require.False(t, found)
	got, found := resolveName(info, "x", info.PrologueEnd)
	require.True(t, found)
	require.Equal(t, param, got)

	// The initializer of the inner `x` reads the parameter: the variable it
	// declares is not in scope yet.
	store := storeIPs(f, inner.Slot)
	require.Len(t, store, 1)
	var loadParam int
	for ip := store[0]; ip > 0; ip-- {
		if instrs[ip].Op() == vm.OpLoadArg {
			loadParam = ip
			break
		}
	}
	require.NotZero(t, loadParam)
	got, found = resolveName(info, "x", loadParam)
	require.True(t, found)
	require.Equal(t, param, got)

	// In the rest of the block, `x` is the inner variable, which hides the
	// parameter.
	got, found = resolveName(info, "x", inner.ScopeStart)
	require.True(t, found)
	require.Equal(t, local, got)
	got, found = resolveName(info, "x", inner.ScopeEnd-1)
	require.True(t, found)
	require.Equal(t, local, got)

	// After the block it is the parameter again.
	got, found = resolveName(info, "x", inner.ScopeEnd)
	require.True(t, found)
	require.Equal(t, param, got)

	// A name that is nothing in the function is not found.
	_, found = resolveName(info, "nothing", inner.ScopeStart)
	require.False(t, found)
}

func TestFnDebugInfoBlockScopes(t *testing.T) {
	_, fns := compileFns(t, scopesProg)
	main := fnNamed(t, fns, "main")

	// The scope of `a` and `arr`, the variables of the function body, ends
	// with the function, after the return the compiler adds. `main` has 96 instructions.
	//
	// Slots 4, 7, 9 and 13 are the compiler's temporaries: `$iter`, `$ok`, the
	// catch variable of the `for` and the list literal builder. They are not
	// listed.
	require.Equal(t, 96, len(main.Instrs()))
	require.Equal(t, 15, main.DebugInfo().NumLocals)
	require.Equal(t, strings.Join([]string{
		"a@0[3,96)",      // function body
		"b@1[7,10)",      // `if` block
		"c@2[13,16)",     // `else` block, disjoint from the `if` block
		"w@3[24,28)",     // `while` block
		"i@5[41,64)",     // `for` variables: in the block of the `try` the loop is
		"j@6[41,64)",     // rewritten to, after the first `next`
		"inner@8[53,53)", // the last statement of its block: empty
		"t1@10[75,75)",   // same, in a `try` block
		"err@11[77,82)",  // catch variable: the `catch` block
		"c1@12[79,82)",   // the block of the catch statements, inside it
		"arr@14[92,96)",  // function body
	}, " "), localsOf(main))
}

func TestFnDebugInfoSiblingBlocksAreDisjoint(t *testing.T) {
	_, fns := compileFns(t, scopesProg)
	info := fnNamed(t, fns, "main").DebugInfo()

	locals := map[string]vm.LocalInfo{}
	for _, l := range info.Locals {
		locals[l.Name] = l
	}

	// The blocks of an `if` and its `else` are next to each other.
	b, c := locals["b"], locals["c"]
	require.Less(t, b.ScopeStart, b.ScopeEnd)
	require.Less(t, c.ScopeStart, c.ScopeEnd)
	require.LessOrEqual(t, b.ScopeEnd, c.ScopeStart)

	// So are the blocks of statements one after the other.
	w := locals["w"]
	require.LessOrEqual(t, c.ScopeEnd, w.ScopeStart)

	// A variable of the function body is in scope in all of them.
	a := locals["a"]
	for _, l := range []vm.LocalInfo{b, c, w} {
		require.LessOrEqual(t, a.ScopeStart, l.ScopeStart, l.Name)
		require.LessOrEqual(t, l.ScopeEnd, a.ScopeEnd, l.Name)
	}

	// The same name in two blocks is two variables with the ranges of their own.
	// `err` is the catch variable. There are two catch blocks in slotsProg.
	_, fns = compileFns(t, slotsProg)
	var errs []vm.LocalInfo
	for _, l := range fnNamed(t, fns, "f").DebugInfo().Locals {
		if l.Name == "err" {
			errs = append(errs, l)
		}
	}
	require.Len(t, errs, 2)
	require.NotEqual(t, errs[0].Slot, errs[1].Slot)
	require.LessOrEqual(t, errs[0].ScopeEnd, errs[1].ScopeStart)
}

func TestFnDebugInfoLocalDeclarations(t *testing.T) {
	_, fns := compileFns(t, `func pairs() { yield 1, 2 }
func main() {
	var v = 1
	for i, j in pairs() {
		print(i, j)
	}
	try {
		print(v)
	} catch err {
		print(err)
	}
	func nested() {}
}
`)
	main := fnNamed(t, fns, "main")

	// `var`, the variables of a `for`, the variable of a `catch` and a nested
	// function are all locals. A nested function is declared at its `func`
	// keyword.
	var names, positions []string
	for _, l := range main.DebugInfo().Locals {
		names = append(names, l.Name)
		positions = append(positions, fmt.Sprintf("%d:%d", l.DeclPos.Line, l.DeclPos.Col))
		require.Equal(t, "main.b3", l.DeclPos.File)
	}
	require.Equal(t, []string{"v", "i", "j", "err", "nested"}, names)
	require.Equal(t, []string{"3:6", "4:6", "4:9", "9:10", "12:2"}, positions)
}

func TestFnDebugInfoLiftedFlags(t *testing.T) {
	_, fns := compileFns(t, `func f(p, q) {
	var a = 1
	var b = 2
	var g = func() { return q + b }
	return g
}
func main() {}
`)
	f := fnNamed(t, fns, "f")
	info := f.DebugInfo()

	// `q` and `b` are used by the closure; the others are not. A lifted
	// parameter is boxed in the prologue, one OpLiftArg after OpInitCallFrame.
	require.Equal(t, "p:0 q*:1", paramsOf(f))
	require.Equal(t, 2, info.PrologueEnd)
	require.Equal(t, vm.OpLiftArg, f.Instrs()[1].Op())
	require.Equal(t, uint32(1), f.Instrs()[1].Op1())

	var lifted []string
	for _, l := range info.Locals {
		lifted = append(lifted, fmt.Sprintf("%s=%v", l.Name, l.Lifted))
	}
	require.Equal(t, []string{"a=false", "b=true", "g=false"}, lifted)
}

func TestFnDebugInfoPrologueEnd(t *testing.T) {
	_, fns := compileFns(t, `func f(a, b, c) {
	return func() { return a + c }
}
func g(x) {
	return x
}
func h() {}
func main() {}
`)

	// The parameters can be read from the end of the prologue: after the frame
	// is set up and the lifted parameters are boxed.
	f := fnNamed(t, fns, "f")
	require.Equal(t, "a*:0 b:1 c*:2", paramsOf(f))
	instrs := f.Instrs()
	require.Equal(t, 3, f.DebugInfo().PrologueEnd)
	require.Equal(t, vm.OpInitCallFrame, instrs[0].Op())
	require.Equal(t, vm.OpLiftArg, instrs[1].Op())
	require.Equal(t, uint32(0), instrs[1].Op1())
	require.Equal(t, vm.OpLiftArg, instrs[2].Op())
	require.Equal(t, uint32(2), instrs[2].Op1())
	require.NotEqual(t, vm.OpLiftArg, instrs[3].Op())

	// Nothing to box.
	require.Equal(t, 1, fnNamed(t, fns, "g").DebugInfo().PrologueEnd)
	require.Equal(t, 1, fnNamed(t, fns, "h").DebugInfo().PrologueEnd)
	require.Equal(t, 1, fnNamed(t, fns, "$init").DebugInfo().PrologueEnd)
}

func TestFnDebugInfoFunctionLevelLocalsCoverTheFinalReturn(t *testing.T) {
	_, fns := compileFns(t, `func f() {
	var x = 1
}
func g() {
	var y = 1
	return y
}
func gen() {
	var z = 1
	yield z
}
func main() {}
`)

	// The compiler adds a return to a function that does not end with one. A stop
	// on it must still show the variables of the function.
	f := fnNamed(t, fns, "f")
	instrs := f.Instrs()
	last := len(instrs) - 1
	require.Equal(t, vm.OpRet, instrs[last].Op())
	x := f.DebugInfo().Locals[0]
	require.Equal(t, "x", x.Name)
	require.Equal(t, last, x.ScopeStart, "the return follows the store directly")
	require.Equal(t, len(instrs), x.ScopeEnd)

	// A function that ends with a return of its own ends the same way.
	g := fnNamed(t, fns, "g")
	instrs = g.Instrs()
	require.Equal(t, vm.OpRet, instrs[len(instrs)-1].Op())
	require.Equal(t, len(instrs), g.DebugInfo().Locals[0].ScopeEnd)

	// The body of a generator ends with OpIterRet.
	body := fnOfKind(t, fns, vm.FnKindIterBody)
	instrs = body.Instrs()
	require.Equal(t, vm.OpIterRet, instrs[len(instrs)-1].Op())
	z := body.DebugInfo().Locals[0]
	require.Equal(t, "z", z.Name)
	require.Equal(t, len(instrs), z.ScopeEnd)
}

func TestFnDebugInfoClosureCaptures(t *testing.T) {
	_, fns := compileFns(t, `func main() {
	var a = 1
	var b = 2
	var f = func(c) {
		var d = a + c
		return func() { return d + b + a }
	}
}
`)
	lambdas := fnsNamed(fns, "$anon")
	require.Len(t, lambdas, 2)
	f, inner := lambdas[0], lambdas[1]

	// A closure captures what its body mentions, in the order it first mentions
	// it, and says where the variable comes from in the function around it. `f`
	// takes `a` and `b` from `main`. The function inside `f` takes `d` from `f`
	// and, since `f` has captured them, `b` and `a` from `f`'s captures.
	require.Equal(t, "a<-local#0 b<-local#1", capturesOf(f))
	require.Equal(t, "d<-local#0 b<-capture#1 a<-capture#0", capturesOf(inner))

	require.Same(t, fnNamed(t, fns, "main"), f.DebugInfo().Parent)
	require.Same(t, f, inner.DebugInfo().Parent)
	require.Equal(t, vm.FnKindClosure, f.DebugInfo().Kind)
	require.Equal(t, vm.FnKindClosure, inner.DebugInfo().Kind)

	// What a closure captures is lifted in the function it comes from.
	main := fnNamed(t, fns, "main")
	require.Contains(t, localsOf(main), "a*@0")
	require.Contains(t, localsOf(main), "b*@1")
	require.Equal(t, "c:0", paramsOf(f))
	require.Contains(t, localsOf(f), "d*@0")
}

func TestFnDebugInfoGenerator(t *testing.T) {
	_, fns := compileFns(t, `func gen(a, b, unused) {
	var i = 0
	defer print("bye", a)
	while i < b {
		yield a + i
		i++
	}
}
func main() {}
`)
	gen := fnNamed(t, fns, "gen")
	body := fnOfKind(t, fns, vm.FnKindIterBody)
	thunk := fnOfKind(t, fns, vm.FnKindDeferThunk)

	// The function the user wrote keeps the parameters and returns the iterator.
	// Everything else is in the body: the locals, and captures of the parameters
	// the body uses. `unused` is not used, so the body cannot see it.
	genInfo := gen.DebugInfo()
	require.Equal(t, vm.FnKindFunc, genInfo.Kind)
	require.Equal(t, "a*:0 b*:1 unused:2", paramsOf(gen))
	require.Empty(t, genInfo.Locals)
	require.Empty(t, genInfo.Captures)
	require.Equal(t, 3, genInfo.PrologueEnd)

	bodyInfo := body.DebugInfo()
	require.Equal(t, "$anon", bodyInfo.Name)
	require.Same(t, gen, bodyInfo.Parent)
	require.Empty(t, bodyInfo.Params)
	require.Equal(t, 1, bodyInfo.PrologueEnd)
	require.Equal(t, "a<-param#0 b<-param#1", capturesOf(body))
	require.Equal(t, 1, bodyInfo.NumLocals)
	require.Len(t, bodyInfo.Locals, 1)
	require.Equal(t, "i", bodyInfo.Locals[0].Name)
	require.False(t, bodyInfo.Locals[0].Lifted)

	// It is declared where the generator is.
	require.Equal(t, srcPos(1, 1), genInfo.DeclPos)
	require.Equal(t, genInfo.DeclPos, bodyInfo.DeclPos)
	require.Equal(t, srcPos(8, 1), genInfo.EndPos)
	require.Equal(t, genInfo.EndPos, bodyInfo.EndPos)

	// The `defer` is in the body, and what it captures comes from the body, which
	// captured it from `gen`.
	thunkInfo := thunk.DebugInfo()
	require.Same(t, body, thunkInfo.Parent)
	require.Equal(t, "a<-capture#0", capturesOf(thunk))
	require.Equal(t, vm.OriginCapture, thunkInfo.Captures[0].Origin.Kind)

	// The variable the user sees is parameter 0 of the generator.
	owner, origin := followOrigin(thunk, thunkInfo.Captures[0])
	require.Same(t, gen, owner)
	require.Equal(t, vm.VarOrigin{Kind: vm.OriginParam, Index: 0}, origin)
	require.Equal(t, "a", genInfo.Params[origin.Index].Name)
}

func TestFnDebugInfoDefer(t *testing.T) {
	_, fns := compileFns(t, `func f(a) {
	var local = 1
	defer print("bye", a, local)
}
func main() {}
`)
	f := fnNamed(t, fns, "f")
	thunk := fnOfKind(t, fns, vm.FnKindDeferThunk)
	info := thunk.DebugInfo()

	// The thunk is declared where the `defer` is. It has no closing token of its
	// own, and no parameters or locals: it only calls.
	require.Equal(t, "$defer", info.Name)
	require.Same(t, f, info.Parent)
	require.Equal(t, srcPos(3, 2), info.DeclPos)
	require.Equal(t, vm.SourcePos{}, info.EndPos)
	require.Empty(t, info.Params)
	require.Empty(t, info.Locals)
	require.Zero(t, info.NumLocals)
	require.Equal(t, 1, info.PrologueEnd)

	// What the call mentions is captured by name, from the function around it.
	require.Equal(t, "a<-param#0 local<-local#0", capturesOf(thunk))
	require.Equal(t, "a*:0", paramsOf(f))
	require.Contains(t, localsOf(f), "local*@0")

	// A thunk that is not in a wrapper is a user function's: the chain stops there.
	owner, origin := followOrigin(thunk, info.Captures[0])
	require.Same(t, f, owner)
	require.Equal(t, vm.VarOrigin{Kind: vm.OriginParam, Index: 0}, origin)

	// The thunk is declared at the `defer` for the debugger, but the code of the
	// thunk has no position of its own, as before: its prologue is not attributed
	// to the source. (Positioning it would change the order in which the file
	// names are added to the package's literals, and so the bytecode.)
	locs := thunk.Locations()
	require.NotEmpty(t, locs)
	require.Equal(t, vm.LocationInfo{IP: 0}, locs[0])
}

func TestFnDebugInfoDeferInClosureChain(t *testing.T) {
	_, fns := compileFns(t, wrapProg)

	// `inner` is a closure of `outer`, and it defers a call that mentions `z`,
	// which `inner` itself captured, and `w`, its own parameter.
	inner := fnNamed(t, fns, "inner")
	thunk := fnWhere(t, fns, "the thunk in inner", func(info vm.FnDebugInfo) bool {
		return info.Kind == vm.FnKindDeferThunk && info.Parent == inner
	})
	require.Equal(t, "z<-capture#0 w<-param#0", capturesOf(thunk))

	// `inner` is a function the user wrote, so the chain stops there. `z` is one
	// of its captures.
	owner, origin := followOrigin(thunk, thunk.DebugInfo().Captures[0])
	require.Same(t, inner, owner)
	require.Equal(t, vm.VarOrigin{Kind: vm.OriginCapture, Index: 0}, origin)
	owner, origin = followOrigin(thunk, thunk.DebugInfo().Captures[1])
	require.Same(t, inner, owner)
	require.Equal(t, vm.VarOrigin{Kind: vm.OriginParam, Index: 0}, origin)

	// A lambda inside the deferred call runs in the thunk. What it captures comes
	// from the thunk, which captured it from the function around the `defer`.
	_, fns = compileFns(t, `func f(a) {
	defer print((func() { return a })())
}
func main() {}
`)
	f := fnNamed(t, fns, "f")
	thunk = fnOfKind(t, fns, vm.FnKindDeferThunk)
	lambda := fnWhere(t, fns, "the lambda", func(info vm.FnDebugInfo) bool {
		return info.Parent == thunk
	})
	require.Equal(t, vm.FnKindClosure, lambda.DebugInfo().Kind)
	require.Equal(t, "a<-capture#0", capturesOf(lambda))
	require.Equal(t, "a<-param#0", capturesOf(thunk))
	owner, origin = followOrigin(lambda, lambda.DebugInfo().Captures[0])
	require.Same(t, f, owner)
	require.Equal(t, vm.VarOrigin{Kind: vm.OriginParam, Index: 0}, origin)
}

func TestFnDebugInfoWrapperProgram(t *testing.T) {
	_, fns := compileFns(t, wrapProg)

	// The scope of `i` ends with the body, after the return the compiler adds.
	main := fnNamed(t, fns, "main")
	require.Equal(t, "gen@0[3,6) outer@1[5,6)", localsOf(main))

	gen := fnNamed(t, fns, "gen")
	require.Equal(t, vm.FnKindClosure, gen.DebugInfo().Kind)
	require.Same(t, main, gen.DebugInfo().Parent)
	require.Equal(t, "a*:0 b*:1 unused:2", paramsOf(gen))
	require.Empty(t, gen.DebugInfo().Locals)

	body := fnOfKind(t, fns, vm.FnKindIterBody)
	require.Same(t, gen, body.DebugInfo().Parent)
	require.Equal(t, "i@0[3,20)", localsOf(body))
	require.Equal(t, 20, len(body.Instrs()))
	require.Equal(t, "a<-param#0 b<-param#1", capturesOf(body))

	outer := fnNamed(t, fns, "outer")
	require.Equal(t, "z*:0", paramsOf(outer))
	require.Equal(t, "inner@0[5,9)", localsOf(outer))
	require.Empty(t, outer.DebugInfo().Captures)

	inner := fnNamed(t, fns, "inner")
	require.Same(t, outer, inner.DebugInfo().Parent)
	require.Equal(t, "w*:0", paramsOf(inner))
	require.Equal(t, "l*@0[9,14)", localsOf(inner))
	require.Equal(t, "z<-param#0", capturesOf(inner))

	lambda := fnWhere(t, fns, "the lambda in inner", func(info vm.FnDebugInfo) bool {
		return info.Kind == vm.FnKindClosure && info.Parent == inner
	})
	require.Equal(t, "l<-local#0 z<-capture#0 w<-param#0", capturesOf(lambda))
}

func TestFnDebugInfoTemporariesHaveNoName(t *testing.T) {
	_, fns := compileFns(t, `func main() {
	var e = 1
	for i in [1] {
		print(e)
	}
	var arr = [1, 2]
	var obj = {k: 1}
}
`)
	main := fnNamed(t, fns, "main")
	info := main.DebugInfo()

	// The compiler's temporaries take slots but are not listed: the builders of the
	// list and map literals (`$arr`, `$obj`), and what the `for` is rewritten to
	// use: `$iter`, `$ok` and the variable of its `catch`, `$e`. The slots, in the
	// order the compiler creates them:
	//
	//	0 e   1 $arr   2 $iter   3 i   4 $ok   5 $e
	//	6 $arr   7 arr   8 $obj   9 obj
	require.Equal(t, 10, info.NumLocals)
	var named []string
	for _, l := range info.Locals {
		named = append(named, fmt.Sprintf("%s@%d", l.Name, l.Slot))
		require.False(t, strings.HasPrefix(l.Name, "$"), l.Name)
	}
	require.Equal(t, []string{"e@0", "i@3", "arr@7", "obj@9"}, named)

	// A variable of the user's called `e` is not mistaken for the one the `for`
	// rewrite uses to catch an error: that is `$e`, which the user cannot name.
	// Only the user's is listed.
	var es int
	for _, l := range info.Locals {
		if l.Name == "e" {
			es++
		}
	}
	require.Equal(t, 1, es)
}

func TestFnDebugInfoMatchTemporariesHaveNoName(t *testing.T) {
	_, fns := compileFns(t, matchProg)
	main := fnNamed(t, fns, "main")
	info := main.DebugInfo()

	// The `match` takes a slot for its subject, and one for each level of its
	// deepest pattern, `[_, [_, {c: _}]]`: the outer list, the inner list, the
	// map and the value of its key. All its clauses share them. The slots, in
	// the order the compiler creates them, those of the `for` around it included:
	//
	//	0 $iter   1 v   2 $ok
	//	3 subject   4 outer list   5 inner list   6 map   7 value of the key
	//	8 a   9 b   10 c   11 sum
	//	12 x   13 y   14 sum
	//	15 other   16 $e
	require.Equal(t, 17, info.NumLocals)
	var named []string
	for _, l := range info.Locals {
		named = append(named, fmt.Sprintf("%s@%d", l.Name, l.Slot))
	}
	require.Equal(t, []string{
		"v@1", "a@8", "b@9", "c@10", "sum@11", "x@12", "y@13", "sum@14", "other@15",
	}, named)

	// The slots of the `match` that are not listed are used by its code.
	for slot := 3; slot <= 7; slot++ {
		require.NotEmpty(t, storeIPs(main, slot), "slot %d", slot)
	}
}

func TestFnDebugInfoMatchClauseScope(t *testing.T) {
	_, fns := compileFns(t, `func f(v) {
	match v {
		[var n] when n > 0 {
			print(n)
		}
		0 {
			print(v)
		}
	}
	print(v)
}
func main() {}
`)
	f := fnNamed(t, fns, "f")
	info := f.DebugInfo()
	instrs := f.Instrs()

	require.Len(t, info.Locals, 1)
	n := info.Locals[0]
	require.Equal(t, "n", n.Name)

	clause := stmtEntriesAt(f, 3, 3)
	block := stmtEntriesAt(f, 4, 4)
	next := stmtEntriesAt(f, 6, 3)
	require.Len(t, clause, 1)
	require.Len(t, block, 1)
	require.Len(t, next, 1)

	// The pattern stores the variable, and the guard is what comes between that
	// store and the block.
	stores := storeIPs(f, n.Slot)
	require.Len(t, stores, 1)
	store := stores[0]
	require.Greater(t, store, clause[0].IP)
	guard := store + 1
	require.Less(t, guard, block[0].IP)
	require.Contains(t, opIPs(f, func(instr vm.Instr) bool {
		return instr.Op() == vm.OpLoadLocal && int(instr.Op1()) == n.Slot
	}), guard, "the guard starts by reading the variable")

	// The block ends with the jump over the clauses that follow.
	jumpToEnd := next[0].IP - 1
	require.Equal(t, vm.OpJump, instrs[jumpToEnd].Op())

	local := vm.VarOrigin{Kind: vm.OriginLocal, Index: n.Slot}
	for ip := guard; ip < jumpToEnd; ip++ {
		got, found := resolveName(info, "n", ip)
		require.True(t, found, "ip %d", ip)
		require.Equal(t, local, got, "ip %d", ip)
	}
	for ip := next[0].IP; ip < len(instrs); ip++ {
		_, found := resolveName(info, "n", ip)
		require.False(t, found, "ip %d", ip)
	}
}

func TestFnDebugInfoSlotsAreNeverReused(t *testing.T) {
	_, fns := compileFns(t, slotsProg)
	f := fnNamed(t, fns, "f")
	info := f.DebugInfo()

	// Sibling blocks, loops, two try/catch that name their variable alike, nested
	// functions and literals: 31 slots, of which these are the user's. The rest are
	// the compiler's temporaries.
	require.Equal(t, 31, info.NumLocals)
	slots := map[int]string{}
	for _, l := range info.Locals {
		require.Less(t, l.Slot, info.NumLocals, l.Name)
		other, used := slots[l.Slot]
		require.False(t, used, "%s and %s have slot %d", other, l.Name, l.Slot)
		slots[l.Slot] = l.Name
	}

	var names []string
	for _, l := range info.Locals {
		names = append(names, l.Name)
	}
	require.Equal(t, []string{
		"a", "b", "arr", "c", "d", "w", "i", "j", "inner", "k", "deep",
		"t1", "err", "c1", "t2", "err", "c2", "nested", "o",
	}, names)

	// The variables of sibling blocks do not share a slot, though their scopes do
	// not overlap and a compiler could have reused it.
	byName := map[string]vm.LocalInfo{}
	for _, l := range info.Locals {
		byName[l.Name] = l
	}
	require.LessOrEqual(t, byName["b"].ScopeEnd, byName["c"].ScopeStart)
	require.NotEqual(t, byName["b"].Slot, byName["c"].Slot)
	require.NotEqual(t, byName["c"].Slot, byName["d"].Slot)

	// Nor does a variable of a loop body, which is made anew on each iteration.
	require.NotEqual(t, byName["w"].Slot, byName["inner"].Slot)

	// Every function of the program keeps to it.
	for _, fn := range fns {
		requireDebugInfoInvariants(t, fn)
	}
}

func TestFnDebugInfoPositions(t *testing.T) {
	_, fns := compileFns(t, `func f() {
	var g = func() {
		return 1
	}
	var h = &x -> x + 1
	var k = [1] | map(.name)
	defer print(1)
	return g
}
func main() {}
`)

	// A function ends at its closing token, the `}`.
	f := fnNamed(t, fns, "f")
	require.Equal(t, srcPos(1, 1), f.DebugInfo().DeclPos)
	require.Equal(t, srcPos(9, 1), f.DebugInfo().EndPos)

	main := fnNamed(t, fns, "main")
	require.Equal(t, srcPos(10, 1), main.DebugInfo().DeclPos)
	require.Equal(t, srcPos(10, 14), main.DebugInfo().EndPos)

	// So does a lambda. A short lambda has no braces: it ends at the last token of
	// its body, `1` of `x + 1`. A `.field` shorthand is a lambda the compiler
	// writes: it is declared at the `.` and has no end.
	lambdas := fnsNamed(fns, "$anon")
	require.Len(t, lambdas, 3)
	require.Equal(t, srcPos(2, 10), lambdas[0].DebugInfo().DeclPos)
	require.Equal(t, srcPos(4, 2), lambdas[0].DebugInfo().EndPos)
	require.Equal(t, srcPos(5, 10), lambdas[1].DebugInfo().DeclPos)
	require.Equal(t, srcPos(5, 20), lambdas[1].DebugInfo().EndPos)
	require.Equal(t, srcPos(6, 20), lambdas[2].DebugInfo().DeclPos)
	require.Equal(t, vm.SourcePos{}, lambdas[2].DebugInfo().EndPos)

	// The thunk of a `defer` is declared at the `defer`, and has no end.
	thunk := fnOfKind(t, fns, vm.FnKindDeferThunk)
	require.Equal(t, srcPos(7, 2), thunk.DebugInfo().DeclPos)
	require.Equal(t, vm.SourcePos{}, thunk.DebugInfo().EndPos)

	// The package's functions are not in the source.
	for _, name := range []string{"$init", "$main"} {
		info := fnNamed(t, fns, name).DebugInfo()
		require.Equal(t, vm.SourcePos{}, info.DeclPos, name)
		require.Equal(t, vm.SourcePos{}, info.EndPos, name)
	}
}

func TestFnDebugInfoParamPositions(t *testing.T) {
	_, fns := compileFns(t, `func main() {
	var r = [1] | map(.name)
}
`)
	// The parameter of a `.field` shorthand is `$`. It is the compiler's, so it
	// has no position, but it is a parameter like any other: it has an index.
	lambda := fnWhere(t, fns, "the lambda", func(info vm.FnDebugInfo) bool {
		return info.Kind == vm.FnKindClosure
	})
	require.Equal(t, []vm.ParamInfo{{Name: "$", Index: 0}}, lambda.DebugInfo().Params)
}

func TestFnDebugInfoSimpleScriptMain(t *testing.T) {
	_, fns := compileFns(t, `var x = 1
func f() {
	return x
}
`)
	// The statements of a script without a main function are wrapped in one. It
	// is declared at the first statement and has no end. The variables of the
	// script are its locals, and its functions are closures of it.
	main := fnNamed(t, fns, "main")
	info := main.DebugInfo()
	require.Equal(t, srcPos(1, 1), info.DeclPos)
	require.Equal(t, vm.SourcePos{}, info.EndPos)
	require.Equal(t, "x*@0[4,8) f@1[7,8)", localsOf(main))
	require.Equal(t, "x<-local#0", capturesOf(fnNamed(t, fns, "f")))

	// The code of `main`: the frame, the box of `x` and its initial value (the
	// scope of `x` starts after the store), the closure of `f`, which captures
	// `x`'s box, and its store (the scope of `f` starts after it), and the return.
	var ops []vm.OpCode
	for _, instr := range main.Instrs() {
		ops = append(ops, instr.Op())
	}
	require.Equal(t, []vm.OpCode{
		vm.OpInitCallFrame,
		vm.OpInitLiftedLocal, vm.OpNewInt, vm.OpStoreLocalDeref,
		vm.OpLoadLocal, vm.OpNewClosure, vm.OpStoreLocal,
		vm.OpRet,
	}, ops)
}

func TestFnDebugInfoKinds(t *testing.T) {
	tests := []struct {
		name string
		prog string
		want string
	}{
		{
			// A function, a generator, and the body of the generator, which the
			// compiler writes.
			name: "package_level",
			prog: `func plain() {}
func gen() {
	yield 1
}
func main() {}
`,
			want: `
plain func -
gen func -
$anon iterBody gen
main func -
$init pkgMain -
$main pkgMain -`,
		},
		{
			name: "inside_a_function",
			prog: `func main() {
	var lambda = func() {}
	var short = &x -> x
	var field = [1] | map(.name)
	func nested() {}
	defer print(1)
}
`,
			want: `
main func -
$anon closure main
$anon closure main
$anon closure main
nested closure main
$defer deferThunk main
$init pkgMain -
$main pkgMain -`,
		},
		{
			// The generator inside a closure: a lambda that yields is a lambda that
			// returns an iterator, and the body is the iterator.
			name: "generators_inside_a_function",
			prog: `func main() {
	func gen() {
		yield 1
	}
	var it = func() {
		yield 2
	}
}
`,
			want: `
main func -
gen closure main
$anon iterBody gen
$anon closure main
$anon iterBody $anon
$init pkgMain -
$main pkgMain -`,
		},
		{
			// A script without a main function: the statements are in a function
			// of the compiler's, which is the parent of the functions of the script.
			name: "simple_script",
			prog: `var x = 1
func f() {
	return x
}
func gen() {
	yield x
}
print(f())
`,
			want: `
main func -
f closure main
gen closure main
$anon iterBody gen
$init pkgMain -
$main pkgMain -`,
		},
		{
			// A lambda in the initializer of a global is in the function that
			// initializes the globals.
			name: "lambda_in_a_global",
			prog: `var g = func(q) { return q }
func main() {}
`,
			want: `
main func -
$init pkgMain -
$anon closure $init
$main pkgMain -`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, fns := compileFns(t, tt.prog)
			var lines []string
			for _, fn := range fns {
				info := fn.DebugInfo()
				parent := "-"
				if info.Parent != nil {
					parent = info.Parent.NameForTest()
				}
				lines = append(lines, fmt.Sprintf("%s %s %s", info.Name, info.Kind, parent))
				requireDebugInfoInvariants(t, fn)
			}
			require.Equal(t, strings.TrimSpace(tt.want), strings.Join(lines, "\n"))
		})
	}
}

func TestFuncKindFallback(t *testing.T) {
	// The node that creates a function says what kind it is. For one that does
	// not, the compiler goes by whether the function is declared inside another:
	// a closure is, and a function is not.
	require.Equal(t, vm.FnKindFunc, (&ast.Func{}).FnKindForTest())
	require.Equal(t, vm.FnKindClosure, (&ast.Func{IsClosure: true}).FnKindForTest())

	// What the creator says wins.
	require.Equal(t, vm.FnKindPkgMain, (&ast.Func{Kind: vm.FnKindPkgMain}).FnKindForTest())
	require.Equal(t, vm.FnKindIterBody,
		(&ast.Func{Kind: vm.FnKindIterBody, IsClosure: true}).FnKindForTest())
	require.Equal(t, vm.FnKindDeferThunk,
		(&ast.Func{Kind: vm.FnKindDeferThunk, IsClosure: true}).FnKindForTest())
}

func TestFnKindString(t *testing.T) {
	require.Equal(t, "func", vm.FnKindFunc.String())
	require.Equal(t, "closure", vm.FnKindClosure.String())
	require.Equal(t, "iterBody", vm.FnKindIterBody.String())
	require.Equal(t, "deferThunk", vm.FnKindDeferThunk.String())
	require.Equal(t, "pkgMain", vm.FnKindPkgMain.String())
	require.Equal(t, "unknown", vm.FnKindUnknown.String())
	require.Equal(t, "FnKind(99)", vm.FnKind(99).String())
}

func TestFnDebugInfoReturnsCopy(t *testing.T) {
	_, fns := compileFns(t, scopesProg)
	main := fnNamed(t, fns, "main")

	info := main.DebugInfo()
	require.NotEmpty(t, info.Locals)
	original := fmt.Sprintf("%+v", main.DebugInfo())

	for i := range info.Locals {
		info.Locals[i] = vm.LocalInfo{Name: "changed", ScopeStart: -1}
	}
	info.Params = append(info.Params, vm.ParamInfo{Name: "changed"})
	info.Captures = append(info.Captures, vm.CaptureInfo{Name: "changed"})
	info.Kind = vm.FnKindPkgMain

	require.Equal(t, original, fmt.Sprintf("%+v", main.DebugInfo()))

	// The same goes for a function that has captures and parameters.
	_, fns = compileFns(t, wrapProg)
	inner := fnNamed(t, fns, "inner")
	original = fmt.Sprintf("%+v", inner.DebugInfo())
	changed := inner.DebugInfo()
	changed.Params[0].Name = "changed"
	changed.Captures[0].Name = "changed"
	require.Equal(t, original, fmt.Sprintf("%+v", inner.DebugInfo()))
}

func TestFnDebugInfoPkg(t *testing.T) {
	compiled, err := compile(`func main() {
	var f = func() {}
}
`)
	require.NoError(t, err)

	n := 0
	for _, lit := range compiled.MainPackage().Literals {
		fn, ok := lit.(*vm.Fn)
		if !ok {
			continue
		}
		n++
		require.Same(t, compiled.MainPackage(), fn.Pkg(), fn.NameForTest())
	}
	require.Equal(t, 4, n) // main, the lambda, $init and $main
}

func TestFnDebugInfoToleratesFunctionsWithoutOne(t *testing.T) {
	// A function that was never emitted has no table.
	info := new(vm.Fn).DebugInfo()
	require.Equal(t, vm.FnDebugInfo{}, info)
	require.Equal(t, vm.FnKindUnknown, info.Kind)

	// The compiler used to create a function and never emit it. A compound
	// assignment shared the nodes of its target between its two halves, and with
	// them the function literal in the index: the literal was checked twice and a
	// function was created for each, but only the second was emitted, and its body
	// was emitted twice into it. The literal is one function now, so every function
	// the compiler creates is emitted and has a table.
	_, fns := compileFns(t, `func main() {
	var m = {}
	m[(func(a) { var z = a; return z })("k")] += 1
}
`)
	for _, fn := range fns {
		require.NotPanics(t, func() { fn.Locations() })
		require.NotEmpty(t, fn.Instrs(), "%s was created and never emitted", fn.NameForTest())
		require.NotEqual(t, vm.FnKindUnknown, fn.DebugInfo().Kind, fn.NameForTest())
	}
	require.Len(t, fns, 4) // main, the lambda, $init and $main

	// The function that was emitted has a table.
	lambda := fnWhere(t, fns, "the lambda", func(info vm.FnDebugInfo) bool {
		return info.Kind == vm.FnKindClosure
	})
	require.Same(t, fnNamed(t, fns, "main"), lambda.DebugInfo().Parent)
	require.NotEmpty(t, lambda.DebugInfo().Params)
	require.NotEmpty(t, lambda.DebugInfo().Locals)
}
