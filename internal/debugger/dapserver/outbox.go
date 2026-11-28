package dapserver

import (
	"errors"
	"sync"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// maxQueuedEvents bounds the events an outbox keeps while it holds them. A client
// that lets this many pile up is not keeping up with the program, and its
// connection is closed.
const maxQueuedEvents = 1 << 16

var errEventBacklog = errors.New("dapserver: the client does not keep up with the events")

// outbox sends the events of one client, and keeps them in order with respect to
// the responses, which the connection's goroutines write themselves.
//
// The rule is: an event that comes while a request is being handled is sent after
// that request's response. A handler that resumes the program must not be
// overtaken by the stop it causes, and a client must see the response to
// configurationDone before the stopped event for the entry. The dispatcher takes
// a hold before it runs a handler and gives it back after the response has been
// written; events that arrive meanwhile wait in the queue, and are sent, in
// order, when the last hold goes. A client that has not finished configuring
// holds too, so that it sees no event before configurationDone has been answered.
//
// Writes happen with the outbox's lock held, so the queue and the direct sends
// can never overtake each other. The lock is taken before the connection's write
// lock and never the other way round.
type outbox struct {
	mu     sync.Mutex
	wire   *dapwire.Conn
	fail   func(error)
	holds  int
	queue  []queuedEvent
	closed bool
}

type queuedEvent struct {
	msg   dap.EventMessage
	after func()
}

// newOutbox returns an outbox that writes to wire, with holds holds taken. fail
// is called, without the lock held, when a write fails or the backlog is too big:
// it closes the connection.
func newOutbox(wire *dapwire.Conn, fail func(error), holds int) *outbox {
	return &outbox{wire: wire, fail: fail, holds: holds}
}

// Hold makes the events wait until Release.
func (o *outbox) Hold() {
	o.mu.Lock()
	o.holds++
	o.mu.Unlock()
}

// Release gives back a hold. When none is left, the events that waited are
// written, in order.
func (o *outbox) Release() {
	o.mu.Lock()
	if o.holds > 0 {
		o.holds--
	}
	afters, err := o.flushLocked()
	o.mu.Unlock()
	o.finish(afters, err)
}

// Event sends msg to the client, or queues it behind the holds. after, if not nil,
// is called once the event has been written, and not if the outbox is closed
// first.
func (o *outbox) Event(msg dap.EventMessage, after func()) {
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return
	}
	var err error
	var afters []func()
	switch {
	case o.holds > 0 || len(o.queue) > 0:
		if len(o.queue) >= maxQueuedEvents {
			o.closed = true
			o.queue = nil
			err = errEventBacklog
			break
		}
		o.queue = append(o.queue, queuedEvent{msg: msg, after: after})
	default:
		err = o.sendLocked(msg)
		if err != nil {
			o.closed = true
			break
		}
		if after != nil {
			afters = append(afters, after)
		}
	}
	o.mu.Unlock()
	o.finish(afters, err)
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
}

// Close drops what is queued, and makes the outbox ignore every event from now on.
func (o *outbox) Close() {
	o.mu.Lock()
	o.closed = true
	o.queue = nil
	o.mu.Unlock()
}

// flushLocked writes the queue while no hold is taken. It returns the callbacks to
// run after the lock is released, and the error that closed the outbox, if any.
func (o *outbox) flushLocked() ([]func(), error) {
	var afters []func()
	for len(o.queue) > 0 && o.holds == 0 && !o.closed {
		q := o.queue[0]
		o.queue[0] = queuedEvent{}
		o.queue = o.queue[1:]
		err := o.sendLocked(q.msg)
		if err != nil {
			o.closed = true
			o.queue = nil
			return afters, err
		}
		if q.after != nil {
			afters = append(afters, q.after)
		}
	}
	return afters, nil
}

// sendLocked writes one event. An event that is too big for the client is dropped,
// not written: Send has refused it, the connection is fine, and closing it would
// punish the client for what the program printed.
func (o *outbox) sendLocked(msg dap.EventMessage) error {
	_, err := o.wire.Send(msg)
	var tooLarge *dapwire.TooLargeError
	if errors.As(err, &tooLarge) {
		return nil
	}
	return err
}

// finish runs, with no lock held, what a locked section decided to do: the
// callbacks of the events that were written, and the failure.
func (o *outbox) finish(afters []func(), err error) {
	for _, f := range afters {
		f()
	}
	if err != nil {
		o.fail(err)
	}
}
