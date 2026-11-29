package cmds

import (
	"context"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/google/go-dap"
)

// This file is watch (spec 15), the data breakpoints of spec 9.5, which the session keeps
// in its breakpoint list as the other breakpoints (client.DataBreakpoint): break's
// companions in the list that breakpoints, delete, enable and disable work on.
//
// watch LVALUE needs a stop: the debuggee finds the location in the scope of the selected
// frame (dataBreakpointInfo, for an expression), which evaluates the container and the index
// of an element, and says whether it can be watched. A location that cannot be (a function,
// an expression that is not a variable, an element or an entry) fails the command with
// ErrNotWatchable and the reason. One that can is added to the list, and the set of data
// breakpoints is sent (Session.AddDataBreakpoint): the answer is a WatchpointAdded, which
// says whether the debuggee bound it, and the program is slowed from then on, which the front
// end says. The list is the same in every state of the program, but a variable of a frame is
// watched through the stop that it was found in, and is removed when the frame exits.

// watch runs watch.
func (e *Executor) watch(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.WatchArgs](cmd)
	if err != nil {
		return nil, err
	}
	frameID, err := e.evalFrame()
	if err != nil {
		return nil, err
	}

	var info dap.DataBreakpointInfoResponseBody
	err = e.sess.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
		var err error
		info, err = request(ctx, conn, func(ctx context.Context) (dap.DataBreakpointInfoResponseBody, error) {
			return conn.DataBreakpointInfo(ctx, dap.DataBreakpointInfoArguments{Name: args.LValue, FrameId: frameID})
		})
		return evalFailure(err)
	})
	if err != nil {
		return nil, err
	}
	dataID, ok := info.DataId.(string)
	if !ok {
		return nil, &causeError{
			text:  fmt.Sprintf("cannot watch %s: %s", args.LValue, info.Description),
			class: ErrNotWatchable,
		}
	}

	bp, err := e.sess.AddDataBreakpoint(ctx, client.DataBreakpointRequest{
		Expr: args.LValue, DataID: dataID, Description: info.Description,
	})
	err = e.edited(err)
	if err != nil {
		// The list has it, and sends it again with the next edit.
		return nil, fmt.Errorf("watchpoint %d is in the list, but the debuggee was not told: %w", bp.ID, err)
	}
	return WatchpointAdded{Breakpoint: e.describe(ctx, bp)}, nil
}
