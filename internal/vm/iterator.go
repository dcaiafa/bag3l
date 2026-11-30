package vm

import "fmt"

type Iterable interface {
	Value
	MakeIterator() Iterator
}

func IsIterable(v Value) bool {
	if v == nil {
		return true
	}
	switch v.(type) {
	case Iterable, Iterator:
		return true
	default:
		return false
	}
}

func MakeIterator(m *VM, v Value) (Iterator, error) {
	if v == nil {
		return NewIterator(emptyIter, nil, 1), nil
	}
	switch i := v.(type) {
	case Iterator:
		return i, nil
	case Iterable:
		return i.MakeIterator(), nil
	default:
		return nil, fmt.Errorf("value of type %q %w", TypeName(v), ErrIsNotIterable)
	}
}

type Iterator interface {
	Value
	IterNRet() int
	Close(vm *VM) error
	IsClosed() bool

	isIterator()
}

type ILIterator struct {
	fn         *Fn
	captures   []ValueRef
	iterNRet   int
	tryCatches []tryCatch
	defers     []*Closure
	stack      []Value
	nlocals    int
	ip         int
	sp         int
	bp         int
	closed     bool

	// running is true while the body is executing, i.e. between a resume and
	// the yield, return or error that ends it. The saved ip/sp/bp are stale
	// for that whole time, so the iterator must not be resumed or closed.
	running bool

	// resumes is the number of times the body has been resumed, the first time
	// included: resumeILIterator adds one each time it starts the body. It never
	// goes down. A debugger reads it (ILIteratorInfo.Resumes) to tell a generator
	// that ran from one that did not, which the saved ip does not say when the
	// generator is suspended at the same yield again.
	resumes uint64
}

var _ Iterator = (*ILIterator)(nil)

func (e *ILIterator) isIterator()    {}
func (e *ILIterator) String() string { return "<iterator>" }
func (e *ILIterator) Type() string   { return "iterator" }
func (e *ILIterator) Traits() Traits { return TraitNone }
func (i *ILIterator) IterNRet() int  { return i.iterNRet }
func (i *ILIterator) IsClosed() bool { return i.closed }

func (i *ILIterator) Close(vm *VM) error {
	if i.closed {
		return nil
	}
	if i.running {
		return ErrIteratorRunning
	}
	i.closed = true
	i.ip = -1

	defers := i.defers
	i.defers = nil
	for j := len(defers) - 1; j >= 0; j-- {
		if _, err := vm.Call(defers[j], nil, 0); err != nil {
			return err
		}
	}
	return nil
}

type CloseFn func(m *VM) error

type NativeIterator struct {
	extFn    *NativeFn
	closeFn  CloseFn
	iterNRet int
	closed   bool
}

var _ Iterator = (*NativeIterator)(nil)

func (i *NativeIterator) isIterator()    {}
func (i *NativeIterator) String() string { return "<Iterator>" }
func (i *NativeIterator) Type() string   { return "Iterator" }
func (i *NativeIterator) Traits() Traits { return TraitNone }
func (i *NativeIterator) IterNRet() int  { return i.iterNRet }
func (i *NativeIterator) IsClosed() bool { return i.closed }

func (i *NativeIterator) Close(m *VM) error {
	if i.closed {
		return nil
	}
	i.closed = true
	if i.closeFn != nil {
		err := i.closeFn(m)
		if err != nil {
			return err
		}
	}

	return nil
}

func NewIterator(extFn func(m *VM, args []Value, nRet int) ([]Value, error), closeFn CloseFn, nret int) Iterator {
	i := &NativeIterator{
		extFn:    NewNativeFn(extFn),
		closeFn:  closeFn,
		iterNRet: nret,
	}
	return i
}

func emptyIter(m *VM, args []Value, nret int) ([]Value, error) {
	return nil, nil
}
