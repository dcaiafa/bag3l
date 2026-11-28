package tests

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"
)

// These tests run the program in a synctest bubble, as the ones of
// debugger_hooks_synctest_test.go do.

// A coroutine that is blocked in a native function when SignalError is called is
// cancelled, and the function returns an error of its own: sleep returns
// context.Canceled. That is raised first, by the native function, with its frame
// on the call stack, and OnError is called for it. Then the interpreter delivers
// the injected error, which replaces it, and OnError is called for that one, in
// main, with Injected set. The program only ever sees the second.
func TestOnErrorInjectedWhileBlockedInANativeFunction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		errInt := errors.New("INT")

		prog := compileProbe(t, `
			print("start")
			sleep(3600)
			print("not reached")
		`)
		log := &errorLog{}
		d := &recordingDebugger{onError: log.onError}
		w := newProbeWriter(nil)
		m := newHookVM(prog, w, d)

		var runErr error
		done := make(chan struct{})
		go func() {
			defer close(done)
			runErr = m.Run(nil)
		}()

		// Everything is blocked: the program is in sleep.
		synctest.Wait()
		require.Equal(t, []string{"start"}, w.lines())
		require.Empty(t, log.list())

		m.SignalError(errInt)
		<-done

		raises := log.list()
		require.Len(t, raises, 2)

		// The native function's own error: not injected, raised with its frame on
		// top of the call stack.
		cancelled := raises[0]
		require.False(t, cancelled.injected)
		require.ErrorIs(t, cancelled.err, context.Canceled)
		require.Nil(t, cancelled.fn)
		require.Contains(t, cancelled.stack[0].Func, "sleep")
		require.Equal(t, 3, cancelled.depth)

		// The injected error, raised in main when the interpreter delivers it. The
		// native function's frame is gone by then.
		injected := raises[1]
		require.True(t, injected.injected)
		require.ErrorIs(t, injected.err, errInt)
		require.Equal(t, "main", injected.stack[0].Func)
		require.Equal(t, 2, injected.depth)

		// It is the error that the program ends with.
		var rerr = returnedError(t, probeRun{err: runErr})
		require.Same(t, rerr, injected.err)
		require.ErrorIs(t, runErr, errInt)
		require.NotErrorIs(t, runErr, context.Canceled)
	})
}
