package vm

import (
	"errors"
	"fmt"
	"io"
)

type Writer interface {
	Value
	io.Writer
}

// ErrWriterCallUsage is the fault of a call of a writer that does not have one
// argument, a value that can be read.
var ErrWriterCallUsage = errors.New(
	`invalid usage. Expected <writer>(reader)`)

// MakeWriter returns the writer of v. It fails for a value that cannot be
// written to, nil included.
func MakeWriter(m *VM, v Value) (Writer, error) {
	writer := TypeOf(v).traits.Writer
	if writer == nil {
		return nil, fmt.Errorf("type %q %w", TypeName(v), ErrIsNotWritable)
	}
	return writer(m, v)
}

// CallWriter is the call of a writer value, out(r): it copies the reader that is the
// only argument to w, closes it, and returns the number of bytes that were copied.
// An argument that is not readable is ErrWriterCallUsage, and the error of making
// the reader of one that is readable is returned as it is.
func CallWriter(m *VM, w io.Writer, args []Value) ([]Value, error) {
	if len(args) != 1 {
		return nil, ErrWriterCallUsage
	}

	// A nil is the empty reader, although it is not readable.
	if args[0] != nil && !IsReadable(args[0]) {
		return nil, ErrWriterCallUsage
	}

	reader, err := MakeReader(m, args[0])
	if err != nil {
		return nil, err
	}

	n, err := io.Copy(w, reader)
	if err != nil {
		return nil, err
	}

	err = CloseReader(reader)
	if err != nil {
		return nil, err
	}

	return []Value{NewInt(n)}, nil
}
