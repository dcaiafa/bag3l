package cmds

import (
	"context"
	"fmt"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/google/go-dap"
)

// This file is the commands of spec 15 "Data" that evaluate an expression in the
// debuggee: print, set, whatis, display and undisplay (the files eval_*.go have the rest).
// They need a stop, as the commands of "Stack and coroutines" do, except for the two that
// change the list of display expressions. The expression is evaluated in the selected
// frame, through Session.Query, so that what arrives after the program ran again is
// dropped (client.ErrStale).

// The contexts of an evaluation (spec 13.3): the expression of a command that a user
// types has no time limit, since a pause (Ctrl-C) ends it; a display expression has the
// limit of a watch, which a stop can wait for.
const (
	contextREPL  = "repl"
	contextWatch = "watch"
)

// cancelWait is how long a command waits for the debuggee to end an evaluation that it
// has cancelled, when the context of the command ended.
const cancelWait = 5 * time.Second

func (e *Executor) evaluation(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	switch cmd.Name {
	case "print":
		return e.print(ctx, cmd)
	case "set":
		return e.set(ctx, cmd)
	case "whatis":
		return e.whatis(ctx, cmd)
	case "display":
		return e.display(ctx, cmd)
	default:
		return e.undisplay(cmd)
	}
}

// evalFrame says where an expression is evaluated, and needs a stop: the selected frame,
// by its id. A stop that has no frame to select is the scope with no frame, which the
// debuggee takes frame 0 for (spec 11.1), as it does for a native frame.
func (e *Executor) evalFrame() (int, error) {
	_, err := e.needStop()
	if err != nil {
		return 0, err
	}
	frame, ok := e.selectedFrame()
	if !ok {
		return 0, nil
	}
	return frame.ID, nil
}

// print answers print: see treeReader for what it reads.
func (e *Executor) print(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.PrintArgs](cmd)
	if err != nil {
		return nil, err
	}
	frameID, err := e.evalFrame()
	if err != nil {
		return nil, err
	}

	reader := treeReader{Expr: args.Expr, Frame: frameID, Depth: args.Depth, Raw: args.Raw}
	if reader.Depth < 0 {
		reader.Depth = DefaultPrintDepth
	}
	if args.Hex {
		reader.Format = &dap.ValueFormat{Hex: true}
	}

	var value ValueNode
	err = e.sess.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
		var err error
		value, err = reader.Read(ctx, conn)
		return err
	})
	if err != nil {
		return nil, err
	}
	return Printed{Expr: args.Expr, Value: value}, nil
}

// set answers set: the value of the expression is assigned to the lvalue (setExpression,
// which reads the lvalue back to answer the new value).
func (e *Executor) set(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.SetArgs](cmd)
	if err != nil {
		return nil, err
	}
	frameID, err := e.evalFrame()
	if err != nil {
		return nil, err
	}

	var body dap.SetExpressionResponseBody
	err = e.sess.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
		var err error
		body, err = request(ctx, conn, func(ctx context.Context) (dap.SetExpressionResponseBody, error) {
			return conn.SetExpression(ctx, dap.SetExpressionArguments{Expression: args.LValue, Value: args.Expr, FrameId: frameID})
		})
		return evalFailure(err)
	})
	if err != nil {
		return nil, err
	}
	return Assigned{Value: Value{Name: args.LValue, Value: body.Value, Type: body.Type}}, nil
}

// whatis answers whatis: the type of the value of the expression, which is evaluated.
func (e *Executor) whatis(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.ExprArgs](cmd)
	if err != nil {
		return nil, err
	}
	frameID, err := e.evalFrame()
	if err != nil {
		return nil, err
	}

	var body dap.EvaluateResponseBody
	err = e.sess.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
		var err error
		body, err = request(ctx, conn, func(ctx context.Context) (dap.EvaluateResponseBody, error) {
			return conn.Evaluate(ctx, dap.EvaluateArguments{Expression: args.Expr, FrameId: frameID, Context: contextREPL})
		})
		return evalFailure(err)
	})
	if err != nil {
		return nil, err
	}
	return TypeOf{Expr: args.Expr, TypeName: body.Type}, nil
}

// request makes a request that evaluates an expression, which runs for as long as the
// expression does. If ctx ends before the debuggee has answered, the evaluation is
// cancelled in the debuggee, which pause does (spec 14): the client would drop the answer
// of a request that its context ends, and leave the evaluation running, which would refuse
// the next one as in progress. So request asks for the cancellation, waits for the
// debuggee to end the evaluation (cancelWait at most), and returns the error of ctx.
func request[T any](ctx context.Context, conn *client.Conn, send func(ctx context.Context) (T, error)) (T, error) {
	var zero T
	err := ctx.Err()
	if err != nil {
		return zero, err
	}

	// The request is sent under a context of its own, which only the end of request
	// cancels: the answer of the one that ctx would cut short is the one waited for.
	sendCtx, giveUp := context.WithCancel(context.WithoutCancel(ctx))
	defer giveUp()
	type answer struct {
		val T
		err error
	}
	answered := make(chan answer, 1)
	go func() {
		val, err := send(sendCtx)
		answered <- answer{val, err}
	}()

	select {
	case a := <-answered:
		return a.val, a.err
	case <-ctx.Done():
	}

	waitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cancelWait)
	defer cancel()
	_ = conn.Pause(waitCtx, 0) // The stop stays; the answer is of no interest, an error is no news.
	select {
	case <-answered:
	case <-waitCtx.Done():
	}
	return zero, ctx.Err()
}

// display answers display: the expression is added to the display expressions, which
// the front end shows at every stop (Displays). If the program is stopped, it is also
// evaluated now, in the way that it is at a stop, and an expression that fails is added
// all the same, with the reason: a name that is not in scope here may be in the frames
// that the program stops in next. Where the program is not stopped, it is added and
// nothing else is known of it.
func (e *Executor) display(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.ExprArgs](cmd)
	if err != nil {
		return nil, err
	}

	shown := Display{Expr: args.Expr}
	frameID, stopErr := e.evalFrame()
	if stopErr == nil {
		list, err := e.evaluateDisplays(ctx, frameID, []client.Watch{{Expr: args.Expr}})
		if err != nil {
			return nil, err
		}
		shown = list[0]
	}
	shown.ID = e.sess.AddWatch(args.Expr).ID
	return DisplayAdded{Display: shown}, nil
}

// undisplay answers undisplay: the display expression with the number is removed, or all
// of them if there is none.
func (e *Executor) undisplay(cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.UndisplayArgs](cmd)
	if err != nil {
		return nil, err
	}
	if args.ID != 0 {
		if !e.sess.RemoveWatch(args.ID) {
			return nil, fmt.Errorf("%w: %d", ErrNoSuchDisplay, args.ID)
		}
		return Undisplayed{IDs: []int{args.ID}}, nil
	}

	ids := []int{}
	for _, w := range e.sess.Watches() {
		if e.sess.RemoveWatch(w.ID) {
			ids = append(ids, w.ID)
		}
	}
	return Undisplayed{IDs: ids}, nil
}
