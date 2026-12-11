package dapserver

import (
	"fmt"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// This file is the error breakpoints over DAP (specs/debugger.md sections 9.4 and 13.3):
// setExceptionBreakpoints, which turns the three filters of the engine on and off, and
// exceptionInfo, which describes the error that the program is stopped at. It also has
// what the stopped event of such a stop says of the error (events.go calls it).
//
// The filters are runtime, uncaught and throw, with the ids that the capabilities list
// (capabilities.go). setExceptionBreakpoints replaces the whole set, as DAP says and as
// the engine's SetErrorFilters does, and so an empty request turns every filter off. It
// works in every state of the program, before it starts included: the engine does not
// wait for the program to set them (it is no safepoint), and the next error the program
// raises is judged by the new set. A filter id that is none of the three fails the
// request, and nothing is changed.
//
// The response has an entry for each one of the request, the filters first, then the
// filterOptions, then the exceptionOptions, as DAP says. Like the breakpoint requests,
// it does not set what it cannot do: a filterOptions entry with a condition, which the
// capabilities do not offer (supportsExceptionFilterOptions is not set, so a client that
// follows them does not send one), is not set and is listed unverified with the message
// that the other breakpoints have, and so is every entry of exceptionOptions, which the
// debugger has no use for. A filter that is set is listed verified. None has an id: an
// error stop is not a hit of a breakpoint, and the stopped event has no hitBreakpointIds.
//
// # What a stop at an error tells
//
// The stopped event has the reason "exception" (it says which thread: the coroutine that
// raised the error), a description, which is the kind of the error, and the text, which is
// its message. The kinds are those of exceptionKind. The message is text of the program,
// which is cut at maxExceptionRunes characters: the whole of it is $error.message, and
// print -r reads it.
//
// exceptionInfo answers for the thread that the program stopped in, while it is stopped at
// an error, with:
//
//   - exceptionId: the filter that stopped the program (runtime, uncaught or throw), which
//     also says whether a try/catch could catch the error: only the runtime filter is for
//     an error that none can;
//   - breakMode: "always" if a try block of the program will catch the error, which only
//     the throw filter stops at, and "unhandled" if none will (the prediction is the VM's,
//     best effort across native functions: spec 9.4);
//   - description and details.message: the message, cut as above;
//   - details.typeName: "runtime error" for an error that cannot be caught, and "error"
//     for the others, which is what a catch block's variable is a value of;
//   - details.evaluateName: $error, which an expression can use at this stop (spec 9.4);
//   - details.stackTrace: the raise-site stack, the frames of the thread as the program
//     reports them, one to a line, "FILE:LINE  FUNCTION", and "<builtin>  FUNCTION" for a
//     native function, the innermost first: at most maxExceptionFrames of them, and a line
//     that says how many more there are.
//
// A request for a thread that did not stop, or while the program is stopped for another
// reason, is an error response ("no exception"); the others are the errors that every
// request that needs a stop has (notStopped and the rest).

// maxExceptionRunes is the most characters of the message of an error that the stopped
// event and exceptionInfo carry. The engine keeps up to 2^20 of them, and the response
// would hold the message twice.
const maxExceptionRunes = 4096

// maxExceptionFrames is the most frames that details.stackTrace of exceptionInfo lists. A
// stack of tens of thousands of frames (a runaway recursion is a runtime error) is what the
// stackTrace request is for.
const maxExceptionFrames = 50

// errorFilterNames is the list of the filter ids that the error message of a request that
// names an unknown one gives.
const errorFilterNames = "runtime, uncaught and throw"

// errorFilterOf returns the filter that an id of setExceptionBreakpoints names. The
// error is the response to the request.
func errorFilterOf(id string) (debugger.ErrorFilter, error) {
	f, ok := debugger.ParseErrorFilter(id)
	if ok {
		return f, nil
	}
	return 0, &RequestError{
		Message: "invalid request",
		ID:      dapwire.ErrIDInvalidRequest,
		Format:  fmt.Sprintf("unknown exception filter %q: the filters are %s", shortMessage(id), errorFilterNames),
	}
}

// setExceptionBreakpoints answers setExceptionBreakpoints: the filters that the request
// names are the ones that are on from now on, and every other is off.
func (g *execution) setExceptionBreakpoints(rc *RequestContext, req *dap.SetExceptionBreakpointsRequest) (*dap.SetExceptionBreakpointsResponse, error) {
	args := req.Arguments
	err := checkBreakpointCount(len(args.Filters) + len(args.FilterOptions) + len(args.ExceptionOptions))
	if err != nil {
		return nil, err
	}

	set := make([]debugger.ErrorFilter, 0, len(args.Filters)+len(args.FilterOptions))
	out := make([]dap.Breakpoint, 0, len(args.Filters)+len(args.FilterOptions)+len(args.ExceptionOptions))
	for _, id := range args.Filters {
		f, err := errorFilterOf(id)
		if err != nil {
			return nil, err
		}
		set = append(set, f)
		out = append(out, dap.Breakpoint{Verified: true})
	}
	for _, o := range args.FilterOptions {
		f, err := errorFilterOf(o.FilterId)
		if err != nil {
			return nil, err
		}
		if o.Condition != "" {
			out = append(out, dap.Breakpoint{Message: unsupportedBreakpointMessage})
			continue
		}
		set = append(set, f)
		out = append(out, dap.Breakpoint{Verified: true})
	}
	for range args.ExceptionOptions {
		out = append(out, dap.Breakpoint{Message: "exception options are not supported: use the filters"})
	}

	err = g.eng.SetErrorFilters(set...)
	if err != nil {
		return nil, err
	}
	return &dap.SetExceptionBreakpointsResponse{Body: dap.SetExceptionBreakpointsResponseBody{Breakpoints: out}}, nil
}

// exceptionInfo answers exceptionInfo: what the error that the thread stopped at is, as
// the comment at the top of the file says.
func (g *execution) exceptionInfo(rc *RequestContext, req *dap.ExceptionInfoRequest) (*dap.ExceptionInfoResponse, error) {
	co, err := threadID(req.Arguments.ThreadId)
	if err != nil {
		return nil, err
	}

	// The frames are asked first: they are the engine's answer for a program that is not
	// stopped, or for a thread that is not alive.
	type page struct {
		frames []debugger.Frame
		total  int
	}
	got, err := engineCall(g, rc, func() (page, error) {
		frames, total, err := g.eng.Frames(co, 0, maxExceptionFrames)
		return page{frames, total}, err
	})
	if err != nil {
		return nil, engineFailure(err)
	}
	stop, ok := g.eng.CurrentStop()
	switch {
	case !ok: // The program ran on while the frames were read.
		return nil, debugger.ErrNotStopped
	case stop.Error == nil || stop.CoroutineID != co:
		return nil, &RequestError{
			Message: "no exception",
			Format:  "the program is not stopped at an error in that thread",
		}
	}

	info := stop.Error
	message := exceptionText(info.Message)
	typeName := "error"
	if !info.Recoverable {
		typeName = "runtime error"
	}
	return &dap.ExceptionInfoResponse{Body: dap.ExceptionInfoResponseBody{
		ExceptionId: info.Filter.String(),
		Description: message,
		BreakMode:   exceptionBreakMode(info),
		Details: &dap.ExceptionDetails{
			Message:      message,
			TypeName:     typeName,
			EvaluateName: "$error",
			StackTrace:   exceptionStack(got.frames, got.total),
		},
	}}, nil
}

// exceptionKind is the description of the stopped event of a stop at an error: what kind
// of error it is. An error that no try/catch can catch is a runtime error; of the ones
// that can be caught, a try block of the program will catch one or none will. The filter
// that stopped the program is not part of it: exceptionInfo has it.
func exceptionKind(info *debugger.ErrorInfo) string {
	switch {
	case !info.Recoverable:
		return "runtime error"
	case info.WillBeCaught:
		return "caught error"
	default:
		return "uncaught error"
	}
}

// exceptionBreakMode is the breakMode of exceptionInfo: always for an error that a try
// block of the program will catch, which a stop for it is always taken at, whatever the
// handlers are, and unhandled for one that none will.
func exceptionBreakMode(info *debugger.ErrorInfo) dap.ExceptionBreakMode {
	if info.WillBeCaught {
		return "always"
	}
	return "unhandled"
}

// exceptionText returns the message of an error as the stopped event and exceptionInfo
// carry it: whole, if it has at most maxExceptionRunes characters, and cut, with an
// ellipsis, if not.
func exceptionText(message string) string {
	n := 0
	for i := range message {
		if n == maxExceptionRunes {
			return message[:i] + "…"
		}
		n++
	}
	return message
}

// exceptionStack writes the frames that are the raise-site stack of an error, as
// details.stackTrace has them: the innermost first, a line to a frame, in the form of the
// stack that the program prints when an error ends it. total is the number of frames the
// stack has.
func exceptionStack(frames []debugger.Frame, total int) string {
	var b strings.Builder
	for _, f := range frames {
		switch {
		case f.Native:
			fmt.Fprintf(&b, "<builtin>  %s\n", f.Name)
		case f.File != "":
			fmt.Fprintf(&b, "%s:%d  %s\n", f.File, f.Line, f.Name)
		default:
			fmt.Fprintf(&b, "%s\n", f.Name)
		}
	}
	if total > len(frames) {
		fmt.Fprintf(&b, "... %d more frames\n", total-len(frames))
	}
	return strings.TrimSuffix(b.String(), "\n")
}
