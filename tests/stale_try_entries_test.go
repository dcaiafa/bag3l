package tests

import (
	"errors"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// A break or a continue that leaves a try statement, in the body of a loop, leaves
// the entries of that try on top of the entries of the statements around it. The
// OpEndTry of the statement around it drops them first, and then removes its own
// entries. The try statement of a for loop is such a statement, and its entries are
// not offered to the program but to a fault, so an entry of it that is left behind
// is entered by the next fault of the frame, with a $iter that the next run of the
// loop has reset (the for statement in the body of another one).

// A fault that is raised while the iterable of the second run of an inner loop is
// evaluated, when the first run ended with a continue inside a try, is the fault
// that the program ends with. The iterator that the stale handler would have closed
// is nil by then, and closing it would be an error of its own that replaced the
// fault.
func TestStaleImplicitEntryDoesNotReplaceAFault(t *testing.T) {
	out := btesting.RunFault(t, `
		var data = {a: {lines: ["x", "", "y"]}, b: nil}

		func main() {
			for name in ["a", "b"] {
				for line in data[name].lines {
					try {
						if line == "" {
							continue
						}
						print(name, line)
					} catch e {
						print("skip", e.message)
					}
				}
			}
		}
	`, "cannot index nil value")
	require.Equal(t, "a x\na y", out)
}

// The same with an error with a type: a try around both loops catches it.
func TestStaleImplicitEntryDoesNotReplaceAnError(t *testing.T) {
	RunO(t, `
		func compute(i) {
			if i == 1 {
				throw "typed error from compute"
			}
			return [1, 2]
		}

		func main() {
			try {
				for i in [0, 1] {
					for x in compute(i) {
						try {
							break
						} catch {
						}
					}
				}
			} catch e {
				print("caught:", e.message)
			}
		}
	`, `caught: typed error from compute`)
}

// The same with an interrupt: the program ends with it, and it is the error that
// Run returns, injected and raised once. The program waits for the first print
// before it signals, so nothing depends on timing.
func TestStaleImplicitEntryDoesNotReplaceAnInterrupt(t *testing.T) {
	prog := compileOrFail(t, `
		func compute(i) {
			if i == 1 {
				print("evaluating")
				while true {
				}
			}
			return [1, 2]
		}

		for i in [0, 1] {
			for x in compute(i) {
				try {
					break
				} catch {
				}
			}
		}
	`)
	w := newProbeWriter(nil)
	d := &recordingDebugger{}
	m := newHookVM(prog, w, d)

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
	require.True(t, rerr.Injected())
	require.Equal(t, int64(1), d.errors.Load())
	require.Equal(t, []string{"evaluating"}, w.lines())
}

// A try that a break or a continue left is gone when the try around it ends, and so
// is that one: an error with a type that is thrown after the statement goes to the
// try that is around it, in the caller, and neither the catch block of the try that
// was left nor the one of the statement around it runs. The loop is a for loop, whose
// own try statement is dropped the same way.
func TestEndTryDropsTheEntriesThatABreakOrAContinueLeft(t *testing.T) {
	tests := []struct {
		name  string
		leave string
		out   string
	}{
		{"break", "break", "body 1\ncaught later"},
		{"continue", "continue", "body 1\nbody 2\ncaught later"},
	}

	for _, tt := range tests {
		RunSubO(t, tt.name, `
			func f() {
				try {
					for x in [1, 2] {
						print("body", x)
						try {
							`+tt.leave+`
						} catch e {
							print("stale inner catch")
						}
					}
				} catch e {
					print("stale outer catch")
				}
				throw "later"
			}

			try {
				f()
			} catch e {
				print("caught", e.message)
			}
		`, tt.out)
	}
}
