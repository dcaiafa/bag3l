package tests

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// This file tests the VM's side of the debugger: the trap bit, which makes the
// interpreter call Debugger.OnTrap before every instruction, and the hooks for
// coroutines starting and exiting and for the program exiting. The tests use a
// fake Debugger that records what the VM calls. Tests that need time to pass
// are in debugger_hooks_synctest_test.go, and the tests of OpBreak, which the
// fake also supports, are in debugger_break_test.go.

type hookKind string

const (
	hookTrap   hookKind = "trap"
	hookBreak  hookKind = "break"
	hookError  hookKind = "error"
	hookNative hookKind = "native"
	hookStart  hookKind = "start"
	hookCoExit hookKind = "coexit"
	hookExit   hookKind = "exit"
)

// hookEvent is a call that the VM made to a Debugger.
type hookEvent struct {
	kind hookKind

	// id is the coroutine id: for start and coexit the one the VM passed to the
	// hook, for a trap or a break the one of the coroutine that was running. It
	// is zero for exit.
	id uint32

	// cur is the id of the coroutine that the VM reports as the running one when
	// the hook is called. It must equal id.
	cur uint32

	// fn and ip are the function and the ip of the running coroutine's next
	// instruction, for start, trap, break and coexit. at is the function itself,
	// which fn names: unlike the name, it tells apart the anonymous functions.
	fn string
	ip int
	at *vm.Fn

	// err is what the VM passed to coexit, exit and error. For error it is the
	// *vm.RuntimeError.
	err error

	// callee is the name of the native function that the VM passed to native.
	callee string

	// gid is the goroutine the hook ran on.
	gid uint64

	// shuttingDown is VM.ShuttingDown() as seen by exit.
	shuttingDown bool

	// evaluating is VM.DebugEvaluating() as seen by the hook: true for a hook that
	// runs while a debugger evaluation does.
	evaluating bool
}

func (e hookEvent) String() string {
	switch e.kind {
	case hookTrap:
		return fmt.Sprintf("trap %d %s@%d", e.id, e.fn, e.ip)
	case hookBreak:
		return fmt.Sprintf("break %d %s@%d", e.id, e.fn, e.ip)
	case hookError:
		return fmt.Sprintf("error %d %s@%d", e.id, e.fn, e.ip)
	case hookNative:
		return fmt.Sprintf("native %d %s", e.id, e.callee)
	case hookStart:
		return fmt.Sprintf("start %d", e.id)
	case hookCoExit:
		return fmt.Sprintf("coexit %d %s", e.id, errWord(e.err))
	case hookExit:
		return "exit " + errWord(e.err)
	default:
		return string(e.kind)
	}
}

func errWord(err error) string {
	if err == nil {
		return "ok"
	}
	return "error"
}

// describeHooks renders the events other than traps, to compare their order.
func describeHooks(events []hookEvent) []string {
	var described []string
	for _, e := range events {
		if e.kind != hookTrap {
			described = append(described, e.String())
		}
	}
	return described
}

// site is an instruction of a function: where a breakpoint is.
type site struct {
	fn *vm.Fn
	ip int
}

// siteName describes a site for a failure message.
func siteName(fn *vm.Fn, ip int) string {
	if fn == nil {
		return fmt.Sprintf("<no function>@%d", ip)
	}
	return fmt.Sprintf("%s@%d", fn.NameForTest(), ip)
}

// recordingDebugger is a vm.Debugger that records the calls the VM makes and
// runs the callbacks a test sets.
//
// It is also the table of a debugger that patches breakpoints: patch puts an
// OpBreak in a function and keeps the instruction it replaced, which OnBreak
// returns.
//
// The VM calls hooks one at a time, so a test can read the record once Run has
// returned. mu is for a test that reads it while the program runs.
type recordingDebugger struct {
	// recordTraps and recordBreaks make OnTrap and OnBreak record an event for
	// every trap and every break. Without them the hooks only count, which suits
	// a test that traps millions of instructions. recordErrors and recordNatives
	// do the same for OnError and OnNativeCall. The events they record show up in
	// describeHooks, so they are off unless a test is about those hooks.
	recordTraps   bool
	recordBreaks  bool
	recordErrors  bool
	recordNatives bool

	// onStart, onCoExit, onTrap, onBreak, onError and onNativeCall, if set, are
	// called from inside the hooks, on the VM's goroutine, after the hook has
	// recorded itself. n is the number of traps so far, including this one. onBreak
	// is given the patched site, and may patch or unpatch (OnBreak has taken the
	// original it returns by then).
	onStart      func(m *vm.VM, id uint32)
	onCoExit     func(m *vm.VM, id uint32, err error)
	onTrap       func(m *vm.VM, n int64)
	onBreak      func(m *vm.VM, fn *vm.Fn, ip int)
	onError      func(m *vm.VM, err *vm.RuntimeError)
	onNativeCall func(m *vm.VM, fn vm.Callable)

	traps   atomic.Int64
	breaks  atomic.Int64
	errors  atomic.Int64
	natives atomic.Int64

	mu     sync.Mutex
	events []hookEvent

	// saved holds the instruction that each patched site had before patch.
	saved map[site]vm.Instr

	// problems are the mistakes of the test that OnBreak found, which it cannot
	// report itself: it runs on a fiber, where a failed assertion would not stop
	// the test.
	problems []string
}

var _ vm.Debugger = (*recordingDebugger)(nil)

func (d *recordingDebugger) record(e hookEvent) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.events = append(d.events, e)
}

func (d *recordingDebugger) snapshot() []hookEvent {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]hookEvent(nil), d.events...)
}

// currentCoroutineID returns the id of the coroutine that the running hook
// belongs to, which is 0 if there is none.
func currentCoroutineID(m *vm.VM) uint32 {
	co, _ := m.DebugCurrentCoroutine()
	return co.ID()
}

// hookCoroutine returns the coroutine that the running hook belongs to. The hooks
// run on a fiber, where a failed assertion would not stop the test, so this
// panics if there is none, which means the test is wrong.
func hookCoroutine(m *vm.VM) vm.DebugCoroutine {
	co, ok := m.DebugCurrentCoroutine()
	if !ok {
		panic("the hook has no current coroutine")
	}
	return co
}

// hookFrame returns frame i of the coroutine that the running hook belongs to,
// counting from the innermost. It panics if there is none, like hookCoroutine.
func hookFrame(m *vm.VM, i int) vm.DebugFrame {
	fr, err := hookCoroutine(m).Frame(i)
	if err != nil {
		panic(err)
	}
	return fr
}

// eventAt returns an event for a hook of the running coroutine.
func eventAt(m *vm.VM, kind hookKind, id uint32, err error) hookEvent {
	e := hookEvent{
		kind:       kind,
		id:         id,
		cur:        currentCoroutineID(m),
		err:        err,
		gid:        goroutineID(),
		evaluating: m.DebugEvaluating(),
	}
	fn, ip := m.DebugCurrent()
	if fn != nil {
		e.fn = fn.NameForTest()
	}
	e.ip = ip
	e.at = fn
	return e
}

func (d *recordingDebugger) OnTrap(m *vm.VM) {
	n := d.traps.Add(1)
	if d.recordTraps {
		d.record(eventAt(m, hookTrap, currentCoroutineID(m), nil))
	}
	if d.onTrap != nil {
		d.onTrap(m, n)
	}
}

func (d *recordingDebugger) OnCoroutineStart(m *vm.VM, id uint32) {
	d.record(eventAt(m, hookStart, id, nil))
	if d.onStart != nil {
		d.onStart(m, id)
	}
}

func (d *recordingDebugger) OnCoroutineExit(m *vm.VM, id uint32, err error) {
	d.record(eventAt(m, hookCoExit, id, err))
	if d.onCoExit != nil {
		d.onCoExit(m, id, err)
	}
}

func (d *recordingDebugger) OnExit(m *vm.VM, err error) {
	d.record(hookEvent{
		kind:         hookExit,
		err:          err,
		gid:          goroutineID(),
		shuttingDown: m.ShuttingDown(),
		evaluating:   m.DebugEvaluating(),
	})
}

// patch puts an OpBreak at ip of fn, and keeps the instruction it replaced for
// OnBreak to return.
func (d *recordingDebugger) patch(fn *vm.Fn, ip int) {
	orig := fn.PatchBreak(ip)

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.saved == nil {
		d.saved = map[site]vm.Instr{}
	}
	d.saved[site{fn, ip}] = orig
}

// unpatch removes the OpBreak that patch put at ip of fn.
func (d *recordingDebugger) unpatch(fn *vm.Fn, ip int) {
	d.mu.Lock()
	s := site{fn, ip}
	orig, ok := d.saved[s]
	delete(d.saved, s)
	d.mu.Unlock()

	if !ok {
		panic("unpatch of " + siteName(fn, ip) + ", which is not patched")
	}
	fn.RestoreInstr(ip, orig)
}

// OnBreak records the break and returns the instruction that patch saved for the
// site. A break at a site that was not patched through the fake is a mistake of
// the test: OnBreak notes it in problems and returns the zero Instr, a no-op, so
// that the program can end.
func (d *recordingDebugger) OnBreak(m *vm.VM) vm.Instr {
	d.breaks.Add(1)
	if d.recordBreaks {
		d.record(eventAt(m, hookBreak, currentCoroutineID(m), nil))
	}

	fn, ip := m.DebugCurrent()
	d.mu.Lock()
	orig, ok := d.saved[site{fn, ip}]
	if !ok {
		d.problems = append(d.problems, "break at "+siteName(fn, ip)+", which is not patched")
	}
	d.mu.Unlock()

	if d.onBreak != nil {
		d.onBreak(m, fn, ip)
	}
	return orig
}

// problemList returns the mistakes OnBreak found.
func (d *recordingDebugger) problemList() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.problems...)
}

// OnError counts the call, records it if asked to, and runs onError. Like the
// other hooks it records nothing by default, so that the tests of the other hooks
// do not see the errors of the programs they run.
func (d *recordingDebugger) OnError(m *vm.VM, err *vm.RuntimeError) {
	d.errors.Add(1)
	if d.recordErrors {
		d.record(eventAt(m, hookError, currentCoroutineID(m), err))
	}
	if d.onError != nil {
		d.onError(m, err)
	}
}

// OnNativeCall counts the call, records it if asked to, and runs onNativeCall.
func (d *recordingDebugger) OnNativeCall(m *vm.VM, fn vm.Callable) {
	d.natives.Add(1)
	if d.recordNatives {
		e := eventAt(m, hookNative, currentCoroutineID(m), nil)
		e.callee = calleeName(fn)
		d.record(e)
	}
	if d.onNativeCall != nil {
		d.onNativeCall(m, fn)
	}
}

// calleeName is the name of a callable that OnNativeCall was given: the name of
// the Go function for a builtin, and the type for any other callable.
func calleeName(fn vm.Callable) string {
	if native, ok := fn.(*vm.NativeFn); ok {
		return native.Name()
	}
	return fmt.Sprintf("%T", fn)
}

// goroutineID returns the id of the calling goroutine. The runtime has no call
// for it; the tests use it to check on which goroutine a hook ran.
func goroutineID() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	// The first line is "goroutine <id> [running]:".
	fields := strings.Fields(string(buf[:n]))
	if len(fields) < 2 || fields[0] != "goroutine" {
		panic("unexpected runtime.Stack output: " + string(buf[:n]))
	}
	id, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		panic(err)
	}
	return id
}

// probeWriter is an io.Writer for the program's stdout. It records every write
// with the number of traps counted when it happened, and closes first when the
// first write is made. The program writes from the VM's goroutine, so first is
// a way to know, from another goroutine, that the program is running.
type probeWriter struct {
	traps *atomic.Int64 // Snapshot taken by every write, or nil.
	first chan struct{}

	once   sync.Once
	mu     sync.Mutex
	writes []probeWrite
}

type probeWrite struct {
	line  string
	traps int64
}

func newProbeWriter(traps *atomic.Int64) *probeWriter {
	return &probeWriter{traps: traps, first: make(chan struct{})}
}

func (w *probeWriter) Write(p []byte) (int, error) {
	var traps int64
	if w.traps != nil {
		traps = w.traps.Load()
	}
	w.mu.Lock()
	w.writes = append(w.writes, probeWrite{line: strings.TrimSpace(string(p)), traps: traps})
	w.mu.Unlock()
	w.once.Do(func() { close(w.first) })
	return len(p), nil
}

// lines returns what the program wrote, a line per print.
func (w *probeWriter) lines() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var lines []string
	for _, write := range w.writes {
		lines = append(lines, write.line)
	}
	return lines
}

// trapsAt returns the number of traps counted when the program wrote line.
func (w *probeWriter) trapsAt(t *testing.T, line string) int64 {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, write := range w.writes {
		if write.line == line {
			return write.traps
		}
	}
	require.FailNow(t, "line was not written", "%q", line)
	return 0
}

// countingWriter is an io.Writer that counts its writes and discards them.
type countingWriter struct {
	writes atomic.Int64
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.writes.Add(1)
	return len(p), nil
}

func compileOrFail(t *testing.T, code string) *vm.Program {
	t.Helper()
	prog, err := compile(code)
	require.NoError(t, err)
	return prog
}

// newHookVM returns a VM for prog that writes to out and has d attached. The
// caller passes a literal nil for d to attach none (a nil *recordingDebugger
// would not do: the interface holding it is not nil).
func newHookVM(prog *vm.Program, out io.Writer, d vm.Debugger) *vm.VM {
	m := vm.NewVM(prog)
	libio.SetStdout(m, out)
	if d != nil {
		m.SetDebugger(d)
	}
	return m
}

// fnLengths returns the number of instructions of each function of the main
// package, by name.
func fnLengths(t *testing.T, prog *vm.Program) map[string]int {
	t.Helper()
	lengths := map[string]int{}
	for _, lit := range prog.MainPackage().Literals {
		fn, ok := lit.(*vm.Fn)
		if !ok {
			continue
		}
		name := fn.NameForTest()
		require.NotContains(t, lengths, name, "two functions are named %q", name)
		lengths[name] = len(fn.Instrs())
	}
	return lengths
}

// waitUntil returns when cond is true. It spins instead of sleeping: the
// conditions it is used for depend on a goroutine that is running, not on time.
func waitUntil(cond func() bool) {
	for !cond() {
		runtime.Gosched()
	}
}

// OnTrap must be called once per instruction while the debug bit is set. The
// programs here have no jumps, so every instruction of every function runs
// exactly once, and the number of instructions that ran is known without the VM
// telling: it is the number of instructions in the functions. That also guards
// against a trap on the interpreter's exit path, which would report the ip of the instruction that just ran a
// second time, at every return.
func TestDebuggerTrapOncePerInstruction(t *testing.T) {
	for _, tc := range []struct {
		name string
		code string
		want string // The program's output.
	}{
		{"minimal", ``, ""},
		{"print", `print(1)`, "1"},
		{"call", `
			func f() {
				return 1
			}
			print(f())
		`, "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := compileOrFail(t, tc.code)
			lengths := fnLengths(t, prog)

			d := &recordingDebugger{recordTraps: true}
			out := &strings.Builder{}
			m := newHookVM(prog, out, d)
			m.SetDebugTrap(true)
			require.NoError(t, m.Run(nil))
			require.Equal(t, tc.want, strings.TrimSpace(out.String()))

			var traps []hookEvent
			ips := map[string][]int{}
			for _, e := range d.snapshot() {
				if e.kind == hookTrap {
					traps = append(traps, e)
					ips[e.fn] = append(ips[e.fn], e.ip)
				}
			}

			instrs := 0
			for _, n := range lengths {
				instrs += n
			}
			require.Greater(t, instrs, 0)
			require.Len(t, traps, instrs, "one trap per instruction executed")
			require.Equal(t, instrs, int(d.traps.Load()))

			// Each function ran once, from its first instruction to its last.
			require.Len(t, ips, len(lengths))
			for name, n := range lengths {
				want := make([]int, n)
				for i := range want {
					want[i] = i
				}
				require.Equal(t, want, ips[name], "ips trapped in %s", name)
			}

			// The program starts in the generated $main, and ends with its OpRet.
			require.Equal(t, "$main", traps[0].fn)
			require.Equal(t, 0, traps[0].ip)
			require.Equal(t, "$main", traps[len(traps)-1].fn)
			require.Equal(t, lengths["$main"]-1, traps[len(traps)-1].ip)

			for _, e := range traps {
				require.Equal(t, uint32(1), e.id)
				require.Equal(t, e.id, e.cur)
			}
		})
	}
}

// With a debugger attached but the debug bit clear, nothing is trapped.
func TestDebuggerNoTrapWhileBitClear(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(m *vm.VM)
	}{
		{"never set", func(m *vm.VM) {}},
		{"set and cleared", func(m *vm.VM) {
			m.SetDebugTrap(true)
			m.SetDebugTrap(false)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := compileOrFail(t, `print(1)`)
			d := &recordingDebugger{recordTraps: true}
			out := &strings.Builder{}
			m := newHookVM(prog, out, d)
			tc.setup(m)

			require.NoError(t, m.Run(nil))
			require.Equal(t, "1", strings.TrimSpace(out.String()))
			require.Zero(t, d.traps.Load())
			require.Equal(t, []string{"start 1", "coexit 1 ok", "exit ok"}, describeHooks(d.snapshot()))
		})
	}
}

// A hook can clear the bit to stop being called.
func TestDebuggerTrapClearedFromHook(t *testing.T) {
	const calls = 5

	prog := compileOrFail(t, `print(1)`)
	d := &recordingDebugger{
		onTrap: func(m *vm.VM, n int64) {
			if n == calls {
				m.SetDebugTrap(false)
			}
		},
	}
	out := &strings.Builder{}
	m := newHookVM(prog, out, d)
	m.SetDebugTrap(true)

	require.NoError(t, m.Run(nil))
	require.Equal(t, "1", strings.TrimSpace(out.String()))
	require.Equal(t, int64(calls), d.traps.Load())
}

// A hook for a coroutine starting can set the bit, and OnTrap is then called
// before the first instruction.
func TestDebuggerStartHookCanSetTrapBit(t *testing.T) {
	prog := compileOrFail(t, `print(1)`)
	d := &recordingDebugger{
		recordTraps: true,
		onStart:     func(m *vm.VM, id uint32) { m.SetDebugTrap(true) },
	}
	out := &strings.Builder{}
	m := newHookVM(prog, out, d)

	require.NoError(t, m.Run(nil))

	events := d.snapshot()
	require.GreaterOrEqual(t, len(events), 2)
	require.Equal(t, hookStart, events[0].kind)
	require.Equal(t, "$main", events[0].fn)
	require.Equal(t, 0, events[0].ip, "the coroutine has not run an instruction")
	require.Equal(t, "trap 1 $main@0", events[1].String())
}

// An error injected while OnTrap is stopped before an instruction is delivered
// at the next instruction boundary, so that instruction still runs. (The same
// holds for an error injected right after the check in the loop, with no
// debugger.) The trap before the next instruction does not happen: the error is
// delivered first.
func TestDebuggerErrorInjectedInTrapIsDeliveredAfterTheInstruction(t *testing.T) {
	errInjected := errors.New("injected")

	prog := compileOrFail(t, `print(1)`)

	// The instruction to inject the error before: the call to print.
	var mainFn *vm.Fn
	for _, lit := range prog.MainPackage().Literals {
		if fn, ok := lit.(*vm.Fn); ok && fn.NameForTest() == "main" {
			mainFn = fn
		}
	}
	require.NotNil(t, mainFn)
	callIP := -1
	for ip, instr := range mainFn.Instrs() {
		if instr.Op() == vm.OpCall {
			callIP = ip
			break
		}
	}
	require.GreaterOrEqual(t, callIP, 0)

	d := &recordingDebugger{
		recordTraps: true,
		onTrap: func(m *vm.VM, n int64) {
			fn, ip := m.DebugCurrent()
			if fn == mainFn && ip == callIP {
				m.SignalError(errInjected)
			}
		},
	}
	out := &strings.Builder{}
	m := newHookVM(prog, out, d)
	m.SetDebugTrap(true)

	err := m.Run(nil)
	require.ErrorIs(t, err, errInjected)
	require.Equal(t, "1", strings.TrimSpace(out.String()), "the call ran")

	var last hookEvent
	for _, e := range d.snapshot() {
		if e.kind == hookTrap {
			last = e
		}
	}
	require.Equal(t, fmt.Sprintf("trap 1 main@%d", callIP), last.String(),
		"the last trap is the one before the call")
}

// An error injected by SignalError is delivered first, and the instruction it
// pre-empts is not trapped: the interpreter returns the error instead of
// executing the instruction, so there is nothing to stop before.
func TestDebuggerTrapSkippedWhileErrorPending(t *testing.T) {
	errInjected := errors.New("injected before the program starts")

	prog := compileOrFail(t, `print(1)`)
	d := &recordingDebugger{recordTraps: true}
	out := &strings.Builder{}
	m := newHookVM(prog, out, d)
	m.SetDebugTrap(true)
	m.SignalError(errInjected)

	err := m.Run(nil)
	require.ErrorIs(t, err, errInjected)
	require.Empty(t, out.String())
	require.Zero(t, d.traps.Load())
	require.Equal(t, []string{"start 1", "coexit 1 error", "exit error"}, describeHooks(d.snapshot()))
}

// Setting the debug bit does not erase an injected error, and injecting an
// error does not erase the debug bit's effect, whichever comes first.
func TestInterruptBitsDoNotOverwriteEachOther(t *testing.T) {
	errInjected := errors.New("injected")

	for _, tc := range []struct {
		name  string
		setup func(m *vm.VM)
	}{
		{"set, signal, clear", func(m *vm.VM) {
			m.SetDebugTrap(true)
			m.SignalError(errInjected)
			m.SetDebugTrap(false)
		}},
		{"signal, set", func(m *vm.VM) {
			m.SignalError(errInjected)
			m.SetDebugTrap(true)
		}},
		{"signal, set, clear", func(m *vm.VM) {
			m.SignalError(errInjected)
			m.SetDebugTrap(true)
			m.SetDebugTrap(false)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := compileOrFail(t, `print(1)`)
			d := &recordingDebugger{}
			out := &strings.Builder{}
			m := newHookVM(prog, out, d)
			tc.setup(m)

			err := m.Run(nil)
			require.ErrorIs(t, err, errInjected)
			require.Empty(t, out.String())
			require.Zero(t, d.traps.Load())
		})
	}
}

// SetDebugTrap without a debugger attached must not crash. The bit then does
// nothing.
func TestDebugTrapWithoutDebugger(t *testing.T) {
	t.Run("program", func(t *testing.T) {
		prog := compileOrFail(t, `print(1)`)
		out := &strings.Builder{}
		m := newHookVM(prog, out, nil)
		m.SetDebugTrap(true)

		require.NoError(t, m.Run(nil))
		require.Equal(t, "1", strings.TrimSpace(out.String()))
	})

	t.Run("with an injected error", func(t *testing.T) {
		errInjected := errors.New("injected")

		prog := compileOrFail(t, `print(1)`)
		out := &strings.Builder{}
		m := newHookVM(prog, out, nil)
		m.SetDebugTrap(true)
		m.SignalError(errInjected)

		require.ErrorIs(t, m.Run(nil), errInjected)
	})

	t.Run("detached", func(t *testing.T) {
		prog := compileOrFail(t, `print(1)`)
		d := &recordingDebugger{}
		out := &strings.Builder{}
		m := newHookVM(prog, out, d)
		m.SetDebugger(nil)
		m.SetDebugTrap(true)

		require.NoError(t, m.Run(nil))
		require.Empty(t, d.snapshot())
	})
}

// The hooks of a program that starts two coroutines, one of which ends with an
// error: which coroutine each is about, which goroutine it runs on, and their
// order relative to the traps and to the end of the program.
func TestDebuggerCoroutineHooks(t *testing.T) {
	prog := compileOrFail(t, `
		import "co"
		func ok() {
			print("ok")
		}
		func bad() {
			throw "boom"
		}
		co.start(ok)
		co.start(bad)
		print("main done")
	`)

	// Trap everything: the bit is set when the first coroutine starts, and stays.
	d := &recordingDebugger{
		recordTraps: true,
		onStart:     func(m *vm.VM, id uint32) { m.SetDebugTrap(true) },
	}
	out := &strings.Builder{}
	m := newHookVM(prog, out, d)

	runGID := goroutineID()
	err := m.Run(nil)
	require.Error(t, err)
	require.Equal(t, "ok\nmain done", strings.TrimSpace(out.String()))

	var rerr *vm.RuntimeError
	require.ErrorAs(t, err, &rerr)
	require.Equal(t, "boom", rerr.Message())

	events := d.snapshot()

	// 1 is the main coroutine. co.start runs the new coroutine at once, until it
	// ends, so 2 starts and exits before 3 starts.
	require.Equal(t, []string{
		"start 1",
		"start 2",
		"coexit 2 ok",
		"start 3",
		"coexit 3 error",
		"coexit 1 ok",
		"exit error",
	}, describeHooks(events))

	startAt := map[uint32]int{}
	exitAt := map[uint32]int{}
	for i, e := range events {
		switch e.kind {
		case hookStart:
			startAt[e.id] = i
		case hookCoExit:
			exitAt[e.id] = i
		}
	}

	// The errors: the one coroutine 3 ended with is the one Run returns and
	// OnExit is given. The others ended normally.
	exit := events[len(events)-1]
	require.Equal(t, hookExit, exit.kind)
	require.Same(t, err, exit.err)
	for id, i := range exitAt {
		if id == 3 {
			require.Same(t, err, events[i].err)
		} else {
			require.NoError(t, events[i].err)
		}
	}

	// The goroutines. Every coroutine has its own, which is where its start and
	// exit hooks and its traps run. OnExit runs on the one that called Run.
	idOf := map[uint64]uint32{}
	for id, i := range startAt {
		gid := events[i].gid
		require.NotContains(t, idOf, gid, "coroutine %d shares a goroutine", id)
		idOf[gid] = id
	}
	require.Len(t, idOf, 3)
	require.NotContains(t, idOf, runGID)
	require.Equal(t, runGID, exit.gid)
	require.True(t, exit.shuttingDown, "the VM is shut down by the time OnExit is called")

	// Everything a coroutine's hooks report is about that coroutine: the id they
	// are given is the one the VM reports as the running one, and it is the
	// coroutine whose goroutine they are on.
	for _, e := range events {
		if e.kind == hookExit {
			continue
		}
		require.Equal(t, e.id, e.cur, "%v", e)
		require.Equal(t, idOf[e.gid], e.id, "%v", e)
	}

	// A coroutine starts at the first instruction of its function, which is also
	// the first one it traps, and exits with no frame left.
	firstTrap := map[uint32]hookEvent{}
	for _, e := range events {
		if _, seen := firstTrap[e.id]; e.kind == hookTrap && !seen {
			firstTrap[e.id] = e
		}
	}
	for id, entry := range map[uint32]string{1: "$main", 2: "ok", 3: "bad"} {
		start := events[startAt[id]]
		require.Equal(t, entry, start.fn)
		require.Equal(t, 0, start.ip, "coroutine %d has not run an instruction", id)
		require.Equal(t, entry, firstTrap[id].fn)
		require.Equal(t, 0, firstTrap[id].ip, "the first trap of coroutine %d is its first instruction", id)
		require.Equal(t, "", events[exitAt[id]].fn, "coroutine %d has no frame at exit", id)
	}

	// No instruction of a coroutine runs outside its start and exit hooks.
	for i, e := range events {
		if e.kind == hookTrap {
			require.Less(t, startAt[e.id], i, "%v", e)
			require.Greater(t, exitAt[e.id], i, "%v", e)
		}
	}

	// co.start runs the new coroutine at once and the starter waits, so between
	// the start and the exit of 2 and of 3 nothing but their own instructions run.
	for _, id := range []uint32{2, 3} {
		for _, e := range events[startAt[id]+1 : exitAt[id]] {
			require.Equal(t, hookTrap, e.kind)
			require.Equal(t, id, e.id)
		}
	}
}

// Run calls OnExit also when it cannot start the program, which is when it is
// given more arguments than an operand stack holds.
func TestDebuggerOnExitWhenRunCannotStart(t *testing.T) {
	prog := compileOrFail(t, `print(1)`)
	d := &recordingDebugger{}
	m := newHookVM(prog, &strings.Builder{}, d)

	// One more than the largest operand stack (1<<20 values).
	err := m.Run(make([]vm.Value, 1<<20+1))
	require.ErrorIs(t, err, vm.ErrStackOverflow)

	events := d.snapshot()
	require.Equal(t, []string{"exit error"}, describeHooks(events))
	require.Same(t, err, events[0].err)
	require.Equal(t, goroutineID(), events[0].gid)
	require.False(t, events[0].shuttingDown, "Run returns before shutdown on this path")
}

// SignalError interrupts a program that is running (not blocked), whether or not
// a debugger is attached and whether or not the debug bit is set, with the same
// error and the same stack: the interrupted coroutine's, taken where the
// interpreter delivers the error.
func TestSignalErrorInterruptsRunningProgram(t *testing.T) {
	for _, tc := range []struct {
		name   string
		attach bool
		trap   bool
	}{
		{"no debugger", false, false},
		{"debugger, bit clear", true, false},
		{"debugger, bit set", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errInt := errors.New("INT")

			prog := compileOrFail(t, `
				print("start")
				while true {
				}
			`)
			d := &recordingDebugger{}
			w := newProbeWriter(&d.traps)
			var dbg vm.Debugger
			if tc.attach {
				dbg = d
			}
			m := newHookVM(prog, w, dbg)
			m.SetDebugTrap(tc.trap)

			go func() {
				<-w.first
				m.SignalError(errInt)
			}()

			err := m.Run(nil)
			require.ErrorIs(t, err, errInt)
			require.Equal(t, []string{"start"}, w.lines())

			var rerr *vm.RuntimeError
			require.ErrorAs(t, err, &rerr)
			require.False(t, rerr.Recoverable(), "an interrupt is a fault")
			require.NotEmpty(t, rerr.Stack)
			// Which instruction of the loop the error arrives at varies, and the
			// compiler's own instructions have no file or line, so only the
			// functions are checked.
			require.Equal(t, "main", rerr.Stack[0].Func)
			require.Equal(t, "$main", rerr.Stack[len(rerr.Stack)-1].Func)

			if tc.trap {
				require.NotZero(t, d.traps.Load())
			} else {
				require.Zero(t, d.traps.Load())
			}
		})
	}
}

// An injected error with a type (vm.WrapError) is catchable by try/catch, and a
// plain one is a fault, which is not, with or without the debug bit.
func TestSignalErrorCatchability(t *testing.T) {
	code := `
		try {
			print("start")
			while true {
			}
		} catch e {
			print("caught", e.message)
		}
		print("after")
	`
	errInt := errors.New("INT")

	for _, trap := range []bool{false, true} {
		t.Run(fmt.Sprintf("bit=%v/typed", trap), func(t *testing.T) {
			prog := compileOrFail(t, code)
			d := &recordingDebugger{}
			w := newProbeWriter(&d.traps)
			m := newHookVM(prog, w, d)
			m.SetDebugTrap(trap)

			go func() {
				<-w.first
				m.SignalError(vm.WrapError(nil, errInt, nil))
			}()

			require.NoError(t, m.Run(nil))
			require.Equal(t, []string{"start", "caught INT", "after"}, w.lines())
		})

		t.Run(fmt.Sprintf("bit=%v/fault", trap), func(t *testing.T) {
			prog := compileOrFail(t, code)
			d := &recordingDebugger{}
			w := newProbeWriter(&d.traps)
			m := newHookVM(prog, w, d)
			m.SetDebugTrap(trap)

			go func() {
				<-w.first
				m.SignalError(errInt)
			}()

			err := m.Run(nil)
			require.ErrorIs(t, err, errInt)
			require.Equal(t, []string{"start"}, w.lines())

			var rerr *vm.RuntimeError
			require.ErrorAs(t, err, &rerr)
			require.False(t, rerr.Recoverable())
		})
	}
}

// Delivering an injected error does not clear the debug bit: a program that
// catches the error (it has a type: a fault is not caught) goes on being trapped.
func TestSignalErrorKeepsDebugBit(t *testing.T) {
	prog := compileOrFail(t, `
		func stuff() {
			try {
				print("start")
				while true {
				}
			} catch e {
				print(e.message)
			}
		}
		stuff()
		print("after")
	`)
	d := &recordingDebugger{}
	w := newProbeWriter(&d.traps)
	m := newHookVM(prog, w, d)
	m.SetDebugTrap(true)

	go func() {
		<-w.first
		m.SignalError(vm.WrapError(nil, errors.New("INT"), nil))
	}()

	require.NoError(t, m.Run(nil))
	require.Equal(t, []string{"start", "INT", "after"}, w.lines())

	// The program writes INT from the catch block, so the error has been
	// delivered by then. It still traps afterwards, up to the last instruction.
	atCatch := w.trapsAt(t, "INT")
	atAfter := w.trapsAt(t, "after")
	require.Greater(t, atAfter, atCatch, "no trap between the catch block and the end of stuff")
	require.Greater(t, d.traps.Load(), atAfter, "no trap after the last write")
}

// The debug bit can be set and cleared from another goroutine while the program
// runs: it takes effect, and the race detector has nothing to say about it.
func TestSetDebugTrapFromAnotherGoroutine(t *testing.T) {
	prog := compileOrFail(t, `
		while true {
			print("tick")
		}
	`)
	d := &recordingDebugger{}
	ticks := &countingWriter{}
	m := newHookVM(prog, ticks, d)

	done := make(chan error, 1)
	go func() { done <- m.Run(nil) }()

	// ticksFrom returns when the program has printed n more lines than at the
	// time of the call. The program only makes progress if it is running.
	ticksFrom := func(n int64) {
		target := ticks.writes.Load() + n
		waitUntil(func() bool { return ticks.writes.Load() >= target })
	}

	// The bit is clear until the controller sets it, and the program is running.
	ticksFrom(10)
	require.Zero(t, d.traps.Load())

	// Set: the program starts trapping.
	m.SetDebugTrap(true)
	waitUntil(func() bool { return d.traps.Load() > 0 })

	// Clear: the program stops trapping. The VM may be in the middle of OnTrap,
	// which counts at most once more. After two lines it has passed instruction
	// boundaries that saw the clear bit, and the count must stand still while
	// the program goes on running.
	m.SetDebugTrap(false)
	ticksFrom(2)
	settled := d.traps.Load()
	ticksFrom(10)
	require.Equal(t, settled, d.traps.Load(), "traps after the bit was cleared")

	// Set again: it resumes.
	m.SetDebugTrap(true)
	waitUntil(func() bool { return d.traps.Load() > settled })

	// Race the VM's loads of the word with stores of both bits.
	for i := range 5000 {
		m.SetDebugTrap(i%2 == 0)
	}

	// An injected error ends the program, with the bit in whatever state.
	errStop := errors.New("stop")
	m.SignalError(errStop)
	require.ErrorIs(t, <-done, errStop)
}
