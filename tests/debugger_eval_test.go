package tests

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	"github.com/stretchr/testify/require"
)

// This file tests VM.DebugEval, the executor of the debugger's expressions: seven
// scenarios (a pure evaluation, a sleep, a coroutine start, a runtime error, a stack
// overflow, a cancellation, and a world where every coroutine is blocked) and the
// cases around them. The tests that need a clock (sleep, timeouts) are in
// debugger_eval_synctest_test.go; they share the rig below.
//
// The rig plays the part of the debugger engine, without it. It runs
// a program that calls the natives of the builtin package dbg:
//
//	dbg.park(f...)   stops the world, offering f... to the test: the closures to
//	                 evaluate. They are closures of the program, which capture its
//	                 variables, as the closure of an expression does.
//	dbg.offer(f...)  offers f... without stopping.
//	dbg.gate(name)   blocks in native code, as a coroutine waiting for I/O does,
//	                 until the test opens the gate (rig.openGate).
//	dbg.mark(...)    appends a line to the log, which the test reads at the end.
//	dbg.boom()       panics, as a bug in a native function does.
//	dbg.cancel()     cancels the context of the evaluation in progress, from inside
//	                 it (rig.cancelWith).
//	dbg.spin(n)      keeps the goroutine busy for n microseconds, without blocking.
//	dbg.nested()     calls DebugEval from inside an evaluation and returns the text
//	                 of the error it got.
//	dbg.twice()      blocks twice in a row in native code, which waits for the
//	                 context to be cancelled (or an hour) each time.
//	dbg.inject()     injects an error into the program (SignalError).
//	dbg.add(n)       adds n to a counter and returns the sum: a read-modify-write that
//	                 no stop can fall in the middle of, which a global of the program is
//	                 not (a trap can stop the program between the load and the store).
//
// The world is stopped in one of three ways, which differ in who
// calls DebugEval and in what state the world is:
//
//   - modeParkedFiber: the program calls dbg.park, and a coroutine is parked in the
//     OnNativeCall hook for it, as in a debugger hook: it called Hold and waits
//     for commands. DebugEval runs on the goroutine of that coroutine, as the
//     hook's command loop would do it.
//   - modeParkedController: the same stop, and DebugEval runs on another goroutine,
//     as a request handler would.
//   - modeIdle: every coroutine is blocked in native code (dbg.park blocks instead
//     of calling a hook), and the test, which holds the scheduler, calls DebugEval
//     on its own goroutine.

// evalMode says who calls DebugEval, and in what state the world is.
type evalMode int

const (
	modeParkedFiber evalMode = iota
	modeParkedController
	modeIdle
)

func (m evalMode) String() string {
	switch m {
	case modeParkedFiber:
		return "parked-fiber"
	case modeParkedController:
		return "parked-controller"
	case modeIdle:
		return "idle"
	default:
		return fmt.Sprintf("evalMode(%d)", int(m))
	}
}

var evalModes = []evalMode{modeParkedFiber, modeParkedController, modeIdle}

// forEachEvalMode runs test as a subtest for each of the modes.
func forEachEvalMode(t *testing.T, test func(t *testing.T, mode evalMode)) {
	t.Helper()
	for _, mode := range evalModes {
		t.Run(mode.String(), func(t *testing.T) { test(t, mode) })
	}
}

// syncBuilder is a strings.Builder that can be written and read from different
// goroutines.
type syncBuilder struct {
	mu sync.Mutex
	b  strings.Builder
}

func (w *syncBuilder) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (w *syncBuilder) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// isClosed reports whether the channel is closed, without waiting.
func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// evalRig is a program with the natives of dbg, and the controller of its stop.
type evalRig struct {
	t    *testing.T
	mode evalMode
	prog *vm.Program
	m    *vm.VM
	d    *recordingDebugger
	out  *syncBuilder

	// parkFn is the native function dbg.park, which the OnNativeCall hook
	// recognizes.
	parkFn *vm.NativeFn

	// idleOpenAtStop is true if the idle channel of the hold was open when the
	// world was stopped, as it must be with a coroutine parked in a hook.
	idleOpenAtStop bool

	// held is true while the test, in the idle mode, holds the scheduler.
	held       bool
	resumeOnce sync.Once

	mu        sync.Mutex
	logged    []string
	vmErrors  []error // What the VM logged: the errors that coroutines ended with.
	gates     map[string]chan struct{}
	gatesOpen map[string]bool
	offered   []vm.Value
	cancel    context.CancelFunc
	sum       int64

	parked chan struct{} // The program is stopped.
	resume chan struct{} // Closed to let it go on.
	cmds   chan func()   // Commands for the parked coroutine's goroutine.
	atGate chan string   // The gates that coroutines have entered.
	done   chan error    // What Run returned.
}

// newEvalRig compiles the program src, whose entry point is main.b3, and makes the
// VM for it. Run it with start.
func newEvalRig(t *testing.T, mode evalMode, src string) *evalRig {
	t.Helper()

	r := &evalRig{
		t:         t,
		mode:      mode,
		d:         &recordingDebugger{},
		out:       &syncBuilder{},
		gates:     map[string]chan struct{}{},
		gatesOpen: map[string]bool{},
		parked:    make(chan struct{}, 1),
		resume:    make(chan struct{}),
		cmds:      make(chan func()),
		atGate:    make(chan string, 32),
		done:      make(chan error, 1),
	}
	r.prog = r.compile(src)
	r.parkFn = findNative(t, r.prog, "dbg", "park")

	r.m = newHookVM(r.prog, r.out, r.d)
	r.m.SetNativeCallHook(true)
	r.m.SetErrLoggerForTest(func(err error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.vmErrors = append(r.vmErrors, err)
	})
	r.d.onNativeCall = r.onNativeCall
	t.Cleanup(r.abandon)
	return r
}

// abandon ends whatever the program is still doing, so that a test that failed
// halfway does not leave goroutines behind, which a synctest bubble does not
// tolerate. It is harmless after a program that ended normally.
func (r *evalRig) abandon() {
	r.m.SignalError(errors.New("the test was abandoned"))
	if r.held {
		r.held = false
		r.m.DebugRelease()
	}
	r.resumeOnce.Do(func() { close(r.resume) })

	r.mu.Lock()
	defer r.mu.Unlock()
	for name, gate := range r.gates {
		if !r.gatesOpen[name] {
			r.gatesOpen[name] = true
			close(gate)
		}
	}
}

// findNative returns the native function name of the builtin package pkg.
func findNative(t *testing.T, prog *vm.Program, pkg, name string) *vm.NativeFn {
	t.Helper()
	for _, p := range prog.Packages {
		if p.Name != pkg {
			continue
		}
		fn, ok := p.Literals[p.Symbols[name]].(*vm.NativeFn)
		require.True(t, ok, "%s.%s is not a native function", pkg, name)
		return fn
	}
	require.FailNow(t, "no such package", pkg)
	return nil
}

func (r *evalRig) compile(src string) *vm.Program {
	r.t.Helper()

	c := compiler.New()
	lib.RegisterAll(c)
	c.RegisterBuiltins("dbg", r.exports())

	memFS := fs.NewMem()
	memFS.Put("main.b3", []byte(src))
	c.SetFS(memFS)

	prog, err := c.Compile("main.b3")
	require.NoError(r.t, err)
	return prog
}

func (r *evalRig) exports() export.Exports {
	return export.Exports{
		{N: "park", T: export.Func, F: r.parkNative},
		{N: "offer", T: export.Func, F: r.offerNative},
		{N: "gate", T: export.Func, F: r.gateNative},
		{N: "mark", T: export.Func, F: r.markNative},
		{N: "boom", T: export.Func, F: r.boomNative},
		{N: "cancel", T: export.Func, F: r.cancelNative},
		{N: "spin", T: export.Func, F: r.spinNative},
		{N: "nested", T: export.Func, F: r.nestedNative},
		{N: "twice", T: export.Func, F: r.twiceNative},
		{N: "inject", T: export.Func, F: r.injectNative},
		{N: "add", T: export.Func, F: r.addNative},
	}
}

// start runs the program on a goroutine of its own.
func (r *evalRig) start() {
	go func() { r.done <- r.m.Run(nil) }()
}

// wait returns what Run returned. The program must be going to end.
func (r *evalRig) wait() error {
	return <-r.done
}

// stop returns when the world is stopped, with the scheduler held. The offered
// closures are those of the dbg.park that stopped it.
func (r *evalRig) stop() {
	r.t.Helper()

	select {
	case <-r.parked:
	case err := <-r.done:
		require.FailNow(r.t, "the program ended before it stopped", "Run returned %v", err)
	}
	if r.mode == modeIdle {
		idle := r.m.DebugHold()
		r.held = true
		require.True(r.t, isClosed(idle), "every coroutine is blocked: the idle channel is closed")
	} else {
		require.True(r.t, r.idleOpenAtStop, "a coroutine is parked in a hook: the idle channel is open")
	}
}

// release lets the program go on. The hold is released by the hook that took it, or
// by the test in the idle mode, which took its own.
func (r *evalRig) release() {
	if r.held {
		r.held = false
		r.m.DebugRelease()
	}
	r.resumeOnce.Do(func() { close(r.resume) })
}

// finish releases the program and checks that it ended without an error.
func (r *evalRig) finish() {
	r.t.Helper()
	r.release()
	require.NoError(r.t, r.wait())
}

// do runs fn with the world stopped, on the goroutine the mode prescribes: the
// parked coroutine's own for modeParkedFiber, the test's for the others. fn must
// not fail the test (a hook is on a fiber): it records what it saw. A panic in it
// fails the test.
func (r *evalRig) do(fn func(m *vm.VM)) {
	r.t.Helper()

	if r.mode != modeParkedFiber {
		fn(r.m)
		return
	}
	finished := make(chan string, 1)
	r.cmds <- func() {
		defer func() {
			p := recover()
			if p != nil {
				finished <- fmt.Sprintf("%v\n%s", p, debug.Stack())
				return
			}
			finished <- ""
		}()
		fn(r.m)
	}
	panicked := <-finished
	require.Empty(r.t, panicked, "the command panicked")
}

// onNativeCall is the hook of the call of dbg.park, in the parked modes: it
// records the closures, and stops the world.
func (r *evalRig) onNativeCall(m *vm.VM, fn vm.Callable) {
	if r.mode == modeIdle || fn != vm.Callable(r.parkFn) {
		return
	}
	r.setOffered(nativeFrameArgs(m))

	// What a hook does to stop the world. The coroutine is the active fiber and
	// stays so: it does not call Block, so the idle channel stays open.
	idle := m.DebugHold()
	r.idleOpenAtStop = !isClosed(idle)
	r.parked <- struct{}{}
	for {
		select {
		case cmd := <-r.cmds:
			cmd()
		case <-r.resume:
			m.DebugRelease()
			return
		}
	}
}

// nativeFrameArgs returns the arguments of the native function that the running
// hook is in, which are the slots of its frame.
func nativeFrameArgs(m *vm.VM) []vm.Value {
	fr := hookFrame(m, 0)
	args := make([]vm.Value, mustInfo(fr).NArg)
	for i := range args {
		args[i] = mustSlot(fr, vm.SlotArg, i)
	}
	return args
}

func (r *evalRig) setOffered(values []vm.Value) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.offered = append([]vm.Value(nil), values...)
}

// callable returns the ith closure that the program offered.
func (r *evalRig) callable(i int) vm.Value {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	require.Less(r.t, i, len(r.offered), "the program offered %d closures", len(r.offered))
	return r.offered[i]
}

// The natives of dbg.

func (r *evalRig) parkNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	if r.mode != modeIdle {
		// The hook did the stopping, before the call.
		return evalPadValues(nil, nret), nil
	}

	// Block in native code, like a coroutine waiting for I/O.
	r.setOffered(args)
	var err error
	m.Block(func(ctx context.Context) {
		r.parked <- struct{}{}
		select {
		case <-r.resume:
		case <-ctx.Done():
			err = ctx.Err()
		}
	})
	return evalPadValues(nil, nret), err
}

func (r *evalRig) offerNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	r.setOffered(args)
	return evalPadValues(nil, nret), nil
}

func (r *evalRig) gateChan(name string) chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	g, ok := r.gates[name]
	if !ok {
		g = make(chan struct{})
		r.gates[name] = g
	}
	return g
}

func (r *evalRig) gateNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	name := args[0].String()
	gate := r.gateChan(name)
	var err error
	m.Block(func(ctx context.Context) {
		r.atGate <- name
		select {
		case <-gate:
		case <-ctx.Done():
			err = ctx.Err()
		}
	})
	return evalPadValues(nil, nret), err
}

// openGate lets the coroutines that wait at the gate go on, which makes their
// blocking function return. The world being held, they wait to be dispatched.
func (r *evalRig) openGate(name string) {
	gate := r.gateChan(name)
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.gatesOpen[name] {
		r.gatesOpen[name] = true
		close(gate)
	}
}

// waitAtGate returns when a coroutine has entered the gate, and says which.
func (r *evalRig) waitAtGate() string {
	return <-r.atGate
}

func (r *evalRig) markNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	words := make([]string, len(args))
	for i, a := range args {
		words[i] = vm.ToString(a)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.logged = append(r.logged, strings.Join(words, " "))
	return evalPadValues(nil, nret), nil
}

// log returns the lines that the program marked.
func (r *evalRig) log() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.logged...)
}

// loggedErrors returns the errors that the VM logged.
func (r *evalRig) loggedErrors() []error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]error(nil), r.vmErrors...)
}

func (r *evalRig) boomNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	panic("boom from a native function")
}

// cancelWith makes dbg.cancel cancel the context that cancel belongs to.
func (r *evalRig) cancelWith(cancel context.CancelFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancel = cancel
}

func (r *evalRig) cancelNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	r.mu.Lock()
	cancel := r.cancel
	r.mu.Unlock()
	if cancel == nil {
		return nil, errors.New("dbg.cancel: no context to cancel")
	}
	cancel()
	return evalPadValues(nil, nret), nil
}

// spinNative keeps the goroutine busy for as many microseconds as its argument.
// It is not a blocking operation: the coroutine stays the active fiber.
func (r *evalRig) spinNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	n, ok := args[0].(vm.Int)
	if !ok {
		return nil, errors.New("dbg.spin: the duration is not an int")
	}
	deadline := time.Now().Add(time.Duration(n.Int64()) * time.Microsecond)
	for time.Now().Before(deadline) {
	}
	return evalPadValues(nil, nret), nil
}

// nestedNative calls DebugEval from inside an evaluation, with the closure that is
// its argument, and returns the text of the error: there must be one.
func (r *evalRig) nestedNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	_, err := m.DebugEval(context.Background(), args[0], nil, 0)
	if err == nil {
		return nil, errors.New("dbg.nested: the nested evaluation did not fail")
	}
	return evalPadValues([]vm.Value{vm.NewString(err.Error())}, nret), nil
}

// twiceNative blocks twice in a row in native code, each time until the context
// of the blocking operation is cancelled, or an hour has passed, as a native
// function that reads in chunks does. It returns the error of the second.
func (r *evalRig) twiceNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	var err error
	for range 2 {
		err = nil
		m.Block(func(ctx context.Context) {
			select {
			case <-ctx.Done():
				err = ctx.Err()
			case <-time.After(time.Hour):
			}
		})
	}
	return evalPadValues(nil, nret), err
}

// injectNative injects an error into the program, as the debugger does to
// terminate it, from inside the program. The error has a type, so that a try of
// the program can catch it: a plain one would be a fault, which ends the program.
func (r *evalRig) injectNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	m.SignalError(vm.WrapError(nil, errInjectedByTheProgram, nil))
	return evalPadValues(nil, nret), nil
}

// errInjectedByTheProgram is the Go error of the error dbg.inject injects.
var errInjectedByTheProgram = errors.New("injected by the program")

func (r *evalRig) addNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	n, ok := args[0].(vm.Int)
	if !ok {
		return nil, errors.New("dbg.add: the number is not an int")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sum += n.Int64()
	return evalPadValues([]vm.Value{vm.NewInt(r.sum)}, nret), nil
}

// total returns the sum of what dbg.add added.
func (r *evalRig) total() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sum
}

// evalOutcome is what DebugEval returned.
type evalOutcome struct {
	rets []vm.Value
	err  error
}

// eval calls DebugEval with the callable, with the world stopped.
func (r *evalRig) eval(ctx context.Context, callable vm.Value, nret int) evalOutcome {
	r.t.Helper()
	return r.evalWith(ctx, callable, nil, nret)
}

// evalWith calls DebugEval with the callable and its arguments, with the world
// stopped.
func (r *evalRig) evalWith(ctx context.Context, callable vm.Value, args []vm.Value, nret int) evalOutcome {
	r.t.Helper()
	var out evalOutcome
	r.do(func(m *vm.VM) {
		out.rets, out.err = m.DebugEval(ctx, callable, args, nret)
	})
	return out
}

// evalOffered calls DebugEval with the ith closure that the program offered.
func (r *evalRig) evalOffered(ctx context.Context, i, nret int) evalOutcome {
	r.t.Helper()
	return r.eval(ctx, r.callable(i), nret)
}

// What the debugger sees of the program, to check that an evaluation left it as it
// found it.

type frameState struct {
	Name     string
	IP       int
	BP       int
	SP       int
	NArg     int
	ArgSlots int
	NLocals  int
	TryDepth int
	Defers   int
	Slots    []string
}

type coState struct {
	ID      uint32
	State   vm.CoroutineState
	Pending bool // An injected error that the coroutine has not raised yet.
	Frames  []frameState
}

type worldState struct {
	Cos []coState

	// Current is the coroutine that VM.co designates: the parked one, or a stale
	// one if every coroutine is blocked.
	Current   uint32
	CurrentOK bool
}

// captureWorld looks at every coroutine through the inspection API. It must run
// with the world stopped.
func captureWorld(m *vm.VM) worldState {
	var w worldState
	cur, ok := m.DebugCurrentCoroutine()
	w.Current, w.CurrentOK = cur.ID(), ok

	for _, co := range m.DebugCoroutines() {
		cs := coState{
			ID:      co.ID(),
			State:   co.Info().State,
			Pending: co.PendingErrForTest() != nil,
		}
		for _, fr := range co.Frames() {
			info := mustInfo(fr)
			fs := frameState{
				Name:     frameName(info),
				IP:       info.IP,
				BP:       info.BP,
				SP:       info.SP,
				NArg:     info.NArg,
				ArgSlots: info.ArgSlots,
				NLocals:  info.NLocals,
				TryDepth: info.TryDepth,
				Defers:   info.PendingDefers,
			}
			for _, s := range mustSlots(fr) {
				fs.Slots = append(fs.Slots, show(s.Value))
			}
			cs.Frames = append(cs.Frames, fs)
		}
		w.Cos = append(w.Cos, cs)
	}
	return w
}

// world returns captureWorld's view, with the world stopped.
func (r *evalRig) world() worldState {
	r.t.Helper()
	var w worldState
	r.do(func(m *vm.VM) { w = captureWorld(m) })
	return w
}

// Two outcomes of an evaluation of the same kind of thing.

// requireShown checks the values of an evaluation by what show renders.
func requireShown(t *testing.T, want []string, rets []vm.Value) {
	t.Helper()
	got := showAll(rets...)
	if len(want) == 0 {
		require.Empty(t, got)
		return
	}
	require.Equal(t, want, got)
}

// The first scenario: a pure evaluation. It returns the value, leaves the
// parked coroutine's state as it was (the coroutine of m.co, the frames, the
// registers and the slots), and a write through a captured variable or to a global
// is seen by the program when it goes on. Also what the results are like: a heap
// value survives the scratch coroutine, and nret is what VM.Call makes of it.
func TestDebugEvalPure(t *testing.T) {
	forEachEvalMode(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			var g = 1
			func work() {
				var x = 40
				dbg.park(
					func() { return x * 2 },
					func() { x = x + 2; return x },
					func() { return [x, x + 1] },
					func() { g = g + 10; return g },
					func() { return 1, 2 })
				dbg.mark("main:resumed", x, g)
			}
			work()
		`)
		r.start()
		r.stop()
		ctx := context.Background()

		// A pure evaluation: the state of the program is as it was.
		before := r.world()
		require.NotEmpty(t, before.Cos)
		res := r.evalOffered(ctx, 0, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"80"}, res.rets)
		require.Equal(t, before, r.world())
		require.False(t, r.m.DebugEvaluating())

		// It writes the variable of the frame that it captured: x is 42 for the
		// program afterwards.
		res = r.evalOffered(ctx, 1, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"42"}, res.rets)

		// A heap value: the list is the program's own, and outlives the scratch
		// coroutine.
		res = r.evalOffered(ctx, 2, 1)
		require.NoError(t, res.err)
		require.Len(t, res.rets, 1)
		list, ok := res.rets[0].(*vm.List)
		require.True(t, ok, "%T", res.rets[0])
		require.Equal(t, "[42 43]", vm.ToString(list))

		// A global.
		res = r.evalOffered(ctx, 3, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"11"}, res.rets)

		// The number of results is the one asked for, as with VM.Call: extra values
		// are dropped, and none are made up.
		res = r.evalOffered(ctx, 4, 2)
		require.NoError(t, res.err)
		requireShown(t, []string{"1", "2"}, res.rets)
		res = r.evalOffered(ctx, 4, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"1"}, res.rets)
		res = r.evalOffered(ctx, 4, 0)
		require.NoError(t, res.err)
		require.Empty(t, res.rets)
		res = r.evalOffered(ctx, 0, 2)
		require.Error(t, res.err, "a function that returns one value cannot be asked for two")
		require.Nil(t, res.rets)

		r.finish()
		require.Equal(t, []string{"main:resumed 42 11"}, r.log())
		require.Empty(t, r.loggedErrors())
	})
}

// The fourth scenario: the expression fails with a runtime error. The error
// is the scratch coroutine's: it is not recoverable, its trace is the evaluation's
// own, it is not the program's (nothing is logged and Run returns nil), a `throw`
// is an ordinary recoverable error that carries its message, and the next evaluation
// works.
func TestDebugEvalRuntimeError(t *testing.T) {
	forEachEvalMode(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			func work() {
				var x = 10
				dbg.park(
					func() { var z = 0; return x / z },
					func() { throw "boom" },
					func() { return x + 6 },
					func() { var n = nil; return n.field })
				dbg.mark("main:resumed", x)
			}
			work()
		`)
		r.start()
		r.stop()
		ctx := context.Background()
		before := r.world()

		res := r.evalOffered(ctx, 0, 1)
		require.ErrorIs(t, res.err, vm.ErrDivideByZero)
		require.Nil(t, res.rets)
		var rerr *vm.RuntimeError
		require.ErrorAs(t, res.err, &rerr)
		require.False(t, rerr.Recoverable(), "a runtime error is not recoverable")
		// The trace is the scratch coroutine's: the closure, and nothing of the
		// parked coroutine's work and $main.
		require.Len(t, rerr.Stack, 1)
		require.Equal(t, "$anon", rerr.Stack[0].Func)
		require.Equal(t, before, r.world())

		res = r.evalOffered(ctx, 1, 1)
		require.Error(t, res.err)
		require.ErrorAs(t, res.err, &rerr)
		require.True(t, rerr.Recoverable(), "a thrown error is recoverable")
		require.Equal(t, "boom", rerr.Message())
		require.Len(t, rerr.Stack, 1)
		require.Equal(t, before, r.world())

		// A fault of the language, here a field of nil, is one too.
		res = r.evalOffered(ctx, 3, 1)
		require.Error(t, res.err)
		require.ErrorAs(t, res.err, &rerr)
		require.False(t, rerr.Recoverable())
		require.Equal(t, before, r.world())

		// The next evaluation is not affected.
		res = r.evalOffered(ctx, 2, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"16"}, res.rets)

		// The failures were the evaluation's, not the program's.
		r.finish()
		require.Equal(t, []string{"main:resumed 10"}, r.log())
		require.Empty(t, r.loggedErrors())
	})
}

// The fifth scenario: the expression overflows the stack. It is an error of
// the scratch coroutine, with its own call stack: the trace has the depth of the
// recursion and not the parked coroutine's frames, a try cannot catch it, the
// program is as it was, and the next evaluation works.
func TestDebugEvalStackOverflow(t *testing.T) {
	forEachEvalMode(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			func inf(n) { return 1 + inf(n + 1) }
			func work() {
				var x = 4
				dbg.park(
					func() { return inf(0) },
					func() { try { return inf(0) } catch e { return -1 } },
					func() { return 5 })
				dbg.mark("main:resumed", x)
			}
			work()
		`)
		r.start()
		r.stop()
		ctx := context.Background()
		before := r.world()

		for _, i := range []int{0, 1} {
			res := r.evalOffered(ctx, i, 1)
			require.ErrorIs(t, res.err, vm.ErrStackOverflow, "closure %d", i)
			require.Nil(t, res.rets, "not caught by the try of closure %d", i)
			var rerr *vm.RuntimeError
			require.ErrorAs(t, res.err, &rerr)
			require.False(t, rerr.Recoverable())

			// The evaluation's own call stack: the recursion, and the closure at the
			// bottom, where the parked coroutine's work and $main would be.
			require.Greater(t, len(rerr.Stack), 10000)
			require.Equal(t, "$anon", rerr.Stack[len(rerr.Stack)-1].Func)
			for _, f := range rerr.Stack[:len(rerr.Stack)-1] {
				require.Equal(t, "inf", f.Func)
			}
			require.Equal(t, before, r.world())
		}

		res := r.evalOffered(ctx, 2, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"5"}, res.rets)

		r.finish()
		require.Equal(t, []string{"main:resumed 4"}, r.log())
		require.Empty(t, r.loggedErrors())
	})
}

// A program with a second coroutine, so that the state that a failed evaluation
// must leave alone is more than one stack. work stops the world with closures for
// every kind of failure and a good one.
const failuresProgram = `
	import "co"
	func inf(n) { return 1 + inf(n + 1) }
	func work() {
		var x = 10
		var items = [1, 2, 3]
		co.start(func() {
			var bgLocal = 7
			dbg.gate("bg")
			dbg.mark("bg:resumed", bgLocal)
		})
		dbg.park(
			func() { var z = 0; return x / z },
			func() { return inf(0) },
			func() { dbg.cancel(); while true { } },
			func() { dbg.boom(); return 1 },
			func() { x = x + 1; return x })
		dbg.mark("main:resumed", x, len(items))
	}
	work()
`

// Whatever way an evaluation fails (a runtime error, a stack overflow, an abort, a
// Go panic in a native function), the program is as it was: every coroutine has
// the same frames, registers, slots and state, no error is left pending for any,
// the VM logs nothing, and the program runs to its normal result when the stop
// ends. The checks are made after each failure.
func TestDebugEvalFailureLeavesTheProgramIntact(t *testing.T) {
	for _, tc := range []struct {
		name    string
		closure int
		check   func(t *testing.T, err error)
	}{
		{"runtime error", 0, func(t *testing.T, err error) {
			require.ErrorIs(t, err, vm.ErrDivideByZero)
		}},
		{"stack overflow", 1, func(t *testing.T, err error) {
			require.ErrorIs(t, err, vm.ErrStackOverflow)
		}},
		{"abort", 2, func(t *testing.T, err error) {
			require.ErrorIs(t, err, vm.ErrEvalAborted)
			require.ErrorIs(t, err, context.Canceled)
		}},
		{"go panic", 3, func(t *testing.T, err error) {
			require.ErrorContains(t, err, "panic during evaluation: boom from a native function")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			forEachEvalMode(t, func(t *testing.T, mode evalMode) {
				r := newEvalRig(t, mode, failuresProgram)
				r.start()
				// The coroutine that main started runs until it blocks, at its gate,
				// before main goes on to stop the world.
				require.Equal(t, "bg", r.waitAtGate())
				r.stop()

				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				r.cancelWith(cancel)

				before := r.world()
				require.Len(t, before.Cos, 2)
				for _, co := range before.Cos {
					require.False(t, co.Pending)
				}

				res := r.evalOffered(ctx, tc.closure, 1)
				require.Error(t, res.err)
				require.Nil(t, res.rets)
				tc.check(t, res.err)

				require.Equal(t, before, r.world())
				require.False(t, r.m.DebugEvaluating())

				// The VM is ready for another evaluation, which sees the program as it
				// was.
				res = r.evalOffered(context.Background(), 4, 1)
				require.NoError(t, res.err)
				requireShown(t, []string{"11"}, res.rets)

				// The program goes on, and ends as if nothing had happened.
				r.openGate("bg")
				r.finish()
				require.ElementsMatch(t, []string{"bg:resumed 7", "main:resumed 11 3"}, r.log())
				require.Empty(t, r.loggedErrors(), "nothing is logged, and Run returned nil")
			})
		})
	}
}

// evalCounters is how many times the VM called each of the hooks that an
// evaluation disables, as the fake counted them.
type evalCounters struct {
	traps, breaks, errors, natives int64
}

func countersOf(d *recordingDebugger) evalCounters {
	return evalCounters{
		traps:   d.traps.Load(),
		breaks:  d.breaks.Load(),
		errors:  d.errors.Load(),
		natives: d.natives.Load(),
	}
}

// Breakpoints, stepping, error stops and native call stops are disabled during an
// evaluation (spec 11.2): with the trap bit set, the native call hook on, and a
// breakpoint patched into a function that the evaluation calls, the VM does not
// call OnTrap, OnError or OnNativeCall, for the scratch coroutine nor for the
// program coroutine it starts. It does call OnBreak at the patched site, because
// only the debugger knows the original instruction, and the hook, which follows
// the rule of DebugEvaluating, returns at once: the evaluation does not stop, and
// its result is right. OnCoroutineStart and OnCoroutineExit are called for the
// coroutine that the evaluation started, and with DebugEvaluating true, and not for
// the scratch coroutine. All of it works as before once the evaluation is over.
func TestDebugEvalDisablesTheStops(t *testing.T) {
	forEachEvalMode(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			import "co"
			func helper(n) {
				var y = n * 2
				return y + 1
			}
			func work() {
				var x = 5
				dbg.park(
					func() { return helper(x) },
					func() { var z = 0; return x / z },
					func() { return len("abc") },
					func() { co.start(func() { dbg.mark("child") }); return 1 })
				try { throw "after" } catch e { dbg.mark("caught") }
				dbg.mark("resumed", helper(7))
			}
			work()
		`)

		// The breakpoint is in helper, which the program calls twice: from the first
		// evaluation, and from work after the stop.
		helper := namedFn(t, r.prog, "helper")
		site := scopeStart(t, helper, "y")
		r.d.patch(helper, site)
		defer r.d.unpatch(helper, site)

		// OnBreak follows the rule: the hook that stops the world when it is called
		// outside an evaluation (here it only notes it) does not do it inside one.
		type breakCall struct {
			evaluating bool
			currentOK  bool
		}
		var mu sync.Mutex
		var breakCalls []breakCall
		r.d.onBreak = func(m *vm.VM, fn *vm.Fn, ip int) {
			_, ok := m.DebugCurrentCoroutine()
			mu.Lock()
			defer mu.Unlock()
			breakCalls = append(breakCalls, breakCall{evaluating: m.DebugEvaluating(), currentOK: ok})
		}

		r.start()
		r.stop()
		ctx := context.Background()

		// The program is being stepped, and the VM calls the hook of native calls.
		r.m.SetDebugTrap(true)
		before := countersOf(r.d)

		res := r.evalOffered(ctx, 0, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"11"}, res.rets)

		res = r.evalOffered(ctx, 1, 1)
		require.ErrorIs(t, res.err, vm.ErrDivideByZero)

		res = r.evalOffered(ctx, 2, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"3"}, res.rets)

		res = r.evalOffered(ctx, 3, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"1"}, res.rets)

		after := countersOf(r.d)
		require.Equal(t, before.traps, after.traps, "no trap during an evaluation")
		require.Equal(t, before.errors, after.errors, "no error stop during an evaluation")
		require.Equal(t, before.natives, after.natives, "no native call stop during an evaluation")
		require.Equal(t, before.breaks+1, after.breaks, "OnBreak is called at the patched site")
		mu.Lock()
		require.Equal(t, []breakCall{{evaluating: true, currentOK: false}}, breakCalls,
			"the hook knows it is in an evaluation, and its coroutine is not one of the program's")
		mu.Unlock()

		// The coroutine that the evaluation started has run, and has finished: its
		// hooks were called, with DebugEvaluating true. The scratch coroutines, which
		// took the ids 2 to 5 (an evaluation each), have none: the child is 6.
		var starts, exits []hookEvent
		for _, e := range r.d.snapshot() {
			switch e.kind {
			case hookStart:
				starts = append(starts, e)
			case hookCoExit:
				exits = append(exits, e)
			}
		}
		require.Len(t, starts, 2)
		require.Equal(t, uint32(1), starts[0].id)
		require.False(t, starts[0].evaluating)
		require.Equal(t, uint32(6), starts[1].id)
		require.True(t, starts[1].evaluating)
		require.Equal(t, uint32(6), starts[1].cur, "the hook is on the child's own coroutine")
		require.Len(t, exits, 1)
		require.Equal(t, uint32(6), exits[0].id)
		require.True(t, exits[0].evaluating)
		require.NoError(t, exits[0].err)

		// Afterwards the hooks are called as before: the bit is still set, and the
		// first trap clears it, to stop the flood.
		r.d.onTrap = func(m *vm.VM, n int64) { m.SetDebugTrap(false) }
		r.finish()
		require.Equal(t, []string{"child", "caught", "resumed 15"}, r.log())

		final := countersOf(r.d)
		require.Equal(t, after.traps+1, final.traps, "the first instruction after the stop is trapped")
		require.Equal(t, after.errors+1, final.errors, "the throw of the program is an error stop")
		require.Greater(t, final.natives, after.natives, "native calls are announced again")
		require.Equal(t, after.breaks+1, final.breaks, "the breakpoint is hit again")
		mu.Lock()
		require.Equal(t, breakCall{evaluating: false, currentOK: true}, breakCalls[1],
			"outside an evaluation OnBreak is not told so")
		mu.Unlock()

		events := r.d.snapshot()
		last := events[len(events)-1]
		require.Equal(t, hookExit, last.kind)
		require.False(t, last.evaluating)
		require.Empty(t, r.d.problemList())
	})
}

// The evaluation puts m.co back where it found it, before the coroutine that was
// parked goes on: the coroutine of the parked hook is the current
// one before and after, with the same frames and registers, and when every
// coroutine is blocked m.co is the stale pointer it was.
func TestDebugEvalRestoresTheCurrentCoroutine(t *testing.T) {
	forEachEvalMode(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			func work() {
				var x = 40
				dbg.park(func() { return x * 2 })
				dbg.mark("resumed", x)
			}
			work()
		`)
		r.start()
		r.stop()

		var before, after vm.DebugCoroutine
		var okBefore, okAfter bool
		var infoBefore, infoAfter vm.DebugCoroutineInfo
		r.do(func(m *vm.VM) {
			before, okBefore = m.DebugCurrentCoroutine()
			infoBefore = before.Info()
		})
		res := r.evalOffered(context.Background(), 0, 1)
		require.NoError(t, res.err)
		requireShown(t, []string{"80"}, res.rets)
		r.do(func(m *vm.VM) {
			after, okAfter = m.DebugCurrentCoroutine()
			infoAfter = after.Info()
		})

		require.True(t, okBefore)
		require.True(t, okAfter)
		require.Equal(t, uint32(1), before.ID(), "the main coroutine, parked or blocked, is the current one")
		require.True(t, before == after, "the same coroutine")
		require.Equal(t, infoBefore, infoAfter)

		r.finish()
		require.Equal(t, []string{"resumed 40"}, r.log())
	})
}

// A closure of nil, or of something that is not a function, fails the evaluation
// like any other: with a *RuntimeError, and the VM stays ready.
func TestDebugEvalCallableThatCannotBeCalled(t *testing.T) {
	r := newEvalRig(t, modeParkedController, `
		func work() {
			dbg.park(func() { return 1 })
		}
		work()
	`)
	r.start()
	r.stop()

	for _, callable := range []vm.Value{nil, vm.NewInt(3)} {
		res := r.eval(context.Background(), callable, 1)
		require.Error(t, res.err)
		var rerr *vm.RuntimeError
		require.ErrorAs(t, res.err, &rerr)
		require.False(t, rerr.Recoverable())
	}
	res := r.eval(context.Background(), nil, 1)
	require.ErrorIs(t, res.err, vm.ErrCannotCallNil)

	res = r.evalOffered(context.Background(), 0, 1)
	require.NoError(t, res.err)
	requireShown(t, []string{"1"}, res.rets)
	r.finish()
}

// Only one evaluation runs at a time. A second call, from another goroutine or from
// a native function that the evaluation called, returns ErrEvalInProgress without
// running its closure, and DebugEvaluating tells while one is in progress.
func TestDebugEvalIsNotReentrant(t *testing.T) {
	t.Run("nested", func(t *testing.T) {
		forEachEvalMode(t, func(t *testing.T, mode evalMode) {
			r := newEvalRig(t, mode, `
				func work() {
					dbg.park(
						func() { return dbg.nested(func() { dbg.mark("nested:ran"); return 1 }) },
						func() { return 2 })
				}
				work()
			`)
			r.start()
			r.stop()

			res := r.evalOffered(context.Background(), 0, 1)
			require.NoError(t, res.err)
			require.Len(t, res.rets, 1)
			require.Contains(t, vm.ToString(res.rets[0]), vm.ErrEvalInProgress.Error())
			require.False(t, r.m.DebugEvaluating())

			// The nested call left nothing behind.
			res = r.evalOffered(context.Background(), 1, 1)
			require.NoError(t, res.err)
			requireShown(t, []string{"2"}, res.rets)

			r.finish()
			require.Empty(t, r.log(), "the nested closure did not run")
		})
	})

	t.Run("concurrent", func(t *testing.T) {
		forEachEvalMode(t, func(t *testing.T, mode evalMode) {
			r := newEvalRig(t, mode, `
				func work() {
					dbg.park(
						func() { dbg.gate("eval"); return 1 },
						func() { dbg.mark("second:ran"); return 2 })
				}
				work()
			`)
			r.start()
			r.stop()
			first, second := r.callable(0), r.callable(1)

			// The first evaluation is blocked in native code, at its gate.
			require.False(t, r.m.DebugEvaluating())
			result := make(chan evalOutcome, 1)
			go func() { result <- r.eval(context.Background(), first, 1) }()
			require.Equal(t, "eval", r.waitAtGate())
			require.True(t, r.m.DebugEvaluating())

			// A second one, from this goroutine, is refused.
			rets, err := r.m.DebugEval(context.Background(), second, nil, 1)
			require.ErrorIs(t, err, vm.ErrEvalInProgress)
			require.Nil(t, rets)
			require.True(t, r.m.DebugEvaluating(), "the first one is still in progress")

			r.openGate("eval")
			res := <-result
			require.NoError(t, res.err)
			requireShown(t, []string{"1"}, res.rets)
			require.False(t, r.m.DebugEvaluating())

			// And now one is accepted.
			res = r.eval(context.Background(), second, 1)
			require.NoError(t, res.err)
			requireShown(t, []string{"2"}, res.rets)

			r.finish()
			require.Equal(t, []string{"second:ran"}, r.log())
		})
	})
}

// An evaluation after the program has exited does not run, and does not hang: it
// is ErrNotRunning, as it is before the program starts. Without a hold it panics,
// and leaves the VM usable.
func TestDebugEvalWhenTheProgramIsNotRunning(t *testing.T) {
	t.Run("after Run returned", func(t *testing.T) {
		r := newEvalRig(t, modeParkedController, `
			func work() {
				dbg.offer(func() { dbg.mark("eval:ran"); return 1 })
			}
			work()
		`)
		r.start()
		require.NoError(t, r.wait())
		callable := r.callable(0)

		r.m.DebugHold()
		defer r.m.DebugRelease()
		for range 2 {
			rets, err := r.m.DebugEval(context.Background(), callable, nil, 1)
			require.ErrorIs(t, err, vm.ErrNotRunning)
			require.Nil(t, rets)
			require.False(t, r.m.DebugEvaluating())
		}
		require.Empty(t, r.log(), "the closure did not run")
	})

	t.Run("before Run", func(t *testing.T) {
		r := newEvalRig(t, modeParkedController, `
			func work() {
				dbg.mark("ran")
			}
			work()
		`)
		ran := false
		callable := vm.NewNativeFn(func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			ran = true
			return nil, nil
		})

		r.m.DebugHold()
		defer r.m.DebugRelease()
		rets, err := r.m.DebugEval(context.Background(), callable, nil, 0)
		require.ErrorIs(t, err, vm.ErrNotRunning)
		require.Nil(t, rets)
		require.False(t, ran)
	})

	t.Run("without a hold", func(t *testing.T) {
		r := newEvalRig(t, modeParkedController, `
			func work() {
				dbg.mark("ran")
			}
			work()
		`)
		require.Panics(t, func() {
			_, _ = r.m.DebugEval(context.Background(), vm.NewNativeFn(nil), nil, 0)
		})
		require.False(t, r.m.DebugEvaluating(), "the panic does not leave an evaluation in progress")

		// The VM is as usable as a VM that does not run: a hold, and ErrNotRunning.
		r.m.DebugHold()
		defer r.m.DebugRelease()
		_, err := r.m.DebugEval(context.Background(), vm.NewNativeFn(nil), nil, 0)
		require.ErrorIs(t, err, vm.ErrNotRunning)
	})
}

// An evaluation whose context is done before it begins does not run: whatever the
// context says is in the error, with ErrEvalAborted, and nothing the closure would
// have done has happened.
func TestDebugEvalAlreadyCancelled(t *testing.T) {
	errCause := errors.New("the user pressed Ctrl-C")

	for _, tc := range []struct {
		name string
		ctx  func() context.Context
		is   []error
	}{
		{"canceled", func() context.Context {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return ctx
		}, []error{context.Canceled}},
		{"deadline", func() context.Context {
			ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
			defer cancel()
			return ctx
		}, []error{context.DeadlineExceeded}},
		{"cause", func() context.Context {
			ctx, cancel := context.WithCancelCause(context.Background())
			cancel(errCause)
			return ctx
		}, []error{errCause, context.Canceled}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			forEachEvalMode(t, func(t *testing.T, mode evalMode) {
				r := newEvalRig(t, mode, `
					func work() {
						var x = 1
						dbg.park(func() { dbg.mark("eval:ran"); x = 2; return x })
						dbg.mark("resumed", x)
					}
					work()
				`)
				r.start()
				r.stop()
				before := r.world()
				counters := countersOf(r.d)

				res := r.evalOffered(tc.ctx(), 0, 1)
				require.ErrorIs(t, res.err, vm.ErrEvalAborted)
				for _, target := range tc.is {
					require.ErrorIs(t, res.err, target)
				}
				require.Nil(t, res.rets)
				require.False(t, r.m.DebugEvaluating())
				require.Equal(t, before, r.world())
				require.Equal(t, counters, countersOf(r.d), "nothing ran")

				// The VM is ready for the next one, which is not affected by it.
				res = r.evalOffered(context.Background(), 0, 1)
				require.NoError(t, res.err)
				requireShown(t, []string{"2"}, res.rets)

				r.finish()
				require.Equal(t, []string{"eval:ran", "resumed 2"}, r.log(),
					"the closure ran once, in the second evaluation")
			})
		})
	}
}

// evalAsync calls DebugEval in the background, for a test that has something to do
// while the evaluation runs. The callable is taken before, on the test's goroutine.
func (r *evalRig) evalAsync(ctx context.Context, callable vm.Value, nret int) <-chan evalOutcome {
	result := make(chan evalOutcome, 1)
	go func() { result <- r.eval(ctx, callable, nret) }()
	return result
}

// waitForLog returns when the program has marked line.
func (r *evalRig) waitForLog(line string) {
	waitUntil(func() bool { return slices.Contains(r.log(), line) })
}

// An evaluation that never blocks is aborted by cancelling its context: the
// scratch coroutine surfaces the abort at its next instruction, and a try in the
// expression cannot swallow it. The error says it was an abort and why, is not
// recoverable and carries the stack where the scratch coroutine raised it. The
// parked program is as it was.
func TestDebugEvalAbortWhileComputing(t *testing.T) {
	for _, tc := range []struct {
		name    string
		closure int
	}{
		{"busy loop", 0},
		{"busy loop in a try", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			forEachEvalMode(t, func(t *testing.T, mode evalMode) {
				r := newEvalRig(t, mode, `
					func work() {
						var x = 1
						dbg.park(
							func() { dbg.mark("eval:start"); while true { } },
							func() {
								try {
									dbg.mark("eval:start")
									while true { }
								} catch e {
									dbg.mark("eval:caught")
									return 7
								}
							})
						dbg.mark("resumed", x)
					}
					work()
				`)
				r.start()
				r.stop()
				before := r.world()

				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				result := r.evalAsync(ctx, r.callable(tc.closure), 1)
				r.waitForLog("eval:start")
				require.True(t, r.m.DebugEvaluating())
				cancel()

				res := <-result
				require.ErrorIs(t, res.err, vm.ErrEvalAborted)
				require.ErrorIs(t, res.err, context.Canceled)
				require.Nil(t, res.rets, "an abort never returns a success")
				var rerr *vm.RuntimeError
				require.ErrorAs(t, res.err, &rerr)
				require.False(t, rerr.Recoverable(), "a try cannot catch an abort")
				require.NotEmpty(t, rerr.Stack, "the stack is that of the scratch coroutine, where it raised it")
				require.Equal(t, "$anon", rerr.Stack[len(rerr.Stack)-1].Func)
				require.False(t, r.m.DebugEvaluating())
				require.Equal(t, before, r.world())

				r.finish()
				require.Equal(t, []string{"eval:start", "resumed 1"}, r.log(), "the catch block did not run")
				require.Empty(t, r.loggedErrors())
			})
		})
	}
}

// An abort that arrives as the evaluation completes gives one outcome or the other,
// the result or the abort, and nothing else: it does not leak into the next
// evaluation, nor into the program, which goes on and ends normally.
func TestDebugEvalAbortRacingWithCompletion(t *testing.T) {
	forEachEvalMode(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			func work() {
				var x = 3
				dbg.park(
					func(n) {
						dbg.cancel()
						dbg.spin(n)
						return 7
					},
					func() { return x + 1 })
				dbg.mark("resumed", x)
			}
			work()
		`)
		r.start()
		r.stop()
		before := r.world()

		// The abort is requested by the closure, which then keeps busy for a number of
		// microseconds that grows from one evaluation to the next before it returns,
		// so that the goroutine that delivers the abort lands anywhere from before
		// the closure ends to after the evaluation has.
		var succeeded, aborted int
		for i := range 300 {
			ctx, cancel := context.WithCancel(context.Background())
			r.cancelWith(cancel)
			res := r.evalWith(ctx, r.callable(0), []vm.Value{vm.NewInt(int64(i / 3))}, 1)
			cancel()

			if res.err == nil {
				requireShown(t, []string{"7"}, res.rets)
				succeeded++
				continue
			}
			require.ErrorIs(t, res.err, vm.ErrEvalAborted)
			require.ErrorIs(t, res.err, context.Canceled)
			require.Nil(t, res.rets)
			aborted++

			// Whatever the outcome, nothing is left pending for the program.
			require.Equal(t, before, r.world())
		}
		t.Logf("%s: %d succeeded, %d aborted", mode, succeeded, aborted)

		// An evaluation after all that is not hit by an abort that came late.
		r.cancelWith(func() {})
		for range 20 {
			res := r.evalOffered(context.Background(), 1, 1)
			require.NoError(t, res.err)
			requireShown(t, []string{"4"}, res.rets)
		}
		require.Equal(t, before, r.world())

		// Nor is the program.
		r.finish()
		require.Equal(t, []string{"resumed 3"}, r.log())
		require.Empty(t, r.loggedErrors())
	})
}

// A SignalError while the world is stopped (the engine's terminate) fails every
// coroutine, the one that is blocked too, and none of them runs another statement
// once the stop ends.
func TestSignalErrorWhileStopped(t *testing.T) {
	forEachEvalMode(t, func(t *testing.T, mode evalMode) {
		errTerm := errors.New("terminated")

		r := newEvalRig(t, mode, `
			import "co"
			func work() {
				co.start(func() {
					dbg.gate("bg")
					dbg.mark("bg:resumed")
				})
				dbg.park(func() { return 1 })
				dbg.mark("main:resumed")
			}
			work()
		`)
		r.start()
		require.Equal(t, "bg", r.waitAtGate())
		r.stop()

		r.m.SignalError(errTerm)
		r.release()

		require.ErrorIs(t, r.wait(), errTerm)
		require.Empty(t, r.log(), "no coroutine runs another statement")
	})
}

// An error injected while an evaluation is blocked fails it, with that error, and
// reaches the program's coroutines as it does when the world is stopped and nothing
// is evaluating: the program ends with it, the evaluation's own statements after the
// blocking call do not run, and nor do the program's.
func TestDebugEvalTerminateDuringEvaluation(t *testing.T) {
	forEachEvalMode(t, func(t *testing.T, mode evalMode) {
		errTerm := errors.New("terminated")

		r := newEvalRig(t, mode, `
			import "co"
			func work() {
				co.start(func() {
					dbg.gate("bg")
					dbg.mark("bg:resumed")
				})
				dbg.park(func() { dbg.gate("eval"); dbg.mark("eval:continued"); return 1 })
				dbg.mark("main:resumed")
			}
			work()
		`)
		r.start()
		require.Equal(t, "bg", r.waitAtGate())
		r.stop()

		result := r.evalAsync(context.Background(), r.callable(0), 1)
		require.Equal(t, "eval", r.waitAtGate())
		r.m.SignalError(errTerm)

		res := <-result
		require.ErrorIs(t, res.err, errTerm)
		require.Nil(t, res.rets)
		var rerr *vm.RuntimeError
		require.ErrorAs(t, res.err, &rerr)
		require.True(t, rerr.Injected())
		require.False(t, r.m.DebugEvaluating())

		r.release()
		require.ErrorIs(t, r.wait(), errTerm)
		require.Empty(t, r.log(), "no statement runs after the terminate")
	})
}

// The scratch coroutine is invisible to the inspection API while the evaluation
// runs: the engine, from another goroutine, sees the program's coroutines as it did,
// the parked one still running and the others as they were, and no coroutine it has
// not heard of. VM.co is the scratch coroutine meanwhile, and DebugCurrentCoroutine
// reports none.
func TestDebugEvalIsInvisibleToTheInspectionAPI(t *testing.T) {
	forEachEvalMode(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			import "co"
			func work() {
				co.start(func() {
					dbg.gate("bg")
					dbg.mark("bg:resumed")
				})
				dbg.park(func() { dbg.gate("eval"); return 1 })
			}
			work()
		`)
		r.start()
		require.Equal(t, "bg", r.waitAtGate())
		r.stop()
		before := r.world()
		require.Len(t, before.Cos, 2)

		// The evaluation is blocked in native code, with the scratch coroutine, a
		// fiber of its own, inside it. The hook's goroutine, in the parked-fiber
		// mode, is the one that is calling DebugEval: the test looks from its own,
		// which the inspection API allows, since the coroutine that hit the stop is
		// parked and the world is held.
		result := r.evalAsync(context.Background(), r.callable(0), 1)
		require.Equal(t, "eval", r.waitAtGate())

		during := captureWorld(r.m)
		_, currentOK := r.m.DebugCurrentCoroutine()
		var ids []uint32
		for _, co := range during.Cos {
			ids = append(ids, co.ID)
		}
		require.Equal(t, []uint32{1, 2}, ids, "the program's coroutines, and not the scratch one")
		require.False(t, currentOK, "m.co is the scratch coroutine, which is not a coroutine of the program")
		require.Equal(t, before.Cos, during.Cos, "the program is as it was while the evaluation blocks")

		r.openGate("eval")
		res := <-result
		require.NoError(t, res.err)
		requireShown(t, []string{"1"}, res.rets)

		// And back.
		require.Equal(t, before, r.world())

		r.openGate("bg")
		r.finish()
	})
}

// An evaluation that races the exit of the program neither hangs nor panics: the
// idle channel of the hold closes when the last coroutine exits, and the engine that
// then evaluates either gets in before Run returns, and the evaluation runs to its
// end with Run waiting for it, or finds Run gone, and gets ErrNotRunning.
func TestDebugEvalRacingTheExitOfTheProgram(t *testing.T) {
	var ran, notRunning int
	for i := range 300 {
		r := newEvalRig(t, modeParkedController, `
			func main() {
				dbg.add(1)
			}
		`)
		started := make(chan struct{})
		r.d.onStart = func(m *vm.VM, id uint32) { close(started) }
		evaluated := false
		callable := vm.NewNativeFn(func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			evaluated = true
			return []vm.Value{vm.NewInt(1)}, nil
		})

		r.start()
		<-started
		for range i % 7 {
			runtime.Gosched()
		}

		idle := r.m.DebugHold()
		<-idle // The last coroutine has exited.
		rets, err := r.m.DebugEval(context.Background(), callable, nil, 1)
		if err == nil {
			requireShown(t, []string{"1"}, rets)
			require.True(t, evaluated)
			ran++
		} else {
			require.ErrorIs(t, err, vm.ErrNotRunning)
			require.Nil(t, rets)
			require.False(t, evaluated, "an evaluation that was refused did not run")
			notRunning++
		}
		require.False(t, r.m.DebugEvaluating())
		r.m.DebugRelease()

		require.NoError(t, r.wait())
	}
	t.Logf("%d ran, %d found the program gone", ran, notRunning)
}

// The engine evaluates from whichever hook stopped the world: the hook holds the
// scheduler, evaluates on its own goroutine, and lets go. It works from each kind of
// hook, whatever the coroutine was doing (about to run an instruction, about to
// call a native function, raising an error, starting, exiting), the coroutine of the
// hook is the current one again afterwards, and the program goes on as it would have
// without the evaluation: the error of an OnError stop still ends it.
func TestDebugEvalFromEachKindOfHook(t *testing.T) {
	const offering = `dbg.offer(func() { return 41 + 1 })`
	const marks = `
		func main() {
			` + offering + `
			dbg.mark("a")
			dbg.mark("b")
		}
	`
	const starting = `
		import "co"
		func main() {
			` + offering + `
			co.start(func() { dbg.mark("child") })
			dbg.mark("main")
		}
	`

	for _, tc := range []struct {
		name    string
		program string
		install func(t *testing.T, r *evalRig, evaluate func(m *vm.VM))
		wantRun error // What Run returns.
		wantLog []string
	}{
		{"OnTrap", marks, func(t *testing.T, r *evalRig, evaluate func(m *vm.VM)) {
			main := namedFn(t, r.prog, "main")
			site := opIPsOf(main, vm.OpCall)[1] // dbg.offer, dbg.mark("a"), dbg.mark("b").
			r.d.onTrap = func(m *vm.VM, n int64) {
				fn, ip := m.DebugCurrent()
				if fn == main && ip == site {
					m.SetDebugTrap(false)
					evaluate(m)
				}
			}
			r.m.SetDebugTrap(true)
		}, nil, []string{"a", "b"}},

		{"OnBreak", marks, func(t *testing.T, r *evalRig, evaluate func(m *vm.VM)) {
			main := namedFn(t, r.prog, "main")
			site := opIPsOf(main, vm.OpCall)[1]
			r.d.patch(main, site)
			t.Cleanup(func() { r.d.unpatch(main, site) })
			r.d.onBreak = func(m *vm.VM, fn *vm.Fn, ip int) { evaluate(m) }
		}, nil, []string{"a", "b"}},

		{"OnNativeCall", marks, func(t *testing.T, r *evalRig, evaluate func(m *vm.VM)) {
			evaluated := false
			r.d.onNativeCall = func(m *vm.VM, fn vm.Callable) {
				if !evaluated && strings.Contains(calleeName(fn), "markNative") {
					evaluated = true
					evaluate(m)
				}
			}
		}, nil, []string{"a", "b"}},

		{"OnError", `
			func main() {
				` + offering + `
				var z = 0
				dbg.mark("before")
				dbg.mark("after", 1 / z)
			}
		`, func(t *testing.T, r *evalRig, evaluate func(m *vm.VM)) {
			r.d.onError = func(m *vm.VM, err *vm.RuntimeError) { evaluate(m) }
		}, vm.ErrDivideByZero, []string{"before"}},

		{"OnCoroutineStart", starting, func(t *testing.T, r *evalRig, evaluate func(m *vm.VM)) {
			r.d.onStart = func(m *vm.VM, id uint32) {
				if id == 2 {
					evaluate(m)
				}
			}
		}, nil, []string{"child", "main"}},

		{"OnCoroutineExit", starting, func(t *testing.T, r *evalRig, evaluate func(m *vm.VM)) {
			r.d.onCoExit = func(m *vm.VM, id uint32, err error) {
				if id == 2 {
					evaluate(m)
				}
			}
		}, nil, []string{"child", "main"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newEvalRig(t, modeParkedFiber, tc.program)

			type outcome struct {
				evalOutcome
				sameCoroutine bool
			}
			var mu sync.Mutex
			var outcomes []outcome
			evaluate := func(m *vm.VM) {
				m.DebugHold()
				defer m.DebugRelease()

				before, okBefore := m.DebugCurrentCoroutine()
				rets, err := m.DebugEval(context.Background(), r.callable(0), nil, 1)
				after, okAfter := m.DebugCurrentCoroutine()

				mu.Lock()
				defer mu.Unlock()
				outcomes = append(outcomes, outcome{
					evalOutcome:   evalOutcome{rets: rets, err: err},
					sameCoroutine: okBefore && okAfter && before == after,
				})
			}
			tc.install(t, r, evaluate)

			r.start()
			err := r.wait()
			if tc.wantRun == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tc.wantRun, "the error that stopped the program still ends it")
			}
			require.Equal(t, tc.wantLog, r.log())
			require.Empty(t, r.d.problemList())

			mu.Lock()
			defer mu.Unlock()
			require.Len(t, outcomes, 1, "the hook evaluated once")
			require.NoError(t, outcomes[0].err)
			requireShown(t, []string{"42"}, outcomes[0].rets)
			require.True(t, outcomes[0].sameCoroutine, "the coroutine of the hook is the current one again")
		})
	}
}

// An evaluation throws an error that the program holds and has not thrown yet.
// The evaluation raises a copy: the program's error gets its stack, and the
// debugger is told, when the program throws it.
func TestDebugEvalThrowsAnErrorTheProgramHolds(t *testing.T) {
	forEachEvalMode(t, func(t *testing.T, mode evalMode) {
		r := newEvalRig(t, mode, `
			import "error"
			func work() {
				var held = error.Error("held")
				dbg.park(func() { throw held })
				throw held
			}
			work()
		`)
		r.start()
		r.stop()

		res := r.evalOffered(context.Background(), 0, 1)
		var evalErr *vm.RuntimeError
		require.ErrorAs(t, res.err, &evalErr)
		require.Equal(t, "held", evalErr.Message())
		require.Len(t, evalErr.Stack, 1, "the trace is the scratch coroutine's")
		toldBefore := r.d.errors.Load()

		r.release()
		var progErr *vm.RuntimeError
		require.ErrorAs(t, r.wait(), &progErr)
		require.NotSame(t, evalErr, progErr)
		require.Equal(t, "held", progErr.Message())
		require.Equal(t, "work", progErr.Stack[0].Func, "the trace is the program's")
		require.Equal(t, toldBefore+1, r.d.errors.Load(), "the debugger is told of the program's throw")
	})
}
