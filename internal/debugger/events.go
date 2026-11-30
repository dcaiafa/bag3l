package debugger

import (
	"fmt"
	"runtime/debug"
)

// StopReason says why the program stopped. The String of each is the reason
// string of the DAP stopped event (spec 13.4).
type StopReason int

const (
	// StopEntry is the stop at the first statement the program executes, which
	// Start(StartOptions{StopOnEntry: true}) asks for (spec 8, "Entry").
	StopEntry StopReason = iota + 1

	// StopPause is the stop that Pause asks for.
	StopPause

	// StopStep is the end of a step (step.go): StepInto, StepOver or StepOut.
	StopStep

	// StopBreakpoint is a hit of a source breakpoint (breakpoints.go). When
	// breakpoints of several kinds are hit at once, a source breakpoint decides the
	// reason, then a function breakpoint, then an instruction breakpoint.
	StopBreakpoint

	// StopFunctionBreakpoint is a hit of a function breakpoint, and of no source
	// breakpoint.
	StopFunctionBreakpoint

	// StopInstructionBreakpoint is a hit of an instruction breakpoint, and of no
	// source or function breakpoint.
	StopInstructionBreakpoint

	// StopDataBreakpoint is a hit of a watchpoint (data_bp.go): after the instruction that
	// changed a watched location. StopInfo.Data has the old and the new values.
	StopDataBreakpoint

	// StopException is a stop at an error that one of the error filters is on for
	// (err_bp.go): at the raise site, before the error unwinds anything. StopInfo.Error
	// describes the error.
	StopException
)

// String returns the reason as the DAP names it: "entry", "pause", "step",
// "breakpoint", "function breakpoint", "instruction breakpoint", "data
// breakpoint" or "exception".
func (r StopReason) String() string {
	switch r {
	case StopEntry:
		return "entry"
	case StopPause:
		return "pause"
	case StopStep:
		return "step"
	case StopBreakpoint:
		return "breakpoint"
	case StopFunctionBreakpoint:
		return "function breakpoint"
	case StopInstructionBreakpoint:
		return "instruction breakpoint"
	case StopDataBreakpoint:
		return "data breakpoint"
	case StopException:
		return "exception"
	default:
		return fmt.Sprintf("StopReason(%d)", int(r))
	}
}

// StopInfo describes a stop of the program, as WhileStopped and CurrentStop give
// it. The Stopped event carries the same.
type StopInfo struct {
	// Reason is why the program stopped.
	Reason StopReason

	// CoroutineID is the coroutine that hit the stop, the one that was running:
	// its fiber is parked inside the hook that stopped the world. When the stop is
	// Idle there is no such coroutine, and it is a coroutine that is blocked in a
	// native function instead (the lowest id of those, or of the ready ones if none
	// is blocked), as spec 7.5 has it.
	CoroutineID uint32

	// Idle says that no coroutine was running when the world stopped: every one of
	// them was blocked in a native function, and the stop took effect at once. A
	// coroutine that is blocked then can become ready while the program is stopped,
	// when its native function returns, so the state it was reported in can be
	// stale (spec 7.5).
	Idle bool

	// HitBreakpointIDs are the breakpoints that caused the stop, in ascending
	// order: every enabled breakpoint that is bound to the instruction the program
	// stopped before, of whatever kind. It is nil for a stop that no breakpoint
	// caused (and is the hitBreakpointIds of the DAP stopped event). The slice is
	// shared by every copy of the stop and of its event, and must not be changed.
	HitBreakpointIDs []BreakpointID

	// Error describes the error that the program stopped at, for a stop with the reason
	// StopException, and is nil for every other. It is shared by every copy of the stop
	// and of its event, and must not be changed.
	Error *ErrorInfo

	// Data has the changes that the program stopped for, one for each watchpoint of
	// HitBreakpointIDs and in the same order, for a stop with the reason
	// StopDataBreakpoint, and is nil for every other. It is shared by every copy of the
	// stop and of its event, and must not be changed.
	Data []DataChange
}

// Event is something the engine reports: the events of the debuggee's life, in
// the order they happened. The concrete types are Stopped, Continued,
// CoroutineStarted, CoroutineExited, WatchpointRemoved, Exited and Terminated. The set
// is closed: only this package implements Event.
type Event interface {
	isEvent()
	String() string
}

// Stopped is sent when the world stops for a reason the user sees: a pause, the
// entry, a breakpoint, and later steps. All coroutines are stopped (spec 8:
// all-stop). A stop that only makes room for a safepoint (AtSafepoint) is not
// reported. HitBreakpointIDs is set for the stops that breakpoints cause, Error for a
// stop at an error and Data for a stop at a change of a watched location, as for
// StopInfo.
type Stopped struct {
	Reason           StopReason
	CoroutineID      uint32
	Idle             bool
	HitBreakpointIDs []BreakpointID
	Error            *ErrorInfo
	Data             []DataChange
}

// Info returns the stop as a StopInfo.
func (s Stopped) Info() StopInfo { return StopInfo(s) }

// Continued is sent when a stop that was reported with Stopped ends, whatever
// ends it: Continue, or Terminate resuming the program so that the error gets
// delivered. CoroutineID is the coroutine that had stopped.
type Continued struct {
	CoroutineID uint32
}

// CoroutineStarted is sent when a coroutine starts, the main one included, before
// it runs its first instruction. The main coroutine is 1.
type CoroutineStarted struct {
	ID uint32
}

// CoroutineExited is sent when a coroutine ends, after its function has finished.
// Err is the error it ended with, nil if it ended normally.
type CoroutineExited struct {
	ID  uint32
	Err error
}

// Exited is sent when VM.Run returns, after every coroutine has exited. Err is
// the error that Run returned, which is nil when the program ended normally: the
// embedder maps it to an exit code. errors.Is(Err, ErrTerminated) says that
// Terminate ended the program.
type Exited struct {
	Err error
}

// Terminated is always the last event, and it is sent exactly once, after
// Exited. Nothing follows it: the engine's event goroutine ends once it has been
// delivered.
type Terminated struct{}

func (Stopped) isEvent()          {}
func (Continued) isEvent()        {}
func (CoroutineStarted) isEvent() {}
func (CoroutineExited) isEvent()  {}
func (Exited) isEvent()           {}
func (Terminated) isEvent()       {}

func (s Stopped) String() string {
	idle := ""
	if s.Idle {
		idle = " idle"
	}
	hits := ""
	if len(s.HitBreakpointIDs) > 0 {
		hits = fmt.Sprintf(" hit=%v", s.HitBreakpointIDs)
	}
	return fmt.Sprintf("Stopped{%v co=%d%s%s}", s.Reason, s.CoroutineID, idle, hits)
}

func (c Continued) String() string {
	return fmt.Sprintf("Continued{co=%d}", c.CoroutineID)
}

func (c CoroutineStarted) String() string {
	return fmt.Sprintf("CoroutineStarted{%d}", c.ID)
}

func (c CoroutineExited) String() string {
	return fmt.Sprintf("CoroutineExited{%d %s}", c.ID, errWord(c.Err))
}

func (e Exited) String() string {
	return fmt.Sprintf("Exited{%s}", errWord(e.Err))
}

func (Terminated) String() string { return "Terminated{}" }

// errWord shortens an error for the String of an event: its first line, or "ok"
// when there is none.
func errWord(err error) string {
	if err == nil {
		return "ok"
	}
	msg := err.Error()
	for i := range len(msg) {
		if msg[i] == '\n' {
			return msg[:i]
		}
	}
	return msg
}

// Event delivery.
//
// The engine emits an event with the engine lock held, so that the order of the
// events is the order of the state changes that caused them, and delivers it
// from a goroutine of its own, with no lock held, so that a consumer is free to
// call any engine method from its handler. Between the two is an unbounded
// queue, which is what keeps a slow or absent consumer from stalling the VM: a
// hook emits by appending a record to a slice, and the VM never waits for a
// delivery. The memory the queue uses is the only back-pressure: nothing is
// dropped, not the coroutine events either, so a consumer that stops reading
// while the program starts coroutines in a loop makes the queue grow without
// bound. The records are plain structs, and are turned into the public Event
// values only on the delivery goroutine, so emitting does not allocate except
// when the queue grows.

type eventKind uint8

const (
	evStopped eventKind = iota + 1
	evContinued
	evCoroutineStarted
	evCoroutineExited
	evExited
	evTerminated
	evWatchpointRemoved
)

// eventRec is an emitted event, before it is given its public type.
type eventRec struct {
	kind eventKind
	stop StopInfo // Stopped; the coroutine of Continued.
	id   uint32   // CoroutineStarted, CoroutineExited.
	err  error    // CoroutineExited, Exited.

	removed *WatchpointRemoved // WatchpointRemoved.
}

func (r eventRec) event() Event {
	switch r.kind {
	case evStopped:
		return Stopped(r.stop)
	case evContinued:
		return Continued{CoroutineID: r.stop.CoroutineID}
	case evCoroutineStarted:
		return CoroutineStarted{ID: r.id}
	case evCoroutineExited:
		return CoroutineExited{ID: r.id, Err: r.err}
	case evExited:
		return Exited{Err: r.err}
	case evTerminated:
		return Terminated{}
	case evWatchpointRemoved:
		return *r.removed
	default:
		panic(fmt.Sprintf("debugger: unknown event kind %d", r.kind))
	}
}

// emitLocked queues an event for delivery. e.mu must be held. It never blocks.
// Without a handler (Config.OnEvent) there is nobody to deliver to, and nothing
// is queued.
func (e *Engine) emitLocked(r eventRec) {
	if e.onEvent == nil {
		return
	}
	e.evMu.Lock()
	e.evq = append(e.evq, r)
	e.evMu.Unlock()

	if !e.dispatching {
		// The goroutine starts with the first event, so that an engine that never
		// sees a program run leaves no goroutine behind. It ends after Terminated.
		e.dispatching = true
		go e.dispatch()
	}
	select {
	case e.evWake <- struct{}{}:
	default:
	}
}

// dispatch is the delivery goroutine. It calls the handler for every event, in
// order, one at a time, with no lock held, and ends after it has delivered
// Terminated.
func (e *Engine) dispatch() {
	e.dispatcherID.Store(goid())
	for {
		// Take everything that is queued at once. The queue gets the spare slice,
		// which is empty, so that the slice being delivered and the one being
		// appended to never share an array.
		e.evMu.Lock()
		batch := e.evq
		if len(batch) > 0 {
			e.evq = e.evSpare
			e.evSpare = nil
		}
		e.evMu.Unlock()

		if len(batch) == 0 {
			<-e.evWake
			continue
		}
		for _, r := range batch {
			e.deliver(r.event())
			if r.kind == evTerminated {
				// Terminated is the last event: OnExit emits nothing after it, so
				// the rest of the batch is empty.
				<-e.exitFinished
				close(e.done)
				return
			}
		}
		clear(batch)
		e.evMu.Lock()
		e.evSpare = batch[:0]
		e.evMu.Unlock()
	}
}

// deliver calls the handler, and survives a panic in it: it is reported to
// Config.Logf, and the events that follow are delivered all the same.
func (e *Engine) deliver(ev Event) {
	defer func() {
		r := recover()
		if r != nil {
			e.logf("the event handler panicked on %v: %v\n%s", ev, r, debug.Stack())
		}
	}()
	e.onEvent(ev)
}
