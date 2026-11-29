package cmds_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/stretchr/testify/require"
)

// awaitNote waits until the session tells of a change that is the one that want says, which
// it is told of by a subscription made before the change.
func awaitNote(t *testing.T, sub *client.Subscription, what string, want func(client.Notification) bool) {
	t.Helper()
	for {
		select {
		case n, ok := <-sub.C():
			require.True(t, ok, "the notifications ended before %s", what)
			if want(n) {
				return
			}
		case <-time.After(waitTimeout):
			t.Fatalf("no %s within %v", what, waitTimeout)
		}
	}
}

// awaitStopped waits until the session has fetched a stop.
func awaitStopped(t *testing.T, sub *client.Subscription) {
	t.Helper()
	awaitNote(t, sub, "stop", func(n client.Notification) bool {
		_, ok := n.(client.Stopped)
		return ok
	})
}

// awaitDisconnected waits until the session has no connection.
func awaitDisconnected(t *testing.T, sub *client.Subscription) {
	t.Helper()
	awaitNote(t, sub, "loss of the connection", func(n client.Notification) bool {
		change, ok := n.(client.StateChanged)
		return ok && change.State.Kind == client.StateDisconnected
	})
}

// reconnect is the command of attach mode that takes the session back to a debuggee that it
// lost: the program is stopped where it was, and the commands work again. It fails while the
// connection is open, which holds the one slot of the debuggee, and where nothing can connect
// again.
func TestReconnect(t *testing.T) {
	d := startDebuggee(t, program)
	ctx := t.Context()
	s := d.session(ctx, true)
	cfg := client.Config{
		Token:       testToken,
		StopOnEntry: true,
		Dial:        func(context.Context) (net.Conn, error) { return d.ln.Dial(), nil },
		BusyRetries: 1000, // The debuggee lets go of the lost client when it finds out.
		BusyDelay:   time.Millisecond,
	}
	ex, err := cmds.New(cmds.Config{Session: s, Reconnect: func(ctx context.Context) error { return s.Reconnect(ctx, cfg) }})
	require.NoError(t, err)
	sub := s.Subscribe()
	defer sub.Unsubscribe()
	require.NoError(t, s.Start(ctx))
	awaitStopped(t, sub)
	require.ErrorContains(t, fail(t, ex, "reconnect"), "the connection to the debuggee is open")

	require.NoError(t, s.Conn().Close())
	awaitDisconnected(t, sub)
	require.Equal(t, cmds.Reconnected{}, run[cmds.Reconnected](t, ex, "reconnect"))
	awaitStopped(t, sub)
	requireAt(t, run[cmds.Stop](t, ex, "pause"), "main", lineOf(t, program, "var base = 10"))

	// A program that has ended has no debuggee to connect to.
	d.sess.Unblock() // The coroutine that main started waits for it.
	require.Equal(t, cmds.Exited{ExitCode: 0}, run[cmds.Exited](t, ex, "continue"))
	require.ErrorIs(t, fail(t, ex, "reconnect"), client.ErrExited)
}

// Where the debugger cannot connect again, reconnect says that it is for attach mode: the
// debugger launched the debuggee, or it has no Reconnect.
func TestReconnectIsForAttachMode(t *testing.T) {
	d := startDebuggee(t, program)
	ex, _ := d.stoppedAtEntry(t.Context())
	require.ErrorIs(t, fail(t, ex, "reconnect"), cmds.ErrAttachOnly)
}

// A connection that cannot be made is the error of the command, and the session is as it was,
// so that the command can be run again.
func TestReconnectThatFails(t *testing.T) {
	d := startDebuggee(t, program)
	ctx := t.Context()
	s := d.session(ctx, true)
	failing := true
	ex, err := cmds.New(cmds.Config{Session: s, Reconnect: func(ctx context.Context) error {
		if failing {
			return net.ErrClosed
		}
		return s.Reconnect(ctx, client.Config{
			Token: testToken, BusyRetries: 1000, BusyDelay: time.Millisecond,
			Dial: func(context.Context) (net.Conn, error) { return d.ln.Dial(), nil },
		})
	}})
	require.NoError(t, err)
	sub := s.Subscribe()
	defer sub.Unsubscribe()
	require.NoError(t, s.Start(ctx))
	awaitStopped(t, sub)
	require.NoError(t, s.Conn().Close())
	awaitDisconnected(t, sub)

	require.ErrorIs(t, fail(t, ex, "reconnect"), net.ErrClosed)
	require.Equal(t, client.StateDisconnected, s.State().Kind)

	failing = false
	run[cmds.Reconnected](t, ex, "reconnect")
	awaitStopped(t, sub)
}
