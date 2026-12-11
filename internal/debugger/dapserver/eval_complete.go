package dapserver

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/google/go-dap"
)

// This file is completions (specs/debugger.md section 13.3): the names that the text of
// the request can be completed with at the cursor, in the scope of a frame. The engine
// does the work (Engine.Complete, which has the rules of what is offered); this is how
// a position and a completion look on the wire.
//
// The text is the client's, with its own lines and columns, so the cursor, and the start
// of each completion, go through the one conversion of the package (clientColumns,
// exec_columns.go) over the text of the request, which stands in for a source file: the
// column of a client that counts in UTF-16 code units, and from 0 or 1, is the byte
// offset that the engine takes, and back.

// completionFile is the name that the text of a completions request has in the lines
// that convert its positions.
const completionFile = "<completions>"

// completionItem is dap.CompletionItem with the start always on the wire. go-dap's has
// omitempty on it, and a start of 0 would be left out; DAP then puts the completion at the
// column of the request, which is not where a word that starts the text is, for a client
// that counts from 0. A client that decodes the response into go-dap's type reads it all
// the same.
type completionItem struct {
	dap.CompletionItem
	Start int `json:"start"`
}

type completionsResponseBody struct {
	Targets []completionItem `json:"targets"`
}

// completionsResponse is dap.CompletionsResponse with completionItem.
type completionsResponse struct {
	dap.Response
	Body completionsResponseBody `json:"body"`
}

// completions answers completions: the names that start with the word that ends at the
// column, in the line of the text that the request says (the first, if it says none),
// and that the engine offers for it (Engine.Complete). Each is an item that replaces
// the word: it starts where the word does, and has as many characters as the word has,
// in the client's column unit. The label is the name, the type says what kind of name it
// is for the icon, and the detail says more. The sort text keeps the order that the
// engine gave, which has the names of the innermost scope first, whatever the client
// sorts by.
//
// A position that has nothing to offer, because it is after something that is not a
// name or a path that has no members, has an empty list, and not an error. The text is
// the one of the request, and not what the program has: the frame is only the scope.
func (g *execution) completions(rc *RequestContext, req *dap.CompletionsRequest) (*completionsResponse, error) {
	args := req.Arguments
	err := checkTextSize("text", args.Text)
	if err != nil {
		return nil, err
	}

	lines := newSourceLines(func(path string) (string, bool) { return args.Text, path == completionFile })
	cols := lines.For(rc.Session().Client())
	line, lineStart, cursor := cursorOf(lines, cols, args.Text, args.Line, args.Column)

	got, err := g.eng.Complete(rc.Context(), debugger.FrameID(args.FrameId), args.Text, cursor)
	if err != nil {
		return nil, evalFailure(rc, err, args.Text, false)
	}

	// The word is on the line of the cursor: the column is where it starts on it.
	start := cols.ToClientColumn(completionFile, line, got.Start-lineStart+1)
	length := utf16Before(args.Text[got.Start:got.Start+got.Length], got.Length)
	targets := make([]completionItem, len(got.Items))
	for i, c := range got.Items {
		targets[i] = completionItem{
			CompletionItem: dap.CompletionItem{
				Label:    c.Name,
				SortText: fmt.Sprintf("%04d", i),
				Detail:   c.Detail,
				Type:     completionType(c.Kind),
				Length:   length,
			},
			Start: start,
		}
	}
	return &completionsResponse{Body: completionsResponseBody{Targets: targets}}, nil
}

// cursorOf returns the byte offset in text of the position that a request gives, which
// is a line, and a column in it, in the client's base and unit; the line of text that it
// is on (from 1) and the offset of the start of that line. A request that has no line is
// for the first, and one that is past the last line is for the last. A column before the
// first, and one that none was given as, is the start of the line, and one past its end
// is the end of it.
func cursorOf(lines *sourceLines, cols clientColumns, text string, line, col int) (lineNo, lineStart, offset int) {
	starts := lines.lineStarts(completionFile, text)
	lineNo = min(max(cols.FromClientLine(line), 1), len(starts))
	lineStart = starts[lineNo-1]

	end := len(text)
	if lineNo < len(starts) {
		end = starts[lineNo] - 1 // Before the "\n".
	}
	byteCol := cols.FromClientColumn(completionFile, lineNo, col)
	offset = lineStart + min(max(byteCol-1, 0), end-lineStart)
	return lineNo, lineStart, offset
}

// completionType returns the type of item (DAP's CompletionItemType) that a kind of
// completion is.
func completionType(k debugger.CompletionKind) dap.CompletionItemType {
	switch k {
	case debugger.CompletionPseudo, debugger.CompletionLocal, debugger.CompletionParam,
		debugger.CompletionCapture, debugger.CompletionGlobal:
		return "variable"
	case debugger.CompletionFunction:
		return "function"
	case debugger.CompletionPackage:
		return "module"
	case debugger.CompletionMember:
		return "property"
	case debugger.CompletionValue:
		return "value"
	default:
		return "text"
	}
}
