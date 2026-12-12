package dapserver

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"syscall"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
)

const (
	// preAuthTimeout is how long a peer has, in all, to complete initialize and
	// attach: one absolute deadline for the whole phase (spec 5). It is absolute so
	// that a peer that sends a byte a second, and so is never idle, is closed all the
	// same. The same budget bounds the writes of that phase, so that a peer that does
	// not read cannot hold the server in its own reply, and a refused connection.
	preAuthTimeout = 10 * time.Second

	// failedAttemptPause is how long the server waits before it accepts again after a
	// failed authentication attempt (spec 5).
	failedAttemptPause = time.Second

	// attachedWriteTimeout is how long a write to an attached client may take. A client
	// that stops reading is cut off after it, which is what keeps the writer of its
	// events and the handlers from waiting for it for ever.
	attachedWriteTimeout = 30 * time.Second

	// maxPendingRequests bounds the requests that wait for the worker while a slow
	// handler runs. A client that sends more has its connection closed.
	maxPendingRequests = 1024
)

var (
	errAuthFailed = errors.New("authentication failed")
	errTooMany    = errors.New("too many pending requests")
)

// clientConn is one accepted connection, from the accept to the end: the state
// machine of spec 5 and 13.1 for one peer.
//
//	pre-auth ──attach/launch with the token──► attached ──► closed
//	    │                                         │
//	    └─ anything else ──► closed               └─ configurationDone: configured
//
// Its goroutine (Serve) reads the connection, and, once attached, hands the
// requests to a worker goroutine, which handles them in order, except for the ones
// registered Immediate and for disconnect and terminate, which the goroutine that
// reads handles itself. An attached client has a third goroutine, the writer of its
// events (see outbox).
type clientConn struct {
	hub    *hub
	nc     net.Conn
	wire   *dapwire.Conn
	remote string

	closeOnce  sync.Once
	configOnce sync.Once

	mu          sync.Mutex // Guards the fields below.
	outbox      *outbox
	terminating bool // The client asked for the program to end: close after `terminated`.
	closeAfter  bool // End the session after the response being written.
	queue       []func()
	wake        chan struct{}

	// Set before the worker starts and not changed.
	ctx        context.Context
	cancel     context.CancelFunc
	workerDone chan struct{} // Closed when the worker has ended, or if it was never started.
}

func newClientConn(h *hub, nc net.Conn) *clientConn {
	return &clientConn{
		hub:    h,
		nc:     nc,
		wire:   dapwire.NewConn(dapwire.Config{Transport: nc, Codec: h.Codec()}),
		remote: peerName(nc.RemoteAddr()),
		wake:   make(chan struct{}, 1),
	}
}

// CloseTransport closes the connection. It can be called from any goroutine, any
// number of times, and unblocks every read and write on it.
func (c *clientConn) CloseTransport() {
	c.closeOnce.Do(func() { _ = c.nc.Close() })
}

// Serve is the goroutine of the connection. role says whether it holds the one
// client slot.
func (c *clientConn) Serve(role connRole) {
	defer c.hub.Retire(c, role)
	defer c.CloseTransport()

	if role == roleRefuse {
		c.refuse()
		return
	}
	attach, err := c.authenticate()
	if err != nil {
		if errors.Is(err, errAuthFailed) {
			c.failedAttempt()
			return
		}
		c.hub.Release(c)
		return
	}
	c.runSession(attach)
}

// failedAttempt is what a failed authentication does after the error response
// has been sent: log the peer, close the connection, and make the server wait
// before it accepts again. The slot is given up first, and the pause started in
// the same step, so no connection can be admitted between the two.
func (c *clientConn) failedAttempt() {
	c.hub.Stderrf("bag3l: debugger: authentication failed from %s", c.remote)
	end := c.hub.BeginPenalty(c)
	c.CloseTransport()
	c.hub.Sleep(failedAttemptPause)
	end()
}

// fail closes the connection because of err: the goroutine that reads sees the
// error and ends the session. It is logged unless it only says that the peer is
// gone, which is an ordinary end for a connection and not a fault of the server.
func (c *clientConn) fail(err error) {
	if !connectionGone(err) {
		c.hub.Logf("dapserver: closing the connection of %s: %v", c.remote, err)
	}
	c.CloseTransport()
}

// connectionGone reports whether err says that the other end of the connection,
// or this end, is closed. ENOTCONN is what macOS answers a write to a Unix socket
// whose peer has closed, where Linux answers EPIPE.
func connectionGone(err error) bool {
	return errors.Is(err, net.ErrClosed) ||
		errors.Is(err, io.ErrClosedPipe) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ENOTCONN)
}

// currentOutbox returns the outbox of the attached client, or nil.
func (c *clientConn) currentOutbox() *outbox {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.outbox
}

func (c *clientConn) setOutbox(ob *outbox) {
	c.mu.Lock()
	c.outbox = ob
	c.mu.Unlock()
}

// MarkTerminating records that the client asked for the program to end: the
// connection is closed once `terminated` has been sent.
func (c *clientConn) MarkTerminating() {
	c.mu.Lock()
	c.terminating = true
	c.mu.Unlock()
}

func (c *clientConn) isTerminating() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.terminating
}

// Forward sends an event of the engine to the client, in the form DAP has for it.
// It is called from the engine's event goroutine, and only queues the event.
func (c *clientConn) Forward(ev debugger.Event) {
	msg, ok := translateEvent(ev)
	if !ok {
		return
	}
	ob := c.currentOutbox()
	if ob == nil {
		return
	}
	var after func()
	_, isTerminated := ev.(debugger.Terminated)
	if isTerminated {
		// The session is over once the client has been told. If it asked for the
		// program to end, there is nothing left to talk about: close.
		after = func() {
			if c.isTerminating() {
				c.CloseTransport()
			}
		}
	}
	ob.Event(msg, after)
}
