package debugger_test

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// Every row of the table of spec 10.2: the summary, the type, and whether and how
// the value has children.
func TestVariablesOfEveryKind(t *testing.T) {
	src := `
import "dbg"
import "encoding/hex"

func helper() {
	return 1
}

func gen() {
	yield 1
	yield 2
}

func main() {
	var n = nil
	var b = true
	var i = 42
	var f = 1.5
	var w = 3.0
	var s = "hello"
	var xs = [1, 2, 3]
	var empty = []
	var m = {a: 1}
	var captured = 7
	var cl = func(z) { return z + captured }
	var plain = helper
	var nat = len
	var pkgnat = hex.encode
	var re = r` + "`^a+$`" + `
	var err = nil
	try { throw "boom" } catch e { err = e }
	var obj = dbg.thing()
	var it = range(2)
	var notStarted = gen()
	var suspended = gen()
	next(suspended)
	var finished = gen()
	for x in finished {
	}
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src, dbgtest.WithNative("thing", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		return []vm.Value{&varsThing{str: "<thing 1>", typ: varsThingType}}, nil
	}))
	locals := env.locals()

	type row struct {
		name, value, typ string
		handle           bool
		named, indexed   int
	}
	line := func(text string) string { return strconv.Itoa(varsLine(t, src, text)) }
	rows := []row{
		{"n", "nil", "Nil", false, 0, 0},
		{"b", "true", "Bool", false, 0, 0},
		{"i", "42", "Int", false, 0, 0},
		{"f", "1.5", "Float", false, 0, 0},
		{"w", "3", "Float", false, 0, 0},
		{"s", `"hello"`, "Str", false, 0, 0},
		{"xs", "list(3) [1, 2, 3]", "List", true, 0, 3},
		{"empty", "list(0)", "List", false, 0, 0},
		{"m", "map(1) {a: 1}", "Map", true, 1, 0},
		{"captured", "7", "Int", false, 0, 0},
		{"cl", "func <lambda> (main.b3:" + line("func(z)") + ")", "Func", true, 1, 0},
		{"plain", "func helper (main.b3:" + line("func helper") + ")", "Func", false, 0, 0},
		{"nat", "func len (native)", "Func", false, 0, 0},
		{"pkgnat", "func hex.encode (native)", "Func", false, 0, 0},
		{"re", "r`^a+$`", "Regex", false, 0, 0},
		{"err", "boom", "error.Error", true, 3, 0},
		{"obj", "thing(<thing 1>)", "thing", false, 0, 0},
		{"it", "Iterator (open)", "Iter", false, 0, 0},
		// A generator has its state, its function and its defers (gen_test.go).
		{"notStarted", "iterator (not started)", "Iter", true, 3, 0},
		{"suspended", "iterator (suspended at main.b3:" + line("yield 1") + ")", "Iter", true, 3, 0},
		{"finished", "iterator (finished)", "Iter", true, 3, 0},
	}
	for _, r := range rows {
		v := varsFind(t, locals, r.name)
		require.Equal(t, r.value, v.Value, r.name)
		require.Equal(t, r.typ, v.Type, r.name)
		require.Equal(t, r.handle, v.Handle != 0, "%s: children", r.name)
		require.Equal(t, r.named, v.NamedCount, "%s: named", r.name)
		require.Equal(t, r.indexed, v.IndexedCount, "%s: indexed", r.name)
		require.Equal(t, r.name, v.EvaluateName)
		require.Equal(t, debugger.KindLocal, v.Kind)
		require.False(t, v.ReadOnly)
	}
	env.finish()
}

// A running generator is a value too: its summary says so, and its frame is on the
// call stack of the coroutine that runs it, named for the generator.
func TestVariablesOfARunningGenerator(t *testing.T) {
	src := `
import "dbg"

func gen() {
	dbg.pause()
	dbg.tick()
	yield 1
}

func main() {
	for v in gen() {
		print(v)
	}
}
`
	env := varsStart(t, src)
	frames := env.frames()
	require.Equal(t, []string{"gen (iterator)", "next", "main", "<program>"}, varsFrameNames(frames))
	args := env.vars(frames[1], debugger.ScopeArguments)
	require.Equal(t, "iterator (running)", args[0].Value)
	require.Equal(t, "Iter", args[0].Type)
	require.NotZero(t, args[0].Handle, "a running generator has children too (gen_test.go)")
	env.finish()
}

// The elements of a list are read a page at a time, and a page costs the page: the
// elements outside it are not even rendered.
func TestVariablesListPaging(t *testing.T) {
	var rendered atomic.Int64
	src := `
import "dbg"

func main() {
	var xs = dbg.counted(1000)
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src, dbgtest.WithNative("counted", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		n := int(args[0].(vm.Int).Int64())
		items := make([]vm.Value, n)
		for i := range items {
			items[i] = &varsCounted{n: &rendered, index: i}
		}
		return []vm.Value{vm.NewListWithSlice(items)}, nil
	}))

	// The summary of the list is a preview of five.
	rendered.Store(0)
	xs := env.local("xs")
	require.Equal(t, "list(1000) [counted(item), counted(item), counted(item), counted(item), counted(item), …]", xs.Value)
	require.Equal(t, int64(5), rendered.Load(), "the preview reads five elements, not a thousand")
	require.Equal(t, 1000, xs.IndexedCount)
	require.Zero(t, xs.NamedCount)
	require.NotZero(t, xs.Handle)

	// A page is the page: ten elements are rendered for ten.
	rendered.Store(0)
	page, err := env.e.Children(xs.Handle, 100, 10)
	require.NoError(t, err)
	require.Equal(t, int64(10), rendered.Load())
	require.Len(t, page, 10)
	for i, v := range page {
		require.Equal(t, "["+strconv.Itoa(100+i)+"]", v.Name)
		require.Equal(t, "counted(item)", v.Value)
		require.Equal(t, "counted", v.Type)
		require.Equal(t, debugger.KindElement, v.Kind)
		require.Equal(t, "xs["+strconv.Itoa(100+i)+"]", v.EvaluateName)
		require.Zero(t, v.Handle)
		require.False(t, v.ReadOnly)
	}

	// The pages cover the list, in order, and what is past the end is empty.
	rendered.Store(0)
	var names []string
	for start := 0; start < 1000; start += 128 {
		part, err := env.e.Children(xs.Handle, start, 128)
		require.NoError(t, err)
		names = append(names, varsNames(part)...)
	}
	require.Len(t, names, 1000)
	require.Equal(t, int64(1000), rendered.Load())
	for i, name := range names {
		require.Equal(t, "["+strconv.Itoa(i)+"]", name)
	}
	end, err := env.e.Children(xs.Handle, 1000, 10)
	require.NoError(t, err)
	require.Empty(t, end)
	end, err = env.e.Children(xs.Handle, 5000, 10)
	require.NoError(t, err)
	require.Empty(t, end)
	last, err := env.e.Children(xs.Handle, 995, 100)
	require.NoError(t, err)
	require.Equal(t, []string{"[995]", "[996]", "[997]", "[998]", "[999]"}, varsNames(last))
	first, err := env.e.Children(xs.Handle, -3, 2)
	require.NoError(t, err)
	require.Equal(t, []string{"[0]", "[1]"}, varsNames(first))

	// No count is all of them.
	all, err := env.e.Children(xs.Handle, 0, 0)
	require.NoError(t, err)
	require.Len(t, all, 1000)
	env.finish()
}

// A list of a million elements is paged as cheaply: the page at its end is the page
// and, with no count, no more than MaxChildren come back.
func TestVariablesHugeListPaging(t *testing.T) {
	const size = 1000000
	src := `
import "dbg"

func main() {
	var big = dbg.big()
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src, dbgtest.WithNative("big", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		items := make([]vm.Value, size)
		for i := range items {
			items[i] = vm.NewInt(int64(i))
		}
		return []vm.Value{vm.NewListWithSlice(items)}, nil
	}))
	big := env.local("big")
	require.Equal(t, "list(1000000) [0, 1, 2, 3, 4, …]", big.Value)
	require.Equal(t, size, big.IndexedCount)

	page, err := env.e.Children(big.Handle, size-3, 10)
	require.NoError(t, err)
	require.Equal(t, []string{"[999997]", "[999998]", "[999999]"}, varsNames(page))
	require.Equal(t, []string{"999997", "999998", "999999"},
		[]string{page[0].Value, page[1].Value, page[2].Value})
	require.Equal(t, "big[999999]", page[2].EvaluateName)

	middle, err := env.e.Children(big.Handle, 500000, 4)
	require.NoError(t, err)
	require.Equal(t, "500003", middle[3].Value)

	all, err := env.e.Children(big.Handle, 0, 0)
	require.NoError(t, err)
	require.Len(t, all, debugger.MaxChildren, "a request for all is bounded")
	require.Equal(t, 10000, debugger.MaxChildren)
	env.finish()
}

// A count above MaxChildren is cut to it, as a request for all of them is: the
// count comes from a client, and the children of a page are built before anything
// can refuse the page for its size, so a count of 2^62 on a long list would have
// the debuggee build all of it. What is left is read by paging.
func TestVariablesCountAboveTheBoundIsCut(t *testing.T) {
	const size = debugger.MaxChildren + 500
	src := `
import "dbg"

func main() {
	var xs = dbg.big()
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src, dbgtest.WithNative("big", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		items := make([]vm.Value, size)
		for i := range items {
			items[i] = vm.NewInt(int64(i))
		}
		return []vm.Value{vm.NewListWithSlice(items)}, nil
	}))
	xs := env.local("xs")
	require.Equal(t, size, xs.IndexedCount)

	for _, count := range []int{debugger.MaxChildren + 1, size, 1 << 40, math.MaxInt} {
		page, err := env.e.Children(xs.Handle, 0, count)
		require.NoError(t, err)
		require.Len(t, page, debugger.MaxChildren, "count %d", count)
	}

	// The page that starts where the cut one ended has the rest.
	rest, err := env.e.Children(xs.Handle, debugger.MaxChildren, math.MaxInt)
	require.NoError(t, err)
	require.Len(t, rest, size-debugger.MaxChildren)
	require.Equal(t, []string{"[10000]", "[10499]"}, []string{rest[0].Name, rest[len(rest)-1].Name})

	// A count that is within the bound is as it was.
	page, err := env.e.Children(xs.Handle, 5, debugger.MaxChildren)
	require.NoError(t, err)
	require.Len(t, page, debugger.MaxChildren)
	require.Equal(t, "[5]", page[0].Name)
	env.finish()
}

// A map shows its entries in the order they were inserted: a key that is an
// identifier is itself, any other string is quoted in brackets, and every other
// key is its summary in brackets.
func TestVariablesMapEntries(t *testing.T) {
	src := `
import "dbg"

func main() {
	var k = [1]
	var m = {a: 1, ["b c"]: 2, [3]: "three", [true]: 4, [2.5]: 5, [2.0]: 6, if: 7, [-5]: 8}
	m[10] = 9
	m[k] = 10
	m.a = 11
	m["q\"uote\n"] = 12
	m["日本"] = 13
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	m := env.local("m")
	require.Equal(t, 12, m.NamedCount)
	require.Zero(t, m.IndexedCount)
	require.Equal(t, `map(12) {a: 11, ["b c"]: 2, [3]: "three", [true]: 4, [2.5]: 5, …}`, m.Value)

	entries := env.children(m.Handle)
	require.Equal(t, []string{
		"a", `["b c"]`, "[3]", "[true]", "[2.5]", "[2.0]", "if", "[-5]", "[10]", "[list(1) [1]]",
		`["q\"uote\n"]`, `["日本"]`,
	}, varsNames(entries), "insertion order, and the entry that was overwritten kept its place")
	require.Equal(t, []string{
		"11", "2", `"three"`, "4", "5", "6", "7", "8", "9", "10", "12", "13",
	}, []string{
		entries[0].Value, entries[1].Value, entries[2].Value, entries[3].Value, entries[4].Value,
		entries[5].Value, entries[6].Value, entries[7].Value, entries[8].Value, entries[9].Value,
		entries[10].Value, entries[11].Value,
	})
	for _, e := range entries {
		require.Equal(t, debugger.KindEntry, e.Kind)
	}

	// A page is a part of them.
	page, err := env.e.Children(m.Handle, 3, 4)
	require.NoError(t, err)
	require.Equal(t, []string{"[true]", "[2.5]", "[2.0]", "if"}, varsNames(page))
	page, err = env.e.Children(m.Handle, 8, 2)
	require.NoError(t, err)
	require.Equal(t, []string{"[10]", "[list(1) [1]]"}, varsNames(page))
	page, err = env.e.Children(m.Handle, 12, 10)
	require.NoError(t, err)
	require.Empty(t, page)

	// The evaluate names say each key as the language does, and have none where the
	// key has no literal that is the same key: a list.
	require.Equal(t, []string{
		"m.a", `m["b c"]`, "m[3]", "m[true]", "m[2.5]", "m[2.0]", `m["if"]`, "m[-5]", "m[10]", "",
		`m["q\"uote\n"]`, `m["日本"]`,
	}, []string{
		entries[0].EvaluateName, entries[1].EvaluateName, entries[2].EvaluateName,
		entries[3].EvaluateName, entries[4].EvaluateName, entries[5].EvaluateName,
		entries[6].EvaluateName, entries[7].EvaluateName, entries[8].EvaluateName,
		entries[9].EvaluateName, entries[10].EvaluateName, entries[11].EvaluateName,
	})

	env.finish()
}

// The keys nil and float have literals, and so entries with them have evaluate names: a
// float is written as the language reads one, digits, a point and digits, and a whole
// number keeps its ".0", which tells it from the int key that is another entry. NaN and
// the infinities have no literal, and their entries have no name.
func TestVariablesEvaluateNamesOfNilAndFloatKeys(t *testing.T) {
	src := `
import "dbg"

func main() {
	var inf = 1000000.0
	for i in range(10) { inf = inf * inf }
	var big = 1000000.0
	for i in range(3) { big = big * big }
	var m = {}
	m[nil] = 1
	m[-1.5] = 2
	m[100.0] = 3
	m[1000000.0] = 4
	m[0.0000001] = 5
	m[0.0] = 6
	m[100] = 7
	m[big] = 8
	m[inf] = 9
	m[-inf] = 10
	m[inf - inf] = 11
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	entries := env.children(env.local("m").Handle)
	names := map[string]string{}
	for _, e := range entries {
		names[e.Name] = e.EvaluateName
	}
	require.Equal(t, map[string]string{
		"[nil]":   "m[nil]",
		"[-1.5]":  "m[-1.5]",
		"[100.0]": "m[100.0]",
		"[1e+06]": "m[1000000.0]",
		"[1e-07]": "m[0.0000001]",
		"[0.0]":   "m[0.0]",
		"[100]":   "m[100]",
		"[1e+48]": "m[1" + strings.Repeat("0", 48) + ".0]",
		"[+Inf]":  "",
		"[-Inf]":  "",
		"[NaN]":   "",
	}, names)
	env.finish()
}

// Evaluate names compose: a map under a map under a list, with the rule of each
// step. The message, the type and the data of an error are fields of it.
func TestVariablesEvaluateNames(t *testing.T) {
	src := `
import "dbg"
import "error"

var shared = [10, 20]

func main() {
	var cfg = {retries: [1, 2], ["a b"]: {x: [5]}, [7]: nil, match: 3, is: 4}
	var items = [{name: "n0"}, {name: "n1"}, [3, 4]]
	var caught = nil
	try { throw error.Error("detail", {code: 5}) } catch e { caught = e }
	var local = 1
	var fn = func() { return local }
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)

	cfg := env.local("cfg")
	require.Equal(t, "cfg", cfg.EvaluateName)
	retries := env.child(cfg, "retries")
	require.Equal(t, "cfg.retries", retries.EvaluateName)
	require.Equal(t, "cfg.retries[0]", env.child(retries, "[0]").EvaluateName)
	require.Equal(t, "cfg.retries[1]", env.child(retries, "[1]").EvaluateName)
	ab := env.child(cfg, `["a b"]`)
	require.Equal(t, `cfg["a b"]`, ab.EvaluateName)
	x := env.child(ab, "x")
	require.Equal(t, `cfg["a b"].x`, x.EvaluateName)
	require.Equal(t, `cfg["a b"].x[0]`, env.child(x, "[0]").EvaluateName)
	require.Equal(t, "cfg[7]", env.child(cfg, "[7]").EvaluateName)
	require.Equal(t, `cfg["match"]`, env.child(cfg, "match").EvaluateName)
	require.Equal(t, `cfg["is"]`, env.child(cfg, "is").EvaluateName)

	items := env.local("items")
	first := env.child(items, "[0]")
	require.Equal(t, "items[0]", first.EvaluateName)
	require.Equal(t, "items[0].name", env.child(first, "name").EvaluateName)
	require.Equal(t, "items[2][1]", env.child(env.child(items, "[2]"), "[1]").EvaluateName)

	// The error is a variable of the frame; its message, type and data are read with
	// .message, .type and .data, and the frames of its stack have no expression.
	caught := env.local("caught")
	require.Equal(t, "caught", caught.EvaluateName)
	require.Equal(t, "caught.message", env.child(caught, "message").EvaluateName)
	require.Equal(t, "caught.type", env.child(caught, "type").EvaluateName)
	data := env.child(caught, "data")
	require.Equal(t, "caught.data", data.EvaluateName)
	require.Equal(t, "caught.data.code", env.child(data, "code").EvaluateName)
	stack := env.child(caught, "stack")
	require.Empty(t, stack.EvaluateName)
	for _, frame := range env.children(stack.Handle) {
		require.Empty(t, frame.EvaluateName)
	}

	// The captures of a closure that is a value have none: nothing says them.
	fn := env.local("fn")
	require.Equal(t, "fn", fn.EvaluateName)
	for _, c := range env.children(fn.Handle) {
		require.Empty(t, c.EvaluateName)
	}

	// The IL stack and the registers have none, and a global has its own name.
	for _, v := range env.vars(env.top(), debugger.ScopeILStack) {
		require.Empty(t, v.EvaluateName, v.Name)
	}
	for _, v := range env.vars(env.top(), debugger.ScopeRegisters) {
		require.Empty(t, v.EvaluateName, v.Name)
	}
	shared := varsFind(t, env.vars(env.top(), debugger.ScopeGlobals), "shared")
	require.Equal(t, "shared", shared.EvaluateName)
	require.Equal(t, "shared[1]", env.child(shared, "[1]").EvaluateName)
	env.finish()
}

// A variable that no expression can name has no evaluate name: the parameter that a
// .field shorthand lambda declares is called $.
func TestVariablesEvaluateNameOfTheShorthandParameter(t *testing.T) {
	src := `
import "dbg"

func main() {
	var o = dbg.pausing()
	for v in map([o], .n) {
		print(v)
	}
}
`
	holder := &varsEngine{}
	env := varsLaunchWith(t, map[string]string{dbgtest.MainFile: src}, holder,
		dbgtest.WithNative("pausing", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			return []vm.Value{&varsPausingMap{holder: holder}}, nil
		}))
	env.waitStopped()

	frame := env.top()
	require.Equal(t, "<lambda>", frame.Name)
	locals := env.vars(frame, debugger.ScopeLocals)
	require.Equal(t, []string{"$"}, varsNames(locals))
	require.Equal(t, debugger.KindParam, locals[0].Kind)
	require.Empty(t, locals[0].EvaluateName, "$ is not an identifier")
	require.Equal(t, "pausing(the map)", locals[0].Value)
	env.finish()
}

var varsPausingType = vm.NewType("pausing")

// varsPausingMap is a value that can be indexed, and pauses the program when it is.
type varsPausingMap struct {
	holder *varsEngine
}

func (p *varsPausingMap) Index(key vm.Value) (vm.Value, bool, error) {
	p.holder.Pause()
	return vm.NewInt(1), true, nil
}

func (p *varsPausingMap) SetIndex(key, value vm.Value) error { return nil }
func (p *varsPausingMap) String() string                     { return "the map" }
func (p *varsPausingMap) Type() *vm.Type                     { return varsPausingType }
func (p *varsPausingMap) Traits() vm.Traits                  { return vm.TraitNone }

// A string longer than the summary shows has a child, the whole of it, quoted as the
// summary is; a string that fits has none.
func TestVariablesStringFullText(t *testing.T) {
	long := strings.Repeat("0123456789", 40) + "é\n"
	src := `
import "dbg"

func main() {
	var short = "fits"
	var long = "LONG"
	var xs = ["a", long]
	dbg.pause()
	dbg.tick()
}
`
	src = strings.Replace(src, "LONG", strings.Repeat("0123456789", 40)+`é\n`, 1)
	env := varsStart(t, src)

	require.Zero(t, env.local("short").Handle)
	v := env.local("long")
	require.Equal(t, `"`+strings.Repeat("0123456789", 20)+`"… (402 chars)`, v.Value)
	require.Equal(t, "Str", v.Type)
	require.NotZero(t, v.Handle)
	require.Equal(t, 1, v.NamedCount)

	full := env.children(v.Handle)
	require.Len(t, full, 1)
	require.Equal(t, "full", full[0].Name)
	require.Equal(t, `"`+strings.Repeat("0123456789", 40)+`é\n"`, full[0].Value)
	require.Equal(t, "Str", full[0].Type)
	require.Equal(t, debugger.KindField, full[0].Kind)
	require.True(t, full[0].ReadOnly)
	require.Zero(t, full[0].Handle)
	_ = long

	// A string inside a list is the same: the element can be expanded.
	elem := env.child(env.local("xs"), "[1]")
	require.NotZero(t, elem.Handle)
	require.Equal(t, full[0].Value, env.children(elem.Handle)[0].Value)
	require.Zero(t, env.child(env.local("xs"), "[0]").Handle)
	env.finish()
}

// A closure that is a value has its captures as children, by name, read-only.
func TestVariablesClosureChildren(t *testing.T) {
	src := `
import "dbg"

func main() {
	var a = 1
	var b = "two"
	var items = [3]
	var cl = func() { return a + len(b) + len(items) }
	var none = func() { return 1 }
	items[0] = 4
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	cl := env.local("cl")
	require.Equal(t, 3, cl.NamedCount)
	caps := env.children(cl.Handle)
	require.Equal(t, []string{"a", "b", "items"}, varsNames(caps))
	require.Equal(t, []string{"1", `"two"`, "list(1) [4]"}, []string{caps[0].Value, caps[1].Value, caps[2].Value})
	for _, c := range caps {
		require.Equal(t, debugger.KindCapture, c.Kind)
		require.True(t, c.ReadOnly)
		require.Empty(t, c.EvaluateName)
	}
	require.NotZero(t, caps[2].Handle, "a capture that is a list can be expanded")
	require.Equal(t, []string{"[0]"}, varsNames(env.children(caps[2].Handle)))

	page, err := env.e.Children(cl.Handle, 1, 1)
	require.NoError(t, err)
	require.Equal(t, []string{"b"}, varsNames(page))

	// A closure with no captures has no children.
	require.Zero(t, env.local("none").Handle)
	env.finish()
}

// An expression of the debugger tests the error of a stop with `is`. A fault has
// no error type, so it is not even an error.Error.
func TestVariablesDollarErrorIs(t *testing.T) {
	for _, tc := range []struct {
		name   string
		raise  string
		filter debugger.ErrorFilter
		want   map[string]string
	}{
		{
			name:   "error",
			raise:  `throw error.IO("disk full")`,
			filter: debugger.FilterThrow,
			want: map[string]string{
				"$error is error.IO":        "true",
				"$error is error.Error":     "true",
				"$error is error.Parse":     "false",
				"$error is not error.Parse": "true",
			},
		},
		{
			name:   "fault",
			raise:  `print(1 / 0)`,
			filter: debugger.FilterRuntime,
			want:   map[string]string{"$error is error.Error": "false"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "import \"error\"\nfunc main() {\n" + tc.raise + "\n}\n"
			s := errbpStart(t, src, false, tc.filter)
			errbpNextStop(t, s)
			frame := errbpFrame(t, s.Engine(), 1, 0)

			got := map[string]string{}
			for expr := range tc.want {
				v, err := errbpEval(s.Engine(), frame, expr)
				require.NoError(t, err, expr)
				got[expr] = v.Value
			}
			require.Equal(t, tc.want, got)
		})
	}
}

// An error has its message, its type and its data, when it has them, and the stack of
// where it was raised, as children; the stack has a frame for each, with the position.
func TestVariablesErrorChildren(t *testing.T) {
	src := `
import "dbg"
import "error"

var ParseError = error.new("failed to parse")

func raise() {
	throw ParseError("string is empty", {code: 5})
}

func main() {
	var thrown = nil
	var text = nil
	var native = nil
	try { raise() } catch e { thrown = e }
	try { throw "boom" } catch e { text = e }
	try { dbg.fail() } catch e { native = e }
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src, dbgtest.WithNative("fail", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		return nil, vm.WrapError(nil, errors.New("native failed"), nil)
	}))

	// An error with data: the message, the type, the data and the stack.
	thrown := env.local("thrown")
	require.Equal(t, "failed to parse: string is empty", thrown.Value)
	require.Equal(t, `error.new("failed to parse")`, thrown.Type)
	require.Equal(t, 4, thrown.NamedCount)
	fields := env.children(thrown.Handle)
	require.Equal(t, []string{"message", "type", "data", "stack"}, varsNames(fields))
	require.Equal(t, `"failed to parse: string is empty"`, fields[0].Value)
	require.Equal(t, "Str", fields[0].Type)
	require.Equal(t, `error.new("failed to parse")`, fields[1].Value)
	require.Equal(t, "Type", fields[1].Type)
	require.Zero(t, fields[1].Handle, "an error type is a leaf")
	require.Equal(t, "map(1) {code: 5}", fields[2].Value)
	require.NotZero(t, fields[2].Handle, "the data can be expanded")
	require.Equal(t, "5", env.child(fields[2], "code").Value)
	for _, f := range fields {
		require.Equal(t, debugger.KindField, f.Kind)
		require.True(t, f.ReadOnly)
	}

	// The raise-site stack: raise, called from main, called from $main.
	require.Equal(t, "stack(3)", fields[3].Value)
	require.Equal(t, 3, fields[3].IndexedCount)
	stack := env.children(fields[3].Handle)
	require.Equal(t, []string{"[0]", "[1]", "[2]"}, varsNames(stack))
	require.Equal(t, dbgtest.MainFile+":"+strconv.Itoa(varsLine(t, src, `throw ParseError("string is empty"`))+"  raise", stack[0].Value)
	require.Equal(t, dbgtest.MainFile+":"+strconv.Itoa(varsLine(t, src, "try { raise() }"))+"  main", stack[1].Value)
	require.Equal(t, "<builtin>  $main", stack[2].Value)
	for _, f := range stack {
		require.Equal(t, debugger.KindElement, f.Kind)
		require.True(t, f.ReadOnly)
		require.Zero(t, f.Handle)
	}

	// A thrown string is the message of an error of the root type, with no data, so it
	// has no child for it.
	text := env.local("text")
	require.Equal(t, "boom", text.Value)
	require.Equal(t, 3, text.NamedCount)
	require.Equal(t, []string{"message", "type", "stack"}, varsNames(env.children(text.Handle)))
	require.Equal(t, `"boom"`, env.child(text, "message").Value)
	require.Equal(t, "error.Error", env.child(text, "type").Value)

	// An error that a native function returned, wrapped with the root type, has its text
	// for the message, the root type and no data, and the native frame in the stack.
	native := env.local("native")
	require.Equal(t, "native failed", native.Value)
	require.Equal(t, []string{"message", "type", "stack"}, varsNames(env.children(native.Handle)))
	require.Equal(t, `"native failed"`, env.child(native, "message").Value)
	stack = env.children(env.child(native, "stack").Handle)
	require.True(t, strings.HasPrefix(stack[0].Value, "<builtin>  "), stack[0].Value)
	require.Equal(t, dbgtest.MainFile+":"+strconv.Itoa(varsLine(t, src, "try { dbg.fail() }"))+"  main", stack[1].Value)
	env.finish()
}

// A structure that contains itself is safe: nothing is expanded until it is asked
// for, one level at a time, and each level has its own handle and evaluate name.
func TestVariablesCyclicStructuresExpandLazily(t *testing.T) {
	src := `
import "dbg"

func main() {
	var xs = [1]
	xs[0] = xs
	var m = {}
	m.me = m
	var a = [0]
	var b = [a]
	a[0] = b
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)

	xs := env.local("xs")
	require.Equal(t, "list(1) [list(1)]", xs.Value)
	m := env.local("m")
	require.Equal(t, "map(1) {me: map(1)}", m.Value)
	a := env.local("a")
	require.Equal(t, "list(1) [list(1)]", a.Value)

	// Ten levels down a list that contains itself: the name grows, each handle is new.
	seen := map[debugger.Handle]bool{xs.Handle: true}
	level := xs
	name := "xs"
	for range 10 {
		level = env.child(level, "[0]")
		name += "[0]"
		require.Equal(t, name, level.EvaluateName)
		require.Equal(t, "list(1) [list(1)]", level.Value)
		require.NotZero(t, level.Handle)
		require.False(t, seen[level.Handle], "level %s has its own handle", name)
		seen[level.Handle] = true
	}

	level = m
	name = "m"
	for range 10 {
		level = env.child(level, "me")
		name += ".me"
		require.Equal(t, name, level.EvaluateName)
		require.Equal(t, "map(1) {me: map(1)}", level.Value)
	}

	// Two lists that contain each other.
	level = a
	for range 6 {
		level = env.child(level, "[0]")
		require.Equal(t, "list(1) [list(1)]", level.Value)
	}
	env.finish()
}

// An error and a collection that hold each other, as a program builds them: an error
// carries a collection as its data, is thrown and caught, and then the collection holds
// the error that was caught, as an element, as the value of an entry or as a key.
// Rendering them ends: the summary of an error is its message, so a collection that
// holds one shows it as that, and the data of the error is the collection, which is
// expanded only when it is asked for.
func TestVariablesErrorAndCollectionHoldingEachOther(t *testing.T) {
	tests := []struct {
		name, holder, link string
		summary            string            // of the collection
		children           map[string]string // of the collection
	}{
		{
			"list element", "[1]", "holder[0] = err",
			"list(1) [boom]", map[string]string{"[0]": "boom"},
		},
		{
			"map value", "{}", "holder.me = err",
			"map(1) {me: boom}", map[string]string{"me": "boom"},
		},
		{
			"map key", "{}", "holder[err] = 1",
			"map(1) {[boom]: 1}", map[string]string{"[boom]": "1"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src := `
import "dbg"
import "error"

func main() {
	var holder = ` + tc.holder + `
	var err = nil
	try { throw error.Error("boom", holder) } catch e { err = e }
	` + tc.link + `
	dbg.pause()
	dbg.tick()
}
`
			env := varsStart(t, src)
			holder := env.local("holder")
			require.Equal(t, tc.summary, holder.Value)
			require.Equal(t, tc.children, varsValues(env.children(holder.Handle)))

			err := env.local("err")
			require.Equal(t, "boom", err.Value)
			data := env.child(err, "data")
			require.Equal(t, tc.summary, data.Value)
			require.Equal(t, tc.children, varsValues(env.children(data.Handle)))
			env.finish()
		})
	}
}

// The variables of a scope that hold values the debugger created for its own use do
// not crash it: a box on the IL stack holds a value, which can be expanded.
func TestVariablesBoxChildrenOfCollections(t *testing.T) {
	src := `
import "dbg"

func main() {
	var items = [1, [2, 3]]
	var fn = func() { return items }
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	il := env.vars(env.top(), debugger.ScopeILStack)
	box := varsFind(t, il, "2 local items")
	require.Equal(t, "box(list(2) [1, list(2)])", box.Value)
	require.Equal(t, "local &List", box.Type)
	content := env.child(box, "value")
	require.Equal(t, "list(2) [1, list(2)]", content.Value)
	require.Equal(t, "List", content.Type)
	require.Equal(t, debugger.KindField, content.Kind)
	require.False(t, content.ReadOnly)
	require.Equal(t, []string{"[0]", "[1]"}, varsNames(env.children(content.Handle)))
	env.finish()
}

// The rendering takes a format, which is threaded through every summary: asking for
// one changes nothing that does not apply it, and the calls accept it.
func TestVariablesTakeAFormat(t *testing.T) {
	src := `
import "dbg"

func main() {
	var xs = [255, [1]]
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	format := debugger.WithFormat(debugger.ValueFormat{Hex: true})
	scope := env.scope(env.top(), debugger.ScopeLocals)
	plain, err := env.e.Children(scope.Handle, 0, 0)
	require.NoError(t, err)
	hex, err := env.e.Children(scope.Handle, 0, 0, format)
	require.NoError(t, err)
	require.Equal(t, varsNames(plain), varsNames(hex))
	elems, err := env.e.Children(plain[0].Handle, 0, 0, format)
	require.NoError(t, err)
	require.Equal(t, []string{"[0]", "[1]"}, varsNames(elems))
	set, err := env.e.SetChild(plain[0].Handle, "[0]", varsInt(1), format)
	require.NoError(t, err)
	require.Equal(t, "[0]", set.Name)
	env.finish()
}

// The accessors that the VM gives for a closure: its function, whose debug table
// names the captures, and the boxes of its captures, in the order of the table, as a
// copy of the list that is not the closure's own.
func TestClosureAccessors(t *testing.T) {
	src := `
import "dbg"

func main() {
	var a = 1
	var b = "two"
	var cl = func() { return b + len(a) }
	var none = func() { return 1 }
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	closures := map[string]*vm.Closure{}
	require.NoError(t, env.e.WhileStopped(func(debugger.StopInfo) {
		co, ok := env.s.VM().DebugCurrentCoroutine()
		require.True(t, ok)
		df, err := co.Frame(0)
		require.NoError(t, err)
		info, err := df.Info()
		require.NoError(t, err)
		for _, name := range []string{"cl", "none"} {
			slot := env.s.LocalSlot(info.Fn, name)
			value, err := df.Var(vm.VarOrigin{Kind: vm.OriginLocal, Index: slot})
			require.NoError(t, err)
			closure, isClosure := value.(*vm.Closure)
			require.True(t, isClosure, "%s is a %T", name, value)
			closures[name] = closure
		}
	}))

	closure := closures["cl"]
	fn := closure.DebugFn()
	require.NotNil(t, fn)
	info := fn.DebugInfo()
	require.Equal(t, "$anon", info.Name)
	require.Len(t, info.Captures, 2)

	// Capture i of the table is box i of the closure.
	want := map[string]string{"a": "1", "b": `"two"`}
	caps := closure.DebugCaptures()
	require.Len(t, caps, 2)
	for i, c := range info.Captures {
		require.Equal(t, i, c.Index)
		content, err := caps[i].DebugGet()
		require.NoError(t, err)
		require.Equal(t, want[c.Name], varsSummary(content), c.Name)
	}

	// The slice is a copy: changing it does not change the closure, whose boxes are
	// the same cells.
	caps[0] = vm.ValueRef{}
	again := closure.DebugCaptures()
	require.NotNil(t, again[0].Ref)
	require.Equal(t, closure.DebugCaptures(), again)

	// A closure with no captures has none.
	require.Empty(t, closures["none"].DebugCaptures())
	require.NotNil(t, closures["none"].DebugFn())
	env.finish()
}
