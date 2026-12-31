package tests

import (
	"errors"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	"github.com/stretchr/testify/require"
)

// An error injected from outside is a fault when it is a plain Go error, as an
// interrupt is: no clause catches it, catch-all included, the defers of the
// frames it leaves run, and Run returns it.
func TestInterrupt(t *testing.T) {
	prog := compileOrFail(t, `
		func stuff() {
			defer print("defer stuff")
			try {
				print("start")
				while true {
				}
			} catch e {
				print("caught", e.message)
			}
		}
		defer print("defer main")
		stuff()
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
	require.True(t, rerr.Injected())
	require.Equal(t, []string{"start", "defer stuff", "defer main"}, w.lines())
}

// An error injected from outside that has a type (vm.NewError) is delivered as it
// is, and caught by its type like a thrown error: the clause of another type is
// skipped, and the program goes on.
func TestInterruptWithATypedError(t *testing.T) {
	prog := compileOrFail(t, `
		func stuff() {
			try {
				print("start")
				while true {
				}
			} catch e is error.IO {
				print("io")
			} catch e is error.Timeout {
				print("caught", e.message, type_of(e) == error.Timeout)
			}
		}
		stuff()
		print("after")
	`)
	w := newProbeWriter(nil)
	m := newHookVM(prog, w, nil)

	go func() {
		<-w.first
		m.SignalError(vm.NewError(core.TimeoutErrorType, "deadline", nil))
	}()

	require.NoError(t, m.Run(nil))
	require.Equal(t, []string{"start", "caught timeout: deadline true", "after"}, w.lines())
}
