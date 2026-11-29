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

// SetExceptionBreakpoints makes filters the error filters that stop the program, in
// place of the ones that were on (spec 9.4): the ids "runtime", "uncaught" and "throw"
// that the capabilities list, and none turns them all off. The debuggee takes the set in
// any state of the program, before it starts too, and answers an id that is none of them
// with an error response (an "invalid request") that changes nothing. The result has an
// entry for each filter, in order.
func (c *Conn) SetExceptionBreakpoints(ctx context.Context, filters []string) ([]dap.Breakpoint, error) {
	if filters == nil {
		filters = []string{} // The array of the request is not optional.
	}
	resp, err := callAs[*dap.SetExceptionBreakpointsResponse](ctx, c, &dap.SetExceptionBreakpointsRequest{
		Request:   dapwire.RequestHeader("setExceptionBreakpoints"),
		Arguments: dap.SetExceptionBreakpointsArguments{Filters: filters},
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Breakpoints, nil
}

// DataBreakpointInfo asks whether a location can be watched (spec 9.5): the child of the
// value that args.VariablesReference names, called args.Name, or, if there is no reference,
// the lvalue that args.Name is, in the scope of the frame args.FrameId (0 leaves it out:
// the scope is the program's own). The program has to be stopped. The answer has the
// dataId to give SetDataBreakpoints, which is nil when the location cannot be watched, and
// then the description says why; when it can, it says what the location is, and the access
// types, which are only "write". The dataId of a variable of a frame is good for the stop it
// was asked in.
//
// An lvalue that has an element or an entry in it is evaluated, and what it does is real:
// it fails as Evaluate does (ErrEvalCompile, ErrEvalRuntime, ErrEvalTimeout and the others),
// and a request about a reference that the program has run since is answered with an error
// that says the reference is stale.
func (c *Conn) DataBreakpointInfo(ctx context.Context, args dap.DataBreakpointInfoArguments) (dap.DataBreakpointInfoResponseBody, error) {
	resp, err := callAs[*dap.DataBreakpointInfoResponse](ctx, c, &dap.DataBreakpointInfoRequest{
		Request:   dapwire.RequestHeader("dataBreakpointInfo"),
		Arguments: args,
	})
	if err != nil {
		return dap.DataBreakpointInfoResponseBody{}, err
	}
	return resp.Body, nil
}

// SetDataBreakpoints makes breakpoints the data breakpoints, in place of the ones there
// were (spec 9.5): each is a dataId that DataBreakpointInfo gave, and the access type
// "write", which is also what none means. The result has an entry for each one asked, in
// order: verified, or not, with the reason, and the id that the stopped event names. A
// debuggee that does not know a dataId lists it not verified and does not set it. It works in
// every state of the program.
func (c *Conn) SetDataBreakpoints(ctx context.Context, breakpoints []dap.DataBreakpoint) ([]dap.Breakpoint, error) {
	if breakpoints == nil {
		breakpoints = []dap.DataBreakpoint{} // The array of the request is not optional.
	}
	resp, err := callAs[*dap.SetDataBreakpointsResponse](ctx, c, &dap.SetDataBreakpointsRequest{
		Request:   dapwire.RequestHeader("setDataBreakpoints"),
		Arguments: dap.SetDataBreakpointsArguments{Breakpoints: breakpoints},
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Breakpoints, nil
}

// ExceptionInfo says what the error is that the program has stopped at, in the thread
// that the stop is for (spec 13.3): the id of the filter that stopped it (ExceptionId),
// the message, whether a try block of the program will catch it (BreakMode "always") or
// none will ("unhandled"), and its raise-site stack. The program has to be stopped at an
// error, in that thread: any other stop is answered with an error response ("no
// exception"), and a program that runs with one that wraps ErrNotStopped. The ids are good
// until the program runs again, as are those of the other requests about a stop.
func (c *Conn) ExceptionInfo(ctx context.Context, threadID int) (dap.ExceptionInfoResponseBody, error) {
	resp, err := callAs[*dap.ExceptionInfoResponse](ctx, c, &dap.ExceptionInfoRequest{
		Request:   dapwire.RequestHeader("exceptionInfo"),
		Arguments: dap.ExceptionInfoArguments{ThreadId: threadID},
	})
	if err != nil {
		return dap.ExceptionInfoResponseBody{}, err
	}
	return resp.Body, nil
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

// SetVariable assigns the value of an expression, which args.Value says, to the child of
// a scope or of a value (spec 10.3), and returns the variable as it is after. The
// expression is evaluated in the scope of the frame that the child is in, and a literal
// is one. It fails as Evaluate does if the expression does.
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

// Evaluate evaluates args.Expression, a Bag3l expression, in the scope of the frame
// args.FrameId, which 0 leaves out (the scope is then the program's own), and returns the
// value as a variable is shown: its text as Result, its type and, if it has children,
// the reference to read them with Variables, and how many of them there are, named or
// indexed (spec 11, and 13.3). args.Context is "repl", "watch", "hover", "clipboard" or
// "variables"; "repl", which is also what any other and none mean, has no time limit, and
// the rest are aborted after a second. args.Format asks for integers in hexadecimal.
//
// The program has to be stopped. An expression has real effects and can run for a long
// time: Pause cuts it short, and the request then fails with ErrCancelled, with the
// program still stopped. What else can go wrong is in the class of the error, as
// errors.Is finds it: ErrNotStopped, ErrEvalCompile (Format has the problems with their
// positions), ErrEvalRuntime (the expression raised an error), ErrEvalTimeout,
// ErrEvalInProgress. An expression that calls a function that returns nothing is a
// runtime error, with the language's message.
func (c *Conn) Evaluate(ctx context.Context, args dap.EvaluateArguments) (dap.EvaluateResponseBody, error) {
	resp, err := callAs[*dap.EvaluateResponse](ctx, c, &dap.EvaluateRequest{
		Request:   dapwire.RequestHeader("evaluate"),
		Arguments: args,
	})
	if err != nil {
		return dap.EvaluateResponseBody{}, err
	}
	return resp.Body, nil
}

// SetExpression assigns the value of the expression args.Value to args.Expression, which
// has to be something that can be assigned: a variable, cfg.retries[0], xs[i] (spec
// 10.3), in the scope of the frame args.FrameId, and returns the new value as Evaluate
// does. The debuggee reads the value back by evaluating args.Expression again, so what
// that has of side effects happens twice. It fails as Evaluate does; a position in a
// compile error is in the text args.Expression + " = " + args.Value.
func (c *Conn) SetExpression(ctx context.Context, args dap.SetExpressionArguments) (dap.SetExpressionResponseBody, error) {
	resp, err := callAs[*dap.SetExpressionResponse](ctx, c, &dap.SetExpressionRequest{
		Request:   dapwire.RequestHeader("setExpression"),
		Arguments: args,
	})
	if err != nil {
		return dap.SetExpressionResponseBody{}, err
	}
	return resp.Body, nil
}

// Completions returns what the text args.Text can be completed with at the position
// args.Line, args.Column (the first line, if there is none), which is counted as the
// client said in initialize, in the scope of the frame args.FrameId, which 0 leaves out:
// the names that the frame can use, the members of the value left of a dot, the symbols
// of a package (spec 13.3). Each item replaces the word that ends at the position: it
// starts at Start, in the same column unit, and has Length characters. The word is the
// prefix of every item. The program has to be stopped, and a position with nothing to
// offer is an empty list.
func (c *Conn) Completions(ctx context.Context, args dap.CompletionsArguments) ([]dap.CompletionItem, error) {
	resp, err := callAs[*dap.CompletionsResponse](ctx, c, &dap.CompletionsRequest{
		Request:   dapwire.RequestHeader("completions"),
		Arguments: args,
	})
	if err != nil {
		return nil, err
	}
	return resp.Body.Targets, nil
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
