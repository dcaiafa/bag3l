package debugger_test

import (
	"context"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// The tests of evaluation stop programs the way those of the data view do (varsStart,
// dbg.pause), and evaluate in the frames of the stop. Every helper of them is prefixed
// eval, and reads the engine of a varsEnv.

// evalOf evaluates text in the frame, as the user's own expression (EvalRepl), and
// fails the test if it does not give a value.
func evalOf(t *testing.T, env *varsEnv, frame debugger.Frame, text string) debugger.Variable {
	t.Helper()
	v, err := env.e.Evaluate(context.Background(), frame.ID, text, debugger.EvalRepl)
	require.NoError(t, err, "evaluating %s", text)
	return v
}

// evalShow is the summary of the value of text in the frame.
func evalShow(t *testing.T, env *varsEnv, frame debugger.Frame, text string) string {
	t.Helper()
	return evalOf(t, env, frame, text).Value
}

// evalFails evaluates text in the frame, which must fail, and returns the error.
func evalFails(t *testing.T, env *varsEnv, frame debugger.Frame, text string) error {
	t.Helper()
	_, err := env.e.Evaluate(context.Background(), frame.ID, text, debugger.EvalRepl)
	require.Error(t, err, "evaluating %s", text)
	return err
}

// evalAssign assigns, in the frame, and fails the test if it is refused.
func evalAssign(t *testing.T, env *varsEnv, frame debugger.Frame, lvalue, expr string) {
	t.Helper()
	err := env.e.Assign(context.Background(), frame.ID, lvalue, expr)
	require.NoError(t, err, "assigning %s = %s", lvalue, expr)
}

// evalBlocking starts an evaluation in the frame that blocks until it is cancelled
// (dbg.block, which waits for the session to unblock it), on a goroutine of its own,
// and returns when the expression is blocked. The channel gets the evaluation's error
// when it ends.
func evalBlocking(t *testing.T, env *varsEnv, frame debugger.Frame) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := env.e.Evaluate(context.Background(), frame.ID, "dbg.block()", debugger.EvalRepl)
		done <- err
	}()
	env.s.WaitBlocked(1)
	return done
}

// evalEnded returns the error of an evaluation that evalBlocking started, which must
// end: a test that expects the engine to cancel it fails, and does not hang, if it
// does not.
func evalEnded(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(dbgtest.DefaultTimeout):
		t.Fatalf("the evaluation was not cancelled within %v", dbgtest.DefaultTimeout)
		return nil
	}
}
