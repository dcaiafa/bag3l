package dapserver

import (
	"fmt"
	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/google/go-dap"
)

// This file is the breakpoint requests (docs/debugger.md sections 9 and 13.3):
// setBreakpoints, setFunctionBreakpoints and setInstructionBreakpoints, which each
// replace all the breakpoints of their scope, as the engine's Set operations do, and
// the hook that removes every breakpoint when a client detaches (section 5).
//
// A breakpoint that the engine cannot bind is not an error: the response lists it
// unverified, with the engine's message, and the client shows it as such. A
// breakpoint that the debugger cannot do at all, because it has a condition, a hit
// condition or a log message (the capabilities of section 13.2 say it cannot, so a
// client that follows them does not send them), is listed the same way, with a message
// that says so, and is not set: a breakpoint that stops always, where the user asked
// for it to stop on a condition or to only write a line, would be wrong in a way
// that is hard to see.
//
// The ids of the response are the engine's. They are positive, and the stopped event
// that a breakpoint causes names them (hitBreakpointIds).

// unsupportedBreakpointMessage is what the response says of a breakpoint that has a
// condition, a hit condition or a log message.
const unsupportedBreakpointMessage = "conditions, hit conditions and log points are not supported"

// hasUnsupportedOption reports whether the options of a breakpoint ask for something
// the debugger does not do.
func hasUnsupportedOption(condition, hitCondition, logMessage string) bool {
	return condition != "" || hitCondition != "" || logMessage != ""
}

// breakpointOf describes a breakpoint that the engine made, as a DAP breakpoint:
// the id, whether it is verified, why not if it is not, and where it is bound, which
// is a position of the client's (its lines and columns) and the address of the first
// instruction. A breakpoint on a native function is bound to no instruction, and has
// neither. withRef says that a source has a source reference.
func (g *execution) breakpointOf(cols clientColumns, withRef bool, bp debugger.Breakpoint) dap.Breakpoint {
	out := dap.Breakpoint{Id: int(bp.ID), Verified: bp.Verified, Message: bp.Message}
	if !bp.Verified {
		return out
	}
	if len(bp.Sites) > 0 {
		out.InstructionReference = vm.FormatAddr(bp.Addr)
	}
	if bp.File != "" {
		out.Source = g.sources.Describe(bp.File, withRef)
		out.Line = cols.ToClientLine(bp.Line)
		if bp.Col > 0 {
			out.Column = cols.ToClientColumn(bp.File, bp.Line, bp.Col)
		}
	}
	return out
}

// requestedFile returns the file that the source of a request names, in the form the
// engine takes. The source reference comes first, which is how a client that was
// given one names the file (the path then is only for display), then the path, then
// the name.
func (g *execution) requestedFile(src dap.Source) (string, error) {
	if src.SourceReference > 0 {
		path, ok := g.sources.PathOf(src.SourceReference)
		if ok {
			return path, nil
		}
	}
	switch {
	case src.Path != "":
		return src.Path, nil
	case src.Name != "":
		return src.Name, nil
	}
	return "", &RequestError{
		Message: "invalid request",
		ID:      dapwire.ErrIDInvalidRequest,
		Format:  "the source has no path, name or known source reference",
	}
}

// maxBreakpointsPerRequest is the most breakpoints that one request sets. The number
// comes from a client, and the engine installs them with the program stopped, at a
// cost that grows faster than their number (docs/debugger_notes/E2.md, F2): a
// request with more is refused whole.
const maxBreakpointsPerRequest = 10000

// checkBreakpointCount refuses a request that asks for more than
// maxBreakpointsPerRequest breakpoints.
func checkBreakpointCount(n int) error {
	if n > maxBreakpointsPerRequest {
		text := fmt.Sprintf("too many breakpoints in one request: %d, and the most is %d", n, maxBreakpointsPerRequest)
		return &RequestError{Message: "too many breakpoints", Format: text, ShowUser: true}
	}
	return nil
}

// setBreakpoints answers setBreakpoints: the source breakpoints of one file become
// the ones the request lists (the deprecated lines argument counts as a list of
// breakpoints with a line only, if breakpoints is empty), the engine keeping the id
// and the hit count of the ones that were there. The line and column of a request, and
// of the response, are the client's: a column is in UTF-16 code units, and the engine
// is given the byte column of the position table (exec_columns.go).
//
// The response has a breakpoint for each one of the request, in order. A verified one
// says where it is bound, which may not be where it was asked: a line with no statement
// moves to the next one that has one. An unverified one says why, and keeps the line
// and column that were asked for. Every one has the source that the client sent.
func (g *execution) setBreakpoints(rc *RequestContext, req *dap.SetBreakpointsRequest) (*dap.SetBreakpointsResponse, error) {
	args := req.Arguments
	err := checkBreakpointCount(max(len(args.Breakpoints), len(args.Lines)))
	if err != nil {
		return nil, err
	}
	file, err := g.requestedFile(args.Source)
	if err != nil {
		return nil, err
	}

	requests := args.Breakpoints
	if len(requests) == 0 {
		for _, line := range args.Lines {
			requests = append(requests, dap.SourceBreakpoint{Line: line})
		}
	}

	// The text of the file, for the columns, is found by the path that the compiler
	// recorded: the file may be named by another spelling of it.
	recorded, resolveErr := g.eng.Index().ResolveFile(file)
	if resolveErr != nil {
		recorded = ""
	}
	cols := g.cols.For(rc.Session().Client())

	asked := make([]debugger.SourceBreakpointRequest, 0, len(requests))
	index := make([]int, len(requests)) // Where the request is in asked, or -1: it is not made.
	for i, r := range requests {
		if hasUnsupportedOption(r.Condition, r.HitCondition, r.LogMessage) {
			index[i] = -1
			continue
		}
		line := cols.FromClientLine(r.Line)
		index[i] = len(asked)
		asked = append(asked, debugger.SourceBreakpointRequest{
			Line: line,
			Col:  cols.FromClientColumn(recorded, line, r.Column),
		})
	}

	// Even with nothing to set the engine is told: the request replaces the
	// breakpoints that the file had.
	bps, err := engineCall(g, rc, func() ([]debugger.Breakpoint, error) {
		return g.eng.SetSourceBreakpoints(file, asked)
	})
	if err != nil {
		return nil, err
	}

	withRef := rc.Session().Options().SourceReferences
	out := make([]dap.Breakpoint, len(requests))
	for i, r := range requests {
		src := args.Source
		if index[i] < 0 {
			out[i] = dap.Breakpoint{Message: unsupportedBreakpointMessage, Source: &src, Line: r.Line, Column: r.Column}
			continue
		}
		out[i] = g.breakpointOf(cols, withRef, bps[index[i]])
		out[i].Source = &src
		if !out[i].Verified {
			out[i].Line, out[i].Column = r.Line, r.Column
		}
	}
	return &dap.SetBreakpointsResponse{Body: dap.SetBreakpointsResponseBody{Breakpoints: out}}, nil
}

// setFunctionBreakpoints answers setFunctionBreakpoints: the function breakpoints
// become the ones the request names, as the engine resolves a name (spec 9.2). A
// verified one is reported where the function's entry is.
func (g *execution) setFunctionBreakpoints(rc *RequestContext, req *dap.SetFunctionBreakpointsRequest) (*dap.SetFunctionBreakpointsResponse, error) {
	requests := req.Arguments.Breakpoints
	countErr := checkBreakpointCount(len(requests))
	if countErr != nil {
		return nil, countErr
	}

	names := make([]string, 0, len(requests))
	index := make([]int, len(requests))
	for i, r := range requests {
		if hasUnsupportedOption(r.Condition, r.HitCondition, "") {
			index[i] = -1
			continue
		}
		index[i] = len(names)
		names = append(names, r.Name)
	}

	bps, err := engineCall(g, rc, func() ([]debugger.Breakpoint, error) {
		return g.eng.SetFunctionBreakpoints(names)
	})
	if err != nil {
		return nil, err
	}

	cols := g.cols.For(rc.Session().Client())
	withRef := rc.Session().Options().SourceReferences
	out := make([]dap.Breakpoint, len(requests))
	for i := range requests {
		if index[i] < 0 {
			out[i] = dap.Breakpoint{Message: unsupportedBreakpointMessage}
			continue
		}
		out[i] = g.breakpointOf(cols, withRef, bps[index[i]])
	}
	return &dap.SetFunctionBreakpointsResponse{Body: dap.SetFunctionBreakpointsResponseBody{Breakpoints: out}}, nil
}

// setInstructionBreakpoints answers setInstructionBreakpoints: the instruction
// breakpoints become the ones the request lists, each at its instructionReference
// moved by its offset (an address unit is an instruction, so they add). A reference
// that is not an address, or that is not that of an instruction, is listed unverified,
// with the reason.
func (g *execution) setInstructionBreakpoints(rc *RequestContext, req *dap.SetInstructionBreakpointsRequest) (*dap.SetInstructionBreakpointsResponse, error) {
	requests := req.Arguments.Breakpoints
	countErr := checkBreakpointCount(len(requests))
	if countErr != nil {
		return nil, countErr
	}

	addrs := make([]uint64, 0, len(requests))
	index := make([]int, len(requests))
	failed := make([]string, len(requests)) // Why the request is not made, if it is not.
	for i, r := range requests {
		index[i] = -1
		if hasUnsupportedOption(r.Condition, r.HitCondition, "") {
			failed[i] = unsupportedBreakpointMessage
			continue
		}
		addr, err := vm.ParseAddr(r.InstructionReference)
		if err != nil {
			failed[i] = err.Error()
			continue
		}
		index[i] = len(addrs)
		addrs = append(addrs, addr+uint64(int64(r.Offset)))
	}

	bps, err := engineCall(g, rc, func() ([]debugger.Breakpoint, error) {
		return g.eng.SetInstructionBreakpoints(addrs)
	})
	if err != nil {
		return nil, err
	}

	cols := g.cols.For(rc.Session().Client())
	withRef := rc.Session().Options().SourceReferences
	out := make([]dap.Breakpoint, len(requests))
	for i, r := range requests {
		if index[i] < 0 {
			out[i] = dap.Breakpoint{
				Message:              failed[i],
				InstructionReference: r.InstructionReference,
				Offset:               r.Offset,
			}
			continue
		}
		out[i] = g.breakpointOf(cols, withRef, bps[index[i]])
		if !out[i].Verified {
			out[i].InstructionReference = r.InstructionReference
			out[i].Offset = r.Offset
		}
	}
	return &dap.SetInstructionBreakpointsResponse{Body: dap.SetInstructionBreakpointsResponseBody{Breakpoints: out}}, nil
}

// onDetach is the hook for a client that detaches cleanly: disconnect without
// terminateDebuggee removes every breakpoint, so that the program that goes on does not
// stop at one with nobody to resume it (spec 5). The server runs it after the handlers
// of the session have returned and before it resumes the program.
//
// A call of the engine that a handler gave up when the session ended can still be
// running (engineCall), and a breakpoint that it sets must not outlive this: the hook
// waits for it first. The data breakpoints are breakpoints of the engine's table, and go
// with the rest; the table of their dataIds goes with them, since the locations it has
// are of no use to a client that comes later. A client that is lost does not detach: the
// breakpoints stay, and so does the table.
func (g *execution) onDetach(*Session) {
	g.inflight.Wait()
	err := g.eng.ClearBreakpoints()
	if err != nil {
		g.srv.logf("dapserver: cannot remove the breakpoints for a client that detached: %v", err)
	}
	g.data.Clear()
}
