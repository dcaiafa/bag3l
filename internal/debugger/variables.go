package debugger

import (
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the variables of the data view (specs/debugger.md, sections 10.2 and
// 10.3): reading the children of a scope or of a value, and setting them. The rules
// every method of the data view follows are in frames.go.

var (
	// ErrNoSuchChild is returned by SetChild when the handle has no child with the
	// name.
	ErrNoSuchChild = errors.New("debugger: no such child")

	// ErrReadOnly is returned by SetChild for a variable that is shown and cannot
	// be written: a register, a capture of a closure that is a value, the fields of
	// an error and the entries of its stack, the full text of a string, the payload
	// of a value of a type that the program created, $ret and its elements.
	ErrReadOnly = errors.New("debugger: the variable is read-only")

	// ErrNotAssignable is returned by SetChild when the value cannot be stored where
	// it was asked: the type of the container refused it (SetIndex's own error,
	// such as a list index that is out of range or a string, which is immutable, is
	// wrapped, and errors.Is and errors.As find it), or the place cannot be assigned
	// through SetIndex (an entry of a map whose key is NaN, which no lookup finds).
	ErrNotAssignable = errors.New("debugger: the value cannot be assigned there")
)

// VariableKind says what a Variable is: it is how a client presents it and how
// SetChild treats it.
type VariableKind int

const (
	// KindParam is a parameter of the function of the frame, or a capture that
	// stands for a parameter of the function a generator body or a defer thunk is
	// part of.
	KindParam VariableKind = iota + 1

	// KindLocal is a named local variable, or a capture that stands for one.
	KindLocal

	// KindCapture is a variable captured from an enclosing function.
	KindCapture

	// KindGlobal is a named global variable of a package.
	KindGlobal

	// KindExtraArg is an argument the caller passed beyond the declared parameters
	// (args[N]).
	KindExtraArg

	// KindNativeArg is an argument of a native function (arg0, arg1, ...).
	KindNativeArg

	// KindElement is an element of a list, and an entry of the stack of an error.
	KindElement

	// KindEntry is an entry of a map.
	KindEntry

	// KindSlot is a slot of the IL stack, with its raw content.
	KindSlot

	// KindRegister is a register of a frame.
	KindRegister

	// KindField is a field that a value has by itself: the message, the type, the data
	// and the stack of an error, the content of a box, the full text of a string, the
	// payload of a value of a type that the program created.
	KindField

	// KindResult is the value that an evaluation gave (Evaluate): it is in no
	// container, and its Name is the text of the expression.
	KindResult
)

// String returns the lower case name of the kind.
func (k VariableKind) String() string {
	switch k {
	case KindParam:
		return "param"
	case KindLocal:
		return "local"
	case KindCapture:
		return "capture"
	case KindGlobal:
		return "global"
	case KindExtraArg:
		return "extraArg"
	case KindNativeArg:
		return "nativeArg"
	case KindElement:
		return "element"
	case KindEntry:
		return "entry"
	case KindSlot:
		return "slot"
	case KindRegister:
		return "register"
	case KindField:
		return "field"
	case KindResult:
		return "result"
	default:
		return fmt.Sprintf("VariableKind(%d)", int(k))
	}
}

// Variable is a variable of a scope or a child of a value, ready to show: plain
// data with no connection to the program, which the DAP layer maps one to one.
type Variable struct {
	// Name is how the variable is called in its container: its name, args[N],
	// argN, [i] for an element, the key of a map entry (an identifier as it is, any
	// other string quoted in brackets, any other key as its summary in brackets), and
	// for an IL stack slot its index, its role and its name: "1 local n".
	Name string

	// Value is the summary of the value (spec 10.2; see Summary), and for a box on
	// the IL stack box(summary).
	Value string

	// Type is the type of the value as the language reports it (see TypeName). For
	// an IL stack slot it follows the role of the slot: "local Int", "tmp str".
	Type string

	// Handle is the reference to fetch the children of the value with Children, or
	// 0 when it has none: a scalar, an empty collection, a string that was not cut.
	// It is good until the program runs again.
	Handle Handle

	// NamedCount and IndexedCount are the number of children, for paging: the
	// elements of a list are indexed, and every other child is named (see
	// ChildCounts).
	NamedCount, IndexedCount int

	// EvaluateName is a Bag3l expression that gives the value again when it is
	// evaluated in the scope of the frame the variable belongs to (spec 10.2), or ""
	// when there is none (values_names.go has the rules).
	EvaluateName string

	// Kind says what the variable is.
	Kind VariableKind

	// ReadOnly says that SetChild will refuse it with ErrReadOnly or, for a slot of
	// the IL stack that holds a box, with vm.ErrSlotIsBox.
	ReadOnly bool
}

// ViewOption changes how a call of the data view renders values.
type ViewOption func(*viewOptions)

type viewOptions struct {
	format ValueFormat
}

// WithFormat asks for values to be rendered with the given format.
func WithFormat(f ValueFormat) ViewOption {
	return func(o *viewOptions) { o.format = f }
}

func newViewOptions(opts []ViewOption) viewOptions {
	var o viewOptions
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// Children returns the children of what a handle stands for, in the page that start
// and count ask for. A count of 0 or less asks for all of them. No more than
// MaxChildren come back, whatever the count: a collection that has more is read in
// pages, and how many it has is in the counts of the Variable or Scope the handle
// came from. A start past the end gives an empty page, and not an error.
//
// A handle comes from a Scope, or from a Variable that has children:
//
//   - a scope: its variables, as scopes_vars.go lists them;
//   - a list: its elements, [0] to [n-1]; a page costs the page, however long the
//     list is;
//   - a map: its entries in the order they were inserted, a page costing the
//     entries up to its end;
//   - a closure: its captures, by the names of the function's debug table;
//   - an error: message, data when it carries any, and stack, the raise-site
//     stack, which has a child per frame as "file:line  function" (or <builtin>
//     for a native function), innermost first;
//   - a box of the IL stack: value, its content;
//   - a string that a summary cut: full, the whole text, quoted like the summary,
//     and cut at 1,048,576 characters;
//   - a generator: state, function, its locals while it is suspended and defers, as
//     gen_values.go lists them;
//   - a value of a type that the program created: payload, the value that it holds.
//
// A handle is fetched lazily, one level at a time, so a structure that contains
// itself is safe: it is expanded only as far as the client asks. A handle from an
// earlier stop is ErrStaleHandle; one that was never given out, or is a frame id,
// is ErrInvalidHandle.
func (e *Engine) Children(h Handle, start, count int, opts ...ViewOption) (vars []Variable, err error) {
	o := newViewOptions(opts)
	var ferr error
	err = e.inStop(func() {
		vars, ferr = e.childrenInStop(h, start, count, o.format)
	})
	if err != nil {
		return nil, err
	}
	if ferr != nil {
		return nil, ferr
	}
	return vars, nil
}

// childrenInStop is Children for code that is in a stop already.
func (e *Engine) childrenInStop(h Handle, start, count int, f ValueFormat) ([]Variable, error) {
	entry, err := e.handles.Lookup(int(h))
	if err != nil {
		return nil, err
	}
	if entry.Kind == hkScope {
		return e.scopeChildren(h, entry, start, count, f)
	}
	return e.valueChildren(h, entry, start, count, f)
}

// scopeChildren returns a page of the variables of a scope.
func (e *Engine) scopeChildren(h Handle, entry handleEntry, start, count int, f ValueFormat) ([]Variable, error) {
	src, err := e.scopeSource(entry)
	if err != nil {
		return nil, err
	}
	lo, hi := pageRange(start, count, src.Len())
	vars := make([]Variable, 0, hi-lo)
	for i := lo; i < hi; i++ {
		vars = append(vars, e.scopeVariable(h, i, src.At(i), f))
	}
	return vars, nil
}

// scopeVariable reads a variable of a scope into a Variable. A variable that cannot
// be read (the debug table and the frame disagree) is shown as unavailable, with
// the reason, and not left out: the count of the scope stays true.
func (e *Engine) scopeVariable(parent Handle, ordinal int, d varDesc, f ValueFormat) Variable {
	raw, err := d.Get()
	if err != nil {
		return Variable{
			Name:     d.Name,
			Value:    "<unavailable: " + limitedText(err.Error()) + ">",
			Kind:     d.Kind,
			ReadOnly: d.Set == nil,
		}
	}

	v := e.newVariable(parent, ordinal, d.Name, raw, d.Kind, d.EvalName, f)
	v.ReadOnly = d.Set == nil
	if d.Role != "" {
		v.Type = d.Role + " " + v.Type
		_, isBox := raw.(vm.ValueRef)
		if isBox {
			// A raw write to a box is refused: it would cut the variable off from the
			// closures that share it (vm.ErrSlotIsBox).
			v.ReadOnly = true
		}
	}
	return v
}

// newVariable makes the Variable for a value that is the child at ordinal of the
// container parent (0 for a child of a frame's scope: ordinals are only unique
// within a container): its summary, its type, its counts, and a handle for its
// children if it has any.
func (e *Engine) newVariable(parent Handle, ordinal int, name string, v vm.Value,
	kind VariableKind, evalName string, f ValueFormat) Variable {
	vr := Variable{
		Name:         name,
		Value:        e.values.Summary(v, f),
		Type:         TypeName(v),
		EvaluateName: evalName,
		Kind:         kind,
	}
	hk, ok := containerKind(v)
	if ok {
		vr.Handle = e.handles.Child(parent, ordinal, handleEntry{Kind: hk, Value: v, EvalName: evalName})
		vr.NamedCount, vr.IndexedCount = childCounts(v, hk)
	}
	return vr
}

// SetChild assigns value to the child of a handle that is called name, which is
// the Name of a Variable that Children returned for it, and returns the variable as
// it is after the assignment (a new value that is a collection has a new handle). The
// new value is a ready vm.Value: evaluating an expression is not its business.
//
// What can be assigned, and how (spec 10.3):
//
//   - a parameter, a named local, a capture and an extra argument: through the
//     variable, which for a lifted one is through its box, so that the closures that
//     share it see the new value; the same for the captures that Locals shows as
//     the variables of a function a generator body or a defer thunk is part of, which
//     are written through the capture's box;
//   - a global: the package's slot;
//   - an element of a list or an entry of a map: through the type's own SetIndex, so
//     that its rules apply; the list index is taken from the name, and one that
//     is out of range reaches SetIndex, which refuses it;
//   - a slot of the IL stack: the raw slot (writing a temporary with a value of the
//     wrong type for the instruction that will use it crashes the program, as the
//     inspection API says); a slot that holds a box is refused, with an error that
//     satisfies errors.Is(err, vm.ErrSlotIsBox), and the content of the box is
//     assigned through the child "value" of the box;
//   - an argument of a native function: the slot, which the function sees when it
//     runs if it has not started yet (spec 10.3 says anything shown can be
//     assigned, and the inspection API lets it);
//   - a local of a generator that is suspended: through its own stack, as for a
//     frame, with ErrGeneratorChanged if the generator has changed since the handle was
//     given out (gen_scope.go); the other children of a generator are read-only.
//
// What is refused: a register, a capture of a closure that is a value, a field of
// an error and an entry of its stack, the full text of a string, the payload of a
// value of a type that the program created, and $ret and each of its elements, with
// ErrReadOnly; a value that the container's SetIndex refuses, with
// ErrNotAssignable wrapping its error, and an entry of a map whose key is NaN, which
// SetIndex would not find and would add another entry for, with ErrNotAssignable too;
// a name that the handle has no child of, with ErrNoSuchChild;
// a handle that is stale or is not one, as Children does. Functions, imports and
// constants are not variables of any scope, so there is nothing of them to refuse.
// The write is seen by the program when it runs again.
func (e *Engine) SetChild(h Handle, name string, value vm.Value, opts ...ViewOption) (v Variable, err error) {
	o := newViewOptions(opts)
	var ferr error
	err = e.inStop(func() {
		v, ferr = e.setChildInStop(h, name, value, o.format)
	})
	if err != nil {
		return Variable{}, err
	}
	if ferr != nil {
		return Variable{}, ferr
	}
	return v, nil
}

// setChildInStop is SetChild for code that is in a stop already.
func (e *Engine) setChildInStop(h Handle, name string, value vm.Value, f ValueFormat) (Variable, error) {
	e.noteDebuggerWrite()
	entry, err := e.handles.Lookup(int(h))
	if err != nil {
		return Variable{}, err
	}
	if entry.Kind == hkScope {
		return e.setScopeChild(h, entry, name, value, f)
	}
	return e.setValueChild(h, entry, name, value, f)
}

// setScopeChild assigns a variable of a scope.
func (e *Engine) setScopeChild(h Handle, entry handleEntry, name string, value vm.Value, f ValueFormat) (Variable, error) {
	src, err := e.scopeSource(entry)
	if err != nil {
		return Variable{}, err
	}
	i, ok := src.Find(name)
	if !ok {
		return Variable{}, fmt.Errorf("%w: %q in the %s scope", ErrNoSuchChild, name, entry.Scope)
	}
	d := src.At(i)
	if d.Set == nil {
		return Variable{}, fmt.Errorf("%w: %s", ErrReadOnly, name)
	}
	err = d.Set(value)
	if err != nil {
		return Variable{}, fmt.Errorf("cannot set %s: %w", name, err)
	}
	return e.scopeVariable(h, i, d, f), nil
}
