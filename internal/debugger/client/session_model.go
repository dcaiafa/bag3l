package client

import (
	"errors"
	"fmt"
	"slices"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// The errors of the session, besides those of errors.go.
var (
	// ErrStale is the error of a request that was made about a stop and answered after
	// the program ran again: its answer is out of date, and the session dropped it.
	ErrStale = errors.New("client: the program ran while the request was in flight, and its answer is out of date")

	// ErrSessionClosed is the error of Reattach on a closed session, or on one that is
	// closed while it works: the connection that it was given is the caller's.
	ErrSessionClosed = errors.New("client: the session is closed")

	// The errors of the operations that name a coroutine, a frame or a breakpoint that
	// the session does not have. They are wrapped.
	ErrNoSuchCoroutine  = errors.New("no such coroutine")
	ErrNoSuchFrame      = errors.New("no such frame")
	ErrNoSuchBreakpoint = errors.New("no such breakpoint")
)

// StateKind is the kind of a RunState.
type StateKind int

// The kinds of RunState.
const (
	StateNotStarted   StateKind = iota // Attached, and the program waits for Start (spec 13.1).
	StateRunning                       // The program runs, or is on its way to a stop.
	StateStopped                       // RunState.Stop says why.
	StateExited                        // RunState.ExitCode is the exit code.
	StateDisconnected                  // The connection ended: RunState.Err says how.
)

var stateNames = [...]string{"not started", "running", "stopped", "exited", "disconnected"}

func (k StateKind) String() string {
	if k < 0 || int(k) >= len(stateNames) {
		return fmt.Sprintf("StateKind(%d)", int(k))
	}
	return stateNames[k]
}

// RunState is where the program is, as far as the session knows. Only the field of
// its Kind means anything.
type RunState struct {
	Kind     StateKind
	Stop     StopInfo // StateStopped.
	ExitCode int      // StateExited: 0 for a clean exit and 1 for any error (spec 5).
	Err      error    // StateDisconnected: ErrClosed, or an error that wraps ErrConnectionLost.
}

func (r RunState) clone() RunState {
	r.Stop = r.Stop.clone()
	return r
}

// StopInfo is why the program stopped: the stopped event (spec 13.4).
type StopInfo struct {
	// Reason is that of the event: "entry", "step", "breakpoint", "function
	// breakpoint", "instruction breakpoint", "data breakpoint", "exception" or "pause".
	Reason      string
	Description string // Description and Text are the event's: a stop for an error fills them in.
	Text        string
	CoroutineID int   // The coroutine the stop is reported for.
	Breakpoints []int // The ids (Breakpoint.ID) of the breakpoints that were hit.

	// Exception says which error the program stopped at, and which filter stopped it, for
	// a stop with the reason "exception". The session fetches it with the rest of what a
	// stop shows (Stopped), so it is nil before that is done, and when it could not be.
	Exception *ExceptionInfo

	// Changes say what changed, for a stop with the reason "data breakpoint": a change for
	// each watchpoint that was hit, in the order of Breakpoints, with the value that the
	// location had and the one it has. The session fetches them with the rest of what a
	// stop shows (Stopped), so they are nil before that is done, and when they could not
	// be (Description and Text have what the debuggee wrote of them in the event).
	Changes []DataChange
}

func (i StopInfo) clone() StopInfo {
	i.Breakpoints = slices.Clone(i.Breakpoints)
	if i.Exception != nil {
		exception := *i.Exception
		i.Exception = &exception
	}
	i.Changes = slices.Clone(i.Changes)
	return i
}

// DataValue is the value that a watched location had at an instant, as the debuggee
// renders it (spec 10.2). It is text of the program, which a front end sanitizes.
type DataValue struct {
	// Absent says that the location had no value then: an entry of a map that was not
	// there, or was deleted, and an index past the end of a list.
	Absent bool

	// Value is the summary of the value, and Type its type name. Both are empty if Absent.
	Value string
	Type  string
}

// DataChange is a change that a stop at a data breakpoint is for (spec 9.5): a location
// that the program changed, and its value before the instruction that did it and after.
type DataChange struct {
	// Breakpoint is the id of the watchpoint in the list (Breakpoint.ID). It is 0 if the
	// list has none: the debuggee named a watchpoint that this session does not know.
	Breakpoint int

	// Expr is what the watchpoint watches, as the debuggee names it: "n", "xs[2]". It is
	// text of the program, or of the user.
	Expr string

	// Old and New are the values before and after.
	Old, New DataValue
}

// StateError is the error of an operation that the run state does not allow: one that
// needs a stop while the program runs, one that needs a program that has started.
// It wraps the class of the state (ErrNotStopped, ErrNotStarted, ErrExited), or, when
// the connection has ended, its error (ErrClosed, ErrConnectionLost), so errors.Is
// tells which.
type StateError struct {
	Op    string   // The operation: "continue", "frame" and so on.
	State RunState // The state that refused it.
}

func (e *StateError) Error() string {
	if e.State.Kind == StateDisconnected {
		return fmt.Sprintf("%s: not connected: %v", e.Op, e.State.Err)
	}
	why := [...]string{"has not started", "is running", "is stopped", "has exited"}
	return e.Op + ": the program " + why[e.State.Kind]
}

func (e *StateError) Unwrap() error {
	switch e.State.Kind {
	case StateNotStarted:
		return ErrNotStarted
	case StateRunning:
		return ErrNotStopped
	case StateExited:
		return ErrExited
	case StateDisconnected:
		return e.State.Err
	}
	return nil
}

// Mode decides what the unqualified stepping keys do and which views are shown (spec
// 14). The session only keeps it.
type Mode int

// The modes.
const (
	ModeSource Mode = iota
	ModeIL
)

func (m Mode) String() string {
	if m == ModeIL {
		return "il"
	}
	return "source"
}

// Granularity is the granularity of a step (spec 8).
type Granularity = dap.SteppingGranularity

// The granularities.
const (
	GranularityStatement   Granularity = "statement"
	GranularityLine        Granularity = "line"
	GranularityInstruction Granularity = "instruction"
)

// Coroutine is a coroutine of the program, which is a thread of DAP.
type Coroutine struct {
	ID   int
	Name string // "main", or "co <id>: <entry function>" once a stop has named it.

	// What the last stop showed (spec 12.1), empty after the program has run since:
	// the state (a dapwire.CoroutineState constant), the native function a blocked
	// coroutine is in, the function it started with, and its innermost frame of Bag3l
	// code.
	State     string
	BlockedIn string
	Entry     string
	Top       *dap.StackFrame

	// Exited is set by the thread event of the end of the coroutine. The next stop's
	// list does not have it.
	Exited bool
}

// Selection is the coroutine and frame that the commands that need a frame use.
type Selection struct {
	Coroutine int // 0 while there is no stop.
	Frame     int // An index into Stack.Frames: 0 is the innermost.
}

// Stack is the call stack of the selected coroutine.
type Stack struct {
	Coroutine int
	Frames    []dap.StackFrame // The innermost first. The debuggee gives at most 10,000.
	Total     int              // The number of frames that the stack has.
}

// Watch is a watch expression (the display command).
type Watch struct {
	ID   int
	Expr string
}

// coroutinesOf converts the list of bag3l/coroutines.
func coroutinesOf(list []dapwire.CoroutineInfo) []Coroutine {
	out := make([]Coroutine, len(list))
	for i, c := range list {
		out[i] = Coroutine{ID: c.ID, Name: c.Name, State: c.State, BlockedIn: c.BlockedIn, Entry: c.Entry}
		if c.Top != nil {
			top := *c.Top
			out[i].Top = &top
		}
	}
	return out
}

// topBag3lFrame returns the index of the innermost frame of Bag3l code, which is the
// one that a stop selects: native frames on top are skipped (spec 14). A native
// frame has no source and is presented as subtle (spec 13.3).
func topBag3lFrame(frames []dap.StackFrame) int {
	i := slices.IndexFunc(frames, func(f dap.StackFrame) bool { return f.PresentationHint != "subtle" })
	return max(i, 0)
}

// The clones are what the snapshots return, so that they share nothing with the
// session. Only the fields that the debuggee fills in are copied deeply.
func cloneSource(src dap.Source) dap.Source {
	src.Checksums = slices.Clone(src.Checksums)
	return src
}

func cloneFrame(f dap.StackFrame) dap.StackFrame {
	if f.Source != nil {
		src := cloneSource(*f.Source)
		f.Source = &src
	}
	return f
}

func cloneFrames(frames []dap.StackFrame) []dap.StackFrame {
	out := slices.Clone(frames)
	for i := range out {
		out[i] = cloneFrame(out[i])
	}
	return out
}
