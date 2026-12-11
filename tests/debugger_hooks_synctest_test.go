package tests

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// These tests run the program in a synctest bubble: sleep takes no real time,
// and a test can wait until the program is blocked (synctest.Wait) instead of
// guessing how long that takes.

// SignalError interrupts a program that is blocked in a native function, whether
// or not a debugger is attached and whether or not the debug bit is set. The
// injected error replaces the one the cancelled function returns, and nothing is
// trapped on the way out.
func TestSignalErrorInterruptsBlockedProgram(t *testing.T) {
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
			synctest.Test(t, func(t *testing.T) {
				errInt := errors.New("INT")

				prog := compileOrFail(t, `
					print("start")
					sleep(3600)
					print("not reached")
				`)
				d := &recordingDebugger{}
				w := newProbeWriter(&d.traps)
				var dbg vm.Debugger
				if tc.attach {
					dbg = d
				}
				m := newHookVM(prog, w, dbg)
				m.SetDebugTrap(tc.trap)

				var runErr error
				done := make(chan struct{})
				go func() {
					defer close(done)
					runErr = m.Run(nil)
				}()

				// Everything is blocked: the program is in sleep, for an hour of
				// the bubble's time.
				synctest.Wait()
				require.Equal(t, []string{"start"}, w.lines())
				trapsWhenBlocked := d.traps.Load()

				start := time.Now()
				m.SignalError(errInt)
				<-done

				require.ErrorIs(t, runErr, errInt)
				require.Equal(t, []string{"start"}, w.lines())
				require.Zero(t, time.Since(start), "the program slept instead of being interrupted")

				// The stack is the interrupted coroutine's where the error was
				// delivered: the native function has already returned.
				var rerr *vm.RuntimeError
				require.ErrorAs(t, runErr, &rerr)
				require.False(t, rerr.Recoverable(), "an interrupt is a fault")
				require.NotEmpty(t, rerr.Stack)
				require.Equal(t, "main", rerr.Stack[0].Func)
				require.Equal(t, "$main", rerr.Stack[len(rerr.Stack)-1].Func)

				if tc.trap {
					require.NotZero(t, trapsWhenBlocked)
				}
				require.Equal(t, trapsWhenBlocked, d.traps.Load(),
					"traps while the program unwound")
			})
		})
	}
}

// The order of the hooks when a coroutine is blocked while the others run, and
// ends after the main one: OnExit comes after every OnCoroutineExit.
func TestDebuggerCoroutineHooksWithBlockedCoroutine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		prog := compileOrFail(t, `
			import "co"
			func slow() {
				sleep(1)
			}
			func bad() {
				throw "boom"
			}
			co.start(slow)
			co.start(bad)
			print("main done")
		`)
		d := &recordingDebugger{}
		out := &strings.Builder{}
		m := newHookVM(prog, out, d)

		start := time.Now()
		err := m.Run(nil)
		require.Error(t, err)
		require.Equal(t, "main done", strings.TrimSpace(out.String()))
		require.Equal(t, time.Second, time.Since(start), "the slow coroutine ran its course")

		// 2 is blocked in sleep when main starts 3, which fails, and when main ends.
		// 2 is the last to exit.
		events := d.snapshot()
		require.Equal(t, []string{
			"start 1",
			"start 2",
			"start 3",
			"coexit 3 error",
			"coexit 1 ok",
			"coexit 2 ok",
			"exit error",
		}, describeHooks(events))

		// Run returns the error of the first coroutine to end with one.
		require.Same(t, err, events[len(events)-1].err)
		require.Same(t, err, events[3].err)
	})
}
