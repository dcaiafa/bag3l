package tests

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// This file tests VM.DebugWillCatch, and the errors injected by SignalError as
// the OnError hook sees them. The helpers are in debugger_error_test.go.

// wantPrediction is one error that a program raises, and what DebugWillCatch is
// expected to say about it when the hook is called.
type wantPrediction struct {
	message   string
	willCatch bool
}

// DebugWillCatch is compared with what happens. Every catch block of these
// programs calls probe.caught(e), which records the error it received, so the
// test can tell for each error whether a catch block of the program really got
// it, and the prediction must be that. The programs cover the places a try block
// can be, and be missing from: the frame itself, the frames below, the callbacks
// of natives, generators, catch blocks and defers, and other coroutines. The
// expectations written out in the table are there so that a matrix in which
// prediction and outcome were wrong in the same way cannot pass.
func TestDebugWillCatchMatchesWhatHappens(t *testing.T) {
	for _, tc := range []struct {
		name    string
		code    string
		raises  []wantPrediction
		out     string
		wantErr bool // Some coroutine ended with an error: Run returns it.
	}{
		// The frames.
		{
			name: "caught in the frame",
			code: `
				try {
					throw "x"
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
		},
		{
			name:    "uncaught",
			code:    `throw "x"`,
			raises:  []wantPrediction{{"x", false}},
			wantErr: true,
		},
		{
			name: "caught by a caller",
			code: `
				func h() {
					throw "x"
				}
				func g() {
					h()
				}
				try {
					g()
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
		},
		{
			name: "caught by the closest try",
			code: `
				func g() {
					try {
						throw "x"
					} catch e {
						probe.caught(e)
						print("g caught")
					}
				}
				try {
					g()
				} catch e {
					probe.caught(e)
					print("main caught")
				}
			`,
			raises: []wantPrediction{{"x", true}},
			out:    "g caught",
		},
		{
			name: "a try that has ended",
			code: `
				try {
					print("in")
				} catch e {
					probe.caught(e)
				}
				throw "x"
			`,
			raises:  []wantPrediction{{"x", false}},
			out:     "in",
			wantErr: true,
		},
		{
			name: "a try that has ended, inside another that has not",
			code: `
				try {
					try {
						print("inner")
					} catch e {
						probe.caught(e)
					}
					throw "x"
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
			out:    "inner",
		},
		{
			name: "a try in a function that has returned",
			code: `
				func g() {
					try {
						print("g")
					} catch e {
						probe.caught(e)
					}
				}
				g()
				throw "x"
			`,
			raises:  []wantPrediction{{"x", false}},
			out:     "g",
			wantErr: true,
		},

		// Errors that are not recoverable are never caught.
		{
			name: "runtime error in a try",
			code: `
				var z = 0
				try {
					print(1 / z)
				} catch e {
					probe.caught(e)
				}
			`,
			raises:  []wantPrediction{{"divide by zero", false}},
			wantErr: true,
		},
		{
			name: "stack overflow in a try",
			code: `
				func r() {
					r()
				}
				try {
					r()
				} catch e {
					probe.caught(e)
				}
			`,
			raises:  []wantPrediction{{"stack overflow", false}},
			wantErr: true,
		},
		{
			name: "call of nil in a try",
			code: `
				var f
				try {
					f()
				} catch e {
					probe.caught(e)
				}
			`,
			raises:  []wantPrediction{{vm.ErrCannotCallNil.Error(), false}},
			wantErr: true,
		},

		// Native functions.
		{
			name: "native error in a try",
			code: `
				try {
					probe.fail("n")
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"n", true}},
		},
		{
			name:    "native error, uncaught",
			code:    `probe.fail("n")`,
			raises:  []wantPrediction{{"n", false}},
			wantErr: true,
		},
		{
			name: "native error that cannot be caught, in a try",
			code: `
				try {
					probe.fatal("n")
				} catch e {
					probe.caught(e)
				}
			`,
			raises:  []wantPrediction{{"n", false}},
			wantErr: true,
		},
		{
			name: "throw in a callback of a native function, in a try",
			code: `
				try {
					probe.call(func() {
						throw "x"
					})
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
		},
		{
			name: "throw in a callback of a native function, uncaught",
			code: `
				probe.call(func() {
					throw "x"
				})
			`,
			raises:  []wantPrediction{{"x", false}},
			wantErr: true,
		},
		{
			name: "throw in a callback of a native function that calls a native function, in a try",
			code: `
				try {
					probe.call(func() {
						probe.call(func() {
							throw "x"
						})
					})
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
		},
		{
			name: "a try inside the callback of a native function",
			code: `
				probe.call(func() {
					try {
						throw "x"
					} catch e {
						probe.caught(e)
					}
				})
			`,
			raises: []wantPrediction{{"x", true}},
		},
		{
			name: "throw in the callback of map, in a try",
			code: `
				try {
					for v in map([1, 2], func(x) { throw "x" }) {
						print(v)
					}
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
		},
		{
			name: "throw in the callback of map, uncaught",
			code: `
				for v in map([1, 2], func(x) { throw "x" }) {
					print(v)
				}
			`,
			raises:  []wantPrediction{{"x", false}},
			wantErr: true,
		},

		{
			name: "native iterator error in a try",
			code: `
				try {
					for v in probe.failiter() {
						print(v)
					}
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"iterator failed", true}},
			out:    "1",
		},
		{
			name: "native iterator error, uncaught",
			code: `
				for v in probe.failiter() {
					print(v)
				}
			`,
			raises:  []wantPrediction{{"iterator failed", false}},
			out:     "1",
			wantErr: true,
		},

		// Loops. The try block that the compiler puts around the body of a for loop
		// catches the error to close the iterator and throws it again, so it does
		// not count: only a try the program wrote does.
		{
			name: "throw in a for loop, uncaught",
			code: `
				for v in [1] {
					throw "x"
				}
			`,
			raises:  []wantPrediction{{"x", false}},
			wantErr: true,
		},
		{
			name: "throw in a for loop, in a try",
			code: `
				try {
					for v in [1] {
						throw "x"
					}
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
		},
		{
			name: "throw in a nested for loop, uncaught",
			code: `
				for a in [1] {
					for b in [2] {
						throw "x"
					}
				}
			`,
			raises:  []wantPrediction{{"x", false}},
			wantErr: true,
		},
		{
			name: "throw in a nested for loop, in a try between the loops",
			code: `
				for a in [1] {
					try {
						for b in [2] {
							throw "x"
						}
					} catch e {
						probe.caught(e)
					}
				}
			`,
			raises: []wantPrediction{{"x", true}},
		},
		{
			name: "throw in a try inside a for loop",
			code: `
				for v in [1, 2] {
					try {
						throw "x"
					} catch e {
						probe.caught(e)
					}
				}
			`,
			raises: []wantPrediction{{"x", true}, {"x", true}},
		},
		{
			name: "throw in a for loop in a function, caller has a try",
			code: `
				func f() {
					for v in [1] {
						throw "x"
					}
				}
				try {
					f()
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
		},
		{
			name: "throw in a while loop, uncaught",
			code: `
				var n = 0
				while n < 1 {
					n = n + 1
					throw "x"
				}
			`,
			raises:  []wantPrediction{{"x", false}},
			wantErr: true,
		},

		// Generators.
		{
			name: "throw in a generator consumed by a for loop, in a try",
			code: `
				func gen() {
					yield 1
					throw "x"
				}
				try {
					for v in gen() {
						print(v)
					}
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
			out:    "1",
		},
		{
			name: "throw in a generator consumed by a for loop, uncaught",
			code: `
				func gen() {
					yield 1
					throw "x"
				}
				for v in gen() {
					print(v)
				}
			`,
			raises:  []wantPrediction{{"x", false}},
			out:     "1",
			wantErr: true,
		},
		{
			name: "throw in a generator, the try is in a function below the loop",
			code: `
				func gen() {
					yield 1
					throw "x"
				}
				func consume() {
					for v in gen() {
						print(v)
					}
				}
				try {
					consume()
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
			out:    "1",
		},
		{
			name: "throw in a generator, in a try of the generator",
			code: `
				func gen() {
					try {
						yield 1
						throw "x"
					} catch e {
						probe.caught(e)
						yield 2
					}
				}
				for v in gen() {
					print(v)
				}
			`,
			raises: []wantPrediction{{"x", true}},
			out:    "1\n2",
		},
		{
			name: "throw in a generator that another generator consumes, in a try",
			code: `
				func inner() {
					yield 1
					throw "x"
				}
				func outer() {
					for v in inner() {
						yield v
					}
				}
				try {
					for v in outer() {
						print(v)
					}
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
			out:    "1",
		},
		{
			// The try block of a generator that is suspended is saved with it, and
			// the program's throw does not go through it.
			name: "the try of a suspended generator",
			code: `
				func gen() {
					try {
						yield 1
						yield 2
					} catch e {
						probe.caught(e)
					}
				}
				var it = gen()
				var v, ok = next(it)
				print(v)
				throw "x"
			`,
			raises:  []wantPrediction{{"x", false}},
			out:     "1",
			wantErr: true,
		},
		{
			name: "throw in a function that a generator calls, in a try",
			code: `
				func fail() {
					throw "x"
				}
				func gen() {
					yield 1
					fail()
				}
				try {
					for v in gen() {
						print(v)
					}
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
			out:    "1",
		},

		// Catch blocks and rethrows.
		{
			name: "throw in a catch block",
			code: `
				try {
					throw "a"
				} catch e {
					probe.caught(e)
					throw "b"
				}
			`,
			raises:  []wantPrediction{{"a", true}, {"b", false}},
			wantErr: true,
		},
		{
			name: "throw in a catch block, in an outer try",
			code: `
				try {
					try {
						throw "a"
					} catch e {
						probe.caught(e)
						throw "b"
					}
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"a", true}, {"b", true}},
		},
		{
			name: "throw in a function called from a catch block",
			code: `
				func f() {
					throw "b"
				}
				try {
					throw "a"
				} catch e {
					probe.caught(e)
					f()
				}
			`,
			raises:  []wantPrediction{{"a", true}, {"b", false}},
			wantErr: true,
		},
		{
			name: "rethrow in a catch block, in an outer try",
			code: `
				try {
					try {
						throw "x"
					} catch e {
						probe.caught(e)
						throw e
					}
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
		},
		{
			// The inner try caught the error, so the prediction was right: it is the
			// catch block that threw it again, and the hook is not called for that.
			name: "rethrow in a catch block, uncaught after",
			code: `
				try {
					throw "x"
				} catch e {
					probe.caught(e)
					throw e
				}
			`,
			raises:  []wantPrediction{{"x", true}},
			wantErr: true,
		},

		// Defers.
		{
			name: "throw in a defer of a function that returned, in a try",
			code: `
				func f() {
					defer func() {
						throw "x"
					}()
				}
				try {
					f()
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
		},
		{
			name: "throw in a defer of a function that returned, uncaught",
			code: `
				func f() {
					defer func() {
						throw "x"
					}()
				}
				f()
			`,
			raises:  []wantPrediction{{"x", false}},
			wantErr: true,
		},
		{
			// return leaves the try block of f on its list, but f is leaving: the
			// error does not go to the catch block of f. It goes to its caller.
			name: "throw in a defer of a function that returned from inside a try, uncaught",
			code: `
				func f() {
					try {
						defer func() {
							throw "x"
						}()
						return
					} catch e {
						probe.caught(e)
						print("f caught")
					}
				}
				f()
			`,
			raises:  []wantPrediction{{"x", false}},
			wantErr: true,
		},
		{
			name: "throw in a defer of a function that returned from inside a try, in a try of the caller",
			code: `
				func f() {
					try {
						defer func() {
							throw "x"
						}()
						return
					} catch e {
						probe.caught(e)
						print("f caught")
					}
				}
				try {
					f()
				} catch e {
					probe.caught(e)
					print("main caught")
				}
			`,
			raises: []wantPrediction{{"x", true}},
			out:    "main caught",
		},
		{
			// The defer runs because an error unwinds f. The VM folds the error of the
			// defer into that one, which goes on to the try of the caller. The second
			// error is not caught by anything.
			name: "throw in a defer while an error unwinds the function, in a try of the caller",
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
			raises: []wantPrediction{{"first", true}, {"second", false}},
			out:    "caught first",
		},
		{
			name: "throw in a defer while an error unwinds the function, uncaught",
			code: `
				func f() {
					defer func() {
						throw "second"
					}()
					throw "first"
				}
				f()
			`,
			raises:  []wantPrediction{{"first", false}, {"second", false}},
			wantErr: true,
		},
		{
			// The first error cannot be caught, so the function unwinds with its try
			// block still active. The try block does not catch the error of the
			// defer either.
			name: "throw in a defer while a runtime error unwinds a function with a try",
			code: `
				func f() {
					var z = 0
					try {
						defer func() {
							throw "second"
						}()
						print(1 / z)
					} catch e {
						probe.caught(e)
						print("f caught")
					}
				}
				f()
			`,
			raises:  []wantPrediction{{"divide by zero", false}, {"second", false}},
			wantErr: true,
		},
		{
			name: "throw in a defer, caught inside the defer",
			code: `
				func f() {
					defer func() {
						try {
							throw "x"
						} catch e {
							probe.caught(e)
						}
					}()
					throw "first"
				}
				f()
			`,
			raises:  []wantPrediction{{"first", false}, {"x", true}},
			wantErr: true,
		},
		{
			name: "throw in a function called by a defer, in a try of the caller",
			code: `
				func fail() {
					throw "x"
				}
				func f() {
					defer fail()
				}
				try {
					f()
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"x", true}},
		},

		// Coroutines.
		{
			name: "a try in the coroutine that started this one",
			code: `
				import "co"
				func bad() {
					throw "x"
				}
				try {
					co.start(bad)
				} catch e {
					probe.caught(e)
				}
				print("main goes on")
			`,
			raises:  []wantPrediction{{"x", false}},
			out:     "main goes on",
			wantErr: true,
		},
		{
			name: "a try in the coroutine itself",
			code: `
				import "co"
				func ok() {
					try {
						throw "x"
					} catch e {
						probe.caught(e)
					}
				}
				co.start(ok)
			`,
			raises: []wantPrediction{{"x", true}},
		},
		{
			name: "a try in the starter of a coroutine, around the function it runs",
			code: `
				import "co"
				func bad() {
					throw "x"
				}
				func run() {
					try {
						bad()
					} catch e {
						probe.caught(e)
					}
				}
				co.start(run)
			`,
			raises: []wantPrediction{{"x", true}},
		},

		// Typed clauses. A try catches an error if one of its clauses does, and the
		// prediction is the result of the same search: a try that has no clause for
		// the error does not count. The types: U descends from T, and Z is unrelated
		// to both.
		{
			name: "typed clause that matches",
			code: `
				var T = error.new("t")
				try {
					throw T("d")
				} catch e of T {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"t: d", true}},
		},
		{
			name: "typed clause that matches an ancestor of the type of the error",
			code: `
				var T = error.new("t")
				var U = error.new("u", T)
				try {
					throw U("d")
				} catch e of T {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"u: d", true}},
		},
		{
			name: "typed clauses that do not match, the only try",
			code: `
				var T = error.new("t")
				var U = error.new("u", T)
				var Z = error.new("z")
				try {
					throw T("d")
				} catch e of U {
					probe.caught(e)
				} catch e of Z {
					probe.caught(e)
				}
			`,
			raises:  []wantPrediction{{"t: d", false}},
			wantErr: true,
		},
		{
			name: "typed clauses that do not match, then a catch-all",
			code: `
				var T = error.new("t")
				var Z = error.new("z")
				try {
					throw T("d")
				} catch e of Z {
					probe.caught(e)
					print("wrong")
				} catch e {
					probe.caught(e)
					print("catch-all")
				}
			`,
			raises: []wantPrediction{{"t: d", true}},
			out:    "catch-all",
		},
		{
			name: "typed clauses that do not match, a try of the caller does",
			code: `
				var T = error.new("t")
				var Z = error.new("z")
				func f() {
					try {
						throw T("d")
					} catch e of Z {
						probe.caught(e)
						print("wrong")
					}
				}
				try {
					f()
				} catch e of T {
					probe.caught(e)
					print("caller")
				}
			`,
			raises: []wantPrediction{{"t: d", true}},
			out:    "caller",
		},

		// The try block of a for loop catches every error, to throw it again: the
		// search goes on below it, in the same frame, where the typed clauses are.
		{
			name: "throw in a for loop, in a typed try that matches",
			code: `
				var T = error.new("t")
				try {
					for v in [1] {
						throw T("d")
					}
				} catch e of T {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"t: d", true}},
		},
		{
			name: "throw in a for loop, in a typed try that does not match",
			code: `
				var T = error.new("t")
				var Z = error.new("z")
				try {
					for v in [1] {
						throw T("d")
					}
				} catch e of Z {
					probe.caught(e)
				}
			`,
			raises:  []wantPrediction{{"t: d", false}},
			wantErr: true,
		},
		{
			name: "throw in a typed try in a for loop that does not match, a try around the loop does",
			code: `
				var T = error.new("t")
				var Z = error.new("z")
				try {
					for v in [1] {
						try {
							throw T("d")
						} catch e of Z {
							probe.caught(e)
						}
					}
				} catch e {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"t: d", true}},
		},

		// The body of a running generator is on the call stack with its entries, and
		// the consumer's are below it.
		{
			name: "throw in a generator, in a typed try that does not match, a typed try of the consumer does",
			code: `
				var T = error.new("t")
				var Z = error.new("z")
				func gen() {
					try {
						yield 1
						throw T("d")
					} catch e of Z {
						probe.caught(e)
					}
				}
				try {
					for v in gen() {
						print(v)
					}
				} catch e of T {
					probe.caught(e)
				}
			`,
			raises: []wantPrediction{{"t: d", true}},
			out:    "1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := compileProbe(t, tc.code)

			// The program does the same without a debugger.
			ref := runProbe(prog, nil, nil)
			require.Equal(t, tc.out, ref.out)
			require.Equal(t, tc.wantErr, ref.err != nil)

			run, raises := runLogged(t, tc.code)
			require.Equal(t, tc.out, run.out)
			require.Equal(t, tc.wantErr, run.err != nil)
			require.Len(t, raises, len(tc.raises))

			for i, want := range tc.raises {
				r := raises[i]
				require.Equal(t, want.message, r.message, "message of raise %d", i)

				// What happened to the error: a catch block of the program received
				// it or not. DebugWillCatch said so before it happened.
				caught := wasCaught(run, r.err)
				require.Equal(t, caught, r.willCatch,
					"raise %d (%q): DebugWillCatch says %v, and the error was caught: %v",
					i, r.message, r.willCatch, caught)
				require.Equal(t, want.willCatch, r.willCatch, "raise %d (%q)", i, r.message)
			}
		})
	}
}

// DebugWillCatch is false for a nil error and for a fault (an error with no
// type), whatever try blocks there are, and it does not fail outside a running
// program.
func TestDebugWillCatchRecoverableAndNil(t *testing.T) {
	prog := compileProbe(t, `
		try {
			throw "x"
		} catch e {
		}
	`)

	var results []bool
	d := &recordingDebugger{onError: func(m *vm.VM, err *vm.RuntimeError) {
		results = append(results,
			m.DebugWillCatch(err),
			m.DebugWillCatch(nil),
			m.DebugWillCatch(vm.NewError(nil, "", nil)),
			m.DebugWillCatch(&vm.RuntimeError{}),
		)
	}}
	m := newHookVM(prog, &strings.Builder{}, d)

	// No coroutine has run yet.
	require.False(t, m.DebugWillCatch(vm.NewError(nil, "", nil)))

	require.NoError(t, m.Run(nil))

	// There is a try block, and only a recoverable error gets there.
	require.Equal(t, []bool{true, false, true, false}, results)

	// The program is over.
	require.False(t, m.DebugWillCatch(vm.NewError(nil, "", nil)))
}

// Across native functions DebugWillCatch is a best effort: it takes a native
// function to pass the error on. One that does not, here probe.swallow, which
// drops the error of its callback, makes the prediction wrong. The try block is
// not reached, and the program goes on.
func TestDebugWillCatchBestEffortAcrossNatives(t *testing.T) {
	run, raises := runLogged(t, `
		try {
			probe.swallow(func() {
				throw "x"
			})
			print("after")
		} catch e {
			probe.caught(e)
		}
	`)
	require.NoError(t, run.err)
	require.Equal(t, "after", run.out)
	require.Len(t, raises, 1)

	require.True(t, raises[0].willCatch, "the native function is assumed to pass the error on")
	require.False(t, wasCaught(run, raises[0].err), "and it did not")
}

// The iterator of a for loop is closed when an error leaves the loop, and an
// error with a type from a defer of the iterator's generator is dropped by that:
// $close_iter is a native function that does not pass it on, so the prediction is
// wrong for it, as for any native function that swallows an error. (A fault from
// the defer is not dropped: it goes on instead of the error that is leaving.)
func TestDebugWillCatchErrorInTheDeferOfAGeneratorThatALoopCloses(t *testing.T) {
	run, raises := runLogged(t, `
		func gen() {
			defer func() {
				throw "second"
			}()
			yield 1
			yield 2
		}
		try {
			for v in gen() {
				throw "first"
			}
		} catch e {
			probe.caught(e)
			print("caught", e.message)
		}
	`)
	require.NoError(t, run.err)
	require.Equal(t, "caught first", run.out)
	require.Len(t, raises, 2)

	require.Equal(t, "first", raises[0].message)
	require.True(t, raises[0].willCatch)
	require.True(t, wasCaught(run, raises[0].err))

	require.Equal(t, "second", raises[1].message)
	require.True(t, raises[1].willCatch, "the try of the program is below the native function")
	require.False(t, wasCaught(run, raises[1].err), "but $close_iter dropped the error")
}

// An error injected with SignalError is raised when the interpreter delivers it,
// and OnError is called for it then, once. A plain error is delivered as a fault,
// marked injected, that no try catches. An error with a type is delivered as it
// is, not marked, and a try catches it. Where it is delivered decides what
// DebugWillCatch says, and the prediction is right.
func TestOnErrorInjectedWhileRunning(t *testing.T) {
	errInt := errors.New("INT")

	plain := func() error { return errInt }
	typed := func() error { return vm.WrapError(nil, errInt, nil) }

	for _, tc := range []struct {
		name string
		code string

		// err makes what to inject. An error that has been raised keeps its
		// stack, so each case needs its own.
		err func() error

		recoverable bool
		injected    bool
		willCatch   bool
		caught      bool
		out         []string
	}{
		{
			name: "uncaught",
			code: `
				print("start")
				while true {
				}
			`,
			err:      plain,
			injected: true,
			out:      []string{"start"},
		},
		{
			name: "in a try, a fault",
			code: `
				try {
					print("start")
					while true {
					}
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
				print("after")
			`,
			err:      plain,
			injected: true,
			out:      []string{"start"},
		},
		{
			name: "typed, uncaught",
			code: `
				print("start")
				while true {
				}
			`,
			err:         typed,
			recoverable: true,
			out:         []string{"start"},
		},
		{
			name: "typed, in a try",
			code: `
				try {
					print("start")
					while true {
					}
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
				print("after")
			`,
			err:         typed,
			recoverable: true,
			willCatch:   true,
			caught:      true,
			out:         []string{"start", "caught INT", "after"},
		},
		{
			name: "typed, in a function called in a try",
			code: `
				func f() {
					print("start")
					while true {
					}
				}
				try {
					f()
				} catch e {
					probe.caught(e)
					print("caught", e.message)
				}
			`,
			err:         typed,
			recoverable: true,
			willCatch:   true,
			caught:      true,
			out:         []string{"start", "caught INT"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := compileProbe(t, tc.code)
			log := &errorLog{}
			d := &recordingDebugger{onError: log.onError}
			w := newProbeWriter(nil)
			m := newHookVM(prog, w, d)

			go func() {
				<-w.first
				m.SignalError(tc.err())
			}()

			err := m.Run(nil)
			require.Equal(t, tc.out, w.lines())

			raises := log.list()
			require.Len(t, raises, 1)
			r := raises[0]

			require.Equal(t, tc.injected, r.injected)
			require.Equal(t, tc.recoverable, r.recoverable)
			require.ErrorIs(t, r.err, errInt)
			require.Equal(t, tc.willCatch, r.willCatch)
			require.Equal(t, uint32(1), r.coroutine)
			require.Equal(t, r.stack, r.errStack, "the stack of the coroutine that raised it")
			require.Equal(t, "$main", r.stack[len(r.stack)-1].Func)

			var caught []vm.Value
			if list, _ := m.GetUserData(caughtKey{}).(*[]vm.Value); list != nil {
				caught = *list
			}
			require.Equal(t, tc.caught, wasCaught(probeRun{caught: caught}, r.err))

			// What Run returns is the error the hook saw, unless the program caught it.
			if tc.caught {
				require.NoError(t, err)
			} else {
				var rerr *vm.RuntimeError
				require.ErrorAs(t, err, &rerr)
				require.Same(t, rerr, r.err)
			}
		})
	}
}

// An error injected right before the instruction that returns from a function
// is delivered when the function returns: the interpreter converts the return into
// the error. The error is raised in the frame of the function that returns, at its
// return instruction, which has run, and the hook is called for it as for any
// other raise. The injection is made from a trap, which is where the injected
// error reaches the interpreter after the instruction. The error has a type, so
// the try of the program catches it.
func TestOnErrorInjectedWhenAFunctionReturns(t *testing.T) {
	errInt := errors.New("INT")

	prog := compileProbe(t, `
		func f() {
			print("in f")
		}
		try {
			f()
		} catch e {
			probe.caught(e)
			print("caught", e.message)
		}
	`)
	f := namedFn(t, prog, "f")
	retIP := opIP(t, f, vm.OpRet)

	out := &strings.Builder{}
	log := &errorLog{out: out}
	injected := false
	d := &recordingDebugger{
		onError: log.onError,
		onTrap: func(m *vm.VM, n int64) {
			fn, ip := m.DebugCurrent()
			if fn == f && ip == retIP && !injected {
				injected = true
				m.SignalError(vm.WrapError(nil, errInt, nil))
			}
		},
	}
	m := newHookVM(prog, out, d)
	m.SetDebugTrap(true)
	require.NoError(t, m.Run(nil))
	require.Equal(t, "in f\ncaught INT", strings.TrimSpace(out.String()))

	raises := log.list()
	require.Len(t, raises, 1)
	r := raises[0]
	require.False(t, r.injected, "an error with a type is delivered as it is")
	require.True(t, r.willCatch)
	require.Same(t, f, r.fn, "the error is raised in the function that returns")
	require.Equal(t, retIP, r.ip, "at the instruction that returned")
	require.Equal(t, 3, r.depth)
	require.Equal(t, "f", r.stack[0].Func)

	list, _ := m.GetUserData(caughtKey{}).(*[]vm.Value)
	require.NotNil(t, list)
	require.Len(t, *list, 1)
	require.True(t, (*list)[0] == vm.Value(r.err))
}

// An injected error goes to every coroutine, and OnError is called for it only
// once, for the first coroutine that raises it: the others raise the same error,
// which has its stack by then. Here the main coroutine is running when the error
// arrives, and another one is blocked in sleep. The sleeping coroutine's own
// error, the cancellation that sleep returns, is an error of its own, raised by
// the native function, and not the injected one.
func TestOnErrorInjectedWithAnotherCoroutineBlocked(t *testing.T) {
	errInt := errors.New("INT")

	prog := compileProbe(t, `
		import "co"
		func sleeper() {
			sleep(3600)
		}
		co.start(sleeper)
		print("start")
		while true {
		}
	`)
	log := &errorLog{}
	d := &recordingDebugger{onError: log.onError}
	w := newProbeWriter(nil)
	m := newHookVM(prog, w, d)

	go func() {
		<-w.first
		m.SignalError(errInt)
	}()

	err := m.Run(nil)
	require.ErrorIs(t, err, errInt)

	var injected, cancelled []raise
	for _, r := range log.list() {
		if r.injected {
			injected = append(injected, r)
		} else {
			cancelled = append(cancelled, r)
		}
	}

	require.Len(t, injected, 1, "OnError is called once for the injected error")
	require.Equal(t, uint32(1), injected[0].coroutine, "main was running, and raised it first")

	require.Len(t, cancelled, 1)
	require.Equal(t, uint32(2), cancelled[0].coroutine)
	require.ErrorIs(t, cancelled[0].err, context.Canceled)
	require.Contains(t, cancelled[0].stack[0].Func, "sleep", "raised by the native function")
	require.Nil(t, cancelled[0].fn, "the native function's frame is on top")
}
