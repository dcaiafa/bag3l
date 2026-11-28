package dapserver

import (
	"context"

	"github.com/google/go-dap"
)

// SessionOptions are the attach options of the client (spec 13.1), the arguments
// of its attach or launch request that the handlers read.
type SessionOptions struct {
	// StopOnEntry asks for a stop at the first statement, if the program has not
	// started. The server uses it at configurationDone.
	StopOnEntry bool

	// ForwardOutput asks for the program's output as output events.
	ForwardOutput bool

	// SourceReferences asks for a sourceReference on every source.
	SourceReferences bool
}

// Session is the attachment of one client: from the attach or launch request
// that the server accepted until the connection ends. It is what the handlers and
// the lifecycle hooks are given, and it does not change after it is created. A
// client that attaches again, after a disconnect or a lost connection, has a new
// Session.
type Session struct {
	id     uint64
	opts   SessionOptions
	client dap.InitializeRequestArguments
	remote string
	ctx    context.Context
	events *outbox
}

func newSession(
	id uint64,
	opts SessionOptions,
	client dap.InitializeRequestArguments,
	remote string,
	ctx context.Context,
	events *outbox,
) *Session {
	return &Session{id: id, opts: opts, client: client, remote: remote, ctx: ctx, events: events}
}

// ID numbers the sessions of a server, from 1.
func (s *Session) ID() uint64 { return s.id }

// Options returns the attach options of the client.
func (s *Session) Options() SessionOptions { return s.opts }

// Client returns the arguments of the client's initialize request: how it counts
// lines and columns (linesStartAt1, columnsStartAt1), whether it takes paths or
// URIs, and what it supports. The codec has filled in the defaults of DAP for
// what the client left out.
func (s *Session) Client() dap.InitializeRequestArguments { return s.client }

// RemoteAddr is the address of the client's end of the connection, or "unix" for a
// Unix socket, which has none.
func (s *Session) RemoteAddr() string { return s.remote }

// Context is done when the session ends.
func (s *Session) Context() context.Context { return s.ctx }

// SendEvent sends ev to the client. It is ordered with the events the server
// forwards from the engine, and, like them, it is sent after the response to the
// request that is being handled, and not before the client has finished
// configuring (configurationDone). Header fields that go-dap leaves blank are
// filled in. It does nothing once the session has ended, and does not block on a
// client that does not read: a write that cannot be done closes the connection.
func (s *Session) SendEvent(ev dap.EventMessage) {
	s.events.Event(ev, nil)
}
