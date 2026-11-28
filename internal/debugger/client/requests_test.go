package client_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// Each typed request goes through a real debuggee once, in the course of a session:
// what is set before the program starts, what a stop shows of the program and of its
// code, and the requests that run it, with the events they cause, in order.
func TestTypedRequests(t *testing.T) {
	ctx := t.Context()
	d := startDebuggee(t)
	c := d.connect(ctx)
	src := dap.Source{Path: dbgtest.MainFile}
	sumLine := lineOf(t, program, "var sum = a + b")
	callLine := lineOf(t, program, "var n = add(base, 2)")

	// Before the program starts.
	bps, err := c.SetBreakpoints(ctx, src, []dap.SourceBreakpoint{{Line: callLine}})
	require.NoError(t, err)
	require.Len(t, bps, 1)
	require.True(t, bps[0].Verified, "%+v", bps[0])
	require.Equal(t, callLine, bps[0].Line)

	// What is not bound is told with the reason, and nothing is stopped by it.
	fnBps, err := c.SetFunctionBreakpoints(ctx, []dap.FunctionBreakpoint{{Name: "nosuch"}})
	require.NoError(t, err)
	require.Len(t, fnBps, 1)
	require.False(t, fnBps[0].Verified)
	require.Contains(t, fnBps[0].Message, "nosuch")
	instrBps, err := c.SetInstructionBreakpoints(ctx, []dap.InstructionBreakpoint{{InstructionReference: "next"}})
	require.NoError(t, err)
	require.Len(t, instrBps, 1)
	require.False(t, instrBps[0].Verified)

	require.NoError(t, c.ConfigurationDone(ctx))
	stopped := awaitEvent[*dap.StoppedEvent](t, c)
	require.Equal(t, "breakpoint", stopped.Body.Reason)
	require.Equal(t, []int{bps[0].Id}, stopped.Body.HitBreakpointIds)

	// What the stop shows of the program.
	threads, err := c.Threads(ctx)
	require.NoError(t, err)
	require.Equal(t, []dap.Thread{{Id: 1, Name: "main"}}, threads)

	stack, err := c.StackTrace(ctx, dap.StackTraceArguments{ThreadId: 1})
	require.NoError(t, err)
	require.Equal(t, 2, stack.TotalFrames)
	main := stack.StackFrames[0]
	require.Equal(t, "main", main.Name)
	require.Equal(t, callLine, main.Line)

	scopes, err := c.Scopes(ctx, main.Id)
	require.NoError(t, err)
	require.Equal(t, "Locals", scopes[0].Name)
	locals, err := c.Variables(ctx, dap.VariablesArguments{VariablesReference: scopes[0].VariablesReference})
	require.NoError(t, err)
	require.Equal(t, []dap.Variable{{Name: "base", Value: "10", Type: "Int", EvaluateName: "base"}}, locals)
	set, err := c.SetVariable(ctx, dap.SetVariableArguments{
		VariablesReference: scopes[0].VariablesReference, Name: "base", Value: "20",
	})
	require.NoError(t, err)
	require.Equal(t, dap.SetVariableResponseBody{Value: "20", Type: "Int"}, set)

	coroutines, err := c.Coroutines(ctx)
	require.NoError(t, err)
	require.Len(t, coroutines, 1)
	require.Equal(t, 1, coroutines[0].ID)
	require.Equal(t, "main", coroutines[0].Name)
	require.Equal(t, dapwire.CoroutineStateRunning, coroutines[0].State)

	// What it shows of the code.
	require.NotNil(t, main.Source)
	require.Positive(t, main.Source.SourceReference, "the client asks for a reference for every source")
	text, err := c.Source(ctx, *main.Source)
	require.NoError(t, err)
	require.Equal(t, program, text)
	loaded, err := c.LoadedSources(ctx)
	require.NoError(t, err)
	require.Len(t, loaded, 1)
	require.Equal(t, dbgtest.MainFile, loaded[0].Path)
	require.Equal(t, "SHA256", string(loaded[0].Checksums[0].Algorithm))

	locations, err := c.BreakpointLocations(ctx, dap.BreakpointLocationsArguments{Source: src, Line: sumLine})
	require.NoError(t, err)
	require.Equal(t, []dap.BreakpointLocation{{Line: sumLine, Column: 2}}, locations)

	funcs, err := c.Functions(ctx, "main.add")
	require.NoError(t, err)
	require.Len(t, funcs, 1)
	require.Equal(t, "add", funcs[0].Name)
	at, err := c.FunctionAt(ctx, dapwire.FunctionAtArguments{Address: main.InstructionPointerReference})
	require.NoError(t, err)
	require.Equal(t, "main", at.Name)
	insts, err := c.Disassemble(ctx, dap.DisassembleArguments{MemoryReference: funcs[0].BaseAddress, InstructionCount: 3})
	require.NoError(t, err)
	require.Len(t, insts, 3)
	require.Equal(t, "main.add", insts[0].Symbol)
	pkgs, err := c.Packages(ctx)
	require.NoError(t, err)
	require.Equal(t, "main", pkgs[len(pkgs)-1].Name)

	// Running the program: the response to the request, then the events it causes.
	require.NoError(t, c.StepIn(ctx, 1, ""))
	require.Equal(t, 1, nextEvent[*dap.ContinuedEvent](t, c).Body.ThreadId)
	require.Equal(t, "step", nextEvent[*dap.StoppedEvent](t, c).Body.Reason)
	inAdd, err := c.StackTrace(ctx, dap.StackTraceArguments{ThreadId: 1, Levels: 1})
	require.NoError(t, err)
	require.Equal(t, "add", inAdd.StackFrames[0].Name)
	require.Equal(t, sumLine, inAdd.StackFrames[0].Line)

	require.NoError(t, c.Next(ctx, 1, ""))
	require.Equal(t, "step", awaitEvent[*dap.StoppedEvent](t, c).Body.Reason)

	require.NoError(t, c.StepOut(ctx, 1, ""))
	require.Equal(t, "step", awaitEvent[*dap.StoppedEvent](t, c).Body.Reason)
	backInMain, err := c.StackTrace(ctx, dap.StackTraceArguments{ThreadId: 1, Levels: 1})
	require.NoError(t, err)
	require.Equal(t, "main", backInMain.StackFrames[0].Name)

	require.NoError(t, c.Pause(ctx, 1), "pause does nothing for a program that is stopped")

	require.NoError(t, c.Continue(ctx, 1))
	exited := awaitEvent[*dap.ExitedEvent](t, c)
	require.Zero(t, exited.Body.ExitCode)
	awaitEvent[*dap.TerminatedEvent](t, c)
	require.Equal(t, "22\n", d.sess.Output(), "the variable that was set is what the program used")
}
