package dapserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"sync"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// maxRefusals bounds the connections that are being refused at once: each holds a
// goroutine and a file descriptor for up to the pre-auth deadline. Beyond it, a
// connection is closed at once, without being read, which is what a refused
// connection that sends nothing gets in the end anyway.
const maxRefusals = 8

// connRole is what the hub decided to do with a new connection.
type connRole int

const (
	// roleActive: the connection holds the one client slot. It is in pre-auth,
	// and, if it authenticates, it is the attached client.
	roleActive connRole = iota

	// roleRefuse: another connection holds the slot. This one is read for its
	// first message, answered with an error, and closed.
	roleRefuse
)

// hub is the state that the server and its connections share. Everything in it
// that changes is guarded by mu, and no method calls out (the engine, a handler,
// a hook, a write to a client) with mu held.
//
// The locks of the package, in the order they may be taken: hub.mu, then
// outbox.mu, then the connection's write lock (dapwire.Conn). The engine's own
// locks are never held when the server is called, and the server holds none of its
// own when it calls the engine, which is why the engine's methods can be called
// from anywhere here. The event handler runs on the engine's event goroutine and
// takes hub.mu and then, outside it, outbox.mu, which it holds only to queue the
// event: the client's writer is the one that writes it, so a slow client delays
// nothing here, and never the program or the engine's methods. outbox.mu is never
// held across a write, so the write lock is not taken under any other.
type hub struct {
	// Set by newHub and never changed.
	engine   Engine
	prog     ProgramInfo
	token    []byte
	codec    *dap.Codec
	registry *registry
	hooks    *hooks
	sleep    func(context.Context, time.Duration)
	logf     func(string, ...any)
	stderr   *lineWriter
	ctx      context.Context
	cancel   context.CancelFunc

	mu           sync.Mutex
	closed       bool
	active       *clientConn // Holds the slot: in pre-auth, or attached.
	attached     *clientConn // The active connection, once it has authenticated.
	refusing     int
	conns        map[*clientConn]struct{}
	penalty      chan struct{} // Not nil while the pause after a failed attempt lasts.
	mirror       engineMirror
	resumeOnStop bool // The client detached cleanly: a stop that was on its way is resumed.
	sessionSeq   uint64
	wg           sync.WaitGroup
	observers    []func(debugger.Event) // See Server.OnEngineEvent. Replaced, never changed in place.
}

// hubConfig is the input of newHub.
type hubConfig struct {
	engine Engine
	prog   ProgramInfo
	token  string
	stderr io.Writer
	logf   func(string, ...any)
	sleep  func(context.Context, time.Duration)
}

func newHub(cfg hubConfig) *hub {
	logf := cfg.logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	sleep := cfg.sleep
	if sleep == nil {
		sleep = sleepFor
	}
	prog := cfg.prog
	prog.Args = append([]string{}, prog.Args...) // Never nil.
	if prog.VMVersion == "" {
		prog.VMVersion = defaultVMVersion()
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &hub{
		engine:   cfg.engine,
		prog:     prog,
		token:    []byte(cfg.token),
		codec:    dapwire.NewCodec(),
		registry: newRegistry(),
		hooks:    &hooks{},
		sleep:    sleep,
		logf:     logf,
		stderr:   &lineWriter{w: cfg.stderr},
		ctx:      ctx,
		cancel:   cancel,
		conns:    make(map[*clientConn]struct{}),
	}
}

// Admit decides what to do with a new connection, and, unless it has to be closed
// at once, starts serve for it on a goroutine that Close waits for. Admitting in
// the order the connections are accepted is what makes the first to arrive the one
// that gets the slot.
//
// While the pause after a failed attempt lasts (BeginPenalty) nothing is admitted:
// Admit waits for it to end, or for the hub to close. The pause is looked at in the
// same step as the slot is decided, so a connection that was accepted just before
// the pause began cannot be admitted into it: BeginPenalty gives up the slot and
// starts the pause in one step too, and a connection decided before it was refused,
// since the slot was taken, and one decided after it waits.
//
// There is one slot, shared by the connection that is in pre-auth and the client
// that is attached: at most one connection is ever past the first message. A
// second connection is refused whether the first has attached or is still
// authenticating: if it could authenticate meanwhile, a peer could try tokens in
// parallel, and one that stalls could not be told from one that is slow.
func (h *hub) Admit(c *clientConn, serve func(role connRole)) {
	for {
		h.mu.Lock()
		if h.closed {
			h.mu.Unlock()
			c.CloseTransport()
			return
		}
		pause := h.penalty
		if pause != nil {
			h.mu.Unlock()
			select {
			case <-pause:
			case <-h.ctx.Done():
			}
			continue
		}
		role := roleActive
		switch {
		case h.active == nil:
			h.active = c
		case h.refusing < maxRefusals:
			role = roleRefuse
			h.refusing++
		default:
			h.mu.Unlock()
			c.CloseTransport()
			return
		}
		h.conns[c] = struct{}{}
		h.wg.Go(func() { serve(role) })
		h.mu.Unlock()
		return
	}
}

// Retire is called when the goroutine of a connection ends.
func (h *hub) Retire(c *clientConn, role connRole) {
	h.mu.Lock()
	delete(h.conns, c)
	if role == roleRefuse {
		h.refusing--
	}
	if h.active == c {
		h.active = nil
	}
	if h.attached == c {
		h.attached = nil
	}
	h.mu.Unlock()
}

// Release gives up the slot of c, and its attachment if it had one.
func (h *hub) Release(c *clientConn) {
	h.mu.Lock()
	if h.active == c {
		h.active = nil
	}
	if h.attached == c {
		h.attached = nil
	}
	h.mu.Unlock()
}

// BeginPenalty is what a failed authentication attempt does: it gives up the
// slot and starts the pause after which the server admits connections again,
// which Admit honors. The caller sleeps, and then calls the function it returns.
func (h *hub) BeginPenalty(c *clientConn) (end func()) {
	h.mu.Lock()
	if h.active == c {
		h.active = nil
	}
	pause := make(chan struct{})
	h.penalty = pause
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		if h.penalty == pause {
			h.penalty = nil
		}
		h.mu.Unlock()
		close(pause)
	}
}

// Attach makes c the attached client, and queues for it the events that bring it
// up to date with the program: the stop it is in, or its exit. They go first in
// the outbox, which the caller created with its holds taken, so nothing the
// program does from now on can overtake them.
func (h *hub) Attach(c *clientConn, events *outbox) uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.attached = c
	h.resumeOnStop = false
	h.sessionSeq++
	events.Prime(h.mirror.Sync())
	return h.sessionSeq
}

// DetachedCleanly records that the client went away with a disconnect that
// leaves the program running: a stop that is on its way (a pause that the client
// asked for just before) is resumed when it arrives, so that the program is not
// left stopped with nobody to resume it.
func (h *hub) DetachedCleanly() {
	h.mu.Lock()
	h.resumeOnStop = true
	h.mu.Unlock()
}

// HandleEvent is the engine's event handler, called, through the sink, from the
// engine's event goroutine, one event at a time.
func (h *hub) HandleEvent(ev debugger.Event) {
	h.mu.Lock()
	h.mirror.Apply(ev)
	c := h.attached
	resume := false
	if c == nil && h.resumeOnStop {
		_, resume = ev.(debugger.Stopped)
	}
	h.mu.Unlock()

	h.observe(ev)
	if resume {
		// The stop may have been resumed already: the event is delivered after the
		// state change it reports, and the detach resumes a stop that it finds. That is
		// not an error.
		err := h.engine.Continue()
		if err != nil &&
			!errors.Is(err, debugger.ErrNotStopped) &&
			!errors.Is(err, debugger.ErrExited) &&
			!errors.Is(err, debugger.ErrNotStarted) {
			h.logf("dapserver: cannot resume the program after the client detached: %v", err)
		}
	}
	if c != nil {
		c.Forward(ev)
	}
}

// Attached returns the attached connection, or nil.
func (h *hub) Attached() *clientConn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.attached
}

// Close marks the hub closed, makes everything that waits on it stop waiting, and
// closes the transport of every connection. The goroutines end by themselves; the
// server waits for them.
func (h *hub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	conns := make([]*clientConn, 0, len(h.conns))
	for c := range h.conns {
		conns = append(conns, c)
	}
	h.mu.Unlock()

	h.cancel()
	for _, c := range conns {
		c.CloseTransport()
	}
}

// Closed reports whether Close has been called.
func (h *hub) Closed() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closed
}

// Wait returns when every goroutine of the hub's connections has ended.
func (h *hub) Wait() { h.wg.Wait() }

// AddHandler registers a handler. Besides what the registry checks, the codec must
// know the command, and, if the options say which request type the handler is
// written for, it must be the one the codec decodes the command into: a handler
// for a command that cannot be decoded is never called, and one for the wrong type
// fails on every request, and both are better found here.
func (h *hub) AddHandler(command string, fn RawHandler, opts ...HandlerOption) error {
	if isSessionCommand(command) {
		return h.registry.Add(command, fn, opts...) // It says that the server handles it itself.
	}
	o := applyOptions(opts)
	probe := fmt.Sprintf(`{"seq":1,"type":"request","command":%q}`, command)
	msg, err := h.codec.DecodeMessage([]byte(probe))
	if msg == nil {
		var fieldErr *dap.DecodeProtocolMessageFieldError
		if errors.As(err, &fieldErr) {
			return fmt.Errorf("dapserver: cannot register a handler for %q: the codec does not know the command "+
				"(a custom request needs its message types in dapwire.NewCodec)", command)
		}
		return fmt.Errorf("dapserver: cannot register a handler for %q: %w", command, err)
	}
	if o.expects != nil && reflect.TypeOf(msg) != o.expects {
		return fmt.Errorf("dapserver: the handler of %q is written for %v, but the codec decodes %q into %T",
			command, o.expects, command, msg)
	}
	return h.registry.Add(command, fn, opts...)
}

// Handler returns the handler registered for command.
func (h *hub) Handler(command string) (handlerEntry, bool) { return h.registry.Lookup(command) }

// Hooks returns the lifecycle hooks.
func (h *hub) Hooks() *hooks { return h.hooks }

// Engine returns the engine.
func (h *hub) Engine() Engine { return h.engine }

// Codec returns the codec that decodes what the clients send. It is shared and
// read-only.
func (h *hub) Codec() *dap.Codec { return h.codec }

// Context is done when the hub is closed.
func (h *hub) Context() context.Context { return h.ctx }

// Sleep waits for d, or until the hub is closed.
func (h *hub) Sleep(d time.Duration) { h.sleep(h.ctx, d) }

// Token returns the session token. It is for the authentication of a client, and
// for nothing else: it is never logged.
func (h *hub) Token() []byte { return h.token }

// Go runs f on a goroutine that Wait waits for, unless the hub is closed. It
// reports whether it did.
func (h *hub) Go(f func()) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return false
	}
	h.wg.Go(f)
	return true
}

// Stderrf writes one line to the stderr writer of the configuration.
func (h *hub) Stderrf(format string, args ...any) {
	h.stderr.Line(fmt.Sprintf(format, args...))
}

// Logf logs an internal error.
func (h *hub) Logf(format string, args ...any) { h.logf(format, args...) }

// lineWriter writes whole lines to a writer that may not be safe for concurrent
// use, one Write per line.
type lineWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lineWriter) Line(text string) {
	if l.w == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = io.WriteString(l.w, text+"\n")
}

// peerName is how a peer is named in a log line.
func peerName(a net.Addr) string {
	if a == nil {
		return "unknown peer"
	}
	s := a.String()
	if s == "" {
		return a.Network() + " peer"
	}
	return s
}
