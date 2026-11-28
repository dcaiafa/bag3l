package client

import (
	"context"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// The methods of this file and of requests_code.go are the requests that the
// debuggee handles (spec 13.3 and 13.5), one method each: they build the request, call
// it and give back what is in the response. They are Call and nothing else, so what
// Call says of contexts and errors is true of each: the debuggee answers a request
// that needs a stop, while the program runs, with an error that wraps ErrNotStopped.
// Positions and columns are counted from 1, as initialize said (spec 13.3), and ids
// (threads, frames, references) are good until the program runs again.

// Status asks bag3l/status: the state of the program, why and where it stopped, which
// program it is, and the versions. Connect has asked it once, to check the protocol.
func (c *Conn) Status(ctx context.Context) (dapwire.StatusBody, error) {
	resp, err := callAs[*dapwire.StatusResponse](ctx, c, &dapwire.StatusRequest{
		Request: dapwire.RequestHeader(dapwire.CmdStatus),
	})
	if err != nil {
		return dapwire.StatusBody{}, err
	}
	return resp.Body, nil
}

// ConfigurationDone tells the debuggee that the client has finished configuring it
// (spec 13.1): the program starts, if it was waiting, and the events that were held
// for the client are sent.
func (c *Conn) ConfigurationDone(ctx context.Context) error {
	_, err := callAs[*dap.ConfigurationDoneResponse](ctx, c, &dap.ConfigurationDoneRequest{
		Request: dapwire.RequestHeader("configurationDone"),
	})
	return err
}

// Detach disconnects from the debuggee and leaves the program running (spec 5): it
// sends disconnect, waits for the response, and closes the connection, whatever the
// outcome. The debuggee removes the breakpoints and resumes the program, and is ready
// for the next client. The error is that of the request: after a Detach that fails the
// connection is closed all the same, and the debuggee takes it for a lost one.
func (c *Conn) Detach(ctx context.Context) error {
	c.expectEnd()
	_, err := callAs[*dap.DisconnectResponse](ctx, c, &dap.DisconnectRequest{
		Request:   dapwire.RequestHeader("disconnect"),
		Arguments: &dap.DisconnectArguments{},
	})
	_ = c.Close()
	return err
}

// Terminate asks the debuggee to end the program (terminate, spec 5). The response
// comes first, and then the exited and terminated events, and the debuggee closes
// the connection after terminated, which is the end of a session and not a loss: the
// connection stays open until then, and Close ends it earlier.
func (c *Conn) Terminate(ctx context.Context) error {
	_, err := callAs[*dap.TerminateResponse](ctx, c, &dap.TerminateRequest{
		Request: dapwire.RequestHeader("terminate"),
	})
	return err
}

// SetBreakpoints makes breakpoints the source breakpoints of source, in place of the
// ones that it had (spec 9.1). The result has one breakpoint for each one asked, in
// order: verified, or not, with the reason, and the id that the stopped event names.
func (c *Conn) SetBreakpoints(ctx context.Context, source dap.Source, breakpoints []dap.SourceBreakpoint) ([]dap.Breakpoint, error) {
	resp, err := callAs[*dap.SetBreakpointsResponse](ctx, c, &dap.SetBreakpointsRequest{
		Request:   dapwire.RequestHeader("setBreakpoints"),
		Arguments: dap.SetBreakpointsArguments{Source: source, Breakpoints: breakpoints},
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Breakpoints, nil
}

// SetFunctionBreakpoints makes breakpoints the function breakpoints, in place of the
// ones there were (spec 9.2).
func (c *Conn) SetFunctionBreakpoints(ctx context.Context, breakpoints []dap.FunctionBreakpoint) ([]dap.Breakpoint, error) {
	resp, err := callAs[*dap.SetFunctionBreakpointsResponse](ctx, c, &dap.SetFunctionBreakpointsRequest{
		Request:   dapwire.RequestHeader("setFunctionBreakpoints"),
		Arguments: dap.SetFunctionBreakpointsArguments{Breakpoints: breakpoints},
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Breakpoints, nil
}

// SetInstructionBreakpoints makes breakpoints the instruction breakpoints, in place of
// the ones there were (spec 9.3).
func (c *Conn) SetInstructionBreakpoints(ctx context.Context, breakpoints []dap.InstructionBreakpoint) ([]dap.Breakpoint, error) {
	resp, err := callAs[*dap.SetInstructionBreakpointsResponse](ctx, c, &dap.SetInstructionBreakpointsRequest{
		Request:   dapwire.RequestHeader("setInstructionBreakpoints"),
		Arguments: dap.SetInstructionBreakpointsArguments{Breakpoints: breakpoints},
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Breakpoints, nil
}

// Threads lists the coroutines of the program, which are its threads. It works while
// the program runs: the names are then less informative.
func (c *Conn) Threads(ctx context.Context) ([]dap.Thread, error) {
	resp, err := callAs[*dap.ThreadsResponse](ctx, c, &dap.ThreadsRequest{
		Request: dapwire.RequestHeader("threads"),
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Threads, nil
}

// StackTrace lists a page of the frames of a coroutine, the innermost first, with
// the total, which is what lets the rest of a deep stack be loaded when it is needed.
// A levels of 0 is all that are left.
func (c *Conn) StackTrace(ctx context.Context, args dap.StackTraceArguments) (dap.StackTraceResponseBody, error) {
	resp, err := callAs[*dap.StackTraceResponse](ctx, c, &dap.StackTraceRequest{
		Request:   dapwire.RequestHeader("stackTrace"),
		Arguments: args,
	})
	if err != nil {
		return dap.StackTraceResponseBody{}, err
	}
	return resp.Body, nil
}

// Scopes lists the scopes of a frame (spec 10.1), each with the reference that
// Variables takes.
func (c *Conn) Scopes(ctx context.Context, frameID int) ([]dap.Scope, error) {
	resp, err := callAs[*dap.ScopesResponse](ctx, c, &dap.ScopesRequest{
		Request:   dapwire.RequestHeader("scopes"),
		Arguments: dap.ScopesArguments{FrameId: frameID},
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Scopes, nil
}

// Variables lists the children of a scope or of a value, in the page that args
// ask for (spec 10.2).
func (c *Conn) Variables(ctx context.Context, args dap.VariablesArguments) ([]dap.Variable, error) {
	resp, err := callAs[*dap.VariablesResponse](ctx, c, &dap.VariablesRequest{
		Request:   dapwire.RequestHeader("variables"),
		Arguments: args,
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Variables, nil
}

// SetVariable assigns a value, which is a literal, to the child of a scope or of a
// value (spec 10.3), and returns the variable as it is after.
func (c *Conn) SetVariable(ctx context.Context, args dap.SetVariableArguments) (dap.SetVariableResponseBody, error) {
	resp, err := callAs[*dap.SetVariableResponse](ctx, c, &dap.SetVariableRequest{
		Request:   dapwire.RequestHeader("setVariable"),
		Arguments: args,
	})
	if err != nil {
		return dap.SetVariableResponseBody{}, err
	}
	return resp.Body, nil
}

// Continue resumes the program, every coroutine of it, whatever the thread. The
// response is the debuggee's commitment to it: the continued event and the next
// stopped event say what comes of it.
func (c *Conn) Continue(ctx context.Context, threadID int) error {
	_, err := callAs[*dap.ContinueResponse](ctx, c, &dap.ContinueRequest{
		Request:   dapwire.RequestHeader("continue"),
		Arguments: dap.ContinueArguments{ThreadId: threadID},
	})
	return err
}

// Next steps over, in the coroutine of the thread, by granularity (spec 8): the
// statement if it is empty, or the line, or the instruction.
func (c *Conn) Next(ctx context.Context, threadID int, granularity dap.SteppingGranularity) error {
	_, err := callAs[*dap.NextResponse](ctx, c, &dap.NextRequest{
		Request:   dapwire.RequestHeader("next"),
		Arguments: dap.NextArguments{ThreadId: threadID, Granularity: granularity},
	})
	return err
}

// StepIn steps into, in the coroutine of the thread, by granularity: see Next.
func (c *Conn) StepIn(ctx context.Context, threadID int, granularity dap.SteppingGranularity) error {
	_, err := callAs[*dap.StepInResponse](ctx, c, &dap.StepInRequest{
		Request:   dapwire.RequestHeader("stepIn"),
		Arguments: dap.StepInArguments{ThreadId: threadID, Granularity: granularity},
	})
	return err
}

// StepOut steps out of the frame the coroutine of the thread is in. The granularity
// does not change what it does.
func (c *Conn) StepOut(ctx context.Context, threadID int, granularity dap.SteppingGranularity) error {
	_, err := callAs[*dap.StepOutResponse](ctx, c, &dap.StepOutRequest{
		Request:   dapwire.RequestHeader("stepOut"),
		Arguments: dap.StepOutArguments{ThreadId: threadID, Granularity: granularity},
	})
	return err
}

// Pause stops the program, at the next instruction it can. It is the one request
// for a program that runs: the debuggee answers it ahead of the ones that are
// waiting, and it does nothing for a program that is stopped already.
func (c *Conn) Pause(ctx context.Context, threadID int) error {
	_, err := callAs[*dap.PauseResponse](ctx, c, &dap.PauseRequest{
		Request:   dapwire.RequestHeader("pause"),
		Arguments: dap.PauseArguments{ThreadId: threadID},
	})
	return err
}
