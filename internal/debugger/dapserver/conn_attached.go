package dapserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime/debug"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// ending says how an attached session ended.
type ending int

const (
	// endLost: the session ended some way other than a clean detach: the connection
	// was lost (end of stream, a reset, a framing error, a message that cannot be
	// handled, a write that failed), or the client asked for the program to end
	// and the connection was closed after `terminated`. The state of the program
	// and of the debugger is left as it is.
	endLost ending = iota

	// endDetached: the client sent disconnect without terminateDebuggee. The
	// detach hooks have run and the program was resumed.
	endDetached
)

// runSession is the life of an attached client, from the moment its token has
// been accepted.
func (c *clientConn) runSession(att *attachRequest) {
	h := c.hub
	c.ctx, c.cancel = context.WithCancel(h.Context())
	defer c.cancel()
	c.workerDone = make(chan struct{})
	ended := make(chan struct{})
	defer close(ended)

	// Two holds on the events: the client has not finished configuring, and the
	// attach request, which is answered next, is in flight.
	ob := newOutbox(c.wire, c.fail, 2)
	c.setOutbox(ob)
	id := h.Attach(c, ob)
	sess := newSession(id, SessionOptions{
		StopOnEntry:      att.args.StopOnEntry,
		ForwardOutput:    att.args.ForwardOutput,
		SourceReferences: att.args.SourceReferences,
	}, att.client, c.remote, c.ctx, ended, ob)

	how := c.serveSession(sess, att)
	c.finishSession(sess, how)
}

// serveSession answers the attach, starts the worker, and reads the connection
// until the session ends.
func (c *clientConn) serveSession(sess *Session, att *attachRequest) ending {
	h := c.hub

	// The deadline of the pre-auth phase is over: the rules of an attached client
	// take its place before the hooks run, so that a slow attach hook, or a client
	// that used most of its 10 seconds, does not make the response to attach fail.
	// If this fails the connection is closed already: the sends below fail, and the
	// session ends as one whose connection was lost, after the attach hooks it is
	// paired with.
	err := c.attachedLimits()
	if err != nil {
		c.fail(err)
	}
	h.Hooks().Run(hookAttach, sess, h.Logf)

	// The response, then initialized, in that order on the wire: no event of the
	// engine can come between them, since the outbox holds them.
	var resp dap.ResponseMessage
	switch att.req.(type) {
	case *dap.LaunchRequest:
		resp = &dap.LaunchResponse{Response: dapwire.ResponseTo(att.req)}
	default:
		resp = &dap.AttachResponse{Response: dapwire.ResponseTo(att.req)}
	}
	_, err = c.wire.Send(resp)
	if err == nil {
		_, err = c.wire.Send(&dap.InitializedEvent{Event: dapwire.EventHeader("initialized")})
	}
	if err != nil {
		c.fail(err)
		close(c.workerDone)
		return endLost
	}
	c.currentOutbox().Release() // The attach request is answered. The configuration hold remains.

	started := h.Go(func() {
		defer close(c.workerDone)
		c.worker()
	})
	if !started {
		close(c.workerDone)
		return endLost
	}
	return c.readLoop(sess)
}

// attachedLimits puts the rules of an attached client in place of the deadline of
// the pre-auth phase: nothing limits how long a read waits (an idle client is not an
// error), and every write has attachedWriteTimeout.
func (c *clientConn) attachedLimits() error {
	err := c.wire.SetReadDeadline(time.Time{})
	if err != nil {
		return err
	}
	err = c.wire.SetWriteDeadline(time.Time{})
	if err != nil {
		return err
	}
	c.wire.SetWriteTimeout(attachedWriteTimeout)
	return nil
}

// finishSession ends the session. The outbox is closed, the context of the session
// is cancelled (which tells the handler that runs to return) and the connection is
// closed first, so that the peer sees it end; then the worker and the writer of the
// events are waited for, so that nothing of the session is running when the hooks
// do; then, unless the client detached (its hooks have run) or the server is
// closing, the connection-lost hooks run, while the slot is still taken, so that the
// hooks of one session never overlap the attach hooks of the next; and last the slot
// is released.
func (c *clientConn) finishSession(sess *Session, how ending) {
	h := c.hub
	ob := c.currentOutbox()
	ob.Close()
	c.cancel()
	c.CloseTransport()
	<-c.workerDone
	ob.Wait()
	if how == endLost && !h.Closed() {
		h.Hooks().Run(hookLost, sess, h.Logf)
	}
	h.Release(c)
}

// readLoop reads the requests of the attached client until the session ends. It
// never runs a handler for a normal request: it hands it to the worker, so that it
// is always free to read the next one, and in particular to see a disconnect or a
// request registered Immediate, which it handles itself, ahead of the requests
// that wait.
func (c *clientConn) readLoop(sess *Session) ending {
	for {
		msg, err := c.wire.Read(dapwire.MaxBody)
		if err != nil {
			// A message that was framed properly and cannot be decoded still has a
			// seq if it is a request (an unknown command, arguments of the wrong
			// type): answer it. A framing error, malformed JSON or anything that is not
			// a request ends the connection.
			seq, command, ok := dapwire.RequestOf(msg, err)
			if !ok {
				c.noteReadError(err)
				return endLost
			}
			resp := dapwire.ErrorTo(seq, command, decodeErrorDetail(command, err))
			if !c.enqueue(func() { c.respond(seq, command, resp) }) {
				c.fail(errTooMany)
				return endLost
			}
			continue
		}
		req, ok := msg.(dap.RequestMessage)
		if !ok {
			c.fail(fmt.Errorf("unexpected %T from the client", msg))
			return endLost
		}
		end, done := c.dispatch(sess, req)
		if done {
			return end
		}
	}
}

// noteReadError logs why a read ended the session, unless the end is an ordinary
// one: the client closed its end, or this end was closed.
func (c *clientConn) noteReadError(err error) {
	if c.ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
		return
	}
	var tooLarge *dapwire.TooLargeError
	switch {
	case errors.Is(err, dapwire.ErrBadFrame), errors.As(err, &tooLarge):
		c.hub.Logf("dapserver: closing the connection of %s: %v", c.remote, err)
	}
}

// dispatch hands a request to its handler. It reports whether the session is
// over, and how.
func (c *clientConn) dispatch(sess *Session, req dap.RequestMessage) (ending, bool) {
	hdr := req.GetRequest()

	var fn RawHandler
	hold := true
	switch hdr.Command {
	case "disconnect":
		c.execute(sess, req, c.handleDisconnect, true)
		if c.closeRequested() {
			return endDetached, true
		}
		return endLost, false
	case "terminate":
		c.execute(sess, req, c.handleTerminate, true)
		return endLost, false
	case "configurationDone":
		fn = c.handleConfigurationDone
	case "initialize", "attach", "launch":
		fn = c.rejectRepeat
	default:
		entry, ok := c.hub.Handler(hdr.Command)
		if !ok {
			// Decoded fine (go-dap knows the command) and nobody handles it.
			resp := dapwire.ErrorTo(hdr.Seq, hdr.Command, unsupportedDetail(hdr.Command))
			if !c.enqueue(func() { c.respond(hdr.Seq, hdr.Command, resp) }) {
				c.fail(errTooMany)
				return endLost, true
			}
			return endLost, false
		}
		if entry.immediate {
			c.execute(sess, req, entry.fn, entry.holdsEvents)
			return endLost, false
		}
		fn = entry.fn
		hold = entry.holdsEvents
	}
	if !c.enqueue(func() { c.executeQueued(sess, req, fn, hold) }) {
		c.fail(errTooMany)
		return endLost, true
	}
	return endLost, false
}

// execute runs a handler and writes its response, with the events held while it
// does (unless the handler was registered DoNotHoldEvents), so that nothing the
// handler causes is sent before it.
func (c *clientConn) execute(sess *Session, req dap.RequestMessage, fn RawHandler, hold bool) {
	c.run(sess, req, fn, hold, c.respond)
}

// executeQueued is execute for a request that waited for the worker. The session may
// have ended meanwhile (the client disconnected, the connection was lost, the
// server is closing): a request that has not started is dropped, and one whose
// handler was running when the session ended is not answered. Nobody is waiting for
// the answer, and, after a disconnect, the response to it is the last thing the
// client is sent.
func (c *clientConn) executeQueued(sess *Session, req dap.RequestMessage, fn RawHandler, hold bool) {
	if c.ctx.Err() != nil {
		return
	}
	c.run(sess, req, fn, hold, func(seq int, command string, out dap.Message) {
		if c.ctx.Err() == nil {
			c.respond(seq, command, out)
		}
	})
}

// run runs a handler, with the events held while it does if hold, and gives its
// response, dressed as the message to send, to reply before the hold is given back.
func (c *clientConn) run(
	sess *Session,
	req dap.RequestMessage,
	fn RawHandler,
	hold bool,
	reply func(seq int, command string, out dap.Message),
) {
	hdr := req.GetRequest()
	ob := c.currentOutbox()
	if hold {
		ob.Hold()
		defer ob.Release()
	}
	out := c.invoke(sess, req, fn)
	reply(hdr.Seq, hdr.Command, out)
}

// respond writes a response. One that is too big for the client is replaced by an
// error response, so that the client is answered and the connection is kept.
func (c *clientConn) respond(seq int, command string, out dap.Message) {
	_, err := c.wire.Send(out)
	var tooLarge *dapwire.TooLargeError
	if errors.As(err, &tooLarge) {
		_, err = c.wire.Send(dapwire.ErrorTo(seq, command, dapwire.ErrorDetail{
			Message:  "response too large",
			ID:       dapwire.ErrIDGeneric,
			Format:   fmt.Sprintf("the response to %s is larger than the %d bytes a client accepts", command, dapwire.MaxBody),
			ShowUser: true,
		}))
	}
	if err != nil {
		c.fail(err)
	}
}

// invoke calls a handler and returns the message to send in answer: its response,
// with the header filled in, or the error response that its error maps to. A
// panic is recovered, logged with its stack, and answered with an error response:
// the connection survives.
func (c *clientConn) invoke(sess *Session, req dap.RequestMessage, fn RawHandler) (out dap.Message) {
	hdr := req.GetRequest()
	defer func() {
		r := recover()
		if r != nil {
			c.hub.Logf("dapserver: the handler of %q panicked: %v\n%s", hdr.Command, r, debug.Stack())
			out = dapwire.ErrorTo(hdr.Seq, hdr.Command, dapwire.ErrorDetail{
				Message:  "internal error",
				ID:       dapwire.ErrIDInternal,
				Format:   fmt.Sprintf("internal error in %s: %v", hdr.Command, r),
				ShowUser: true,
			})
		}
	}()

	rc := newRequestContext(c.ctx, hdr.Seq, hdr.Command, sess)
	resp, err := fn(rc, req)
	if err != nil {
		return dapwire.ErrorTo(hdr.Seq, hdr.Command, errorDetail(err))
	}
	header := resp.GetResponse()
	header.RequestSeq = hdr.Seq
	header.Command = hdr.Command
	header.Success = true
	return resp
}

// enqueue adds a task for the worker. It fails if too many are waiting.
func (c *clientConn) enqueue(task func()) bool {
	c.mu.Lock()
	if len(c.queue) >= maxPendingRequests {
		c.mu.Unlock()
		return false
	}
	c.queue = append(c.queue, task)
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
	return true
}

// worker runs the queued requests, one at a time, in the order they were read,
// until the session ends. A task that has not started when it ends is dropped.
func (c *clientConn) worker() {
	for {
		task := c.nextTask()
		if task == nil {
			return
		}
		task()
	}
}

func (c *clientConn) nextTask() func() {
	for {
		if c.ctx.Err() != nil {
			return nil
		}
		c.mu.Lock()
		if len(c.queue) > 0 {
			task := c.queue[0]
			c.queue[0] = nil
			c.queue = c.queue[1:]
			c.mu.Unlock()
			return task
		}
		c.mu.Unlock()
		select {
		case <-c.wake:
		case <-c.ctx.Done():
			return nil
		}
	}
}

// stopWorker ends the worker, for a client that detaches: the requests that wait are
// dropped, the context of the session is cancelled, which is what tells the handler
// that runs to return, and that handler is waited for. When it returns no handler of
// the session is running, and none will: what the hooks and the resume that follow
// do cannot be undone by a handler that was still on its way. It is called by the
// goroutine that reads, never by the worker.
func (c *clientConn) stopWorker() {
	c.cancel()
	<-c.workerDone
}

// CloseAfterResponse asks for the session to end once the response being written
// has been: the goroutine that reads stops.
func (c *clientConn) CloseAfterResponse() {
	c.mu.Lock()
	c.closeAfter = true
	c.mu.Unlock()
}

func (c *clientConn) closeRequested() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closeAfter
}

// decodeErrorDetail is the error response for a request that did not decode.
func decodeErrorDetail(command string, err error) dapwire.ErrorDetail {
	var fieldErr *dap.DecodeProtocolMessageFieldError
	if errors.As(err, &fieldErr) {
		return unsupportedDetail(command)
	}
	return dapwire.ErrorDetail{
		Message: "invalid request",
		ID:      dapwire.ErrIDInvalidRequest,
		Format:  fmt.Sprintf("invalid %s request: %v", command, err),
	}
}

// unsupportedDetail is the error response for a command that nothing handles,
// whether the codec knows it or not.
func unsupportedDetail(command string) dapwire.ErrorDetail {
	format := dapwire.MessageUnsupported
	if command != "" {
		format = fmt.Sprintf("unsupported request: %s", command)
	}
	return dapwire.ErrorDetail{
		Message: dapwire.MessageUnsupported,
		ID:      dapwire.ErrIDUnsupported,
		Format:  format,
	}
}
