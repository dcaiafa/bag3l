package dapserver_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// Nothing runs and nothing is open until it is asked for: not a goroutine before
// Start, and not a socket or a file when New fails.
func TestNothingRunsBeforeStart(t *testing.T) {
	// What earlier tests started has ended by now, or is about to.
	require.Eventually(t, func() bool { return daptest.Goroutines() == 0 }, 5*time.Second, time.Millisecond,
		"importing the package starts nothing")

	srv, err := dapserver.New(dapserver.Config{
		Engine: newFakeEngine(debugger.StateWaiting),
		Addr:   "127.0.0.1:0",
	})
	require.NoError(t, err)
	require.Zero(t, daptest.Goroutines(), "New starts no goroutine")

	require.NoError(t, srv.Start())
	// (The goroutine shows in a stack dump once it has run its first line.)
	require.Eventually(t, func() bool { return daptest.Goroutines() > 0 }, 5*time.Second, time.Millisecond,
		"Start starts the accept loop")

	require.NoError(t, srv.Close())
	require.Eventually(t, func() bool { return daptest.Goroutines() == 0 }, 5*time.Second, time.Millisecond)
}

func TestFailedNewStartsNothingAndOpensNothing(t *testing.T) {
	dir := dbgtest.ShortTempDir(t)
	sock := filepath.Join(dir, "dbg.sock")
	require.Eventually(t, func() bool { return daptest.Goroutines() == 0 }, 5*time.Second, time.Millisecond)

	tests := []dapserver.Config{
		{Engine: newFakeEngine(debugger.StateWaiting), Addr: "unix:" + sock, TokenFile: filepath.Join(dir, "missing")},
		{Engine: newFakeEngine(debugger.StateWaiting), Addr: "unix:" + sock, Events: attachedSink(t)},
		{Engine: newFakeEngine(debugger.StateWaiting), Addr: "unix:" + sock + "\x00"},
		{Addr: "unix:" + sock},
	}
	for i, cfg := range tests {
		_, err := dapserver.New(cfg)
		require.Error(t, err, "case %d", i)
	}
	require.Zero(t, daptest.Goroutines(), "a failed New started a goroutine")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, entries, "a failed New left a file behind")
}

// attachedSink returns a sink that a server is attached to already, so that the
// next server to use it fails.
func attachedSink(t *testing.T) *dapserver.EventSink {
	t.Helper()
	sink := dapserver.NewEventSink()
	require.NoError(t, sink.Attach(func(debugger.Event) {}))
	return sink
}

// Close ends everything that is going on, at once: the client that is attached with
// a handler that is blocked, a peer in pre-auth, refused connections, and the
// pause after a failed attempt. Nothing is left behind.
func TestCloseEndsEverything(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		started := make(chan struct{})
		cancelled := make(chan struct{})
		err := dapserver.Register(h.srv, "evaluate",
			func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
				close(started)
				<-rc.Context().Done()
				close(cancelled)
				return nil, rc.Context().Err()
			})
		require.NoError(t, err)

		attached := h.dial()
		attached.Connect(dapwire.AttachArguments{Token: testToken})
		attached.Send(&dap.EvaluateRequest{Request: dapwire.RequestHeader("evaluate")})
		<-started

		var silent []*daptest.Client
		for range 3 {
			silent = append(silent, h.dial()) // Refused, in the end.
		}
		synctest.Wait()

		require.NoError(t, h.srv.Close())
		<-cancelled
		require.Error(t, attached.ExpectClosed())
		for _, c := range silent {
			require.Error(t, c.ExpectClosed())
		}
	})
}

func TestCloseDuringTheFailedAttemptPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		a := h.dial()
		a.Initialize()
		a.Call(attachRequest("wrong", false))
		require.Error(t, a.ExpectClosed())

		// The server is in its pause, with a connection waiting. Its request is never
		// read: the connection is closed.
		b := h.dial()
		sent := make(chan struct{})
		go func() {
			defer close(sent)
			_, _ = b.Conn().Send(daptest.Request("initialize"))
		}()
		synctest.Wait()

		start := time.Now()
		require.NoError(t, h.srv.Close())
		require.Zero(t, time.Since(start), "Close does not wait for the pause")
		<-sent
	})
}

func TestCloseDuringPreAuth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		c := h.dial()
		c.Initialize() // In pre-auth, and idle.
		start := time.Now()
		require.NoError(t, h.srv.Close())
		require.Zero(t, time.Since(start))
		require.Error(t, c.ExpectClosed())
	})
}

// A client that does not read does not hold the engine's event goroutine, which only
// queues what it delivers. The write that blocks is its own writer's, and it cannot
// block for ever: it has a deadline, and Close ends it at once.
func TestClientThatDoesNotReadDoesNotHoldTheEventGoroutine(t *testing.T) {
	t.Run("the write deadline cuts it off", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			sink := dapserver.NewEventSink()
			h := startServer(t, withSink(sink), expectingLogs())
			lost := make(chan struct{})
			h.srv.OnConnectionLost(func(*dapserver.Session) { close(lost) })
			c := h.dial()
			c.Connect(dapwire.AttachArguments{Token: testToken})
			c.ConfigurationDone()
			synctest.Wait() // The server has finished with the request.

			// The client reads nothing. The event goroutine queues the event and goes on;
			// the writer blocks in the write, until the deadline.
			start := time.Now()
			deliver(sink, debugger.CoroutineStarted{ID: 1})()
			require.Zero(t, time.Since(start), "the event goroutine waited for the client")
			<-lost
			require.Equal(t, 30*time.Second, time.Since(start))
			require.NotEmpty(t, h.logs.Messages())
			require.Contains(t, h.logs.Messages()[0], "i/o timeout")

			// The listener goes on.
			again := h.dial()
			again.Connect(dapwire.AttachArguments{Token: testToken})
		})
	})

	t.Run("Close ends the write", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			sink := dapserver.NewEventSink()
			h := startServer(t, withSink(sink))
			c := h.dial()
			c.Connect(dapwire.AttachArguments{Token: testToken})
			c.ConfigurationDone()
			synctest.Wait() // The server has finished with the request.

			wait := deliver(sink, debugger.CoroutineStarted{ID: 1})
			synctest.Wait() // The writer is blocked in the write.
			start := time.Now()
			require.NoError(t, h.srv.Close())
			wait()
			require.Zero(t, time.Since(start))
		})
	})
}

// SendEvent only queues the event: it returns at once, however slow the client is,
// and the events are written, in the order they were sent, as the client reads.
func TestSendEventDoesNotWaitForAClientThatDoesNotRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		sessions := make(chan *dapserver.Session, 1)
		h.srv.OnAttach(func(s *dapserver.Session) { sessions <- s })
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		sess := <-sessions
		c.ConfigurationDone()
		synctest.Wait() // The server has finished with the request.

		// The client reads nothing, so the first write blocks. Both ways of sending go
		// through the one queue.
		const n = 50
		start := time.Now()
		for i := range n {
			ev := &dap.OutputEvent{
				Event: dapwire.EventHeader("output"),
				Body:  dap.OutputEventBody{Category: "stdout", Output: fmt.Sprint(i)},
			}
			if i%2 == 0 {
				sess.SendEvent(ev)
			} else {
				h.srv.SendEvent(ev)
			}
		}
		require.Zero(t, time.Since(start), "SendEvent waited for the client")

		for i := range n {
			out := daptest.ExpectEvent[*dap.OutputEvent](c)
			require.Equal(t, fmt.Sprint(i), out.Body.Output)
		}
	})
}

// A server that is closed cannot be started, and Close can be called while nothing is
// attached.
func TestSendEventWithNobodyAttached(t *testing.T) {
	h := startServer(t)
	// Nobody is attached: nothing happens, and nothing blocks.
	h.srv.SendEvent(&dap.OutputEvent{Event: dapwire.EventHeader("output"), Body: dap.OutputEventBody{Output: "x"}})

	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()
	c.Disconnect(false)
	require.Error(t, c.ExpectClosed())
	h.srv.SendEvent(&dap.OutputEvent{Event: dapwire.EventHeader("output"), Body: dap.OutputEventBody{Output: "y"}})

	for _, word := range h.tr.Summary() {
		require.NotEqual(t, "event:output", word)
	}
}

// A listener that the caller gives is the server's only if New succeeds: when it
// fails the listener is left open.
func TestNewThatFailsLeavesAGivenListenerOpen(t *testing.T) {
	ln := daptest.NewListener()
	_, err := dapserver.New(dapserver.Config{
		Engine:   newFakeEngine(debugger.StateWaiting),
		Listener: ln,
		Events:   attachedSink(t),
	})
	require.ErrorIs(t, err, dapserver.ErrSinkAttached)

	c := ln.Dial() // Still open: the dial is accepted by whoever listens.
	nc, acceptErr := ln.Accept()
	require.NoError(t, acceptErr)
	nc.Close()
	c.Close()
	require.NoError(t, ln.Close())
}
