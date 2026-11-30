package tests

import (
	"strings"
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// This file tests Debugger.OnNativeCall and VM.SetNativeCallHook: the hook that
// the VM calls before a native function runs, when the debugger has asked for it.
// The programs call the natives of the probe package of debugger_error_test.go,
// whose names are stable.

// nativeCall is what the OnNativeCall hook saw about one call.
type nativeCall struct {
	name string

	// fn is what DebugCurrent reported, depth the number of frames on the call
	// stack, stack what GetStackInfo returned, and args the arguments of the top
	// frame, the native function's.
	fn    *vm.Fn
	depth int
	stack []vm.FrameInfo
	args  []string

	// out is what the program had written when the hook was called.
	out string

	coroutine uint32
	gid       uint64
}

// nativeLog is an OnNativeCall callback that logs every call.
type nativeLog struct {
	out *strings.Builder

	mu    sync.Mutex
	calls []nativeCall
}

func (l *nativeLog) onNativeCall(m *vm.VM, fn vm.Callable) {
	co := hookCoroutine(m)
	c := nativeCall{
		name:      calleeName(fn),
		depth:     co.NumFrames(),
		stack:     m.GetStackInfo(),
		coroutine: co.ID(),
		gid:       goroutineID(),
	}
	c.fn, _ = m.DebugCurrent()

	// The arguments the caller passed, which are the top frame's, the native
	// function's.
	top := hookFrame(m, 0)
	info, err := top.Info()
	if err != nil {
		panic(err)
	}
	for i := range info.NArg {
		a, err := top.Slot(vm.SlotArg, i)
		if err != nil {
			panic(err)
		}
		c.args = append(c.args, vm.ToString(a))
	}
	if l.out != nil {
		c.out = l.out.String()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, c)
}

func (l *nativeLog) list() []nativeCall {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]nativeCall(nil), l.calls...)
}

// probeCalls returns the calls that are of the natives of the probe package, in
// order. The calls of other natives, such as print, are left out: the names of the
// standard library are not the business of these tests.
func probeCalls(calls []nativeCall) []nativeCall {
	var of []nativeCall
	for _, c := range calls {
		if strings.HasPrefix(c.name, "tests.") {
			of = append(of, c)
		}
	}
	return of
}

// runNativeLogged runs code with a debugger that logs the native calls, and with
// the hook turned on.
func runNativeLogged(t *testing.T, code string) (probeRun, []nativeCall, *recordingDebugger) {
	t.Helper()
	prog := compileProbe(t, code)
	out := &strings.Builder{}
	log := &nativeLog{out: out}
	d := &recordingDebugger{onNativeCall: log.onNativeCall}
	m := newHookVM(prog, out, d)
	m.SetNativeCallHook(true)
	err := m.Run(nil)
	run := probeRun{out: strings.TrimSpace(out.String()), err: err}
	return run, log.list(), d
}

// While the flag is off, which is how every VM starts, the hook is not called,
// whatever the program does, with a debugger attached or not.
func TestOnNativeCallNotCalledWhileTheFlagIsOff(t *testing.T) {
	const code = `
		probe.nop(1)
		print(len([1, 2, 3]))
		probe.call(probe.nop)
		for v in probe.iter() {
			print(v)
		}
	`
	for _, tc := range []struct {
		name  string
		setup func(m *vm.VM)
	}{
		{"never set", func(m *vm.VM) {}},
		{"set and cleared", func(m *vm.VM) {
			m.SetNativeCallHook(true)
			m.SetNativeCallHook(false)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := compileProbe(t, code)
			d := &recordingDebugger{recordNatives: true}
			run := runProbe(prog, d, tc.setup)
			require.NoError(t, run.err)
			require.Equal(t, "3\n1\n2\n3", run.out)
			require.Zero(t, d.natives.Load())
			require.Empty(t, eventsOfKind(d.snapshot(), hookNative))
		})
	}
}

// Without a debugger the flag does nothing: there is no one to call, and the
// program runs as it does without the flag.
func TestOnNativeCallWithoutDebugger(t *testing.T) {
	prog := compileProbe(t, `
		probe.nop(1)
		print(len([1, 2, 3]))
	`)
	run := runProbe(prog, nil, func(m *vm.VM) {
		m.SetNativeCallHook(true)
	})
	require.NoError(t, run.err)
	require.Equal(t, "3", run.out)
}

// The flag and the debugger can be set in either order.
func TestOnNativeCallFlagBeforeDebugger(t *testing.T) {
	prog := compileProbe(t, `probe.nop(1)`)

	out := &strings.Builder{}
	log := &nativeLog{out: out}
	m := vm.NewVM(prog)
	m.SetNativeCallHook(true)
	m.SetDebugger(&recordingDebugger{onNativeCall: log.onNativeCall})
	require.NoError(t, m.Run(nil))
	require.Len(t, probeCalls(log.list()), 1)
}

// With the flag on, the hook is called once for each call of a native function,
// with its frame on the call stack on top, its arguments on the operand stack, and
// the function identifiable by name. It is called before the function runs.
func TestOnNativeCallOncePerCall(t *testing.T) {
	run, calls, d := runNativeLogged(t, `
		probe.nop(1, "a")
		print("between")
		probe.nop()
		probe.nop(nil, true, 3.5)
	`)
	require.NoError(t, run.err)
	require.Equal(t, "between", run.out)

	// Every call is announced once, the calls of the standard library, print here,
	// like the others.
	require.Equal(t, int64(len(calls)), d.natives.Load())

	nop := probeCalls(calls)
	require.Len(t, nop, 3)
	for _, c := range nop {
		require.Equal(t, "tests.probeNop", c.name)

		// The frames: $main, main, and the native function's.
		require.Equal(t, 3, c.depth)
		require.Len(t, c.stack, 3)
		require.Equal(t, "tests.probeNop", c.stack[0].Func)
		require.Empty(t, c.stack[0].Filename)
		require.Equal(t, "main", c.stack[1].Func)
		require.Equal(t, "$main", c.stack[2].Func)
		require.Nil(t, c.fn, "the top frame is not a Bag3l function")

		require.Equal(t, uint32(1), c.coroutine)
	}
	require.Equal(t, []string{"1", "a"}, nop[0].args)
	require.Empty(t, nop[1].args)
	require.Equal(t, []string{"<nil>", "true", "3.5"}, nop[2].args)

	// The calls are announced in the order of the program: the call of print, the
	// first that is not a probe call, is between the first and the second of the
	// probe calls. The hook for it comes before print writes, and the hook for the
	// next call after.
	var probeAt []int
	printAt := -1
	for i, c := range calls {
		if strings.HasPrefix(c.name, "tests.") {
			probeAt = append(probeAt, i)
		} else if printAt < 0 {
			printAt = i
		}
	}
	require.Len(t, probeAt, 3)
	require.Greater(t, printAt, probeAt[0])
	require.Less(t, printAt, probeAt[1])
	require.Equal(t, []string{"between"}, calls[printAt].args)
	require.Empty(t, calls[printAt].out, "the hook runs before the function")
	require.Equal(t, "between", strings.TrimSpace(calls[probeAt[1]].out), "print has run")
}

// Every way the VM has to call a native function is announced: a call
// instruction, a call from native code, a call in a pipeline, a call from a
// defer, and a call of a native iterator as a value.
func TestOnNativeCallEveryCallPath(t *testing.T) {
	for _, tc := range []struct {
		name  string
		code  string
		names []string // The probe natives that are called, in order.
		depth []int    // The depth of the call stack of each.
		args  [][]string
	}{
		{
			name:  "call instruction",
			code:  `probe.nop(1)`,
			names: []string{"tests.probeNop"},
			depth: []int{3},
			args:  [][]string{{"1"}},
		},
		{
			name: "call from native code",
			code: `probe.call(probe.nop)`,
			// probeCall is on the stack when it calls probeNop.
			names: []string{"tests.probeCall", "tests.probeNop"},
			depth: []int{3, 4},
			args:  [][]string{{"<func>"}, nil},
		},
		{
			name:  "call from a callback of native code",
			code:  `probe.call(func() { probe.nop(2) })`,
			names: []string{"tests.probeCall", "tests.probeNop"},
			depth: []int{3, 5}, // $main, main, probeCall, the closure, probeNop.
			args:  [][]string{{"<func>"}, {"2"}},
		},
		{
			name:  "pipeline",
			code:  `1 | probe.nop`,
			names: []string{"tests.probeNop"},
			depth: []int{3},
			args:  [][]string{{"1"}},
		},
		{
			name:  "pipeline with arguments",
			code:  `1 | probe.nop(2)`,
			names: []string{"tests.probeNop"},
			depth: []int{3},
			args:  [][]string{{"1", "2"}},
		},
		{
			name:  "defer",
			code:  `defer probe.nop(3)`,
			names: []string{"tests.probeNop"},
			depth: []int{4}, // $main, main, the thunk, probeNop.
			args:  [][]string{{"3"}},
		},
		{
			name: "native iterator called as a value",
			code: `
				var it = probe.iter()
				it()
				it()
			`,
			names: []string{"tests.probeIter", "tests.(*probeCounter).Next-fm", "tests.(*probeCounter).Next-fm"},
			depth: []int{3, 3, 3},
			args:  [][]string{nil, nil, nil},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run, calls, _ := runNativeLogged(t, tc.code)
			require.NoError(t, run.err)

			probes := probeCalls(calls)
			require.Len(t, probes, len(tc.names))
			for i, c := range probes {
				require.Equal(t, tc.names[i], c.name, "call %d", i)
				require.Equal(t, tc.depth[i], c.depth, "depth of call %d", i)
				require.Equal(t, tc.args[i], c.args, "arguments of call %d", i)
			}
		})
	}
}

// The next function of a native iterator that a for loop (or next, or native
// code) advances is not announced: the VM calls it directly and not through the
// call path. A call of the iterator as a value is (above).
func TestOnNativeCallNativeIteratorAdvancedByALoopIsNotAnnounced(t *testing.T) {
	run, calls, _ := runNativeLogged(t, `
		for v in probe.iter() {
			print(v)
		}
	`)
	require.NoError(t, run.err)
	require.Equal(t, "1\n2\n3", run.out)

	// probeIter is called to make the iterator. Its next function is called four
	// times, by next, which the loop calls: three values and the end. None of them
	// is announced, while the call of next itself is.
	probes := probeCalls(calls)
	require.Len(t, probes, 1)
	require.Equal(t, "tests.probeIter", probes[0].name)

	var nexts int
	for _, c := range calls {
		if strings.Contains(c.name, "next") && !strings.Contains(c.name, "probeCounter") {
			nexts++
		}
	}
	require.Equal(t, 4, nexts, "calls of next")
}

// The hook is called on the fiber of the coroutine that makes the call.
func TestOnNativeCallRunsOnTheCallingCoroutine(t *testing.T) {
	prog := compileProbe(t, `
		import "co"
		func other() {
			probe.nop("other")
		}
		probe.nop("main")
		co.start(other)
		probe.nop("main again")
	`)
	out := &strings.Builder{}
	log := &nativeLog{out: out}
	d := &recordingDebugger{onNativeCall: log.onNativeCall, recordNatives: true}
	m := newHookVM(prog, out, d)
	m.SetNativeCallHook(true)
	require.NoError(t, m.Run(nil))

	var startGID = map[uint32]uint64{}
	for _, e := range d.snapshot() {
		if e.kind == hookStart {
			startGID[e.id] = e.gid
		}
	}
	require.Len(t, startGID, 2)

	probes := probeCalls(log.list())
	require.Len(t, probes, 3)
	for i, wantID := range []uint32{1, 2, 1} {
		require.Equal(t, wantID, probes[i].coroutine, "call %d", i)
		require.Equal(t, startGID[wantID], probes[i].gid, "call %d runs on the coroutine's goroutine", i)
	}
}

// The flag can be turned off from inside the hook, and the next call is not
// announced.
func TestOnNativeCallTurnedOffFromTheHook(t *testing.T) {
	prog := compileProbe(t, `
		probe.nop(1)
		probe.nop(2)
		probe.nop(3)
	`)
	d := &recordingDebugger{recordNatives: true}
	d.onNativeCall = func(m *vm.VM, fn vm.Callable) {
		m.SetNativeCallHook(false)
	}
	run := runProbe(prog, d, func(m *vm.VM) { m.SetNativeCallHook(true) })
	require.NoError(t, run.err)
	require.Equal(t, int64(1), d.natives.Load(), "only the first call is announced")
}

// The flag can be turned on from inside another hook, and the calls after that
// are announced: here a catch block's calls, once OnError has turned it on.
func TestOnNativeCallTurnedOnFromAnotherHook(t *testing.T) {
	prog := compileProbe(t, `
		probe.nop(0)
		try {
			throw "x"
		} catch e {
			probe.nop(1)
			probe.nop(2)
		}
		probe.nop(3)
	`)
	out := &strings.Builder{}
	log := &nativeLog{out: out}
	d := &recordingDebugger{onNativeCall: log.onNativeCall}
	d.onError = func(m *vm.VM, err *vm.RuntimeError) {
		m.SetNativeCallHook(true)
	}
	m := newHookVM(prog, out, d)
	require.NoError(t, m.Run(nil))

	// Not the call before the error, and all the ones after it.
	var args []string
	for _, c := range probeCalls(log.list()) {
		args = append(args, c.args...)
	}
	require.Equal(t, []string{"1", "2", "3"}, args)
}

// The flag is read for every call, so a hook can switch it on and off around a
// part of the program: here an OnTrap hook turns it on only for the second of
// three calls, and the second is the only one announced. The trap sees the
// instruction that is about to run, and the calls to probe.nop are the OpCall
// instructions of main.
func TestOnNativeCallToggledAroundACall(t *testing.T) {
	prog := compileProbe(t, `
		probe.nop(1)
		probe.nop(2)
		probe.nop(3)
	`)
	mainFn := namedFn(t, prog, "main")

	out := &strings.Builder{}
	log := &nativeLog{out: out}
	calls := 0
	d := &recordingDebugger{
		onNativeCall: log.onNativeCall,
		onTrap: func(m *vm.VM, n int64) {
			fn, ip := m.DebugCurrent()
			if fn != mainFn || mainFn.Instrs()[ip].Op() != vm.OpCall {
				return
			}
			calls++
			m.SetNativeCallHook(calls == 2)
		},
	}
	m := newHookVM(prog, out, d)
	m.SetDebugTrap(true)
	require.NoError(t, m.Run(nil))

	var args []string
	for _, c := range probeCalls(log.list()) {
		args = append(args, c.args...)
	}
	require.Equal(t, []string{"2"}, args)
}
