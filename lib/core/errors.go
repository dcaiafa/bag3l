package core

import (
	"context"
	"errors"
	"io"
	"io/fs"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// The library error types. lib/error exports them as error.IO, error.NotFound,
// error.Parse, error.Exec and error.Timeout. A builtin raises one of them by
// classifying a Go error with IOError, ParseError or ContextError, or by wrapping
// it with vm.WrapError. specs/errors.md says which builtin raises which type.
var (
	IOErrorType       = vm.NewErrorType("error.IO", "I/O error", nil)
	NotFoundErrorType = vm.NewErrorType("error.NotFound", "not found", IOErrorType)
	ParseErrorType    = vm.NewErrorType("error.Parse", "parse error", nil)
	ExecErrorType     = vm.NewErrorType("error.Exec", "command failed", nil)
	TimeoutErrorType  = vm.NewErrorType("error.Timeout", "timeout", nil)
)

// IOError returns err as an error.IO, or an error.NotFound when
// errors.Is(err, fs.ErrNotExist). It returns err unchanged when it is nil or
// io.EOF, and when it is or wraps a *vm.RuntimeError (an error from Bag3l code,
// or one already classified).
func IOError(err error) error {
	if leftAlone(err) {
		return err
	}
	if errors.Is(err, fs.ErrNotExist) {
		return vm.WrapError(NotFoundErrorType, err, nil)
	}
	return vm.WrapError(IOErrorType, err, nil)
}

// ParseError returns err as an error.Parse, with the same exceptions as IOError.
func ParseError(err error) error {
	if leftAlone(err) {
		return err
	}
	return vm.WrapError(ParseErrorType, err, nil)
}

// ContextError returns the error of a cancelled context: an error.Timeout for
// context.DeadlineExceeded, and err unchanged (a fault) otherwise, also when it is
// nil, or io.EOF, or is or wraps a *vm.RuntimeError.
func ContextError(err error) error {
	if leftAlone(err) {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return vm.WrapError(TimeoutErrorType, err, nil)
	}
	return err
}

// leftAlone reports whether the classifying helpers return err as it is: when it
// is nil or io.EOF (which the readers and writers of Go compare with ==, so it is
// never wrapped), and when it is or wraps a *vm.RuntimeError. The latter is an
// error that Bag3l code raised and that passes through native code unchanged, or
// one that a helper has classified already.
func leftAlone(err error) bool {
	if err == nil || err == io.EOF {
		return true
	}
	var rerr *vm.RuntimeError
	return errors.As(err, &rerr)
}
