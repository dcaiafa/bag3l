package client

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/filematch"
	"github.com/google/go-dap"
)

// SessionConfig is the input to NewSession. It is not retained.
type SessionConfig struct {
	// Conn is an attached connection, as Connect returns it. The session owns it from
	// NewSession on: it takes its events, and Close closes it.
	Conn *Conn

	// Mode is the mode the session starts in: ModeSource if it is not set.
	Mode Mode

	// NotificationBuffer is how many notifications a subscription holds before the
	// session drops it as too slow (see Subscribe). Zero means 16384.
	NotificationBuffer int
}

// Session is the debugging session that the front ends share (spec 14): what the
// debuggee has told, kept in a model that the accessors give out as snapshots, and the
// operations on the debuggee that keep the model right. Create one with NewSession,
// and close it with Close. It is safe for concurrent use. See the package
// documentation.
type Session struct {
	wg      sync.WaitGroup // The goroutine of the events of the connection.
	bufSize int            // The buffer of the channel of a subscription.
	hold    atomic.Pointer[applyHold]

	// bpMu is held for the whole of an operation that changes the breakpoint list and
	// sends it, so that the debuggee gets the sets in the order the list had them. It
	// is taken before mu, never after. It guards sent and failed too.
	bpMu   sync.Mutex
	sent   []bpGroup // The sets that were ever sent, or that a request was made for.
	failed []bpGroup // The sets whose last request failed: what the debuggee has in them is not known.

	// mu guards the fields below, and is held for every notification.
	mu         sync.Mutex
	conn       *Conn
	closed     bool
	gen        uint64 // The stop generation (see applyIfCurrent), from 1.
	state      RunState
	mode       Mode
	coroutines []Coroutine
	selection  Selection
	chosen     bool // The user selected in this stop: fetching the stop leaves the selection alone.
	stack      Stack
	stopIDs    []int                // The ids that the debuggee gave the breakpoints that the stop hit (hitBreakpointIds).
	stopData   []dapwire.DataChange // What a stop at data breakpoints changed (bag3l/status), by the debuggee's ids.
	sources    []dap.Source
	files      *filematch.Set    // The paths of sources, to find the file that a name stands for.
	texts      map[string]string // The text of the sources, by SHA-256.
	bps        []Breakpoint
	nextBP     int
	watches    []Watch
	nextWatch  int
	subs       map[*Subscription]struct{}

	// The error filters that are on (session_filters.go), and whether the debuggee of the
	// connection has them as they are: they are sent as the breakpoints are, with s.bpMu
	// held, and with the same rules for a connection that has ended.
	filters     []ErrorFilter
	filtersSent bool
}

// NewSession returns a session for the connection of cfg, and starts the goroutine
// that takes its events. It asks the debuggee for its list of sources, which works in
// any state, and nothing else: the program waits for Start, so that the breakpoints can
// be set first. The error filters are the defaults of the built-in client (runtime and
// uncaught on), which Start sends. On an error the caller still owns the connection.
func NewSession(ctx context.Context, cfg SessionConfig) (*Session, error) {
	if cfg.Conn == nil {
		return nil, errors.New("client: a session needs a connection")
	}
	sources, err := cfg.Conn.LoadedSources(ctx)
	if err != nil {
		return nil, fmt.Errorf("client: listing the sources: %w", err)
	}
	bufSize := cfg.NotificationBuffer
	if bufSize <= 0 {
		bufSize = defaultNotificationBuffer
	}
	s := &Session{
		bufSize:   bufSize,
		conn:      cfg.Conn,
		gen:       1,
		mode:      cfg.Mode,
		sources:   sources,
		files:     fileSet(sources),
		texts:     make(map[string]string),
		nextBP:    1,
		nextWatch: 1,
		subs:      make(map[*Subscription]struct{}),
		filters:   DefaultErrorFilters(),
	}
	s.wg.Go(func() { s.run(cfg.Conn) })
	return s, nil
}

// Close ends the session: it closes the connection (without telling the debuggee:
// Detach does), waits for the goroutine of the events, and closes every subscription.
// It is safe to call more than once and from any goroutine, it always has to be called,
// and it always returns nil.
func (s *Session) Close() error {
	s.mu.Lock()
	s.closed = true
	conn := s.conn
	s.mu.Unlock()

	_ = conn.Close() // Ends the requests that the goroutine of the events is waiting for.
	s.wg.Wait()

	s.mu.Lock()
	defer s.mu.Unlock()
	for sub := range s.subs {
		s.dropLocked(sub, nil)
	}
	return nil
}

// Reattach makes conn, a new attached connection, the session's: for a restart, or a
// reconnection. The connection that the session had is closed, the program is not
// started, what the last stop showed is gone, and the breakpoints are sent to the new
// debuggee: the sets that have a breakpoint, and also every set that the session has
// sent before, empty if the list has nothing for it now, and the function and the
// instruction sets, always. A debuggee that kept its state, as one does when the
// connection is lost, still has the breakpoints that were deleted since, and has to be
// told. The watch expressions, the mode, the sources fetched and the subscriptions
// stay. The caller calls Start next, as after NewSession. The breakpoints that cannot
// be sent are listed unverified, with the error as the message, and the errors are
// returned (the session is attached all the same).
//
// The error filters are sent to the new debuggee too: it has none on, or the ones that the
// last client left, and takes the session's, whatever they are. If they cannot be sent that
// is an error of Reattach as well, and Start sends them again.
//
// If the sources cannot be listed the session stays disconnected, and conn is the
// caller's. So it is if Close is called while they are listed: the session is not
// revived, the error is ErrSessionClosed, and conn is not closed, by Close or by
// Reattach.
func (s *Session) Reattach(ctx context.Context, conn *Conn) error {
	s.bpMu.Lock()
	defer s.bpMu.Unlock()
	s.mu.Lock()
	closed, old := s.closed, s.conn
	s.mu.Unlock()
	if closed {
		return ErrSessionClosed
	}
	_ = old.Close()
	s.wg.Wait() // The goroutine of the old connection has reported its end.

	sources, err := conn.LoadedSources(ctx)
	if err != nil {
		return fmt.Errorf("client: listing the sources: %w", err)
	}
	s.mu.Lock()
	if s.closed {
		// Close ran while the sources were listed: it has closed the connection that the
		// session had, and is waiting for its goroutine, or has returned. Nothing may start
		// one now, or take conn, which nothing would close.
		s.mu.Unlock()
		return ErrSessionClosed
	}
	s.conn, s.sources, s.files, s.coroutines = conn, sources, fileSet(sources), nil
	s.filtersSent = false
	s.gen++
	s.leaveStop()
	for i := range s.bps {
		s.bps[i].forget()
	}
	s.setState(RunState{Kind: StateNotStarted})
	s.notify(BreakpointsChanged{})
	groups := s.reattachGroupsLocked()
	s.wg.Go(func() { s.run(conn) })
	s.mu.Unlock()
	return errors.Join(s.syncAll(ctx, conn, groups), s.sendFiltersLocked(ctx, conn))
}

// Start ends the configuration (spec 13.1): it sends the error filters, if the debuggee
// does not have them, and then the debuggee starts the program, if it was waiting, and
// tells the state it is in. If the filters cannot be sent the program is not started, and
// Start can be called again. The program is running when Start returns,
// unless the events that follow have taken it to a stop or to its exit already (the
// debuggee of a client that attached again may be in either), or unless Reattach made
// the session another debuggee's meanwhile: that one has not been started, and the
// state is that of a session that has not.
func (s *Session) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.state.Kind != StateNotStarted {
		err := s.stateErrorLocked("start")
		s.mu.Unlock()
		return err
	}
	conn, gen := s.conn, s.gen
	s.mu.Unlock()

	err := s.sendFilters(ctx, conn)
	if err != nil {
		return err
	}
	err = conn.ConfigurationDone(ctx)
	if err != nil {
		return err
	}
	// Whatever changed the state or the connection since made a new generation.
	s.applyIfCurrent(gen, func() {
		s.gen++
		s.setState(RunState{Kind: StateRunning})
	})
	return nil
}

// Conn returns the connection, for the requests that are not about the model: the code
// requests, bag3l/status. The ones about a stop go through Query, which knows when
// their answers are stale, and the ones that run the program through the session. It
// is another connection after Reattach.
func (s *Session) Conn() *Conn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
}

// State returns the run state.
func (s *Session) State() RunState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.clone()
}

// Mode returns the mode.
func (s *Session) Mode() Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode
}

// SetMode changes the mode.
func (s *Session) SetMode(m Mode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mode != m {
		s.mode = m
		s.notify(ModeChanged{Mode: m})
	}
}

// Sources returns the files that the program was compiled from, as the debuggee lists
// them, with their checksums and source references.
func (s *Session) Sources() []dap.Source {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]dap.Source, len(s.sources))
	for i, src := range s.sources {
		out[i] = cloneSource(src)
	}
	return out
}

// SourceText returns the text of a source (one of a frame, a breakpoint or Sources). The
// text is always the debuggee's (spec 14), and is kept by the SHA-256 of the source: a
// file is fetched once whatever its path or reference is, and a debuggee that was
// restarted with another version of it is asked again. A source that was fetched is
// returned when the connection has ended.
func (s *Session) SourceText(ctx context.Context, src dap.Source) (string, error) {
	key := ""
	for _, sum := range src.Checksums {
		if sum.Algorithm == "SHA256" {
			key = sum.Checksum
		}
	}
	s.mu.Lock()
	text, ok := s.texts[key]
	conn := s.conn
	s.mu.Unlock()
	if ok && key != "" {
		return text, nil
	}
	text, err := conn.Source(ctx, src)
	if err != nil {
		return "", err
	}
	if key != "" {
		s.mu.Lock()
		s.texts[key] = text
		s.mu.Unlock()
	}
	return text, nil
}

// Query runs f, which makes requests about the stopped program on the connection
// (scopes, variables, the stack of another coroutine, evaluations). It fails with a
// *StateError if the program is not stopped. If the program ran while f did, what f
// was told is out of date (the references it used are void), and Query returns
// ErrStale: f's results are to be dropped. An error of f is returned as it is.
func (s *Session) Query(ctx context.Context, f func(ctx context.Context, conn *Conn) error) error {
	ref, err := s.needStop("query")
	if err != nil {
		return err
	}
	err = f(ctx, ref.conn)
	if err != nil {
		return err
	}
	if !s.current(ref.gen) {
		return ErrStale
	}
	return nil
}

// stopRef is the stop that an operation was started in.
type stopRef struct {
	conn   *Conn
	gen    uint64
	thread int // The selected coroutine, or the one that the stop is for.
}

// needStop returns the stop that the program is in, or a *StateError if it is not in one.
func (s *Session) needStop(op string) (stopRef, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Kind != StateStopped {
		return stopRef{}, s.stateErrorLocked(op)
	}
	thread := s.selection.Coroutine
	if thread == 0 {
		thread = s.state.Stop.CoroutineID
	}
	return stopRef{conn: s.conn, gen: s.gen, thread: thread}, nil
}

// stateErrorLocked returns the *StateError for the state now. s.mu must be held.
func (s *Session) stateErrorLocked(op string) error {
	return &StateError{Op: op, State: s.state.clone()}
}

// current reports whether the program is still in the stop of generation gen.
func (s *Session) current(gen uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gen == gen
}

// applyIfCurrent runs apply, with the lock held, if the program is still in the stop
// whose generation gen is, and says whether it did. It is the rule that keeps a stale
// answer out of the model. Everything that ends a stop (a resume, a new stop, the
// exit, the end of the connection) makes a new generation, so what was asked of one
// stop and is answered in a later state is dropped. So does Reattach, which makes the
// session another debuggee's: the answer to a Start that began with the old one is
// dropped as well.
func (s *Session) applyIfCurrent(gen uint64, apply func()) bool {
	s.holdApply()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen {
		return false
	}
	apply()
	return true
}

// The operations that run the program ask for the selected coroutine (or the one that
// the stop is for), and a successful one makes the program running at once, with what
// the stop showed gone: the debuggee's continued event, which follows, finds it so. They
// fail with a *StateError unless the program is stopped.

// Continue resumes the program.
func (s *Session) Continue(ctx context.Context) error {
	return s.resumeWith("continue", func(c *Conn, thread int) error { return c.Continue(ctx, thread) })
}

// Next steps over, by granularity (spec 8).
func (s *Session) Next(ctx context.Context, g Granularity) error {
	return s.resumeWith("next", func(c *Conn, thread int) error { return c.Next(ctx, thread, g) })
}

// StepIn steps into, by granularity.
func (s *Session) StepIn(ctx context.Context, g Granularity) error {
	return s.resumeWith("step", func(c *Conn, thread int) error { return c.StepIn(ctx, thread, g) })
}

// StepOut steps out of the frame that the coroutine is in.
func (s *Session) StepOut(ctx context.Context) error {
	return s.resumeWith("finish", func(c *Conn, thread int) error { return c.StepOut(ctx, thread, GranularityStatement) })
}

// resumeWith sends a request that resumes the program and, if it succeeds, ends the stop.
func (s *Session) resumeWith(op string, send func(c *Conn, thread int) error) error {
	ref, err := s.needStop(op)
	if err != nil {
		return err
	}
	err = send(ref.conn, ref.thread)
	if err != nil {
		return err
	}
	s.resume(ref.gen)
	return nil
}

// Pause stops the program at the next instruction it can, and does nothing if it is
// stopped already. The stop is told as the others are. Pause, Terminate and Detach are
// the requests of that name on the connection (Conn.Pause, Conn.Terminate and
// Conn.Detach): the program ending, and the connection with it, follow as events.
func (s *Session) Pause(ctx context.Context) error { return s.Conn().Pause(ctx, 0) }

// Terminate asks the debuggee to end the program (the kill command).
func (s *Session) Terminate(ctx context.Context) error { return s.Conn().Terminate(ctx) }

// Detach disconnects, leaving the program running.
func (s *Session) Detach(ctx context.Context) error { return s.Conn().Detach(ctx) }
