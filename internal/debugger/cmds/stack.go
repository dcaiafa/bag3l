package cmds

import (
	"context"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/google/go-dap"
)

// This file is the commands of spec 15 "Stack and coroutines". They all need a stop:
// they read what the session fetched for it, and select in it.

func (e *Executor) stack(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	switch cmd.Name {
	case "backtrace":
		return e.backtrace(ctx, cmd)
	case "frame":
		return e.frame(cmd)
	case "up", "down":
		return e.moveFrame(cmd)
	case "coroutines":
		return e.coroutines()
	default:
		return e.coroutine(ctx, cmd)
	}
}

// backtrace shows the stack of the selected coroutine, or with -a that of every live
// coroutine, the selected one first as the session has it and then the others as the
// debuggee gives them. The innermost Limit frames of each, if there is a limit.
func (e *Executor) backtrace(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.BacktraceArgs](cmd)
	if err != nil {
		return nil, err
	}
	_, err = e.needStop()
	if err != nil {
		return nil, err
	}

	stack, sel := e.sess.Stack(), e.sess.Selection()
	coroutines := e.sess.Coroutines()
	name := ""
	for _, c := range coroutines {
		if c.ID == stack.Coroutine {
			name = c.Name
		}
	}
	mine := stackOf(stack.Coroutine, name, stack.Frames, stack.Total, sel, args.Limit)
	if !args.All {
		return Backtrace{Stacks: []Stack{mine}}, nil
	}

	var stacks []Stack
	for _, c := range coroutines {
		switch {
		case c.Exited:
			continue
		case c.ID == stack.Coroutine:
			stacks = append(stacks, mine)
			continue
		}
		var page dap.StackTraceResponseBody
		err := e.sess.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
			var err error
			page, err = conn.StackTrace(ctx, dap.StackTraceArguments{ThreadId: c.ID, Levels: args.Limit})
			return err
		})
		if err != nil {
			return nil, err
		}
		stacks = append(stacks, stackOf(c.ID, c.Name, page.StackFrames, page.TotalFrames, client.Selection{}, args.Limit))
	}
	if len(stacks) == 0 {
		stacks = []Stack{mine} // The session has no list of the coroutines.
	}
	return Backtrace{All: true, Stacks: stacks}, nil
}

// stackOf describes the frames of the stack of a coroutine, the first limit of them if
// there is a limit. sel marks the selected frame, if it is in this stack.
func stackOf(coroutine int, name string, frames []dap.StackFrame, total int, sel client.Selection, limit int) Stack {
	if limit > 0 && len(frames) > limit {
		frames = frames[:limit]
	}
	out := Stack{Coroutine: coroutine, Name: name, Frames: make([]Frame, len(frames)), Total: max(total, len(frames))}
	for i, f := range frames {
		out.Frames[i] = frameOf(i, f)
		out.Frames[i].Selected = sel.Coroutine == coroutine && sel.Frame == i
	}
	return out
}

// frame shows the selected frame, or selects one.
func (e *Executor) frame(cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.FrameArgs](cmd)
	if err != nil {
		return nil, err
	}
	_, err = e.needStop()
	if err != nil {
		return nil, err
	}
	if args.Select {
		err = e.sess.SelectFrame(args.Index)
		if err != nil {
			return nil, err
		}
		e.ClearView()
	}
	return e.frameResult()
}

// moveFrame selects the frame that is Count frames towards the caller (up) or towards
// the callee (down), or the last one that way if there are not so many. It fails if
// the selected frame is that one already.
func (e *Executor) moveFrame(cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.CountArgs](cmd)
	if err != nil {
		return nil, err
	}
	_, err = e.needStop()
	if err != nil {
		return nil, err
	}

	from := e.sess.Selection().Frame
	last := len(e.sess.Stack().Frames) - 1
	to, edge := from+args.Count, "outermost"
	if cmd.Name == "down" {
		to, edge = from-args.Count, "innermost"
	}
	to = min(max(to, 0), last)
	if to == from {
		return nil, fmt.Errorf("frame %d is the %s frame", from, edge)
	}
	err = e.sess.SelectFrame(to)
	if err != nil {
		return nil, err
	}
	e.ClearView()
	return e.frameResult()
}

// frameResult is the answer of the commands that show the selected frame.
func (e *Executor) frameResult() (Result, error) {
	frame, ok := e.selectedFrame()
	if !ok {
		return nil, errStopNotFetched
	}
	return SelectedFrame{Frame: frame, Total: e.sess.Stack().Total}, nil
}

// selectedFrame describes the selected frame, if the session has one.
func (e *Executor) selectedFrame() (Frame, bool) {
	stack, sel := e.sess.Stack(), e.sess.Selection()
	if sel.Coroutine == 0 || sel.Frame >= len(stack.Frames) {
		return Frame{}, false
	}
	frame := frameOf(sel.Frame, stack.Frames[sel.Frame])
	frame.Selected = true
	return frame, true
}

// frameOf describes the frame at an index of a stack.
func frameOf(index int, f dap.StackFrame) Frame {
	return Frame{
		Index:    index,
		ID:       f.Id,
		Function: f.Name,
		Native:   f.PresentationHint == "subtle",
		Position: positionOf(f),
	}
}

// positionOf is where a frame is.
func positionOf(f dap.StackFrame) Position {
	pos := Position{Line: f.Line, Column: f.Column, Address: f.InstructionPointerReference}
	if f.Source != nil {
		pos.File = f.Source.Path
	}
	return pos
}

// coroutines lists the coroutines of the stop.
func (e *Executor) coroutines() (Result, error) {
	_, err := e.needStop()
	if err != nil {
		return nil, err
	}
	selected := e.sess.Selection().Coroutine
	list := e.sess.Coroutines()
	out := make([]Coroutine, len(list))
	for i, c := range list {
		out[i] = coroutineOf(c, selected)
	}
	return CoroutineList{Coroutines: out}, nil
}

// coroutine shows the selected coroutine, or selects one: the commands that need a
// frame then use its stack.
func (e *Executor) coroutine(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.CoroutineArgs](cmd)
	if err != nil {
		return nil, err
	}
	_, err = e.needStop()
	if err != nil {
		return nil, err
	}
	if args.ID != 0 {
		err = e.sess.SelectCoroutine(ctx, args.ID)
		if err != nil {
			return nil, err
		}
		e.ClearView()
	}
	return e.selectedCoroutine(), nil
}

// selectedCoroutine describes the selected coroutine, and its selected frame if the
// session has one.
func (e *Executor) selectedCoroutine() SelectedCoroutine {
	id := e.sess.Selection().Coroutine
	res := SelectedCoroutine{Coroutine: Coroutine{ID: id, Selected: true}}
	for _, c := range e.sess.Coroutines() {
		if c.ID == id {
			res.Coroutine = coroutineOf(c, id)
		}
	}
	frame, ok := e.selectedFrame()
	if ok {
		res.Frame = &frame
	}
	return res
}

// coroutineOf describes a coroutine of the session's list.
func coroutineOf(c client.Coroutine, selected int) Coroutine {
	out := Coroutine{
		ID:        c.ID,
		Name:      c.Name,
		State:     c.State,
		BlockedIn: c.BlockedIn,
		Entry:     c.Entry,
		Selected:  c.ID == selected,
	}
	if c.Exited {
		out.State = "exited"
	}
	if c.Top != nil {
		out.Function = c.Top.Name
		out.Position = positionOf(*c.Top)
	}
	return out
}
