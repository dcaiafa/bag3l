package debugger_test

import (
	"maps"
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The tests of the values of the types that a program creates. The debugger runs their
// functions only when the user asks for an expression, so each function of a type of
// these programs counts its calls with dbg.called. A function that only failed would not
// do: the debugger recovers from panics and shows errors as text. The helpers of this
// file start with obj.

// objType is a type that has every function a type can have. Its index reads the
// payload.
const objType = `
var Vec = Type("geom.Vec", {
	new: func(x) { dbg.called("new"); return x },
	str: func(v) { dbg.called("str"); return "a vector" },
	call: func(v) { dbg.called("call") },
	index: func(v, key) { dbg.called("index"); return unwrap(v)[key] },
	set_index: func(v, key, value) { dbg.called("set_index") },
	slice: func(v, begin, end) { dbg.called("slice"); return v },
	len: func(v) { dbg.called("len"); return 0 },
	has: func(v, key) { dbg.called("has"); return true },
	iterate: func(v) { dbg.called("iterate"); return [] },
	reader: func(v) { dbg.called("reader"); return "" },
	close: func(v) { dbg.called("close") },
	eq: func(a, b) { dbg.called("eq"); return true },
	cmp: func(a, b) { dbg.called("cmp"); return 0 },
	add: func(a, b) { dbg.called("add"); return a },
	sub: func(a, b) { dbg.called("sub"); return a },
	mul: func(a, b) { dbg.called("mul"); return a },
	div: func(a, b) { dbg.called("div"); return a },
	mod: func(a, b) { dbg.called("mod"); return a },
	neg: func(v) { dbg.called("neg"); return v },
})
`

// objCalls counts the calls of dbg.called, by the name that it is given.
type objCalls struct {
	mu     sync.Mutex
	counts map[string]int
}

// Option adds dbg.called to a session.
func (c *objCalls) Option() dbgtest.Option {
	return dbgtest.WithNative("called", func(_ *vm.VM, args []vm.Value, _ int) ([]vm.Value, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.counts == nil {
			c.counts = map[string]int{}
		}
		c.counts[args[0].String()]++
		return nil, nil
	})
}

// Reset forgets the calls so far, those of the program before its stop.
func (c *objCalls) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.counts)
}

// Counts returns the number of calls of each function that was called.
func (c *objCalls) Counts() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	counts := map[string]int{}
	maps.Copy(counts, c.counts)
	return counts
}

func TestShowValuesOfAProgramType(t *testing.T) {
	src := `
import "dbg"
` + objType + `
func main() {
	var v = Vec({x: 1, items: [10, 20]})
	var empty = Vec(nil)
	var xs = [v, empty]
	var m = {k: v}
	var byVec = {}
	byVec[v] = 1
	dbg.pause()
	dbg.tick()
}
`
	var calls objCalls
	env := varsStart(t, src, calls.Option())
	require.Equal(t, map[string]int{"new": 2}, calls.Counts())
	calls.Reset()

	v := env.local("v")
	require.Equal(t, "<geom.Vec>", v.Value)
	require.Equal(t, "geom.Vec", v.Type)
	require.NotZero(t, v.Handle)
	require.Equal(t, 1, v.NamedCount)
	require.Zero(t, v.IndexedCount)

	require.Equal(t, "list(2) [<geom.Vec>, <geom.Vec>]", env.local("xs").Value)
	require.Equal(t, "map(1) {k: <geom.Vec>}", env.local("m").Value)
	require.Equal(t, "map(1) {[<geom.Vec>]: 1}", env.local("byVec").Value)

	children := env.children(v.Handle)
	require.Len(t, children, 1)
	payload := children[0]
	require.Equal(t, "payload", payload.Name)
	require.Equal(t, "map(2) {x: 1, items: list(2)}", payload.Value)
	require.Equal(t, "Map", payload.Type)
	require.Equal(t, debugger.KindField, payload.Kind)
	require.True(t, payload.ReadOnly)
	require.Empty(t, payload.EvaluateName)

	rest, err := env.e.Children(v.Handle, 1, 0)
	require.NoError(t, err)
	require.Empty(t, rest)

	// What is inside the payload is what it would be anywhere, with no evaluate name,
	// since there is none to build it on.
	items := env.child(payload, "items")
	require.Empty(t, items.EvaluateName)
	elements := env.children(items.Handle)
	require.Equal(t, []string{"[0]", "[1]"}, varsNames(elements))
	require.Empty(t, elements[0].EvaluateName)
	require.False(t, elements[0].ReadOnly)

	// A nil payload is a child all the same.
	nilPayload := env.child(env.local("empty"), "payload")
	require.Equal(t, "nil", nilPayload.Value)
	require.Equal(t, "Nil", nilPayload.Type)
	require.Zero(t, nilPayload.Handle)

	_, err = env.e.SetChild(v.Handle, "payload", varsInt(1))
	require.ErrorIs(t, err, debugger.ErrReadOnly)
	_, err = env.e.SetChild(v.Handle, "x", varsInt(1))
	require.ErrorIs(t, err, debugger.ErrNoSuchChild)

	_, err = env.e.WatchTargetOfChild(v.Handle, "payload")
	require.ErrorIs(t, err, debugger.ErrNotWatchable)
	require.ErrorContains(t, err, "payload belongs to a geom.Vec and cannot be assigned")
	_, err = env.e.WatchTargetOfChild(items.Handle, "[0]")
	require.NoError(t, err)

	result := evalOf(t, env, env.top(), "v")
	require.Equal(t, "<geom.Vec>", result.Value)
	require.Equal(t, "payload", env.children(result.Handle)[0].Name)

	require.Empty(t, calls.Counts(), "showing a value ran a function of its type")

	// An expression runs the code that it asks for.
	require.Equal(t, `"a vector"`, evalShow(t, env, env.top(), "Str(v)"))
	require.Equal(t, map[string]int{"str": 1}, calls.Counts())
	require.Equal(t, "<geom.Vec>", evalShow(t, env, env.top(), "v + v"))
	require.Equal(t, map[string]int{"str": 1, "add": 1}, calls.Counts())
	env.finish()
}

func TestCompleteAfterAValueOfAProgramType(t *testing.T) {
	var calls objCalls
	env := varsStartFiles(t, map[string]string{
		dbgtest.MainFile: `
import "dbg"
import "//conf"
` + objType + `
var Failed = error.new("failed")

func main() {
	var v = Vec({cfg: {name: 1}})
	var m = {v: v, if: {a: 1}}
	var err = nil
	try {
		throw Failed("bad", {v: v, inner: {deep: 1}})
	} catch e {
		err = e
	}
	conf.box.v = v
	dbg.pause()
	dbg.tick()
}
`,
		"conf/conf.b3": `
var box = {limits: {low: 1}, v: nil}
`,
	}, calls.Option())
	calls.Reset()
	top := env.top()
	members := func(text string) []string { return completionNames(completeAt(t, env, top, text)) }

	for _, text := range []string{
		"v.|", "v.cfg.|", "v.cfg.n|", "m.v.|", "m.v.cfg.n|", "err.data.v.cfg.|",
		"conf.box.v.cfg.n|", "m.if.|",
	} {
		require.Empty(t, members(text), text)
	}

	got := completeAt(t, env, top, "m.v|")
	require.Equal(t, []string{"v"}, completionNames(got))
	require.Equal(t, "geom.Vec", got.Items[0].Detail)

	require.Equal(t, []string{"inner", "v"}, members("err.data.|"))
	require.Equal(t, []string{"deep"}, members("err.data.inner.d|"))
	require.Equal(t, []string{"limits", "v"}, members("conf.box.|"))
	require.Equal(t, []string{"low"}, members("conf.box.limits.|"))
	require.Empty(t, calls.Counts(), "completion ran a function of a type")

	require.Equal(t, "1", evalShow(t, env, top, "v.cfg.name"))
	require.Equal(t, map[string]int{"index": 1}, calls.Counts())
	env.finish()
}

// A watchpoint compares the values of a program's types by identity, whatever
// functions their type has.
func TestWatchValuesOfAProgramType(t *testing.T) {
	types := map[string]string{
		"no function": `var T = Type("T")`,
		"add":         `var T = Type("T", {add: func(a, b) { dbg.called("add"); return a }})`,
		"eq":          `var T = Type("T", {eq: func(a, b) { dbg.called("eq"); return true }})`,
		"cmp":         `var T = Type("T", {cmp: func(a, b) { dbg.called("cmp"); return 0 }})`,
		"every function": objType + `
var T = Vec`,
	}
	for name, typ := range types {
		t.Run(name, func(t *testing.T) {
			src := `
import "dbg"
` + typ + `

func main() {
	var v = T(1)
	var xs = [T(1)]
	var m = {k: T(1)}
	dbg.pause()
	dbg.tick()
	v = v
	v = T(2)
	xs[0] = T(2)
	m.k = T(2)
	print("end")
}
`
			var calls objCalls
			env := varsStart(t, src, calls.Option())
			calls.Reset()
			bps := dbpWatch(t, env,
				dbpLocalTarget(t, env, "v"),
				dbpChildTarget(t, env, "xs", "[0]"),
				dbpChildTarget(t, env, "m", "k"))

			value := env.local("v")
			changes := []struct {
				desc string
				next string // The line that the program stops at.
			}{
				{"v", "xs[0] = T(2)"},
				{"xs[0]", "m.k = T(2)"},
				{"m.k", `print("end")`},
			}
			for i, c := range changes {
				stop := dbpResume(t, env)
				require.Equal(t, debugger.StopDataBreakpoint, stop.Reason)
				require.Equal(t, []debugger.DataChange{{
					ID:          bps[i].ID,
					Description: c.desc,
					Old:         dbpValue(value.Value, value.Type),
					New:         dbpValue(value.Value, value.Type),
				}}, stop.Data)
				require.Equal(t, varsLine(t, src, c.next), engineStoppedAt(t, env.s).Line)
			}

			made := calls.Counts()
			delete(made, "new") // The program calls it for each value that it makes.
			require.Empty(t, made, "a watchpoint ran a function of the type")
			env.finish()
		})
	}
}

func TestStepIntoAnOperatorOfAProgramType(t *testing.T) {
	src := `
import "dbg"

func add(a, b) {
	dbg.called("add")
	return a
}

var Vec = Type("geom.Vec", {add: add})

func main() {
	var a = Vec(1)
	var b = Vec(2)
	var first = a + b
	var second = a + b
	print("end")
}
`
	stopAt := func(t *testing.T, calls *objCalls, text string) *dbgtest.Session {
		t.Helper()
		s := bpStart(t, src, calls.Option())
		bp := bpSetAt(t, s.Engine(), src, text)
		bpRun(t, s)
		bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
		require.NoError(t, s.Engine().DeleteBreakpoints(bp.ID))
		return s
	}

	t.Run("into", func(t *testing.T) {
		var calls objCalls
		s := stopAt(t, &calls, "var first = a + b")
		at := stepInto(t, s, src, debugger.GranularityStatement)
		// The frames are those of $main, main and add.
		require.Equal(t, stepAt{Name: "add", Text: `dbg.called("add")`, Depth: 3}, at)
		require.Empty(t, calls.Counts(), "the stop is at the start of the function")

		a := varsFind(t, stepLocals(t, s.Engine(), 1), "a")
		require.Equal(t, "<geom.Vec>", a.Value)
		require.NoError(t, s.Engine().Continue())
		require.NoError(t, s.WaitExit())
	})

	t.Run("over", func(t *testing.T) {
		var calls objCalls
		s := stopAt(t, &calls, "var second = a + b")
		calls.Reset()
		at := stepOver(t, s, src, debugger.GranularityStatement)
		require.Equal(t, stepAt{Name: "main", Text: `print("end")`, Depth: 2}, at)
		require.Equal(t, map[string]int{"add": 1}, calls.Counts())
		require.NoError(t, s.Engine().Continue())
		require.NoError(t, s.WaitExit())
	})
}
