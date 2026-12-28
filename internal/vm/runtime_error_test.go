package vm_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

func TestRuntimeErrorType(t *testing.T) {
	typ := vm.NewErrorType("", "t", nil)
	require.Same(t, typ, vm.NewError(typ, "", nil).ErrType())
	require.Same(t, vm.RootErrorType, vm.NewError(nil, "", nil).ErrType())

	require.True(t, vm.NewError(typ, "", nil).Recoverable())
	require.True(t, vm.WrapError(typ, errors.New("x"), nil).Recoverable())

	// An error with no type is a fault: not recoverable, whatever Err is. Its
	// field "type" is the nil of the language: an untyped nil, not a nil
	// *ErrorType inside the interface.
	fault := &vm.RuntimeError{Err: errors.New("x")}
	require.Nil(t, fault.ErrType())
	require.False(t, fault.Recoverable())
	v, ok, err := fault.Index(vm.NewString("type"))
	require.NoError(t, err)
	require.True(t, ok)
	require.True(t, v == nil)
}

// WrapError makes an error of the type around the Go error: the message is the text
// of the Go error, and Go sees through it.
func TestWrapError(t *testing.T) {
	typ := vm.NewErrorType("", "t", nil)
	sentinel := errors.New("sentinel")
	cause := fmt.Errorf("while reading: %w", sentinel)

	rerr := vm.WrapError(typ, cause, vm.NewInt(7))
	require.Equal(t, cause.Error(), rerr.Message())
	require.Same(t, typ, rerr.ErrType())
	require.Equal(t, vm.NewInt(7), rerr.Data())
	require.Empty(t, rerr.Stack)
	require.ErrorIs(t, rerr, sentinel)

	// A nil type is the root type.
	require.Same(t, vm.RootErrorType, vm.WrapError(nil, cause, nil).ErrType())
}

// WrapError of a *RuntimeError replaces it: the result is a new error, and it does
// not return the inner one, whatever its type is.
func TestWrapErrorOfRuntimeError(t *testing.T) {
	outerType := vm.NewErrorType("", "outer", nil)
	innerType := vm.NewErrorType("", "inner", nil)
	stack := []vm.FrameInfo{{Filename: "f.b3", Line: 3, Func: "main"}}

	tests := []struct {
		name string
		err  *vm.RuntimeError
		want string // the message of err, which has no stack
	}{
		{name: "typed", err: vm.NewError(innerType, "detail", nil), want: "inner: detail"},
		{name: "with_stack", err: &vm.RuntimeError{Err: errors.New("boom"), Stack: stack}, want: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rerr := vm.WrapError(outerType, tt.err, nil)

			require.NotSame(t, tt.err, rerr)
			require.Same(t, outerType, rerr.ErrType())
			require.Equal(t, tt.want, rerr.Message())
			require.Empty(t, rerr.Stack)

			// The inner error is reachable from Go.
			require.ErrorIs(t, rerr, tt.err)
			var reached *vm.RuntimeError
			require.True(t, errors.As(errors.Unwrap(rerr), &reached))
			require.Same(t, tt.err, reached)
		})
	}
}

// WrapError of an error that wraps a *RuntimeError with %w: the message is the text
// of the Go error without the stack of the inner error, which is not part of a
// message.
func TestWrapErrorOfAnErrorThatWrapsARuntimeError(t *testing.T) {
	outerType := vm.NewErrorType("", "outer", nil)
	stack := []vm.FrameInfo{{Filename: "f.b3", Line: 3, Func: "main"}}

	tests := []struct {
		name  string
		inner *vm.RuntimeError
		want  string
	}{
		{
			name:  "fault_with_stack",
			inner: &vm.RuntimeError{Err: errors.New("boom"), Stack: stack},
			want:  "callback failed: boom",
		},
		{
			name:  "typed_without_stack",
			inner: vm.NewError(vm.NewErrorType("", "inner", nil), "detail", nil),
			want:  "callback failed: inner: detail",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cause := fmt.Errorf("callback failed: %w", tt.inner)
			rerr := vm.WrapError(outerType, cause, nil)

			require.Equal(t, tt.want, rerr.Message())
			require.Same(t, outerType, rerr.ErrType())
			require.ErrorIs(t, rerr, tt.inner)
		})
	}
}

// A fault is an error that no try can catch: any error except nil and one that is
// or wraps a *RuntimeError that has a type.
func TestIsFault(t *testing.T) {
	typ := vm.NewErrorType("", "t", nil)
	plain := errors.New("plain")
	typed := vm.NewError(typ, "typed", nil)
	fault := &vm.RuntimeError{Err: errors.New("fault")}

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"plain", plain, true},
		{"typed", typed, false},
		{"fault", fault, true},
		{"wrapped_plain", fmt.Errorf("wrapped: %w", plain), true},
		{"wrapped_typed", fmt.Errorf("wrapped: %w", typed), false},
		{"wrapped_fault", fmt.Errorf("wrapped: %w", fault), true},

		// WrapError overrides what it wraps: a fault becomes catchable.
		{"typed_wraps_a_fault", vm.WrapError(typ, fault, nil), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, vm.IsFault(tt.err))
		})
	}
}

// The error that was leaving goes on, unless the error of the cleanup is a fault and
// the one leaving is not. With no error leaving, the error of the cleanup goes on,
// and with none from the cleanup, the one that was leaving does.
func TestCleanupError(t *testing.T) {
	typ := vm.NewErrorType("", "t", nil)
	plain := errors.New("plain")
	typed := vm.NewError(typ, "typed", nil)
	typed2 := vm.NewError(typ, "typed2", nil)
	fault := &vm.RuntimeError{Err: errors.New("fault")}
	fault2 := &vm.RuntimeError{Err: errors.New("fault2")}
	wrappedTyped := fmt.Errorf("wrapped: %w", typed)
	wrappedFault := fmt.Errorf("wrapped: %w", fault)

	tests := []struct {
		name       string
		err        error
		cleanupErr error
		want       error // the one that goes on, by identity
	}{
		{"nothing", nil, nil, nil},
		{"nothing_leaving_typed", nil, typed, typed},
		{"nothing_leaving_fault", nil, fault, fault},
		{"nothing_leaving_plain", nil, plain, plain},
		{"cleanup_succeeds_typed", typed, nil, typed},
		{"cleanup_succeeds_fault", fault, nil, fault},

		// An error with a type is lost to a fault, a plain error included, and to
		// one that wraps a fault.
		{"typed_then_fault", typed, fault, fault},
		{"typed_then_plain", typed, plain, plain},
		{"typed_then_wrapped_fault", typed, wrappedFault, wrappedFault},
		{"wrapped_typed_then_fault", wrappedTyped, fault, fault},

		// Anything else keeps the first.
		{"typed_then_typed", typed, typed2, typed},
		{"typed_then_wrapped_typed", typed, wrappedTyped, typed},
		{"fault_then_typed", fault, typed, fault},
		{"fault_then_fault", fault, fault2, fault},
		{"fault_then_plain", fault, plain, fault},
		{"plain_then_fault", plain, fault, plain},
		{"plain_then_typed", plain, typed, plain},
		{"wrapped_fault_then_typed", wrappedFault, typed, wrappedFault},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The same error that was passed, not one that is equal to it.
			got := vm.CleanupError(tt.err, tt.cleanupErr)
			require.True(t, got == tt.want, "got %v, want %v", got, tt.want)
		})
	}
}
