package dapserver_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The error breakpoints over DAP (specs/debugger.md, sections 9.4 and 13.3): the filters
// that setExceptionBreakpoints sets, and what a stop at an error tells, in the stopped
// event and in exceptionInfo.

func callSetExceptionBreakpoints(t testing.TB, c *daptest.Client, args dap.SetExceptionBreakpointsArguments) *dap.SetExceptionBreakpointsResponse {
	t.Helper()
	return daptest.CallAs[*dap.SetExceptionBreakpointsResponse](c, &dap.SetExceptionBreakpointsRequest{
		Request:   dapwire.RequestHeader("setExceptionBreakpoints"),
		Arguments: args,
	})
}

func exceptionInfoRequest(thread int) *dap.ExceptionInfoRequest {
	return &dap.ExceptionInfoRequest{
		Request:   dapwire.RequestHeader("exceptionInfo"),
		Arguments: dap.ExceptionInfoArguments{ThreadId: thread},
	}
}

func callExceptionInfo(t testing.TB, c *daptest.Client, thread int) dap.ExceptionInfoResponseBody {
	t.Helper()
	return daptest.CallAs[*dap.ExceptionInfoResponse](c, exceptionInfoRequest(thread)).Body
}

// nextStop returns the next stopped event, past the events that come before it.
func nextStop(t testing.TB, c *daptest.Client) *dap.StoppedEvent {
	t.Helper()
	for {
		switch ev := c.Next().(type) {
		case *dap.StoppedEvent:
			return ev
		case *dap.ContinuedEvent, *dap.ThreadEvent, *dap.OutputEvent:
		default:
			t.Fatalf("unexpected %T while a stop was awaited", ev)
		}
	}
}

// The filters are the engine's, and a request replaces the set: what it lists is on, and
// what it does not is off, and one with no filters turns them all off. It works before the
// program starts, which is when a client sets them.
func TestSetExceptionBreakpointsReplacesTheFilters(t *testing.T) {
	eh := startExec(t, `func main() {}`)
	c := eh.connect()
	eng := eh.s.Engine()

	resp := callSetExceptionBreakpoints(t, c, dap.SetExceptionBreakpointsArguments{Filters: []string{"runtime", "throw"}})
	require.Equal(t, []dap.Breakpoint{{Verified: true}, {Verified: true}}, resp.Body.Breakpoints)
	require.Equal(t, []debugger.ErrorFilter{debugger.FilterRuntime, debugger.FilterThrow}, eng.ErrorFilters())

	callSetExceptionBreakpoints(t, c, dap.SetExceptionBreakpointsArguments{Filters: []string{"uncaught"}})
	require.Equal(t, []debugger.ErrorFilter{debugger.FilterUncaught}, eng.ErrorFilters())

	callSetExceptionBreakpoints(t, c, dap.SetExceptionBreakpointsArguments{Filters: []string{}})
	require.Empty(t, eng.ErrorFilters())
}

// A filter that is none of the three fails the request, and nothing is changed, the
// filters that it lists before the bad one included. A filterOptions entry with a
// condition, and every exceptionOptions entry, are not set and are listed unverified, as
// the breakpoints that have a condition are; the others of the request are set.
func TestSetExceptionBreakpointsRefusesWhatItCannotDo(t *testing.T) {
	eh := startExec(t, `func main() {}`)
	c := eh.connect()
	eng := eh.s.Engine()

	callSetExceptionBreakpoints(t, c, dap.SetExceptionBreakpointsArguments{Filters: []string{"runtime"}})
	for _, args := range []dap.SetExceptionBreakpointsArguments{
		{Filters: []string{"uncaught", "nosuch"}},
		{FilterOptions: []dap.ExceptionFilterOptions{{FilterId: "nosuch"}}},
	} {
		resp := callError(t, c, &dap.SetExceptionBreakpointsRequest{
			Request: dapwire.RequestHeader("setExceptionBreakpoints"), Arguments: args,
		})
		require.False(t, resp.Success)
		require.Equal(t, "invalid request", resp.Message)
		require.Equal(t, dapwire.ErrIDInvalidRequest, resp.Body.Error.Id)
		require.Contains(t, resp.Body.Error.Format, `"nosuch"`)
		require.Contains(t, resp.Body.Error.Format, "runtime, uncaught and throw")
		require.Equal(t, []debugger.ErrorFilter{debugger.FilterRuntime}, eng.ErrorFilters(), "nothing changed")
	}

	resp := callSetExceptionBreakpoints(t, c, dap.SetExceptionBreakpointsArguments{
		Filters: []string{"runtime"},
		FilterOptions: []dap.ExceptionFilterOptions{
			{FilterId: "throw", Condition: "x > 1"},
			{FilterId: "uncaught"},
		},
		ExceptionOptions: []dap.ExceptionOptions{{BreakMode: "always"}},
	})
	require.Len(t, resp.Body.Breakpoints, 4, "one for each entry of the request, in its order")
	require.Equal(t, dap.Breakpoint{Verified: true}, resp.Body.Breakpoints[0])
	require.Equal(t, dap.Breakpoint{Message: "conditions, hit conditions and log points are not supported"}, resp.Body.Breakpoints[1])
	require.Equal(t, dap.Breakpoint{Verified: true}, resp.Body.Breakpoints[2])
	require.False(t, resp.Body.Breakpoints[3].Verified)
	require.Contains(t, resp.Body.Breakpoints[3].Message, "not supported")
	require.Equal(t, []debugger.ErrorFilter{debugger.FilterRuntime, debugger.FilterUncaught}, eng.ErrorFilters())
}

// A client that detaches has the filters turned off with the breakpoints, so that the
// program that goes on does not stop at an error with nobody to resume it (spec 5).
func TestDetachTurnsTheFiltersOff(t *testing.T) {
	eh := startExec(t, `func main() {}`)
	c := eh.connect()
	callSetExceptionBreakpoints(t, c, dap.SetExceptionBreakpointsArguments{Filters: []string{"runtime", "uncaught", "throw"}})
	require.Len(t, eh.s.Engine().ErrorFilters(), 3)

	require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
	require.Empty(t, eh.s.Engine().ErrorFilters())
}

// errorProgram raises three errors, one after the other, as the program is run with
// continue: a throw that a try block catches, a throw that nothing catches, which ends a
// coroutine (the program goes on without it), and a division by zero, which nothing can
// catch.
const errorProgram = `import "co"

func check() {
	try {
		throw "caught"
	} catch e {
		print("handled", e.message)
	}
}

func lost() {
	throw "lost"
}

func risky(n) {
	return 10 / n
}

func main() {
	check()
	co.start(lost)
	print(risky(0))
}
`

// A stop at an error is a stopped event with the reason "exception", the thread of the
// error, the kind of the error as its description and its message as its text, and no
// breakpoint ids; exceptionInfo then says which filter it was, whether the error will be
// caught, the message, and the raise-site stack. The filters that are on are the three,
// and the one that stops is the most specific of those that apply.
func TestStopAtAnError(t *testing.T) {
	eh := startExec(t, errorProgram)
	c := eh.connect()
	callSetExceptionBreakpoints(t, c, dap.SetExceptionBreakpointsArguments{Filters: []string{"runtime", "uncaught", "throw"}})

	// The program has not started: there is no stop to ask about, which is what every
	// request that needs a stop says (spec 13.3).
	notStopped := callError(t, c, exceptionInfoRequest(1))
	require.Equal(t, "notStopped", notStopped.Message)

	c.ConfigurationDone()

	// A throw that a try block will catch: the throw filter has it, and the error is
	// caught, so the break mode is always.
	stopped := nextStop(t, c)
	require.Equal(t, "exception", stopped.Body.Reason)
	require.Equal(t, "caught error", stopped.Body.Description)
	require.Equal(t, "caught", stopped.Body.Text)
	require.True(t, stopped.Body.AllThreadsStopped)
	require.Empty(t, stopped.Body.HitBreakpointIds)
	require.Equal(t, 1, stopped.Body.ThreadId)

	throwLine := lineOf(t, errorProgram, `throw "caught"`)
	callLine := lineOf(t, errorProgram, "\tcheck()")
	info := callExceptionInfo(t, c, 1)
	require.Equal(t, "throw", info.ExceptionId)
	require.Equal(t, "caught", info.Description)
	require.Equal(t, dap.ExceptionBreakMode("always"), info.BreakMode)
	require.NotNil(t, info.Details)
	require.Equal(t, "caught", info.Details.Message)
	require.Equal(t, "error", info.Details.TypeName)
	require.Equal(t, "$error", info.Details.EvaluateName)
	stack := strings.Split(info.Details.StackTrace, "\n")
	require.Equal(t, "main.b3:"+strconv.Itoa(throwLine)+"  check", stack[0])
	require.Equal(t, "main.b3:"+strconv.Itoa(callLine)+"  main", stack[1])

	// The stack that the stop shows is the one that the error has: nothing is unwound.
	frames := callStackTrace(t, c, 1, 0, 0).StackFrames
	require.Equal(t, "check", frames[0].Name)
	require.Equal(t, throwLine, frames[0].Line)

	// A throw that nothing catches, in a coroutine: the uncaught filter has it, as it is
	// the more specific of the two that apply, and the break mode is unhandled. The other
	// coroutine is alive and did not stop at an error: it has no exception.
	callContinue(t, c)
	stopped = nextStop(t, c)
	require.Equal(t, "exception", stopped.Body.Reason)
	require.Equal(t, "uncaught error", stopped.Body.Description)
	require.Equal(t, "lost", stopped.Body.Text)
	require.Equal(t, 2, stopped.Body.ThreadId)
	info = callExceptionInfo(t, c, 2)
	require.Equal(t, "uncaught", info.ExceptionId)
	require.Equal(t, dap.ExceptionBreakMode("unhandled"), info.BreakMode)
	require.Equal(t, "error", info.Details.TypeName)
	require.Equal(t, "main.b3:"+strconv.Itoa(lineOf(t, errorProgram, `throw "lost"`))+"  lost", strings.Split(info.Details.StackTrace, "\n")[0])
	noException := callError(t, c, exceptionInfoRequest(1))
	require.Equal(t, "no exception", noException.Message)
	unknown := callError(t, c, exceptionInfoRequest(99))
	require.Equal(t, "unknown thread", unknown.Message)

	// An error that cannot be caught: the runtime filter.
	callContinue(t, c)
	stopped = nextStop(t, c)
	require.Equal(t, "exception", stopped.Body.Reason)
	require.Equal(t, "runtime error", stopped.Body.Description)
	require.Equal(t, "divide by zero", stopped.Body.Text)
	require.Equal(t, 1, stopped.Body.ThreadId)
	info = callExceptionInfo(t, c, 1)
	require.Equal(t, "runtime", info.ExceptionId)
	require.Equal(t, dap.ExceptionBreakMode("unhandled"), info.BreakMode)
	require.Equal(t, "divide by zero", info.Description)
	require.Equal(t, "runtime error", info.Details.TypeName)
	stack = strings.Split(info.Details.StackTrace, "\n")
	require.Equal(t, "main.b3:"+strconv.Itoa(lineOf(t, errorProgram, "return 10 / n"))+"  risky", stack[0])
	require.Equal(t, "main.b3:"+strconv.Itoa(lineOf(t, errorProgram, "print(risky(0))"))+"  main", stack[1])

	// The stop is the program's to resume: the error goes on, and ends it.
	callContinue(t, c)
	for {
		exited, ok := c.Next().(*dap.ExitedEvent)
		if ok {
			require.Equal(t, 1, exited.Body.ExitCode)
			break
		}
	}
}

// A program that is stopped for another reason has no error to describe, and the filters
// that are off cause no stop.
func TestExceptionInfoNeedsAStopAtAnError(t *testing.T) {
	eh := startExec(t, `func main() {
	var a = 1
	print(a / 0)
}`)
	c := eh.connect(dapwire.AttachArguments{StopOnEntry: true})
	c.ConfigurationDone()
	require.Equal(t, "entry", nextStop(t, c).Body.Reason)

	noException := callError(t, c, exceptionInfoRequest(1))
	require.Equal(t, "no exception", noException.Message)
	require.False(t, noException.Success)

	// Off, the error is not a stop: the program ends with it.
	callContinue(t, c)
	for {
		switch ev := c.Next().(type) {
		case *dap.StoppedEvent:
			t.Fatalf("the program stopped: %+v", ev.Body)
		case *dap.ExitedEvent:
			require.Equal(t, 1, ev.Body.ExitCode)
			return
		}
	}
}

// The message of an error that is longer than the event and the response keep is cut, with
// an ellipsis. The whole of it is the program's own: $error.message.
func TestALongMessageIsCut(t *testing.T) {
	eh := startExec(t, `func main() {
	throw str.repeat("x", 10000)
}`)
	c := eh.connect()
	callSetExceptionBreakpoints(t, c, dap.SetExceptionBreakpointsArguments{Filters: []string{"uncaught"}})
	c.ConfigurationDone()

	want := strings.Repeat("x", 4096) + "…"
	stopped := nextStop(t, c)
	require.Equal(t, want, stopped.Body.Text)
	info := callExceptionInfo(t, c, 1)
	require.Equal(t, want, info.Description)
	require.Equal(t, want, info.Details.Message)
}
