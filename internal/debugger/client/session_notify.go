package client

import "errors"

// ErrLagged is the Err of a Subscription that the session dropped because its
// subscriber did not take the notifications fast enough.
var ErrLagged = errors.New("client: the subscriber did not keep up with the notifications and was dropped")

// defaultNotificationBuffer is SessionConfig.NotificationBuffer when it is zero: a few
// seconds of the output of a program that prints all it can.
const defaultNotificationBuffer = 1 << 14

// Notification is what a Subscription delivers: one of the types below, which a
// subscriber tells apart with a type switch. A notification is made after the model
// has changed, so a subscriber that reads the session when it gets one sees that
// change, or a later one.
type Notification interface{ notification() }

type (
	// StateChanged: the run state changed. What the last stop showed (the selection, the
	// stack, the states of the coroutines) is gone from the one that leaves StateStopped.
	// A StateChanged for the state that the session is in already is a stop that has more
	// Breakpoints: the debuggee named a breakpoint that was added while the program ran,
	// and the stop outran the answer that gave its id.
	StateChanged struct{ State RunState }

	// Stopped: the program stopped, and the session has fetched what the stop shows: the
	// coroutines, the stack of the one that stopped, and the selection (the StateChanged
	// came first). Err is the first failure to fetch it, if there was one. It is not made
	// for a stop that the program has left by the time it is fetched.
	Stopped struct {
		Stop StopInfo
		Err  error
	}

	// SelectionChanged: the selection changed, or the selected stack was fetched.
	SelectionChanged struct{ Selection Selection }

	// Output: the program wrote, or the debuggee has a notice. Category is "stdout",
	// "stderr" or "console" (spec 13.4). It is not kept: a late subscriber misses it.
	Output struct{ Category, Text string }

	// BreakpointsChanged: the breakpoint list changed, or what the debuggee made of it.
	BreakpointsChanged struct{}

	// WatchesChanged: the watch expressions changed.
	WatchesChanged struct{}

	// ErrorFiltersChanged: the error filters that are on changed (SetErrorFilters).
	ErrorFiltersChanged struct{}

	// WatchpointRemoved: the debuggee removed a watchpoint by itself, because what it
	// watched is gone: the frame of the variable has exited, or its coroutine has ended
	// (spec 9.5). Breakpoint is the entry of the list as it was, with its hit count, and
	// the list does not have it any more. Reason says why, in words of the debuggee. A
	// BreakpointsChanged follows.
	WatchpointRemoved struct {
		Breakpoint Breakpoint
		Reason     string
	}

	// ModeChanged: the mode changed.
	ModeChanged struct{ Mode Mode }

	// CoroutineStarted and CoroutineExited: the thread events of the debuggee.
	CoroutineStarted struct{ ID int }
	CoroutineExited  struct{ ID int }

	// Disconnected: the connection ended. Err is ErrClosed if that was expected (this
	// session closed it, or the debuggee ended the session) and otherwise wraps
	// ErrConnectionLost. The StateChanged to StateDisconnected comes first, except
	// when the program had exited and the end was expected: the state stays the exit.
	Disconnected struct{ Err error }
)

func (StateChanged) notification()        {}
func (Stopped) notification()             {}
func (SelectionChanged) notification()    {}
func (Output) notification()              {}
func (BreakpointsChanged) notification()  {}
func (WatchesChanged) notification()      {}
func (ErrorFiltersChanged) notification() {}
func (WatchpointRemoved) notification()   {}
func (ModeChanged) notification()         {}
func (CoroutineStarted) notification()    {}
func (CoroutineExited) notification()     {}
func (Disconnected) notification()        {}

// Subscription is a front end's view of the notifications of a session. Create one
// with Session.Subscribe.
type Subscription struct {
	s   *Session
	ch  chan Notification
	err error // Why the session ended it, if it did. Guarded by s.mu.
}

// C returns the channel of the notifications, in the order the session made them. It
// is closed when the subscription ends: Unsubscribe, Session.Close, or ErrLagged.
func (sub *Subscription) C() <-chan Notification { return sub.ch }

// Err says why C was closed: ErrLagged if the session dropped the subscriber, and
// nil otherwise.
func (sub *Subscription) Err() error {
	sub.s.mu.Lock()
	defer sub.s.mu.Unlock()
	return sub.err
}

// Unsubscribe ends the subscription and closes C. It is safe to call more than once,
// and from the goroutine that receives the notifications.
func (sub *Subscription) Unsubscribe() {
	sub.s.mu.Lock()
	defer sub.s.mu.Unlock()
	sub.s.dropLocked(sub, nil)
}

// Subscribe returns a subscription to the notifications from now on. To have the
// current state without missing a change, subscribe first and then read the model:
// a change in between is delivered too.
//
// The session never waits for a subscriber, and never calls one. It puts each
// notification, with its lock held (so they are in the order of the changes), in the
// buffer of the subscription's channel (SessionConfig.NotificationBuffer), and the
// subscriber takes them on its own goroutine, from which it may call the session as
// it likes: nothing it does blocks the session or deadlocks with it. A subscriber
// that is so slow that the buffer is full when a notification comes is dropped
// instead: its channel is closed, its Err is ErrLagged, and it is for it to
// subscribe again and read the model. A subscription taken from a closed session
// is closed.
func (s *Session) Subscribe() *Subscription {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub := &Subscription{s: s, ch: make(chan Notification, s.bufSize)}
	if s.closed {
		close(sub.ch)
		return sub
	}
	s.subs[sub] = struct{}{}
	return sub
}

// notify delivers n to every subscription, and drops the ones that cannot take it.
// s.mu must be held.
func (s *Session) notify(n Notification) {
	for sub := range s.subs {
		select {
		case sub.ch <- n:
		default:
			s.dropLocked(sub, ErrLagged)
		}
	}
}

// dropLocked ends a subscription, with err as its Err. s.mu must be held.
func (s *Session) dropLocked(sub *Subscription, err error) {
	_, ok := s.subs[sub]
	if !ok {
		return
	}
	delete(s.subs, sub)
	sub.err = err
	close(sub.ch)
}
