package debugger_test

import (
	"context"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// varsSet assigns a child and fails the test if it is refused.
func (v *varsEnv) set(h debugger.Handle, name string, value vm.Value) debugger.Variable {
	v.t.Helper()
	got, err := v.e.SetChild(h, name, value)
	require.NoError(v.t, err, "setting %s", name)
	require.Equal(v.t, name, got.Name)
	return got
}

// scopeHandle returns the handle of a scope of the innermost frame.
func (v *varsEnv) scopeHandle(kind debugger.ScopeKind) debugger.Handle {
	v.t.Helper()
	return v.scope(v.top(), kind).Handle
}

// Every kind of variable can be assigned, and the program sees the value when it
// runs again: parameters and locals (through the box when they are lifted), extra
// arguments, globals, list elements and map entries.
func TestSetChildOfEveryAssignableKind(t *testing.T) {
	src := `
import "dbg"

var G = 1

func target(p, q) {
	var plain = "plain"
	var lifted = 2
	var viaClosure = func() { return lifted + q }
	var xs = [10, 20, 30]
	var m = {a: 1, ["k k"]: 2, [5]: 3}
	var obj = [0]
	dbg.pause()
	dbg.tick()
	print("p", p, "plain", plain, "lifted", lifted, "q", q, "G", G)
	print("closure", viaClosure(), "extra", args()[2])
	print("xs", xs, "m", m, "obj", obj)
}

func main() {
	target(1, 2, 3)
}
`
	env := varsStart(t, src)
	locals := env.scopeHandle(debugger.ScopeLocals)

	// Parameters, a local, and a lifted local and parameter, which are written through
	// their boxes, so the closure that shares them sees the new values.
	got := env.set(locals, "p", varsInt(100))
	require.Equal(t, "100", got.Value)
	require.Equal(t, "Int", got.Type)
	require.Equal(t, debugger.KindParam, got.Kind)
	require.Equal(t, "p", got.EvaluateName)
	got = env.set(locals, "plain", varsStr("changed"))
	require.Equal(t, `"changed"`, got.Value)
	require.Equal(t, "Str", got.Type)
	env.set(locals, "lifted", varsInt(8))
	env.set(locals, "q", varsInt(20))
	got = env.set(locals, "args[2]", varsStr("extra!"))
	require.Equal(t, `"extra!"`, got.Value)
	require.Equal(t, debugger.KindExtraArg, got.Kind)

	// The scope shows what was written.
	require.Equal(t, "100", env.local("p").Value)
	require.Equal(t, `"changed"`, env.local("plain").Value)
	require.Equal(t, "8", env.local("lifted").Value)
	require.Equal(t, "20", env.local("q").Value)

	// A global.
	got = env.set(env.scopeHandle(debugger.ScopeGlobals), "G", varsInt(77))
	require.Equal(t, "77", got.Value)
	require.Equal(t, debugger.KindGlobal, got.Kind)

	// An element of a list and entries of a map, through their own SetIndex.
	xs := env.local("xs")
	got = env.set(xs.Handle, "[1]", varsInt(99))
	require.Equal(t, "99", got.Value)
	require.Equal(t, debugger.KindElement, got.Kind)
	require.Equal(t, "xs[1]", got.EvaluateName)
	require.Equal(t, "list(3) [10, 99, 30]", env.local("xs").Value)

	m := env.local("m")
	got = env.set(m.Handle, "a", varsStr("new"))
	require.Equal(t, `"new"`, got.Value)
	require.Equal(t, debugger.KindEntry, got.Kind)
	require.Equal(t, "m.a", got.EvaluateName)
	env.set(m.Handle, `["k k"]`, nil)
	env.set(m.Handle, "[5]", varsList(varsInt(1), varsInt(2)))
	require.Equal(t, `map(3) {a: "new", ["k k"]: nil, [5]: list(2)}`, env.local("m").Value)

	// A collection that is assigned has children, and a handle of its own.
	got = env.set(env.scopeHandle(debugger.ScopeLocals), "obj", varsList(varsStr("x"), varsStr("y")))
	require.Equal(t, `list(2) ["x", "y"]`, got.Value)
	require.NotZero(t, got.Handle)
	require.Equal(t, 2, got.IndexedCount)
	require.Equal(t, []string{"[0]", "[1]"}, varsNames(env.children(got.Handle)))

	env.finish()
	require.Equal(t, "p 100 plain changed lifted 8 q 20 G 77\n"+
		"closure 28 extra extra!\n"+
		`xs [10 99 30] m {a: "new", k k: <nil>, [5]: [1 2]} obj [x y]`+"\n", env.s.Output())
}

// A capture is written through its box, which the function that owns the variable
// shares: it sees the value when the closure returns.
func TestSetChildOfACapture(t *testing.T) {
	src := `
import "dbg"

func outer() {
	var count = 100
	var fn = func() {
		dbg.pause()
		dbg.tick()
		return count
	}
	var got = fn()
	print("got", got, "count", count)
}

func main() {
	outer()
}
`
	env := varsStart(t, src)
	captures := env.scopeHandle(debugger.ScopeCaptures)
	got := env.set(captures, "count", varsInt(555))
	require.Equal(t, "555", got.Value)
	require.Equal(t, debugger.KindCapture, got.Kind)
	require.Equal(t, "555", varsFind(t, env.vars(env.top(), debugger.ScopeCaptures), "count").Value)
	// The frame of outer, below, has the same variable.
	require.Equal(t, "555", varsFind(t, env.vars(env.frames()[1], debugger.ScopeLocals), "count").Value)
	env.finish()
	require.Equal(t, "got 555 count 555\n", env.s.Output())
}

// The captures that a generator body or a defer thunk shows as the variables of the
// function it is part of are written through the box that they are.
func TestSetChildOfMergedVariables(t *testing.T) {
	src := `
import "dbg"

func report(x, y) {
	print("report", x, y)
}

func gen(a) {
	var i = 0
	defer report(a, i)
	defer dbg.pause(a, i)
	while i < 2 {
		dbg.pause()
		dbg.tick()
		yield i + a
		i++
	}
}

func main() {
	for v in gen(10) {
		print(v)
	}
}
`
	env := varsStart(t, src)
	require.Equal(t, "gen (iterator)", env.top().Name)
	locals := env.scopeHandle(debugger.ScopeLocals)
	got := env.set(locals, "a", varsInt(100))
	require.Equal(t, "100", got.Value)
	require.Equal(t, debugger.KindParam, got.Kind)
	got = env.set(locals, "i", varsInt(1))
	require.Equal(t, "1", got.Value)
	require.Equal(t, debugger.KindLocal, got.Kind)

	// i was set to 1, so the loop runs once more, and a is 100: the value yielded is
	// 101. The last defer runs first: its thunk reaches the same variables through two
	// wrappers.
	env.resume()
	require.Equal(t, "gen (defer)", env.top().Name)
	thunk := env.scopeHandle(debugger.ScopeLocals)
	require.Equal(t, map[string]string{"a": "100", "i": "2"}, varsValues(env.children(thunk)))
	got = env.set(thunk, "a", varsInt(6))
	require.Equal(t, "6", got.Value)

	// The defer that runs after it, and the function that is part of the same
	// variable, see it.
	env.finish()
	require.Equal(t, "101\nreport 6 2\n", env.s.Output())
}

// A slot of the IL stack is written raw. At the first instruction of a function, the
// arguments are slots that nothing has read yet, so a write is the argument.
func TestSetChildOfILStackSlots(t *testing.T) {
	src := `
import "dbg"

func target(a, b) {
	var captured = b
	var fn = func() { return captured }
	var raw = 5
	dbg.pause()
	dbg.tick()
	print("a", a, "raw", raw, "fn", fn())
}

func main() {
	dbg.callp(target, 1, 2)
}
`
	env := varsStart(t, src)
	// Before the prologue: the arguments, raw.
	require.Equal(t, 0, env.top().IP)
	il := env.scopeHandle(debugger.ScopeILStack)
	got := env.set(il, "0 arg a", varsInt(100))
	require.Equal(t, "100", got.Value)
	require.Equal(t, "arg Int", got.Type)
	require.Equal(t, debugger.KindSlot, got.Kind)
	require.Empty(t, got.EvaluateName)
	require.Equal(t, "100", varsFind(t, env.children(il), "0 arg a").Value)

	// The second stop is the one of the pause in the function.
	env.resume()
	require.Equal(t, "target", env.top().Name)
	il = env.scopeHandle(debugger.ScopeILStack)
	require.Equal(t, "100", env.local("a").Value, "the program has it")

	// A local that is not lifted: its slot.
	slots := env.children(il)
	var raw string
	for _, s := range slots {
		if s.Value == "5" {
			raw = s.Name
		}
	}
	require.Contains(t, raw, "local raw")
	got = env.set(il, raw, varsInt(6))
	require.Equal(t, "6", got.Value)
	require.Equal(t, "6", env.local("raw").Value)

	// A lifted local's slot is a box, and is refused: writing it would cut the variable
	// off from the closure that shares it. The content of the box is written through
	// the box's own child.
	var boxName string
	for _, s := range slots {
		if s.Value == "box(2)" {
			boxName = s.Name
		}
	}
	require.NotEmpty(t, boxName)
	_, err := env.e.SetChild(il, boxName, varsInt(1))
	require.ErrorIs(t, err, vm.ErrSlotIsBox)
	box := varsFind(t, env.children(il), boxName)
	require.True(t, box.ReadOnly)
	got = env.set(box.Handle, "value", varsInt(50))
	require.Equal(t, "50", got.Value)
	require.Equal(t, "50", env.local("captured").Value)

	env.finish()
	require.Equal(t, "a 100 raw 6 fn 50\n", env.s.Output())
}

// The arguments of a native function can be written: the function sees them when it
// reads them after the stop, which is what a debugger that stops before a native
// call is for.
func TestSetChildOfNativeArguments(t *testing.T) {
	src := `
import "dbg"

func main() {
	var v = dbg.echo(1, "second")
	print("echoed", v)
}
`
	release := make(chan struct{})
	entered := make(chan struct{})
	env := varsLaunch(t, src, dbgtest.WithNative("echo", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		close(entered)
		m.Block(func(ctx context.Context) {
			select {
			case <-release:
			case <-ctx.Done():
			}
		})
		// The arguments are read after the stop: they are what the debugger left.
		return []vm.Value{args[0]}, nil
	}))
	<-entered
	require.NoError(t, env.e.Pause())
	stopped := env.waitStopped()
	require.True(t, stopped.Idle)

	frames := env.frames()
	require.Equal(t, "dbg.echo", frames[0].Name)
	args := env.scope(frames[0], debugger.ScopeArguments)
	got := env.set(args.Handle, "arg0", varsStr("changed by the debugger"))
	require.Equal(t, `"changed by the debugger"`, got.Value)
	require.Equal(t, debugger.KindNativeArg, got.Kind)
	require.Equal(t, `"changed by the debugger"`, varsValues(env.children(args.Handle))["arg0"])

	close(release)
	env.finish()
	require.Equal(t, "echoed changed by the debugger\n", env.s.Output())
}

// What cannot be assigned is refused with an error that says why, and nothing
// changes: registers, the captures of a closure that is a value, the fields of an
// error and its stack, the full text of a string, a name the container has no child
// of, and a value that the container's own SetIndex does not take.
func TestSetChildRefusals(t *testing.T) {
	src := `
import "dbg"
import "error"

func raise() {
	throw error.Error("raised", {code: 1})
}

func main() {
	var long = "LONG"
	var xs = [1, 2, 3]
	var m = {a: 1}
	var captured = 1
	var cl = func() { return captured }
	var err = nil
	try { raise() } catch e { err = e }
	dbg.pause()
	dbg.tick()
}
`
	src = strings.Replace(src, "LONG", strings.Repeat("l", 300), 1)
	env := varsStart(t, src)

	refused := func(h debugger.Handle, name string, target error) error {
		t.Helper()
		_, err := env.e.SetChild(h, name, varsInt(1))
		require.ErrorIs(t, err, target, "setting %q", name)
		return err
	}

	// A register is a view of the frame, and cannot be written.
	regs := env.scopeHandle(debugger.ScopeRegisters)
	before := varsValues(env.children(regs))
	refused(regs, "ip", debugger.ErrReadOnly)
	refused(regs, "callDepth", debugger.ErrReadOnly)
	refused(regs, "nosuchregister", debugger.ErrNoSuchChild)
	require.Equal(t, before, varsValues(env.children(regs)))
	require.True(t, varsFind(t, env.children(regs), "ip").ReadOnly)

	// The captures of a closure that is a value, and the fields of an error.
	cl := env.local("cl")
	refused(cl.Handle, "captured", debugger.ErrReadOnly)
	refused(cl.Handle, "nosuchcapture", debugger.ErrNoSuchChild)
	require.Equal(t, "1", env.child(cl, "captured").Value)

	errVar := env.local("err")
	for _, field := range []string{"message", "data", "stack"} {
		refused(errVar.Handle, field, debugger.ErrReadOnly)
	}
	refused(errVar.Handle, "error", debugger.ErrNoSuchChild)
	refused(errVar.Handle, "type", debugger.ErrNoSuchChild)
	refused(errVar.Handle, "nosuchfield", debugger.ErrNoSuchChild)
	stack := env.child(errVar, "stack")
	refused(stack.Handle, "[0]", debugger.ErrReadOnly)
	refused(stack.Handle, "[99]", debugger.ErrNoSuchChild)
	refused(stack.Handle, "first", debugger.ErrNoSuchChild)

	// A string: its full text is read-only, and its elements go to its own SetIndex,
	// which says that strings are immutable.
	long := env.local("long")
	refused(long.Handle, "full", debugger.ErrReadOnly)
	refused(long.Handle, "nosuchchild", debugger.ErrNoSuchChild)
	err := refused(long.Handle, "[0]", debugger.ErrNotAssignable)
	require.ErrorContains(t, err, "cannot modify Str")

	// A list refuses an index that is out of range, with the list's own message, and a
	// name that is not an index is no child.
	xs := env.local("xs")
	err = refused(xs.Handle, "[99]", debugger.ErrNotAssignable)
	require.ErrorContains(t, err, "index 99 is greater than list size 3")
	err = refused(xs.Handle, "[-1]", debugger.ErrNotAssignable)
	require.ErrorContains(t, err, "invalid index -1")
	refused(xs.Handle, "x", debugger.ErrNoSuchChild)
	refused(xs.Handle, "[x]", debugger.ErrNoSuchChild)
	refused(xs.Handle, "[]", debugger.ErrNoSuchChild)
	refused(xs.Handle, "1", debugger.ErrNoSuchChild)
	require.Equal(t, "list(3) [1, 2, 3]", env.local("xs").Value)

	// A map has no entry by that name, and SetChild does not make one.
	m := env.local("m")
	refused(m.Handle, "zzz", debugger.ErrNoSuchChild)
	refused(m.Handle, "[3]", debugger.ErrNoSuchChild)
	require.Equal(t, 1, env.local("m").NamedCount)

	// Each scope refuses a name it does not have, and a name that another scope has.
	for _, kind := range []debugger.ScopeKind{
		debugger.ScopeLocals, debugger.ScopeCaptures, debugger.ScopeGlobals,
		debugger.ScopeILStack, debugger.ScopeRegisters,
	} {
		refused(env.scopeHandle(kind), "nosuchvariable", debugger.ErrNoSuchChild)
	}
	refused(env.scopeHandle(debugger.ScopeGlobals), "xs", debugger.ErrNoSuchChild)
	refused(env.scopeHandle(debugger.ScopeILStack), "xs", debugger.ErrNoSuchChild)
	refused(env.scopeHandle(debugger.ScopeILStack), "99 local xs", debugger.ErrNoSuchChild)
	refused(env.scopeHandle(debugger.ScopeILStack), "0 tmp xs", debugger.ErrNoSuchChild)

	// A frame id is not a variables reference.
	refused(debugger.Handle(env.top().ID), "xs", debugger.ErrInvalidHandle)
	_, err = env.e.Children(debugger.Handle(env.top().ID), 0, 0)
	require.ErrorIs(t, err, debugger.ErrInvalidHandle)
	refused(0, "xs", debugger.ErrInvalidHandle)
	env.finish()
}

// An entry of a map whose key is NaN is refused: a NaN key is not equal to itself, so
// no lookup finds it, and the map's SetIndex would add a second entry instead of
// assigning this one, which would be reported as an assignment that did not happen.
func TestSetChildRefusesAMapEntryWithANaNKey(t *testing.T) {
	src := `
import "dbg"

func main() {
	var inf = 1000000.0
	for i in range(10) { inf = inf * inf }
	var m = {a: 1}
	m[inf - inf] = 2
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	m := env.local("m")
	require.Equal(t, "map(2) {a: 1, [NaN]: 2}", m.Value)

	_, err := env.e.SetChild(m.Handle, "[NaN]", varsInt(5))
	require.ErrorIs(t, err, debugger.ErrNotAssignable)
	require.ErrorContains(t, err, "NaN")

	// The map is as it was: the same two entries, and no third.
	after := env.local("m")
	require.Equal(t, "map(2) {a: 1, [NaN]: 2}", after.Value)
	require.Equal(t, 2, after.NamedCount)
	env.finish()
}
