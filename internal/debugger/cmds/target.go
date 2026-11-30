package cmds

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/filematch"
)

// TargetKind says which kind of breakpoint a Target is for, which is which of the
// breakpoint methods of the session takes it.
type TargetKind string

const (
	// TargetSource: AddSourceBreakpoint, with File, Line and Column.
	TargetSource TargetKind = "source"

	// TargetFunction: AddFunctionBreakpoint, with Function.
	TargetFunction TargetKind = "function"

	// TargetInstruction: AddInstructionBreakpoint, with Address.
	TargetInstruction TargetKind = "instruction"

	// TargetData: AddDataBreakpoint, a watchpoint, with Expr. It is the Target of the entries
	// that watch makes, and no location (Resolve) gives it.
	TargetData TargetKind = "data"
)

// Target is a location of spec 15 resolved to what the session's breakpoint methods
// take. Only the fields of its kind are set.
type Target struct {
	Kind TargetKind `json:"kind"`

	// File is a name for a file of the program: the path of the selected frame, or
	// what the user wrote, which the session matches as the debuggee does (a unique
	// suffix is enough). Line counts from 1 and Column too, and 0 is none: the first
	// statement of the line.
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Column int    `json:"column,omitempty"`

	// Function is a name as the debuggee takes it (spec 9.2): "f" or "pkg.f".
	Function string `json:"function,omitempty"`

	// Address is an instruction address in the form of spec 13.3.
	Address string `json:"address,omitempty"`

	// Expr is the lvalue that a data breakpoint watches, as it was written.
	Expr string `json:"expr,omitempty"`
}

// View is the place that the locations without a file are relative to: "N" is line N
// of File, "+N" and "-N" are relative to Line, and break without a location is at
// Line. It is what the user is looking at.
type View struct {
	File string
	Line int
}

// SetView makes v what the user is looking at, until the selected frame can change:
// a command that runs the program, or that selects a frame or a coroutine, goes back
// to the selected frame. The list command sets it to the lines it shows.
func (e *Executor) SetView(v View) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.view = &v
}

// ClearView goes back to the selected frame. A front end that resumes the session or
// changes its selection without the executor calls it.
func (e *Executor) ClearView() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.view = nil
}

// Current returns what the user is looking at: the view that SetView set, or the
// source line of the selected frame. It fails if the program is not stopped and
// nothing was set, or if the selected frame has no source.
func (e *Executor) Current() (View, error) {
	e.mu.Lock()
	v := e.view
	e.mu.Unlock()
	if v != nil {
		return *v, nil
	}
	_, err := e.needStop()
	if err != nil {
		return View{}, fmt.Errorf("no current position (write FILE:N): %w", err)
	}
	stack, sel := e.sess.Stack(), e.sess.Selection()
	if sel.Frame >= len(stack.Frames) {
		return View{}, errStopNotFetched
	}
	frame := stack.Frames[sel.Frame]
	if frame.Source == nil || frame.Line < 1 {
		return View{}, errors.New("the selected frame has no source (write FILE:N)")
	}
	return View{File: frame.Source.Path, Line: frame.Line}, nil
}

// Resolve resolves a location of spec 15 to what a breakpoint takes, for all five
// forms: "N" and "+N" / "-N" against Current; "FILE:N" and "FILE:N:C" as they are;
// "FUNC" and "PKG.FUNC" as a function breakpoint; "*ADDR" as an instruction
// breakpoint, and "*FUNC+IP" as the address of instruction IP of FUNC, which it asks
// the debuggee for (bag3l/functions). Whether the file or the function exist is for
// the breakpoint to say: a breakpoint that cannot be bound is listed unverified.
func (e *Executor) Resolve(ctx context.Context, loc cmdlang.Location) (Target, error) {
	switch loc.Kind {
	case cmdlang.LocLine:
		v, err := e.Current()
		if err != nil {
			return Target{}, err
		}
		return Target{Kind: TargetSource, File: v.File, Line: loc.Line}, nil
	case cmdlang.LocOffset:
		v, err := e.Current()
		if err != nil {
			return Target{}, err
		}
		line := v.Line + loc.Offset
		if line < 1 {
			return Target{}, fmt.Errorf("%s is line %d, before the start of the file", loc.Raw, line)
		}
		return Target{Kind: TargetSource, File: v.File, Line: line}, nil
	case cmdlang.LocFileLine:
		return Target{Kind: TargetSource, File: loc.File, Line: loc.Line, Column: loc.Col}, nil
	case cmdlang.LocFunc:
		return Target{Kind: TargetFunction, Function: loc.Func}, nil
	case cmdlang.LocAddr:
		if loc.AddrFunc == "" {
			return Target{Kind: TargetInstruction, Address: formatAddr(loc.Addr)}, nil
		}
		addr, err := e.addrOf(ctx, loc.AddrFunc, loc.AddrIP)
		if err != nil {
			return Target{}, err
		}
		return Target{Kind: TargetInstruction, Address: formatAddr(addr)}, nil
	default:
		return Target{}, fmt.Errorf("unknown kind of location %v", loc.Kind)
	}
}

// addrOf returns the address of instruction ip of a function. Addresses of one
// function are consecutive, one for each instruction (spec 13.3).
func (e *Executor) addrOf(ctx context.Context, name string, ip int) (uint64, error) {
	fn, err := e.findFunction(ctx, name)
	if err != nil {
		return 0, err
	}
	if ip >= fn.InstructionCount {
		return 0, fmt.Errorf("%s has %d instructions, so +%d is out of it", name, fn.InstructionCount, ip)
	}
	base, ok := parseAddr(fn.BaseAddress)
	if !ok {
		return 0, fmt.Errorf("the debuggee gave %q as the address of %s", fn.BaseAddress, name)
	}
	return base + uint64(ip), nil
}

// findFunction finds the function of Bag3l that a name stands for, as spec 9.2 names
// them: "f" is a function of the main package, "pkg.f" is one of the package that
// pkg names, by its full name or a suffix of it on components.
func (e *Executor) findFunction(ctx context.Context, name string) (dapwire.FunctionInfo, error) {
	pkg, fn := "", name
	dot := strings.LastIndexByte(name, '.')
	if dot >= 0 {
		pkg, fn = name[:dot], name[dot+1:]
	}
	all, err := e.sess.Conn().Functions(ctx, "")
	if err != nil {
		return dapwire.FunctionInfo{}, err
	}
	if len(all) == 0 {
		return dapwire.FunctionInfo{}, errors.New("the program has no functions of Bag3l")
	}
	if pkg == "" {
		pkg = all[len(all)-1].Package // The list is by package, and ends with the main one.
	}

	var exact, suffixed []dapwire.FunctionInfo
	for _, f := range all {
		switch {
		case f.Name != fn:
		case f.Package == pkg:
			exact = append(exact, f)
		case strings.HasSuffix(f.Package, "/"+pkg):
			suffixed = append(suffixed, f)
		}
	}
	found := exact
	if len(found) == 0 {
		found = suffixed
	}
	switch len(found) {
	case 0:
		return dapwire.FunctionInfo{}, fmt.Errorf("there is no function %q in the program", name)
	case 1:
		return found[0], nil
	}
	names := make([]string, len(found))
	for i, f := range found {
		names[i] = f.Package + "." + f.Name
	}
	return dapwire.FunctionInfo{}, fmt.Errorf("%q is ambiguous: %s", name, strings.Join(names, ", "))
}

// formatAddr formats an address as the protocol writes it (spec 13.3): "0x" and 16
// lowercase hex digits.
func formatAddr(addr uint64) string {
	return fmt.Sprintf("0x%016x", addr)
}

// parseAddr is the inverse of formatAddr, and also takes the digits in either case
// and fewer of them.
func parseAddr(s string) (uint64, bool) {
	digits, ok := strings.CutPrefix(strings.ToLower(s), "0x")
	if !ok {
		return 0, false
	}
	addr, err := strconv.ParseUint(digits, 16, 64)
	return addr, err == nil
}

// matches reports whether the breakpoint is at the target, which is what clear
// deletes. A source breakpoint is at the line that was asked for and at the line it
// was bound to, since a line with no statement binds to a later one, and at the
// column if the target has one. files has the files of the program, to tell a name
// from the path that the breakpoint is kept under.
func matches(b client.Breakpoint, t Target, files *filematch.Set) bool {
	switch {
	case t.Kind == TargetSource && b.Kind == client.SourceBreakpoint:
		file := path.Clean(t.File)
		found := files.Match(t.File)
		if len(found) == 1 {
			file = found[0]
		}
		if b.File != file {
			return false
		}
		onLine := b.Line == t.Line || (b.Verified && b.Bound.Line == t.Line)
		onColumn := t.Column == 0 || b.Column == t.Column || (b.Verified && b.Bound.Column == t.Column)
		return onLine && onColumn
	case t.Kind == TargetFunction && b.Kind == client.FunctionBreakpoint:
		return b.Function == t.Function
	case t.Kind == TargetInstruction && b.Kind == client.InstructionBreakpoint:
		want, _ := parseAddr(t.Address)
		have, ok := parseAddr(b.Address)
		return ok && have == want
	default:
		return false
	}
}
