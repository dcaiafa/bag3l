package client

import (
	"github.com/google/go-dap"
)

// Events returns the channel that the events of the debuggee (spec 13.4) are
// delivered on, in the order they arrived: stopped, continued, thread, output,
// breakpoint, exited, terminated, and what else the debuggee sends. They are the
// go-dap types, with the sequence numbers of the debuggee, which increase in wire
// order: a consumer switches on the type. initialized is not delivered: it ends the
// handshake, and Connect has waited for it. An event that this client does not know
// is skipped.
//
// The goroutine that reads the connection only queues an event, so a consumer may
// make requests while it handles one, and a response is never held up by a consumer
// that is slow. The queue is bounded (65536 events, as the debuggee's is): a consumer
// that lets that many pile up has the connection closed, with an error that wraps
// ErrConnectionLost. A consumer that does not want the events has to take them all
// the same, or be ready to lose the connection.
//
// An event that comes before a response on the wire is queued before the response is
// delivered, but the consumer may not have taken it from the channel when the request
// returns. To tell which came first, compare the sequence numbers that the debuggee
// stamps, which increase in wire order: Event.Seq, and the Seq of the response that
// Call returns.
//
// When the connection is lost the events that had arrived are still delivered, and
// then the channel is closed, and Err says why: a consumer that ranges over the
// channel sees all of it. Close drops the events that were not taken, and closes the
// channel.
func (c *Conn) Events() <-chan dap.EventMessage { return c.events }

// pump moves the events from the queue to the channel that the consumer takes them
// from, one at a time, in order. It ends when the connection has ended and the queue
// is empty, or when Close is called, and closes the channel.
func (c *Conn) pump() {
	defer close(c.events)
	for {
		c.mu.Lock()
		var ev dap.EventMessage
		if len(c.queue) > 0 {
			ev = c.queue[0]
			c.queue[0] = nil
			c.queue = c.queue[1:]
		}
		finished := c.queueDone
		c.mu.Unlock()

		switch {
		case ev != nil:
			select {
			case c.events <- ev:
			case <-c.stop:
				return
			}
		case finished:
			return
		default:
			select {
			case <-c.wake:
			case <-c.stop:
				return
			}
		}
	}
}
