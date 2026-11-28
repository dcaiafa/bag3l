package client

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

const (
	// writeTimeout is how long a request has to be written. A debuggee that stops
	// reading fails the request, and the connection, instead of holding it for ever.
	writeTimeout = 30 * time.Second

	// maxQueuedEvents bounds the events that have arrived and that the consumer has
	// not taken yet, as the debuggee bounds what it queues for a client that does not
	// read. A consumer that lets that many pile up has the connection closed.
	maxQueuedEvents = 1 << 16
)

// errEventBacklog is the cause of the loss of a connection whose consumer of the
// events does not keep up.
var errEventBacklog = errors.New("the consumer of the events does not keep up")

// reply is what the goroutine that reads gives the request that was waiting.
type reply struct {
	resp dap.ResponseMessage
	err  error // The error of decoding the response, if it did not decode.
}

// Conn is a connection to a debuggee that has been authenticated and attached
// (spec 13.1). Create one with Connect. It is safe for concurrent use, and must be
// closed with Close (or Detach), which ends its goroutines. See the package
// documentation.
type Conn struct {
	wire *dapwire.Conn
	caps dap.Capabilities // Set by the handshake, before Connect returns.

	events chan dap.EventMessage // What Events returns. The pump closes it.
	stop   chan struct{}         // Closed by Close: the consumer is gone.
	done   chan struct{}         // Closed when the connection has ended.
	wake   chan struct{}         // Tells the pump that the queue changed. Capacity 1.

	initialized     chan struct{} // Closed when the debuggee sends initialized.
	initializedOnce sync.Once
	stopOnce        sync.Once

	wg sync.WaitGroup // The goroutine that reads and the pump.

	mu        sync.Mutex // Guards the fields below.
	pending   map[int]chan reply
	err       error // Why the connection ended. Nil while it is up.
	expected  bool  // The end is expected: Close or Detach was called, or the debuggee sent terminated.
	queue     []dap.EventMessage
	queueDone bool // The goroutine that reads has ended: nothing more is queued.
}

// newConn returns a Conn over nc, and starts its goroutines. It does not speak
// to the debuggee.
func newConn(nc net.Conn) *Conn {
	c := &Conn{
		wire:        dapwire.NewConn(dapwire.Config{Transport: nc}),
		events:      make(chan dap.EventMessage),
		stop:        make(chan struct{}),
		done:        make(chan struct{}),
		wake:        make(chan struct{}, 1),
		initialized: make(chan struct{}),
		pending:     make(map[int]chan reply),
	}
	c.wire.SetWriteTimeout(writeTimeout)
	c.wg.Go(c.readLoop)
	c.wg.Go(c.pump)
	return c
}

// Capabilities returns what the debuggee said it supports in the response to
// initialize (spec 13.2).
func (c *Conn) Capabilities() dap.Capabilities { return c.caps }

// Done is closed when the connection has ended, whatever the reason: Close or Detach
// was called, or the connection was lost. It is how a consumer is told of a loss at
// once. Events that arrived before the end are still delivered: see Events.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Err returns nil while the connection is up. When it has ended it returns why:
// ErrClosed if the end was expected, and otherwise an error that wraps
// ErrConnectionLost and the cause (the debuggee closed the connection, a read or a
// write failed, the debuggee sent what the protocol does not allow). An end is
// expected if this client closed the connection (Close, Detach), or if the debuggee
// had sent terminated, the end of the session, which it follows with the close of the
// connection after a Terminate and when the process ends. Err does not change once
// it is not nil.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Close ends the connection, if it is up, without telling the debuggee (Detach
// does), and waits for the goroutines of the Conn to end. The debuggee takes it for
// a lost connection: it keeps its state, which is what a debugger that is closed in
// a hurry wants. Requests that are waiting fail with ErrClosed, and the events that
// were not taken yet are dropped. It is safe to call more than once, and from any
// goroutine, and it always has to be called. It always returns nil: the error is
// there so that a Conn is an io.Closer.
func (c *Conn) Close() error {
	c.expectEnd()
	c.end(nil)
	c.stopOnce.Do(func() { close(c.stop) })
	c.wg.Wait()
	return nil
}

// expectEnd records that the end of the connection, which is near, is not a loss: it
// is the client's doing, or the debuggee has said that the session is over.
func (c *Conn) expectEnd() {
	c.mu.Lock()
	c.expected = true
	c.mu.Unlock()
}

// end ends the connection, for cause, once: it records the error that everything
// that is waiting gets, closes the transport (which makes the goroutine that reads
// return) and says so on Done. An end that is expected is not a loss.
func (c *Conn) end(cause error) {
	c.mu.Lock()
	if c.err != nil {
		c.mu.Unlock()
		return
	}
	if c.expected {
		c.err = ErrClosed
	} else {
		c.err = fmt.Errorf("%w: %w", ErrConnectionLost, cause)
	}
	close(c.done)
	c.mu.Unlock()
	_ = c.wire.Close()
}

// Call sends req and waits for the response. It returns when the response arrives,
// when ctx is done (with its error) or when the connection ends (with Err): a
// request that ctx cancels returns at once, and the response to it, if it comes,
// is dropped when it does, so the connection goes on as it was. The debuggee is
// not told: a request that was cancelled may still be carried out.
//
// An error response of the debuggee is returned as a *RequestError, and no
// response. The typed methods are Call for each request that the debuggee handles;
// a request of another kind needs this one. A request that cannot be written within
// 30 seconds, because the debuggee does not read, ends the connection.
func (c *Conn) Call(ctx context.Context, req dap.RequestMessage) (dap.ResponseMessage, error) {
	err := ctx.Err()
	if err != nil {
		return nil, err
	}
	err = c.Err()
	if err != nil {
		return nil, err
	}

	command := req.GetRequest().Command
	ch := make(chan reply, 1)
	seq := 0
	err = c.wire.SendRequest(req, func(s int) {
		seq = s
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.err == nil {
			c.pending[s] = ch
		}
	})
	if err != nil {
		if seq == 0 {
			// Nothing was written: the request does not encode, or it is too large.
			return nil, fmt.Errorf("client: sending %s: %w", command, err)
		}
		// A write that fails leaves a frame half written: the stream is no good.
		c.forget(seq)
		c.end(err)
		return nil, c.Err()
	}
	defer c.forget(seq)

	select {
	case r := <-ch:
		return answer(command, r)
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.done:
		// A response that came before the end is in ch already: the goroutine that
		// reads gives it out before it finds the end of the stream.
		select {
		case r := <-ch:
			return answer(command, r)
		default:
			return nil, c.Err()
		}
	}
}

// answer returns what a request is to return for the reply that came.
func answer(command string, r reply) (dap.ResponseMessage, error) {
	if r.err != nil {
		return nil, fmt.Errorf("client: decoding the response to %s: %w", command, r.err)
	}
	errResp, isError := r.resp.(*dap.ErrorResponse)
	if isError {
		return nil, requestErrorOf(command, errResp)
	}
	return r.resp, nil
}

// forget drops the request that is waiting for a response with sequence number seq.
func (c *Conn) forget(seq int) {
	c.mu.Lock()
	delete(c.pending, seq)
	c.mu.Unlock()
}

// callAs is Call with the type of the response checked, as the codec decodes the
// response to a command into one type.
func callAs[T dap.ResponseMessage](ctx context.Context, c *Conn, req dap.RequestMessage) (T, error) {
	var zero T
	resp, err := c.Call(ctx, req)
	if err != nil {
		return zero, err
	}
	got, ok := resp.(T)
	if !ok {
		return zero, fmt.Errorf("client: the response to %s is a %T, and a %T was expected",
			req.GetRequest().Command, resp, zero)
	}
	return got, nil
}

// readLoop is the goroutine that reads the connection: it hands each response to the
// request that is waiting for it, and each event to the queue that the pump takes
// from, in the order they arrive, and it never waits for a request or for the
// consumer. It ends when the stream does.
func (c *Conn) readLoop() {
	defer c.finishEvents()
	for {
		msg, err := c.wire.Read(dapwire.MaxBody)
		if msg == nil {
			var fieldErr *dap.DecodeProtocolMessageFieldError
			if errors.As(err, &fieldErr) && fieldErr.SubType == "Event" {
				continue // An event that this client does not know is not for it.
			}
			// A frame that cannot be framed or decoded: the stream is not the protocol.
			c.end(err)
			return
		}

		switch m := msg.(type) {
		case dap.ResponseMessage:
			c.deliver(m, err)
		case dap.EventMessage:
			if err != nil {
				continue // A partly decoded event is not one.
			}
			c.handleEvent(m)
		default:
			c.end(fmt.Errorf("unexpected %T from the debuggee", msg))
			return
		}
	}
}

// deliver gives a response to the request that is waiting for it. A response that
// nobody waits for, because the request was cancelled, is dropped.
func (c *Conn) deliver(resp dap.ResponseMessage, decodeErr error) {
	seq := resp.GetResponse().RequestSeq
	c.mu.Lock()
	ch, waiting := c.pending[seq]
	delete(c.pending, seq)
	c.mu.Unlock()
	if waiting {
		ch <- reply{resp: resp, err: decodeErr} // Never blocks: one response, a buffer of one.
	}
}

// handleEvent queues an event for the consumer, except initialized, which is the
// end of the handshake and is Connect's. terminated is the end of the session: the
// debuggee closes the connection after it, or when its process ends, which is not a
// loss.
func (c *Conn) handleEvent(ev dap.EventMessage) {
	switch ev.(type) {
	case *dap.InitializedEvent:
		c.initializedOnce.Do(func() { close(c.initialized) })
		return
	case *dap.TerminatedEvent:
		c.expectEnd()
	}

	c.mu.Lock()
	if len(c.queue) >= maxQueuedEvents {
		c.mu.Unlock()
		c.end(errEventBacklog)
		return
	}
	c.queue = append(c.queue, ev)
	c.mu.Unlock()
	c.wakePump()
}

// finishEvents says that no event will be queued any more, which lets the pump end
// once it has delivered the ones that are.
func (c *Conn) finishEvents() {
	c.mu.Lock()
	c.queueDone = true
	c.mu.Unlock()
	c.wakePump()
}

func (c *Conn) wakePump() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}
