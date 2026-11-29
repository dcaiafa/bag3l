package client_test

import (
	"context"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// lostSession makes a session whose program has stopped at its entry, with a breakpoint set, and
// cuts its connection, as a network that fails does. It returns the session, its subscription
// and the breakpoint, once the session has told that it is disconnected.
func lostSession(t *testing.T, d *debuggee) (*client.Session, *client.Subscription, client.Breakpoint) {
	t.Helper()
	ctx := t.Context()
	var cut func()
	s, sub := d.session(ctx, func(cfg *client.Config) {
		cfg.StopOnEntry = true
		dial := cfg.Dial
		cfg.Dial = func(ctx context.Context) (net.Conn, error) {
			nc, err := dial(ctx)
			cut = func() { _ = nc.Close() }
			return nc, err
		}
	})
	bp, err := s.AddSourceBreakpoint(ctx, dbgtest.MainFile, lineOf(t, program, "var sum = a + b"), 0)
	require.NoError(t, err)
	require.NoError(t, s.Start(ctx))
	awaitNote[client.Stopped](t, sub)
	cut()
	awaitState(t, sub, client.StateDisconnected)
	return s, sub, bp
}

// reconnectConfig is the configuration of the connection that Reconnect makes: the debuggee lets go
// of the lost client when it finds out, which takes a moment, so a busy refusal is tried again.
func reconnectConfig(d *debuggee) client.Config {
	cfg := d.config()
	cfg.StopOnEntry = true
	cfg.BusyRetries = 1000
	cfg.BusyDelay = time.Millisecond
	return cfg
}

// Reconnect takes up a debuggee that kept its state when the connection was lost: the program is
// stopped again where it was, the breakpoint of the session is still set in it, and the program
// goes on to it.
func TestReconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		d := startDebuggee(t)
		s, sub, bp := lostSession(t, d)
		require.Equal(t, "main", s.Stack().Frames[0].Name, "what the last stop showed can be read until the new one comes")

		require.NoError(t, s.Reconnect(ctx, reconnectConfig(d)))
		require.Equal(t, "entry", awaitNote[client.Stopped](t, sub).Stop.Reason, "the debuggee is as it was")
		require.NoError(t, s.Continue(ctx))
		require.Equal(t, []int{bp.ID}, awaitNote[client.Stopped](t, sub).Stop.Breakpoints)
	})
}

// A connection that cannot be made leaves the session as it was, disconnected with its last state to
// be read, and the next try can succeed.
func TestReconnectThatFailsLeavesTheSessionAsItWas(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		d := startDebuggee(t)
		s, sub, _ := lostSession(t, d)

		wrong := reconnectConfig(d)
		wrong.Token = "not-the-token"
		require.ErrorIs(t, s.Reconnect(ctx, wrong), client.ErrAuthFailed)
		require.Equal(t, client.StateDisconnected, s.State().Kind)
		require.Equal(t, "main", s.Stack().Frames[0].Name)

		require.NoError(t, s.Reconnect(ctx, reconnectConfig(d)))
		require.Equal(t, "entry", awaitNote[client.Stopped](t, sub).Stop.Reason)
	})
}
