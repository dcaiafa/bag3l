package client

import (
	"context"
	"fmt"
)

// Reconnect connects to the debuggee again, after the connection to it was lost or was ended
// (Detach), and makes the new connection the session's: it is Connect with cfg, then Reattach,
// then Start. The debuggee keeps what it had when a connection is lost (spec 5), so it is as it
// was: a program that was stopped is stopped again, and one that ran goes on, as the events that
// follow the end of the configuration tell; the breakpoints that the session has are sent to it,
// and the ones that it was told of before and that the list has not any more are cleared (see
// Reattach). A debuggee that has not noticed that its client is gone refuses the connection as
// busy, which Connect retries a few times (Config.BusyRetries).
//
// If the connection cannot be made, or the sources of the new debuggee cannot be listed, the
// session is as it was, with its last state still to be read, and Reconnect can be tried again.
// If the breakpoints cannot all be sent, the session is attached and started all the same, and the
// error says which could not. cfg is what the first connection was made with: the address, the
// token, and whether the debuggee is to stop at its entry, if the program has not started.
func (s *Session) Reconnect(ctx context.Context, cfg Config) error {
	conn, err := Connect(ctx, cfg)
	if err != nil {
		return err
	}
	attachErr := s.Reattach(ctx, conn)
	if attachErr != nil && s.Conn() != conn {
		// The session did not take it: the sources could not be listed, or the session was
		// closed meanwhile. The connection is ours.
		_ = conn.Close()
		return fmt.Errorf("attaching the session to the debuggee again: %w", attachErr)
	}
	err = s.Start(ctx)
	if err != nil {
		return fmt.Errorf("starting the program after the connection was made again: %w", err)
	}
	if attachErr != nil {
		return fmt.Errorf("connected again, but %w", attachErr)
	}
	return nil
}
