package stub

import (
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// ErrInsufficientArgs, ErrTooManyArgs and ErrInvalidArg are what a stub returns
// for a call with the wrong number or types of arguments. They are
// non-recoverable (vm.MakeNonRecoverableError): a program cannot catch them
// with try/catch. errors.Is against them still works, also for the errors that
// InvalidArg and InvalidArgErr build, because those wrap ErrInvalidArg.
var (
	ErrInsufficientArgs = vm.MakeNonRecoverableError(errors.New("not enough arguments"))
	ErrTooManyArgs      = vm.MakeNonRecoverableError(errors.New("too many arguments"))
	ErrInvalidArg       = vm.MakeNonRecoverableError(errors.New("invalid argument"))
	ErrMapKeyMustBeStr  = errors.New("map key must be Str")
	ErrInvalidFieldType = errors.New("invalid field type")
)

func InvalidArg(args []vm.Value, idx int) error {
	return fmt.Errorf("%w at index %v", ErrInvalidArg, idx)
}

func InvalidArgErr(args []vm.Value, idx int, err error) error {
	return fmt.Errorf("%w at index %v: %v", ErrInvalidArg, idx, err)
}

func StructDoesNotHaveField(structName, fieldName string) error {
	return fmt.Errorf("%q doesn't have field %q", structName, fieldName)
}

func MustMakeReader(m *vm.VM, readable vm.Value) vm.Reader {
	reader, err := vm.MakeReader(m, readable)
	if err != nil {
		panic(err)
	}
	return reader
}

func MustMakeIter(m *vm.VM, iterable vm.Value) vm.Iterator {
	iter, err := vm.MakeIterator(m, iterable)
	if err != nil {
		panic(err)
	}
	return iter
}

// IterOrEmpty returns it, or an empty iterator if it is nil, as
// vm.MakeIterator(m, nil) does. A stub function whose parameter is `Iter?`
// receives a nil Iterator when the program passes nil, and the implementation
// of a builtin that takes nil for an empty iterator calls IterOrEmpty first.
func IterOrEmpty(m *vm.VM, it vm.Iterator) vm.Iterator {
	if it != nil {
		return it
	}
	return MustMakeIter(m, nil)
}

// ReaderOrEmpty returns r, or an empty reader if it is nil, as
// vm.MakeReader(m, nil) does. It is to a `Reader?` parameter what IterOrEmpty
// is to an `Iter?` one.
func ReaderOrEmpty(m *vm.VM, r vm.Reader) vm.Reader {
	if r != nil {
		return r
	}
	return MustMakeReader(m, nil)
}
