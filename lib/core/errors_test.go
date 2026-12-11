package core_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

// requireClassified requires that got is an error of type typ that vm.WrapError
// made around cause: its message is the text of cause, it has no data, and
// errors.Is finds cause through it.
func requireClassified(t *testing.T, got error, typ *vm.ErrorType, cause error) {
	t.Helper()
	rerr, ok := got.(*vm.RuntimeError)
	require.True(t, ok, "got %T, want *vm.RuntimeError", got)
	require.Same(t, typ, rerr.ErrType())
	require.Equal(t, cause.Error(), rerr.Message())
	require.Nil(t, rerr.Data())
	require.ErrorIs(t, rerr, cause)
}

func TestIOError(t *testing.T) {
	notExist := &fs.PathError{Op: "open", Path: "missing.txt", Err: fs.ErrNotExist}
	diskFull := errors.New("disk full")

	t.Run("not_exist_is_not_found", func(t *testing.T) {
		requireClassified(t, core.IOError(notExist), core.NotFoundErrorType, notExist)
	})
	t.Run("other_is_io", func(t *testing.T) {
		requireClassified(t, core.IOError(diskFull), core.IOErrorType, diskFull)
	})
}

func TestParseError(t *testing.T) {
	syntax := errors.New("invalid syntax")
	requireClassified(t, core.ParseError(syntax), core.ParseErrorType, syntax)
}

func TestContextError(t *testing.T) {
	t.Run("deadline_exceeded_is_timeout", func(t *testing.T) {
		requireClassified(t, core.ContextError(context.DeadlineExceeded),
			core.TimeoutErrorType, context.DeadlineExceeded)
	})
	t.Run("canceled_is_unchanged", func(t *testing.T) {
		require.Same(t, context.Canceled, core.ContextError(context.Canceled))
	})
}

// The helpers return as they are: nil, io.EOF, an error that Bag3l code raised
// (found with errors.As, also inside another error), and an error that a helper
// classified already, even though it wraps an error that the helper would classify.
func TestHelpersLeaveErrorsAlone(t *testing.T) {
	fromBag3l := vm.NewError(vm.NewErrorType("t", nil), "detail", nil)
	notExist := &fs.PathError{Op: "open", Path: "missing.txt", Err: fs.ErrNotExist}

	leftAlone := []struct {
		name string
		err  error
	}{
		{name: "eof", err: io.EOF},
		{name: "runtime_error", err: fromBag3l},
		{name: "wrapped_runtime_error", err: fmt.Errorf("outer: %w", fromBag3l)},
		{name: "classified_not_found", err: core.IOError(notExist)},
		{name: "classified_timeout", err: core.ContextError(context.DeadlineExceeded)},
	}
	helpers := []struct {
		name string
		fn   func(error) error
	}{
		{name: "IOError", fn: core.IOError},
		{name: "ParseError", fn: core.ParseError},
		{name: "ContextError", fn: core.ContextError},
	}
	for _, h := range helpers {
		t.Run(h.name, func(t *testing.T) {
			// NoError, not Nil: Nil would not notice a nil *vm.RuntimeError inside
			// the error interface.
			require.NoError(t, h.fn(nil))

			for _, tt := range leftAlone {
				t.Run(tt.name, func(t *testing.T) {
					require.Same(t, tt.err, h.fn(tt.err))
				})
			}
		})
	}
}
