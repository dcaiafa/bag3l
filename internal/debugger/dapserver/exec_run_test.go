package dapserver_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// stepRequest returns the stepIn, next or stepOut request of a thread, as the command
// names it.
func stepRequest(command string, thread int, granularity dap.SteppingGranularity) dap.RequestMessage {
	switch command {
	case "stepIn":
		return &dap.StepInRequest{
			Request:   dapwire.RequestHeader(command),
			Arguments: dap.StepInArguments{ThreadId: thread, Granularity: granularity},
		}
	case "stepOut":
		return &dap.StepOutRequest{
			Request:   dapwire.RequestHeader(command),
			Arguments: dap.StepOutArguments{ThreadId: thread, Granularity: granularity},
		}
	default:
		return &dap.NextRequest{
			Request:   dapwire.RequestHeader(command),
			Arguments: dap.NextArguments{ThreadId: thread, Granularity: granularity},
		}
	}
}

// step sends a stepping request and waits for the stop that ends the step. The
// response comes first, then continued, then the stopped event, the reason of which is
// step. It returns the top frame of the thread where the program stopped.
func step(t *testing.T, eh *execHarness, c *daptest.Client, command string, granularity dap.SteppingGranularity) dap.StackFrame {
	t.Helper()
	mark := len(eh.tr.Summary())
	daptest.CallAs[dap.ResponseMessage](c, stepRequest(command, 1, granularity))
	daptest.ExpectEvent[*dap.ContinuedEvent](c)
	stopped := daptest.ExpectEvent[*dap.StoppedEvent](c)
	require.Equal(t, []string{"response:" + command, "event:continued", "event:stopped"}, eh.since(mark))
	require.Equal(t, "step", stopped.Body.Reason)
	require.Equal(t, 1, stopped.Body.ThreadId)
	return callStackTrace(t, c, 1, 0, 1).StackFrames[0]
}

// next, stepIn and stepOut run the program until the end of the step, and the stop
// that ends it is a stopped event of the reason step, behind the response and the
// continued event. A step out reports what the function returned.
func TestSteppingRequests(t *testing.T) {
	src := `
import "dbg"

func add(a, b) {
	var sum = a + b
	return sum
}

func main() {
	var n = add(1, 2)
	dbg.tick()
	print(n)
}
`
	eh := startExec(t, src)
	c := eh.connect()
	callLine := lineOf(t, src, "var n = add(1, 2)")
	sumLine := lineOf(t, src, "var sum = a + b")
	returnLine := lineOf(t, src, "return sum")
	tickLine := lineOf(t, src, "dbg.tick()")
	printLine := lineOf(t, src, "print(n)")
	callSetBreakpoints(t, c, "main.b3", dap.SourceBreakpoint{Line: callLine})
	c.ConfigurationDone()
	daptest.ExpectEvent[*dap.StoppedEvent](c)

	// Into the call: the first statement of the function.
	top := step(t, eh, c, "stepIn", "")
	require.Equal(t, "add", top.Name)
	require.Equal(t, sumLine, top.Line)

	top = step(t, eh, c, "next", "line")
	require.Equal(t, "add", top.Name)
	require.Equal(t, returnLine, top.Line)

	// Out of it: back in the caller, where the call returns, with what it returned as
	// the first variable of the locals, which cannot be assigned.
	top = step(t, eh, c, "stepOut", "")
	require.Equal(t, "main", top.Name)
	require.Equal(t, callLine, top.Line)
	locals := callScopes(t, c, top.Id)[0]
	first := callVariables(t, c, locals.VariablesReference)[0]
	require.Equal(t, "$ret", first.Name)
	require.Equal(t, "list(1) [3]", first.Value)
	require.Equal(t, []string{"readOnly"}, first.PresentationHint.Attributes)

	// So are its elements: they carry the hint, and setVariable refuses them.
	item := callVariables(t, c, first.VariablesReference)[0]
	require.Equal(t, "[0]", item.Name)
	require.Equal(t, []string{"readOnly"}, item.PresentationHint.Attributes)
	refused := callError(t, c, &dap.SetVariableRequest{
		Request:   dapwire.RequestHeader("setVariable"),
		Arguments: dap.SetVariableArguments{VariablesReference: first.VariablesReference, Name: "[0]", Value: "1"},
	})
	require.Equal(t, "the variable is read-only: [0]", refused.Message)

	// One instruction on: the statement ended with the call, and the next starts there.
	before := top.InstructionPointerReference
	top = step(t, eh, c, "next", "instruction")
	require.Equal(t, offsetAddress(t, before, 1), top.InstructionPointerReference)
	require.Equal(t, tickLine, top.Line)
	require.Equal(t, 2, top.Column)

	// The statement granularity is the default: the next statement start.
	top = step(t, eh, c, "next", "")
	require.Equal(t, printLine, top.Line)

	// What cannot be done: a granularity that is not one, and a thread that is not there.
	bad := callError(t, c, stepRequest("next", 1, "bogus"))
	require.Equal(t, "invalid request", bad.Message)
	require.Contains(t, bad.Body.Error.Format, "bogus")
	gone := callError(t, c, stepRequest("stepIn", 99, ""))
	require.Equal(t, "unknown thread", gone.Message)

	// After those the program is where it was, and goes on to its end.
	require.Equal(t, printLine, callStackTrace(t, c, 1, 0, 1).StackFrames[0].Line)
	callContinue(t, c)
	daptest.ExpectEvent[*dap.ContinuedEvent](c)
	daptest.ExpectEvent[*dap.ThreadEvent](c)
	daptest.ExpectEvent[*dap.ExitedEvent](c)
	daptest.ExpectEvent[*dap.TerminatedEvent](c)
	require.Equal(t, "3\n", eh.s.Output())
}

// pause stops a program that runs, behind its response, and continue resumes it with
// allThreadsContinued, as it does a stop that pause made. Every request that needs the
// program to be stopped fails with notStopped while it runs.
func TestPauseAndContinue(t *testing.T) {
	src := `
import "dbg"

func main() {
	while true {
		dbg.tick()
	}
}
`
	eh := startExec(t, src)
	c := eh.connect()
	c.ConfigurationDone()
	eh.s.WaitTicks(100)

	for _, req := range []dap.RequestMessage{
		&dap.ContinueRequest{Request: dapwire.RequestHeader("continue"), Arguments: dap.ContinueArguments{ThreadId: 1}},
		stepRequest("next", 1, ""),
		&dap.StackTraceRequest{Request: dapwire.RequestHeader("stackTrace"), Arguments: dap.StackTraceArguments{ThreadId: 1}},
		&dap.ScopesRequest{Request: dapwire.RequestHeader("scopes"), Arguments: dap.ScopesArguments{FrameId: 1}},
	} {
		running := callError(t, c, req)
		require.Equal(t, "notStopped", running.Message, req.GetRequest().Command)
	}

	for range 2 {
		mark := len(eh.tr.Summary())
		callPause(t, c)
		stopped := daptest.ExpectEvent[*dap.StoppedEvent](c)
		require.Equal(t, []string{"response:pause", "event:stopped"}, eh.since(mark), "the response is first")
		require.Equal(t, "pause", stopped.Body.Reason)
		require.Equal(t, 1, stopped.Body.ThreadId)
		require.Equal(t, "main", callStackTrace(t, c, 1, 0, 1).StackFrames[0].Name)

		// Stopped already: nothing to do, and no second stop.
		mark = len(eh.tr.Summary())
		callPause(t, c)
		require.Equal(t, []string{"response:pause"}, eh.since(mark))

		ticks := eh.s.Ticks()
		resp := callContinue(t, c)
		require.True(t, resp.Body.AllThreadsContinued)
		continued := daptest.ExpectEvent[*dap.ContinuedEvent](c)
		require.True(t, continued.Body.AllThreadsContinued)
		eh.s.WaitTicks(ticks + 100) // The program runs again.
	}
}
