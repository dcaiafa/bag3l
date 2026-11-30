package tuitest

import (
	"context"
	"fmt"
	"path"
	"slices"
	"sync"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/google/go-dap"
)

// Call is a call that was made to the fake session: the name of the method, and its arguments
// except the context.
type Call struct {
	Op   string
	Args []any
}

// Gate holds the calls of a method of the fake session until it is opened: Session.Gate makes it.
// A call that waits at a gate is "in flight", which is how a test keeps a request on its way
// while the program runs.
type Gate struct {
	open chan struct{}
	once sync.Once
}

// Open lets the calls go: those that wait, and those that come after.
func (g *Gate) Open() { g.once.Do(func() { close(g.open) }) }

// Session is a fake debugging session, which satisfies tui.Session. Its state is what a test sets:
// Stop, Run, Exit and Disconnect move the run state the way the real session does, with the
// notifications that it makes; SetStack, SetCoroutines and SetSource give the data of a stop; the
// calls of the application are recorded (Calls), refused if the state of the session says so (the
// steps need a stop, as the real ones), and can be made to fail (Fail), to wait (Gate) or to take
// time (SetLatency). It is safe for concurrent use.
//
// The notifications go to the subscriptions that Subscribe makes, each a channel as the real
// session's are, which drops the subscriber that does not take them (client.ErrLagged) when its
// buffer is full (SetNotificationBuffer). The synchronous Harness does not wait on a channel:
// SubscribeManual makes the session keep the notifications for it (TakeNotifications).
type Session struct {
	mu         sync.Mutex
	state      client.RunState
	mode       client.Mode
	coroutines []client.Coroutine
	selection  client.Selection
	stack      client.Stack
	stackTotal int // Stack().Total, if it is more than the frames that SetStack gave: see SetStackTotal.
	sources    []dap.Source
	texts      map[string]string // The text of the sources, by path.
	bps        []client.Breakpoint
	nextBP     int
	watches    []client.Watch
	nextWatch  int
	filters    []client.ErrorFilter
	gen        uint64 // The stop generation: it moves when the program runs, stops, or ends.
	conn       *client.Conn

	calls    []Call
	failures map[string]error
	gates    map[string]*Gate
	latency  time.Duration
	parked   chan *Gate // A token for each call that reaches a gate that is closed.

	subs         []*subscription
	bufSize      int
	subscribes   int
	unsubscribes int
	emitted      int
	manual       bool
	queue        []client.Notification
}

var _ tui.Session = (*Session)(nil)

// NewSession returns a session of a program that has not started (client.StateNotStarted), in
// source mode, with no coroutines, frames, sources or breakpoints, and with the error filters that
// a session starts with (client.DefaultErrorFilters).
func NewSession() *Session {
	return &Session{
		texts:     make(map[string]string),
		nextBP:    1,
		nextWatch: 1,
		filters:   client.DefaultErrorFilters(),
		failures:  make(map[string]error),
		gates:     make(map[string]*Gate),
		parked:    make(chan *Gate, 64),
		bufSize:   1 << 14,
	}
}

// The state of the program. Each of these moves the generation, and tells what the real session
// tells: the state first, and for a stop the selection and then the Stopped notification, which the
// real session makes when it has fetched what the stop shows.

// Stop puts the program in a stop. The coroutine is that of info (1 if it has none), and the frame
// is the first of the stack that is not a native one. Each breakpoint of the list that info names, by
// its id (StopInfo.Breakpoints), has one more hit, as the real session counts the stops that name a
// breakpoint (client.Breakpoint.Hits), and no notification tells that the list changed: a front end
// reads the hits when it reads the stop.
func (s *Session) Stop(info client.StopInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if info.CoroutineID == 0 {
		info.CoroutineID = 1
	}
	for i := range s.bps {
		if slices.Contains(info.Breakpoints, s.bps[i].ID) {
			s.bps[i].Hits++
		}
	}
	s.gen++
	s.state = client.RunState{Kind: client.StateStopped, Stop: info}
	s.emit(client.StateChanged{State: s.state})
	frame := slices.IndexFunc(s.stack.Frames, func(f dap.StackFrame) bool { return f.PresentationHint != "subtle" })
	s.selection = client.Selection{Coroutine: info.CoroutineID, Frame: max(frame, 0)}
	s.stack.Coroutine = info.CoroutineID
	s.emit(client.SelectionChanged{Selection: s.selection})
	s.emit(client.Stopped{Stop: info})
}

// Run puts the program in the running state, with what the last stop showed gone.
func (s *Session) Run() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leaveStop(client.RunState{Kind: client.StateRunning})
}

// Exit puts the program in the state of one that has exited with the code.
func (s *Session) Exit(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leaveStop(client.RunState{Kind: client.StateExited, ExitCode: code})
}

// Disconnect puts the session in the state of one whose connection ended with err, which should
// wrap client.ErrConnectionLost or be client.ErrClosed.
func (s *Session) Disconnect(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leaveStop(client.RunState{Kind: client.StateDisconnected, Err: err})
	s.emit(client.Disconnected{Err: err})
}

func (s *Session) leaveStop(st client.RunState) {
	s.gen++
	s.state = st
	s.selection, s.stack, s.stackTotal = client.Selection{}, client.Stack{}, 0
	s.emit(client.StateChanged{State: st})
}

// Emit makes a notification that nothing in the state of the session goes with, such as output of
// the program.
func (s *Session) Emit(n client.Notification) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emit(n)
}

// emit delivers a notification, as the real session does: to each subscription whose buffer has
// room, and drops the others. s.mu must be held.
func (s *Session) emit(n client.Notification) {
	s.emitted++
	if s.manual {
		s.queue = append(s.queue, n)
	}
	for _, sub := range slices.Clone(s.subs) {
		select {
		case sub.ch <- n:
		default:
			s.drop(sub, client.ErrLagged)
		}
	}
}

// drop ends a subscription. s.mu must be held.
func (s *Session) drop(sub *subscription, err error) {
	i := slices.Index(s.subs, sub)
	if i < 0 {
		return
	}
	s.subs = slices.Delete(s.subs, i, i+1)
	sub.err = err
	close(sub.ch)
}

// The data of the session.

// SetStack sets the frames of the stack of the selected coroutine, innermost first. They are what
// the next Stop selects from.
func (s *Session) SetStack(frames ...dap.StackFrame) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stack = client.Stack{Coroutine: s.selection.Coroutine, Frames: slices.Clone(frames), Total: len(frames)}
}

// SetStackTotal says that the stack of the stop has total frames, which is Stack().Total, when that is
// more than the frames that SetStack gave: the real session fetches the first of them, and the front end
// says how many it has not got. It is the stop's, as the frames are, and ends when the program runs.
func (s *Session) SetStackTotal(total int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stackTotal = total
}

// SetCoroutines sets the list of coroutines.
func (s *Session) SetCoroutines(list ...client.Coroutine) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.coroutines = slices.Clone(list)
}

// SetSource makes a file of the program, with its text.
func (s *Session) SetSource(file, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sources = append(s.sources, dap.Source{Name: path.Base(file), Path: file})
	s.texts[file] = text
}

// SetConn sets the connection that Query gives to its function, and that Conn returns, which is nil:
// a test that needs the requests of the debuggee makes a client.Conn of its own.
func (s *Session) SetConn(conn *client.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conn = conn
}

// The behavior of the calls.

// Fail makes the calls of a method, such as "Next" or "Query", return err, until it is called again
// with nil.
func (s *Session) Fail(op string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures[op] = err
}

// Gate makes the calls of a method wait until the gate is opened, and returns it. The harness knows
// a call that waits at a gate, and does not wait for it (see Harness.Release).
func (s *Session) Gate(op string) *Gate {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := &Gate{open: make(chan struct{})}
	s.gates[op] = g
	return g
}

// SetLatency makes every call that sends a request take d, which is time that a test in a synctest
// bubble does not wait for.
func (s *Session) SetLatency(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.latency = d
}

// SetNotificationBuffer sets how many notifications a subscription made after it holds before the
// session drops it with client.ErrLagged: 16,384 by default.
func (s *Session) SetNotificationBuffer(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bufSize = n
}

// Calls returns the calls that were made to the session, in order.
func (s *Session) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// CallsOf returns the calls of one method.
func (s *Session) CallsOf(op string) []Call {
	var out []Call
	for _, c := range s.Calls() {
		if c.Op == op {
			out = append(out, c)
		}
	}
	return out
}

// Emitted returns how many notifications the session has made since it was made, whether or not
// anything was subscribed to hear them: a test that runs the application in a real program waits
// until the program has received as many as the session made (Program.Settle).
func (s *Session) Emitted() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emitted
}

// Subscribes returns how many subscriptions were made.
func (s *Session) Subscribes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.subscribes
}

// Unsubscribes returns how many times a subscription was ended with Unsubscribe: what the
// application does when it ends (App.Close).
func (s *Session) Unsubscribes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unsubscribes
}

// call records a call, and does what it takes to make the request: it is refused if it needs a
// stop and the program is not stopped, takes the latency, waits at its gate, and fails if the test
// said so. It returns the generation of the stop that it was made in.
func (s *Session) call(ctx context.Context, op string, needStop bool, args ...any) (uint64, error) {
	s.mu.Lock()
	s.calls = append(s.calls, Call{Op: op, Args: args})
	gen, st, gate, latency, failure := s.gen, s.state, s.gates[op], s.latency, s.failures[op]
	s.mu.Unlock()
	if needStop && st.Kind != client.StateStopped {
		return gen, &client.StateError{Op: op, State: st}
	}
	if latency > 0 {
		select {
		case <-time.After(latency):
		case <-ctx.Done():
			return gen, ctx.Err()
		}
	}
	if gate != nil {
		select {
		case <-gate.open:
		default:
			select { // The harness is told that a call waits, and does not wait for it.
			case s.parked <- gate:
			default:
			}
			select {
			case <-gate.open:
			case <-ctx.Done():
				return gen, ctx.Err()
			}
		}
	}
	return gen, failure
}

// record records a call that sends no request.
func (s *Session) record(op string, args ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, Call{Op: op, Args: args})
}

// The methods of tui.Session.

func (s *Session) State() client.RunState {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.state
	st.Stop.Breakpoints = slices.Clone(st.Stop.Breakpoints)
	return st
}

func (s *Session) Mode() client.Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode
}

func (s *Session) SetMode(m client.Mode) {
	s.record("SetMode", m)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mode != m {
		s.mode = m
		s.emit(client.ModeChanged{Mode: m})
	}
}

func (s *Session) Coroutines() []client.Coroutine {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.coroutines)
}

func (s *Session) Selection() client.Selection {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.selection
}

func (s *Session) Stack() client.Stack {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.stack
	st.Frames = slices.Clone(st.Frames)
	st.Total = max(st.Total, s.stackTotal)
	return st
}

func (s *Session) SelectedFrame() (dap.StackFrame, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.selection.Coroutine == 0 || s.selection.Frame >= len(s.stack.Frames) {
		return dap.StackFrame{}, false
	}
	return s.stack.Frames[s.selection.Frame], true
}

func (s *Session) SelectCoroutine(ctx context.Context, id int) error {
	_, err := s.call(ctx, "SelectCoroutine", true, id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.ContainsFunc(s.coroutines, func(c client.Coroutine) bool { return c.ID == id }) {
		return fmt.Errorf("%w: %d", client.ErrNoSuchCoroutine, id)
	}
	s.selection = client.Selection{Coroutine: id}
	s.emit(client.SelectionChanged{Selection: s.selection})
	return nil
}

func (s *Session) SelectFrame(index int) error {
	s.record("SelectFrame", index)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Kind != client.StateStopped {
		return &client.StateError{Op: "frame", State: s.state}
	}
	if index < 0 || index >= len(s.stack.Frames) {
		return fmt.Errorf("%w: %d", client.ErrNoSuchFrame, index)
	}
	s.selection.Frame = index
	s.emit(client.SelectionChanged{Selection: s.selection})
	return nil
}

func (s *Session) Sources() []dap.Source {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.sources)
}

func (s *Session) SourceText(ctx context.Context, src dap.Source) (string, error) {
	_, err := s.call(ctx, "SourceText", false, src.Path)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	text, ok := s.texts[src.Path]
	if !ok {
		return "", fmt.Errorf("tuitest: no source %q (Session.SetSource)", src.Path)
	}
	return text, nil
}

// Conn returns the connection that SetConn gave, or nil.
func (s *Session) Conn() *client.Conn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
}

func (s *Session) Query(ctx context.Context, f func(ctx context.Context, conn *client.Conn) error) error {
	gen, err := s.call(ctx, "Query", true)
	if err != nil {
		return err
	}
	s.mu.Lock()
	conn := s.conn
	s.mu.Unlock()
	err = f(ctx, conn)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen {
		return client.ErrStale
	}
	return nil
}

// resume is what a call that runs the program does: the program runs.
func (s *Session) resume(ctx context.Context, op string, args ...any) error {
	_, err := s.call(ctx, op, true, args...)
	if err != nil {
		return err
	}
	s.Run()
	return nil
}

func (s *Session) Continue(ctx context.Context) error { return s.resume(ctx, "Continue") }

func (s *Session) Next(ctx context.Context, g client.Granularity) error {
	return s.resume(ctx, "Next", g)
}

func (s *Session) StepIn(ctx context.Context, g client.Granularity) error {
	return s.resume(ctx, "StepIn", g)
}

func (s *Session) StepOut(ctx context.Context) error { return s.resume(ctx, "StepOut") }

// Pause is recorded, and nothing more: the stop that it asks for is the test's to make (Stop).
func (s *Session) Pause(ctx context.Context) error {
	_, err := s.call(ctx, "Pause", false)
	return err
}

func (s *Session) Breakpoints() []client.Breakpoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.bps)
}

func (s *Session) add(ctx context.Context, op string, b client.Breakpoint, args ...any) (client.Breakpoint, error) {
	_, err := s.call(ctx, op, false, args...)
	if err != nil {
		return client.Breakpoint{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b.ID, b.Enabled, b.Verified = s.nextBP, true, true
	s.nextBP++
	s.bps = append(s.bps, b)
	s.emit(client.BreakpointsChanged{})
	return b, nil
}

func (s *Session) AddSourceBreakpoint(ctx context.Context, file string, line, column int) (client.Breakpoint, error) {
	b := client.Breakpoint{Kind: client.SourceBreakpoint, File: file, Line: line, Column: column, Bound: client.Location{File: file, Line: line, Column: column}}
	return s.add(ctx, "AddSourceBreakpoint", b, file, line, column)
}

func (s *Session) AddFunctionBreakpoint(ctx context.Context, name string) (client.Breakpoint, error) {
	return s.add(ctx, "AddFunctionBreakpoint", client.Breakpoint{Kind: client.FunctionBreakpoint, Function: name}, name)
}

func (s *Session) AddInstructionBreakpoint(ctx context.Context, address string) (client.Breakpoint, error) {
	b := client.Breakpoint{Kind: client.InstructionBreakpoint, Address: address, Bound: client.Location{Address: address}}
	return s.add(ctx, "AddInstructionBreakpoint", b, address)
}

func (s *Session) AddDataBreakpoint(ctx context.Context, req client.DataBreakpointRequest) (client.Breakpoint, error) {
	b := client.Breakpoint{Kind: client.DataBreakpoint, Expr: req.Expr, Description: req.Description}
	return s.add(ctx, "AddDataBreakpoint", b, req)
}

// Unbind makes the breakpoint one that the debuggee could not bind, as the real session lists such a
// breakpoint: not verified, with the message that the debuggee gave, and bound nowhere. It tells that
// the list changed. The fake binds every breakpoint that it is given, where it was asked for it, and
// this is how a test makes one that is not.
func (s *Session) Unbind(id int, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.bps, func(b client.Breakpoint) bool { return b.ID == id })
	if i < 0 {
		return fmt.Errorf("%w: %d", client.ErrNoSuchBreakpoint, id)
	}
	s.bps[i].Verified, s.bps[i].Message, s.bps[i].Bound = false, message, client.Location{}
	s.emit(client.BreakpointsChanged{})
	return nil
}

// change applies f to the breakpoints with the ids, and tells that the list changed.
func (s *Session) change(ctx context.Context, op string, ids []int, f func(list []client.Breakpoint, i int) []client.Breakpoint) error {
	_, err := s.call(ctx, op, false, ids)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		i := slices.IndexFunc(s.bps, func(b client.Breakpoint) bool { return b.ID == id })
		if i < 0 {
			return fmt.Errorf("%w: %d", client.ErrNoSuchBreakpoint, id)
		}
		s.bps = f(s.bps, i)
	}
	s.emit(client.BreakpointsChanged{})
	return nil
}

func (s *Session) EnableBreakpoints(ctx context.Context, ids ...int) error {
	return s.change(ctx, "EnableBreakpoints", ids, func(l []client.Breakpoint, i int) []client.Breakpoint {
		l[i].Enabled = true
		return l
	})
}

func (s *Session) DisableBreakpoints(ctx context.Context, ids ...int) error {
	return s.change(ctx, "DisableBreakpoints", ids, func(l []client.Breakpoint, i int) []client.Breakpoint {
		l[i].Enabled = false
		return l
	})
}

func (s *Session) DeleteBreakpoints(ctx context.Context, ids ...int) error {
	return s.change(ctx, "DeleteBreakpoints", ids, func(l []client.Breakpoint, i int) []client.Breakpoint {
		return slices.Delete(l, i, i+1)
	})
}

func (s *Session) ClearBreakpoints(ctx context.Context) error {
	_, err := s.call(ctx, "ClearBreakpoints", false)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bps = nil
	s.emit(client.BreakpointsChanged{})
	return nil
}

func (s *Session) AddWatch(expr string) client.Watch {
	s.record("AddWatch", expr)
	s.mu.Lock()
	defer s.mu.Unlock()
	w := client.Watch{ID: s.nextWatch, Expr: expr}
	s.nextWatch++
	s.watches = append(s.watches, w)
	s.emit(client.WatchesChanged{})
	return w
}

func (s *Session) RemoveWatch(id int) bool {
	s.record("RemoveWatch", id)
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.watches, func(w client.Watch) bool { return w.ID == id })
	if i < 0 {
		return false
	}
	s.watches = slices.Delete(s.watches, i, i+1)
	s.emit(client.WatchesChanged{})
	return true
}

func (s *Session) Watches() []client.Watch {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.watches)
}

func (s *Session) ErrorFilters() []client.ErrorFilter {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.filters)
}

// SetErrorFilters replaces the set, as the real session does: in the order of
// client.AllErrorFilters, a filter that is listed twice is on once, and a value that is not a filter
// fails with an error that wraps client.ErrNoSuchErrorFilter and changes nothing. It works in every
// state, and tells the subscribers if the set changed.
func (s *Session) SetErrorFilters(ctx context.Context, filters ...client.ErrorFilter) error {
	_, err := s.call(ctx, "SetErrorFilters", false, filters)
	if err != nil {
		return err
	}
	for _, f := range filters {
		if !f.Valid() {
			return fmt.Errorf("%w: %q", client.ErrNoSuchErrorFilter, string(f))
		}
	}
	var set []client.ErrorFilter
	for _, f := range client.AllErrorFilters() {
		if slices.Contains(filters, f) {
			set = append(set, f)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Equal(s.filters, set) {
		s.filters = set
		s.emit(client.ErrorFiltersChanged{})
	}
	return nil
}

// The subscriptions.

// subscription is a subscription of the fake session: a channel, or none for a manual one.
type subscription struct {
	s   *Session
	ch  chan client.Notification
	err error
}

func (sub *subscription) C() <-chan client.Notification { return sub.ch }

func (sub *subscription) Err() error {
	sub.s.mu.Lock()
	defer sub.s.mu.Unlock()
	return sub.err
}

func (sub *subscription) Unsubscribe() {
	sub.s.mu.Lock()
	defer sub.s.mu.Unlock()
	sub.s.unsubscribes++
	sub.s.drop(sub, nil)
}

// Subscribe makes a subscription to the notifications from now on, as the real session's does: a
// channel with a buffer, which is closed with the error client.ErrLagged if it fills. It is
// Config.Subscribe for an application that runs in a real Bubble Tea program.
func (s *Session) Subscribe() tui.Subscription {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subscribes++
	sub := &subscription{s: s, ch: make(chan client.Notification, s.bufSize)}
	s.subs = append(s.subs, sub)
	return sub
}

// SubscribeManual counts a subscription that has no channel, so that an application that is given
// it listens to nothing, and keeps the notifications for TakeNotifications: it is Config.Subscribe
// for the synchronous harness.
func (s *Session) SubscribeManual() tui.Subscription {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subscribes++
	s.manual = true
	return &subscription{s: s}
}

// TakeNotifications returns the notifications that were made since the last call, for a session
// that was subscribed to with SubscribeManual.
func (s *Session) TakeNotifications() []client.Notification {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.queue
	s.queue = nil
	return out
}
