package tests

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	"github.com/stretchr/testify/require"
)

// This file tests Debugger.OnError and VM.DebugWillCatch: the hook that the VM
// calls the first time an error is raised, and the prediction of whether a
// try/catch of the program will catch it. The tests of Debugger.OnNativeCall are
// in debugger_native_call_test.go. Both use the natives of the probe package
// below, and the fake Debugger of debugger_hooks_test.go.

// The probe package: natives that the programs of these tests call. They are
// plain functions, so that NativeFn.Name is a stable name to assert on, and they
// keep what they record in the VM's user data, so that they need no state of
// their own.

type caughtKey struct{}

// probeCaught records its argument: what a catch block of the program received.
func probeCaught(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	list, _ := m.GetUserData(caughtKey{}).(*[]vm.Value)
	if list == nil {
		list = new([]vm.Value)
		m.SetUserData(caughtKey{}, list)
	}
	*list = append(*list, args[0])
	return nil, nil
}

// probeNop does nothing and returns nothing.
func probeNop(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	return nil, nil
}

// probeFail returns an error that a try/catch can catch (of the root type, around
// a Go error), with its argument as the message.
func probeFail(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	return nil, vm.WrapError(nil, errors.New(args[0].String()), nil)
}

// probeFatal returns an error that a try/catch cannot catch: a plain error, which
// is a fault. Its argument is the message.
func probeFatal(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	return nil, errors.New(args[0].String())
}

// probeCall calls its argument with no arguments and returns the error that
// results, as the natives of the standard library that take a callback do.
func probeCall(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	_, err := m.Call(args[0], nil, 0)
	return nil, err
}

// probeSwallow calls its argument with no arguments and drops the error that
// results.
func probeSwallow(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	m.Call(args[0], nil, 0)
	return nil, nil
}

// probeCounter is the state of the iterator that probeIter returns: it yields 1,
// 2 and 3.
type probeCounter struct {
	n int
}

func (c *probeCounter) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	if c.n == 3 {
		return nil, nil
	}
	c.n++
	return []vm.Value{vm.NewInt(int64(c.n))}, nil
}

// probeIter returns a native iterator.
func probeIter(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	c := &probeCounter{}
	return []vm.Value{vm.NewIterator(c.Next, nil, 1)}, nil
}

// probeFailing is the state of the iterator that probeFailIter returns: it yields
// 1 and then fails.
type probeFailing struct {
	n int
}

func (c *probeFailing) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	if c.n == 1 {
		return nil, vm.WrapError(nil, errors.New("iterator failed"), nil)
	}
	c.n++
	return []vm.Value{vm.NewInt(1)}, nil
}

// probeFailIter returns a native iterator whose next function returns an error.
func probeFailIter(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	c := &probeFailing{}
	return []vm.Value{vm.NewIterator(c.Next, nil, 1)}, nil
}

// probeShort returns no values, however many it is asked for.
func probeShort(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	return nil, nil
}

// probeShortIter returns a native iterator that yields one value, however many it
// is asked for.
func probeShortIter(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	next := func(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
		return []vm.Value{vm.NewInt(1)}, nil
	}
	return []vm.Value{vm.NewIterator(next, nil, 2)}, nil
}

var probeExports = export.Exports{
	{N: "caught", T: export.Func, F: probeCaught},
	{N: "nop", T: export.Func, F: probeNop},
	{N: "fail", T: export.Func, F: probeFail},
	{N: "fatal", T: export.Func, F: probeFatal},
	{N: "call", T: export.Func, F: probeCall},
	{N: "swallow", T: export.Func, F: probeSwallow},
	{N: "iter", T: export.Func, F: probeIter},
	{N: "failiter", T: export.Func, F: probeFailIter},
	{N: "short", T: export.Func, F: probeShort},
	{N: "shortiter", T: export.Func, F: probeShortIter},
}

// compileProbe compiles code with the probe package registered.
func compileProbe(t *testing.T, code string) *vm.Program {
	t.Helper()
	c := compiler.New()
	lib.RegisterAll(c)
	c.RegisterBuiltins("probe", probeExports)
	mem := fs.NewMem()
	mem.Put("main.b3", []byte(code))
	c.SetFS(mem)
	prog, err := c.Compile("main.b3")
	require.NoError(t, err)
	return prog
}

// probeRun is what running a program did: what it wrote, the error Run returned,
// and the values its catch blocks gave to probe.caught.
type probeRun struct {
	out    string
	err    error
	caught []vm.Value
}

// runProbe runs prog with d attached, or none if d is a literal nil. setup, if
// not nil, is called with the VM before it runs.
func runProbe(prog *vm.Program, d vm.Debugger, setup func(m *vm.VM)) probeRun {
	out := &strings.Builder{}
	m := newHookVM(prog, out, d)
	if setup != nil {
		setup(m)
	}
	err := m.Run(nil)
	run := probeRun{out: strings.TrimSpace(out.String()), err: err}
	if list, _ := m.GetUserData(caughtKey{}).(*[]vm.Value); list != nil {
		run.caught = *list
	}
	return run
}

// raise is what the OnError hook saw about one error, read in the hook.
type raise struct {
	err         *vm.RuntimeError
	message     string
	recoverable bool
	injected    bool
	willCatch   bool

	// fn and ip are what DebugCurrent reported, depth the number of frames on the
	// call stack, and stack what GetStackInfo returned. errStack is err.Stack as
	// the hook saw it, which is not what it is when the program is over only if
	// the VM sets it late.
	fn       *vm.Fn
	ip       int
	depth    int
	stack    []vm.FrameInfo
	errStack []vm.FrameInfo

	// out is what the program had written when the error was raised.
	out string

	// coroutine is the id of the coroutine that was running, and gid the goroutine
	// the hook was called on.
	coroutine uint32
	gid       uint64
}

// errorLog is an OnError callback that logs every raise. It reads out, the
// program's output, in the hook: the hook runs on the goroutine the program does,
// so it is safe to read what the program has written so far.
type errorLog struct {
	out *strings.Builder

	mu     sync.Mutex
	raises []raise
}

func (l *errorLog) onError(m *vm.VM, err *vm.RuntimeError) {
	fn, ip := m.DebugCurrent()
	co := hookCoroutine(m)
	r := raise{
		err:         err,
		message:     err.Message(),
		recoverable: err.Recoverable(),
		injected:    err.Injected(),
		willCatch:   m.DebugWillCatch(err),
		fn:          fn,
		ip:          ip,
		depth:       co.NumFrames(),
		stack:       m.GetStackInfo(),
		errStack:    err.Stack,
		coroutine:   co.ID(),
		gid:         goroutineID(),
	}
	if l.out != nil {
		r.out = l.out.String()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.raises = append(l.raises, r)
}

func (l *errorLog) list() []raise {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]raise(nil), l.raises...)
}

// runLogged runs code with a debugger that logs every raise.
func runLogged(t *testing.T, code string) (probeRun, []raise) {
	t.Helper()
	prog := compileProbe(t, code)
	log := &errorLog{}
	d := &recordingDebugger{onError: log.onError}
	return runProbe(prog, d, nil), log.list()
}

// returnedError returns the *RuntimeError that Run returned, or nil if it
// returned no error.
func returnedError(t *testing.T, run probeRun) *vm.RuntimeError {
	t.Helper()
	if run.err == nil {
		return nil
	}
	var rerr *vm.RuntimeError
	require.ErrorAs(t, run.err, &rerr)
	return rerr
}

// wasCaught reports whether a catch block of the program received err itself: the
// same *RuntimeError, not another with the same message.
func wasCaught(run probeRun, err *vm.RuntimeError) bool {
	for _, v := range run.caught {
		if v == vm.Value(err) {
			return true
		}
	}
	return false
}

// wantRaise is one error that a program is expected to raise.
type wantRaise struct {
	message     string
	recoverable bool

	// caught is true if a catch block of the program receives the error itself,
	// and returned if Run returns it.
	caught   bool
	returned bool
}

// OnError is called exactly once for each error a program raises, wherever the
// error comes from and whatever it goes through on its way out, and what it is
// given is the error that the program's catch block receives and that Run returns.
// Every case also runs without a debugger, and the hook leaves the output and the
// error of the program as they were.
func TestOnErrorFiresOncePerRaise(t *testing.T) {
	for _, tc := range []struct {
		name    string
		code    string
		raises  []wantRaise
		out     string
		wantErr bool
	}{
		{
			name: "throw, uncaught",
			code: `throw "boom"`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, returned: true},
			},
			wantErr: true,
		},
		{
			name: "throw, caught in the frame",
			code: `
				try {
					throw "boom"
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, caught: true},
			},
			out: "caught boom",
		},
		{
			name: "throw, caught three frames up",
			code: `
				func h() {
					throw "boom"
				}
				func g() {
					h()
				}
				func f() {
					g()
				}
				try {
					f()
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, caught: true},
			},
			out: "caught boom",
		},
		{
			name: "throw, uncaught three frames up",
			code: `
				func h() {
					throw "boom"
				}
				func g() {
					h()
				}
				func f() {
					g()
				}
				f()
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, returned: true},
			},
			wantErr: true,
		},
		{
			name: "divide by zero",
			code: `
				var z = 0
				print(1 / z)
			`,
			raises: []wantRaise{
				{message: "divide by zero", returned: true},
			},
			wantErr: true,
		},
		{
			name: "divide by zero is not caught",
			code: `
				var z = 0
				try {
					print(1 / z)
				} catch e {
					probe.caught(e)
					print("caught")
				}
			`,
			raises: []wantRaise{
				{message: "divide by zero", returned: true},
			},
			wantErr: true,
		},
		{
			name: "call of nil",
			code: `
				var f
				f()
			`,
			raises: []wantRaise{
				{message: vm.ErrCannotCallNil.Error(), returned: true},
			},
			wantErr: true,
		},
		{
			name: "stack overflow",
			code: `
				func r() {
					r()
				}
				r()
			`,
			raises: []wantRaise{
				{message: "stack overflow", returned: true},
			},
			wantErr: true,
		},
		{
			name: "native error, uncaught",
			code: `probe.fail("nope")`,
			raises: []wantRaise{
				{message: "nope", recoverable: true, returned: true},
			},
			wantErr: true,
		},
		{
			name: "native error of a builtin, uncaught",
			code: `int.into("x")`,
			raises: []wantRaise{
				{message: `strconv.ParseInt: parsing "x": invalid syntax`, recoverable: true, returned: true},
			},
			wantErr: true,
		},
		{
			name: "native error, caught",
			code: `
				try {
					probe.fail("nope")
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "nope", recoverable: true, caught: true},
			},
			out: "caught nope",
		},
		{
			name: "native error that cannot be caught",
			code: `
				try {
					probe.fatal("nope")
				} catch e {
					probe.caught(e)
					print("caught")
				}
			`,
			raises: []wantRaise{
				{message: "nope", returned: true},
			},
			wantErr: true,
		},
		{
			name: "native error, caught several frames up",
			code: `
				func g() {
					probe.fail("nope")
				}
				func f() {
					g()
				}
				try {
					f()
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "nope", recoverable: true, caught: true},
			},
			out: "caught nope",
		},
		{
			name: "native function returns too few values",
			code: `
				var a, b = probe.short()
			`,
			raises: []wantRaise{
				{
					message: "external function was expected to return at least 2 values, " +
						"but it returned only 0 values",
					returned: true,
				},
			},
			wantErr: true,
		},
		{
			name: "native iterator error, caught",
			code: `
				try {
					for v in probe.failiter() {
						print(v)
					}
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "iterator failed", recoverable: true, caught: true},
			},
			out: "1\ncaught iterator failed",
		},
		{
			name: "native iterator error, uncaught",
			code: `
				for v in probe.failiter() {
					print(v)
				}
			`,
			raises: []wantRaise{
				{message: "iterator failed", recoverable: true, returned: true},
			},
			out:     "1",
			wantErr: true,
		},
		{
			name: "native iterator returns too few values",
			code: `
				for a, b in probe.shortiter() {
					print(a)
				}
			`,
			raises: []wantRaise{
				{
					message: "native iterator was expected to return at least 2 values, " +
						"but it returned only 1 values",
					returned: true,
				},
			},
			wantErr: true,
		},
		{
			name: "throw in a callback of a native function, caught",
			code: `
				try {
					probe.call(func() {
						throw "boom"
					})
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, caught: true},
			},
			out: "caught boom",
		},
		{
			name: "throw in a callback of a native function, uncaught",
			code: `
				probe.call(func() {
					throw "boom"
				})
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, returned: true},
			},
			wantErr: true,
		},
		{
			name: "throw in a callback of a native function that calls another",
			code: `
				try {
					probe.call(func() {
						probe.call(func() {
							throw "boom"
						})
					})
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, caught: true},
			},
			out: "caught boom",
		},
		{
			name: "throw in the callback of map, caught",
			code: `
				try {
					for v in map([1, 2, 3], func(x) { throw "boom" }) {
						print(v)
					}
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, caught: true},
			},
			out: "caught boom",
		},
		{
			name: "throw in a generator, caught",
			code: `
				func gen() {
					yield 1
					throw "boom"
				}
				try {
					for v in gen() {
						print(v)
					}
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, caught: true},
			},
			out: "1\ncaught boom",
		},
		{
			name: "throw in a generator, uncaught",
			code: `
				func gen() {
					yield 1
					throw "boom"
				}
				for v in gen() {
					print(v)
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, returned: true},
			},
			out:     "1",
			wantErr: true,
		},
		{
			name: "rethrown by a catch block",
			code: `
				try {
					try {
						throw "boom"
					} catch e {
						probe.caught(e)
						throw e
					}
				} catch e {
					probe.caught(e)
					print("outer", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, caught: true},
			},
			out: "outer boom",
		},
		{
			name: "rethrown by a catch block, uncaught after",
			code: `
				try {
					throw "boom"
				} catch e {
					probe.caught(e)
					throw e
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, caught: true, returned: true},
			},
			wantErr: true,
		},
		{
			name: "rethrown by catch blocks across frames",
			code: `
				func f() {
					try {
						throw "boom"
					} catch e {
						probe.caught(e)
						throw e
					}
				}
				func g() {
					try {
						f()
					} catch e {
						probe.caught(e)
						throw e
					}
				}
				try {
					g()
				} catch e {
					probe.caught(e)
					print("outer", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, caught: true},
			},
			out: "outer boom",
		},
		{
			// The message of the error is thrown anew, which is a new error.
			name: "thrown anew by a catch block",
			code: `
				try {
					try {
						throw "boom"
					} catch e {
						probe.caught(e)
						throw e.message
					}
				} catch e {
					probe.caught(e)
					print("outer", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, caught: true},
				{message: "boom", recoverable: true, caught: true},
			},
			out: "outer boom",
		},
		{
			name: "raised in a catch block",
			code: `
				try {
					throw "first"
				} catch e {
					probe.caught(e)
					throw "second"
				}
			`,
			raises: []wantRaise{
				{message: "first", recoverable: true, caught: true},
				{message: "second", recoverable: true, returned: true},
			},
			wantErr: true,
		},
		{
			// The defer throws while the error unwinds the frame. The VM folds the
			// message of the second error into the first, which goes on: it is the
			// one a catch block receives.
			name: "raised in a defer while another error unwinds",
			code: `
				func f() {
					defer func() {
						throw "second"
					}()
					throw "first"
				}
				try {
					f()
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "first", recoverable: true, caught: true},
				{message: "second", recoverable: true},
			},
			out: "caught first",
		},
		{
			name: "raised in a defer when the function returns",
			code: `
				func f() {
					defer func() {
						throw "boom"
					}()
				}
				try {
					f()
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true, caught: true},
			},
			out: "caught boom",
		},
		{
			name: "two errors in a row",
			code: `
				try {
					throw "one"
				} catch e {
					probe.caught(e)
				}
				try {
					throw "two"
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantRaise{
				{message: "one", recoverable: true, caught: true},
				{message: "two", recoverable: true, caught: true},
			},
		},
		{
			name: "an error that is raised again in a loop",
			code: `
				for i in range(3) {
					try {
						throw f"{i}"
					} catch e {
						probe.caught(e)
					}
				}
			`,
			raises: []wantRaise{
				{message: "0", recoverable: true, caught: true},
				{message: "1", recoverable: true, caught: true},
				{message: "2", recoverable: true, caught: true},
			},
		},
		{
			// The handler of the loop closes the iterator and throws the fault again:
			// the same error, which is not raised a second time.
			name: "a fault that leaves a loop",
			code: `
				func gen() {
					defer print("gen closed")
					yield 1
				}
				for v in gen() {
					var z = 1 / 0
				}
			`,
			raises: []wantRaise{
				{message: "divide by zero", returned: true},
			},
			out:     "gen closed",
			wantErr: true,
		},
		{
			// Closing the iterator of the loop raises a fault while an error with a
			// type leaves it. The fault goes on, and the program never sees the error.
			name: "a fault raised by the close of a loop that an error leaves",
			code: `
				func gen() {
					defer func() {
						print("gen closed")
						var z = 1 / 0
					}()
					yield 1
				}
				try {
					for v in gen() {
						throw "boom"
					}
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantRaise{
				{message: "boom", recoverable: true},
				{message: "divide by zero", returned: true},
			},
			out:     "gen closed",
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := compileProbe(t, tc.code)

			// Without a debugger: the reference.
			want := runProbe(prog, nil, nil)
			require.Equal(t, tc.wantErr, want.err != nil)
			require.Equal(t, tc.out, want.out)

			out := &strings.Builder{}
			log := &errorLog{out: out}
			d := &recordingDebugger{onError: log.onError}
			m := newHookVM(prog, out, d)
			err := m.Run(nil)
			got := probeRun{out: strings.TrimSpace(out.String()), err: err}
			if list, _ := m.GetUserData(caughtKey{}).(*[]vm.Value); list != nil {
				got.caught = *list
			}

			// The program does what it does without the debugger.
			require.Equal(t, want.out, got.out)
			if want.err == nil {
				require.NoError(t, got.err)
			} else {
				require.EqualError(t, got.err, want.err.Error())
			}

			// The hook is called once for each error, in the order they are raised.
			raises := log.list()
			require.Equal(t, int64(len(tc.raises)), d.errors.Load())
			require.Len(t, raises, len(tc.raises))

			returned := returnedError(t, got)
			for i, wr := range tc.raises {
				r := raises[i]
				require.Equal(t, wr.message, r.message, "message of raise %d", i)
				require.Equal(t, wr.recoverable, r.recoverable, "recoverable of raise %d", i)
				require.False(t, r.injected)
				require.Equal(t, wr.caught, wasCaught(got, r.err), "caught: raise %d", i)
				require.Equal(t, wr.returned, returned != nil && returned == r.err,
					"returned: raise %d", i)
			}

			// A raise that is not the first is a different error.
			for i := range raises {
				for j := i + 1; j < len(raises); j++ {
					require.NotSame(t, raises[i].err, raises[j].err)
				}
			}
		})
	}
}

// At the time the hook is called the program is where the error was raised: the
// failing frame is on the call stack, on top for an instruction that failed and
// below the native function's frame for a native error, with its locals and with
// none of its defers run.
func TestOnErrorStateAtTheRaiseSite(t *testing.T) {
	for _, tc := range []struct {
		name string

		// stmt is the statement of f that raises the error.
		stmt string

		// failingOp is the opcode of the instruction of f that raises it, or -1
		// for a native error.
		failingOp vm.OpCode
		native    bool

		message     string
		recoverable bool
	}{
		{"throw", `throw "boom"`, vm.OpThrow, false, "boom", true},
		{"divide by zero", `var y = x / 0`, vm.OpEvalBinOp, false, "divide by zero", false},
		{"call of nil", `var g; g()`, vm.OpCall, false, vm.ErrCannotCallNil.Error(), false},
		{"native error", `probe.fail("nope")`, 0, true, "nope", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code := fmt.Sprintf(`
				func f(a) {
					var x = 42
					defer print("deferred")
					%s
				}
				f(7)
			`, tc.stmt)
			prog := compileProbe(t, code)
			f := namedFn(t, prog, "f")

			// The slot of x, from the debug table.
			slot := -1
			for _, l := range f.DebugInfo().Locals {
				if l.Name == "x" {
					slot = l.Slot
				}
			}
			require.GreaterOrEqual(t, slot, 0)

			// The hook also reads x from the frame that failed: the top one, or the
			// one below the native function's.
			out := &strings.Builder{}
			log := &errorLog{out: out}
			var x vm.Value
			d := &recordingDebugger{onError: func(m *vm.VM, err *vm.RuntimeError) {
				log.onError(m, err)
				n := 0
				if tc.native {
					n = 1
				}
				var slotErr error
				x, slotErr = hookFrame(m, n).Slot(vm.SlotLocal, slot)
				if slotErr != nil {
					panic(slotErr)
				}
			}}

			m := newHookVM(prog, out, d)
			err := m.Run(nil)
			require.Error(t, err)

			raises := log.list()
			require.Len(t, raises, 1)
			r := raises[0]

			require.Equal(t, tc.message, r.message)
			require.Equal(t, tc.recoverable, r.recoverable)

			// The call stack is the one at the raise site: $main, main, f, and the
			// native function if it is the one that failed. err.Stack is the same.
			depth := 3
			if tc.native {
				depth = 4
			}
			require.Equal(t, depth, r.depth)
			require.Len(t, r.errStack, depth)
			require.Equal(t, r.stack, r.errStack)

			if tc.native {
				// The native function's frame is on top, so DebugCurrent has no
				// function, and the frame below it is f.
				require.Nil(t, r.fn)
				require.Empty(t, r.stack[0].Filename)
				require.Contains(t, r.stack[0].Func, "probeFail")
				require.Equal(t, "f", r.stack[1].Func)
			} else {
				// The failing frame is on top, at the instruction that failed.
				require.Same(t, f, r.fn)
				require.Equal(t, opIP(t, f, tc.failingOp), r.ip)
				require.Equal(t, "f", r.stack[0].Func)
			}

			// The locals of f are readable: the frame has not been touched.
			require.Equal(t, "42", x.String())

			// None of the defers of f has run, and all of them do after.
			require.NotContains(t, r.out, "deferred")
			require.Equal(t, "deferred", strings.TrimSpace(out.String()))
		})
	}
}

// The next function of a native iterator is a native function like another: when
// it fails, its frame is on the call stack when the hook is called, on top, above
// the frame of next, which a for loop calls to advance the iterator.
func TestOnErrorNativeIteratorFramesAreOnTheStack(t *testing.T) {
	run, raises := runLogged(t, `
		for v in probe.failiter() {
			print(v)
		}
	`)
	require.Error(t, run.err)
	require.Len(t, raises, 1)

	r := raises[0]
	require.Nil(t, r.fn)
	require.Equal(t, 4, r.depth)
	require.Contains(t, r.stack[0].Func, "probeFailing", "the iterator's next function")
	require.Empty(t, r.stack[0].Filename)
	require.Contains(t, r.stack[1].Func, "next")
	require.Equal(t, "main", r.stack[2].Func)
	require.Equal(t, "$main", r.stack[3].Func)
	require.Equal(t, r.stack, r.errStack)
}

// The hook is called before the defers run also for an error that the VM detects
// in a native iterator, which it reports after closing the iterator. Closing the
// iterator of map closes the generator it maps, and the defers of the generator
// run: they must run after the hook.
func TestOnErrorBeforeTheDefersThatClosingANativeIteratorRuns(t *testing.T) {
	code := `
		func gen() {
			defer print("gen deferred")
			yield 1
		}
		for a, b in map(gen(), func(x) { return x }) {
			print(a)
		}
	`
	prog := compileProbe(t, code)
	want := runProbe(prog, nil, nil)
	require.Error(t, want.err)
	require.Equal(t, "gen deferred", want.out)

	out := &strings.Builder{}
	log := &errorLog{out: out}
	d := &recordingDebugger{onError: log.onError}
	m := newHookVM(prog, out, d)
	err := m.Run(nil)
	require.EqualError(t, err, want.err.Error())
	require.Equal(t, want.out, strings.TrimSpace(out.String()))

	raises := log.list()
	require.Len(t, raises, 1)
	require.Contains(t, raises[0].message, "expected to return at least 2 values")
	require.NotContains(t, raises[0].out, "gen deferred", "the defer ran before the hook")
}

// DebugCurrent in OnError for an error that an instruction raised is the
// instruction that failed, which is not the one after it: here a throw in the
// middle of a function, with instructions after it.
func TestOnErrorIPIsTheFailingInstruction(t *testing.T) {
	prog := compileProbe(t, `
		func f() {
			print("before")
			throw "boom"
			print("after")
		}
		try {
			f()
		} catch e {
		}
	`)
	f := namedFn(t, prog, "f")
	throwIP := opIP(t, f, vm.OpThrow)
	require.Less(t, throwIP+1, len(f.Instrs()))

	log := &errorLog{}
	d := &recordingDebugger{onError: log.onError}
	res := runProbe(prog, d, nil)
	require.NoError(t, res.err)

	raises := log.list()
	require.Len(t, raises, 1)
	require.Same(t, f, raises[0].fn)
	require.Equal(t, throwIP, raises[0].ip)
}

// The hook runs on the fiber of the coroutine that raised the error, which is the
// one that DebugCurrent and the coroutine id the VM reports are about.
func TestOnErrorRunsOnTheRaisingCoroutine(t *testing.T) {
	prog := compileProbe(t, `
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
	log := &errorLog{}
	d := &recordingDebugger{recordErrors: true, onError: log.onError}
	res := runProbe(prog, d, nil)
	require.Error(t, res.err)
	require.Equal(t, "ok\nmain done", res.out)

	raises := log.list()
	require.Len(t, raises, 1)
	r := raises[0]
	require.Equal(t, uint32(3), r.coroutine, "bad is the third coroutine")
	require.False(t, r.willCatch)

	var startGID uint64
	for _, e := range d.snapshot() {
		if e.kind == hookStart && e.id == 3 {
			startGID = e.gid
		}
	}
	require.NotZero(t, startGID)
	require.Equal(t, startGID, r.gid, "the hook runs on the fiber of the coroutine")
	require.Equal(t, "bad", r.stack[0].Func)

	// The hook came before the coroutine exited with the error.
	require.Equal(t, []string{
		"start 1", "start 2", "coexit 2 ok", "start 3", "error 3 bad@2", "coexit 3 error",
		"coexit 1 ok", "exit error",
	}, describeHooks(d.snapshot()))
}

// OnError can stop the world, and the error goes on as it would have: this hook
// takes its time, letting other goroutines run, and the outcome is the same.
func TestOnErrorReturnLeavesTheErrorAlone(t *testing.T) {
	code := `
		func f() {
			defer print("cleanup")
			throw "boom"
		}
		try {
			f()
		} catch e {
			probe.caught(e)
			print("caught", e.message)
		}
	`
	prog := compileProbe(t, code)
	want := runProbe(prog, nil, nil)

	var seen *vm.RuntimeError
	d := &recordingDebugger{onError: func(m *vm.VM, err *vm.RuntimeError) {
		seen = err
		for range 10 {
			runtime.Gosched()
		}
	}}
	got := runProbe(prog, d, nil)
	require.NoError(t, got.err)
	require.Equal(t, want.out, got.out)
	require.Equal(t, "cleanup\ncaught boom", got.out)
	require.Len(t, got.caught, 1)
	require.True(t, got.caught[0] == vm.Value(seen), "the catch block got the error the hook saw")
}
