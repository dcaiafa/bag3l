package dapserver_test

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// requireBusy checks that a connection that was refused got the error response of
// spec 5, addressed to the request it sent, and was closed.
func requireBusy(t *testing.T, c *daptest.Client, seq int, command string) {
	t.Helper()
	resp := c.NextResponse()
	errResp, ok := resp.(*dap.ErrorResponse)
	require.True(t, ok, "%T", resp)
	require.Equal(t, seq, errResp.RequestSeq)
	require.Equal(t, command, errResp.Command)
	require.False(t, errResp.Success)
	require.Equal(t, "busy", errResp.Message)
	require.Equal(t, dapwire.ErrIDBusy, errResp.Body.Error.Id)
	require.Contains(t, errResp.Body.Error.Format, "another debugger client")
	require.Error(t, c.ExpectClosed())
}

// A second connection while a client is attached is refused with a DAP error
// response that is addressed to its first request, and closed. The client that is
// attached is not disturbed, and the engine is not touched.
func TestSecondClientIsRefused(t *testing.T) {
	requests := []struct {
		name string
		send func(c *daptest.Client) (seq int, command string)
	}{
		{"initialize", func(c *daptest.Client) (int, string) { return c.Send(daptest.Request("initialize")), "initialize" }},
		{"attach with the right token", func(c *daptest.Client) (int, string) {
			return c.Send(attachRequest(testToken, false)), "attach"
		}},
		{"attach with a wrong token", func(c *daptest.Client) (int, string) {
			return c.Send(attachRequest("wrong", false)), "attach"
		}},
		{"a request of any kind", func(c *daptest.Client) (int, string) { return c.Send(daptest.Request("threads")), "threads" }},
		{"a custom request", func(c *daptest.Client) (int, string) { return c.Send(daptest.Request("bag3l/status")), "bag3l/status" }},
		{"a command nobody knows", func(c *daptest.Client) (int, string) { return c.Send(daptest.Request("nope")), "nope" }},
	}
	for _, tt := range requests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				engine := newFakeEngine(debugger.StateWaiting)
				h := startServer(t, withEngine(engine))
				first := h.dial()
				first.Connect(dapwire.AttachArguments{Token: testToken})

				second := h.dial()
				seq, command := tt.send(second)
				requireBusy(t, second, seq, command)

				// A refused connection is not a failed attempt: no log, no pause.
				require.Len(t, h.stderr.Lines(), 1, "only the startup line")
				start := time.Now()

				// The first client is not disturbed.
				require.Equal(t, dapwire.StateWaiting, first.Status().State)
				first.ConfigurationDone()
				require.Equal(t, []string{"Start"}, engine.Calls())
				third := h.dial()
				seq, command = tt.send(third)
				requireBusy(t, third, seq, command)
				require.Zero(t, time.Since(start), "a refusal does not start the pause of a failed attempt")
			})
		})
	}
}

// A connection that says nothing is closed in silence when the pre-auth deadline
// is over, and so is one that sends something that cannot be answered.
func TestSecondClientThatCannotBeAnsweredIsClosedInSilence(t *testing.T) {
	t.Run("sends nothing", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := startServer(t)
			first := h.dial()
			first.Connect(dapwire.AttachArguments{Token: testToken})
			before := len(h.tr.Summary())

			second := h.dial()
			second.SetTimeout(time.Minute)
			start := time.Now()
			require.Error(t, second.ExpectClosed())
			require.Equal(t, 10*time.Second, time.Since(start))
			require.Len(t, h.tr.Summary(), before, "the server sent something to a peer that said nothing")
			require.Equal(t, dapwire.StateWaiting, first.Status().State)
		})
	})

	garbage := map[string]string{
		"an HTTP request": "GET / HTTP/1.1\r\n\r\n",
		"malformed JSON":  frameOf(`{`),
		"a response":      frameOf(`{"seq":1,"type":"response","request_seq":1,"success":true,"command":"x"}`),
		"over the limit":  "Content-Length: 70000\r\n\r\n",
		"a bare header":   "Content-Length: 5\r\n",
	}
	for name, send := range garbage {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := startServer(t)
				first := h.dial()
				first.Connect(dapwire.AttachArguments{Token: testToken})
				before := len(h.tr.Summary())

				second := h.dial()
				second.SetTimeout(time.Minute)
				var wg sync.WaitGroup
				wg.Go(func() { _ = second.SendRaw([]byte(send)) })
				require.Error(t, second.ExpectClosed())
				second.Close()
				wg.Wait()
				require.Len(t, h.tr.Summary(), before)
				require.Equal(t, dapwire.StateWaiting, first.Status().State)
			})
		})
	}
}

// A connection that arrives while another is still in pre-auth is refused too:
// there is one slot, for the connection that authenticates and the client that is
// attached. The one in pre-auth is not disturbed, and can attach.
func TestSecondClientIsRefusedWhileTheFirstAuthenticates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		first := h.dial()
		first.Initialize() // In pre-auth: initialized, and not attached.

		second := h.dial()
		seq := second.Send(daptest.Request("initialize"))
		requireBusy(t, second, seq, "initialize")

		first.Attach(dapwire.AttachArguments{Token: testToken})
		require.Equal(t, dapwire.StateWaiting, first.Status().State)
	})
}

// A refused peer never gets as far as the token: it learns nothing about it, and a
// peer that tries a token on a refused connection is not a failed attempt.
func TestRefusedPeerCannotTryTokens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		first := h.dial()
		first.Connect(dapwire.AttachArguments{Token: testToken})

		for _, token := range []string{"wrong", testToken, ""} {
			second := h.dial()
			seq := second.Send(attachRequest(token, false))
			requireBusy(t, second, seq, "attach")
		}
		require.Len(t, h.stderr.Lines(), 1, "no failed attempt is logged")
		require.Equal(t, dapwire.StateWaiting, first.Status().State)
	})
}

// Only a few connections are refused at once: more are closed without being read.
func TestRefusalsAreBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		first := h.dial()
		first.Connect(dapwire.AttachArguments{Token: testToken})

		// Eight silent connections fill the refusals.
		var silent []*daptest.Client
		for range 8 {
			silent = append(silent, h.dial())
		}
		synctest.Wait()

		// The ninth is closed at once, unread: its request is never read, and it ends.
		ninth := h.dial()
		ninth.SetTimeout(time.Minute)
		var wg sync.WaitGroup
		wg.Go(func() { _ = ninth.SendRaw([]byte(requestFrame(1, "initialize", initializeArguments))) })
		start := time.Now()
		require.Error(t, ninth.ExpectClosed())
		require.Zero(t, time.Since(start))
		ninth.Close()
		wg.Wait()

		// Those eight are still waiting to be refused, and are at the deadline.
		for _, c := range silent {
			c.SetTimeout(time.Minute)
			require.Error(t, c.ExpectClosed())
		}
		require.Equal(t, 10*time.Second, time.Since(start))

		// The slots are free again.
		again := h.dial()
		seq := again.Send(daptest.Request("initialize"))
		requireBusy(t, again, seq, "initialize")
		require.Equal(t, dapwire.StateWaiting, first.Status().State)
	})
}

// A client attaches again after it disconnected, as many times as it likes, even
// when it does so the instant it has the response.
func TestReattachAfterDisconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := newFakeEngine(debugger.StateRunning)
		h := startServer(t, withEngine(engine))
		for i := range 20 {
			c := h.dial()
			c.Connect(dapwire.AttachArguments{Token: testToken})
			c.ConfigurationDone()
			require.Equal(t, dapwire.StateRunning, c.Status().State, "session %d", i)
			resp := c.Disconnect(false)
			require.IsType(t, &dap.DisconnectResponse{}, resp)
			// No wait for the connection to close: the next client comes at once.
		}
		require.Equal(t, 20, countCalls(engine.Calls(), "Continue"))
	})
}

// A client that disappears is a lost connection: nothing is resumed or removed, and
// the next client is accepted.
func TestConnectionLostLeavesTheProgramAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := newFakeEngine(debugger.StateStopped)
		engine.set(debugger.StateStopped, &debugger.StopInfo{Reason: debugger.StopPause, CoroutineID: 1})
		h := startServer(t, withEngine(engine))

		var events []string
		var mu sync.Mutex
		h.srv.OnDetach(func(*dapserver.Session) { mu.Lock(); events = append(events, "detach"); mu.Unlock() })
		h.srv.OnConnectionLost(func(*dapserver.Session) { mu.Lock(); events = append(events, "lost"); mu.Unlock() })

		for range 2 {
			c := h.dial()
			c.Connect(dapwire.AttachArguments{Token: testToken})
			c.Close()
			synctest.Wait()
		}
		require.Empty(t, engine.Calls(), "nothing was started, continued or terminated")
		mu.Lock()
		require.Equal(t, []string{"lost", "lost"}, events)
		mu.Unlock()

		again := h.dial()
		again.Connect(dapwire.AttachArguments{Token: testToken})
		require.Equal(t, dapwire.StateStopped, again.Status().State)
	})
}

func countCalls(calls []string, name string) int {
	n := 0
	for _, c := range calls {
		if c == name {
			n++
		}
	}
	return n
}

// The refusal is the same whichever way the first client holds the slot, and goes
// away when it does: the slot is free as soon as the first client has the response
// to its disconnect.
func TestSlotIsFreeWhenTheDisconnectIsAnswered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		first := h.dial()
		first.Connect(dapwire.AttachArguments{Token: testToken})
		first.Disconnect(false)

		// The first has its response. Nothing has waited for its connection to close.
		second := h.dial()
		second.Connect(dapwire.AttachArguments{Token: testToken})
		require.Equal(t, dapwire.StateWaiting, second.Status().State)
		require.Error(t, first.ExpectClosed())
	})
}

// Clients come and go, some saying goodbye and some not, and every one is accepted.
func TestManyClientsInARow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		const clients = 30
		for i := range clients {
			c := h.dial()
			c.Connect(dapwire.AttachArguments{Token: testToken})
			if i%2 == 0 {
				c.Disconnect(false)
			} else {
				c.Close()
				synctest.Wait()
			}
		}
		attaches := 0
		for _, word := range h.tr.Summary() {
			if word == "response:attach" {
				attaches++
			}
		}
		require.Equal(t, clients, attaches)
	})
}
