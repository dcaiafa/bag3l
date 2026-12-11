package tests

import (
	"errors"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// A fault that leaves a for loop closes the iterator of the loop, so the defers of
// the generator run, and they run before those of the frame. The fault still ends
// the program. The programs print from the defers, which is how they show what ran
// and in which order.
func TestFaultInALoopBodyClosesTheIterator(t *testing.T) {
	tests := []struct {
		name  string
		fault string
		msg   string
	}{
		{"builtin_used_wrongly", `sort(5)`, `value of type "Int" is not iterable`},
		{"divide_by_zero", `var z = 1 / 0`, `divide by zero`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := btesting.RunFault(t, `
				func gen() {
					defer print("defer gen")
					yield 1
					yield 2
				}
				defer print("defer main")
				for x in gen() {
					print("body", x)
					`+tt.fault+`
				}
				print("not reached")
			`, tt.msg)
			require.Equal(t, "body 1\ndefer gen\ndefer main", out)
		})
	}
}

// An interrupt is a fault: when it arrives in the body of a loop, the iterator of
// the loop is closed, and then the defers of the frame run. The program waits for
// the first print before it signals, so nothing depends on timing.
func TestInterruptInALoopBodyClosesTheIterator(t *testing.T) {
	prog := compileOrFail(t, `
		func gen() {
			defer print("defer gen")
			yield 1
			yield 2
		}
		defer print("defer main")
		for x in gen() {
			print("body", x)
			while true {
			}
		}
		print("not reached")
	`)
	w := newProbeWriter(nil)
	m := newHookVM(prog, w, nil)

	errInt := errors.New("INT")
	go func() {
		<-w.first
		m.SignalError(errInt)
	}()

	err := m.Run(nil)
	require.ErrorIs(t, err, errInt)
	var rerr *vm.RuntimeError
	require.ErrorAs(t, err, &rerr)
	require.False(t, rerr.Recoverable())
	require.Equal(t, []string{"body 1", "defer gen", "defer main"}, w.lines())
}

// Two loops, one inside the other: the fault closes the inner iterator first, then
// the outer one, and then the defers of the frame run.
func TestFaultInNestedLoopsClosesTheInnerIteratorFirst(t *testing.T) {
	out := btesting.RunFault(t, `
		func gen(name) {
			defer print("defer " + name)
			yield 1
			yield 2
		}
		defer print("defer main")
		for x in gen("outer") {
			print("outer body", x)
			for y in gen("inner") {
				print("inner body", y)
				var z = 1 / 0
			}
		}
		print("not reached")
	`, "divide by zero")
	require.Equal(t, "outer body 1\ninner body 1\ndefer inner\ndefer outer\ndefer main", out)
}

// No try of the program catches a fault, whether it is inside the loop, between the
// fault and the handler of the loop that closes the iterator, or around it. The
// try that is inside is left without being entered, and the iterator is closed all
// the same.
func TestFaultIsNotCaughtByATryAroundALoop(t *testing.T) {
	clauses := []struct{ name, clause string }{
		{"catch_all", `catch e {`},
		{"catch_error", `catch e of error.Error {`},
	}
	for _, c := range clauses {
		t.Run("inside_"+c.name, func(t *testing.T) {
			out := btesting.RunFault(t, `
				func gen() {
					defer print("defer gen")
					yield 1
					yield 2
				}
				for x in gen() {
					try {
						print("body", x)
						var z = 1 / 0
					} `+c.clause+`
						print("caught inside", e.message)
					}
				}
				print("not reached")
			`, "divide by zero")
			require.Equal(t, "body 1\ndefer gen", out)
		})

		t.Run("around_"+c.name, func(t *testing.T) {
			out := btesting.RunFault(t, `
				func gen() {
					defer print("defer gen")
					yield 1
					yield 2
				}
				try {
					for x in gen() {
						print("body", x)
						var z = 1 / 0
					}
				} `+c.clause+`
					print("caught around", e.message)
				}
				print("not reached")
			`, "divide by zero")
			require.Equal(t, "body 1\ndefer gen", out)
		})
	}
}

// A defer that fails while an error unwinds its frame: the first error goes on,
// unless the error of the defer is a fault and the first is not. The programs
// print from a defer that runs before the failing one, to show that the
// unwinding was not cut short.
func TestFaultFromADeferOutranksAnErrorWithAType(t *testing.T) {
	// The caller has a catch-all clause. The fault of the defer is the error of the
	// frame as it is, and the clause does not run.
	out := btesting.RunFault(t, `
		func f() {
			defer func() {
				var z = 1 / 0
			}()
			defer print("defer f")
			throw "typed"
		}
		try {
			f()
		} catch e {
			print("caught", e.message)
		}
		print("not reached")
	`, "divide by zero")
	require.Equal(t, "defer f", out)
}

// An interrupt that is delivered while the defer of a frame runs, and the frame is
// unwinding an error with a type, is a fault like any other: it is not lost to the
// error that the caller would catch.
func TestInterruptDuringADeferOutranksAnErrorWithAType(t *testing.T) {
	prog := compileOrFail(t, `
		func f() {
			defer func() {
				print("in defer")
				while true {
				}
			}()
			throw "typed"
		}
		try {
			f()
		} catch e {
			print("caught", e.message)
		}
		print("not reached")
	`)
	w := newProbeWriter(nil)
	m := newHookVM(prog, w, nil)

	errInt := errors.New("INT")
	go func() {
		<-w.first
		m.SignalError(errInt)
	}()

	err := m.Run(nil)
	require.ErrorIs(t, err, errInt)
	var rerr *vm.RuntimeError
	require.ErrorAs(t, err, &rerr)
	require.False(t, rerr.Recoverable())
	require.Equal(t, []string{"in defer"}, w.lines())
}

// The other pairs of errors keep the first one.
func TestDeferErrorKeepsTheFirstErrorOtherwise(t *testing.T) {
	// An error with a type from a defer, while a fault unwinds: the fault goes on.
	out := btesting.RunFault(t, `
		func f() {
			defer func() {
				throw "second"
			}()
			defer print("defer f")
			var z = 1 / 0
		}
		try {
			f()
		} catch e {
			print("caught", e.message)
		}
		print("not reached")
	`, "divide by zero")
	require.Equal(t, "defer f", out)

	// An error with a type from a defer, while another unwinds: the caller catches
	// the first.
	btesting.RunO(t, `
		func f() {
			defer func() {
				throw "second"
			}()
			defer print("defer f")
			throw "first"
		}
		try {
			f()
		} catch e {
			print("caught", e.message)
		}
		print("after")
	`, `
defer f
caught first
after
`)

	// A fault from a defer, while a fault unwinds: the first one goes on.
	out = btesting.RunFault(t, `
		func f() {
			defer func() {
				sort(5)
			}()
			defer print("defer f")
			var z = 1 / 0
		}
		f()
		print("not reached")
	`, "divide by zero")
	require.Equal(t, "defer f", out)
}

// The handler of a for loop closes its iterator with the error that is leaving the
// loop ($close_iter). An error with a type that leaves the loop is lost to a fault
// that the close raises: the program ends with the fault, and the clause that would
// have caught the error does not run.
func TestFaultFromTheCloseOfALoopOutranksAnErrorWithAType(t *testing.T) {
	out := btesting.RunFault(t, `
		func gen() {
			defer func() {
				print("gen closed")
				var z = 1 / 0
			}()
			yield 1
			yield 2
		}
		try {
			for x in gen() {
				print("body", x)
				throw "typed"
			}
		} catch e {
			print("caught", e.message)
		}
		print("not reached")
	`, "divide by zero")
	require.Equal(t, "body 1\ngen closed", out)
}
