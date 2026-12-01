package tests

import (
	"fmt"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// This file tests the inspection API of internal/vm (inspect.go): the coroutines,
// frames, slots, variables, captures, globals and generators of a program that is
// stopped. The programs are stopped from the hooks of the fake Debugger of
// debugger_hooks_test.go, at a site chosen by the test, and inspected there. The
// tests that need a clock are in debugger_inspect_synctest_test.go.
//
// A hook runs on a fiber, where a failed require would not stop the test, so what
// the tests call from a hook is assert, and anything that panics is reported by
// runInspection. What a test looks up in the debug table, it looks up by name:
// "local u of frame 2" is the slot that DebugInfo gives u, not a number in the test.

// show renders a value for a comparison. ToString gives "<func>" for every
// function, so functions are rendered by name, boxes by what is in them, and nil as
// "nil".
func show(v vm.Value) string {
	switch v := v.(type) {
	case nil:
		return "nil"
	case *vm.Fn:
		return "fn " + v.NameForTest()
	case *vm.Closure:
		return "closure"
	case *vm.ILIterator:
		return "generator"
	case vm.ValueRef:
		inner, err := v.DebugGet()
		if err != nil {
			return "box(" + err.Error() + ")"
		}
		return "box(" + show(inner) + ")"
	default:
		return vm.ToString(v)
	}
}

func showAll(vs ...vm.Value) []string {
	shown := make([]string, len(vs))
	for i, v := range vs {
		shown[i] = show(v)
	}
	return shown
}

// runInspection calls inspect, and turns a panic in it into a failure of the test:
// it runs in a hook, on a fiber, where a panic would take the test binary down.
func runInspection(t *testing.T, m *vm.VM, inspect func(m *vm.VM)) {
	t.Helper()
	defer func() {
		r := recover()
		if r != nil {
			t.Errorf("the inspection panicked: %v\n%s", r, debug.Stack())
		}
	}()
	inspect(m)
}

// inspectAt runs prog, and calls inspect from the OnBreak hook, with the world
// stopped, the nth time that the program is about to execute instruction ip of fn.
// It returns what the program did, and leaves the program as it found it. A site
// that is not reached is a failure.
func inspectAt(t *testing.T, prog *vm.Program, fn *vm.Fn, ip, nth int, inspect func(m *vm.VM)) execResult {
	t.Helper()

	var hits int
	stopped := false
	d := &recordingDebugger{}
	d.onBreak = func(m *vm.VM, at *vm.Fn, atIP int) {
		hits++
		if hits != nth {
			return
		}
		stopped = true
		runInspection(t, m, inspect)
	}
	d.patch(fn, ip)
	// The program is the test's, and another run of it may not want the patch.
	defer d.unpatch(fn, ip)

	res := execute(prog, d, false)
	require.True(t, stopped, "the program was not at %s for the %dth time (it was %d times)",
		siteName(fn, ip), nth, hits)
	require.Empty(t, d.problemList())
	return res
}

// mustInfo returns the info of the frame, or panics: in a hook.
func mustInfo(fr vm.DebugFrame) vm.DebugFrameInfo {
	info, err := fr.Info()
	if err != nil {
		panic(err)
	}
	return info
}

// mustSlot returns the raw content of a slot of the frame, or panics.
func mustSlot(fr vm.DebugFrame, kind vm.SlotKind, n int) vm.Value {
	v, err := fr.Slot(kind, n)
	if err != nil {
		panic(err)
	}
	return v
}

// mustSlots returns the slots of the frame, or panics.
func mustSlots(fr vm.DebugFrame) []vm.DebugSlot {
	slots, err := fr.Slots()
	if err != nil {
		panic(err)
	}
	return slots
}

// mustVar returns the value of a variable of the frame, or panics.
func mustVar(fr vm.DebugFrame, kind vm.VarOriginKind, n int) vm.Value {
	v, err := fr.Var(vm.VarOrigin{Kind: kind, Index: n})
	if err != nil {
		panic(err)
	}
	return v
}

// mustSetSlot sets a raw slot of the frame, or panics.
func mustSetSlot(fr vm.DebugFrame, kind vm.SlotKind, n int, value vm.Value) {
	err := fr.SetSlot(kind, n, value)
	if err != nil {
		panic(err)
	}
}

// mustSetCapture sets a capture of the frame, or panics.
func mustSetCapture(fr vm.DebugFrame, n int, value vm.Value) {
	err := fr.SetCapture(n, value)
	if err != nil {
		panic(err)
	}
}

// mustSetVar sets a variable of the frame, or panics.
func mustSetVar(fr vm.DebugFrame, kind vm.VarOriginKind, n int, value vm.Value) {
	err := fr.SetVar(vm.VarOrigin{Kind: kind, Index: n}, value)
	if err != nil {
		panic(err)
	}
}

// paramNamed returns the declared parameter of fn called name. It panics if there
// is none, so that a hook can use it: the test is wrong.
func paramNamed(fn *vm.Fn, name string) vm.ParamInfo {
	for _, p := range fn.DebugInfo().Params {
		if p.Name == name {
			return p
		}
	}
	panic(fmt.Sprintf("%s has no parameter %q", fn.NameForTest(), name))
}

// localNamed returns the local of fn called name, or panics.
func localNamed(fn *vm.Fn, name string) vm.LocalInfo {
	for _, l := range fn.DebugInfo().Locals {
		if l.Name == name {
			return l
		}
	}
	panic(fmt.Sprintf("%s has no local %q", fn.NameForTest(), name))
}

// captureNamed returns the capture of fn called name, or panics.
func captureNamed(fn *vm.Fn, name string) vm.CaptureInfo {
	for _, c := range fn.DebugInfo().Captures {
		if c.Name == name {
			return c
		}
	}
	panic(fmt.Sprintf("%s has no capture %q", fn.NameForTest(), name))
}

// opIPsOf returns the ips of the instructions of fn that have the opcode op.
func opIPsOf(fn *vm.Fn, op vm.OpCode) []int {
	return opIPs(fn, func(in vm.Instr) bool { return in.Op() == op })
}

// bodyOf returns the body of the generator that the user function called name
// compiled to.
func bodyOf(t *testing.T, prog *vm.Program, name string) *vm.Fn {
	t.Helper()
	return fnWhere(t, mainFns(prog), "the body of "+name, func(info vm.FnDebugInfo) bool {
		return info.Kind == vm.FnKindIterBody && info.Parent != nil && info.Parent.NameForTest() == name
	})
}

// The program of the tests of a stack of three calls: main calls a, which calls b,
// which calls c. Each function has a parameter, a local that is not lifted, and
// the call it makes leaves the callee on the operand stack (the function is loaded
// from the literals) with the argument above it.
const threeDeepProgram = `
	func c(z) {
		var w = z * 2
		return w + 1
	}
	func b(y) {
		var v = y + 10
		return c(v)
	}
	func a(x) {
		var u = x + 100
		return b(u)
	}
	func main() {
		print(a(1))
	}
`

// The arguments, locals and temporaries of each of the three frames, from the
// innermost stop, with the names of the variables taken from the debug table, and
// the registers of the frames up to the bottom of the stack, which follow from the
// calling convention.
func TestInspectThreeDeepCallStack(t *testing.T) {
	prog := compileOrFail(t, threeDeepProgram)
	c := namedFn(t, prog, "c")

	type want struct {
		fn    string
		param string
		pval  string
		local string
		lval  string

		// temps are the temporaries of the frame, those below the callee's arguments.
		temps []string
	}
	// Innermost first. At the stop, which is before c returns, c has computed w+1 and
	// holds it as the value to return. b and a are in the middle of a call: the
	// operand stack of each holds the function it called, and the argument is above
	// that, in the callee's frame.
	wants := []want{
		{"c", "z", "111", "w", "222", []string{"223"}},
		{"b", "y", "101", "v", "111", []string{"fn c"}},
		{"a", "x", "1", "u", "101", []string{"fn b"}},
	}

	res := inspectAt(t, prog, c, opIP(t, c, vm.OpRet), 1, func(m *vm.VM) {
		co := hookCoroutine(m)
		// c, b, a, main and the package's $main.
		assert.Equal(t, 5, co.NumFrames())

		for i, w := range wants {
			fr := hookFrame(m, i)
			info := mustInfo(fr)
			fn := info.Fn
			if !assert.Equal(t, w.fn, fn.NameForTest(), "function of frame %d", i) {
				continue
			}
			assert.Nil(t, info.Native)
			assert.Nil(t, info.Iter)
			assert.Equal(t, i, info.Index)

			// The parameter, by name, as the argument and as the variable.
			p := paramNamed(fn, w.param)
			assert.Equal(t, w.pval, show(mustSlot(fr, vm.SlotArg, p.Index)), "argument %s of frame %d", w.param, i)
			assert.Equal(t, w.pval, show(mustVar(fr, vm.OriginParam, p.Index)), "parameter %s of frame %d", w.param, i)

			// The local.
			l := localNamed(fn, w.local)
			assert.Equal(t, w.lval, show(mustSlot(fr, vm.SlotLocal, l.Slot)), "local %s of frame %d", w.local, i)
			assert.Equal(t, w.lval, show(mustVar(fr, vm.OriginLocal, l.Slot)), "variable %s of frame %d", w.local, i)

			// The temporaries, from the one the frame pushed first, and none after.
			var temps []vm.Value
			for n := 0; n < info.SP-(info.BP+info.NLocals); n++ {
				temps = append(temps, mustSlot(fr, vm.SlotTemp, n))
			}
			assert.Equal(t, w.temps, showAll(temps...), "temporaries of frame %d", i)
			_, err := fr.Slot(vm.SlotTemp, len(w.temps))
			assert.ErrorIs(t, err, vm.ErrNoSuchSlot, "one more temporary than frame %d has", i)
		}

		// The IL view of the innermost frame: every slot from the first argument to
		// sp, with its kind, and the raw content.
		slots := mustSlots(hookFrame(m, 0))
		var got []string
		for _, s := range slots {
			got = append(got, fmt.Sprintf("%s %d=%s", s.Kind, s.Index, show(s.Value)))
		}
		assert.Equal(t, []string{"arg 0=111", "local 0=222", "tmp 0=223"}, got)
	})
	require.NoError(t, res.err)
	require.Equal(t, "223", res.out, "looking does not change the program")
}

// The registers of every frame of that program at that stop, against what the
// calling convention and the shape of the program say, with no help from the API:
// the frames are laid out one after the other on the operand stack, each starting
// with the arguments the caller pushed, then its locals (the function's
// NumLocals), then its temporaries.
func TestInspectRegisters(t *testing.T) {
	prog := compileOrFail(t, threeDeepProgram)
	c := namedFn(t, prog, "c")

	// What each frame is, outermost first, with the number of temporaries it holds
	// below the arguments of the call it is making, which is what the bytecode has
	// pushed by then: $main has pushed `main`; main has pushed print and a; a has
	// pushed b; b has pushed c. c, the innermost, is about to return its result.
	type frameShape struct {
		fn    string
		nArg  int
		temps int

		// call is which of the function's call instructions is in progress, from 0.
		// The frame of c is not in a call: it is at its return, which is -1.
		call int
	}
	shapes := []frameShape{
		{"$main", 0, 1, 1}, // $init was the first call.
		{"main", 0, 2, 0},  // The call of a is made before the call of print.
		{"a", 1, 1, 0},
		{"b", 1, 1, 0},
		{"c", 1, 1, -1},
	}

	// The ip each frame is at, read off the bytecode before it is patched: Instrs
	// shows the OpBreak that stops the program in c.
	wantIP := map[string]int{}
	for _, s := range shapes {
		fn := namedFn(t, prog, s.fn)
		if s.call < 0 {
			wantIP[s.fn] = opIP(t, fn, vm.OpRet)
		} else {
			wantIP[s.fn] = opIPsOf(fn, vm.OpCall)[s.call]
		}
	}

	inspectAt(t, prog, c, opIP(t, c, vm.OpRet), 1, func(m *vm.VM) {
		co := hookCoroutine(m)
		if !assert.Equal(t, len(shapes), co.NumFrames()) {
			return
		}

		// Walk from the outermost frame, the way the stack is built: the arguments
		// of a frame are where the caller's temporaries end.
		argBase := 0
		for k, s := range shapes {
			i := len(shapes) - 1 - k
			info := mustInfo(hookFrame(m, i))
			fn := info.Fn
			if !assert.Equal(t, s.fn, fn.NameForTest(), "frame %d", i) {
				return
			}

			nLocals := fn.DebugInfo().NumLocals
			bp := argBase + s.nArg
			assert.Equal(t, s.nArg, info.NArg, "nArg of %s", s.fn)
			assert.Equal(t, s.nArg, info.ArgSlots, "argSlots of %s", s.fn)
			assert.Equal(t, nLocals, info.NLocals, "nLocals of %s", s.fn)
			assert.Equal(t, bp, info.BP, "bp of %s", s.fn)
			assert.Equal(t, wantIP[s.fn], info.IP, "ip of %s", s.fn)
			assert.Equal(t, 0, info.TryDepth, "try depth of %s", s.fn)
			assert.Equal(t, 0, info.PendingDefers, "pending defers of %s", s.fn)
			assert.Equal(t, i, info.Index)

			// The region ends after the locals and the temporaries. The arguments of
			// the callee that is next are above it.
			sp := bp + nLocals + s.temps
			assert.Equal(t, sp, info.SP, "sp of %s", s.fn)
			argBase = sp
		}

		// Everything but c returns one value to its caller, except main and $main,
		// which were called to return nothing.
		wantRet := map[string]int{"c": 1, "b": 1, "a": 1, "main": 0, "$main": 0}
		for i := range shapes {
			info := mustInfo(hookFrame(m, i))
			assert.Equal(t, wantRet[info.Fn.NameForTest()], info.NRet, "nRet of %s", info.Fn.NameForTest())
		}
	})
}

// Arguments that the caller passes beyond the declared parameters are slots of the
// frame, and so are the parameters that it omits, which are nil. NArg is what the
// caller passed, and ArgSlots what the frame has.
func TestInspectExtraAndMissingArguments(t *testing.T) {
	prog := compileOrFail(t, `
		func f(a) {
			var local = a
			return local
		}
		func g(a, b, c) {
			return c
		}
		func main() {
			f(1, 2, 3)
			g(7)
		}
	`)
	f := namedFn(t, prog, "f")
	g := namedFn(t, prog, "g")

	t.Run("extra", func(t *testing.T) {
		inspectAt(t, prog, f, opIP(t, f, vm.OpRet), 1, func(m *vm.VM) {
			fr := hookFrame(m, 0)
			info := mustInfo(fr)
			assert.Equal(t, 3, info.NArg)
			assert.Equal(t, 3, info.ArgSlots)
			assert.Len(t, f.DebugInfo().Params, 1, "one declared parameter")

			var args []vm.Value
			for n := 0; n < info.ArgSlots; n++ {
				args = append(args, mustSlot(fr, vm.SlotArg, n))
			}
			assert.Equal(t, []string{"1", "2", "3"}, showAll(args...))

			// The declared one is a variable; the extra ones are slots only.
			assert.Equal(t, "1", show(mustVar(fr, vm.OriginParam, paramNamed(f, "a").Index)))
			_, err := fr.Var(vm.VarOrigin{Kind: vm.OriginParam, Index: 1})
			assert.ErrorIs(t, err, vm.ErrNoSuchVariable, "an extra argument is not a parameter")
			_, err = fr.Slot(vm.SlotArg, 3)
			assert.ErrorIs(t, err, vm.ErrNoSuchSlot)

			// The local is where it is whatever the number of arguments.
			assert.Equal(t, "1", show(mustSlot(fr, vm.SlotLocal, localNamed(f, "local").Slot)))

			// The frame below ends where the arguments begin, extra ones included.
			caller := mustInfo(hookFrame(m, 1))
			assert.Equal(t, "main", caller.Fn.NameForTest())
			assert.Equal(t, info.BP-3, caller.SP)
			assert.Equal(t, []string{"fn f"}, showAll(mustSlot(hookFrame(m, 1), vm.SlotTemp, 0)))
		})
	})

	t.Run("missing", func(t *testing.T) {
		inspectAt(t, prog, g, opIP(t, g, vm.OpRet), 1, func(m *vm.VM) {
			fr := hookFrame(m, 0)
			info := mustInfo(fr)
			assert.Equal(t, 1, info.NArg, "the caller passed one argument")
			assert.Equal(t, 3, info.ArgSlots, "and the frame has a slot for each parameter")

			var args []vm.Value
			for n := 0; n < info.ArgSlots; n++ {
				args = append(args, mustSlot(fr, vm.SlotArg, n))
			}
			assert.Equal(t, []string{"7", "nil", "nil"}, showAll(args...))
			assert.Equal(t, "nil", show(mustVar(fr, vm.OriginParam, paramNamed(g, "c").Index)))

			// The padding is part of the frame, so the one below ends under it.
			caller := mustInfo(hookFrame(m, 1))
			assert.Equal(t, info.BP-3, caller.SP)
		})
	})
}

// scopeStart returns the ip where the local called name comes into scope in fn:
// the instruction after its declaration, so a stop there is a stop after the
// local was initialized. Programs use a local that nothing reads as a marker
// for where to stop.
func scopeStart(t *testing.T, fn *vm.Fn, name string) int {
	t.Helper()
	return localNamed(fn, name).ScopeStart
}

// localValue returns the value of the local called name of the frame, reading the
// slot or the variable as the debug table says: it panics if the name is not a
// local of the frame's function.
func localValue(fr vm.DebugFrame, name string) vm.Value {
	info := mustInfo(fr)
	return mustVar(fr, vm.OriginLocal, localNamed(info.Fn, name).Slot)
}

// paramValue returns the value of the parameter called name of the frame.
func paramValue(fr vm.DebugFrame, name string) vm.Value {
	info := mustInfo(fr)
	return mustVar(fr, vm.OriginParam, paramNamed(info.Fn, name).Index)
}

// nativeName is the name of the native function a native frame runs.
func nativeName(info vm.DebugFrameInfo) string {
	fn, ok := info.Native.(*vm.NativeFn)
	if !ok {
		return fmt.Sprintf("%T", info.Native)
	}
	return fn.Name()
}

// frameName names a frame for a comparison: the function, or the native function
// in brackets.
func frameName(info vm.DebugFrameInfo) string {
	if info.Fn != nil {
		return info.Fn.NameForTest()
	}
	return "[" + nativeName(info) + "]"
}

// frameNames returns the names of the frames of the coroutine, innermost first.
func frameNames(co vm.DebugCoroutine) []string {
	var names []string
	for _, fr := range co.Frames() {
		names = append(names, frameName(mustInfo(fr)))
	}
	return names
}

// iteratorLocalOf returns the one local of the frame, among the compiler's
// temporaries and the user's variables, that holds a generator, or panics. The
// loop of a `for` keeps its iterator in a temporary that has no name.
func iteratorLocalOf(fr vm.DebugFrame) *vm.ILIterator {
	var found *vm.ILIterator
	for _, s := range mustSlots(fr) {
		it, ok := s.Value.(*vm.ILIterator)
		if ok && s.Kind == vm.SlotLocal {
			if found != nil {
				panic("more than one generator in the locals")
			}
			found = it
		}
	}
	if found == nil {
		panic("no generator in the locals")
	}
	return found
}

// The frames below the body of a running generator live on the operand stack of
// whoever resumed it, and not on the stack the coroutine is running on, which is
// the generator's. The values of consume's variables are chosen so that reading
// them from the wrong stack gives something else (the generator's stack has two
// locals' worth of slots, and consume's variables are at higher indices).
func TestInspectFramesBelowAGeneratorBody(t *testing.T) {
	prog := compileOrFail(t, `
		func gen(n) {
			var i = 0
			while i < n {
				yield i
				i = i + 1
			}
		}
		func consume(tag) {
			var first = 100
			var second = 200
			var total = 1000
			for v in gen(3) {
				total = total + v
			}
			return total
		}
		func main() {
			print(consume("t"))
		}
	`)
	body := bodyOf(t, prog, "gen")
	consume := namedFn(t, prog, "consume")
	yield := opIP(t, body, vm.OpIterYield)

	// The third yield, with i = 2: consume has added 0 and 1 to total.
	res := inspectAt(t, prog, body, yield, 3, func(m *vm.VM) {
		co := hookCoroutine(m)
		assert.Equal(t, []string{"$anon", "[global._next]", "consume", "main", "$main"}, frameNames(co))

		// The body of the generator: a frame of its own, on the generator's stack.
		top := hookFrame(m, 0)
		topInfo := mustInfo(top)
		it := topInfo.Iter
		if !assert.NotNil(t, it) {
			return
		}
		assert.Equal(t, vm.FnKindIterBody, topInfo.Fn.DebugInfo().Kind)
		assert.Equal(t, 0, topInfo.NArg)
		assert.Equal(t, 0, topInfo.ArgSlots)
		assert.Equal(t, 0, topInfo.BP)
		assert.Equal(t, "2", show(localValue(top, "i")))
		assert.Equal(t, "3", show(mustVar(top, vm.OriginCapture, captureNamed(topInfo.Fn, "n").Index)))
		assert.Equal(t, "2", show(mustSlot(top, vm.SlotTemp, 0)), "the value being yielded")
		assert.Equal(t, vm.ILIteratorRunning, it.DebugInfo().State)
		_, err := it.DebugFrame()
		assert.ErrorIs(t, err, vm.ErrNotSuspended, "a running generator's frame is on the call stack")

		// The native function that resumed it is below, with the generator as its
		// argument, which lives on the host stack. Its region ends where the host
		// was when it resumed the generator.
		next := hookFrame(m, 1)
		nextInfo := mustInfo(next)
		assert.Equal(t, -1, nextInfo.IP)
		assert.Equal(t, 1, nextInfo.NArg)
		assert.Same(t, it, mustSlot(next, vm.SlotArg, 0))
		assert.Equal(t, nextInfo.BP, nextInfo.SP, "a native frame has no temporaries")

		// consume reads its own variables, from the host stack.
		cons := hookFrame(m, 2)
		consInfo := mustInfo(cons)
		assert.Same(t, consume, consInfo.Fn)
		assert.Equal(t, "t", show(paramValue(cons, "tag")))
		assert.Equal(t, "100", show(localValue(cons, "first")))
		assert.Equal(t, "200", show(localValue(cons, "second")))
		assert.Equal(t, "1001", show(localValue(cons, "total")))
		assert.Equal(t, "1", show(localValue(cons, "v")), "the last value of the loop")
		assert.Same(t, it, iteratorLocalOf(cons), "the loop's iterator, which is the one that is running")

		// Its region ends under the native function's arguments, and holds the
		// native function it called, a temporary. The instruction it is at is the call.
		assert.Equal(t, nextInfo.BP-nextInfo.ArgSlots, consInfo.SP)
		assert.Equal(t, 1, consInfo.SP-(consInfo.BP+consInfo.NLocals))
		assert.IsType(t, &vm.NativeFn{}, mustSlot(cons, vm.SlotTemp, 0))
		assert.Equal(t, vm.OpCall, consume.Instrs()[consInfo.IP].Op())

		// And the frames below that are as they are.
		assert.Equal(t, "fn consume", show(mustSlot(hookFrame(m, 3), vm.SlotTemp, 1)), "the function main called")
	})
	require.NoError(t, res.err)
	require.Equal(t, "1003", res.out)
}

// A generator that is called directly (`it()`) has no native function between its
// body and the caller. The call leaves the callee, the generator, on the caller's
// operand stack, and that is the end of the caller's region.
func TestInspectFramesBelowAGeneratorCalledDirectly(t *testing.T) {
	prog := compileOrFail(t, `
		func gen(n) {
			var i = 0
			while i < n {
				yield i
				i = i + 1
			}
		}
		func consume() {
			var first = 100
			var it = gen(3)
			var a = it()
			var b = it()
			return a + b + first
		}
		func main() {
			print(consume())
		}
	`)
	body := bodyOf(t, prog, "gen")

	res := inspectAt(t, prog, body, opIP(t, body, vm.OpIterYield), 2, func(m *vm.VM) {
		co := hookCoroutine(m)
		assert.Equal(t, []string{"$anon", "consume", "main", "$main"}, frameNames(co))

		top := hookFrame(m, 0)
		it := mustInfo(top).Iter
		if !assert.NotNil(t, it) {
			return
		}
		assert.Equal(t, "1", show(localValue(top, "i")))

		cons := hookFrame(m, 1)
		consInfo := mustInfo(cons)
		assert.Equal(t, "100", show(localValue(cons, "first")))
		assert.Equal(t, "0", show(localValue(cons, "a")))
		assert.Same(t, it, mustVar(cons, vm.OriginLocal, localNamed(consInfo.Fn, "it").Slot))

		// The region of consume ends where the host was: after the generator it
		// called, which is its one temporary.
		assert.Equal(t, 1, consInfo.SP-(consInfo.BP+consInfo.NLocals))
		assert.Same(t, it, mustSlot(cons, vm.SlotTemp, 0))
	})
	require.NoError(t, res.err)
	require.Equal(t, "101", res.out)
}

// Two generators, one consuming the other, with a frame of the program under both:
// each frame is resolved against the stack it is on. The inner body's stack, the
// outer body's stack and the coroutine's own are three arrays.
func TestInspectFramesBelowNestedGenerators(t *testing.T) {
	prog := compileOrFail(t, `
		func inner(n) {
			var k = 0
			while k < n {
				yield k
				k = k + 1
			}
		}
		func outer(n) {
			var o = 7
			for v in inner(n) {
				yield v + o
			}
		}
		func consume(tag) {
			var first = 100
			var second = 200
			var total = 1000
			for v in outer(3) {
				total = total + v
			}
			return total
		}
		func main() {
			print(consume("t"))
		}
	`)
	inner := bodyOf(t, prog, "inner")
	outer := bodyOf(t, prog, "outer")

	// The third yield of the inner body (k = 2): outer yields k + 7, and consume has
	// received 7 and 8.
	res := inspectAt(t, prog, inner, opIP(t, inner, vm.OpIterYield), 3, func(m *vm.VM) {
		co := hookCoroutine(m)
		assert.Equal(t, []string{
			"$anon", "[global._next]", "$anon", "[global._next]", "consume", "main", "$main",
		}, frameNames(co))

		in := hookFrame(m, 0)
		assert.Same(t, inner, mustInfo(in).Fn)
		assert.Equal(t, "2", show(localValue(in, "k")))
		itInner := mustInfo(in).Iter

		// The body of the outer generator is below the inner one, on the host stack of
		// the inner one: its own stack.
		out := hookFrame(m, 2)
		outInfo := mustInfo(out)
		assert.Same(t, outer, outInfo.Fn)
		assert.Equal(t, "7", show(localValue(out, "o")))
		assert.Equal(t, "1", show(localValue(out, "v")), "the value it got from the inner one last")
		assert.Same(t, itInner, iteratorLocalOf(out))
		assert.Equal(t, vm.ILIteratorRunning, outInfo.Iter.DebugInfo().State)
		assert.Equal(t, vm.ILIteratorRunning, itInner.DebugInfo().State)

		// The native function the outer body called is on the outer body's stack.
		assert.Same(t, itInner, mustSlot(hookFrame(m, 1), vm.SlotArg, 0))

		// And consume is under both, on the coroutine's stack.
		cons := hookFrame(m, 4)
		assert.Equal(t, "t", show(paramValue(cons, "tag")))
		assert.Equal(t, "100", show(localValue(cons, "first")))
		assert.Equal(t, "200", show(localValue(cons, "second")))
		assert.Equal(t, "1015", show(localValue(cons, "total")))
		assert.Equal(t, "8", show(localValue(cons, "v")))
		assert.Same(t, outInfo.Iter, iteratorLocalOf(cons))
		assert.Same(t, outInfo.Iter, mustSlot(hookFrame(m, 3), vm.SlotArg, 0))

		// Every slot of every frame can be listed: the regions are all inside their
		// stacks.
		for i := range co.NumFrames() {
			_, err := hookFrame(m, i).Slots()
			assert.NoError(t, err, "frame %d", i)
		}
	})
	require.NoError(t, res.err)
	require.Equal(t, "1024", res.out)
}

// A frame below a native function that called back into the program, with the
// function that called it a few frames further down: all on one stack, with the
// native function's frames in between.
func TestInspectFramesBelowANativeCallback(t *testing.T) {
	prog := compileOrFail(t, `
		func consume(xs) {
			var first = 100
			var total = 1000
			for v in map(xs, func(x) { return x * 2 }) {
				total = total + v
			}
			return total
		}
		func main() {
			print(consume([1, 2, 3]))
		}
	`)
	consume := namedFn(t, prog, "consume")
	lambda := fnWhere(t, mainFns(prog), "the lambda", func(info vm.FnDebugInfo) bool {
		return info.Kind == vm.FnKindClosure && info.Parent == consume
	})

	// The second call of the lambda (x = 2), at its return.
	res := inspectAt(t, prog, lambda, opIP(t, lambda, vm.OpRet), 2, func(m *vm.VM) {
		co := hookCoroutine(m)
		names := frameNames(co)
		if !assert.Len(t, names, 6) {
			return
		}
		assert.Equal(t, "$anon", names[0])
		assert.Contains(t, names[1], "mapIter", "the next function of the iterator map returned")
		assert.Equal(t, "[global._next]", names[2])
		assert.Equal(t, []string{"consume", "main", "$main"}, names[3:])

		lam := hookFrame(m, 0)
		assert.Equal(t, "2", show(paramValue(lam, "x")))
		assert.Equal(t, "4", show(mustSlot(lam, vm.SlotTemp, 0)), "the result, about to be returned")

		// A native iterator's next function takes no arguments, and keeps nothing.
		iterNext := mustInfo(hookFrame(m, 1))
		assert.Equal(t, 0, iterNext.NArg)
		assert.Equal(t, 0, iterNext.ArgSlots)
		assert.Equal(t, -1, iterNext.IP)
		assert.Equal(t, 0, iterNext.NLocals)

		cons := hookFrame(m, 3)
		assert.Equal(t, "100", show(localValue(cons, "first")))
		assert.Equal(t, "1002", show(localValue(cons, "total")), "consume has added the first value, 2")
		assert.Equal(t, "2", show(localValue(cons, "v")))
	})
	require.NoError(t, res.err)
	require.Equal(t, "1012", res.out)
}

// A generator that a native function resumes: map calls the body of the
// generator it maps from inside its own next function. The native frames are
// between the body and the program, and are all on the host stack.
func TestInspectGeneratorResumedFromANativeCallback(t *testing.T) {
	prog := compileOrFail(t, `
		func gen(n) {
			var i = 0
			while i < n {
				yield i
				i = i + 1
			}
		}
		func consume() {
			var first = 100
			var total = 1000
			for v in map(gen(3), func(x) { return x + 10 }) {
				total = total + v
			}
			return total
		}
		func main() {
			print(consume())
		}
	`)
	body := bodyOf(t, prog, "gen")

	// The third yield: the program has received 10 and 11.
	res := inspectAt(t, prog, body, opIP(t, body, vm.OpIterYield), 3, func(m *vm.VM) {
		co := hookCoroutine(m)
		names := frameNames(co)
		if !assert.Len(t, names, 6) {
			return
		}
		assert.Equal(t, "$anon", names[0])
		assert.Contains(t, names[1], "mapIter", "map's next function resumed the generator")
		assert.Equal(t, []string{"[global._next]", "consume", "main", "$main"}, names[2:])

		top := hookFrame(m, 0)
		assert.Equal(t, "2", show(localValue(top, "i")))

		cons := hookFrame(m, 3)
		assert.Equal(t, "consume", frameName(mustInfo(cons)))
		assert.Equal(t, "100", show(localValue(cons, "first")))
		assert.Equal(t, "1021", show(localValue(cons, "total")))
		for i := range co.NumFrames() {
			_, err := hookFrame(m, i).Slots()
			assert.NoError(t, err, "frame %d", i)
		}
	})
	require.NoError(t, res.err)
	require.Equal(t, "1033", res.out)
}

// A function that the body of a generator calls runs on the generator's stack, like
// the body, and what is below the body is on the host's.
func TestInspectFunctionCalledByAGeneratorBody(t *testing.T) {
	prog := compileOrFail(t, `
		func helper(h) {
			var hv = h * 3
			return hv
		}
		func gen() {
			var gl = 5
			yield helper(gl)
		}
		func consume() {
			var first = 100
			for v in gen() {
				first = first + v
			}
			return first
		}
		func main() {
			print(consume())
		}
	`)
	helper := namedFn(t, prog, "helper")

	res := inspectAt(t, prog, helper, opIP(t, helper, vm.OpRet), 1, func(m *vm.VM) {
		co := hookCoroutine(m)
		assert.Equal(t, []string{"helper", "$anon", "[global._next]", "consume", "main", "$main"}, frameNames(co))

		assert.Equal(t, "5", show(paramValue(hookFrame(m, 0), "h")))
		assert.Equal(t, "15", show(localValue(hookFrame(m, 0), "hv")))

		// The body is in the middle of the call to helper, on the same stack.
		body := hookFrame(m, 1)
		bodyInfo := mustInfo(body)
		assert.NotNil(t, bodyInfo.Iter)
		assert.Equal(t, "5", show(localValue(body, "gl")))
		assert.Equal(t, "fn helper", show(mustSlot(body, vm.SlotTemp, 0)))
		assert.Equal(t, mustInfo(hookFrame(m, 0)).BP-mustInfo(hookFrame(m, 0)).ArgSlots, bodyInfo.SP)

		// The program is below, on the host stack.
		cons := hookFrame(m, 3)
		assert.Equal(t, "100", show(localValue(cons, "first")))
		assert.Same(t, bodyInfo.Iter, iteratorLocalOf(cons))
	})
	require.NoError(t, res.err)
	require.Equal(t, "115", res.out)
}

// The generators of a program in every state, as values: the engine finds them in
// the variables of a frame and looks inside. Suspended is the only state with
// a stack, which is read and written like a frame's. The variables of the program
// hold the generators, and a native iterator for the contrast.
func TestInspectGeneratorStates(t *testing.T) {
	prog := compileOrFail(t, `
		func gen(a, b) {
			var count = 10
			var cl = func() { return count }
			defer print("bye")
			yield a + count
			count = count + 1
			yield b + count
		}
		func main() {
			var notStarted = gen(1, 2)
			var suspended = gen(1, 2)
			var finished = gen(1, 2)
			var closed = gen(1, 2)
			var native = map([1], func(x) { return x })
			var x, ok = next(suspended)
			var y, ok2 = next(closed)
			close(closed)
			var z, ok3 = next(finished)
			z, ok3 = next(finished)
			z, ok3 = next(finished)
			var marker = 1
			print(x)
		}
	`)
	main := namedFn(t, prog, "main")
	gen := namedFn(t, prog, "gen")
	body := bodyOf(t, prog, "gen")
	yields := opIPsOf(body, vm.OpIterYield)
	require.Len(t, yields, 2)

	res := inspectAt(t, prog, main, scopeStart(t, main, "marker"), 1, func(m *vm.VM) {
		fr := hookFrame(m, 0)
		get := func(name string) vm.Value { return localValue(fr, name) }

		// Not started: nothing has run, so it has no frame and no saved ip, but it has
		// its captures.
		ns, ok := get("notStarted").(*vm.ILIterator)
		if !assert.True(t, ok) {
			return
		}
		info := ns.DebugInfo()
		assert.Equal(t, vm.ILIteratorNotStarted, info.State)
		assert.Equal(t, "not started", info.State.String())
		assert.Same(t, body, info.Fn)
		assert.Equal(t, vm.FnKindIterBody, info.Fn.DebugInfo().Kind)
		assert.Same(t, gen, info.Fn.DebugInfo().Parent, "the function the user wrote")
		assert.Equal(t, 1, info.NRet)
		assert.False(t, info.Closed)
		assert.Zero(t, info.SavedIP)
		assert.Zero(t, info.PendingDefers)
		var caps []string
		for _, c := range info.Captures {
			v, err := c.DebugGet()
			assert.NoError(t, err)
			caps = append(caps, show(v))
		}
		assert.Equal(t, []string{"1", "2"}, caps, "the parameters a and b, which the body uses")
		_, err := ns.DebugFrame()
		assert.ErrorIs(t, err, vm.ErrNotSuspended)

		// Suspended at the first yield.
		su := get("suspended").(*vm.ILIterator)
		info = su.DebugInfo()
		assert.Equal(t, vm.ILIteratorSuspended, info.State)
		assert.Equal(t, "suspended", info.State.String())
		assert.Equal(t, yields[0]+1, info.SavedIP, "it continues after its first yield")
		assert.Equal(t, 1, info.PendingDefers, "the deferred print has not run")
		assert.False(t, info.Closed)

		sf, err := su.DebugFrame()
		if !assert.NoError(t, err) {
			return
		}
		sfInfo := mustInfo(sf)
		assert.Equal(t, -1, sfInfo.Index)
		assert.Same(t, su, sfInfo.Iter)
		assert.Same(t, body, sfInfo.Fn)
		assert.Equal(t, info.SavedIP, sfInfo.IP)
		assert.Equal(t, 0, sfInfo.NArg)
		assert.Equal(t, 0, sfInfo.ArgSlots)
		assert.Equal(t, body.DebugInfo().NumLocals, sfInfo.NLocals)
		assert.Equal(t, 1, sfInfo.PendingDefers)
		assert.Equal(t, 2, sfInfo.NCaptures)
		assert.Equal(t, sfInfo.BP+sfInfo.NLocals, sfInfo.SP, "nothing on the operand stack between statements")

		// Its locals, by name: count is lifted, and the closure that captured it
		// shares the box.
		countSlot := localNamed(body, "count").Slot
		assert.True(t, localNamed(body, "count").Lifted)
		assert.Equal(t, "box(10)", show(mustSlot(sf, vm.SlotLocal, countSlot)), "raw")
		assert.Equal(t, "10", show(mustVar(sf, vm.OriginLocal, countSlot)), "the variable")
		assert.Equal(t, "closure", show(localValue(sf, "cl")), "cl is not lifted: the slot holds the closure")
		// Its captures, which are the parameters.
		assert.Equal(t, "1", show(mustVar(sf, vm.OriginCapture, captureNamed(body, "a").Index)))
		assert.Equal(t, "2", show(mustVar(sf, vm.OriginCapture, captureNamed(body, "b").Index)))
		slots := mustSlots(sf)
		assert.Len(t, slots, body.DebugInfo().NumLocals)
		for _, s := range slots {
			assert.Equal(t, vm.SlotLocal, s.Kind)
		}

		// Finished, and closed before the end: the VM does not tell them apart, and
		// neither has anything left to show.
		for _, name := range []string{"finished", "closed"} {
			it := get(name).(*vm.ILIterator)
			info = it.DebugInfo()
			assert.Equal(t, vm.ILIteratorFinished, info.State, name)
			assert.Equal(t, "finished", info.State.String())
			assert.True(t, info.Closed, name)
			assert.Zero(t, info.SavedIP, name)
			assert.Zero(t, info.PendingDefers, name, "the deferred print ran")
			_, err = it.DebugFrame()
			assert.ErrorIs(t, err, vm.ErrNotSuspended, name)
		}

		// A native iterator: only what the Iterator interface has.
		nat, ok := get("native").(vm.Iterator)
		if assert.True(t, ok) {
			_, isGen := nat.(*vm.ILIterator)
			assert.False(t, isGen)
			assert.Equal(t, "Iterator", nat.Type())
			assert.False(t, nat.IsClosed())
			assert.Equal(t, 1, nat.IterNRet())
		}
	})
	require.NoError(t, res.err)
	// closed and finished both ran their deferred print, which came before this one,
	// of the first value of the suspended generator: a + count.
	require.Equal(t, "bye\nbye\n11", res.out)
}

// The program of the lifted variables: f's parameter q and local b are captured by
// the closure it returns, so they are boxed; p and a are not.
//
//	0 InitCallFrame
//	1 LiftArg q
//	2..3 var a = 1
//	4 InitLiftedLocal b
//	5..6 var b = 2 (stores through the box)
//	7.. the closure g is made and returned
const liftedProgram = `
	func f(p, q) {
		var a = 1
		var b = 2
		var g = func() { return q + b }
		return g
	}
	func main() {
		var g = f(10, 20)
		print(g())
	}
`

// A lifted variable's slot holds a box: the raw view shows the box and the variable
// view the value, a raw write to it is refused and a write of the variable goes
// through the box. Variables that are not lifted are the same in both.
func TestInspectLiftedVariables(t *testing.T) {
	prog := compileOrFail(t, liftedProgram)
	f := namedFn(t, prog, "f")

	p := paramNamed(f, "p")
	q := paramNamed(f, "q")
	a := localNamed(f, "a")
	b := localNamed(f, "b")
	require.False(t, p.Lifted)
	require.True(t, q.Lifted)
	require.False(t, a.Lifted)
	require.True(t, b.Lifted)

	t.Run("raw and variable views", func(t *testing.T) {
		res := inspectAt(t, prog, f, b.ScopeStart, 1, func(m *vm.VM) {
			fr := hookFrame(m, 0)

			// Not lifted: the slot holds the value.
			assert.Equal(t, "10", show(mustSlot(fr, vm.SlotArg, p.Index)))
			assert.Equal(t, "10", show(mustVar(fr, vm.OriginParam, p.Index)))
			assert.Equal(t, "1", show(mustSlot(fr, vm.SlotLocal, a.Slot)))
			assert.Equal(t, "1", show(mustVar(fr, vm.OriginLocal, a.Slot)))

			// Lifted: the slot holds a box, and the variable is what is in it.
			assert.Equal(t, "box(20)", show(mustSlot(fr, vm.SlotArg, q.Index)))
			assert.Equal(t, "20", show(mustVar(fr, vm.OriginParam, q.Index)))
			assert.Equal(t, "box(2)", show(mustSlot(fr, vm.SlotLocal, b.Slot)))
			assert.Equal(t, "2", show(mustVar(fr, vm.OriginLocal, b.Slot)))

			// The IL view shows the boxes as boxes.
			var raw []string
			for _, s := range mustSlots(fr) {
				raw = append(raw, fmt.Sprintf("%s %d=%s", s.Kind, s.Index, show(s.Value)))
			}
			assert.Equal(t, []string{
				"arg 0=10", "arg 1=box(20)",
				"local 0=1", "local 1=box(2)", "local 2=nil",
			}, raw)

			// The box in the slot is the one the variable is read through: writing it
			// is writing the variable.
			box := mustSlot(fr, vm.SlotArg, q.Index).(vm.ValueRef)
			assert.NoError(t, box.DebugSet(vm.NewInt(21)))
			assert.Equal(t, "21", show(mustVar(fr, vm.OriginParam, q.Index)))
		})
		require.NoError(t, res.err)
		require.Equal(t, "23", res.out, "q + b with q written through its box")
	})

	t.Run("writes", func(t *testing.T) {
		// The closure is made, and about to be returned, with the boxes of q and b.
		stop := scopeStart(t, f, "g")
		res := inspectAt(t, prog, f, stop, 1, func(m *vm.VM) {
			fr := hookFrame(m, 0)

			// A raw write to a slot that holds a box is refused, and changes nothing.
			err := fr.SetSlot(vm.SlotArg, q.Index, vm.NewInt(1000))
			assert.ErrorIs(t, err, vm.ErrSlotIsBox)
			err = fr.SetSlot(vm.SlotLocal, b.Slot, vm.NewInt(1000))
			assert.ErrorIs(t, err, vm.ErrSlotIsBox)
			assert.Equal(t, "box(20)", show(mustSlot(fr, vm.SlotArg, q.Index)))
			assert.Equal(t, "box(2)", show(mustSlot(fr, vm.SlotLocal, b.Slot)))

			// Writing the variables goes through the boxes, which the closure shares.
			mustSetVar(fr, vm.OriginParam, q.Index, vm.NewInt(100))
			mustSetVar(fr, vm.OriginLocal, b.Slot, vm.NewInt(200))
			assert.Equal(t, "box(100)", show(mustSlot(fr, vm.SlotArg, q.Index)))
			assert.Equal(t, "box(200)", show(mustSlot(fr, vm.SlotLocal, b.Slot)))

			// The variables that are not lifted are the slot, in either view.
			mustSetVar(fr, vm.OriginParam, p.Index, vm.NewInt(11))
			assert.Equal(t, "11", show(mustSlot(fr, vm.SlotArg, p.Index)))
			assert.NoError(t, fr.SetSlot(vm.SlotLocal, a.Slot, vm.NewInt(12)))
			assert.Equal(t, "12", show(mustVar(fr, vm.OriginLocal, a.Slot)))
		})
		require.NoError(t, res.err)
		require.Equal(t, "300", res.out, "the closure that main calls sees q = 100 and b = 200")
	})

	t.Run("a lifted local whose declaration has not run", func(t *testing.T) {
		// Before InitLiftedLocal the slot holds nil, which is not a box.
		initIP := opIPsOf(f, vm.OpInitLiftedLocal)
		require.Len(t, initIP, 1)
		res := inspectAt(t, prog, f, initIP[0], 1, func(m *vm.VM) {
			fr := hookFrame(m, 0)

			assert.Equal(t, "nil", show(mustSlot(fr, vm.SlotLocal, b.Slot)), "raw: not a box yet")
			_, err := fr.Var(vm.VarOrigin{Kind: vm.OriginLocal, Index: b.Slot})
			assert.ErrorIs(t, err, vm.ErrUninitialized)
			err = fr.SetVar(vm.VarOrigin{Kind: vm.OriginLocal, Index: b.Slot}, vm.NewInt(5))
			assert.ErrorIs(t, err, vm.ErrUninitialized, "there is no box to write through")
			assert.Equal(t, "nil", show(mustSlot(fr, vm.SlotLocal, b.Slot)), "and nothing was written")

			// The parameter is boxed, and the other locals are fine.
			assert.Equal(t, "20", show(mustVar(fr, vm.OriginParam, q.Index)))
			assert.Equal(t, "1", show(mustVar(fr, vm.OriginLocal, a.Slot)))
		})
		require.NoError(t, res.err)
		require.Equal(t, "22", res.out, "b is 2 as the program says, whatever the debugger tried")
	})

	t.Run("a lifted parameter before the prologue boxes it", func(t *testing.T) {
		// At ip 1, OpInitCallFrame has run and OpLiftArg has not: the slot of q holds
		// the argument. The variable is the argument, and writing it writes what
		// OpLiftArg is about to box.
		liftIP := opIPsOf(f, vm.OpLiftArg)
		require.Equal(t, []int{1}, liftIP)
		require.Equal(t, 2, f.DebugInfo().PrologueEnd)
		res := inspectAt(t, prog, f, liftIP[0], 1, func(m *vm.VM) {
			fr := hookFrame(m, 0)
			assert.Equal(t, "20", show(mustSlot(fr, vm.SlotArg, q.Index)), "not a box yet")
			assert.Equal(t, "20", show(mustVar(fr, vm.OriginParam, q.Index)))
			mustSetVar(fr, vm.OriginParam, q.Index, vm.NewInt(55))
			assert.Equal(t, "55", show(mustSlot(fr, vm.SlotArg, q.Index)))
		})
		require.NoError(t, res.err)
		require.Equal(t, "57", res.out, "the box was made from the value the debugger wrote")
	})
}

// A stop before a function's first instruction: the frame is not set up. OpInitCallFrame
// sets bp, adds the locals and pads the parameters that the caller left out. Until
// it has run the register is stale, so the API reports where it will be, and the
// arguments are the frame's slots, with the frame below ending under them.
func TestInspectFrameBeforeItsFirstInstruction(t *testing.T) {
	prog := compileOrFail(t, `
		func f(p, q) {
			var local = 1
			return func() { return q }
		}
		func main() {
			var g = f(10, 20)
			print(g())
			var h = f(30)
			print(h())
		}
	`)
	f := namedFn(t, prog, "f")
	q := paramNamed(f, "q")

	t.Run("before OpInitCallFrame", func(t *testing.T) {
		res := inspectAt(t, prog, f, 0, 1, func(m *vm.VM) {
			fr := hookFrame(m, 0)
			info := mustInfo(fr)
			assert.Equal(t, 0, info.IP)
			assert.Equal(t, 2, info.NArg)
			assert.Equal(t, 2, info.ArgSlots)
			assert.Equal(t, 0, info.NLocals, "the locals do not exist yet")
			assert.Equal(t, info.SP, info.BP, "bp is where the first local will be")

			// The frame has the two arguments and nothing else.
			var got []string
			for _, s := range mustSlots(fr) {
				got = append(got, fmt.Sprintf("%s %d=%s", s.Kind, s.Index, show(s.Value)))
			}
			assert.Equal(t, []string{"arg 0=10", "arg 1=20"}, got)
			_, err := fr.Slot(vm.SlotLocal, 0)
			assert.ErrorIs(t, err, vm.ErrNoSuchSlot)

			// The parameters are readable, the lifted one as the argument it still is.
			assert.Equal(t, "10", show(mustVar(fr, vm.OriginParam, paramNamed(f, "p").Index)))
			assert.Equal(t, "20", show(mustVar(fr, vm.OriginParam, q.Index)))

			// The caller's region ends under the arguments: main holds f, the function
			// it is calling.
			caller := mustInfo(hookFrame(m, 1))
			assert.Equal(t, "main", caller.Fn.NameForTest())
			assert.Equal(t, info.BP-info.ArgSlots, caller.SP)
			assert.Equal(t, "fn f", show(mustSlot(hookFrame(m, 1), vm.SlotTemp, 0)))
			assert.Equal(t, 1, caller.SP-(caller.BP+caller.NLocals))
		})
		require.NoError(t, res.err)
		require.Equal(t, "20\n<nil>", res.out, "f(30) leaves q out")
	})

	t.Run("a parameter the caller left out, before and after OpInitCallFrame", func(t *testing.T) {
		// The second call, f(30): nothing is in the slot of q until the prologue pads.
		inspectAt(t, prog, f, 0, 2, func(m *vm.VM) {
			fr := hookFrame(m, 0)
			info := mustInfo(fr)
			assert.Equal(t, 1, info.NArg)
			assert.Equal(t, 1, info.ArgSlots, "not padded yet")
			_, err := fr.Var(vm.VarOrigin{Kind: vm.OriginParam, Index: q.Index})
			assert.ErrorIs(t, err, vm.ErrNoSuchSlot)
		})
		inspectAt(t, prog, f, 1, 2, func(m *vm.VM) {
			fr := hookFrame(m, 0)
			info := mustInfo(fr)
			assert.Equal(t, 1, info.NArg)
			assert.Equal(t, 2, info.ArgSlots, "padded: q has its slot")
			assert.Equal(t, f.DebugInfo().NumLocals, info.NLocals)
			assert.Equal(t, info.BP+info.NLocals, info.SP)
			assert.Equal(t, "nil", show(mustVar(fr, vm.OriginParam, q.Index)))
		})
	})
}

// What the debugger writes is what the program reads when it goes on: an
// argument, a local, a lifted local, a capture, a global and a temporary of the
// operand stack, each through the call that is meant for it. Every case is a
// program that prints a value the stop changes.
func TestInspectWritesAreObservedByTheProgram(t *testing.T) {
	// stopAt says where to stop: the function and the ip, from the program as it is.
	type stopAt struct {
		fn string
		ip func(t *testing.T, fn *vm.Fn) int
	}
	atScopeStart := func(local string) func(t *testing.T, fn *vm.Fn) int {
		return func(t *testing.T, fn *vm.Fn) int { return scopeStart(t, fn, local) }
	}
	atNth := func(op vm.OpCode, n int) func(t *testing.T, fn *vm.Fn) int {
		return func(t *testing.T, fn *vm.Fn) int {
			ips := opIPsOf(fn, op)
			require.Greater(t, len(ips), n)
			return ips[n]
		}
	}

	for _, tc := range []struct {
		name  string
		code  string
		stop  stopAt
		write func(m *vm.VM, fr vm.DebugFrame)
		want  string
	}{
		{
			name: "argument, raw",
			code: `
				func f(a) {
					var marker = 1
					print(a)
				}
				func main() { f(5) }
			`,
			stop: stopAt{"f", atScopeStart("marker")},
			write: func(m *vm.VM, fr vm.DebugFrame) {
				mustSetSlot(fr, vm.SlotArg, 0, vm.NewInt(99))
			},
			want: "99",
		},
		{
			name: "argument, as a variable",
			code: `
				func f(a) {
					var marker = 1
					print(a)
				}
				func main() { f(5) }
			`,
			stop: stopAt{"f", atScopeStart("marker")},
			write: func(m *vm.VM, fr vm.DebugFrame) {
				mustSetVar(fr, vm.OriginParam, 0, vm.NewInt(98))
			},
			want: "98",
		},
		{
			name: "an argument beyond the declared parameters",
			code: `
				func f(a) {
					var marker = 1
					print(args())
				}
				func main() { f(5, 6, 7) }
			`,
			stop: stopAt{"f", atScopeStart("marker")},
			write: func(m *vm.VM, fr vm.DebugFrame) {
				mustSetSlot(fr, vm.SlotArg, 2, vm.NewInt(70))
			},
			want: "[5 6 70]",
		},
		{
			name: "local that is not lifted",
			code: `
				func f() {
					var x = 1
					var marker = 2
					print(x)
				}
				func main() { f() }
			`,
			stop: stopAt{"f", atScopeStart("marker")},
			write: func(m *vm.VM, fr vm.DebugFrame) {
				info := mustInfo(fr)
				mustSetVar(fr, vm.OriginLocal, localNamed(info.Fn, "x").Slot, vm.NewInt(77))
			},
			want: "77",
		},
		{
			name: "local that is not lifted, raw",
			code: `
				func f() {
					var x = 1
					var marker = 2
					print(x)
				}
				func main() { f() }
			`,
			stop: stopAt{"f", atScopeStart("marker")},
			write: func(m *vm.VM, fr vm.DebugFrame) {
				info := mustInfo(fr)
				mustSetSlot(fr, vm.SlotLocal, localNamed(info.Fn, "x").Slot, vm.NewString("raw"))
			},
			want: "raw",
		},
		{
			name: "lifted local, seen by a closure",
			code: `
				func f() {
					var x = 1
					var get = func() { return x }
					var marker = 2
					return get
				}
				func main() { print(f()()) }
			`,
			stop: stopAt{"f", atScopeStart("marker")},
			write: func(m *vm.VM, fr vm.DebugFrame) {
				info := mustInfo(fr)
				mustSetVar(fr, vm.OriginLocal, localNamed(info.Fn, "x").Slot, vm.NewInt(33))
			},
			want: "33",
		},
		{
			name: "capture, which the frame that owns the variable sees too",
			code: `
				func outer() {
					var shared = 1
					var read = func() { return shared }
					print(read())
					print(shared)
				}
				func main() { outer() }
			`,
			// The closure's first instruction: it has not loaded the capture yet.
			stop: stopAt{"$anon", func(t *testing.T, fn *vm.Fn) int { return 1 }},
			write: func(m *vm.VM, fr vm.DebugFrame) {
				info := mustInfo(fr)
				mustSetCapture(fr, captureNamed(info.Fn, "shared").Index, vm.NewInt(42))
			},
			want: "42\n42",
		},
		{
			name: "temporary, an operand of an addition",
			code: `
				func c(z) {
					var w = z * 2
					return w + 1
				}
				func main() { print(c(5)) }
			`,
			// The addition of c: w and 1 are on the operand stack.
			stop: stopAt{"c", atNth(vm.OpEvalBinOp, 1)},
			write: func(m *vm.VM, fr vm.DebugFrame) {
				mustSetSlot(fr, vm.SlotTemp, 0, vm.NewInt(1000))
			},
			want: "1001",
		},
		{
			name: "the same addition, the other operand",
			code: `
				func c(z) {
					var w = z * 2
					return w + 1
				}
				func main() { print(c(5)) }
			`,
			stop: stopAt{"c", atNth(vm.OpEvalBinOp, 1)},
			write: func(m *vm.VM, fr vm.DebugFrame) {
				mustSetSlot(fr, vm.SlotTemp, 1, vm.NewInt(500))
			},
			want: "510",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := compileOrFail(t, tc.code)
			fn := fnNamed(t, mainFns(prog), tc.stop.fn)
			ip := tc.stop.ip(t, fn)

			// What the program prints when it is left alone: the write must change it.
			untouched := execute(prog, nil, false)
			require.NoError(t, untouched.err)
			require.NotEqual(t, tc.want, untouched.out, "the write changes nothing")

			res := inspectAt(t, prog, fn, ip, 1, func(m *vm.VM) {
				tc.write(m, hookFrame(m, 0))
			})
			require.NoError(t, res.err)
			require.Equal(t, tc.want, res.out)
		})
	}
}

// Globals are read and written through the package, and the program sees the
// write. Their indices are those of the package's debug table.
func TestInspectGlobals(t *testing.T) {
	prog := compileOrFail(t, `
		var counter = 5
		var label = "x"
		func main() {
			var marker = 1
			print(counter, label)
		}
	`)
	main := namedFn(t, prog, "main")
	pkg := main.Pkg()

	index := map[string]int{}
	for _, g := range pkg.DebugInfo().Globals {
		index[g.Name] = g.Index
	}
	require.Contains(t, index, "counter")
	require.Contains(t, index, "label")

	res := inspectAt(t, prog, main, scopeStart(t, main, "marker"), 1, func(m *vm.VM) {
		// The package of a frame is the handle.
		fr := hookFrame(m, 0)
		assert.Same(t, pkg, mustInfo(fr).Fn.Pkg())

		v, err := pkg.DebugGlobal(index["counter"])
		assert.NoError(t, err)
		assert.Equal(t, "5", show(v))
		v, err = pkg.DebugGlobal(index["label"])
		assert.NoError(t, err)
		assert.Equal(t, "x", show(v))

		assert.NoError(t, pkg.DebugSetGlobal(index["counter"], vm.NewInt(55)))
		assert.NoError(t, pkg.DebugSetGlobal(index["label"], nil))
		v, err = pkg.DebugGlobal(index["counter"])
		assert.NoError(t, err)
		assert.Equal(t, "55", show(v))

		// Out of range, either way.
		n := len(pkg.DebugInfo().Globals)
		for _, i := range []int{-1, n, n + 100} {
			_, err = pkg.DebugGlobal(i)
			assert.ErrorIs(t, err, vm.ErrNoSuchGlobal, "global %d", i)
			err = pkg.DebugSetGlobal(i, vm.NewInt(1))
			assert.ErrorIs(t, err, vm.ErrNoSuchGlobal, "global %d", i)
		}
	})
	require.NoError(t, res.err)
	require.Equal(t, "55 <nil>", res.out)

	// A package whose program has no VM has no globals yet: NewVM allocates them.
	fresh := compileOrFail(t, `var g = 1; func main() {}`)
	_, err := fresh.MainPackage().DebugGlobal(0)
	require.ErrorIs(t, err, vm.ErrNoSuchGlobal)
	require.ErrorIs(t, fresh.MainPackage().DebugSetGlobal(0, vm.NewInt(1)), vm.ErrNoSuchGlobal)
}

// A box has no value to read or write if it is the zero ValueRef, and that is an
// error and not a crash.
func TestInspectBoxes(t *testing.T) {
	var zero vm.ValueRef
	_, err := zero.DebugGet()
	require.ErrorIs(t, err, vm.ErrNoBox)
	require.ErrorIs(t, zero.DebugSet(vm.NewInt(1)), vm.ErrNoBox)

	var v vm.Value = vm.NewInt(3)
	box := vm.NewValueRef(&v)
	got, err := box.DebugGet()
	require.NoError(t, err)
	require.Equal(t, "3", show(got))
	require.NoError(t, box.DebugSet(vm.NewString("s")))
	require.Equal(t, "s", show(v), "the box is the cell the program reads")
	require.NoError(t, box.DebugSet(nil))
	require.Nil(t, v)
}

// A generator that is suspended is written like any frame: its next yield shows
// it. count is lifted in the generator, so the write goes through the box.
func TestInspectWriteToASuspendedGeneratorsLocal(t *testing.T) {
	prog := compileOrFail(t, `
		func gen() {
			var count = 10
			var plain = 1
			var peek = func() { return count }
			yield count
			count = count + 1
			plain = plain + 1
			yield peek() * 100 + plain
		}
		func main() {
			var it = gen()
			var a, ok = next(it)
			var marker = 1
			var b, ok2 = next(it)
			print(a, b)
		}
	`)
	main := namedFn(t, prog, "main")
	body := bodyOf(t, prog, "gen")

	// Without the stop: count is 11 and plain is 2 at the second yield. The closure
	// makes count lifted, and not plain.
	untouched := execute(prog, nil, false)
	require.NoError(t, untouched.err)
	require.Equal(t, "10 1102", untouched.out)

	res := inspectAt(t, prog, main, scopeStart(t, main, "marker"), 1, func(m *vm.VM) {
		it := localValue(hookFrame(m, 0), "it").(*vm.ILIterator)
		fr, err := it.DebugFrame()
		if !assert.NoError(t, err) {
			return
		}
		mustSetVar(fr, vm.OriginLocal, localNamed(body, "count").Slot, vm.NewInt(50))
		mustSetVar(fr, vm.OriginLocal, localNamed(body, "plain").Slot, vm.NewInt(7))

		// The writes are seen through the frame, in the two views.
		assert.Equal(t, "50", show(mustVar(fr, vm.OriginLocal, localNamed(body, "count").Slot)))
		assert.Equal(t, "box(50)", show(mustSlot(fr, vm.SlotLocal, localNamed(body, "count").Slot)))
		assert.Equal(t, "7", show(mustSlot(fr, vm.SlotLocal, localNamed(body, "plain").Slot)))

		// The raw write of a lifted variable's slot is refused here too.
		err = fr.SetSlot(vm.SlotLocal, localNamed(body, "count").Slot, vm.NewInt(1))
		assert.ErrorIs(t, err, vm.ErrSlotIsBox)
	})
	require.NoError(t, res.err)
	// count = 50 + 1, plain = 7 + 1, and the second yield is peek() * 100 + plain.
	require.Equal(t, "10 5108", res.out)
}

// The frame of a native function has its arguments, which are slots, and nothing
// else: no locals, no variables, no captures. What a hook sees in the arguments
// is what the function is called with, so a write there reaches it.
func TestInspectNativeFrame(t *testing.T) {
	prog := compileProbe(t, `
		func f() {
			probe.nop(10, 20)
			probe.caught(5)
		}
		func main() { f() }
	`)
	f := namedFn(t, prog, "f")
	calls := opIPsOf(f, vm.OpCall)
	require.Len(t, calls, 2)

	var seenNop bool
	d := &recordingDebugger{}
	d.onNativeCall = func(m *vm.VM, callee vm.Callable) {
		runInspection(t, m, func(m *vm.VM) {
			name := calleeName(callee)
			fr := hookFrame(m, 0)
			info := mustInfo(fr)

			// Whatever the native function is, the frame describes it.
			assert.Nil(t, info.Fn)
			assert.Nil(t, info.Iter)
			assert.True(t, info.Native == callee, "the callable of the frame is the one the hook got")
			assert.Equal(t, -1, info.IP, "a native frame has no instructions")
			assert.Equal(t, 0, info.NLocals)
			assert.Equal(t, 0, info.NCaptures)
			assert.Equal(t, 0, info.TryDepth)
			assert.Equal(t, 0, info.PendingDefers)
			assert.Equal(t, info.ArgSlots, info.NArg)
			assert.Equal(t, info.BP, info.SP, "the function has not pushed anything")

			// No locals, no variables, no captures.
			_, err := fr.Slot(vm.SlotLocal, 0)
			assert.ErrorIs(t, err, vm.ErrNoSuchSlot)
			_, err = fr.Slot(vm.SlotTemp, 0)
			assert.ErrorIs(t, err, vm.ErrNoSuchSlot)
			for _, kind := range []vm.VarOriginKind{vm.OriginParam, vm.OriginLocal} {
				_, err = fr.Var(vm.VarOrigin{Kind: kind, Index: 0})
				assert.ErrorIs(t, err, vm.ErrNativeFrame)
				err = fr.SetVar(vm.VarOrigin{Kind: kind, Index: 0}, vm.NewInt(1))
				assert.ErrorIs(t, err, vm.ErrNativeFrame)
			}
			_, err = fr.Capture(0)
			assert.ErrorIs(t, err, vm.ErrNoSuchCapture)
			assert.ErrorIs(t, fr.SetCapture(0, nil), vm.ErrNoSuchCapture)
			caps, err := fr.Captures()
			assert.NoError(t, err)
			assert.Empty(t, caps)

			// The frame below is the Bag3l function that made the call, at the call.
			caller := mustInfo(hookFrame(m, 1))
			assert.Same(t, f, caller.Fn)
			assert.Equal(t, info.BP-info.ArgSlots, caller.SP)

			switch name {
			case "tests.probeNop":
				seenNop = true
				assert.Equal(t, 2, info.NArg)
				assert.Equal(t, "10", show(mustSlot(fr, vm.SlotArg, 0)))
				assert.Equal(t, "20", show(mustSlot(fr, vm.SlotArg, 1)))
				_, err = fr.Slot(vm.SlotArg, 2)
				assert.ErrorIs(t, err, vm.ErrNoSuchSlot)
				assert.Equal(t, calls[0], caller.IP)
				assert.Equal(t, "fn f", show(mustSlot(hookFrame(m, 2), vm.SlotTemp, 0)))

			case "tests.probeCaught":
				assert.Equal(t, 1, info.NArg)
				assert.Equal(t, calls[1], caller.IP)
				// The function gets what the hook leaves.
				assert.NoError(t, fr.SetSlot(vm.SlotArg, 0, vm.NewInt(6)))
			}
		})
	}

	run := runProbe(prog, d, func(m *vm.VM) { m.SetNativeCallHook(true) })
	require.NoError(t, run.err)
	require.True(t, seenNop)
	require.Equal(t, []string{"6"}, showAll(run.caught...), "probe.caught(5) recorded what the hook wrote")
}

// In OnError the failing frame is on top, with the ip of the instruction that
// failed, or, for a native function that returned an error, the function's frame
// is on top and the caller is below it, at its call. The failing frame has not
// been touched.
func TestInspectInOnError(t *testing.T) {
	const template = `
		func f(a) {
			var x = 42
			%s
		}
		func main() { f(7) }
	`
	for _, tc := range []struct {
		name   string
		stmt   string
		native string // The name of the native function that fails, if one does.
		op     vm.OpCode
	}{
		{"throw", `throw "boom"`, "", vm.OpThrow},
		{"divide by zero", `var y = x / 0`, "", vm.OpEvalBinOp},
		{"native error", `probe.fail("nope")`, "tests.probeFail", vm.OpCall},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := compileProbe(t, fmt.Sprintf(template, tc.stmt))
			f := namedFn(t, prog, "f")
			failingIP := opIP(t, f, tc.op)

			// The depth of the failing frame: it is on top, or the native function's
			// frame is, with it below.
			f0 := 0
			if tc.native != "" {
				f0 = 1
			}

			var raised int
			d := &recordingDebugger{}
			d.onError = func(m *vm.VM, err *vm.RuntimeError) {
				runInspection(t, m, func(m *vm.VM) {
					raised++
					co := hookCoroutine(m)
					assert.Equal(t, f0+3, co.NumFrames(), "f, main and $main under it")

					if tc.native != "" {
						nat := mustInfo(hookFrame(m, 0))
						assert.Nil(t, nat.Fn)
						assert.Equal(t, tc.native, nativeName(nat))
						assert.Equal(t, -1, nat.IP)
						assert.Equal(t, "nope", show(mustSlot(hookFrame(m, 0), vm.SlotArg, 0)))
					}

					fr := hookFrame(m, f0)
					info := mustInfo(fr)
					assert.Same(t, f, info.Fn)
					assert.Equal(t, failingIP, info.IP, "the instruction that failed")
					assert.Equal(t, "7", show(paramValue(fr, "a")))
					assert.Equal(t, "42", show(localValue(fr, "x")))
					assert.Equal(t, 0, info.PendingDefers)
				})
			}
			run := runProbe(prog, d, nil)
			require.Error(t, run.err)
			require.Equal(t, 1, raised)
		})
	}
}

// A stack of a few hundred frames that is inside the body of a generator, which
// brought its own operand stack, grown many times over on the way: every frame
// is on the stack that holds it, whatever its index. The generator's own frames are
// on its stack and everything below is on the host's.
func TestInspectDeepStackInsideAGenerator(t *testing.T) {
	prog := compileOrFail(t, `
		func deep(n) {
			var local = n * 10
			if n == 0 {
				return 0
			}
			return deep(n - 1) + 1
		}
		func gen() {
			var gl = 5
			yield deep(250) + gl
		}
		func consume() {
			var first = 100
			for v in gen() {
				first = first + v
			}
			return first
		}
		func main() {
			print(consume())
		}
	`)
	deep := namedFn(t, prog, "deep")

	// deep returns for the first time at n = 0, the bottom of the recursion.
	res := inspectAt(t, prog, deep, opIPsOf(deep, vm.OpRet)[0], 1, func(m *vm.VM) {
		co := hookCoroutine(m)
		// 251 frames of deep (n = 250 down to 0), the generator's body, next, consume,
		// main, $main.
		if !assert.Equal(t, 256, co.NumFrames()) {
			return
		}
		for i := 0; i <= 250; i++ {
			fr := hookFrame(m, i)
			if !assert.Same(t, deep, mustInfo(fr).Fn, "frame %d", i) {
				return
			}
			// Frame i is the call of deep(i): the innermost is the bottom, n = 0.
			gotN := show(paramValue(fr, "n"))
			if gotN != fmt.Sprint(i) {
				t.Errorf("frame %d: n is %s", i, gotN)
				return
			}
			gotLocal := show(localValue(fr, "local"))
			if gotLocal != fmt.Sprint(i*10) {
				t.Errorf("frame %d: local is %s", i, gotLocal)
				return
			}
		}
		body := hookFrame(m, 251)
		assert.NotNil(t, mustInfo(body).Iter)
		assert.Equal(t, "5", show(localValue(body, "gl")))
		assert.Equal(t, "[global._next]", frameName(mustInfo(hookFrame(m, 252))))
		cons := hookFrame(m, 253)
		assert.Equal(t, "100", show(localValue(cons, "first")))
		for i := range co.NumFrames() {
			_, err := hookFrame(m, i).Slots()
			assert.NoError(t, err, "frame %d", i)
		}
	})
	require.NoError(t, res.err)
	require.Equal(t, "355", res.out)
}

// A frame handle does not hold the operand stack: when the stack is replaced by a
// bigger one, which a deep call does, a write through a handle taken before goes
// where the program reads.
func TestInspectWriteAfterTheStackGrew(t *testing.T) {
	prog := compileOrFail(t, `
		func deep(n) {
			if n == 0 {
				return 0
			}
			return deep(n - 1) + 1
		}
		func f() {
			var x = 1
			var marker = 2
			print(x)
		}
		func main() { f() }
	`)
	f := namedFn(t, prog, "f")
	deep := namedFn(t, prog, "deep")

	res := inspectAt(t, prog, f, scopeStart(t, f, "marker"), 1, func(m *vm.VM) {
		fr := hookFrame(m, 0)
		xSlot := localNamed(f, "x").Slot
		assert.Equal(t, "1", show(mustVar(fr, vm.OriginLocal, xSlot)))

		// Far more slots than the 256 the stack starts with: it is replaced.
		rets, err := m.Call(deep, []vm.Value{vm.NewInt(800)}, 1)
		if assert.NoError(t, err) {
			assert.Equal(t, "800", show(rets[0]))
		}

		// The handle was taken before. The value is read, and written, in the stack
		// that is there now.
		assert.Equal(t, "1", show(mustVar(fr, vm.OriginLocal, xSlot)))
		mustSetVar(fr, vm.OriginLocal, xSlot, vm.NewInt(77))
		assert.Equal(t, "77", show(mustVar(hookFrame(m, 0), vm.OriginLocal, xSlot)))
	})
	require.NoError(t, res.err)
	require.Equal(t, "77", res.out)
}

// The same for the stack of a generator. It is the generator that replaces its
// stack, while its body runs, and saves the new one when it yields. Here the debugger
// resumes a suspended generator from the hook, and the body calls a deep function
// before the next yield: a frame handle of the suspended generator, taken before,
// still reaches the stack the generator has afterwards.
func TestInspectSuspendedGeneratorAfterItResumedAndGrew(t *testing.T) {
	prog := compileOrFail(t, `
		func deep(n) {
			if n == 0 {
				return 0
			}
			return deep(n - 1) + 1
		}
		func gen() {
			var count = 1
			yield count
			count = count + deep(500)
			yield count
			yield count + 1000
		}
		func main() {
			var it = gen()
			var a, ok = next(it)
			var marker = 1
			var b, ok2 = next(it)
			var c, ok3 = next(it)
			print(a, b, c)
		}
	`)
	main := namedFn(t, prog, "main")
	body := bodyOf(t, prog, "gen")

	res := inspectAt(t, prog, main, scopeStart(t, main, "marker"), 1, func(m *vm.VM) {
		it := localValue(hookFrame(m, 0), "it").(*vm.ILIterator)
		fr, err := it.DebugFrame()
		if !assert.NoError(t, err) {
			return
		}
		slot := localNamed(body, "count").Slot
		assert.Equal(t, "1", show(mustVar(fr, vm.OriginLocal, slot)))

		// Advance the generator from the hook: the body calls deep(500) and the
		// stack it runs on is replaced by a bigger one, saved at the yield.
		rets, err := m.IterNext(it, 1)
		if assert.NoError(t, err) && assert.Len(t, rets, 1) {
			assert.Equal(t, "501", show(rets[0]))
		}
		assert.Equal(t, vm.ILIteratorSuspended, it.DebugInfo().State)

		// The handle from before reads and writes the stack the generator has now.
		assert.Equal(t, "501", show(mustVar(fr, vm.OriginLocal, slot)))
		mustSetVar(fr, vm.OriginLocal, slot, vm.NewInt(9000))
		fresh, err := it.DebugFrame()
		assert.NoError(t, err)
		assert.Equal(t, "9000", show(mustVar(fresh, vm.OriginLocal, slot)))
	})
	require.NoError(t, res.err)
	// The hook consumed the second yield, 501. The program's next gets the third,
	// count + 1000 with the write, and then the end of the generator.
	require.Equal(t, "1 10000 <nil>", res.out)
}

// Everything the API is asked that the program cannot answer is an error, and not a
// crash or a silent zero: frames, slots of every kind, captures, variables and
// globals out of range, a handle that is not one, and a handle that is stale
// because the program has gone on.
func TestInspectErrorPaths(t *testing.T) {
	prog := compileOrFail(t, threeDeepProgram)
	c := namedFn(t, prog, "c")
	// The addition of c: w and 1 are on the operand stack.
	addIP := opIPsOf(c, vm.OpEvalBinOp)[1]

	var machine *vm.VM
	var staleFrame vm.DebugFrame
	var staleCo vm.DebugCoroutine

	res := inspectAt(t, prog, c, addIP, 1, func(m *vm.VM) {
		machine = m
		co := hookCoroutine(m)
		staleCo = co
		staleFrame = hookFrame(m, 2)

		// Frames.
		n := co.NumFrames()
		for _, i := range []int{-1, n, n + 5, 1 << 30} {
			_, err := co.Frame(i)
			assert.ErrorIs(t, err, vm.ErrNoSuchFrame, "frame %d", i)
		}

		// Slots: c has one argument, one local and two temporaries here.
		fr := hookFrame(m, 0)
		info := mustInfo(fr)
		counts := map[vm.SlotKind]int{
			vm.SlotArg:   info.ArgSlots,
			vm.SlotLocal: info.NLocals,
			vm.SlotTemp:  info.SP - (info.BP + info.NLocals),
		}
		assert.Equal(t, map[vm.SlotKind]int{vm.SlotArg: 1, vm.SlotLocal: 1, vm.SlotTemp: 2}, counts)
		before := fmt.Sprint(showAll(slotValues(mustSlots(fr))...))
		for kind, count := range counts {
			for _, n := range []int{-1, count, count + 1, 1 << 30} {
				_, err := fr.Slot(kind, n)
				assert.ErrorIs(t, err, vm.ErrNoSuchSlot, "%s %d", kind, n)
				err = fr.SetSlot(kind, n, vm.NewInt(1))
				assert.ErrorIs(t, err, vm.ErrNoSuchSlot, "%s %d", kind, n)
			}
		}
		for _, kind := range []vm.SlotKind{0, -1, 4, 99} {
			_, err := fr.Slot(kind, 0)
			assert.ErrorIs(t, err, vm.ErrNoSuchSlot, "kind %d", int(kind))
			err = fr.SetSlot(kind, 0, vm.NewInt(1))
			assert.ErrorIs(t, err, vm.ErrNoSuchSlot, "kind %d", int(kind))
		}
		assert.Equal(t, before, fmt.Sprint(showAll(slotValues(mustSlots(fr))...)), "a refused write changes nothing")

		// Captures: c has none.
		for _, n := range []int{-1, 0, 1} {
			_, err := fr.Capture(n)
			assert.ErrorIs(t, err, vm.ErrNoSuchCapture, "capture %d", n)
			assert.ErrorIs(t, fr.SetCapture(n, nil), vm.ErrNoSuchCapture, "capture %d", n)
		}
		caps, err := fr.Captures()
		assert.NoError(t, err)
		assert.Empty(t, caps)

		// Variables: c has parameter z and local w.
		for _, o := range []vm.VarOrigin{
			{},
			{Kind: vm.VarOriginKind(77)},
			{Kind: vm.OriginParam, Index: 1},
			{Kind: vm.OriginParam, Index: -1},
			{Kind: vm.OriginLocal, Index: 1},
			{Kind: vm.OriginLocal, Index: -1},
		} {
			_, err := fr.Var(o)
			assert.ErrorIs(t, err, vm.ErrNoSuchVariable, "%+v", o)
			assert.ErrorIs(t, fr.SetVar(o, nil), vm.ErrNoSuchVariable, "%+v", o)
		}
		_, err = fr.Var(vm.VarOrigin{Kind: vm.OriginCapture, Index: 0})
		assert.ErrorIs(t, err, vm.ErrNoSuchCapture)

		// A value is checked by what it holds: every error here is a wrapped sentinel,
		// and says what it was about.
		_, err = fr.Slot(vm.SlotTemp, 9)
		assert.ErrorContains(t, err, "tmp 9")
		_, err = co.Frame(77)
		assert.ErrorContains(t, err, "77")
	})
	require.NoError(t, res.err)

	// A handle that is not one.
	var noCo vm.DebugCoroutine
	require.Zero(t, noCo.ID())
	require.Zero(t, noCo.NumFrames())
	require.Zero(t, noCo.Info())
	require.Nil(t, noCo.Frames())
	_, err := noCo.Frame(0)
	require.ErrorIs(t, err, vm.ErrNoSuchFrame)
	requireNoSuchFrame(t, vm.DebugFrame{})

	// Handles that were good while the program was stopped, and are not once it has
	// run to its end: there are no frames. They are not wrong, only empty.
	requireNoSuchFrame(t, staleFrame)
	require.Zero(t, staleCo.NumFrames())
	require.Nil(t, staleCo.Frames())
	require.Nil(t, staleCo.Info().Entry)
	require.Empty(t, machine.DebugCoroutines())
	cur, ok := machine.DebugCurrentCoroutine()
	require.True(t, ok, "the coroutine that ran last is still the current one")
	require.Equal(t, uint32(1), cur.ID())
	require.Zero(t, cur.NumFrames())

	// A generator value that is not suspended has no frame, and a zero one has not
	// started.
	var zeroIter vm.ILIterator
	require.Equal(t, vm.ILIteratorNotStarted, zeroIter.DebugInfo().State)
	_, err = zeroIter.DebugFrame()
	require.ErrorIs(t, err, vm.ErrNotSuspended)
	require.ErrorContains(t, err, "not started")
}

// requireNoSuchFrame checks that every call on the frame says there is no such
// frame.
func requireNoSuchFrame(t *testing.T, fr vm.DebugFrame) {
	t.Helper()
	_, err := fr.Info()
	require.ErrorIs(t, err, vm.ErrNoSuchFrame)
	_, err = fr.Slot(vm.SlotArg, 0)
	require.ErrorIs(t, err, vm.ErrNoSuchFrame)
	require.ErrorIs(t, fr.SetSlot(vm.SlotArg, 0, nil), vm.ErrNoSuchFrame)
	_, err = fr.Slots()
	require.ErrorIs(t, err, vm.ErrNoSuchFrame)
	_, err = fr.Var(vm.VarOrigin{Kind: vm.OriginParam})
	require.ErrorIs(t, err, vm.ErrNoSuchFrame)
	require.ErrorIs(t, fr.SetVar(vm.VarOrigin{Kind: vm.OriginParam}, nil), vm.ErrNoSuchFrame)
	_, err = fr.Capture(0)
	require.ErrorIs(t, err, vm.ErrNoSuchFrame)
	require.ErrorIs(t, fr.SetCapture(0, nil), vm.ErrNoSuchFrame)
	_, err = fr.Captures()
	require.ErrorIs(t, err, vm.ErrNoSuchFrame)
}

// slotValues returns the values of the slots.
func slotValues(slots []vm.DebugSlot) []vm.Value {
	values := make([]vm.Value, len(slots))
	for i, s := range slots {
		values[i] = s.Value
	}
	return values
}

func TestInspectEnumStrings(t *testing.T) {
	require.Equal(t, "running", vm.CoroutineRunning.String())
	require.Equal(t, "ready", vm.CoroutineReady.String())
	require.Equal(t, "blocked", vm.CoroutineBlocked.String())
	require.Equal(t, "CoroutineState(0)", vm.CoroutineState(0).String())

	require.Equal(t, "arg", vm.SlotArg.String())
	require.Equal(t, "local", vm.SlotLocal.String())
	require.Equal(t, "tmp", vm.SlotTemp.String())
	require.Equal(t, "SlotKind(9)", vm.SlotKind(9).String())

	require.Equal(t, "not started", vm.ILIteratorNotStarted.String())
	require.Equal(t, "suspended", vm.ILIteratorSuspended.String())
	require.Equal(t, "running", vm.ILIteratorRunning.String())
	require.Equal(t, "finished", vm.ILIteratorFinished.String())
	require.Equal(t, "ILIteratorState(0)", vm.ILIteratorState(0).String())
}

// The mode the engine works in: the coroutine that hit the stop is parked in its
// hook, and another goroutine does the looking and the writing, ordered after the
// park and before the resume by channels. The race detector checks that the API
// itself needs nothing else.
func TestInspectFromAnotherGoroutine(t *testing.T) {
	prog := compileOrFail(t, threeDeepProgram)
	c := namedFn(t, prog, "c")
	// The addition of c: w and 1 are on the operand stack.
	addIP := opIPsOf(c, vm.OpEvalBinOp)[1]

	parked := make(chan struct{})
	resume := make(chan struct{})

	d := &recordingDebugger{}
	d.onBreak = func(m *vm.VM, fn *vm.Fn, ip int) {
		close(parked)
		<-resume
	}
	d.patch(c, addIP)
	defer d.unpatch(c, addIP)

	out := &strings.Builder{}
	m := newHookVM(prog, out, d)

	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(resume)
		<-parked
		runInspection(t, m, func(m *vm.VM) {
			all := m.DebugCoroutines()
			if !assert.Len(t, all, 1) {
				return
			}
			co := all[0]
			info := co.Info()
			assert.Equal(t, uint32(1), info.ID)
			assert.Equal(t, vm.CoroutineRunning, info.State)
			assert.Equal(t, "$main", info.Entry.NameForTest())
			assert.Equal(t, 5, info.NumFrames)

			var names []string
			for _, fr := range co.Frames() {
				names = append(names, frameName(mustInfo(fr)))
				mustSlots(fr)
			}
			assert.Equal(t, []string{"c", "b", "a", "main", "$main"}, names)
			assert.Equal(t, "222", show(localValue(mustFrame(co, 0), "w")))
			assert.Equal(t, "101", show(localValue(mustFrame(co, 2), "u")))

			// The operands of the addition: the debugger replaces the first.
			fr := mustFrame(co, 0)
			assert.Equal(t, []string{"222", "1"}, []string{
				show(mustSlot(fr, vm.SlotTemp, 0)), show(mustSlot(fr, vm.SlotTemp, 1)),
			})
			assert.NoError(t, fr.SetSlot(vm.SlotTemp, 0, vm.NewInt(1000)))
		})
	}()

	require.NoError(t, m.Run(nil))
	<-done
	require.Empty(t, d.problemList())
	require.Equal(t, "1001", strings.TrimSpace(out.String()))
}

// mustFrame returns frame i of the coroutine, or panics.
func mustFrame(co vm.DebugCoroutine, i int) vm.DebugFrame {
	fr, err := co.Frame(i)
	if err != nil {
		panic(err)
	}
	return fr
}

// The coroutines of a program, as the hooks of their start and exit see them: the
// one that is starting is running, the one that started it is waiting to be
// dispatched, inside the native function that started the other, and one that is
// exiting has no frames and is not listed.
func TestInspectCoroutinesInTheStartAndExitHooks(t *testing.T) {
	prog := compileOrFail(t, `
		import "co"
		func child() {
			print("child")
		}
		func main() {
			co.start(child)
			print("main done")
		}
	`)
	child := namedFn(t, prog, "child")

	type seenCoroutine struct {
		id        uint32
		state     vm.CoroutineState
		entry     string
		blockedIn vm.Callable
		frames    int
	}
	describe := func(all []vm.DebugCoroutine) []seenCoroutine {
		var seen []seenCoroutine
		for _, co := range all {
			info := co.Info()
			entry := ""
			if info.Entry != nil {
				entry = info.Entry.NameForTest()
			}
			seen = append(seen, seenCoroutine{info.ID, info.State, entry, info.BlockedIn, info.NumFrames})
		}
		return seen
	}

	var atChildStart, atChildExit, atMainExit []seenCoroutine
	var currentAtChildStart, currentAtChildExit, currentAtMainExit vm.DebugCoroutineInfo
	d := &recordingDebugger{}
	d.onStart = func(m *vm.VM, id uint32) {
		if id != 2 {
			return
		}
		runInspection(t, m, func(m *vm.VM) {
			atChildStart = describe(m.DebugCoroutines())
			currentAtChildStart = hookCoroutine(m).Info()
		})
	}
	d.onCoExit = func(m *vm.VM, id uint32, err error) {
		runInspection(t, m, func(m *vm.VM) {
			switch id {
			case 2:
				atChildExit = describe(m.DebugCoroutines())
				currentAtChildExit = hookCoroutine(m).Info()
			case 1:
				atMainExit = describe(m.DebugCoroutines())
				currentAtMainExit = hookCoroutine(m).Info()
			}
		})
	}
	res := execute(prog, d, false)
	require.NoError(t, res.err)
	require.Equal(t, "child\nmain done", res.out)

	// The child has just started, and has run nothing. The main coroutine is inside
	// co.start: its frames are the native function's, main's and $main's.
	require.Equal(t, []seenCoroutine{
		{1, vm.CoroutineReady, "$main", nil, 3},
		{2, vm.CoroutineRunning, "child", nil, 1},
	}, atChildStart)
	require.Equal(t, uint32(2), currentAtChildStart.ID)
	require.Same(t, child, currentAtChildStart.Entry)

	// The child is exiting: it has no frames and is not listed. It is still the
	// running one, and still the current coroutine of the hook.
	require.Equal(t, []seenCoroutine{{1, vm.CoroutineReady, "$main", nil, 3}}, atChildExit)
	require.Equal(t, uint32(2), currentAtChildExit.ID)
	require.Equal(t, vm.CoroutineRunning, currentAtChildExit.State)
	require.Zero(t, currentAtChildExit.NumFrames)
	require.Nil(t, currentAtChildExit.Entry)

	// The last one to exit.
	require.Empty(t, atMainExit)
	require.Equal(t, uint32(1), currentAtMainExit.ID)
	require.Zero(t, currentAtMainExit.NumFrames)
}

// The try blocks that are active in a frame and the defers it has registered, in
// a plain frame, in the body of a running generator and in a suspended one. The
// `for` loop is a try block of the compiler's own, which counts.
func TestInspectTryDepthAndPendingDefers(t *testing.T) {
	prog := compileOrFail(t, `
		func inner() {
			var marker = 1
			print("inner")
		}
		func outer() {
			defer print("d1")
			defer print("d2")
			try {
				for v in [1] {
					inner()
				}
			} catch e of error.Error {
			} catch e {
			}
		}
		func gen() {
			defer print("g1")
			try {
				yield 1
				try {
					yield 2
				} catch e {
				}
			} catch e {
			}
		}
		func main() {
			outer()
			var it = gen()
			var a, ok = next(it)
			var b, ok2 = next(it)
			var marker = 1
			print(a, b)
		}
	`)
	inner := namedFn(t, prog, "inner")
	main := namedFn(t, prog, "main")
	body := bodyOf(t, prog, "gen")

	t.Run("plain frames", func(t *testing.T) {
		inspectAt(t, prog, inner, scopeStart(t, inner, "marker"), 1, func(m *vm.VM) {
			// inner has neither; outer has two defers, and the user's try, which has
			// two clauses and counts once, and the one of the for loop.
			assert.Equal(t, []string{"inner", "outer", "main", "$main"}, frameNames(hookCoroutine(m)))
			in := mustInfo(hookFrame(m, 0))
			assert.Equal(t, 0, in.TryDepth)
			assert.Equal(t, 0, in.PendingDefers)
			out := mustInfo(hookFrame(m, 1))
			assert.Equal(t, 2, out.TryDepth)
			assert.Equal(t, 2, out.PendingDefers)
		})
	})

	t.Run("a running generator and a suspended one", func(t *testing.T) {
		// Running: stopped at the second yield, inside the inner try, with the
		// frame's own lists.
		yields := opIPsOf(body, vm.OpIterYield)
		require.Len(t, yields, 2)
		inspectAt(t, prog, body, yields[1], 1, func(m *vm.VM) {
			in := mustInfo(hookFrame(m, 0))
			assert.NotNil(t, in.Iter)
			assert.Equal(t, 2, in.TryDepth, "both try blocks")
			assert.Equal(t, 1, in.PendingDefers)
			// Its saved state is stale while it runs: the iterator does not report it.
			assert.Zero(t, in.Iter.DebugInfo().PendingDefers)
		})

		// Suspended at the second yield: the same, from the iterator.
		inspectAt(t, prog, main, scopeStart(t, main, "marker"), 1, func(m *vm.VM) {
			it := localValue(hookFrame(m, 0), "it").(*vm.ILIterator)
			assert.Equal(t, 1, it.DebugInfo().PendingDefers)
			fr, err := it.DebugFrame()
			if assert.NoError(t, err) {
				info := mustInfo(fr)
				assert.Equal(t, 2, info.TryDepth)
				assert.Equal(t, 1, info.PendingDefers)
			}
		})
	})
}

// An error that is raised in the prologue of a function: the call stack is too deep
// to push another frame. The frame is on top and has run nothing, so its bp is
// stale, and the API reports where it would be.
func TestInspectInOnErrorFromAPrologue(t *testing.T) {
	prog := compileProbe(t, `
		func f(n) {
			return f(n + 1) + 1
		}
		func main() {
			f(0)
		}
	`)
	f := namedFn(t, prog, "f")

	var raised int
	d := &recordingDebugger{}
	d.onError = func(m *vm.VM, err *vm.RuntimeError) {
		runInspection(t, m, func(m *vm.VM) {
			raised++
			co := hookCoroutine(m)
			// maxCallDepth frames of f and the frame that cannot be set up, over main
			// and $main.
			n := co.NumFrames()
			assert.Greater(t, n, 10000)

			top := hookFrame(m, 0)
			info := mustInfo(top)
			assert.Same(t, f, info.Fn)
			assert.Equal(t, 0, info.IP, "the failing instruction is OpInitCallFrame")
			assert.Equal(t, 1, info.NArg)
			assert.Equal(t, 1, info.ArgSlots)
			assert.Equal(t, 0, info.NLocals)
			assert.Equal(t, info.SP, info.BP)
			assert.Equal(t, fmt.Sprint(n-2-1), show(mustSlot(top, vm.SlotArg, 0)), "f(n + 1), n frames down")

			below := mustInfo(hookFrame(m, 1))
			assert.Equal(t, info.BP-info.ArgSlots, below.SP)

			// Every frame that has been set up is as usual: a frame in the middle of the
			// stack, and the one at the bottom.
			mid := hookFrame(m, 5000)
			assert.Equal(t, fmt.Sprint(n-2-5000-1), show(paramValue(mid, "n")))
			bottom := hookFrame(m, n-1)
			assert.Equal(t, "$main", frameName(mustInfo(bottom)))
			assert.Equal(t, 0, mustInfo(bottom).BP)
		})
	}
	run := runProbe(prog, d, nil)
	require.ErrorIs(t, run.err, vm.ErrStackOverflow)
	require.Equal(t, 1, raised)
}

// checkEveryFrame inspects every frame of every coroutine, from the hook that has
// the world stopped, and reports what is inconsistent. It runs at each instruction
// of the programs of TestInspectAtEveryInstruction, which is every moment a
// frame can be in: before its first instruction, between OpInitCallFrame and the
// end of the prologue, in a catch block, after a yield, inside a generator at its first
// instruction when it has no stack yet.
func checkEveryFrame(t *testing.T, m *vm.VM, where string) {
	t.Helper()

	cur := hookCoroutine(m)
	all := m.DebugCoroutines()
	assert.NotEmpty(t, all, where)
	foundCurrent := false
	for _, co := range all {
		if co.ID() == cur.ID() {
			foundCurrent = true
		}
		n := co.NumFrames()
		assert.Equal(t, n, co.Info().NumFrames, where)
		assert.Len(t, co.Frames(), n, where)

		var above *vm.DebugFrameInfo
		for i := 0; i < n; i++ {
			fr := mustFrame(co, i)
			info, err := fr.Info()
			if !assert.NoError(t, err, "%s: coroutine %d frame %d", where, co.ID(), i) {
				return
			}
			slots, err := fr.Slots()
			if !assert.NoError(t, err, "%s: coroutine %d frame %d", where, co.ID(), i) {
				return
			}
			label := fmt.Sprintf("%s: coroutine %d frame %d (%s)", where, co.ID(), i, frameName(info))

			// The region is what the registers say, in kinds, in order.
			assert.Len(t, slots, info.SP-(info.BP-info.ArgSlots), label)
			assert.GreaterOrEqual(t, info.SP, info.BP+info.NLocals, label)
			assert.Equal(t, i, info.Index, label)
			if info.Fn != nil {
				assert.Nil(t, info.Native, label)
				assert.GreaterOrEqual(t, info.IP, 0, label)
				assert.Less(t, info.IP, len(info.Fn.Instrs()), label)
			} else {
				assert.NotNil(t, info.Native, label)
				assert.Equal(t, -1, info.IP, label)
				assert.Zero(t, info.NLocals, label)
			}
			var arg, local, tmp int
			for _, s := range slots {
				switch s.Kind {
				case vm.SlotArg:
					assert.Equal(t, arg, s.Index, label)
					arg++
				case vm.SlotLocal:
					assert.Equal(t, local, s.Index, label)
					local++
				case vm.SlotTemp:
					assert.Equal(t, tmp, s.Index, label)
					tmp++
				}
			}
			assert.Equal(t, info.ArgSlots, arg, label)
			assert.Equal(t, info.NLocals, local, label)
			assert.Equal(t, info.SP-(info.BP+info.NLocals), tmp, label)

			// The frame below ends where the frame above begins, unless the frame above
			// is the body of a generator, which is on another stack.
			if above != nil && above.Iter == nil {
				assert.Equal(t, above.BP-above.ArgSlots, info.SP, label+": the end of its region")
			}
			if above != nil && above.Iter != nil {
				assert.LessOrEqual(t, info.SP, 1<<20, label)
			}
			infoCopy := info
			above = &infoCopy
		}
	}
	assert.True(t, foundCurrent, "%s: the current coroutine is not listed", where)

	// The running coroutine, against the stack trace the VM builds on its own.
	stack := m.GetStackInfo()
	if assert.Len(t, stack, cur.NumFrames(), where) {
		for i, fi := range stack {
			info, err := mustFrame(cur, i).Info()
			assert.NoError(t, err)
			assert.Equal(t, fi.Func, frameFuncName(info), "%s: function of frame %d", where, i)
		}
	}

	// The top frame is where DebugCurrent says, when it is a Bag3l frame.
	fn, ip := m.DebugCurrent()
	top := mustInfo(mustFrame(cur, 0))
	assert.Same(t, fn, top.Fn, where)
	if fn != nil {
		assert.Equal(t, ip, top.IP, where)
	}
}

// frameFuncName is the name that a stack trace gives the frame: the function's, or the
// Go function's for a native one.
func frameFuncName(info vm.DebugFrameInfo) string {
	if info.Fn != nil {
		return info.Fn.NameForTest()
	}
	return nativeName(info)
}

// At every instruction of programs that cover the ways a frame is built, stopped
// by OnTrap before the instruction, every frame of every coroutine can be listed
// and its regions fit together: the arguments, the locals and the temporaries are
// what the registers say, each frame ends where the one above it begins, and the
// frames and the functions are those of the VM's own stack trace.
func TestInspectAtEveryInstruction(t *testing.T) {
	for _, tc := range []struct {
		name string
		code string
		want string
	}{
		{"three deep", threeDeepProgram, "223"},
		{"lifted variables", liftedProgram, "22"},
		{"arguments", `
			func f(a) { return a }
			func g(a, b, c) { return c }
			func main() {
				print(f(1, 2, 3))
				print(g(7))
			}
		`, "1\n<nil>"},
		{"generators", `
			func inner(n) {
				var k = 0
				while k < n {
					yield k
					k = k + 1
				}
			}
			func outer(n) {
				var o = 7
				for v in inner(n) {
					yield v + o
				}
			}
			func consume() {
				var total = 0
				for v in outer(3) {
					total = total + v
				}
				var it = inner(2)
				var a = it()
				var b = it()
				return total + a + b
			}
			func main() { print(consume()) }
		`, "25"},
		{"native callbacks", `
			func consume(xs) {
				var total = 0
				for v in map(map(xs, func(x) { return x * 2 }), func(y) { return y + 1 }) {
					total = total + v
				}
				return total
			}
			func main() { print(consume([1, 2, 3])) }
		`, "15"},
		{"generators and natives", `
			func gen(n) {
				var i = 0
				while i < n {
					yield i
					i = i + 1
				}
			}
			func main() {
				var s = 0
				for v in map(gen(3), func(x) { return x + 10 }) {
					s = s + v
				}
				print(s)
			}
		`, "33"},
		{"try, catch, defer and recursion", `
			func rec(n) {
				var l = n
				if n > 0 {
					return rec(n - 1) + 1
				}
				return 0
			}
			func thrower() {
				defer print("deferred")
				try {
					throw "boom"
				} catch e {
					print("caught", e.message)
				}
			}
			func main() {
				print(rec(4))
				thrower()
				for x in [1, 2] {
					print(x)
				}
			}
		`, "4\ncaught boom\ndeferred\n1\n2"},
		{"coroutines", `
			import "co"
			func child(tag) {
				var local = tag
				print(local)
			}
			func main() {
				co.start(func() { child("a") })
				co.start(func() { child("b") })
				print("main")
			}
		`, "a\nb\nmain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := compileOrFail(t, tc.code)

			var traps int
			d := &recordingDebugger{}
			d.onTrap = func(m *vm.VM, n int64) {
				traps++
				fn, ip := m.DebugCurrent()
				where := fmt.Sprintf("trap %d at %s", n, siteName(fn, ip))
				runInspection(t, m, func(m *vm.VM) { checkEveryFrame(t, m, where) })
			}
			res := execute(prog, d, true)
			require.NoError(t, res.err)
			require.Equal(t, tc.want, res.out)
			require.Greater(t, traps, 10)
		})
	}
}

// The body of a generator that has not run an instruction has no operand stack
// yet: it is allocated by the first instruction, sized to what the frame needs. A
// stop there lists no slots, and the frames below it, which are on the host's
// stack, are as readable as ever.
func TestInspectGeneratorBodyBeforeItsFirstInstruction(t *testing.T) {
	prog := compileOrFail(t, `
		func gen(n) {
			var i = 0
			yield n + i
		}
		func consume() {
			var first = 100
			for v in gen(5) {
				first = first + v
			}
			return first
		}
		func main() {
			print(consume())
		}
	`)
	body := bodyOf(t, prog, "gen")

	res := inspectAt(t, prog, body, 0, 1, func(m *vm.VM) {
		co := hookCoroutine(m)
		assert.Equal(t, []string{"$anon", "[global._next]", "consume", "main", "$main"}, frameNames(co))

		top := hookFrame(m, 0)
		info := mustInfo(top)
		assert.Equal(t, 0, info.IP)
		assert.NotNil(t, info.Iter)
		assert.Equal(t, vm.ILIteratorRunning, info.Iter.DebugInfo().State)
		assert.Equal(t, 0, info.BP)
		assert.Equal(t, 0, info.SP)
		assert.Equal(t, 0, info.NLocals, "the frame is not set up")
		assert.Empty(t, mustSlots(top))
		_, err := top.Slot(vm.SlotLocal, 0)
		assert.ErrorIs(t, err, vm.ErrNoSuchSlot)

		// Below it, as usual.
		cons := hookFrame(m, 2)
		assert.Equal(t, "100", show(localValue(cons, "first")))
		assert.Same(t, info.Iter, iteratorLocalOf(cons))
	})
	require.NoError(t, res.err)
	require.Equal(t, "105", res.out)
}

// The captures of a closure's frame are the boxes of the variables it shares with
// the frames that own them: the same cells, which a read or a write through either
// sees. The list is a copy, and the boxes stay good.
func TestInspectCaptures(t *testing.T) {
	prog := compileOrFail(t, `
		func f(p) {
			var x = 1
			var y = 2
			var get = func() { return x + p }
			return get() + y
		}
		func main() {
			print(f(10))
		}
	`)
	f := namedFn(t, prog, "f")
	get := fnWhere(t, mainFns(prog), "the closure of f", func(info vm.FnDebugInfo) bool {
		return info.Kind == vm.FnKindClosure && info.Parent == f
	})
	x := localNamed(f, "x")
	require.True(t, x.Lifted)
	require.False(t, localNamed(f, "y").Lifted, "y is not used by the closure")
	p := paramNamed(f, "p")
	require.True(t, p.Lifted)

	// The closure's first instruction: it has not loaded x or p yet.
	res := inspectAt(t, prog, get, 1, 1, func(m *vm.VM) {
		assert.Equal(t, []string{"$anon", "f", "main", "$main"}, frameNames(hookCoroutine(m)))
		fr := hookFrame(m, 0)
		info := mustInfo(fr)
		assert.Equal(t, 2, info.NCaptures)
		assert.Equal(t, 0, info.NArg)

		// By name, from the debug table of the closure.
		xCap := captureNamed(get, "x").Index
		pCap := captureNamed(get, "p").Index
		assert.Equal(t, "1", show(mustVar(fr, vm.OriginCapture, xCap)))
		got, err := fr.Capture(pCap)
		assert.NoError(t, err)
		assert.Equal(t, "10", show(got))

		// The list is a copy of the boxes.
		caps, err := fr.Captures()
		if !assert.NoError(t, err) || !assert.Len(t, caps, 2) {
			return
		}
		v, err := caps[xCap].DebugGet()
		assert.NoError(t, err)
		assert.Equal(t, "1", show(v))

		// They are the cells the frame of f holds in its slots, for its lifted
		// variables: the same box, not a copy of the value.
		owner := hookFrame(m, 1)
		xBox := mustSlot(owner, vm.SlotLocal, x.Slot).(vm.ValueRef)
		pBox := mustSlot(owner, vm.SlotArg, p.Index).(vm.ValueRef)
		assert.Same(t, xBox.Ref, caps[xCap].Ref)
		assert.Same(t, pBox.Ref, caps[pCap].Ref)

		// A write through the box in the list is what both frames read.
		assert.NoError(t, caps[xCap].DebugSet(vm.NewInt(5)))
		assert.Equal(t, "5", show(mustVar(fr, vm.OriginCapture, xCap)))
		assert.Equal(t, "5", show(mustVar(owner, vm.OriginLocal, x.Slot)))

		// And one through the frame is what the list's box holds.
		assert.NoError(t, fr.SetCapture(pCap, vm.NewInt(20)))
		v, err = caps[pCap].DebugGet()
		assert.NoError(t, err)
		assert.Equal(t, "20", show(v))
	})
	require.NoError(t, res.err)
	require.Equal(t, "27", res.out, "x + p + y = 5 + 20 + 2")
}
