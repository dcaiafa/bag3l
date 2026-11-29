package cmds

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/google/go-dap"
)

// This file is the commands of spec 15 "Execution" that run on the connection, and the
// wait that the ones that run the program end with.

// reasonStep is the reason of the stopped event of a step that ended where it was
// meant to. A step that ends in any other stop (a breakpoint, a pause, an error) was
// interrupted.
const reasonStep = "step"

// stepper is what a stepping command asks the debuggee for.
type stepper struct {
	into        bool
	granularity client.Granularity
}

var steppers = map[string]stepper{
	"next":  {into: false, granularity: client.GranularityLine},
	"step":  {into: true, granularity: client.GranularityLine},
	"nexts": {into: false, granularity: client.GranularityStatement},
	"steps": {into: true, granularity: client.GranularityStatement},
	"nexti": {into: false, granularity: client.GranularityInstruction},
	"stepi": {into: true, granularity: client.GranularityInstruction},
}

func (e *Executor) execution(ctx context.Context, cmd *cmdlang.Command, confirmed bool) (Result, error) {
	switch cmd.Name {
	case "continue":
		return e.runProgram(ctx, e.sess.Continue)
	case "finish":
		return e.finish(ctx)
	case "pause":
		return e.pause(ctx)
	case "kill":
		return e.kill(ctx)
	case "detach":
		return e.detach(ctx)
	case "quit":
		return e.quit(ctx, confirmed)
	default:
		return e.step(ctx, cmd)
	}
}

// step runs next, step, nexts, steps, nexti and stepi: the step is repeated Count
// times, and ends early at a stop that is not the end of a step, which is the one that
// is reported (a breakpoint that a step over a call ran into, the exit).
func (e *Executor) step(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.CountArgs](cmd)
	if err != nil {
		return nil, err
	}
	st := steppers[cmd.Name]
	send := func(ctx context.Context) error {
		if st.into {
			return e.sess.StepIn(ctx, st.granularity)
		}
		return e.sess.Next(ctx, st.granularity)
	}
	for done := 1; ; done++ {
		res, err := e.runProgram(ctx, send)
		if err != nil {
			return nil, err
		}
		stop, isStop := res.(Stop)
		if done >= args.Count || !isStop || stop.Reason != reasonStep {
			return res, nil
		}
	}
}

// finish steps out of the innermost frame of the selected coroutine (a step out has
// no frame to choose), and reports $ret.
func (e *Executor) finish(ctx context.Context) (Result, error) {
	res, err := e.runProgram(ctx, e.sess.StepOut)
	if err != nil {
		return nil, err
	}
	stop, isStop := res.(Stop)
	if isStop && stop.Reason == reasonStep {
		stop.Ret = e.returned(ctx)
		return stop, nil
	}
	return res, nil
}

// returned reads $ret, the values that the function returned, which are a list at
// the top of the Locals scope of the frame that finish stopped in (spec 8 and 10.1). It
// is nil if there are none, and when they cannot be read: the stop is the answer, and
// this is a part of it.
func (e *Executor) returned(ctx context.Context) []Value {
	stack, sel := e.sess.Stack(), e.sess.Selection()
	if sel.Frame >= len(stack.Frames) {
		return nil
	}
	frameID := stack.Frames[sel.Frame].Id

	var values []Value
	err := e.sess.Query(ctx, func(ctx context.Context, c *client.Conn) error {
		scopes, err := c.Scopes(ctx, frameID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(scopes, func(s dap.Scope) bool { return s.PresentationHint == "locals" })
		if i < 0 {
			return nil
		}
		top, err := c.Variables(ctx, dap.VariablesArguments{VariablesReference: scopes[i].VariablesReference, Count: 1})
		if err != nil || len(top) == 0 || top[0].Name != "$ret" {
			return err
		}
		items, err := c.Variables(ctx, dap.VariablesArguments{VariablesReference: top[0].VariablesReference})
		if err != nil {
			return err
		}
		for _, item := range items {
			values = append(values, valueOf(item))
		}
		return nil
	})
	if err != nil {
		return nil
	}
	return values
}

// pause stops the program and waits for the stop, which is the answer. One that is
// stopped already is the answer as it is.
func (e *Executor) pause(ctx context.Context) (Result, error) {
	sub := e.sess.Subscribe()
	defer sub.Unsubscribe()
	st := e.sess.State() // After the subscription: a stop in between is delivered too.
	switch st.Kind {
	case client.StateStopped:
		return e.stopResult(st.Stop), nil
	case client.StateRunning:
	default:
		return nil, stateCause(st)
	}
	err := e.sess.Pause(ctx)
	if err != nil {
		return nil, err
	}
	e.ClearView()
	return e.await(ctx, sub, waitOpts{})
}

// kill ends the program, and waits for it to exit and for the debuggee to end the
// session: it closes the connection once it has told the end of the program. A command
// that follows then finds the connection closed, always, and not sometimes closed and
// sometimes still there, which an answer that asks the debuggee (the function of a
// breakpoint, the answer to a break) and a request that races with the close would
// make depend on how quickly the debuggee closes it.
func (e *Executor) kill(ctx context.Context) (Result, error) {
	sub := e.sess.Subscribe()
	defer sub.Unsubscribe()
	st := e.sess.State()
	if st.Kind == client.StateExited || st.Kind == client.StateDisconnected {
		return nil, stateCause(st)
	}
	conn := e.sess.Conn()
	err := e.sess.Terminate(ctx)
	if err != nil {
		return nil, err
	}
	res, err := e.await(ctx, sub, waitOpts{exitOnly: true})
	if err != nil {
		return nil, err
	}
	select {
	case <-conn.Done():
		return res, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// detach leaves the program running and disconnects.
func (e *Executor) detach(ctx context.Context) (Result, error) {
	st := e.sess.State()
	if st.Kind == client.StateDisconnected {
		return nil, stateCause(st)
	}
	err := e.sess.Detach(ctx)
	if err != nil {
		return nil, err
	}
	return Detached{}, nil
}

// quit is what the front end does before it exits: in launch mode the debuggee is
// ended, in attach mode it is left running (spec 15). The latter asks for
// confirmation when the program is stopped, since leaving it makes it run.
func (e *Executor) quit(ctx context.Context, confirmed bool) (Result, error) {
	st := e.sess.State()
	live := st.Kind != client.StateExited && st.Kind != client.StateDisconnected
	if e.launch != nil {
		if !live {
			return Quit{}, nil
		}
		err := e.sess.Terminate(ctx)
		if err != nil && !ended(err) {
			return nil, err
		}
		return Quit{Killed: true}, nil
	}

	if st.Kind == client.StateStopped && !confirmed {
		return ConfirmationNeeded{Command: "quit", Action: ConfirmDetachStopped}, nil
	}
	if !live {
		return Quit{}, nil
	}
	err := e.sess.Detach(ctx)
	if err != nil && !ended(err) {
		return nil, err
	}
	return Quit{Detached: true}, nil
}

// ended reports whether the error says that the debuggee, or the connection to it,
// has ended, which is what a command that ends the session wanted.
func ended(err error) bool {
	return errors.Is(err, client.ErrClosed) || errors.Is(err, client.ErrConnectionLost) || errors.Is(err, client.ErrExited)
}

// runProgram sends a request that makes the program run, which needs a stop, and
// waits for what the program does next. It subscribes before it sends, so that no
// notification of the program running is missed.
func (e *Executor) runProgram(ctx context.Context, send func(context.Context) error) (Result, error) {
	_, err := e.needStop()
	if err != nil {
		return nil, err
	}
	sub := e.sess.Subscribe()
	defer sub.Unsubscribe()
	err = send(ctx)
	if err != nil {
		return nil, err
	}
	e.ClearView()
	return e.await(ctx, sub, waitOpts{})
}

// waitOpts says which notifications end a wait, besides the exit of the program and
// the loss of the connection.
type waitOpts struct {
	// afterRestart makes nothing count until the session is attached to a new
	// debuggee (it is not started then): the end of the one before is no end of this.
	afterRestart bool

	// exitOnly says that only the exit counts, as for kill.
	exitOnly bool
}

// await reads the notifications of sub, which was made before the request that the
// wait is for, until the program stops (the stop is fully fetched: the Stopped
// notification), exits, or the connection ends, and returns that. A stop of the
// program before the request cannot be taken for the one that is awaited: the command
// ran when the stop was fetched, so its notification was made before sub existed.
//
// ctx ends the wait and nothing else: sub is the caller's to drop, and the session
// does not know.
func (e *Executor) await(ctx context.Context, sub *client.Subscription, o waitOpts) (Result, error) {
	open := !o.afterRestart
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case n, ok := <-sub.C():
			if !ok {
				return nil, subscriptionEnd(sub)
			}
			switch n := n.(type) {
			case client.StateChanged:
				switch n.State.Kind {
				case client.StateNotStarted:
					open = true
				case client.StateExited:
					if open {
						return Exited{ExitCode: n.State.ExitCode}, nil
					}
				case client.StateDisconnected:
					if open {
						return nil, stateCause(n.State)
					}
				}
			case client.Stopped:
				if open && !o.exitOnly {
					return e.stopped(n)
				}
			}
		}
	}
}

// subscriptionEnd is the error of a wait whose subscription was closed.
func subscriptionEnd(sub *client.Subscription) error {
	err := sub.Err()
	if err == nil {
		return client.ErrSessionClosed
	}
	return fmt.Errorf("%w; the program may have stopped or exited meanwhile", err)
}

// stopped is the answer for the notification that a stop was fetched.
func (e *Executor) stopped(n client.Stopped) (Result, error) {
	if n.Err != nil {
		return nil, fmt.Errorf("the program stopped (%s), but what the stop shows could not be fetched: %w", n.Stop.Reason, n.Err)
	}
	return e.stopResult(n.Stop), nil
}

// stopResult describes a stop. What it says of the stop is the session's now, which
// has the breakpoints that were hit and made known late.
func (e *Executor) stopResult(info client.StopInfo) Stop {
	st := e.sess.State()
	if st.Kind == client.StateStopped {
		info = st.Stop
	}
	stop := StopOf(info)
	frame, ok := e.selectedFrame()
	if ok {
		stop.Frame = &frame
	}
	return stop
}

// StopOf describes a stop of the session as a Stop, without its frame, which is for the
// code that knows which one the stop selected (a front end that shows a stop that no
// command waited for finds it with frame). For a stop at an error it has the error as the
// session fetched it, if it did.
func StopOf(info client.StopInfo) Stop {
	stop := Stop{
		Reason:      info.Reason,
		Description: info.Description,
		Text:        info.Text,
		Coroutine:   info.CoroutineID,
		Breakpoints: slices.Clone(info.Breakpoints),
	}
	x := info.Exception
	if x != nil {
		stop.Error = &StopError{
			Filter:       string(x.Filter),
			Message:      x.Message,
			Catchable:    x.Catchable,
			WillBeCaught: x.WillBeCaught,
		}
	}
	for _, c := range info.Changes {
		stop.Changes = append(stop.Changes, StopChange{
			Breakpoint: c.Breakpoint,
			Expr:       c.Expr,
			Old:        dataValueOf(c.Old),
			New:        dataValueOf(c.New),
		})
	}
	return stop
}

func dataValueOf(v client.DataValue) DataValue {
	return DataValue{Absent: v.Absent, Value: v.Value, Type: v.Type}
}

// WatchpointRemovedOf describes a notification that the debuggee removed a watchpoint, as a
// WatchpointRemoved, for a front end to show.
func WatchpointRemovedOf(n client.WatchpointRemoved) WatchpointRemoved {
	b := n.Breakpoint
	return WatchpointRemoved{
		Breakpoint: Breakpoint{
			ID:          b.ID,
			Target:      Target{Kind: TargetData, Expr: b.Expr},
			Enabled:     b.Enabled,
			Verified:    b.Verified,
			Message:     b.Message,
			Description: b.Description,
			Hits:        b.Hits,
		},
		Reason: n.Reason,
	}
}

// valueOf describes a variable as a Value.
func valueOf(v dap.Variable) Value {
	name := v.EvaluateName
	if name == "" {
		name = v.Name
	}
	return Value{Name: name, Value: v.Value, Type: v.Type}
}
