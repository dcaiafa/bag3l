package debugger_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// The step methods fail like Continue in the states that a step is not valid in, and
// a call that fails changes nothing.
func TestStepErrors(t *testing.T) {
	g := debugger.GranularityStatement
	stepAll := func(e *debugger.Engine, co uint32) []error {
		return []error{e.StepInto(co, g), e.StepOver(co, g), e.StepOut(co, g)}
	}
	requireAll := func(t *testing.T, want error, errs []error) {
		t.Helper()
		for i, err := range errs {
			require.ErrorIs(t, err, want, "method %d", i)
		}
	}

	t.Run("not started", func(t *testing.T) {
		s := dbgtest.New(t, stepProgram, dbgtest.NoRun())
		requireAll(t, debugger.ErrNotStarted, stepAll(s.Engine(), 1))

		s = bpStart(t, stepProgram)
		require.Equal(t, debugger.StateWaiting, s.Engine().State())
		requireAll(t, debugger.ErrNotStarted, stepAll(s.Engine(), 1))
	})

	t.Run("running", func(t *testing.T) {
		s := dbgtest.New(t, engineBusyProgram)
		s.WaitTicks(1)
		requireAll(t, debugger.ErrNotStopped, stepAll(s.Engine(), 1))
	})

	t.Run("exited", func(t *testing.T) {
		s := dbgtest.New(t, stepProgram)
		require.NoError(t, s.WaitExit())
		requireAll(t, debugger.ErrExited, stepAll(s.Engine(), 1))
	})

	t.Run("stopped", func(t *testing.T) {
		s := stepStopAt(t, stepProgram, "var x = add(1, 2)")
		e := s.Engine()

		// A coroutine that is not alive, and a granularity that is none of them.
		requireAll(t, debugger.ErrNoSuchCoroutine, stepAll(e, 99))
		require.ErrorIs(t, e.StepInto(1, 0), debugger.ErrInvalidGranularity)
		require.ErrorIs(t, e.StepOver(1, debugger.GranularityInstruction+1), debugger.ErrInvalidGranularity)

		// From a function that runs in the stop, which cannot wait for it to end.
		var inStop []error
		require.NoError(t, e.WhileStopped(func(debugger.StopInfo) { inStop = stepAll(e, 1) }))
		requireAll(t, debugger.ErrReentrant, inStop)

		// Nothing changed: the program is stopped where it was, and steps.
		info, ok := e.CurrentStop()
		require.True(t, ok)
		require.Equal(t, debugger.StopBreakpoint, info.Reason)
		require.Empty(t, s.Pending(), "no event: Continued is not sent for a step that did not start")
		require.Equal(t, stepAt{Name: "main", Text: `print("x", x)`, Depth: 2},
			stepOver(t, s, stepProgram, g))

		// Out takes no granularity, whatever it is. Out of main is the program's own
		// function, which calls it: it has no source, and the stop is after the call.
		out := stepRun(t, s, stepProgram, 1, func(e *debugger.Engine) error { return e.StepOut(1, 0) })
		require.Equal(t, stepAt{Name: "<program>", Depth: 1, Mid: true}, out)
	})
}
