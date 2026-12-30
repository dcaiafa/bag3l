package vm

import "fmt"

// NativeFunc is the signature of a function of Go that a program calls.
type NativeFunc = func(m *VM, args []Value, nRet int) ([]Value, error)

// Type is the type of a value, and a value itself. Types are compared by
// pointer.
//
// The error types, which a program calls to make an error, T(detail, data), form
// a tree rooted at RootErrorType. No other type has a parent, and the parent of a
// type is fixed when the type is created. Some types are also capabilities, which
// test what a value can do, by the traits of its type, and not only what its
// type is. No value has Iterable or Callable as its type.
//
// It is a Value (Type is TypeType), Indexable (the read-only fields parent and,
// for an error type, description) and Callable, which does not mean that the
// call succeeds: only an error type or a type with a constructor can be called.
type Type struct {
	name   string           // "" for an error type that a program creates
	parent *Type            // error types only
	isErr  bool             // RootErrorType or a descendant
	desc   string           // error types only
	test   func(*Type) bool // capabilities only
	ctor   NativeFunc       // nil: there is no constructor

	traits    Traits // the operations of the values, all nil for a type with none
	hasTraits bool   // SetTraits has been called
}

var (
	_ Value     = (*Type)(nil)
	_ Indexable = (*Type)(nil)
	_ Callable  = (*Type)(nil)
)

// The types of the language.
var (
	NilType   = NewType("Nil")
	BoolType  = NewType("Bool")
	IntType   = NewType("Int")
	FloatType = NewType("Float")
	StrType   = NewType("Str")
	ListType  = NewType("List")
	MapType   = NewType("Map")
	RegexType = NewType("Regex")
	FuncType  = NewType("Func")
	TypeType  = NewType("Type")
)

// The capabilities. IterType, ReaderType and WriterType are also the types of the
// iterators, and of the readers and writers that have no type of their own. Only
// the values of IterType are iterators, so it has no test.
var (
	IterType     = NewType("Iter")
	IterableType = newCapability("Iterable", isIterable)
	ReaderType   = newCapability("Reader", isReader)
	WriterType   = newCapability("Writer", isWriter)
	CallableType = newCapability("Callable", isCallable)
)

// RootErrorType is error.Error: the type of what throw makes of a string and the
// ancestor of every other error type. It has no description and no parent. A
// plain Go error that a builtin returns is not of this type: it is a fault, with
// no error type.
var RootErrorType = &Type{name: "error.Error", isErr: true}

var (
	// faultType is the type of a fault, which a program never holds and a
	// debugger does.
	faultType = NewType("fault")

	// refType is the type of a ValueRef, which never reaches a program.
	refType = NewType("ref")
)

// NewType returns a new type with the text name.
func NewType(name string) *Type {
	return &Type{name: name}
}

// NewErrorType returns a new error type, a child of parent, with the text name,
// which is "" for a type that has none, and the description desc. A nil parent is
// RootErrorType.
func NewErrorType(name, desc string, parent *Type) *Type {
	if parent == nil {
		parent = RootErrorType
	}
	t := &Type{name: name, desc: desc, parent: parent, isErr: true}
	t.SetTraits(errorTraits())
	return t
}

func newCapability(name string, test func(*Type) bool) *Type {
	return &Type{name: name, test: test}
}

// TypeOf returns the type of v, which is NilType for nil.
func TypeOf(v Value) *Type {
	if v == nil {
		return NilType
	}
	return v.Type()
}

// SetConstructor makes a call of t call fn. It panics if t has a constructor
// already, or is an error type, whose call makes an error. It is meant to be
// called from an init function: a constructor refers to functions that refer to
// the type, which in the initializer of the type could be an initialization cycle.
func (t *Type) SetConstructor(fn NativeFunc) {
	if t.isErr {
		panic(fmt.Sprintf("vm: error type %v cannot have a constructor", t))
	}
	if t.ctor != nil {
		panic(fmt.Sprintf("vm: type %v has a constructor already", t))
	}
	t.ctor = fn
}

// Desc returns the description of an error type, "" for RootErrorType and for a
// type that is not an error type.
func (t *Type) Desc() string {
	return t.desc
}

// Parent returns the parent of the type, nil if it has none.
func (t *Type) Parent() *Type {
	return t.parent
}

// IsErrorType reports whether t is RootErrorType or descends from it.
func (t *Type) IsErrorType() bool {
	return t.isErr
}

// CanBeCalled reports whether a call of t can succeed: whether it is an error
// type or has a constructor. It says nothing about `t is Callable`, which is true
// for every type.
func (t *Type) CanBeCalled() bool {
	return t.isErr || t.ctor != nil
}

// IsA reports whether t is other or descends from it. It is false for a nil t.
func (t *Type) IsA(other *Type) bool {
	for ; t != nil; t = t.parent {
		if t == other {
			return true
		}
	}
	return false
}

// Is reports whether v is a t: whether the type of v is t or descends from it,
// or t is a capability that v has.
func (t *Type) Is(v Value) bool {
	vt := TypeOf(v)
	return vt.IsA(t) || t.test != nil && t.test(vt)
}

// String returns the name by which a program knows the type. An error type that
// a program created has none, and its text is the call that made it, without the
// parent.
func (t *Type) String() string {
	if t.name == "" && t.isErr {
		return fmt.Sprintf("error.new(%q)", t.desc)
	}
	return t.name
}

func (t *Type) Type() *Type { return TypeType }

// Index serves the fields parent, the parent type, which is nil for a type that
// has none, and, for an error type, description, a string. Any other field is an
// error.
func (t *Type) Index(key Value) (Value, bool, error) {
	name, ok := key.(String)
	if !ok {
		return nil, false, fmt.Errorf("%v does not have field %v", t, ToString(key))
	}

	switch {
	case name.String() == "description" && t.isErr:
		return NewString(t.desc), true, nil

	case name.String() == "parent":
		if t.parent == nil {
			// An untyped nil: a nil *Type in the interface would not be the nil of
			// the language.
			return nil, true, nil
		}
		return t.parent, true, nil

	default:
		return nil, false, fmt.Errorf("%v does not have field %q", t, name.String())
	}
}

func (t *Type) SetIndex(key, value Value) error {
	return fmt.Errorf("%v is read-only", t)
}

// Call creates an error of an error type: T(), T(detail) or T(detail, data),
// where detail is a string and data is any value. The error has no stack: it gets
// one when it is thrown (see wrapRuntimeError). A call of any other type is that
// of its constructor, and fails if it has none.
//
// A call that fails fails with a plain error, which is a fault: a call that is
// wrong is a mistake of the program, which try does not catch.
func (t *Type) Call(m *VM, args []Value, nRet int) ([]Value, error) {
	if t.isErr {
		return t.newError(args)
	}
	if t.ctor == nil {
		return nil, fmt.Errorf("type %v cannot be called", t)
	}
	return t.ctor(m, args, nRet)
}

func (t *Type) newError(args []Value) ([]Value, error) {
	var detail string
	var data Value

	switch {
	case len(args) > 2:
		return nil, fmt.Errorf(
			"cannot create an error: expected at most 2 arguments (detail, data), got %d",
			len(args))

	case len(args) > 0:
		s, ok := args[0].(String)
		if !ok {
			return nil, fmt.Errorf(
				"cannot create an error: detail must be a string, not %q",
				TypeName(args[0]))
		}
		detail = s.String()
		if len(args) == 2 {
			data = args[1]
		}
	}

	return []Value{NewError(t, detail, data)}, nil
}

func isIterable(t *Type) bool {
	return t.traits.Iterate != nil
}

// isReader does not hold for a type that a reader can only be made from, such as
// Str.
func isReader(t *Type) bool {
	return t.traits.Reader != nil && t.traits.IsReader
}

func isWriter(t *Type) bool {
	return t.traits.Writer != nil
}

// isCallable holds for every type, as a value of Type, also for one that cannot
// be called.
func isCallable(t *Type) bool {
	return t.traits.Call != nil
}
