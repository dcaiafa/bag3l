package vm_test

import (
	"errors"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

func TestRuntimeErrorType(t *testing.T) {
	typ := vm.NewErrorType("t", nil)
	require.Same(t, typ, vm.NewError(typ, "", nil).ErrType())
	require.Same(t, vm.RootErrorType, vm.NewError(nil, "", nil).ErrType())

	// Any other recoverable error has the root type.
	other := &vm.RuntimeError{Err: errors.New("x"), Recoverable: true}
	require.Same(t, vm.RootErrorType, other.ErrType())

	// A non-recoverable error has no type, and its field "type" is the nil of the
	// language: an untyped nil, not a nil *ErrorType inside the interface.
	fault := &vm.RuntimeError{Err: errors.New("x")}
	require.Nil(t, fault.ErrType())
	v, ok, err := fault.Index(vm.NewString("type"))
	require.NoError(t, err)
	require.True(t, ok)
	require.True(t, v == nil)
}
