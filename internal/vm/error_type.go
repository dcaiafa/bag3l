package vm

import "fmt"

// ErrorType is an error type: the value that error.new returns and that a
// program calls to make an error, T(detail, data). Two types are the same type
// only if they are the same value; the description does not identify a type.
// The types form a tree rooted at RootErrorType, because the parent of a type is
// fixed when the type is created. An ErrorType never changes.
//
// It is a Value (Type is "error_type", no traits), Indexable (the read-only
// fields description and parent) and Callable.
type ErrorType struct {
	desc   string
	parent *ErrorType // nil only for RootErrorType
}

var (
	_ Value     = (*ErrorType)(nil)
	_ Indexable = (*ErrorType)(nil)
	_ Callable  = (*ErrorType)(nil)
)

// RootErrorType is error.Error: the type of the errors that no type created
// (what throw makes of a string, what a builtin returns) and the ancestor of
// every other type. It has no description and no parent.
var RootErrorType = &ErrorType{}

// NewErrorType returns a new type with the description desc, a child of parent.
// A nil parent is RootErrorType.
func NewErrorType(desc string, parent *ErrorType) *ErrorType {
	if parent == nil {
		parent = RootErrorType
	}
	return &ErrorType{desc: desc, parent: parent}
}

// Desc returns the description of the type, "" for RootErrorType.
func (t *ErrorType) Desc() string {
	return t.desc
}

// Parent returns the parent of the type, nil for RootErrorType.
func (t *ErrorType) Parent() *ErrorType {
	return t.parent
}

// IsA reports whether t is other or descends from it. It is false for a nil t.
func (t *ErrorType) IsA(other *ErrorType) bool {
	for ; t != nil; t = t.parent {
		if t == other {
			return true
		}
	}
	return false
}

func (t *ErrorType) String() string { return fmt.Sprintf("error_type(%q)", t.desc) }
func (t *ErrorType) Type() string   { return "error_type" }
func (t *ErrorType) Traits() Traits { return TraitNone }

// Index serves the fields description, a string, and parent, the parent type,
// which is nil for RootErrorType. Any other field is an error.
func (t *ErrorType) Index(key Value) (Value, bool, error) {
	name, ok := key.(String)
	if !ok {
		return nil, false, fmt.Errorf("error_type does not have field %v", ToString(key))
	}

	switch name.String() {
	case "description":
		return NewString(t.desc), true, nil

	case "parent":
		if t.parent == nil {
			// An untyped nil: a nil *ErrorType in the interface would not be the
			// nil of the language.
			return nil, true, nil
		}
		return t.parent, true, nil

	default:
		return nil, false, fmt.Errorf("error_type does not have field %v", name)
	}
}

func (t *ErrorType) SetIndex(key, value Value) error {
	return fmt.Errorf("error_type is read-only")
}

// Call creates an error of the type: T(), T(detail) or T(detail, data), where
// detail is a string and data is any value. The error has no stack: it gets
// one when it is thrown (see wrapRuntimeError).
//
// A call with other arguments fails with a non-recoverable error: callExtFn would
// make an ordinary error that a native function returns catchable, and a call
// that is wrong is a fault of the program, which try does not catch.
func (t *ErrorType) Call(m *VM, args []Value, nret int) ([]Value, error) {
	var detail string
	var data Value

	switch {
	case len(args) > 2:
		return nil, MakeNonRecoverableError(fmt.Errorf(
			"cannot create an error: expected at most 2 arguments (detail, data), got %d",
			len(args)))

	case len(args) > 0:
		s, ok := args[0].(String)
		if !ok {
			return nil, MakeNonRecoverableError(fmt.Errorf(
				"cannot create an error: detail must be a string, not %q",
				TypeName(args[0])))
		}
		detail = s.String()
		if len(args) == 2 {
			data = args[1]
		}
	}

	return []Value{NewError(t, detail, data)}, nil
}
