package client_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// slowRequest is a request that the debuggee takes long to answer, which a test needs
// to have a request waiting. The debuggee has none, so the test gives it a handler
// for one that it will never have, readMemory (spec 13.2: it supports no reading of
// memory). The handler says when it has the request, and answers when the test
// releases it, or fails if the session ends first.
type slowRequest struct {
	t       *testing.T
	entered chan struct{}
	release chan struct{}
}

func newSlowRequest(t *testing.T) *slowRequest {
	return &slowRequest{t: t, entered: make(chan struct{}, 1), release: make(chan struct{})}
}

// option registers the handler on the debuggee. The handler does not hold the events
// of the debuggee, which go out while it runs.
func (s *slowRequest) option() debuggeeOption {
	return withHandlers(func(srv *dapserver.Server) {
		err := dapserver.Register(srv, "readMemory",
			func(rc *dapserver.RequestContext, req *dap.ReadMemoryRequest) (*dap.ReadMemoryResponse, error) {
				s.entered <- struct{}{}
				select {
				case <-s.release:
					return &dap.ReadMemoryResponse{Body: dap.ReadMemoryResponseBody{Address: "0x0"}}, nil
				case <-rc.Context().Done():
					return nil, rc.Context().Err()
				}
			},
			dapserver.DoNotHoldEvents())
		require.NoError(s.t, err)
	})
}

// start makes the request, on a goroutine, and returns when the debuggee has it. The
// channel gets what the request returns.
func (s *slowRequest) start(ctx context.Context, c *client.Conn) <-chan error {
	errc := make(chan error, 1)
	go func() {
		_, err := c.Call(ctx, &dap.ReadMemoryRequest{
			Request:   dapwire.RequestHeader("readMemory"),
			Arguments: dap.ReadMemoryArguments{MemoryReference: "0x0", Count: 1},
		})
		errc <- err
	}()
	receive(s.t, s.entered)
	return errc
}

// A request that its context cancels returns at once, while the debuggee has not
// answered it, and the connection goes on: the response that comes late is dropped,
// and the request that follows gets its own.
func TestCancelledRequestReturns(t *testing.T) {
	slow := newSlowRequest(t)
	d := startDebuggee(t, slow.option())
	ctx := t.Context()
	c := d.connect(ctx)

	// A context that is done before the request is made, sends nothing.
	done, cancelDone := context.WithCancel(ctx)
	cancelDone()
	_, err := c.Status(done)
	require.ErrorIs(t, err, context.Canceled)

	callCtx, cancel := context.WithCancel(ctx)
	errc := slow.start(callCtx, c)
	cancel()
	require.ErrorIs(t, receive(t, errc), context.Canceled, "it returned while the handler of the debuggee has not")
	require.NoError(t, c.Err(), "the connection is as it was")

	// The debuggee answers in the order it read the requests: when the handler is
	// released, the response that nobody waits for any more comes first, and then this
	// one's.
	type result struct {
		status dapwire.StatusBody
		err    error
	}
	results := make(chan result, 1)
	go func() {
		status, err := c.Status(ctx)
		results <- result{status, err}
	}()
	close(slow.release)
	res := receive(t, results)
	require.NoError(t, res.err)
	require.Equal(t, dapwire.StateWaiting, res.status.State)
	require.NoError(t, c.Err())
}

// A connection that ends when it was not expected to is lost: the request that was
// waiting, and the ones that come after it, fail with an error that says so, Done is
// closed, and the events that had arrived are still delivered. A connection that the
// client closes, and one that the debuggee closes after it has ended the session, are
// closed, and are not lost.
func TestConnectionLossIsReported(t *testing.T) {
	t.Run("the debuggee goes away", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx := t.Context()
			slow := newSlowRequest(t)
			d := startDebuggee(t, slow.option())
			c := d.connect(ctx, func(cfg *client.Config) { cfg.StopOnEntry = true })
			require.NoError(t, c.ConfigurationDone(ctx))
			synctest.Wait() // The stop at the entry was sent, and waits in the client for its consumer.
			waiting := slow.start(ctx, c)

			require.NoError(t, d.srv.Close())

			err := receive(t, waiting)
			require.ErrorIs(t, err, client.ErrConnectionLost)
			require.NotErrorIs(t, err, client.ErrClosed)
			receive(t, c.Done())
			require.ErrorIs(t, c.Err(), client.ErrConnectionLost)
			_, err = c.Status(ctx)
			require.ErrorIs(t, err, client.ErrConnectionLost, "a request after the loss fails the same way")

			var stopped bool
			for _, ev := range drainEvents(t, c) {
				_, ok := ev.(*dap.StoppedEvent)
				stopped = stopped || ok
			}
			require.True(t, stopped, "the event that came before the loss is delivered")
		})
	})

	t.Run("the debuggee ends the session", func(t *testing.T) {
		slow := newSlowRequest(t)
		d := startDebuggee(t, slow.option())
		ctx := t.Context()
		c := d.connect(ctx)
		waiting := slow.start(ctx, c)

		// terminate is answered at once, whatever the debuggee is doing: the program ends,
		// the debuggee says so, and closes the connection after it.
		require.NoError(t, c.Terminate(ctx))

		require.ErrorIs(t, receive(t, waiting), client.ErrClosed)
		receive(t, c.Done())
		require.ErrorIs(t, c.Err(), client.ErrClosed)
		require.NotErrorIs(t, c.Err(), client.ErrConnectionLost)
		var terminated bool
		for _, ev := range drainEvents(t, c) {
			_, ok := ev.(*dap.TerminatedEvent)
			terminated = terminated || ok
		}
		require.True(t, terminated)
	})

	t.Run("a close is not a loss", func(t *testing.T) {
		d := startDebuggee(t)
		ctx := t.Context()
		c := d.connect(ctx)

		require.NoError(t, c.Close())
		require.ErrorIs(t, c.Err(), client.ErrClosed)
		_, err := c.Status(ctx)
		require.ErrorIs(t, err, client.ErrClosed)
		require.Empty(t, drainEvents(t, c))
	})
}
