package cmds

import (
	"context"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/filematch"
	"github.com/google/go-dap"
)

// This file is the commands of spec 15 "Breakpoints" that the session has the list
// for: break, breakpoints, delete, enable, disable and clear. They work in every state
// of the program, as spec 14 says, except that a location that is relative to the
// selected frame needs a stop. catch is in catch.go, and watch in watch.go: the entries that
// it makes are in the list that these commands work on, and are Breakpoints of the kind
// TargetData in what they answer.

func (e *Executor) breakpoints(ctx context.Context, cmd *cmdlang.Command, confirmed bool) (Result, error) {
	switch cmd.Name {
	case "break":
		return e.breakAt(ctx, cmd)
	case "breakpoints":
		return e.listBreakpoints(ctx), nil
	case "delete":
		return e.deleteBreakpoints(ctx, cmd, confirmed)
	case "enable", "disable":
		return e.toggleBreakpoints(ctx, cmd)
	default:
		return e.clearBreakpoints(ctx, cmd)
	}
}

// breakAt sets a breakpoint at the location, or at the current line.
func (e *Executor) breakAt(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.BreakArgs](cmd)
	if err != nil {
		return nil, err
	}
	var target Target
	if args.Loc == nil {
		v, err := e.Current()
		if err != nil {
			return nil, err
		}
		target = Target{Kind: TargetSource, File: v.File, Line: v.Line}
	} else {
		target, err = e.Resolve(ctx, *args.Loc)
		if err != nil {
			return nil, err
		}
	}

	var bp client.Breakpoint
	switch target.Kind {
	case TargetSource:
		bp, err = e.sess.AddSourceBreakpoint(ctx, target.File, target.Line, target.Column)
	case TargetFunction:
		bp, err = e.sess.AddFunctionBreakpoint(ctx, target.Function)
	default:
		bp, err = e.sess.AddInstructionBreakpoint(ctx, target.Address)
	}
	err = e.edited(err)
	if err != nil {
		// The list has it, unverified, and sends it again with the next edit.
		return nil, fmt.Errorf("breakpoint %d is in the list, but the debuggee was not told: %w", bp.ID, err)
	}
	return BreakpointAdded{Breakpoint: e.describe(ctx, bp)}, nil
}

// edited is the error of a command that edited the breakpoint list, given the error that
// the session returned for it. A debuggee that is gone with its program, the connection
// having ended after the exit, cannot be told, and there is nothing to tell it: the list
// has the change, spec 9 has breakpoints set after the exit recorded and patching
// nothing, and a restart sends the list to the new debuggee. That is no failure of the
// command, as it is none after an exit that the debuggee is still there to hear. Any
// other error is returned.
func (e *Executor) edited(err error) error {
	if err != nil && ended(err) && e.sess.State().Kind == client.StateExited {
		return nil
	}
	return err
}

// listBreakpoints lists the breakpoints, by id.
func (e *Executor) listBreakpoints(ctx context.Context) Result {
	list := e.sess.Breakpoints()
	out := make([]Breakpoint, len(list))
	for i, b := range list {
		out[i] = e.describe(ctx, b)
	}
	return BreakpointList{Breakpoints: out}
}

// deleteBreakpoints deletes the breakpoints with the ids, or all of them, which needs
// the user's confirmation.
func (e *Executor) deleteBreakpoints(ctx context.Context, cmd *cmdlang.Command, confirmed bool) (Result, error) {
	args, err := argsOf[cmdlang.DeleteArgs](cmd)
	if err != nil {
		return nil, err
	}
	if len(args.IDs) > 0 {
		err = e.edited(e.sess.DeleteBreakpoints(ctx, args.IDs...))
		if err != nil {
			return nil, err
		}
		return Deleted{IDs: args.IDs}, nil
	}

	ids := []int{}
	for _, b := range e.sess.Breakpoints() {
		ids = append(ids, b.ID)
	}
	if len(ids) == 0 {
		return Deleted{IDs: ids}, nil
	}
	if !confirmed {
		return ConfirmationNeeded{Command: "delete", Action: ConfirmDeleteAll, Count: len(ids)}, nil
	}
	err = e.edited(e.sess.ClearBreakpoints(ctx))
	if err != nil {
		return nil, err
	}
	return Deleted{IDs: ids}, nil
}

// toggleBreakpoints enables or disables the breakpoints with the ids.
func (e *Executor) toggleBreakpoints(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.ToggleArgs](cmd)
	if err != nil {
		return nil, err
	}
	enable := cmd.Name == "enable"
	if enable {
		err = e.sess.EnableBreakpoints(ctx, args.IDs...)
	} else {
		err = e.sess.DisableBreakpoints(ctx, args.IDs...)
	}
	err = e.edited(err)
	if err != nil {
		return nil, err
	}
	return Toggled{Enabled: enable, IDs: args.IDs}, nil
}

// clearBreakpoints deletes the breakpoints that are at a location.
func (e *Executor) clearBreakpoints(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.ClearArgs](cmd)
	if err != nil {
		return nil, err
	}
	target, err := e.Resolve(ctx, args.Loc)
	if err != nil {
		return nil, err
	}

	var paths []string
	for _, src := range e.sess.Sources() {
		paths = append(paths, src.Path)
	}
	files := filematch.NewSet(paths)
	ids := []int{}
	for _, b := range e.sess.Breakpoints() {
		if matches(b, target, files) {
			ids = append(ids, b.ID)
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("there is no breakpoint at %s", args.Loc.Raw)
	}
	err = e.edited(e.sess.DeleteBreakpoints(ctx, ids...))
	if err != nil {
		return nil, err
	}
	return Deleted{IDs: ids}, nil
}

// describe describes an entry of the session's breakpoint list. It asks the debuggee
// which function the place is in, if it was bound to a place.
func (e *Executor) describe(ctx context.Context, b client.Breakpoint) Breakpoint {
	out := Breakpoint{ID: b.ID, Enabled: b.Enabled, Verified: b.Verified, Message: b.Message, Hits: b.Hits}
	switch b.Kind {
	case client.SourceBreakpoint:
		out.Target = Target{Kind: TargetSource, File: b.File, Line: b.Line, Column: b.Column}
	case client.FunctionBreakpoint:
		out.Target = Target{Kind: TargetFunction, Function: b.Function}
	case client.InstructionBreakpoint:
		out.Target = Target{Kind: TargetInstruction, Address: b.Address}
	case client.DataBreakpoint:
		out.Target = Target{Kind: TargetData, Expr: b.Expr}
		out.Description = b.Description
	}
	if !b.Verified || b.Kind == client.DataBreakpoint {
		return out // A watchpoint is bound to a location of the program, and not to the code.
	}

	out.Bound = Position{File: b.Bound.File, Line: b.Bound.Line, Column: b.Bound.Column, Address: b.Bound.Address}
	if b.Kind == client.SourceBreakpoint && out.Bound.File == "" {
		out.Bound.File = b.File // The answer to a source breakpoint is for the file it was sent for.
	}
	out.InFunction = e.functionOf(ctx, out.Bound)
	return out
}

// functionOf returns the name of the function that has the place a breakpoint is bound
// to, or "" if the debuggee does not say.
func (e *Executor) functionOf(ctx context.Context, bound Position) string {
	var args dapwire.FunctionAtArguments
	switch {
	case bound.Address != "":
		args.Address = bound.Address
	case bound.File != "" && bound.Line > 0:
		args = dapwire.FunctionAtArguments{Source: &dap.Source{Path: bound.File}, Line: bound.Line, Column: bound.Column}
	default:
		return ""
	}
	info, err := e.sess.Conn().FunctionAt(ctx, args)
	if err != nil {
		return ""
	}
	return info.Name
}
