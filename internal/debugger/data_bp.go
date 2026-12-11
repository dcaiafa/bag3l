package debugger

import (
	"errors"
	"fmt"
)

// This file is the data breakpoints of the engine, the watchpoints (specs/debugger.md,
// section 9.5): the types a caller sees. A watchpoint stops the program when the value of
// a location changes. The rest of it is in files of the same prefix:
//
//   - data_bp_target.go: how a location is found, from a variable of the data view
//     (WatchTargetOfChild) and from the text of an lvalue (WatchTargetOfExpr);
//   - data_bp_ops.go: the operations that set, add and enable watchpoints;
//   - data_bp_table.go: the registry of the enabled watchpoints that the breakpoint table
//     keeps, which is what the hook reads;
//   - data_bp_loc.go: where a location is, how its value is read, and when two values are
//     the same;
//   - data_bp_hook.go: what OnTrap does for them: noticing a change, the stop, and the
//     lifetime of a watchpoint.
//
// # What is a watchpoint
//
// A breakpoint of the kind BreakpointData. It has an id from the sequence that every
// breakpoint shares, can be disabled and deleted like the others, counts its hits, and
// is deleted by ClearBreakpoints with the rest, which is what a detaching debugger calls.
// The rules at the top of spec 9 hold for it: a request that cannot be made is a
// watchpoint that is not verified, with a message; a replacement keeps the id, the
// enabled flag and the hit count of a request that was there; ids are never reused; a
// hit while a debugger evaluation runs or while the program is being terminated is
// neither reported nor counted.
//
// What it watches is a WatchTarget, which the engine finds while the program is stopped:
// a local variable, a parameter, a capture, a global, an element of a list or an entry of
// a map. A client asks for it (WatchTargetOfChild, WatchTargetOfExpr), which says when a
// location cannot be watched, keeps it, and gives it back to set the watchpoint
// (SetDataBreakpoints, AddDataBreakpoint), as the dataBreakpointInfo and
// setDataBreakpoints of DAP are.
//
// # What a change is
//
// Change detection, not write detection (spec 9.5). After an instruction the engine
// compares the value of every enabled watchpoint's location with the one it last saw:
// with == for the types that have it (ints, floats, bools, strings, times, durations; so
// writing 1 over 1 is not a change, and 1 over 1.0 neither), and with identity for every
// other. A list that a watched variable holds is the same list when its contents change:
// mutating the contents is not a change of the variable, and a client watches the element.
// A location that has no value, an entry that was deleted or an index past the end of a
// list, has the value "absent", and the change to or from it is a change like any other.
//
// The comparison costs a little at every instruction that could have changed something,
// and nothing at the others, so it is made only after an instruction that was a store
// (OpStore*, OpInitLocal, OpInitGlobal) or a call (OpCall, and the two instructions that
// run an iterator, OpMakeIter and OpArrayExpandElemNoPop: they call code), and at the
// moments where the engine cannot tell what ran: when another coroutine runs (the
// native function that the last instruction called blocked, or started one), when a frame
// returned (a native function that called back into the program goes on after the
// callback), when a function starts (a native function that calls back again), and for
// the first instruction after a stop, which may have been executed with no trap before
// it (a breakpoint) or after the debugger changed the program.
//
// A coroutine other than the one that found the location can make the change: the hook
// runs for every coroutine, and the stop is the stop of the coroutine that was running
// when the comparison found it, which is the one that ran the instruction (unless a
// native function changed something and went to sleep in the same call, and the coroutine
// that runs next finds it). It is reported after that instruction: the program is
// stopped before the next one, with the old and the new value in StopInfo.Data.
//
// The value that a stop reports is the one that the debugger sees at the stop, and what
// the debugger itself changes while it is stopped (an evaluation, setVariable) is not a
// change of the program: the engine looks again at every watchpoint when the stop ends,
// if the debugger may have written, and takes what it finds as the value to compare with.
//
// # Lifetime
//
//   - A parameter or a local that no closure captured is in its frame, and the watchpoint
//     is removed when the frame exits, with a WatchpointRemoved event (the client is told
//     with a breakpoint event). The VM gives a frame no id, so the frame is recognized by
//     the coroutine, the depth, the function, the generator and the base of its slots, and
//     a function that starts at the depth of the frame is a new frame. It is noticed when
//     the coroutine runs its next instruction, or when it exits. A frame of a generator's
//     body is a frame like any: it exits at a yield.
//   - A variable in a box (a lifted local or parameter, and a capture) is watched through
//     the box, and outlives its frame.
//   - A global is watched until the watchpoint is deleted.
//   - An element or an entry holds on to its list or map, which stays alive as long as the
//     watchpoint does.
//
// A watchpoint that is disabled is not looked at: it costs nothing, and the frame of a
// variable it watches can exit with nobody noticing. A later call of the same function at the
// same depth has a frame that cannot be told from it, which is the VM's doing: it gives a
// frame no id. So the engine does not follow a disabled watchpoint on a variable in a
// frame, and notes the stop that disabled it. It can be enabled again in that stop, when the
// engine reads the location afresh. After the program has run it cannot: the engine takes the
// frame as gone, whether it is or not, and removes the watchpoint then, with the event of any
// other that goes (SetBreakpointEnabled returns an error that matches ErrNoSuchBreakpoint).
// A client that wants the variable asks for it again, in the stop it is in: a replacement
// (SetDataBreakpoints) that has a target for the same variable gives the watchpoint the
// target, keeping its id, its enabled flag and its hit count, and it is a disabled one of
// this stop. The same goes for a watchpoint that was not verified because it was asked for
// with the target of a stop that was over. Any other watchpoint is enabled by reading its
// location afresh, which a box, a global, a list and a map do not lose with the frame.
//
// A local of a generator that is suspended is not a location of the program that a
// watchpoint can have: it is refused.
//
// # The debug trap
//
// The VM calls OnTrap before every instruction while the debug trap is set, which is the
// price of a watchpoint (the cost of a hook call per instruction, expected to be several
// times slower than running freely, which the UI says). The trap is set exactly while a
// step is in progress, a request waits for the world to stop, the entry stop is pending, or
// at least one enabled watchpoint exists, and clear otherwise: syncTrapLocked is the one
// place that decides, and everything that changes what it depends on calls it, so that a
// step that ends does not clear the trap under a watchpoint and a watchpoint that is deleted
// does not clear it under a step. A function that runs in a stop calls it when it returns
// (execute). While the program is being terminated the watchpoints are not looked at, and
// do not hold the trap.
//
// # When a change meets a step
//
// The entry stop, a step that ends and a pause are stops that the user is told about, and
// they come first: when a change is found at the instruction boundary where one of them
// stops, the stop that was reached first is the one reported and the change is neither
// reported nor counted, as for a breakpoint that is at the instruction they stop at (spec
// 9). The watchpoint takes the new value as the one to compare with, so the change is not
// reported a second time. A request that only waits for a safepoint is not such a stop,
// and the change answers it, as a breakpoint does.

// WatchKind says what a WatchTarget is.
type WatchKind int

const (
	// WatchLocal is a local variable.
	WatchLocal WatchKind = iota + 1

	// WatchParam is a parameter of a function.
	WatchParam

	// WatchCapture is a variable that a function captured from an enclosing one.
	WatchCapture

	// WatchGlobal is a global variable of a package.
	WatchGlobal

	// WatchElement is an element of a list.
	WatchElement

	// WatchEntry is an entry of a map.
	WatchEntry
)

// String returns the lower case name of the kind: "local", "parameter", "capture",
// "global", "element" or "entry".
func (k WatchKind) String() string {
	switch k {
	case WatchLocal:
		return "local"
	case WatchParam:
		return "parameter"
	case WatchCapture:
		return "capture"
	case WatchGlobal:
		return "global"
	case WatchElement:
		return "element"
	case WatchEntry:
		return "entry"
	default:
		return fmt.Sprintf("WatchKind(%d)", int(k))
	}
}

// WatchTarget is a location of the program that can be watched, as WatchTargetOfChild and
// WatchTargetOfExpr find it. It is a plain value, immutable and comparable, that a caller
// keeps between asking whether a location can be watched and setting the watchpoint
// (SetDataBreakpoints). The zero value is no location.
//
// A target in a frame (a parameter or a local that no closure captured) is good for the
// stop it was found in: the frame can be told from a later one that has the same function
// only while the program does not run, so a watchpoint that is set with such a target after
// the program ran is not verified. The other kinds are good for as long as the program
// runs.
type WatchTarget struct {
	loc   watchLoc
	epoch uint64
	kind  WatchKind
	desc  string
	scope string
}

// IsZero reports whether the target is the zero value, which is no location.
func (t WatchTarget) IsZero() bool {
	return t.loc.Kind == 0
}

// Kind says what the target is.
func (t WatchTarget) Kind() WatchKind {
	return t.kind
}

// Description is what a client shows for the target: the text that names the location,
// the name of a variable, `xs[2]`, `cfg.retries`, or what the user typed. It is text of the
// program or of the user, to be sanitized before it is shown.
func (t WatchTarget) Description() string {
	return t.desc
}

// Scope says where the location is, in words: "local of main", "parameter of add",
// "capture of <lambda>", "global of main", "element of a list", "entry of a map".
func (t WatchTarget) Scope() string {
	return t.scope
}

// info returns what a listing of breakpoints says of the target.
func (t WatchTarget) info() *WatchInfo {
	return &WatchInfo{Kind: t.kind, Description: t.desc, Scope: t.scope}
}

// WatchInfo says what a data breakpoint watches. It is plain data that every copy of the
// breakpoint shares, so it must not be changed.
type WatchInfo struct {
	// Kind, Description and Scope are those of the WatchTarget.
	Kind        WatchKind
	Description string
	Scope       string
}

// ErrNotWatchable is what a NotWatchableError matches: the location cannot be watched.
// Test for it with errors.Is, and read the reason with errors.As.
var ErrNotWatchable = errors.New("debugger: the location cannot be watched")

// NotWatchableError is the error of WatchTargetOfChild and WatchTargetOfExpr for a location
// that is not one of those that can be watched: a function, an import, a pseudo-variable,
// a local of a suspended generator, an element of a string, an expression that is not a
// variable, an element or an entry. Reason says why, in words that a client can show
// as they are. It matches ErrNotWatchable.
type NotWatchableError struct {
	Reason string
}

// Error returns the reason, after what is wrong.
func (e *NotWatchableError) Error() string {
	return "debugger: the location cannot be watched: " + e.Reason
}

// Is says that the error is ErrNotWatchable.
func (e *NotWatchableError) Is(target error) bool {
	return target == ErrNotWatchable
}

// notWatchable returns the error for a location that cannot be watched, for the reason
// that the format and the arguments make.
func notWatchable(format string, args ...any) error {
	return &NotWatchableError{Reason: fmt.Sprintf(format, args...)}
}

// DataValue is the value of a watched location at an instant, as a client shows it.
type DataValue struct {
	// Absent says that the location had no value then: an entry of a map that was not there
	// (or was deleted), an index past the end of a list. Value and Type are empty.
	Absent bool

	// Value is the summary of the value (spec 10.2, Summary), and Type its type name.
	Value string
	Type  string
}

// DataChange is one change that a stop with the reason StopDataBreakpoint reports: the
// watchpoint, what it watches, and the value the location had before the instruction that
// changed it and the one it has now.
type DataChange struct {
	// ID is the id of the watchpoint, and Description what it watches.
	ID          BreakpointID
	Description string

	// Old and New are the values before and after.
	Old, New DataValue
}

// WatchpointRemoved is sent when the engine removes a watchpoint by itself, because what
// it watched is gone: the frame of the variable has exited, or its coroutine has ended
// (spec 9.5). The watchpoint is not in the table any more when the event is delivered.
// A client tells its user, which is what the breakpoint event of DAP is for.
type WatchpointRemoved struct {
	// Breakpoint is the watchpoint as it was when it was removed: its id, what it watched
	// (Watch) and how often it had been hit.
	Breakpoint Breakpoint

	// Reason says why, in words.
	Reason string
}

func (WatchpointRemoved) isEvent() {}

func (w WatchpointRemoved) String() string {
	return fmt.Sprintf("WatchpointRemoved{%d %s}", w.Breakpoint.ID, w.Reason)
}
