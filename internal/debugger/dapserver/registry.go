package dapserver

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"

	"github.com/google/go-dap"
)

// RawHandler handles a request of any type. Most handlers are written against a
// request type with Register, which does the type assertion, and not as a
// RawHandler.
type RawHandler func(rc *RequestContext, req dap.RequestMessage) (dap.ResponseMessage, error)

// HandlerOption changes how a handler is run: see Immediate.
type HandlerOption func(*handlerOptions)

type handlerOptions struct {
	immediate bool
	unheld    bool
	expects   reflect.Type // The request type the handler is written for, if known.
}

// expectsRequest says that the handler is written for requests of type Req: Register
// passes it, so that a handler registered for the wrong type is found when it is
// registered, and not when the first request arrives.
func expectsRequest[Req dap.RequestMessage]() HandlerOption {
	return func(o *handlerOptions) { o.expects = reflect.TypeFor[Req]() }
}

// Immediate makes the handler run on the goroutine that reads the connection,
// as soon as the request has been read, instead of in its turn on the
// connection's worker goroutine.
//
// Requests are normally handled one at a time, in the order they arrived, and
// their responses are written in that order. The goroutine that reads the
// connection never runs them, so it is always free to read the next request, but
// a request that is read while a slow handler is running waits for it. The
// handlers that must not wait are Immediate: pause (the program is running, and a
// long evaluation may be the thing to interrupt), disconnect and terminate. Their
// responses are written when they are ready, which can be before the responses
// of requests that arrived earlier and are still waiting or running.
//
// An Immediate handler delays the reading of the connection for as long as it
// runs, and must return quickly. It must not wait for a request that has not
// been read.
func Immediate() HandlerOption {
	return func(o *handlerOptions) { o.immediate = true }
}

// DoNotHoldEvents makes the events that arrive while the handler runs go out as
// they come, without waiting for the handler's response.
//
// By default every request holds the events: an event that arrives while a request
// is being handled is written after that request's response, so that a handler
// that resumes the program is never overtaken by the stop it causes. The price is
// that a handler that runs for a long time (an evaluation of user code) keeps every
// event waiting, from whatever cause, until it returns. A handler that can run
// long, and whose response does not cause an event that has to follow it, is
// registered with this option, and does not delay anything. Events that its own
// engine calls cause can then be written before its response.
func DoNotHoldEvents() HandlerOption {
	return func(o *handlerOptions) { o.unheld = true }
}

type handlerEntry struct {
	fn          RawHandler
	immediate   bool
	holdsEvents bool
}

// registry maps a command to its handler.
type registry struct {
	mu       sync.RWMutex
	handlers map[string]handlerEntry
}

func newRegistry() *registry {
	return &registry{handlers: make(map[string]handlerEntry)}
}

// Add registers fn for command. It fails if the command has a handler already, or
// is one that the server handles itself.
func (r *registry) Add(command string, fn RawHandler, opts ...HandlerOption) error {
	if command == "" {
		return errors.New("dapserver: no command to register a handler for")
	}
	if fn == nil {
		return fmt.Errorf("dapserver: no handler for %q", command)
	}
	if isSessionCommand(command) {
		return fmt.Errorf("dapserver: %q is handled by the server itself: its handler cannot be replaced", command)
	}
	o := applyOptions(opts)

	r.mu.Lock()
	defer r.mu.Unlock()
	_, exists := r.handlers[command]
	if exists {
		return fmt.Errorf("dapserver: a handler is registered for %q already", command)
	}
	r.handlers[command] = handlerEntry{fn: fn, immediate: o.immediate, holdsEvents: !o.unheld}
	return nil
}

func applyOptions(opts []HandlerOption) handlerOptions {
	var o handlerOptions
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// Lookup returns the handler of command.
func (r *registry) Lookup(command string) (handlerEntry, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.handlers[command]
	return e, ok
}

// isSessionCommand reports whether the server itself handles command: the
// requests that make up the life of the connection. They are not in the
// registry, and a registration of one is refused.
func isSessionCommand(command string) bool {
	switch command {
	case "initialize", "attach", "launch", "configurationDone", "disconnect", "terminate":
		return true
	default:
		return false
	}
}

// Register registers h as the handler of command, with the request and response
// types it works on: a handler is a function like
//
//	func (g *Group) threads(rc *dapserver.RequestContext, req *dap.ThreadsRequest) (*dap.ThreadsResponse, error)
//
// The server fills in the header of the response (the sequence number of the
// request, the command and the success flag), so h sets only the body. The type
// of the request is the one go-dap's codec decodes command into, and a
// request that is not of that type cannot reach h. If h returns an error, the
// client gets an error response, which one is decided in one place: see
// RequestError and the package documentation. A handler that panics is recovered:
// the client gets an error response, the panic and its stack are logged, and the
// connection goes on. Every body slice of a response must be non-nil (a nil
// slice encodes as null, which DAP does not allow), and every id positive.
//
// The handlers of a group are registered together, from one file of their own,
// before Start. Register returns an error if command has a handler already, if it
// is one of the requests the server handles itself (initialize, attach, launch,
// configurationDone, disconnect and terminate), if the codec does not know it (a
// custom request needs its message types registered in dapwire.NewCodec: a
// handler for a command that cannot be decoded would never be called), or if Req
// is not the request type that the codec decodes command into. Registering at any
// other time is allowed, and takes effect for the requests read after it returns.
func Register[Req dap.RequestMessage, Resp dap.ResponseMessage](
	s *Server,
	command string,
	h func(rc *RequestContext, req Req) (Resp, error),
	opts ...HandlerOption,
) error {
	if h == nil {
		return fmt.Errorf("dapserver: no handler for %q", command)
	}
	raw := func(rc *RequestContext, msg dap.RequestMessage) (dap.ResponseMessage, error) {
		req, ok := msg.(Req)
		if !ok {
			return nil, fmt.Errorf("internal error: %q decoded as %T", command, msg)
		}
		resp, err := h(rc, req)
		if err != nil {
			return nil, err
		}
		v := reflect.ValueOf(resp)
		if !v.IsValid() || (v.Kind() == reflect.Pointer && v.IsNil()) {
			return nil, fmt.Errorf("internal error: the handler of %q returned no response", command)
		}
		return resp, nil
	}
	return s.Handle(command, raw, append([]HandlerOption{expectsRequest[Req]()}, opts...)...)
}

// RequestContext is what a handler knows about the request it is handling.
type RequestContext struct {
	ctx     context.Context
	seq     int
	command string
	sess    *Session
}

func newRequestContext(ctx context.Context, seq int, command string, sess *Session) *RequestContext {
	return &RequestContext{ctx: ctx, seq: seq, command: command, sess: sess}
}

// Context is done when the client's session ends: it disconnected, the
// connection was lost, or the server was closed. A handler that can take long
// must watch it, and return when it is done: the session does not finish, and
// Close does not return, until the handlers of the session have. A client that
// disconnects makes it done before the hooks run and the program resumes, and
// waits for the handler that runs: a handler that does not return holds the
// disconnect up, and the program stopped.
func (rc *RequestContext) Context() context.Context { return rc.ctx }

// Seq is the sequence number of the request.
func (rc *RequestContext) Seq() int { return rc.seq }

// Command is the command of the request.
func (rc *RequestContext) Command() string { return rc.command }

// Session is the session of the client that sent the request.
func (rc *RequestContext) Session() *Session { return rc.sess }
