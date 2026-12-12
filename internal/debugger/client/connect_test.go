package client_test

import (
	"context"
	"net"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// A client attaches to a real debuggee, by each form of address that the debuggee
// can be given, configures it, is told of the stop at the entry, and detaches, which
// lets the program run to its end.
func TestConnectAttaches(t *testing.T) {
	port := func(a net.Addr) string { return strconv.Itoa(a.(*net.TCPAddr).Port) }
	tests := []struct {
		name   string
		listen func(t *testing.T) string       // --debug-listen.
		addr   func(listening net.Addr) string // What the user types to reach it.
	}{
		{
			"tcp",
			func(*testing.T) string { return "127.0.0.1:0" },
			func(a net.Addr) string { return a.String() },
		},
		{
			"a bare port",
			func(*testing.T) string { return "127.0.0.1:0" },
			port,
		},
		{
			"localhost",
			func(*testing.T) string { return "127.0.0.1:0" },
			func(a net.Addr) string { return "localhost:" + port(a) },
		},
		{
			"unix",
			func(t *testing.T) string { return "unix:" + filepath.Join(dbgtest.ShortTempDir(t), "s") },
			func(a net.Addr) string { return "unix:" + a.String() },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			d := startDebuggee(t, listenOn(tt.listen(t)))
			c := d.connect(ctx, func(cfg *client.Config) {
				cfg.Addr = tt.addr(d.srv.Addr())
				cfg.StopOnEntry = true
			})

			require.NoError(t, c.Err())
			require.True(t, c.Capabilities().SupportsConfigurationDoneRequest)
			status, err := c.Status(ctx)
			require.NoError(t, err)
			require.Equal(t, dapwire.StateWaiting, status.State, "attached, and the program waits for the configuration to end")
			require.Equal(t, dapwire.ProtocolVersion, status.ProtocolVersion)
			require.Equal(t, "main.b3", status.Program)

			require.NoError(t, c.ConfigurationDone(ctx))
			stopped := awaitEvent[*dap.StoppedEvent](t, c)
			require.Equal(t, "entry", stopped.Body.Reason)

			require.NoError(t, c.Detach(ctx))
			require.ErrorIs(t, c.Err(), client.ErrClosed)
			require.NoError(t, d.sess.WaitExit(), "the debuggee resumed the program when the client detached")
			select {
			case <-c.Done():
			default:
				t.Fatal("Done is not closed after Detach")
			}
		})
	}
}

// A debuggee that is busy with another client is tried again after a random wait,
// until the slot is free, and the retries are bounded and can be turned off. The
// time is the bubble's: the waits cost nothing, and are measured exactly.
func TestBusyIsRetried(t *testing.T) {
	// retried counts the attempts that were made to connect.
	retried := func(d *debuggee, tweak func(*client.Config)) (client.Config, *atomic.Int32) {
		cfg := d.config()
		tweak(&cfg)
		var attempts atomic.Int32
		dial := cfg.Dial
		cfg.Dial = func(ctx context.Context) (net.Conn, error) {
			attempts.Add(1)
			return dial(ctx)
		}
		return cfg, &attempts
	}

	t.Run("until the slot is free", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx := t.Context()
			d := startDebuggee(t)
			first := d.connect(ctx)

			cfg, attempts := retried(d, func(cfg *client.Config) { cfg.BusyDelay = time.Second })
			start := time.Now()
			type result struct {
				conn *client.Conn
				err  error
			}
			res := make(chan result, 1)
			go func() {
				c, err := client.Connect(ctx, cfg)
				res <- result{c, err}
			}()

			synctest.Wait() // It was refused, and waits to try again.
			require.EqualValues(t, 1, attempts.Load())
			require.Empty(t, res, "connected while the slot was taken")

			require.NoError(t, first.Close())
			r := <-res // The clock moves to the retry, and the debuggee has let go of the slot.
			require.NoError(t, r.err)
			defer r.conn.Close()
			require.EqualValues(t, 2, attempts.Load())
			wait := time.Since(start)
			require.GreaterOrEqual(t, wait, time.Second/2, "the wait is between half of the delay and all of it")
			require.LessOrEqual(t, wait, time.Second)

			status, err := r.conn.Status(ctx)
			require.NoError(t, err)
			require.Equal(t, dapwire.StateWaiting, status.State)
		})
	})

	t.Run("up to the limit", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx := t.Context()
			d := startDebuggee(t)
			d.connect(ctx)

			cfg, attempts := retried(d, func(cfg *client.Config) {
				cfg.BusyRetries = 2
				cfg.BusyDelay = time.Second
			})
			start := time.Now()
			_, err := client.Connect(ctx, cfg)
			require.ErrorIs(t, err, client.ErrBusy)
			var reqErr *client.RequestError
			require.ErrorAs(t, err, &reqErr)
			require.Equal(t, "busy", reqErr.Message)
			require.EqualValues(t, 3, attempts.Load(), "the first attempt and two retries")
			wait := time.Since(start) // The first retry waits for up to 1 s, and the second for up to 2 s.
			require.GreaterOrEqual(t, wait, 1500*time.Millisecond)
			require.LessOrEqual(t, wait, 3*time.Second)

			// A negative number is no retry at all.
			cfg, attempts = retried(d, func(cfg *client.Config) { cfg.BusyRetries = -1 })
			_, err = client.Connect(ctx, cfg)
			require.ErrorIs(t, err, client.ErrBusy)
			require.EqualValues(t, 1, attempts.Load())

			// The context bounds the waits too.
			cfg, _ = retried(d, func(cfg *client.Config) { cfg.BusyDelay = time.Hour })
			timeoutCtx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			_, err = client.Connect(timeoutCtx, cfg)
			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.ErrorIs(t, err, client.ErrBusy, "the error says that the debuggee was busy")
		})
	})
}

// A debuggee that speaks another version of the protocol is refused with a typed error
// that says which, and the connection is closed without a disconnect: the debuggee is
// as it was. The real debuggee cannot speak another version, so this one is scripted,
// as far as the handshake goes.
func TestVersionMismatchIsReported(t *testing.T) {
	clientEnd, debuggeeEnd := net.Pipe()
	peer := newScriptedDebuggee(debuggeeEnd, dapwire.ProtocolVersion+1)

	_, err := client.Connect(t.Context(), client.Config{
		Dial:  func(context.Context) (net.Conn, error) { return clientEnd, nil },
		Token: testToken,
	})

	var verr *client.VersionError
	require.ErrorAs(t, err, &verr)
	require.Equal(t, dapwire.ProtocolVersion+1, verr.Debuggee)
	require.Equal(t, dapwire.ProtocolVersion, verr.Client)
	require.Equal(t, "9.9.9", verr.VMVersion)
	require.ErrorContains(t, err, "same bag3l")

	commands := peer.Wait() // The debuggee saw the end of the connection.
	require.Equal(t, []string{"initialize", "attach", "bag3l/status"}, commands, "no disconnect: the program was not touched")
}

// scriptedDebuggee follows the handshake of spec 13.1 and answers bag3l/status with
// the protocol version it was given, and records the commands it was sent. It stops
// when the connection ends.
type scriptedDebuggee struct {
	mu       sync.Mutex
	commands []string
	done     chan struct{}
}

func newScriptedDebuggee(nc net.Conn, version int) *scriptedDebuggee {
	p := &scriptedDebuggee{done: make(chan struct{})}
	wire := dapwire.NewConn(dapwire.Config{Transport: nc})
	go func() {
		defer close(p.done)
		defer nc.Close()
		for {
			msg, err := wire.Read(dapwire.MaxBody)
			if err != nil {
				return
			}
			req, ok := msg.(dap.RequestMessage)
			if !ok {
				return
			}
			p.mu.Lock()
			p.commands = append(p.commands, req.GetRequest().Command)
			p.mu.Unlock()

			switch r := msg.(type) {
			case *dap.InitializeRequest:
				_, err = wire.Send(&dap.InitializeResponse{Response: dapwire.ResponseTo(r)})
			case *dap.AttachRequest:
				_, err = wire.Send(&dap.AttachResponse{Response: dapwire.ResponseTo(r)})
				if err == nil {
					_, err = wire.Send(&dap.InitializedEvent{Event: dapwire.EventHeader("initialized")})
				}
			case *dapwire.StatusRequest:
				_, err = wire.Send(&dapwire.StatusResponse{
					Response: dapwire.ResponseTo(r),
					Body: dapwire.StatusBody{
						State:           dapwire.StateWaiting,
						Args:            []string{},
						VMVersion:       "9.9.9",
						ProtocolVersion: version,
					},
				})
			}
			if err != nil {
				return
			}
		}
	}()
	return p
}

// Wait waits for the connection to end, and returns the commands that came.
func (p *scriptedDebuggee) Wait() []string {
	<-p.done
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.commands...)
}
