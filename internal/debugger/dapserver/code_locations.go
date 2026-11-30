package dapserver

import (
	"errors"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/google/go-dap"
)

// breakpointLocations answers breakpointLocations: the statement starts in a range
// of a file (spec 13.3), which are the places a source breakpoint binds to (spec 9.1).
//
// The range is from the line and column to the end line and end column, which
// default to the start line and to the end of that line, as DAP says: the start is
// included and the end is not. A column of 0 is none. A file that is not part of
// the program has no locations, and is not an error: an editor asks about every
// file it has open.
func (g *codeGroup) breakpointLocations(rc *RequestContext, req *dap.BreakpointLocationsRequest) (*dap.BreakpointLocationsResponse, error) {
	args := req.Arguments
	if args == nil {
		return nil, requestError("breakpointLocations has no arguments")
	}
	resp := &dap.BreakpointLocationsResponse{
		Body: dap.BreakpointLocationsResponseBody{Breakpoints: []dap.BreakpointLocation{}},
	}

	entry, err := g.resolve(args.Source)
	if errors.Is(err, debugger.ErrFileNotFound) {
		return resp, nil
	}
	if err != nil {
		return nil, lookupError(err)
	}

	// The range, in the terms of the index: lines, and columns in bytes.
	client := rc.Session().Client()
	startLine, startCol := g.serverPos(client, entry.path, args.Line, args.Column)
	endLine, endCol := startLine, 0
	if args.EndLine > 0 || args.EndColumn > 0 {
		last := args.EndLine
		if last <= 0 {
			last = args.Line
		}
		endLine, endCol = g.serverPos(client, entry.path, last, args.EndColumn)
	}
	candidates, err := g.ix.LineCandidates(entry.path, startLine, endLine)
	if err != nil {
		return nil, lookupError(err)
	}

	for _, c := range candidates {
		if c.Line == startLine && c.Col < startCol {
			continue
		}
		if endCol > 0 && c.Line == endLine && c.Col >= endCol {
			continue
		}
		line, col := g.clientPos(client, entry.path, c.Line, c.Col)
		resp.Body.Breakpoints = append(resp.Body.Breakpoints, dap.BreakpointLocation{Line: line, Column: col})
	}
	return resp, nil
}
