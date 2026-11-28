package dapserver

import (
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// maxQueuedEvents bounds the events an outbox keeps waiting: while it holds them,
// and while the client does not read. A client that lets this many pile up is not
// keeping up with the program, and its connection is closed.
const maxQueuedEvents = 1 << 16

var errEventBacklog = errors.New("dapserver: the client does not keep up with the events")

// outbox sends the events of one client, and keeps them in order with respect to
// the responses, which the connection's goroutines write themselves.
//
// Sending an event only queues it, and never waits for the client. One goroutine
// per outbox, the writer, which newOutbox starts and Close ends, takes the events
// off the queue, in the order they were queued, and writes them. So the engine's
// event goroutine, the VM's and the handlers are never held up by a client that
// does not read: the writer is, until the deadline of its write closes the
// connection.
//
// The rule is: an event that comes while a request is being handled is sent after
// that request's response. A handler that resumes the program must not be
// overtaken by the stop it causes, and a client must see the response to
// configurationDone before the stopped event for the entry. The dispatcher takes
// a hold before it runs a handler and gives it back after the response has been
// written; the writer takes no event off the queue while a hold is taken, so the
// events that arrive meanwhile wait, and are written, in order, when the last hold
// goes. A client that has not finished configuring holds too, so that it sees no
// event before configurationDone has been answered. (An event that the writer has
// taken off the queue already when a hold is taken is on its way, and is not
// stopped: the hold orders what arrives after it.)
//
// The lock guards the queue and the holds, and is never held while a frame is
// written: the writer takes it to take an event, lets go of it, and then writes.
type outbox struct {
	wire *dapwire.Conn
	fail func(error)
	done chan struct{} // Closed when the writer has ended.

	// terminatedSent says that the writer has written a terminated event.
	terminatedSent atomic.Bool

	mu     sync.Mutex
	ready  *sync.Cond // On mu: the writer waits on it for an event it may write, or for Close.
	holds  int
	queue  []queuedEvent
	closed bool
}

// queuedEvent is an entry of the queue: an event to write, and what to do when it
// has been written. msg is nil for an entry that is only a point in the order: see
// After.
type queuedEvent struct {
	msg   dap.EventMessage
	after func()
}

// newOutbox returns an outbox that writes to wire, with holds holds taken, and
// starts its writer. fail is called, without the lock held, when a write fails or
// the backlog is too big: it closes the connection. Close ends the writer, and Wait
// waits for it to end.
func newOutbox(wire *dapwire.Conn, fail func(error), holds int) *outbox {
	o := &outbox{wire: wire, fail: fail, done: make(chan struct{}), holds: holds}
	o.ready = sync.NewCond(&o.mu)
	go o.run()
	return o
}

// Hold makes the events wait until Release.
func (o *outbox) Hold() {
	o.mu.Lock()
	o.holds++
	o.mu.Unlock()
}

// Release gives back a hold. When none is left, the events that waited are written,
// in order, by the writer.
func (o *outbox) Release() {
	o.mu.Lock()
	if o.holds > 0 {
		o.holds--
	}
	o.wakeLocked()
	o.mu.Unlock()
}

// Event queues msg for the client, and returns: it never waits for a write. after,
// if not nil, is called by the writer once the event has been written, and not if the
// outbox is closed first. The outbox is closed, and fail called, if the queue is
// full.
func (o *outbox) Event(msg dap.EventMessage, after func()) {
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return
	}
	if len(o.queue) >= maxQueuedEvents {
		o.closed = true
		o.queue = nil
		o.ready.Broadcast()
		o.mu.Unlock()
		o.fail(errEventBacklog)
		return
	}
	o.queue = append(o.queue, queuedEvent{msg: msg, after: after})
	o.wakeLocked()
	o.mu.Unlock()
}

// After queues f to be called by the writer once every event queued before it has
// been written, and not if the outbox is closed first. It is a point in the order
// of the events, and, like them, it waits for the holds.
func (o *outbox) After(f func()) {
	o.Event(nil, f)
}

// TerminatedSent reports whether a terminated event has been written to the client.
// It is for the functions that Event and After take: they run on the writer's
// goroutine, after the writes that came before them.
func (o *outbox) TerminatedSent() bool {
	return o.terminatedSent.Load()
}

// Prime puts events at the front of the queue. It is called before anything else
// is queued, with the holds taken: the events that bring a client up to date go
// before the ones the program produces from then on.
func (o *outbox) Prime(events []dap.EventMessage) {
	o.mu.Lock()
	defer o.mu.Unlock()
	primed := make([]queuedEvent, 0, len(events)+len(o.queue))
	for _, ev := range events {
		primed = append(primed, queuedEvent{msg: ev})
	}
	o.queue = append(primed, o.queue...)
	o.wakeLocked()
}

// Close drops what is queued, makes the outbox ignore every event from now on, and
// ends the writer, once the write it may be in has ended.
func (o *outbox) Close() {
	o.mu.Lock()
	o.closed = true
	o.queue = nil
	o.ready.Broadcast()
	o.mu.Unlock()
}

// Wait returns when the writer has ended: after Close, or after a write that failed.
// A write that blocks ends at its deadline, or when the connection is closed.
func (o *outbox) Wait() {
	<-o.done
}

// wakeLocked wakes the writer if there is something it may write now.
func (o *outbox) wakeLocked() {
	if o.holds == 0 && len(o.queue) > 0 {
		o.ready.Signal()
	}
}

// run is the writer. It ends when the outbox is closed, or when a write fails,
// which closes the outbox and the connection.
func (o *outbox) run() {
	defer close(o.done)
	for {
		q, ok := o.next()
		if !ok {
			return
		}
		err := o.write(q)
		if err != nil {
			o.mu.Lock()
			o.closed = true
			o.queue = nil
			o.mu.Unlock()
			o.fail(err)
			return
		}
	}
}

// next waits for an event that may be written, which is one with no hold taken,
// and takes it off the queue. It returns false when the outbox is closed.
func (o *outbox) next() (queuedEvent, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for !o.closed && (o.holds > 0 || len(o.queue) == 0) {
		o.ready.Wait()
	}
	if o.closed {
		return queuedEvent{}, false
	}
	q := o.queue[0]
	o.queue[0] = queuedEvent{}
	o.queue = o.queue[1:]
	return q, true
}

// write writes one event, with no lock held, and then calls its function. A panic is
// returned as an error, as a write that failed is: the writer is a goroutine of its
// own, and a panic in it would end the process, which the one that sent the event
// (a handler, the engine's goroutine) never did.
func (o *outbox) write(q queuedEvent) (err error) {
	defer func() {
		r := recover()
		if r != nil {
			err = fmt.Errorf("dapserver: writing an event panicked: %v\n%s", r, debug.Stack())
		}
	}()
	if q.msg != nil {
		err = o.send(q.msg)
		if err != nil {
			return err
		}
		_, isTerminated := q.msg.(*dap.TerminatedEvent)
		if isTerminated {
			o.terminatedSent.Store(true)
		}
	}
	if q.after != nil {
		q.after()
	}
	return nil
}

// send writes one event. An event that is too big for the client is dropped, not
// written: Send has refused it, the connection is fine, and closing it would
// punish the client for what the program printed.
func (o *outbox) send(msg dap.EventMessage) error {
	_, err := o.wire.Send(msg)
	var tooLarge *dapwire.TooLargeError
	if errors.As(err, &tooLarge) {
		return nil
	}
	return err
}
