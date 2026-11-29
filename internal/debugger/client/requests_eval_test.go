package client_test

import (
	"errors"
	"testing"
	"testing/synctest"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// evalProgram is a program that has what the tests of the requests that evaluate need: a
// stop in main, where base is, a function that takes time, and a native that blocks.
const evalProgram = `
import "dbg"

func main() {
	var base = 10
	dbg.tick()
	print(base)
}
`

// stopInMain runs the debuggee of evalProgram to its stop at dbg.tick(), and returns the
// id of the frame of main.
func stopInMain(t *testing.T, c *client.Conn) int {
	t.Helper()
	ctx := t.Context()
	_, err := c.SetBreakpoints(ctx, dap.Source{Path: dbgtest.MainFile},
		[]dap.SourceBreakpoint{{Line: lineOf(t, evalProgram, "dbg.tick()")}})
	require.NoError(t, err)
	require.NoError(t, c.ConfigurationDone(ctx))
	awaitEvent[*dap.StoppedEvent](t, c)
	stack, err := c.StackTrace(ctx, dap.StackTraceArguments{ThreadId: 1, Levels: 1})
	require.NoError(t, err)
	return stack.StackFrames[0].Id
}

// Evaluate evaluates an expression in the scope of a frame, and gives the value as a
// variable is: with the reference for its children, and in hexadecimal if it is asked to. Its
// failures are classes of the error that errors.Is finds, with the text and the position
// in the *RequestError.
func TestEvaluate(t *testing.T) {
	ctx := t.Context()
	d := startDebuggee(t, withFiles(map[string]string{dbgtest.MainFile: evalProgram}))
	c := d.connect(ctx)

	_, err := c.Evaluate(ctx, dap.EvaluateArguments{Expression: "1"})
	require.ErrorIs(t, err, client.ErrNotStopped, "the program has not started")

	frame := stopInMain(t, c)

	got, err := c.Evaluate(ctx, dap.EvaluateArguments{Expression: "base + 1", FrameId: frame, Context: "repl"})
	require.NoError(t, err)
	require.Equal(t, dap.EvaluateResponseBody{Result: "11", Type: "Int"}, got)

	list, err := c.Evaluate(ctx, dap.EvaluateArguments{Expression: "[base, 255]", FrameId: frame, Context: "watch"})
	require.NoError(t, err)
	require.Equal(t, "list(2) [10, 255]", list.Result)
	require.Equal(t, 2, list.IndexedVariables)
	elems, err := c.Variables(ctx, dap.VariablesArguments{VariablesReference: list.VariablesReference})
	require.NoError(t, err)
	require.Equal(t, "255", elems[1].Value)

	hex, err := c.Evaluate(ctx, dap.EvaluateArguments{
		Expression: "[base, 255]", FrameId: frame, Format: &dap.ValueFormat{Hex: true},
	})
	require.NoError(t, err)
	require.Equal(t, "list(2) [0xa, 0xff]", hex.Result)

	// Without a frame, the scope is the program's: base is not there.
	_, err = c.Evaluate(ctx, dap.EvaluateArguments{Expression: "base"})
	require.ErrorIs(t, err, client.ErrEvalCompile)

	// The text does not compile: the problem, and where it is, from 1.
	_, err = c.Evaluate(ctx, dap.EvaluateArguments{Expression: "base +", FrameId: frame})
	require.ErrorIs(t, err, client.ErrEvalCompile)
	require.NotErrorIs(t, err, client.ErrEvalRuntime)
	var reqErr *client.RequestError
	require.ErrorAs(t, err, &reqErr)
	require.Equal(t, "evaluate", reqErr.Command)
	require.Equal(t, "compile error", reqErr.Message)
	require.Equal(t, "1:7: unexpected EOF", reqErr.Format)
	require.Equal(t, map[string]string{dapwire.ErrVarLine: "1", dapwire.ErrVarColumn: "7"}, reqErr.Variables)
	require.False(t, reqErr.ShowUser)

	// It raises an error.
	_, err = c.Evaluate(ctx, dap.EvaluateArguments{Expression: "base / 0", FrameId: frame})
	require.ErrorIs(t, err, client.ErrEvalRuntime)
	require.NotErrorIs(t, err, client.ErrEvalCompile)
	require.ErrorAs(t, err, &reqErr)
	require.Contains(t, reqErr.Format, "divide by zero")

	// It is a call that returns nothing, which is a runtime error of the language's.
	_, err = c.Evaluate(ctx, dap.EvaluateArguments{Expression: "dbg.tick()", FrameId: frame})
	require.ErrorIs(t, err, client.ErrEvalRuntime)

	// An assignment is not an expression: a request error, with no class.
	_, err = c.Evaluate(ctx, dap.EvaluateArguments{Expression: "base = 1", FrameId: frame})
	require.ErrorAs(t, err, &reqErr)
	require.Equal(t, "not an expression", reqErr.Message)

	require.NoError(t, c.Continue(ctx, 1))
	awaitEvent[*dap.ExitedEvent](t, c)
	_, err = c.Evaluate(ctx, dap.EvaluateArguments{Expression: "1"})
	require.ErrorIs(t, err, client.ErrNotStopped, "the program has exited")
	require.Equal(t, "10\n", d.sess.Output())
}

// A pause ends an evaluation that is blocked, with the class that says that it was
// cancelled, and the program is stopped as it was.
func TestEvaluateCancelledByPause(t *testing.T) {
	ctx := t.Context()
	d := startDebuggee(t, withFiles(map[string]string{dbgtest.MainFile: evalProgram}))
	c := d.connect(ctx)
	frame := stopInMain(t, c)

	done := make(chan error, 1)
	go func() {
		_, err := c.Evaluate(ctx, dap.EvaluateArguments{Expression: "dbg.block()", FrameId: frame})
		done <- err
	}()
	d.sess.WaitBlocked(1)
	require.NoError(t, c.Pause(ctx, 1))

	err := receive(t, done)
	require.ErrorIs(t, err, client.ErrCancelled)
	got, err := c.Evaluate(ctx, dap.EvaluateArguments{Expression: "base", FrameId: frame})
	require.NoError(t, err)
	require.Equal(t, "10", got.Result)
}

// An evaluation of a context that has a time limit is aborted when it takes longer, and
// is told as a timeout.
func TestEvaluateTimesOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		d := startDebuggee(t, withFiles(map[string]string{dbgtest.MainFile: evalProgram}))
		c := d.connect(ctx)
		frame := stopInMain(t, c)

		_, err := c.Evaluate(ctx, dap.EvaluateArguments{Expression: "sleep(3600)", FrameId: frame, Context: "hover"})
		require.ErrorIs(t, err, client.ErrEvalTimeout)
		got, err := c.Evaluate(ctx, dap.EvaluateArguments{Expression: "base", FrameId: frame, Context: "hover"})
		require.NoError(t, err)
		require.Equal(t, "10", got.Result)
	})
}

// SetExpression assigns to what an expression names, with the value of an expression, and
// answers with the new value as Evaluate does; SetVariable takes an expression as its
// value as well. What is refused or fails is a class of the error.
func TestSetExpression(t *testing.T) {
	ctx := t.Context()
	d := startDebuggee(t, withFiles(map[string]string{dbgtest.MainFile: evalProgram}))
	c := d.connect(ctx)
	frame := stopInMain(t, c)

	set, err := c.SetExpression(ctx, dap.SetExpressionArguments{Expression: "base", Value: "base * 3", FrameId: frame})
	require.NoError(t, err)
	require.Equal(t, dap.SetExpressionResponseBody{Value: "30", Type: "Int"}, set)

	hex, err := c.SetExpression(ctx, dap.SetExpressionArguments{
		Expression: "base", Value: "255", FrameId: frame, Format: &dap.ValueFormat{Hex: true},
	})
	require.NoError(t, err)
	require.Equal(t, "0xff", hex.Value)

	scopes, err := c.Scopes(ctx, frame)
	require.NoError(t, err)
	setVar, err := c.SetVariable(ctx, dap.SetVariableArguments{
		VariablesReference: scopes[0].VariablesReference, Name: "base", Value: "base + 1",
	})
	require.NoError(t, err)
	require.Equal(t, dap.SetVariableResponseBody{Value: "256", Type: "Int"}, setVar)

	var reqErr *client.RequestError
	_, err = c.SetExpression(ctx, dap.SetExpressionArguments{Expression: "main", Value: "1", FrameId: frame})
	require.ErrorIs(t, err, client.ErrEvalCompile, "a function cannot be assigned")
	require.ErrorAs(t, err, &reqErr)
	require.Equal(t, "setExpression", reqErr.Command)
	require.True(t, reqErr.ShowUser)
	_, err = c.SetExpression(ctx, dap.SetExpressionArguments{Expression: "base", Value: "1 / 0", FrameId: frame})
	require.ErrorIs(t, err, client.ErrEvalRuntime)
	_, err = c.SetVariable(ctx, dap.SetVariableArguments{
		VariablesReference: scopes[0].VariablesReference, Name: "base", Value: "1 +",
	})
	require.ErrorIs(t, err, client.ErrEvalCompile)

	require.NoError(t, c.Continue(ctx, 1))
	awaitEvent[*dap.ExitedEvent](t, c)
	require.Equal(t, "256\n", d.sess.Output(), "the program saw what was assigned")
}

// Completions offers what the text can be completed with at the position, and the
// replacement of each: where the word starts, and its length, in the client's columns.
func TestCompletions(t *testing.T) {
	ctx := t.Context()
	d := startDebuggee(t, withFiles(map[string]string{dbgtest.MainFile: evalProgram}))
	c := d.connect(ctx)

	_, err := c.Completions(ctx, dap.CompletionsArguments{Text: "ba", Column: 3})
	require.ErrorIs(t, err, client.ErrNotStopped)

	frame := stopInMain(t, c)

	items, err := c.Completions(ctx, dap.CompletionsArguments{FrameId: frame, Text: "1 + ba", Column: 7})
	require.NoError(t, err)
	require.NotEmpty(t, items)
	require.Equal(t, "base", items[0].Label, "the names of the frame come first")
	require.Equal(t, dap.CompletionItemType("variable"), items[0].Type)
	require.Equal(t, 5, items[0].Start)
	require.Equal(t, 2, items[0].Length)

	items, err = c.Completions(ctx, dap.CompletionsArguments{FrameId: frame, Text: "dbg.", Column: 5})
	require.NoError(t, err)
	var labels []string
	for _, item := range items {
		labels = append(labels, item.Label)
	}
	require.Equal(t, []string{"block", "nap", "tick"}, labels)

	items, err = c.Completions(ctx, dap.CompletionsArguments{FrameId: frame, Text: "nosuch.", Column: 8})
	require.NoError(t, err)
	require.NotNil(t, items)
	require.Empty(t, items)
}

// The classes of error that the client tells apart are those of the ids that the debuggee
// gives, and none of the others.
func TestRequestErrorClasses(t *testing.T) {
	classes := map[int]error{
		dapwire.ErrIDNotStopped:     client.ErrNotStopped,
		dapwire.ErrIDExited:         client.ErrExited,
		dapwire.ErrIDCancelled:      client.ErrCancelled,
		dapwire.ErrIDEvalCompile:    client.ErrEvalCompile,
		dapwire.ErrIDEvalRuntime:    client.ErrEvalRuntime,
		dapwire.ErrIDEvalTimeout:    client.ErrEvalTimeout,
		dapwire.ErrIDEvalInProgress: client.ErrEvalInProgress,
	}
	for id, class := range classes {
		err := error(&client.RequestError{Command: "evaluate", ID: id})
		for _, other := range classes {
			require.Equal(t, other == class, errors.Is(err, other), "id %d, class %v", id, other)
		}
	}
	require.NotErrorIs(t, &client.RequestError{ID: dapwire.ErrIDGeneric}, client.ErrEvalRuntime)
}
