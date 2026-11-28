package dapserver

import (
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/google/go-dap"
)

var (
	// ErrStarted is returned by Start when it has been called already.
	ErrStarted = errors.New("dapserver: the server was started already")

	// ErrClosed is returned by Start after Close.
	ErrClosed = errors.New("dapserver: the server is closed")
)

// Server is the debuggee's end of the debugger protocol: it listens, accepts one
// client at a time, authenticates it, and maps the requests it sends onto the
// engine and onto the handlers that handler groups register. See the package
// documentation.
type Server struct {
	hub      *hub
	listener net.Listener
	cleanup  func()
	warning  string // The warning for a non-loopback address, or "".
	startup  string // The startup line.

	mu      sync.Mutex
	started bool

	closeOnce sync.Once
	closeErr  error
}

// New creates a server, and opens its listener. It validates the configuration,
// resolves the address, reads or generates the token and opens the socket, in that
// order, so that every error shows up here, before the program runs. It does not
// print anything, accept anything or start a goroutine: Start does. If it fails, it
// has left nothing behind: no socket, no file, no goroutine.
//
// The engine's events reach the server through Config.Events, which New attaches
// to, last, so that nothing is attached to a server that failed to open. A
// listener that the caller gave (Config.Listener) belongs to the server only if
// New succeeds: when it fails it is left open, for the caller to close.
func New(cfg Config) (*Server, error) {
	if cfg.Engine == nil {
		return nil, errors.New("dapserver: no engine")
	}
	if (cfg.Addr == "") == (cfg.Listener == nil) {
		return nil, errors.New("dapserver: exactly one of Addr and Listener is required")
	}

	var addr Address
	if cfg.Addr != "" {
		var err error
		addr, err = ParseAddress(cfg.Addr)
		if err != nil {
			return nil, fmt.Errorf("dapserver: %w", err)
		}
	}

	var token string
	generated := cfg.TokenFile == ""
	if generated {
		var err error
		token, err = generateToken()
		if err != nil {
			return nil, fmt.Errorf("dapserver: %w", err)
		}
	} else {
		var err error
		token, err = readTokenFile(cfg.TokenFile)
		if err != nil {
			return nil, fmt.Errorf("dapserver: %w", err)
		}
	}

	h := newHub(hubConfig{
		engine: cfg.Engine,
		prog:   cfg.Program,
		token:  token,
		stderr: cfg.Stderr,
		logf:   cfg.Logf,
		sleep:  cfg.Sleep,
	})
	s := &Server{hub: h}

	err := registerStatus(s, cfg.Engine, h.prog)
	if err != nil {
		h.Close()
		return nil, err
	}

	opened := false // Whether New opened the listener, and so must close it if it fails.
	if cfg.Listener != nil {
		s.listener = cfg.Listener
		s.cleanup = func() {}
	} else {
		ln, cleanup, err := openListener(addr)
		if err != nil {
			h.Close()
			return nil, err
		}
		s.listener = ln
		s.cleanup = cleanup
		opened = true
	}

	if cfg.Events != nil {
		err = cfg.Events.Attach(h.HandleEvent)
		if err != nil {
			if opened {
				_ = s.listener.Close()
				s.cleanup()
			}
			h.Close()
			return nil, err
		}
	}

	bound := s.listener.Addr()
	if !loopbackAddr(bound) && isTCP(bound) {
		s.warning = fmt.Sprintf("bag3l: warning: debugger listening on %s, which is not a loopback address: "+
			"anyone who can reach it and has the token controls this process", bound)
	}
	s.startup = "bag3l: debugger listening on " + endpoint(bound)
	if generated {
		s.startup += " token=" + token
	}
	return s, nil
}

// Start prints the startup line and starts accepting connections, on a goroutine
// of the server's. For an address that is not loopback it first prints a line of
// warning, so the startup line is the last of the two. Each is one line on
// Config.Stderr, and the startup line, which is how the client learns the
// address and the token, is exactly
//
//	bag3l: debugger listening on ADDR token=TOKEN
//
// where ADDR is the bound address (the port is the real one if 0 was asked for,
// and a Unix socket is unix:PATH) and ` token=TOKEN` is there only when the
// server generated the token: a token read from a file is never printed. Start
// returns ErrStarted if it was called already, and ErrClosed after Close.
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return ErrStarted
	}
	if s.hub.Closed() {
		return ErrClosed
	}
	if s.warning != "" {
		s.hub.Stderrf("%s", s.warning)
	}
	s.hub.Stderrf("%s", s.startup)
	if !s.hub.Go(s.acceptLoop) {
		return ErrClosed
	}
	s.started = true
	return nil
}

// Addr returns the address that the server listens on, with a port that is the
// real one if 0 was asked for: a *net.TCPAddr, or, for a Unix socket, a
// *net.UnixAddr with the path of the socket. It is valid from New on, and after
// Close.
func (s *Server) Addr() net.Addr { return s.listener.Addr() }

// Close stops accepting, closes the connection of the client that is attached or
// authenticating and of every one that is being refused, waits for the goroutines
// of the server to end, and removes the socket file of a Unix socket. It does not
// run the lifecycle hooks, and does not touch the engine: the program goes on.
// It is safe to call more than once and from several goroutines, and every call
// returns when everything has ended. It waits for the handlers that are running,
// which are told that their context is done: one that does not watch it holds
// Close up.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		s.hub.Close()
		err := s.listener.Close()
		if err != nil && !errors.Is(err, net.ErrClosed) {
			s.closeErr = err
		}
		s.hub.Wait()
		s.cleanup()
	})
	return s.closeErr
}

// Handle registers a handler for command: see Register, which is how handlers
// are normally written, and for what makes it fail.
func (s *Server) Handle(command string, h RawHandler, opts ...HandlerOption) error {
	return s.hub.AddHandler(command, h, opts...)
}

// OnAttach registers f to be called when a client attaches, after its token has
// been accepted and before the response to attach is sent. The 10 seconds of the
// phase before attach are over by then, and the rules of an attached client are in
// force: a slow hook delays the response to attach, and does not make it fail. The
// hooks of a kind are called in the order they were registered, on the goroutine of
// the connection, one at a time: they never overlap the hooks of another session,
// since the slot is held while they run. A hook must not call Close or wait for a
// session to end. A hook that panics is logged, and the others run.
func (s *Server) OnAttach(f func(*Session)) { s.hub.Hooks().Add(hookAttach, f) }

// OnDetach registers f to be called when the client detaches cleanly: it sent
// disconnect without terminateDebuggee. It is called before the program is
// resumed, which is where the breakpoint handlers remove every breakpoint and
// watchpoint (spec 5), and after the handlers of the session have ended: the
// requests that waited were dropped, and the one that was running was told to stop
// (the context of the session, which is done by the time the hook runs) and has
// returned. So no handler of the session runs while the hook does, and none starts
// after it: a setBreakpoints cannot undo what the hook removed. See OnAttach for the
// rest.
func (s *Server) OnDetach(f func(*Session)) { s.hub.Hooks().Add(hookDetach, f) }

// OnConnectionLost registers f to be called when a session ends in any way but a
// clean detach: the connection was lost without a disconnect (end of stream, a
// reset, a framing error, a message that cannot be handled), or it was closed after
// the client asked for the program to end. The state of the debugger and of the
// program is preserved: a stopped program stays stopped and nothing is removed, and
// a hook has nothing to undo but what belonged to the connection itself (the
// forwarding of output). It is called after the handlers of the session have
// returned (their context is done), as OnDetach is. It is not called when the
// server is closed. See OnAttach for the rest.
func (s *Server) OnConnectionLost(f func(*Session)) { s.hub.Hooks().Add(hookLost, f) }

// SendEvent sends ev to the attached client, if there is one: it is how a handler
// group reports what the engine's events do not carry (a breakpoint that changed,
// output). It is ordered like the events the server forwards: after the response
// to the request being handled, and after the client has finished configuring. It
// does nothing when no client is attached. It only queues the event, which a
// goroutine of the session writes: it never waits for the client, so it may be
// called from any goroutine, the VM's too. A client that does not read for 30
// seconds, or lets 65536 events pile up, has its connection closed.
func (s *Server) SendEvent(ev dap.EventMessage) {
	c := s.hub.Attached()
	if c == nil {
		return
	}
	ob := c.currentOutbox()
	if ob == nil {
		return
	}
	ob.Event(ev, nil)
}

// acceptLoop accepts connections until the listener is closed. A connection is
// admitted in the order it is accepted, after any pause that a failed attempt
// started.
func (s *Server) acceptLoop() {
	var backoff time.Duration
	for {
		nc, err := s.listener.Accept()
		if err != nil {
			if s.hub.Closed() || errors.Is(err, net.ErrClosed) {
				return
			}
			// Probably a lack of file descriptors: it can clear. Wait, and try again.
			if backoff == 0 {
				backoff = 5 * time.Millisecond
				s.hub.Logf("dapserver: accept: %v", err)
			} else {
				backoff = min(2*backoff, time.Second)
			}
			s.hub.Sleep(backoff)
			if s.hub.Closed() {
				return
			}
			continue
		}
		backoff = 0

		c := newClientConn(s.hub, nc)
		s.hub.Admit(c, c.Serve)
	}
}

// loopbackAddr reports whether a is a loopback address.
func loopbackAddr(a net.Addr) bool {
	tcp, ok := a.(*net.TCPAddr)
	return ok && tcp.IP.IsLoopback()
}

// isTCP reports whether a is a TCP address: the addresses that the warning for
// an address that is not loopback is about.
func isTCP(a net.Addr) bool {
	_, ok := a.(*net.TCPAddr)
	return ok
}

// endpoint formats a listening address as ADDR, the form that the startup line
// has and that clients are given.
func endpoint(a net.Addr) string {
	if a.Network() == "unix" {
		return "unix:" + a.String()
	}
	return a.String()
}
