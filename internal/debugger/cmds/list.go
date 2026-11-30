package cmds

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/filematch"
	"github.com/google/go-dap"
)

// This file is the list command of spec 15 "Code": the source around a location, and
// where it left off.

// A listing is listLines lines, listBefore of which come before the line that it is
// about. "list +10" and "list -10" are the next and the previous listing of a file, as
// the view is the line that the last listing was about.
const (
	listLines  = 10
	listBefore = 5
)

// listing is what a list command showed: the view that it made, and the last of its
// lines. The list command that has no location continues after Last, if the view is
// still View, and otherwise (a stop, a selection or the front end have moved it)
// starts again on the current line.
type listing struct {
	View View
	Last int
}

// list shows listLines lines of a file, with their numbers, the line that the selected
// frame is at, and the breakpoints, and makes them the view. Without a location it
// continues where the last listing ended, or, when the view is not that one, it
// is about the current line.
func (e *Executor) list(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.ListArgs](cmd)
	if err != nil {
		return nil, err
	}
	file, first, anchor, err := e.listPlace(ctx, args.Loc)
	if err != nil {
		return nil, err
	}

	src, err := e.sourceNamed(file)
	if err != nil {
		return nil, err
	}
	text, err := e.sess.SourceText(ctx, src)
	if err != nil {
		return nil, err
	}
	lines := splitLines(text)
	first = max(first, 1)
	if first > len(lines) {
		return nil, fmt.Errorf("%s has %d lines, and the listing would start at line %d", src.Path, len(lines), first)
	}
	last := min(first+listLines-1, len(lines))

	current := e.selectedLine(src.Path)
	marks := e.breakpointLines(src.Path)
	out := SourceListing{File: src.Path, Total: len(lines), Lines: make([]SourceLine, 0, last-first+1)}
	for n := first; n <= last; n++ {
		out.Lines = append(out.Lines, SourceLine{Number: n, Text: lines[n-1], Current: n == current, Breakpoints: marks[n]})
	}
	e.setListed(View{File: src.Path, Line: min(max(anchor, first), last)}, last)
	return out, nil
}

// listPlace says where a listing is: the file, the line that it starts at (before the
// start of the file, if the line that it is about is near it) and the line that it is
// about, which is where the view goes.
func (e *Executor) listPlace(ctx context.Context, loc *cmdlang.Location) (file string, first, anchor int, err error) {
	if loc == nil {
		return e.listNext()
	}
	target, err := e.Resolve(ctx, *loc)
	if err != nil {
		return "", 0, 0, err
	}
	switch target.Kind {
	case TargetSource:
		file, anchor = target.File, target.Line
	case TargetFunction:
		var fn dapwire.FunctionInfo
		fn, err = e.findFunction(ctx, target.Function)
		if err != nil {
			return "", 0, 0, err
		}
		file, anchor, err = declaredAt(fn)
	default:
		file, anchor, err = e.lineOfAddress(ctx, target.Address)
	}
	if err != nil {
		return "", 0, 0, err
	}
	return file, anchor - listBefore, anchor, nil
}

// listNext is listPlace for a list without a location.
func (e *Executor) listNext() (file string, first, anchor int, err error) {
	e.mu.Lock()
	view, listed := e.view, e.listed
	e.mu.Unlock()
	if view != nil && listed != nil && *view == listed.View {
		first = listed.Last + 1
		return view.File, first, first + listBefore, nil
	}

	cur, err := e.Current()
	if err != nil {
		return "", 0, 0, err
	}
	return cur.File, cur.Line - listBefore, cur.Line, nil
}

// setListed makes the lines that were shown what the user looks at (SetView), and
// remembers where they ended.
func (e *Executor) setListed(v View, last int) {
	e.SetView(v)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.listed = &listing{View: v, Last: last}
}

// declaredAt is where a function is declared.
func declaredAt(fn dapwire.FunctionInfo) (file string, line int, err error) {
	if fn.Source == nil || fn.Source.Path == "" || fn.Line < 1 {
		return "", 0, fmt.Errorf("%s.%s has no source", fn.Package, fn.Name)
	}
	return fn.Source.Path, fn.Line, nil
}

// lineOfAddress finds the line of an instruction: that of the last instruction at or
// before it in its function that has one, which is the line of the statement that it is
// part of, and where the function is declared if none has.
func (e *Executor) lineOfAddress(ctx context.Context, address string) (file string, line int, err error) {
	conn := e.sess.Conn()
	fn, err := conn.FunctionAt(ctx, dapwire.FunctionAtArguments{Address: address})
	if err != nil {
		return "", 0, err
	}
	addr, _ := parseAddr(address)
	base, ok := parseAddr(fn.BaseAddress)
	if !ok || addr < base || addr-base >= uint64(fn.InstructionCount) {
		return "", 0, fmt.Errorf("%s is not an instruction of %s.%s", address, fn.Package, fn.Name)
	}

	insts, err := disassembled(ctx, conn, fn, int(addr-base)+1)
	if err != nil {
		return "", 0, err
	}
	for _, in := range slices.Backward(insts) {
		if in.Location != nil && in.Line > 0 {
			return in.Location.Path, in.Line, nil
		}
	}
	return declaredAt(fn)
}

// sourceNamed finds the file of the program that a name stands for, by the rule that
// the debuggee has (internal/debugger/filematch): a unique suffix of the path is enough.
func (e *Executor) sourceNamed(name string) (dap.Source, error) {
	sources := e.sess.Sources()
	paths := make([]string, len(sources))
	for i, src := range sources {
		paths[i] = src.Path
	}
	found := filematch.NewSet(paths).Match(name)
	switch len(found) {
	case 0:
		return dap.Source{}, fmt.Errorf("%s is not a file of the program (info sources lists them)", name)
	case 1:
		return sources[slices.Index(paths, found[0])], nil
	default:
		return dap.Source{}, fmt.Errorf("%s is ambiguous: %s", name, strings.Join(found, ", "))
	}
}

// selectedLine returns the line that the selected frame is at, if it is in the file,
// and 0 otherwise.
func (e *Executor) selectedLine(file string) int {
	frame, ok := e.selectedFrame()
	if !ok || frame.Native || frame.File != file {
		return 0
	}
	return frame.Line
}

// breakpointLines maps the lines of a file to the ids of the enabled breakpoints that
// are at them: where the debuggee bound them, and where a source breakpoint that it
// could not bind was asked for.
func (e *Executor) breakpointLines(file string) map[int][]int {
	lines := make(map[int][]int)
	for _, b := range e.sess.Breakpoints() {
		if !b.Enabled {
			continue
		}
		var path string
		var line int
		switch {
		case b.Verified:
			path, line = b.Bound.File, b.Bound.Line
			if path == "" {
				path = b.File // The answer to a source breakpoint is for the file it was sent for.
			}
		case b.Kind == client.SourceBreakpoint:
			path, line = b.File, b.Line
		}
		if path == file && line > 0 {
			lines[line] = append(lines[line], b.ID)
		}
	}
	return lines
}

// splitLines splits the text of a file into its lines, without their ends. A text that
// ends in a newline does not have an empty line after it.
func splitLines(text string) []string {
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines
}
