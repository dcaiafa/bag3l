package debugger_test

import (
	"context"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// The tests of the data breakpoints run programs that stop at a dbg.pause(), which is
// where a test finds the location to watch and sets the watchpoint (the vars* helpers of
// the data view tests), and then let them run to the change. The helpers of this file and
// of data_bp_*_test.go start with dbp.

// dbpAbsent stands for the value of a location that has none, in the summaries that a
// test compares.
const dbpAbsent = "<absent>"

// dbpNextStop returns the next Stopped event, which must come before the program ends. The
// events of coroutines, of continuing and of watchpoints that were removed are skipped:
// the tests that look at those look at the events themselves.
func dbpNextStop(t *testing.T, s *dbgtest.Session) debugger.Stopped {
	t.Helper()
	for {
		switch ev := s.NextEvent(0).(type) {
		case debugger.Stopped:
			return ev
		case debugger.CoroutineStarted, debugger.CoroutineExited, debugger.Continued,
			debugger.WatchpointRemoved:
		default:
			t.Fatalf("the program ended without stopping: %v", ev)
		}
	}
}

// dbpResume continues the program and returns its next stop.
func dbpResume(t *testing.T, env *varsEnv) debugger.Stopped {
	t.Helper()
	require.NoError(t, env.e.Continue())
	stop := dbpNextStop(t, env.s)
	env.co = stop.CoroutineID
	return stop
}

// dbpTarget returns the target of the variable of the scope of the innermost frame.
func dbpTarget(t *testing.T, env *varsEnv, scope debugger.ScopeKind, name string) debugger.WatchTarget {
	t.Helper()
	target, err := env.e.WatchTargetOfChild(env.scopeHandle(scope), name)
	require.NoError(t, err, "watching %s", name)
	return target
}

// dbpLocalTarget returns the target of a local variable or a parameter of the innermost
// frame.
func dbpLocalTarget(t *testing.T, env *varsEnv, name string) debugger.WatchTarget {
	t.Helper()
	return dbpTarget(t, env, debugger.ScopeLocals, name)
}

// dbpChildTarget returns the target of a child of a local variable of the innermost
// frame: an element of a list or an entry of a map.
func dbpChildTarget(t *testing.T, env *varsEnv, local, child string) debugger.WatchTarget {
	t.Helper()
	target, err := env.e.WatchTargetOfChild(env.local(local).Handle, child)
	require.NoError(t, err, "watching %s %s", local, child)
	return target
}

// dbpExprTarget returns the target of an lvalue in the innermost frame.
func dbpExprTarget(t *testing.T, env *varsEnv, text string) debugger.WatchTarget {
	t.Helper()
	target, err := env.e.WatchTargetOfExpr(context.Background(), env.top().ID, text)
	require.NoError(t, err, "watching %s", text)
	return target
}

// dbpWatch sets the watchpoints, replacing what there was, and returns them, which must
// all be verified.
func dbpWatch(t *testing.T, env *varsEnv, targets ...debugger.WatchTarget) []debugger.Breakpoint {
	t.Helper()
	bps, err := env.e.SetDataBreakpoints(targets)
	require.NoError(t, err)
	require.Len(t, bps, len(targets))
	for _, bp := range bps {
		require.True(t, bp.Verified, "%s", bp.Message)
		require.Equal(t, debugger.BreakpointData, bp.Kind)
	}
	return bps
}

// dbpValue is the DataValue that a summary and a type stand for.
func dbpValue(summary, typ string) debugger.DataValue {
	if summary == dbpAbsent {
		return debugger.DataValue{Absent: true}
	}
	return debugger.DataValue{Value: summary, Type: typ}
}

// dbpRequireChange checks that the stop is a stop for the changes of the watchpoints, one
// for each id, in that order, in the coroutine: each change is the description, the old and
// the new value, which are summaries of ints, or dbpAbsent. The hit counts are one more.
func dbpRequireChange(
	t *testing.T,
	e *debugger.Engine,
	stop debugger.Stopped,
	co uint32,
	changes ...debugger.DataChange,
) {
	t.Helper()
	ids := make([]debugger.BreakpointID, len(changes))
	for i, c := range changes {
		ids[i] = c.ID
	}
	require.Equal(t, debugger.StopDataBreakpoint, stop.Reason)
	require.Equal(t, co, stop.CoroutineID)
	require.Equal(t, ids, stop.HitBreakpointIDs)
	require.Equal(t, changes, stop.Data)

	cur, ok := e.CurrentStop()
	require.True(t, ok)
	require.Equal(t, stop.Info(), cur)
}

// dbpChange is a DataChange of an int that became another.
func dbpChange(id debugger.BreakpointID, desc, old, new string) debugger.DataChange {
	return debugger.DataChange{
		ID:          id,
		Description: desc,
		Old:         dbpValue(old, "Int"),
		New:         dbpValue(new, "Int"),
	}
}

// dbpCase is a program that changes one location after its first pause, and where to
// find the location: each of the kinds a watchpoint can have, found from a variable or from
// an lvalue.
type dbpCase struct {
	name string
	src  string

	// find returns the target at the pause.
	find func(t *testing.T, env *varsEnv) debugger.WatchTarget

	// The target: its kind, what it is called and where it is.
	kind  debugger.WatchKind
	desc  string
	scope string

	// The change: from old to new, which stops the program in the function stopIn, in the
	// frame that the stop is in. A stopLine of 0 says that the line does not matter.
	old, new string
	stopLine string
}

// Every kind of location, found the way a client finds it: a local, a parameter, a
// capture, a lifted local, a global, an element and an entry from a variable of the data
// view, and an element and an entry from an lvalue. Each is changed by the program after
// the pause, and the program stops after the instruction that did it, with the old and the
// new value, in the coroutine that made the change; it runs to its end from there.
func TestWatchEachKindOfLocation(t *testing.T) {
	cases := []dbpCase{
		{
			name: "local",
			src: `
import "dbg"

func main() {
	var x = 1
	dbg.pause()
	dbg.tick()
	x = 2
	print("after")
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpLocalTarget(t, env, "x")
			},
			kind: debugger.WatchLocal, desc: "x", scope: "local of main",
			old: "1", new: "2", stopLine: `print("after")`,
		},
		{
			name: "parameter",
			src: `
import "dbg"

func work(a, b) {
	dbg.pause()
	dbg.tick()
	a = a + b
	print("after")
}

func main() {
	work(1, 2)
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpLocalTarget(t, env, "a")
			},
			kind: debugger.WatchParam, desc: "a", scope: "parameter of work",
			old: "1", new: "3", stopLine: `print("after")`,
		},
		{
			name: "local that a closure captured",
			src: `
import "dbg"

func main() {
	var n = 1
	var inc = func() { n = n + 1 }
	dbg.pause()
	dbg.tick()
	inc()
	print("after")
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpLocalTarget(t, env, "n")
			},
			kind: debugger.WatchLocal, desc: "n", scope: "local of main",
			old: "1", new: "2",
		},
		{
			name: "capture",
			src: `
import "dbg"

func main() {
	var count = 10
	var bump = func() {
		dbg.pause()
		dbg.tick()
		count = count + 5
		print("after")
	}
	bump()
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpTarget(t, env, debugger.ScopeCaptures, "count")
			},
			kind: debugger.WatchCapture, desc: "count", scope: "capture of <lambda>",
			old: "10", new: "15", stopLine: `print("after")`,
		},
		{
			name: "capture of a closure value",
			src: `
import "dbg"

func make() {
	var n = 1
	return func() { n = n + 10 }
}

func main() {
	var f = make()
	dbg.pause()
	dbg.tick()
	f()
	print("after")
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpChildTarget(t, env, "f", "n")
			},
			kind: debugger.WatchCapture, desc: "n", scope: "capture of a closure",
			old: "1", new: "11",
		},
		{
			name: "global",
			src: `
import "dbg"

var counter = 1

func main() {
	dbg.pause()
	dbg.tick()
	counter = 2
	print("after")
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpTarget(t, env, debugger.ScopeGlobals, "counter")
			},
			kind: debugger.WatchGlobal, desc: "counter", scope: "global of main",
			old: "1", new: "2", stopLine: `print("after")`,
		},
		{
			name: "list element",
			src: `
import "dbg"

func main() {
	var xs = [1, 2, 3]
	dbg.pause()
	dbg.tick()
	xs[1] = 20
	print("after")
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpChildTarget(t, env, "xs", "[1]")
			},
			kind: debugger.WatchElement, desc: "xs[1]", scope: "element of a list",
			old: "2", new: "20", stopLine: `print("after")`,
		},
		{
			name: "map entry",
			src: `
import "dbg"

func main() {
	var cfg = {retries: 3, name: "a"}
	dbg.pause()
	dbg.tick()
	cfg.retries = 4
	print("after")
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpChildTarget(t, env, "cfg", "retries")
			},
			kind: debugger.WatchEntry, desc: "cfg.retries", scope: "entry of a map",
			old: "3", new: "4", stopLine: `print("after")`,
		},
		{
			name: "element named by an lvalue",
			src: `
import "dbg"

func main() {
	var cfg = {retries: [5, 6]}
	var i = 0
	dbg.pause()
	dbg.tick()
	cfg.retries[1] = 60
	print("after")
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpExprTarget(t, env, "cfg.retries[i + 1]")
			},
			kind: debugger.WatchElement, desc: "cfg.retries[i + 1]", scope: "element of a list",
			old: "6", new: "60", stopLine: `print("after")`,
		},
		{
			name: "element counted from the end",
			src: `
import "dbg"

func main() {
	var xs = [1, 2, 3]
	dbg.pause()
	dbg.tick()
	xs[2] = 30
	print("after")
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpExprTarget(t, env, "xs[-1]")
			},
			kind: debugger.WatchElement, desc: "xs[-1]", scope: "element of a list",
			old: "3", new: "30", stopLine: `print("after")`,
		},
		{
			name: "entry named by an lvalue",
			src: `
import "dbg"

func main() {
	var m = {["a b"]: 1}
	dbg.pause()
	dbg.tick()
	m["a b"] = 9
	print("after")
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpExprTarget(t, env, `m["a b"]`)
			},
			kind: debugger.WatchEntry, desc: `m["a b"]`, scope: "entry of a map",
			old: "1", new: "9", stopLine: `print("after")`,
		},
		{
			name: "local named by an lvalue, changed by compound assignment",
			src: `
import "dbg"

func main() {
	var total = 10
	dbg.pause()
	dbg.tick()
	total += 5
	print("after")
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpExprTarget(t, env, "total")
			},
			kind: debugger.WatchLocal, desc: "total", scope: "local of main",
			old: "10", new: "15", stopLine: `print("after")`,
		},
		{
			name: "element changed by compound assignment",
			src: `
import "dbg"

func main() {
	var xs = [4, 5]
	dbg.pause()
	dbg.tick()
	xs[0] *= 3
	print("after")
}
`,
			find: func(t *testing.T, env *varsEnv) debugger.WatchTarget {
				return dbpChildTarget(t, env, "xs", "[0]")
			},
			kind: debugger.WatchElement, desc: "xs[0]", scope: "element of a list",
			old: "4", new: "12", stopLine: `print("after")`,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := varsStart(t, c.src)
			target := c.find(t, env)
			require.Equal(t, c.kind, target.Kind())
			require.Equal(t, c.desc, target.Description())
			require.Equal(t, c.scope, target.Scope())

			bps := dbpWatch(t, env, target)
			bp := bps[0]
			require.True(t, bp.Enabled)
			require.Zero(t, bp.HitCount)
			require.Equal(t, &debugger.WatchInfo{Kind: c.kind, Description: c.desc, Scope: c.scope}, bp.Watch)
			require.True(t, env.e.TrapForTest(), "an enabled watchpoint holds the trap")

			stop := dbpResume(t, env)
			dbpRequireChange(t, env.e, stop, 1, dbpChange(bp.ID, c.desc, c.old, c.new))
			require.Equal(t, 1, bpMustGet(t, env.e, bp.ID).HitCount)
			if c.stopLine != "" {
				where := engineStoppedAt(t, env.s)
				require.Equal(t, varsLine(t, c.src, c.stopLine), where.Line, "after the instruction that did it")
				require.True(t, where.Stmt)
			}

			env.finish()
			require.Equal(t, 2, engineCountStops(env.s.Events()), "the pause, and the change")
			require.False(t, env.e.TrapForTest())
		})
	}
}

// A change is found after a native function that mutates the list: the elements of a
// list that sort puts in order, and an index past the end of the list that a native function
// appends to, whose value is absent until then.
func TestWatchChangeByANativeFunction(t *testing.T) {
	src := `
import "dbg"

func main() {
	var xs = [3, 1, 2]
	dbg.pause()
	dbg.tick()
	sort(xs)
	print("sorted", xs)
	list.append(xs, 9)
	print("appended", xs)
}
`
	env := varsStart(t, src)
	first := dbpChildTarget(t, env, "xs", "[0]")
	past := dbpExprTarget(t, env, "xs[3]")
	bps := dbpWatch(t, env, first, past)

	stop := dbpResume(t, env)
	dbpRequireChange(t, env.e, stop, 1, dbpChange(bps[0].ID, "xs[0]", "3", "1"))
	require.Equal(t, varsLine(t, src, `print("sorted", xs)`), engineStoppedAt(t, env.s).Line)

	stop = dbpResume(t, env)
	dbpRequireChange(t, env.e, stop, 1, dbpChange(bps[1].ID, "xs[3]", dbpAbsent, "9"))
	require.Equal(t, varsLine(t, src, `print("appended", xs)`), engineStoppedAt(t, env.s).Line)

	env.finish()
	require.Equal(t, "sorted [1 2 3]\nappended [1 2 3 9]\n", env.s.Output())
}

// A change made by another coroutine is found when it is made, and the stop is the stop of
// the coroutine that made it.
func TestWatchChangeFromAnotherCoroutine(t *testing.T) {
	src := `
import "co"
import "dbg"

var g = 0

func worker() {
	g = 5
	print("worker done")
}

func main() {
	dbg.pause()
	dbg.tick()
	co.start(worker)
	print("main", g)
}
`
	env := varsStart(t, src)
	bps := dbpWatch(t, env, dbpTarget(t, env, debugger.ScopeGlobals, "g"))

	stop := dbpResume(t, env)
	dbpRequireChange(t, env.e, stop, 2, dbpChange(bps[0].ID, "g", "0", "5"))
	require.Equal(t, "worker", engineStoppedAt(t, env.s).Func)
	require.Equal(t, varsLine(t, src, `print("worker done")`), engineStoppedAt(t, env.s).Line)

	env.finish()
	require.Equal(t, "worker done\nmain 5\n", env.s.Output())
}

// Writing the value that is there is not a change: the same int, an int where a float of the
// same value was, and a global written with what it has. The next real change is found, and
// it is the only one, with the old value that the writes left.
func TestWatchSameValueWriteIsNotAChange(t *testing.T) {
	src := `
import "dbg"

var g = 1

func main() {
	var x = 1
	var xs = [1.0, 2]
	dbg.pause()
	dbg.tick()
	x = 1
	x = 2 - 1
	xs[0] = 1
	g = 1
	print("same")
	x = 3
	print("changed")
}
`
	env := varsStart(t, src)
	bps := dbpWatch(t, env,
		dbpLocalTarget(t, env, "x"),
		dbpChildTarget(t, env, "xs", "[0]"),
		dbpTarget(t, env, debugger.ScopeGlobals, "g"))

	stop := dbpResume(t, env)
	dbpRequireChange(t, env.e, stop, 1, dbpChange(bps[0].ID, "x", "1", "3"))
	require.Equal(t, varsLine(t, src, `print("changed")`), engineStoppedAt(t, env.s).Line)
	require.Equal(t, "same\n", env.s.Output(), "the same writes did not stop the program before print")

	for _, bp := range env.e.Breakpoints() {
		want := 0
		if bp.ID == bps[0].ID {
			want = 1
		}
		require.Equal(t, want, bp.HitCount, "watchpoint %d", bp.ID)
	}
	env.finish()
}

// An entry that is deleted is a change to absent, and one that is put back is a change from it.
func TestWatchDeletedMapEntry(t *testing.T) {
	src := `
import "dbg"

func main() {
	var m = {k: 1}
	dbg.pause()
	dbg.tick()
	maps.delete(m, "k")
	print("deleted")
	m.k = 7
	print("back")
}
`
	env := varsStart(t, src)
	bps := dbpWatch(t, env, dbpChildTarget(t, env, "m", "k"))

	stop := dbpResume(t, env)
	dbpRequireChange(t, env.e, stop, 1, dbpChange(bps[0].ID, "m.k", "1", dbpAbsent))
	require.Equal(t, varsLine(t, src, `print("deleted")`), engineStoppedAt(t, env.s).Line)

	stop = dbpResume(t, env)
	dbpRequireChange(t, env.e, stop, 1, dbpChange(bps[0].ID, "m.k", dbpAbsent, "7"))
	require.Equal(t, 2, bpMustGet(t, env.e, bps[0].ID).HitCount)
	env.finish()
}
