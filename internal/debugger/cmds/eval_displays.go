package cmds

import (
	"context"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/google/go-dap"
)

// Displays evaluates the display expressions (the display command) in the selected frame,
// in the watch context, for a front end to show at a stop (spec 17: after the stop
// itself), and returns them with their numbers, in the order that they were added. An
// expression that fails does not fail the rest: it is a Display with the reason in place
// of the value. What is not the expression's doing does: the program is not stopped, or
// ran meanwhile (client.ErrStale), or the connection is gone.
//
// The values are read in one query of the session, as those of print are, so that they
// are those of the stop or none. There are no display expressions, and nothing is
// asked of the debuggee, in which case the list is empty, and there need be no stop.
func (e *Executor) Displays(ctx context.Context) ([]Display, error) {
	watches := e.sess.Watches()
	if len(watches) == 0 {
		return nil, nil
	}
	frameID, err := e.evalFrame()
	if err != nil {
		return nil, failure("display", err)
	}
	list, err := e.evaluateDisplays(ctx, frameID, watches)
	if err != nil {
		return nil, failure("display", err)
	}
	return list, nil
}

// evaluateDisplays evaluates watch expressions in one query of the session.
func (e *Executor) evaluateDisplays(ctx context.Context, frameID int, watches []client.Watch) ([]Display, error) {
	list := make([]Display, 0, len(watches))
	err := e.sess.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
		for _, w := range watches {
			body, err := request(ctx, conn, func(ctx context.Context) (dap.EvaluateResponseBody, error) {
				return conn.Evaluate(ctx, dap.EvaluateArguments{Expression: w.Expr, FrameId: frameID, Context: contextWatch})
			})
			shown, err := displayOf(w, body, err)
			if err != nil {
				return err
			}
			list = append(list, shown)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}

// displayOf makes the Display of the answer to the evaluation of a watch expression:
// its value, or if the expression failed the first line of the text of the failure, which
// is one line of a display. A failure that is not of the expression is returned.
func displayOf(w client.Watch, body dap.EvaluateResponseBody, err error) (Display, error) {
	shown := Display{ID: w.ID, Expr: w.Expr}
	failed := expressionFailure(err)
	switch {
	case err == nil:
		shown.Value, shown.Type = body.Result, body.Type
	case failed != nil:
		shown.Error, _, _ = strings.Cut(failureText(failed), "\n")
	default:
		return Display{}, inStop(err)
	}
	return shown, nil
}
