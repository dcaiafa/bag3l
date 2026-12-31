package debugger_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/stretchr/testify/require"
)

// The tests of the inspection of generators (spec 12.2) stop the program the way those of
// the data view do (varsStart, dbg.pause). Every helper of them is prefixed gen.

// genChild returns the child of the generator variable that has the name.
func genChild(t *testing.T, env *varsEnv, gen debugger.Variable, name string) debugger.Variable {
	t.Helper()
	return env.child(gen, name)
}

// A generator that has not started, one that is suspended, one that ran to its end and
// one that was closed before it (which the VM cannot tell from the first, so both are
// finished) expand to the state, the function, the locals while it is suspended, and the
// defers. The locals are those of its frame at the yield it is suspended at: a yield that
// is the last statement of a block does not hide the variables of the block, a parameter
// the body captures comes first, and a local that is named like one of the children of the
// generator's own is told from it.
func TestGeneratorStates(t *testing.T) {
	src := `
import "dbg"

func gen(a) {
	var state = a * 2
	var n = a
	for i in range(3) {
		var sq = i * i
		yield sq + n + state
	}
}

func main() {
	var fresh = gen(1)
	var live = gen(3)
	next(live)
	var done = gen(5)
	for x in done {
	}
	var closed = gen(7)
	for x in closed {
		break
	}
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	fn := "func gen (main.b3:" + strconv.Itoa(varsLine(t, src, "func gen(a)")) + ")"
	suspended := "suspended at main.b3:" + strconv.Itoa(varsLine(t, src, "yield sq"))

	// Not started: it has no frame yet, so no locals.
	fresh := env.local("fresh")
	require.Equal(t, "iterator (not started)", fresh.Value)
	require.NotZero(t, fresh.Handle)
	kids := env.children(fresh.Handle)
	require.Equal(t, []string{"state", "function", "defers"}, varsNames(kids))
	require.Equal(t, map[string]string{"state": "not started", "function": fn, "defers": "0"}, varsValues(kids))
	require.Equal(t, 3, fresh.NamedCount)
	require.Zero(t, fresh.IndexedCount)
	for _, k := range kids {
		require.True(t, k.ReadOnly, k.Name)
		require.Empty(t, k.EvaluateName, k.Name)
		require.Equal(t, debugger.KindField, k.Kind, k.Name)
	}
	require.Equal(t, "Func", genChild(t, env, fresh, "function").Type)
	require.Equal(t, "Int", genChild(t, env, fresh, "defers").Type)

	// Suspended: the position of the yield, and the locals in scope there, in the order of
	// a frame's Locals scope. None has an evaluate name: no expression of the frame that
	// the generator is a variable of means one.
	live := env.local("live")
	require.Equal(t, "iterator ("+suspended+")", live.Value)
	kids = env.children(live.Handle)
	require.Equal(t, []string{"state", "function", "a", "state (local)", "n", "i", "sq", "defers"}, varsNames(kids))
	require.Equal(t, len(kids), live.NamedCount, "the count that pages are made by is the number of children")
	require.Equal(t, map[string]string{
		"state": suspended, "function": fn, "a": "3", "state (local)": "6", "n": "3", "i": "0", "sq": "0", "defers": "0",
	}, varsValues(kids))
	require.Equal(t, debugger.KindParam, varsFind(t, kids, "a").Kind)
	for _, name := range []string{"state (local)", "n", "i", "sq"} {
		require.Equal(t, debugger.KindLocal, varsFind(t, kids, name).Kind, name)
	}
	for _, k := range kids {
		require.Empty(t, k.EvaluateName, k.Name)
	}
	page, err := env.e.Children(live.Handle, 2, 3)
	require.NoError(t, err)
	require.Equal(t, []string{"a", "state (local)", "n"}, varsNames(page))

	// Ran to its end, and closed before it: one state.
	for _, name := range []string{"done", "closed"} {
		v := env.local(name)
		require.Equal(t, "iterator (finished)", v.Value, name)
		kids = env.children(v.Handle)
		require.Equal(t, map[string]string{"state": "finished", "function": fn, "defers": "0"}, varsValues(kids), name)
		require.Equal(t, 3, v.NamedCount, name)
	}
	env.finish()
}

// A generator that is running is the frame of the coroutine that runs it, named for the
// function it is the generator of, and its locals are that frame's. As a value it has its
// state and its function: the ip, the stack and the defers that it saved are stale.
func TestGeneratorRunning(t *testing.T) {
	src := `
import "dbg"

func gen() {
	var n = 1
	dbg.pause()
	dbg.tick()
	yield n
}

func main() {
	var g = gen()
	for v in g {
		print(v)
	}
}
`
	env := varsStart(t, src)
	frames := env.frames()
	require.Equal(t, []string{"gen (iterator)", "$next", "main", "<program>"}, varsFrameNames(frames))
	require.Equal(t, "1", varsFind(t, env.vars(frames[0], debugger.ScopeLocals), "n").Value, "the locals are in the frame")

	g := varsFind(t, env.vars(frames[2], debugger.ScopeLocals), "g")
	require.Equal(t, "iterator (running)", g.Value)
	kids := env.children(g.Handle)
	require.Equal(t, []string{"state", "function"}, varsNames(kids))
	require.Equal(t, 2, g.NamedCount)
	require.Equal(t, "running", kids[0].Value)
	require.Equal(t, "func gen (main.b3:"+strconv.Itoa(varsLine(t, src, "func gen()"))+")", kids[1].Value)

	for _, name := range []string{"n", "defers"} {
		_, err := env.e.SetChild(g.Handle, name, varsInt(5))
		require.ErrorIs(t, err, debugger.ErrNoSuchChild, name)
	}
	env.finish()
	require.Equal(t, "1\n", env.s.Output())
}

// The locals of a suspended generator are assigned like any others, with a value or with
// an expression, which is evaluated in the scope of the generator (the main below has a
// variable of the same name, which it would find otherwise), also for what is reached
// from a local: the next value that the generator yields is the one that the new values
// make.
func TestGeneratorSetLocalChangesTheNextYield(t *testing.T) {
	src := `
import "dbg"

func gen() {
	var n = 1
	var xs = [0]
	while n < 1000 {
		yield n + xs[0]
		n = n * 2
	}
}

func main() {
	var n = 1000
	var onlyMain = 7
	var g = gen()
	var first, ok = next(g)
	dbg.pause()
	dbg.tick()
	var second, ok2 = next(g)
	print("first", first, "second", second, "n", n, onlyMain)
}
`
	env := varsStart(t, src)
	ctx := context.Background()
	g := env.local("g")

	got := env.set(g.Handle, "n", varsInt(10))
	require.Equal(t, "10", got.Value)
	require.Equal(t, debugger.KindLocal, got.Kind)
	require.False(t, got.ReadOnly)

	got, err := env.e.SetChildExpr(ctx, g.Handle, "n", "n + 5")
	require.NoError(t, err)
	require.Equal(t, "15", got.Value, "n is the generator's, and not the 1000 of main")
	require.Equal(t, "15", genChild(t, env, g, "n").Value)

	xs := genChild(t, env, g, "xs")
	require.Equal(t, "list(1) [0]", xs.Value)
	got, err = env.e.SetChildExpr(ctx, xs.Handle, "[0]", "n * 100")
	require.NoError(t, err)
	require.Equal(t, "1500", got.Value, "what is reached from a local is evaluated in the generator too")

	// What is not a variable is refused, and so is what is not there.
	for _, name := range []string{"state", "function", "defers"} {
		_, err = env.e.SetChild(g.Handle, name, varsInt(1))
		require.ErrorIs(t, err, debugger.ErrReadOnly, name)
	}
	_, err = env.e.SetChild(g.Handle, "later", varsInt(1))
	require.ErrorIs(t, err, debugger.ErrNoSuchChild)
	_, err = env.e.SetChildExpr(ctx, g.Handle, "n", "onlyMain")
	require.ErrorAs(t, err, new(*compiler.EvalError), "the variables of main are not in the scope of the generator")

	// n is 15 now, so the generator doubles it, and yields it with xs[0].
	env.finish()
	require.Equal(t, "first 1 second 1530 n 1000 7\n", env.s.Output())
}

// A handle of a generator's variables that was given out while it was suspended is
// refused a write after an evaluation has resumed the generator, also to the yield it was
// suspended at, or has run it to its end, or closed it, in the same stop: what the handle
// says of the generator's stack is not true any more. Nothing is written, reads show the
// generator as it is, and the variable asked for again has a handle that writes.
func TestGeneratorHandleIsRefusedAfterTheGeneratorChanged(t *testing.T) {
	src := `
import "dbg"

var self = nil

func gen() {
	var n = 1
	while n < 1000 {
		yield n
		n = n * 2
	}
}

func drain(it) {
	for x in it {
	}
	return 0
}

func take(it) {
	var v, ok = next(it)
	return v
}

func main() {
	var g = gen()
	var k = gen()
	self = g
	next(g)
	next(k)
	dbg.pause()
	dbg.tick()
	print("after", take(g))
	dbg.pause()
	dbg.tick()
	print("end")
}
`
	env := varsStart(t, src)
	ctx := context.Background()
	top := env.top()

	// An expression that is evaluated in the scope of the generator and resumes it: it
	// ran, and its value is not assigned.
	g := env.local("g")
	require.Equal(t, "1", genChild(t, env, g, "n").Value)
	_, err := env.e.SetChildExpr(ctx, g.Handle, "n", "(func() { next(self); return 5 })()")
	require.ErrorIs(t, err, debugger.ErrGeneratorChanged)
	require.Equal(t, "2", genChild(t, env, g, "n").Value)

	// Resumed by another evaluation, to the same yield: n was 2, and is 4.
	g = env.local("g")
	require.Equal(t, "2", genChild(t, env, g, "n").Value)
	require.Equal(t, "4", evalShow(t, env, top, "take(g)"))

	_, err = env.e.SetChild(g.Handle, "n", varsInt(99))
	require.ErrorIs(t, err, debugger.ErrGeneratorChanged)
	_, err = env.e.SetChildExpr(ctx, g.Handle, "n", "99")
	require.ErrorIs(t, err, debugger.ErrGeneratorChanged)
	require.Equal(t, "4", genChild(t, env, g, "n").Value, "nothing was written, and the read is of the generator as it is")

	// The variable asked for again is a handle of the generator as it is.
	g2 := env.local("g")
	require.NotEqual(t, g.Handle, g2.Handle)
	require.Equal(t, g2.Handle, env.local("g").Handle, "and the same one until the generator changes again")
	env.set(g2.Handle, "n", varsInt(7))

	// The program goes on from n = 7, and not from the 99 that was refused.
	env.resume()
	require.Equal(t, "after 14\n", env.s.Output())

	// Closed, which is a change that no resume makes.
	k := env.local("k")
	require.Equal(t, "1", genChild(t, env, k, "n").Value)
	evalShow(t, env, env.top(), "(func() { close(k); return 0 })()")
	_, err = env.e.SetChild(k.Handle, "n", varsInt(5))
	require.ErrorIs(t, err, debugger.ErrGeneratorChanged)
	require.Equal(t, "finished", genChild(t, env, k, "state").Value)

	// Run to its end.
	g3 := env.local("g")
	require.Equal(t, "14", genChild(t, env, g3, "n").Value)
	evalShow(t, env, env.top(), "drain(g)")
	_, err = env.e.SetChild(g3.Handle, "n", varsInt(5))
	require.ErrorIs(t, err, debugger.ErrGeneratorChanged)
	_, err = env.e.SetChildExpr(ctx, g3.Handle, "n", "5")
	require.ErrorIs(t, err, debugger.ErrGeneratorChanged)
	require.Equal(t, []string{"state", "function", "defers"}, varsNames(env.children(g3.Handle)))
	require.Equal(t, "finished", genChild(t, env, g3, "state").Value)

	// The new handle is of a generator that has no locals: there is nothing to write.
	_, err = env.e.SetChild(env.local("g").Handle, "n", varsInt(5))
	require.ErrorIs(t, err, debugger.ErrNoSuchChild)
	require.NotErrorIs(t, err, debugger.ErrGeneratorChanged)

	env.finish()
	require.Equal(t, "after 14\nend\n", env.s.Output())
}

// A native iterator shows its type and whether it is closed, in its summary, and has no
// children.
func TestGeneratorNativeIteratorTypeAndClosedState(t *testing.T) {
	src := `
import "dbg"

func main() {
	var open = range(3)
	var closed = range(3)
	for x in closed {
	}
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	open, closed := env.local("open"), env.local("closed")
	require.Equal(t, "Iterator (open)", open.Value)
	require.Equal(t, "Iterator (closed)", closed.Value)
	for _, v := range []debugger.Variable{open, closed} {
		require.Equal(t, "Iter", v.Type, v.Name)
		require.Zero(t, v.Handle, v.Name)
		require.Zero(t, v.NamedCount+v.IndexedCount, v.Name)
	}
	env.finish()
}
