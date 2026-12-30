package vm

import "fmt"

// Traits are the operations of the values of a type. A nil function is an
// operation that they do not have.
type Traits struct {
	Str      func(m *VM, v Value) (string, error)
	Call     func(m *VM, v Value, args []Value, nRet int) ([]Value, error)
	Index    func(m *VM, v, key Value) (Value, bool, error)
	SetIndex func(m *VM, v, key, value Value) error
	Slice    func(m *VM, v, begin, end Value) (Value, error)
	Len      func(m *VM, v Value) (int, error)
	Has      func(m *VM, v, key Value) (bool, error)
	Iterate  func(m *VM, v Value) (Iterator, error)
	Reader   func(m *VM, v Value) (Reader, error)
	Writer   func(m *VM, v Value) (Writer, error)
	Close    func(m *VM, v Value) error

	// Op evaluates an operator, a unary one with a nil right. It returns
	// ErrOperationNotSupported for operands that it does not take.
	Op func(m *VM, op Op, left, right Value) (Value, error)

	// IsReader says that the values are readers themselves (`v is Reader`), and
	// not only values that a reader can be made from.
	IsReader bool
}

// SetTraits gives the values of t the operations of tr. It panics if t has traits
// already. It is apart from NewType so that it can be called from an init
// function: the functions of a table refer to functions that refer to the type,
// which in the initializer of the type could be an initialization cycle.
func (t *Type) SetTraits(tr Traits) {
	if t.hasTraits {
		panic(fmt.Sprintf("vm: type %v has traits already", t))
	}
	t.traits = tr
	t.hasTraits = true
}

// Traits returns a copy of the operations of the values of t.
func (t *Type) Traits() Traits {
	return t.traits
}

// IsCallable reports whether v has the operation of a call, which does not mean
// that the call succeeds. It is false for nil.
func IsCallable(v Value) bool {
	return TypeOf(v).traits.Call != nil
}

// IsIterable reports whether v can be iterated over. It is false for nil,
// although MakeIterator takes it.
func IsIterable(v Value) bool {
	return TypeOf(v).traits.Iterate != nil
}

// IsReadable reports whether a reader can be made from v. It is false for nil,
// although MakeReader takes it.
func IsReadable(v Value) bool {
	return TypeOf(v).traits.Reader != nil
}

// IsWritable reports whether a writer can be made from v. It is false for nil.
func IsWritable(v Value) bool {
	return TypeOf(v).traits.Writer != nil
}

// IsIndexable reports whether v can be indexed. It is false for nil.
func IsIndexable(v Value) bool {
	return TypeOf(v).traits.Index != nil
}
