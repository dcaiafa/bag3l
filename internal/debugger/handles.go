package debugger

import (
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the handle table: how the data view of a stopped program
// (frames.go, scopes.go, variables.go) names what it hands out. A DAP client
// refers to a frame by a frameId and to a collection of variables by a
// variablesReference, both small positive integers that are good until the
// program runs again (spec 13.3, "Handles"); the table is what they are
// numbers of.
//
// # Ids
//
// One counter numbers both: a FrameID and a Handle are two types of the same
// int, drawn from one sequence that only grows, for the life of the engine. An id
// is never given out twice, so one from an earlier stop can never name something
// in a later one: when a stop ends, Invalidate moves base up to next, and every id
// below base is stale, whatever the table holds now. That is what makes a handle
// from before a resume fail with ErrStaleHandle, and not resolve against the new
// stop, which is the one thing a generation number would have given too and with
// no encoding in the id.
//
// An id is allocated when something asks for it (Frames, Scopes, Children), and
// the same frame, scope or child gets the same id every time it is asked for
// within one stop, so a client that fetches a stack twice sees the same frameIds
// and one that expands a node twice sees the same references.
//
// # What it holds
//
// An entry is what is needed to find the thing again when the id is used, and no
// pointer into a stack: a frame is a coroutine id and an index (the inspection
// API's own handles resolve on every call, and the table keeps that property); a
// scope is a frame and a kind. A collection that lives on the heap (a list, a map,
// a closure, an error, a box, a value of a type that the program created) is held as
// the value itself, since the value is the thing the id stands for and reaches the
// same cells whatever the stacks do.
//
// # Locking
//
// The table has no lock of its own. Everything that touches it runs as a function
// of WhileStopped, which the goroutine that owns the stop executes, one at a time,
// and the end of the stop (endLocked, which calls Invalidate) runs on that same
// goroutine, between two functions. Within a stop that is one goroutine. Between
// two stops it is two, possibly different (a parked fiber, or the watcher of an
// idle world), and the engine lock orders them: the owner of a stop invalidates
// under Engine.mu before it lets the program go, and the next owner establishes its
// stop under Engine.mu. So the table is never touched by two goroutines at once,
// and what one wrote is seen by the next.

// Handle is a variables reference: it stands for something that has children (a
// scope, a list, a map, a closure, an error, ...), and is good until the program
// runs again. It is positive; the zero Handle is none, and a Variable with it has
// no children. See the handle table in handles.go for how they are allocated.
type Handle int

// FrameID is a frame id: it stands for one frame of one coroutine's call stack,
// and is good until the program runs again. It is positive.
type FrameID int

var (
	// ErrStaleHandle is returned for a Handle or FrameID that was given out before
	// the program last ran: the stop it belonged to is over, and it is never
	// resolved against a later one. Ask again (Frames, Scopes, Children).
	ErrStaleHandle = errors.New("debugger: the handle is from before the program last ran")

	// ErrInvalidHandle is returned for a Handle or FrameID that the engine never
	// gave out, that is not positive, or that stands for something else than the
	// call needs (a frame id given as a variables reference, say).
	ErrInvalidHandle = errors.New("debugger: not a valid handle for this call")

	// ErrNoSuchCoroutine is returned when the coroutine that a call names is not
	// alive: there is none with that id, or it has exited.
	ErrNoSuchCoroutine = errors.New("debugger: no such coroutine")
)

// frameRef says which frame a handle is about, the way the inspection API does:
// the coroutine, and the index from the innermost frame, which is 0. The zero
// value is no frame: coroutine ids are positive, and the value of an evaluation that
// was made without a frame belongs to none (eval.go).
type frameRef struct {
	CoroutineID uint32
	Index       int
}

// none reports whether r is no frame.
func (r frameRef) none() bool {
	return r.CoroutineID == 0
}

// handleKind says what a handle stands for.
type handleKind int

const (
	// hkFrame is a frame (entry.Frame).
	hkFrame handleKind = iota + 1

	// hkScope is a scope of a frame (entry.Frame and entry.Scope).
	hkScope

	// hkList is a *vm.List (entry.Value).
	hkList

	// hkMap is a *vm.Map.
	hkMap

	// hkClosure is a *vm.Closure: its children are its captures.
	hkClosure

	// hkError is a *vm.RuntimeError: its children are its message, its data, when it
	// has any, and the raise-site stack.
	hkError

	// hkErrorStack is the raise-site stack of a *vm.RuntimeError: its children are
	// the frames.
	hkErrorStack

	// hkBox is a vm.ValueRef, a box on the IL stack: its one child is the content.
	hkBox

	// hkString is a vm.String that a summary had to cut: its one child is the
	// full text.
	hkString

	// hkGenerator is a *vm.ILIterator: its children are its state, its function, its
	// locals while it is suspended, and its defers (gen_values.go).
	hkGenerator

	// hkObject is a *vm.Object, a value of a type that the program created: its one
	// child is its payload.
	hkObject
)

// handleEntry is what a handle or frame id stands for. It is a record that
// the table stores and the data view reads.
type handleEntry struct {
	Kind handleKind

	// Frame is the frame of an hkFrame and of an hkScope, and Scope is the kind of
	// an hkScope. A collection has the frame of the scope it was reached from, which
	// is the scope that an expression about its children is evaluated in (SetChildExpr);
	// the collection that an evaluation gave has the frame the expression was evaluated
	// in, which is none if it had no frame.
	Frame frameRef
	Scope ScopeKind

	// Value is the heap value of a collection handle: a *vm.List, *vm.Map,
	// *vm.Closure, *vm.RuntimeError, vm.ValueRef, vm.String, *vm.ILIterator or
	// *vm.Object, which are all comparable (sameEntry compares them).
	Value vm.Value

	// EvalName is the evaluate name of the value, which the evaluate names of its
	// children are built on ("" when it has none).
	EvalName string

	// Gen is the generator that the handle belongs to, as it was when the handle was
	// given out: the handle of a generator itself, and every handle of what is reached
	// from its locals. An expression about the children of such a handle is evaluated in
	// the scope of the generator, and not in that of Frame (SetChildExpr), and a write
	// to a variable of the generator is refused once the generator has changed (see
	// genScope). The zero value is none.
	Gen genScope
}

// childKey identifies a child of a handle by its position, which is how the table
// finds the id it gave a child before.
type childKey struct {
	Parent  Handle
	Ordinal int
}

// scopeKey identifies a scope of a frame.
type scopeKey struct {
	Frame FrameID
	Kind  ScopeKind
}

// resultKey identifies the value that an evaluation gave, by what the handle stands
// for and the frame the expression was evaluated in. Its fields are comparable, like
// those that sameEntry compares.
type resultKey struct {
	Frame    frameRef
	Kind     handleKind
	EvalName string
	Value    vm.Value
	Gen      genScope
}

// handleTable is the table of ids of one engine: see the comment at the top of
// the file. Build it with newHandleTable.
type handleTable struct {
	// base is the first id of the current stop, and next the one the next
	// allocation takes: the ids in [base, next) are live, and have their entries
	// at entries[id-base]; the ones below base are stale.
	base, next int
	entries    []handleEntry

	// The ids already given out in this stop, so that asking again gives the same.
	frames   map[frameRef]FrameID
	scopes   map[scopeKey]Handle
	children map[childKey]Handle
	results  map[resultKey]Handle
}

func newHandleTable() *handleTable {
	return &handleTable{
		base:     1,
		next:     1,
		frames:   make(map[frameRef]FrameID),
		scopes:   make(map[scopeKey]Handle),
		children: make(map[childKey]Handle),
		results:  make(map[resultKey]Handle),
	}
}

// alloc takes the next id for entry.
func (t *handleTable) alloc(entry handleEntry) int {
	id := t.next
	t.next++
	t.entries = append(t.entries, entry)
	return id
}

// Invalidate ends the stop for the table: every id given out so far is stale
// from now on, and the entries are dropped, which releases the values they held.
// The engine calls it when a stop ends, under its lock and on the goroutine that
// owned the stop.
func (t *handleTable) Invalidate() {
	t.base = t.next
	if cap(t.entries) > 4096 {
		t.entries = nil
	} else {
		clear(t.entries)
		t.entries = t.entries[:0]
	}
	clear(t.frames)
	clear(t.scopes)
	clear(t.children)
	clear(t.results)
}

// Lookup returns the entry of an id: ErrInvalidHandle if it was never given out,
// ErrStaleHandle if it was given out in an earlier stop.
func (t *handleTable) Lookup(id int) (handleEntry, error) {
	switch {
	case id <= 0 || id >= t.next:
		return handleEntry{}, fmt.Errorf("%w: %d was never given out", ErrInvalidHandle, id)
	case id < t.base:
		return handleEntry{}, fmt.Errorf("%w: %d", ErrStaleHandle, id)
	}
	return t.entries[id-t.base], nil
}

// Frame returns the id of a frame: the one it was given before in this stop, or
// a new one.
func (t *handleTable) Frame(ref frameRef) FrameID {
	id, ok := t.frames[ref]
	if ok {
		return id
	}
	id = FrameID(t.alloc(handleEntry{Kind: hkFrame, Frame: ref}))
	t.frames[ref] = id
	return id
}

// FrameRef returns the frame that a frame id stands for. A Handle that is not a
// frame id is ErrInvalidHandle.
func (t *handleTable) FrameRef(id FrameID) (frameRef, error) {
	entry, err := t.Lookup(int(id))
	if err != nil {
		return frameRef{}, err
	}
	if entry.Kind != hkFrame {
		return frameRef{}, fmt.Errorf("%w: %d is not a frame id", ErrInvalidHandle, int(id))
	}
	return entry.Frame, nil
}

// Scope returns the handle of a scope of a frame: the one it was given before in
// this stop, or a new one. frame is the id of ref.
func (t *handleTable) Scope(frame FrameID, ref frameRef, kind ScopeKind) Handle {
	key := scopeKey{Frame: frame, Kind: kind}
	h, ok := t.scopes[key]
	if ok {
		return h
	}
	h = Handle(t.alloc(handleEntry{Kind: hkScope, Frame: ref, Scope: kind}))
	t.scopes[key] = h
	return h
}

// Child returns the handle of a collection that is the child at ordinal of
// parent, a handle of this stop. It is the one the same child was given before in
// this stop, provided that it still is the same child: if the value at that
// position has been replaced since (the debugger changed a variable), the old
// handle still stands for the old value, and the child gets a new one. The child
// belongs to the frame that the parent does.
func (t *handleTable) Child(parent Handle, ordinal int, entry handleEntry) Handle {
	index := int(parent) - t.base
	if index >= 0 && index < len(t.entries) {
		entry.Frame = t.entries[index].Frame
	}
	entry.Gen = t.childGen(index, entry)

	key := childKey{Parent: parent, Ordinal: ordinal}
	h, ok := t.children[key]
	if ok && sameEntry(t.entries[int(h)-t.base], entry) {
		return h
	}
	h = Handle(t.alloc(entry))
	t.children[key] = h
	return h
}

// Result returns the handle of a collection that an evaluation gave: the one it was
// given before in this stop for the same value from the same frame, or a new one. The
// collection has no parent. It belongs to the frame the expression was evaluated in
// (none if it had no frame), and its children, which Child gives handles to, belong to
// that frame too.
func (t *handleTable) Result(frame frameRef, entry handleEntry) Handle {
	entry.Frame = frame
	entry.Gen = genScopeOf(entry.Value, genScope{})
	key := resultKey{Frame: frame, Kind: entry.Kind, EvalName: entry.EvalName, Value: entry.Value, Gen: entry.Gen}
	h, ok := t.results[key]
	if ok {
		return h
	}
	h = Handle(t.alloc(entry))
	t.results[key] = h
	return h
}

// sameEntry reports whether two entries of collections stand for the same thing.
// The values compared are the heap values that entries hold, which are pointers or
// small structs of one pointer or one string: comparing them cannot panic. A
// generator is the same thing only in the state it was given out in (genScope).
func sameEntry(a, b handleEntry) bool {
	return a.Kind == b.Kind && a.EvalName == b.EvalName && a.Value == b.Value && a.Gen == b.Gen
}
