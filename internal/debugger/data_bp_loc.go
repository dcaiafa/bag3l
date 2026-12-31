package debugger

import (
	"errors"
	"fmt"
	"math"
	"reflect"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is where a watched location is, how its value is read, and when two
// values are the same (specs/debugger.md, section 9.5). The rest of the watchpoints is
// described at the top of data_bp.go.

// watchLocKind says how a location is reached.
type watchLocKind int

const (
	// locFrame is a parameter or a local of a frame, in its slot of the operand stack: a
	// variable that no closure captured. It lives as long as its frame, and is read
	// through the frame, which the hooks find from the coroutine and its depth.
	locFrame watchLocKind = iota + 1

	// locBox is a variable in a box (vm.ValueRef): a lifted local or parameter, or a
	// capture. The box is a cell on the heap that every closure that shares the variable
	// and its frame use, so the location outlives the frame.
	locBox

	// locGlobal is a global variable of a package.
	locGlobal

	// locElement is an element of a list, by index. An index past the end of the list is a
	// location whose value is absent.
	locElement

	// locEntry is an entry of a map, by key. A key that the map does not have is a
	// location whose value is absent.
	locEntry
)

// watchLoc is a location of the program, and what it takes to read it. It is plain
// data that can be compared with ==: two locations are equal if and only if they are
// the same place, which is how a replacement of the watchpoints finds the ones that
// were there. Which fields count depends on Kind; the others are zero.
type watchLoc struct {
	Kind watchLocKind

	// For locFrame: the coroutine, the depth of the frame (the number of frames of its
	// call stack up to and including it), the function, the generator whose body it is,
	// the base of its slots, and the variable. They identify the frame the way a step out
	// does: the VM gives a frame no id (spec 8).
	Co     uint32
	Depth  int
	Fn     *vm.Fn
	Iter   *vm.ILIterator
	BP     int
	Origin vm.VarOrigin

	// For locGlobal: the package. Index is the number of the global, and for locElement
	// the index in the list.
	Pkg   *vm.CompiledPackage
	Index int

	// Obj is the box of locBox, the list of locElement and the map of locEntry, which the
	// location holds on to (so it keeps a container alive). Key is the key of locEntry.
	Obj vm.Value
	Key vm.Value
}

// seenValue is the value that a watched location had when it was last looked at. A
// location that has none, an entry that was deleted or an index past the end of a list,
// is absent: a change to or from that is a change like any other.
type seenValue struct {
	V       vm.Value
	Present bool
}

// ReadShared reads a location that is not in a frame: it needs nothing but the location.
// It is called from hooks and from functions that run in a stop. An error is a location
// that cannot be read, which is not a change.
func (l *watchLoc) ReadShared() (seenValue, error) {
	switch l.Kind {
	case locGlobal:
		v, err := l.Pkg.DebugGlobal(l.Index)
		if err != nil {
			return seenValue{}, err
		}
		return seenValue{V: v, Present: true}, nil

	case locBox:
		box, ok := l.Obj.(vm.ValueRef)
		if !ok {
			return seenValue{}, errNotABox
		}
		v, err := box.DebugGet()
		if err != nil {
			return seenValue{}, err
		}
		return seenValue{V: v, Present: true}, nil

	case locElement:
		list, ok := l.Obj.(*vm.List)
		if !ok {
			return seenValue{}, errNotAList
		}
		if l.Index < 0 || l.Index >= list.Len() {
			return seenValue{}, nil
		}
		return seenValue{V: list.Get(l.Index), Present: true}, nil

	case locEntry:
		m, ok := l.Obj.(*vm.Map)
		if !ok {
			return seenValue{}, errNotAMap
		}
		v, found := m.Get(l.Key)
		return seenValue{V: v, Present: found}, nil
	}
	return seenValue{}, errInAFrame
}

// The errors of ReadShared for a location that is not what its kind says, which a location
// that the engine made cannot be, and for one that is not shared.
var (
	errNotABox  = errors.New("debugger: the location is not a box")
	errNotAList = errors.New("debugger: the location is not a list")
	errNotAMap  = errors.New("debugger: the location is not a map")
	errInAFrame = errors.New("debugger: the location is in a frame")
)

// errFrameGone is why a location in a frame cannot be read: the frame is not on the
// call stack any more, or is not the one that the location was made for. errFrameUnknown
// is why a watchpoint that was disabled in an earlier stop is not read: whether its
// frame is the one the location was made for cannot be told (Engine.readForEnable).
var (
	errFrameGone    = errors.New(reasonFrameExited)
	errFrameUnknown = errors.New(reasonFrameUnknown)
)

// readFrameLoc reads a location in a frame, from a function that runs in a stop. It
// finds the frame by the coroutine and the depth, and checks that it is the frame the
// location was made for: the function, the generator and the slots are the same.
func (e *Engine) readFrameLoc(l *watchLoc) (seenValue, error) {
	co, err := e.coroutineInStop(l.Co)
	if err != nil {
		return seenValue{}, fmt.Errorf("%w: its coroutine has exited", errFrameGone)
	}
	n := co.NumFrames()
	i := n - l.Depth
	if l.Depth < 1 || i < 0 || i >= n {
		return seenValue{}, errFrameGone
	}
	df, err := co.Frame(i)
	if err != nil {
		return seenValue{}, errFrameGone
	}
	info, err := df.Info()
	if err != nil {
		return seenValue{}, errFrameGone
	}
	if info.Fn != l.Fn || info.Iter != l.Iter || info.BP != l.BP {
		return seenValue{}, errFrameGone
	}
	v, err := df.Var(l.Origin)
	if err != nil {
		return seenValue{}, err
	}
	return seenValue{V: v, Present: true}, nil
}

// readLoc reads a location, in a stop.
func (e *Engine) readLoc(l *watchLoc) (seenValue, error) {
	if l.Kind == locFrame {
		return e.readFrameLoc(l)
	}
	return l.ReadShared()
}

// comparableValue reports whether a value can be the key of a map, which is what a
// location of a map entry needs of it: the lookup hashes it, and panics for a value of
// a type that cannot be compared.
func comparableValue(v vm.Value) bool {
	return v == nil || reflect.ValueOf(v).Comparable()
}

// sameSeen reports whether a location has not changed: both are absent, or both
// have values that are the same.
func sameSeen(a, b seenValue) bool {
	if !a.Present || !b.Present {
		return a.Present == b.Present
	}
	return sameValue(a.V, b.V)
}

// sameValue reports whether two values are the same for a watchpoint (spec 9.5): the
// language's == for two numbers, and for two bools, strings, times or durations, and
// identity for every other pair: a list or a map is the same value as long as it is the
// same object, whatever it holds now, and so is a value of a type that the program
// created, whatever the eq of its type would say, which is code of the program. A write of
// a value equal to what was there is not a change, and neither is a NaN replaced by a NaN,
// which would else be a change at every look.
//
// It never panics, and it calls no code of the program. The scalars of the VM are
// compared here, as the operators of their types do; any other type is left to
// sameOther, and a value that cannot be compared at all is the same as itself: it is
// never reported.
func sameValue(a, b vm.Value) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	switch x := a.(type) {
	case vm.Int:
		switch y := b.(type) {
		case vm.Int:
			return x == y
		case vm.Float:
			return float64(x.Int64()) == y.Float64()
		}
		return false

	case vm.Float:
		switch y := b.(type) {
		case vm.Float:
			return x.Float64() == y.Float64() || (math.IsNaN(x.Float64()) && math.IsNaN(y.Float64()))
		case vm.Int:
			return x.Float64() == float64(y.Int64())
		}
		return false

	case vm.String:
		y, ok := b.(vm.String)
		return ok && x == y

	case vm.Bool:
		y, ok := b.(vm.Bool)
		return ok && x == y

	case *vm.List:
		y, ok := b.(*vm.List)
		return ok && x == y

	case *vm.Map:
		y, ok := b.(*vm.Map)
		return ok && x == y

	case *vm.Closure:
		y, ok := b.(*vm.Closure)
		return ok && x == y

	case *vm.Object:
		y, ok := b.(*vm.Object)
		return ok && x == y
	}
	return sameOther(a, b)
}

// sameOther is sameValue for the types it does not know. Two values of a type that has
// operators are compared by them, and any others by identity. The operators of a type
// can take a value of another one, as those of a Duration take a zero Int, but what is
// watched has changed when its type has. The operators that are reached here run no code of
// the program.
func sameOther(a, b vm.Value) (same bool) {
	defer func() {
		if recover() != nil {
			same = true
		}
	}()
	typ := vm.TypeOf(a)
	eval := typ.Traits().Op
	if eval != nil && vm.TypeOf(b) == typ {
		res, err := eval(nil, vm.OpEq, a, b)
		if err == nil {
			eq, isBool := res.(vm.Bool)
			if isBool {
				return eq.Bool()
			}
		}
	}
	return a == b
}
