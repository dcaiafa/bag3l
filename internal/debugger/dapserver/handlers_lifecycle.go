package dapserver

import (
	"errors"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// This file has the requests that make up the life of an attached connection:
// configurationDone, disconnect and terminate, and the refusal of a second
// initialize, attach or launch. They are the server's own, not a handler group:
// they change the state of the connection (the slot, the hooks, the events), so
// they are methods of the connection and are not in the registry, where they
// cannot be replaced.

// handleConfigurationDone is the end of the client's configuration (spec 13.1):
// the program starts, if it was waiting, and, from now on, the events that were
// held for the client are sent, after this response.
//
//   - A program that waits at the start gate is started, with the client's
//     stopOnEntry (the engine honors it only if the program has not started).
//   - A program that is running already (--debug-nowait, a client that attaches
//     again) is not started again: the engine answers ErrAlreadyStarted, and this
//     is a successful no-op.
//   - A program that has exited (the engine answers ErrExited) is a success too: the
//     client is told by the events that were held for it, which include exited and
//     terminated.
func (c *clientConn) handleConfigurationDone(rc *RequestContext, req dap.RequestMessage) (dap.ResponseMessage, error) {
	opts := debugger.StartOptions{StopOnEntry: rc.Session().Options().StopOnEntry}
	err := c.hub.Engine().Start(opts)
	switch {
	case err == nil,
		errors.Is(err, debugger.ErrAlreadyStarted),
		errors.Is(err, debugger.ErrExited):
	default:
		return nil, err
	}

	c.configured()
	return &dap.ConfigurationDoneResponse{}, nil
}

// configured records that the client has finished configuring, once: it gives back
// the hold that kept the events from it. They still wait for the hold of the
// request being handled, which the dispatcher gives back after the response has
// been written, so the response comes first.
func (c *clientConn) configured() {
	c.configOnce.Do(func() { c.currentOutbox().Release() })
}

// handleDisconnect is the end of a session, which the client asks for (spec 5).
//
// With terminateDebuggee true the program is terminated (Engine.Terminate): the
// response is sent, the events exited and terminated follow as the engine
// produces them, and the connection is closed after terminated has been sent, or
// when the client closes it.
//
// Otherwise the client detaches and the program goes on. In this order: the
// handlers end (the requests that wait are dropped, the context of the session is
// cancelled, and the handler that runs is waited for: none runs, or will run, from
// here on, and the requests that were not answered stay unanswered); the detach
// hooks run (the breakpoint handlers remove every breakpoint and watchpoint
// there); the program resumes (a stopped program continues, and one that never
// started, which a client that disconnects before configurationDone leaves at the
// gate, starts); the client's slot is released, so that a client that attaches
// again as soon as it has the response is accepted; the response is sent; the
// connection is closed. The listener keeps accepting.
//
// The handlers end first, and not at the end, for two reasons. A handler that is
// still running when the hooks have removed everything could install it again, for
// a client that is gone. And resuming the program (Engine.Continue) waits for what
// the owner of the stop is running, which can be a long evaluation for a handler
// that is told to stop only by the context of the session.
//
// An absent terminateDebuggee is false: the debuggee was not started by the
// debugger (launch has the same meaning as attach: the program always comes from
// the debuggee's own command line), so it is not the debugger's to end. The
// suspendDebuggee and restart arguments are ignored: the capabilities that
// would make a client send them are not advertised.
func (c *clientConn) handleDisconnect(rc *RequestContext, req dap.RequestMessage) (dap.ResponseMessage, error) {
	args := req.(*dap.DisconnectRequest).Arguments
	if args != nil && args.TerminateDebuggee {
		return c.terminate(&dap.DisconnectResponse{})
	}

	h := c.hub
	c.stopWorker()
	h.Hooks().Run(hookDetach, rc.Session(), h.Logf)

	// The client is gone before the program is resumed, so that a stop that arrives
	// meanwhile (a pause the client asked for just before) is found by the hub, which
	// resumes it, and is not told to a client that is leaving: whichever of the two
	// comes first, the program is not left stopped with nobody to continue it.
	c.currentOutbox().Close() // Nothing more is sent to a client that has gone.
	h.DetachedCleanly()
	h.Release(c) // The slot is free: the client may attach again.
	c.resumeProgram()
	c.CloseAfterResponse()
	return &dap.DisconnectResponse{}, nil
}

// handleTerminate is the terminate request: it ends the program, like a
// disconnect with terminateDebuggee.
func (c *clientConn) handleTerminate(rc *RequestContext, req dap.RequestMessage) (dap.ResponseMessage, error) {
	return c.terminate(&dap.TerminateResponse{})
}

// terminate ends the program, and marks the session to close after terminated.
// The mark comes first: the engine can deliver the event before Terminate returns.
// A client that asks for the program to end is not going to configure it any more,
// so it is configured as far as the events are concerned: it is owed exited and
// terminated, and gets them after the response, even if it never sent
// configurationDone.
//
// A program that has exited already has nothing to end, and no terminated to come:
// the client has been sent it, or is owed it and has it queued, and nothing else
// would close the connection. The close is queued behind everything that is owed,
// where it finds out whether terminated has been written: if it has not, it is still
// to come, and closes the connection itself.
func (c *clientConn) terminate(resp dap.ResponseMessage) (dap.ResponseMessage, error) {
	c.MarkTerminating()
	err := c.hub.Engine().Terminate()
	if err != nil {
		return nil, err
	}
	c.configured()

	ob := c.currentOutbox()
	ob.After(func() {
		if ob.TerminatedSent() {
			c.CloseTransport()
		}
	})
	return resp, nil
}

// resumeProgram lets the program go, for a client that detaches: it starts it if it
// has not started, and continues it if it is stopped. "Already started", "not
// stopped" and "exited" are what a program that needs nothing says, and are
// tolerated. A stop that is on its way (a pause the client asked for just before
// disconnecting) is not stopped yet: the hub resumes it when it arrives.
func (c *clientConn) resumeProgram() {
	h := c.hub
	err := h.Engine().Start(debugger.StartOptions{})
	if err != nil && !errors.Is(err, debugger.ErrAlreadyStarted) && !errors.Is(err, debugger.ErrExited) {
		h.Logf("dapserver: cannot start the program for a client that detached: %v", err)
	}
	err = h.Engine().Continue()
	switch {
	case err == nil,
		errors.Is(err, debugger.ErrNotStopped),
		errors.Is(err, debugger.ErrNotStarted),
		errors.Is(err, debugger.ErrExited):
	default:
		h.Logf("dapserver: cannot resume the program for a client that detached: %v", err)
	}
}

// rejectRepeat answers an initialize, attach or launch from a client that is
// attached already.
func (c *clientConn) rejectRepeat(rc *RequestContext, req dap.RequestMessage) (dap.ResponseMessage, error) {
	return nil, &RequestError{
		Message: "invalid request",
		Format:  rc.Command() + " was already sent: a session starts once",
		ID:      dapwire.ErrIDInvalidRequest,
	}
}
