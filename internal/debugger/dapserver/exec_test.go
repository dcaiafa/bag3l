package dapserver_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// These tests are scripted DAP sessions over the real engine, with the execution
// group registered (RegisterExecution), as the command does it: before the program
// runs. Each request is exercised by a session against a small program, and what the
// responses say and the order of the events are asserted. They wait for what the
// program does (dbg.tick, dbg.block) and for the events, never for time.

// execHarness is a server over a real engine with the execution requests registered.
type execHarness struct {
	*harness
	s *dbgtest.Session
}

// startExec runs src under an engine that waits at the start gate, with sources
// retained, and puts a server in front of it. The group is registered before the
// program runs. The test attaches a client with connect.
func startExec(t *testing.T, src string, opts ...dbgtest.Option) *execHarness {
	t.Helper()
	return startExecWith(t, src, nil, opts...)
}

// startExecWith is startExec for a test that registers more of its own on the server
// before the group is: before gets the server.
func startExecWith(t *testing.T, src string, before func(*dapserver.Server), opts ...dbgtest.Option) *execHarness {
	t.Helper()
	sink := dapserver.NewEventSink()
	handler, waitFirst := sinkHandler(sink)
	all := append([]dbgtest.Option{
		dbgtest.WaitForStart(), dbgtest.NoRun(), dbgtest.RetainSources(), dbgtest.WithEventHandler(handler),
	}, opts...)
	s := dbgtest.New(t, src, all...)
	h := startServer(t, withEngine(s.Engine()), withSink(sink))
	if before != nil {
		before(h.srv)
	}
	require.NoError(t, dapserver.RegisterExecution(h.srv, s.Engine()))
	s.Run()
	waitFirst() // The start of the main coroutine, so that no test races with it.
	return &execHarness{harness: h, s: s}
}

// connect attaches a client with the arguments, which are the default ones if none
// are given.
func (eh *execHarness) connect(args ...dapwire.AttachArguments) *daptest.Client {
	eh.t.Helper()
	a := dapwire.AttachArguments{Token: testToken}
	if len(args) > 0 {
		a = args[0]
		a.Token = testToken
	}
	c := eh.dial()
	c.Connect(a)
	return c
}

// since returns the frames the server has sent after the first mark of them.
func (eh *execHarness) since(mark int) []string {
	return eh.tr.Summary()[mark:]
}

// lineOf returns the line (from 1) of the first line of src that has needle.
func lineOf(t testing.TB, src, needle string) int {
	t.Helper()
	for i, line := range strings.Split(src, "\n") {
		if strings.Contains(line, needle) {
			return i + 1
		}
	}
	t.Fatalf("no line of the program has %q", needle)
	return 0
}

// Requests, one function for each, so that a test says what it asks and not how.

func callSetBreakpoints(t testing.TB, c *daptest.Client, file string, bps ...dap.SourceBreakpoint) *dap.SetBreakpointsResponse {
	t.Helper()
	return daptest.CallAs[*dap.SetBreakpointsResponse](c, &dap.SetBreakpointsRequest{
		Request:   dapwire.RequestHeader("setBreakpoints"),
		Arguments: dap.SetBreakpointsArguments{Source: dap.Source{Path: file}, Breakpoints: bps},
	})
}

func callSetFunctionBreakpoints(t testing.TB, c *daptest.Client, names ...string) *dap.SetFunctionBreakpointsResponse {
	t.Helper()
	bps := make([]dap.FunctionBreakpoint, len(names))
	for i, name := range names {
		bps[i] = dap.FunctionBreakpoint{Name: name}
	}
	return daptest.CallAs[*dap.SetFunctionBreakpointsResponse](c, &dap.SetFunctionBreakpointsRequest{
		Request:   dapwire.RequestHeader("setFunctionBreakpoints"),
		Arguments: dap.SetFunctionBreakpointsArguments{Breakpoints: bps},
	})
}

func callSetInstructionBreakpoints(t testing.TB, c *daptest.Client, bps ...dap.InstructionBreakpoint) *dap.SetInstructionBreakpointsResponse {
	t.Helper()
	return daptest.CallAs[*dap.SetInstructionBreakpointsResponse](c, &dap.SetInstructionBreakpointsRequest{
		Request:   dapwire.RequestHeader("setInstructionBreakpoints"),
		Arguments: dap.SetInstructionBreakpointsArguments{Breakpoints: bps},
	})
}

func callThreads(t testing.TB, c *daptest.Client) []dap.Thread {
	t.Helper()
	resp := daptest.CallAs[*dap.ThreadsResponse](c, &dap.ThreadsRequest{Request: dapwire.RequestHeader("threads")})
	return resp.Body.Threads
}

func callStackTrace(t testing.TB, c *daptest.Client, thread, start, levels int) dap.StackTraceResponseBody {
	t.Helper()
	resp := daptest.CallAs[*dap.StackTraceResponse](c, &dap.StackTraceRequest{
		Request:   dapwire.RequestHeader("stackTrace"),
		Arguments: dap.StackTraceArguments{ThreadId: thread, StartFrame: start, Levels: levels},
	})
	return resp.Body
}

func callScopes(t testing.TB, c *daptest.Client, frame int) []dap.Scope {
	t.Helper()
	resp := daptest.CallAs[*dap.ScopesResponse](c, &dap.ScopesRequest{
		Request:   dapwire.RequestHeader("scopes"),
		Arguments: dap.ScopesArguments{FrameId: frame},
	})
	return resp.Body.Scopes
}

func callVariables(t testing.TB, c *daptest.Client, ref int, args ...func(*dap.VariablesArguments)) []dap.Variable {
	t.Helper()
	va := dap.VariablesArguments{VariablesReference: ref}
	for _, arg := range args {
		arg(&va)
	}
	resp := daptest.CallAs[*dap.VariablesResponse](c, &dap.VariablesRequest{
		Request:   dapwire.RequestHeader("variables"),
		Arguments: va,
	})
	return resp.Body.Variables
}

// variablesNamed returns the variables of a reference by name.
func variablesNamed(vars []dap.Variable) map[string]dap.Variable {
	byName := make(map[string]dap.Variable, len(vars))
	for _, v := range vars {
		byName[v.Name] = v
	}
	return byName
}

func callContinue(t testing.TB, c *daptest.Client) *dap.ContinueResponse {
	t.Helper()
	return daptest.CallAs[*dap.ContinueResponse](c, &dap.ContinueRequest{
		Request:   dapwire.RequestHeader("continue"),
		Arguments: dap.ContinueArguments{ThreadId: 1},
	})
}

func callPause(t testing.TB, c *daptest.Client) *dap.PauseResponse {
	t.Helper()
	return daptest.CallAs[*dap.PauseResponse](c, &dap.PauseRequest{
		Request:   dapwire.RequestHeader("pause"),
		Arguments: dap.PauseArguments{ThreadId: 1},
	})
}

// callError sends a request that is expected to fail, and returns the error response.
func callError(t testing.TB, c *daptest.Client, req dap.RequestMessage) *dap.ErrorResponse {
	t.Helper()
	return daptest.CallAs[*dap.ErrorResponse](c, req)
}

// The group registers once, and needs the server and the engine it works on.
func TestRegisterExecutionRefusesWhatItCannotDo(t *testing.T) {
	eh := startExec(t, `func main() {}`)
	require.ErrorContains(t, dapserver.RegisterExecution(eh.srv, eh.s.Engine()), "already")
	require.Error(t, dapserver.RegisterExecution(nil, eh.s.Engine()))
	require.Error(t, dapserver.RegisterExecution(eh.srv, nil))
}
