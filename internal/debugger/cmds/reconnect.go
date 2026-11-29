package cmds

import (
	"context"
	"errors"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

// reconnectCommand runs reconnect, which is the command of attach mode that takes the session
// back to a debuggee that it has no connection to: one that was lost, or that detach ended. It
// connects with Config.Reconnect, which makes the new connection the session's and starts it; the
// state of the program is then what the debuggee tells, with the events that follow, and the
// command does not wait for them. It needs a session that is disconnected: a connection that is
// open is the debuggee's one slot, and a program that has exited has no debuggee to connect to.
func (e *Executor) reconnectCommand(ctx context.Context) (Result, error) {
	if e.reconnect == nil {
		return nil, ErrAttachOnly
	}
	st := e.sess.State()
	switch st.Kind {
	case client.StateDisconnected:
	case client.StateExited:
		return nil, &causeError{"the program has exited: there is no debuggee to connect to", client.ErrExited}
	default:
		return nil, errors.New("the connection to the debuggee is open")
	}
	err := e.reconnect(ctx)
	if err != nil {
		return nil, err
	}
	e.ClearView()
	return Reconnected{}, nil
}
