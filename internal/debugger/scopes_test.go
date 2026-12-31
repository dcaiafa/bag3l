package debugger_test

import (
	"strconv"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The Locals scope at stops inside nested blocks: a local that is not declared yet
// is absent, the innermost of two that share a name is the one shown, a local of a
// sibling block that has ended is absent, and a local that hides a parameter takes
// its place.
func TestScopesLocalsInNestedBlocks(t *testing.T) {
	src := `
import "dbg"

func probe(p, q) {
	var early = 1
	dbg.pause()
	dbg.tick()
	var later = early + 1
	if true {
		var inner = 10
		var early = 100
		if true {
			var deep = 1000
			dbg.pause()
			dbg.tick()
		}
		dbg.pause()
		dbg.tick()
	}
	if true {
		var sibling = 5
		dbg.pause()
		dbg.tick()
	}
	var p = "shadow"
	dbg.pause()
	dbg.tick()
}

func main() {
	probe(1, 2)
}
`
	env := varsStart(t, src)

	// Before "later" is declared: the parameters and "early".
	locals := env.locals()
	require.Equal(t, []string{"p", "q", "early"}, varsNames(locals))
	require.Equal(t, map[string]string{"p": "1", "q": "2", "early": "1"}, varsValues(locals))
	require.Equal(t, debugger.KindParam, varsFind(t, locals, "p").Kind)
	require.Equal(t, debugger.KindLocal, varsFind(t, locals, "early").Kind)

	// Two blocks deep: the "early" of the inner block hides the one of the function,
	// and shows once, in the place of the inner one.
	env.resume()
	locals = env.locals()
	require.Equal(t, []string{"p", "q", "later", "inner", "early", "deep"}, varsNames(locals))
	require.Equal(t, map[string]string{
		"p": "1", "q": "2", "later": "2", "inner": "10", "early": "100", "deep": "1000",
	}, varsValues(locals))

	// "deep" is gone when its block ends; "early" is still the inner one.
	env.resume()
	locals = env.locals()
	require.Equal(t, []string{"p", "q", "later", "inner", "early"}, varsNames(locals))
	require.Equal(t, "100", varsFind(t, locals, "early").Value)

	// The first block ended, and a sibling began: "inner" and the inner "early" are
	// gone, and "early" is the function's again.
	env.resume()
	locals = env.locals()
	require.Equal(t, []string{"p", "q", "early", "later", "sibling"}, varsNames(locals))
	require.Equal(t, "1", varsFind(t, locals, "early").Value)

	// A local with the name of a parameter takes its place: the parameter is gone
	// from the scope, and the variable of that name is the local.
	env.resume()
	locals = env.locals()
	require.Equal(t, []string{"q", "early", "later", "p"}, varsNames(locals))
	p := varsFind(t, locals, "p")
	require.Equal(t, `"shadow"`, p.Value)
	require.Equal(t, debugger.KindLocal, p.Kind)
	require.Equal(t, "p", p.EvaluateName)

	env.finish()
}

// A scope is the instructions from after the declaration to the end of the block:
// the instruction right after the block is outside it, and the return the compiler
// adds at the end of a function is inside the function's own block.
func TestScopesAtTheEndOfABlock(t *testing.T) {
	src := `
import "dbg"

func blocks() {
	var outer = 1
	if true {
		var inner = 2
		dbg.pause()
	}
	dbg.tick()
}

func epilogue() {
	var last = 3
	dbg.pause()
}

func main() {
	blocks()
	epilogue()
}
`
	env := varsStart(t, src)

	// The pause ends the block of "inner", so the stop is at the first instruction
	// after it, which "inner" does not cover.
	require.Equal(t, "blocks", env.top().Name)
	require.Equal(t, []string{"outer"}, varsNames(env.locals()))

	// The pause ends the function: the stop is at its return, which the function's
	// own locals still cover.
	env.resume()
	require.Equal(t, "epilogue", env.top().Name)
	require.Equal(t, map[string]string{"last": "3"}, varsValues(env.locals()))
	env.finish()
}

// The frames below the innermost are at their call instruction: the locals that
// are shown are the ones in scope there, and a local whose declaration contains the
// call is not.
func TestScopesLocalsOfFramesBelow(t *testing.T) {
	src := `
import "dbg"

func inner() {
	dbg.pause()
	dbg.tick()
	return 7
}

func outer(a) {
	var before = a + 1
	var during = inner()
	var after = during + 1
	return after
}

func main() {
	outer(1)
}
`
	env := varsStart(t, src)
	frames := env.frames()
	require.Equal(t, []string{"inner", "outer", "main", "<program>"}, varsFrameNames(frames))

	// "during" is being initialized by the call: it is not in scope yet, nor is
	// "after".
	locals := env.vars(frames[1], debugger.ScopeLocals)
	require.Equal(t, []string{"a", "before"}, varsNames(locals))
	require.Empty(t, env.vars(frames[0], debugger.ScopeLocals))
	require.Empty(t, env.vars(frames[2], debugger.ScopeLocals))
	env.finish()
}

// A frame whose parameters were passed fewer arguments than it declares has them as
// nil, and more arguments than it declares are the extra arguments, args[N], by the
// index of the argument.
func TestScopesExtraArguments(t *testing.T) {
	src := `
import "dbg"

func extra(a) {
	var local = 5
	dbg.pause()
	dbg.tick()
}

func few(a, b, c) {
	dbg.pause()
	dbg.tick()
}

func main() {
	extra("first", "second", 3, nil)
	few(1)
}
`
	env := varsStart(t, src)
	locals := env.locals()
	require.Equal(t, []string{"a", "args[1]", "args[2]", "args[3]", "local"}, varsNames(locals))
	require.Equal(t, map[string]string{
		"a": `"first"`, "args[1]": `"second"`, "args[2]": "3", "args[3]": "nil", "local": "5",
	}, varsValues(locals))
	extra := varsFind(t, locals, "args[2]")
	require.Equal(t, debugger.KindExtraArg, extra.Kind)
	require.Empty(t, extra.EvaluateName, "args() reads the arguments of the function that calls it")
	require.False(t, extra.ReadOnly)

	// The registers say how many arguments there are.
	registers := varsValues(env.vars(env.top(), debugger.ScopeRegisters))
	require.Equal(t, "4", registers["nArg"])
	require.Equal(t, "4", registers["argSlots"])

	env.resume()
	locals = env.locals()
	require.Equal(t, []string{"a", "b", "c"}, varsNames(locals))
	require.Equal(t, map[string]string{"a": "1", "b": "nil", "c": "nil"}, varsValues(locals))
	env.finish()
}

// The Captures scope lists what a closure captured, by name, with the values the
// variables have, and the closure's own parameters are in Locals.
func TestScopesCaptures(t *testing.T) {
	src := `
import "dbg"

func outer(base) {
	var count = 100
	var unused = 0
	var fn = func(step) {
		dbg.pause()
		dbg.tick()
		return base + count + step
	}
	count = 101
	return fn(5)
}

func nested(v) {
	return func() {
		return func() {
			dbg.pause()
			dbg.tick()
			return v
		}
	}
}

func main() {
	outer(1)
	nested("deep")()()
}
`
	env := varsStart(t, src)
	frame := env.top()
	require.Equal(t, "<lambda>", frame.Name)
	require.Equal(t, map[string]string{"step": "5"}, varsValues(env.locals()))

	captures := env.vars(frame, debugger.ScopeCaptures)
	require.Equal(t, []string{"base", "count"}, varsNames(captures))
	require.Equal(t, map[string]string{"base": "1", "count": "101"}, varsValues(captures),
		"the value the variable has now, not the one it had when the closure was made")
	for _, c := range captures {
		require.Equal(t, debugger.KindCapture, c.Kind)
		require.Equal(t, c.Name, c.EvaluateName)
		require.False(t, c.ReadOnly)
	}

	// The function that made the closure has the variables as its own, and the
	// ones that the closure does not use are not captured.
	outer := env.frames()[1]
	require.Equal(t, "outer", outer.Name)
	require.Equal(t, []string{"base", "count", "unused", "fn"}, varsNames(env.vars(outer, debugger.ScopeLocals)))
	require.Empty(t, env.vars(outer, debugger.ScopeCaptures))

	// A closure inside a closure captures through the one around it.
	env.resume()
	require.Equal(t, "<lambda>", env.top().Name)
	captures = env.vars(env.top(), debugger.ScopeCaptures)
	require.Equal(t, map[string]string{"v": `"deep"`}, varsValues(captures))
	require.Empty(t, env.locals())
	env.finish()
}

// A capture is not named by an expression where a variable of the frame has its
// name: the capture is still listed, with the value it has.
func TestScopesCaptureHiddenByALocal(t *testing.T) {
	src := `
import "dbg"

func outer() {
	var x = "outer"
	var fn = func() {
		var seen = x
		if true {
			var x = "inner"
			dbg.pause()
			dbg.tick()
		}
		return seen
	}
	return fn()
}

func main() {
	outer()
}
`
	env := varsStart(t, src)
	locals := env.locals()
	require.Equal(t, []string{"seen", "x"}, varsNames(locals))
	require.Equal(t, `"inner"`, varsFind(t, locals, "x").Value)
	require.Equal(t, "x", varsFind(t, locals, "x").EvaluateName)

	captures := env.vars(env.top(), debugger.ScopeCaptures)
	require.Equal(t, []string{"x"}, varsNames(captures))
	require.Equal(t, `"outer"`, captures[0].Value)
	require.Empty(t, captures[0].EvaluateName, "x means the local here")
	env.finish()
}

// The Globals scope lists the named globals of the package of the frame, in the
// order of their indices, with their values; a global is not named by an
// expression where a variable of the frame has the same name.
func TestScopesGlobals(t *testing.T) {
	src := `
import "dbg"

var alpha = 1
var beta = [1, 2]
var gamma = "three"

func shadows(beta) {
	dbg.pause()
	dbg.tick()
}

func main() {
	shadows("param")
}
`
	env := varsStart(t, src)
	globals := env.vars(env.top(), debugger.ScopeGlobals)
	require.Equal(t, []string{"alpha", "beta", "gamma"}, varsNames(globals))
	require.Equal(t, map[string]string{
		"alpha": "1", "beta": "list(2) [1, 2]", "gamma": `"three"`,
	}, varsValues(globals))
	for _, g := range globals {
		require.Equal(t, debugger.KindGlobal, g.Kind)
	}
	require.Equal(t, "alpha", varsFind(t, globals, "alpha").EvaluateName)
	require.Empty(t, varsFind(t, globals, "beta").EvaluateName, "the parameter beta hides the global")
	require.Equal(t, "gamma", varsFind(t, globals, "gamma").EvaluateName)

	// The scope has the count of the globals, and so has the frame below.
	require.Equal(t, 3, env.scope(env.top(), debugger.ScopeGlobals).NamedCount)
	frames := env.frames()
	require.Equal(t, 3, len(env.vars(frames[1], debugger.ScopeGlobals)))
	require.Equal(t, "beta", varsFind(t, env.vars(frames[1], debugger.ScopeGlobals), "beta").EvaluateName)
	env.finish()
}

// The IL Stack lists every slot from bp-argSlots to sp, the highest first, each
// with its role and name, raw: a lifted variable's slot is shown as a box. The
// Registers are those of the inspection API.
func TestScopesILStackAndRegisters(t *testing.T) {
	src := `
import "dbg"

func probe(arg0, arg1) {
	var plain = 10
	var lifted = 20
	var closure = func() { return lifted + arg1 }
	var xs = [plain, lifted]
	dbg.pause()
	dbg.tick()
	return closure()
}

func main() {
	probe("a", 2)
}
`
	env := varsStart(t, src)
	for _, frame := range env.frames() {
		il := env.vars(frame, debugger.ScopeILStack)
		sc := env.scope(frame, debugger.ScopeILStack)
		require.True(t, sc.Expensive)
		require.Equal(t, len(il), sc.NamedCount)

		// What the inspection API says of the frame, independently.
		var info vm.DebugFrameInfo
		var slots []vm.DebugSlot
		require.NoError(t, env.e.WhileStopped(func(debugger.StopInfo) {
			co, ok := env.s.VM().DebugCurrentCoroutine()
			require.True(t, ok)
			df, err := co.Frame(frame.Index)
			require.NoError(t, err)
			info, err = df.Info()
			require.NoError(t, err)
			slots, err = df.Slots()
			require.NoError(t, err)
		}))
		require.Len(t, slots, info.SP-(info.BP-info.ArgSlots))
		require.Len(t, il, len(slots))

		for i, entry := range il {
			// The highest slot first.
			r := len(slots) - 1 - i
			slot := slots[r]
			require.Equal(t, debugger.KindSlot, entry.Kind)
			require.Equal(t, entryValueOf(slot.Value), entry.Value, "slot %d of %s", r, frame.Name)
			require.Equal(t, slot.Kind.String()+" "+debugger.TypeName(slot.Value), entry.Type)
			require.Contains(t, entry.Name, strconv.Itoa(r)+" "+slot.Kind.String())
			require.Empty(t, entry.EvaluateName)
		}
	}

	// The names of the slots of probe: the arguments by parameter, the locals by
	// the debug table, and the compiler's temporaries by number.
	il := env.vars(env.top(), debugger.ScopeILStack)
	names := varsNames(il)
	require.Contains(t, names, "0 arg arg0")
	require.Contains(t, names, "1 arg arg1")
	require.Contains(t, names, "2 local plain")
	require.Contains(t, names, "3 local lifted")
	require.Contains(t, names, "4 local closure")
	require.Contains(t, names, "5 local $local3", "the builder of the list literal has no name")
	require.Contains(t, names, "6 local xs")

	// The lifted variable's slot is a box, with its content as its one child, and
	// so is the argument that the closure captured.
	lifted := varsFind(t, il, "3 local lifted")
	require.Equal(t, "box(20)", lifted.Value)
	require.Equal(t, "local &Int", lifted.Type)
	require.True(t, lifted.ReadOnly, "the raw slot of a box cannot be written")
	require.NotZero(t, lifted.Handle)
	content := env.children(lifted.Handle)
	require.Len(t, content, 1)
	require.Equal(t, "value", content[0].Name)
	require.Equal(t, "20", content[0].Value)
	require.Equal(t, "box(2)", varsFind(t, il, "1 arg arg1").Value)
	require.Equal(t, "local Int", varsFind(t, il, "2 local plain").Type)

	// Registers.
	var info vm.DebugFrameInfo
	var depth int
	require.NoError(t, env.e.WhileStopped(func(debugger.StopInfo) {
		co, _ := env.s.VM().DebugCurrentCoroutine()
		df, _ := co.Frame(0)
		info, _ = df.Info()
		depth = co.NumFrames()
	}))
	regs := env.vars(env.top(), debugger.ScopeRegisters)
	require.True(t, env.scope(env.top(), debugger.ScopeRegisters).Expensive)
	require.Equal(t, []string{"ip", "sp", "bp", "nArg", "argSlots", "nLocals", "tryDepth", "pendingDefers", "callDepth"},
		varsNames(regs))
	require.Equal(t, map[string]string{
		"ip":            strconv.Itoa(info.IP),
		"sp":            strconv.Itoa(info.SP),
		"bp":            strconv.Itoa(info.BP),
		"nArg":          strconv.Itoa(info.NArg),
		"argSlots":      strconv.Itoa(info.ArgSlots),
		"nLocals":       strconv.Itoa(info.NLocals),
		"tryDepth":      strconv.Itoa(info.TryDepth),
		"pendingDefers": strconv.Itoa(info.PendingDefers),
		"callDepth":     strconv.Itoa(depth),
	}, varsValues(regs))
	for _, r := range regs {
		require.Equal(t, debugger.KindRegister, r.Kind)
		require.True(t, r.ReadOnly)
		require.Equal(t, "Int", r.Type)
		require.Zero(t, r.Handle)
	}
	env.finish()
}

// entryValueOf is the summary that an IL stack entry should have for the raw content
// of its slot: a box shows as box(content).
func entryValueOf(raw vm.Value) string {
	box, ok := raw.(vm.ValueRef)
	if ok {
		return "box(" + debugger.Summary(*box.Ref, debugger.ValueFormat{}) + ")"
	}
	return debugger.Summary(raw, debugger.ValueFormat{})
}

// A native frame has one scope, Arguments, with the arguments of the call as the
// native function sees them.
func TestScopesNativeFrameArguments(t *testing.T) {
	src := `
import "dbg"

func main() {
	var xs = [1, 2]
	dbg.block(xs, "two", 3, nil)
}
`
	env := varsLaunch(t, src)
	env.pauseWhenBlocked(1)
	frames := env.frames()
	require.Equal(t, "dbg.block", frames[0].Name)

	scopes, err := env.e.Scopes(frames[0].ID)
	require.NoError(t, err)
	require.Len(t, scopes, 1)
	require.Equal(t, "Arguments", scopes[0].Name)
	require.Equal(t, debugger.ScopeArguments, scopes[0].Kind)
	require.Equal(t, 4, scopes[0].NamedCount)
	require.NotZero(t, scopes[0].Handle)
	require.False(t, scopes[0].Expensive)

	args := env.children(scopes[0].Handle)
	require.Equal(t, []string{"arg0", "arg1", "arg2", "arg3"}, varsNames(args))
	require.Equal(t, []string{"list(2) [1, 2]", `"two"`, "3", "nil"},
		[]string{args[0].Value, args[1].Value, args[2].Value, args[3].Value})
	for _, a := range args {
		require.Equal(t, debugger.KindNativeArg, a.Kind)
		require.Empty(t, a.EvaluateName)
		require.False(t, a.ReadOnly)
	}
	require.NotZero(t, args[0].Handle, "the list can be expanded")

	// The Bag3l frame below has the five scopes, and the native one only this.
	scopes, err = env.e.Scopes(frames[1].ID)
	require.NoError(t, err)
	var kinds []debugger.ScopeKind
	for _, sc := range scopes {
		kinds = append(kinds, sc.Kind)
	}
	require.Equal(t, []debugger.ScopeKind{
		debugger.ScopeLocals, debugger.ScopeCaptures, debugger.ScopeGlobals,
		debugger.ScopeILStack, debugger.ScopeRegisters,
	}, kinds)
	require.Equal(t, []string{"Locals", "Captures", "Globals", "IL Stack", "Registers"},
		[]string{scopes[0].Name, scopes[1].Name, scopes[2].Name, scopes[3].Name, scopes[4].Name})
	require.Equal(t, 1, scopes[0].NamedCount)
	for _, sc := range scopes {
		require.NotZero(t, sc.Handle, "even an empty scope has a reference")
		require.Zero(t, sc.IndexedCount)
		require.Equal(t, sc.Kind == debugger.ScopeILStack || sc.Kind == debugger.ScopeRegisters, sc.Expensive)
	}

	env.s.Unblock()
	env.finish()
}

// The body of a generator is a frame that shows the generator's parameters and the
// body's locals as the locals of the function the user wrote; the thunk of a defer
// shows what it captured as the variables of the function with the defer, and the
// thunk of a defer in a generator, which captures through two wrappers, does too.
func TestScopesWrapperFrames(t *testing.T) {
	src := `
import "dbg"

func gen(a, b) {
	var i = 0
	defer dbg.pause(a, i)
	while i < 2 {
		dbg.pause()
		dbg.tick()
		yield i + a
		i++
	}
}

func main() {
	for v in gen(10, 20) {
		print(v)
	}
}
`
	env := varsStart(t, src)

	// The first resume of the body: its frame is "gen (iterator)", below it the
	// native $next, main and $main.
	frames := env.frames()
	require.Equal(t, []string{"gen (iterator)", "$next", "main", "<program>"}, varsFrameNames(frames))
	body := frames[0]

	// The parameter a is captured by the body, and is listed with the locals of the
	// body, first; b is not captured because the body does not use it, and cannot be
	// shown, as the frame of gen is gone.
	locals := env.vars(body, debugger.ScopeLocals)
	require.Equal(t, []string{"a", "i"}, varsNames(locals))
	require.Equal(t, map[string]string{"a": "10", "i": "0"}, varsValues(locals))
	require.Equal(t, debugger.KindParam, varsFind(t, locals, "a").Kind)
	require.Equal(t, debugger.KindLocal, varsFind(t, locals, "i").Kind)
	require.Equal(t, "a", varsFind(t, locals, "a").EvaluateName)
	require.Empty(t, env.vars(body, debugger.ScopeCaptures), "a is not shown twice")
	require.Equal(t, 2, env.scope(body, debugger.ScopeLocals).NamedCount)
	require.Equal(t, 0, env.scope(body, debugger.ScopeCaptures).NamedCount)

	// The frame of main below the generator has its own locals: the loop variable
	// is not in scope while the first value is being produced.
	require.Empty(t, env.vars(frames[2], debugger.ScopeLocals))

	// The second time, the loop variable has the value of the first iteration, and the
	// frame of main shows it.
	env.resume()
	frames = env.frames()
	require.Equal(t, []string{"gen (iterator)", "$next", "main", "<program>"}, varsFrameNames(frames))
	require.Equal(t, map[string]string{"a": "10", "i": "1"}, varsValues(env.vars(frames[0], debugger.ScopeLocals)))
	require.Equal(t, map[string]string{"v": "10"}, varsValues(env.vars(frames[2], debugger.ScopeLocals)))

	// The loop ends and the generator's defer runs: its thunk captured a, which it
	// reaches through the body, and i, a local of the body. They are the thunk's
	// locals, the parameter first, and the body's own frame is below the thunk.
	env.resume()
	frames = env.frames()
	require.Equal(t, []string{"gen (defer)", "gen (iterator)", "$next", "main", "<program>"},
		varsFrameNames(frames))
	thunk := env.vars(frames[0], debugger.ScopeLocals)
	require.Equal(t, []string{"a", "i"}, varsNames(thunk))
	require.Equal(t, map[string]string{"a": "10", "i": "2"}, varsValues(thunk))
	require.Equal(t, debugger.KindParam, varsFind(t, thunk, "a").Kind)
	require.Equal(t, debugger.KindLocal, varsFind(t, thunk, "i").Kind)
	require.Empty(t, env.vars(frames[0], debugger.ScopeCaptures))
	require.Equal(t, map[string]string{"a": "10", "i": "2"}, varsValues(env.vars(frames[1], debugger.ScopeLocals)),
		"the frame of the body, at the end of the function, still has its locals")

	env.finish()
}

// The thunk of a defer in an ordinary function shows the variables it captured as
// the parameters and locals of the function, and the frame of the function below it
// has its own.
func TestScopesDeferThunk(t *testing.T) {
	src := `
import "dbg"

func f(x, y) {
	var z = x + y
	var w = 0
	defer dbg.pause(z, x)
	w = 1
}

func main() {
	f(1, 2)
}
`
	env := varsStart(t, src)
	frames := env.frames()
	require.Equal(t, []string{"f (defer)", "f", "main", "<program>"}, varsFrameNames(frames))

	// The parameter first, then the local, each in the order of its origin.
	thunk := env.vars(frames[0], debugger.ScopeLocals)
	require.Equal(t, []string{"x", "z"}, varsNames(thunk))
	require.Equal(t, map[string]string{"x": "1", "z": "3"}, varsValues(thunk))
	require.Equal(t, debugger.KindParam, varsFind(t, thunk, "x").Kind)
	require.Equal(t, debugger.KindLocal, varsFind(t, thunk, "z").Kind)
	require.Empty(t, env.vars(frames[0], debugger.ScopeCaptures))

	fn := env.vars(frames[1], debugger.ScopeLocals)
	require.Equal(t, []string{"x", "y", "z", "w"}, varsNames(fn))
	require.Equal(t, map[string]string{"x": "1", "y": "2", "z": "3", "w": "1"}, varsValues(fn))
	env.finish()
}

// A capture of a wrapper that is a variable of an enclosing function, and not of the
// function the wrapper is part of, stays in Captures: only the variables of the
// wrapped function are merged into Locals.
func TestScopesWrapperKeepsCapturesOfTheEnclosingFunction(t *testing.T) {
	src := `
import "dbg"

func outer(k) {
	var gen = func(a) {
		dbg.pause()
		dbg.tick()
		yield a + k
	}
	for v in gen(1) {
		print(v)
	}
}

func main() {
	outer(5)
}
`
	env := varsStart(t, src)
	frames := env.frames()
	require.Equal(t, "<lambda> (iterator)", frames[0].Name)

	require.Equal(t, map[string]string{"a": "1"}, varsValues(env.vars(frames[0], debugger.ScopeLocals)))
	captures := env.vars(frames[0], debugger.ScopeCaptures)
	require.Equal(t, []string{"k"}, varsNames(captures))
	require.Equal(t, "5", captures[0].Value)
	require.Equal(t, debugger.KindCapture, captures[0].Kind)
	env.finish()
}

// A frame below a native function that called back, and one of a coroutine that is
// blocked, show their own locals.
func TestScopesFramesBelowNativesAndOfBlockedCoroutines(t *testing.T) {
	src := `
import "co"
import "dbg"

func worker(tag) {
	var mine = tag + "!"
	dbg.block(mine)
}

func main() {
	var before = "main-local"
	co.start(func() { worker("w") })
	do([1], func(x) {
		var inside = x + 1
		dbg.pause()
		dbg.tick()
	})
}
`
	env := varsLaunch(t, src)
	env.s.WaitBlocked(1)
	env.waitStopped()

	frames := env.frames()
	require.Equal(t, []string{"<lambda>", "do", "main", "<program>"}, varsFrameNames(frames))
	require.Equal(t, map[string]string{"x": "1", "inside": "2"}, varsValues(env.vars(frames[0], debugger.ScopeLocals)))
	// "do" is a native frame: it has the arguments it was called with.
	args := env.vars(frames[1], debugger.ScopeArguments)
	require.Equal(t, []string{"arg0", "arg1"}, varsNames(args))
	require.Equal(t, "list(1) [1]", args[0].Value)
	require.Equal(t, "func <lambda> (main.b3:"+strconv.Itoa(varsLine(t, src, "do([1]"))+")", args[1].Value)
	// main is stopped at its call of do, past "before", and the closure that it
	// started is not a local.
	require.Equal(t, map[string]string{"before": `"main-local"`}, varsValues(env.vars(frames[2], debugger.ScopeLocals)))

	// The coroutine that is blocked: native, worker, the lambda that started it.
	other := env.framesOf(2)
	require.Equal(t, []string{"dbg.block", "worker", "<lambda>"}, varsFrameNames(other))
	require.Equal(t, map[string]string{"tag": `"w"`, "mine": `"w!"`},
		varsValues(env.vars(other[1], debugger.ScopeLocals)))
	require.Equal(t, map[string]string{"arg0": `"w!"`}, varsValues(env.vars(other[0], debugger.ScopeArguments)))

	env.s.Unblock()
	env.finish()
}

// A frame that is stopped before the end of its prologue has not set its registers
// up: the Locals scope shows none of its variables, and the IL stack shows the raw
// arguments, which are all it has.
func TestScopesBeforeThePrologueEnds(t *testing.T) {
	src := `
import "dbg"

func target(a, b) {
	var x = a
	dbg.tick()
}

func main() {
	dbg.callp(target, 1, 2, 3)
}
`
	env := varsStart(t, src)
	frames := env.frames()
	require.Equal(t, []string{"target", "dbg.callp", "main", "<program>"}, varsFrameNames(frames))
	require.Equal(t, 0, frames[0].IP, "before the first instruction")

	require.Empty(t, env.vars(frames[0], debugger.ScopeLocals))
	require.Equal(t, 0, env.scope(frames[0], debugger.ScopeLocals).NamedCount)

	il := env.vars(frames[0], debugger.ScopeILStack)
	require.Equal(t, []string{"2 arg", "1 arg b", "0 arg a"}, varsNames(il))
	require.Equal(t, []string{"3", "2", "1"}, []string{il[0].Value, il[1].Value, il[2].Value})

	regs := varsValues(env.vars(frames[0], debugger.ScopeRegisters))
	require.Equal(t, "0", regs["ip"])
	require.Equal(t, "3", regs["nArg"])
	require.Equal(t, "3", regs["argSlots"])
	require.Equal(t, "0", regs["nLocals"])
	require.Equal(t, regs["bp"], regs["sp"], "no locals and no temporaries yet")

	// The frame below is the native function, with its arguments.
	args := varsValues(env.vars(frames[1], debugger.ScopeArguments))
	require.Equal(t, `func target (main.b3:4)`, args["arg0"])
	require.Equal(t, "1", args["arg1"])
	env.finish()
}

// A global is not named by an expression where an import of the file hides it: the
// imports are those of each file, and the same global is named in the files that
// have no import of that name.
func TestScopesGlobalHiddenByAnImportOfTheFile(t *testing.T) {
	mainSrc := `
import "dbg"
import "//dep"

func main() {
	dep.fromA()
	dep.fromB()
}
`
	a := `
import "dbg"
import "str"

func fromA() {
	dbg.pause()
	dbg.tick()
	print(str.split("a b", " "))
}
`
	b := `
import "dbg"

var str = "global str"

func fromB() {
	dbg.pause()
	dbg.tick()
	print(str)
}
`
	env := varsStartFiles(t, map[string]string{dbgtest.MainFile: mainSrc, "dep/a.b3": a, "dep/b.b3": b})

	require.Equal(t, "dep/a.b3", env.top().File)
	str := varsFind(t, env.vars(env.top(), debugger.ScopeGlobals), "str")
	require.Equal(t, `"global str"`, str.Value)
	require.Empty(t, str.EvaluateName, "in this file str is the import")

	env.resume()
	require.Equal(t, "dep/b.b3", env.top().File)
	str = varsFind(t, env.vars(env.top(), debugger.ScopeGlobals), "str")
	require.Equal(t, "str", str.EvaluateName)
	env.finish()
}
