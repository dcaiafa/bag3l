package vm

import (
	"errors"
	"fmt"
	"io"
	"os"
)

type Readable interface {
	Value
	MakeReader() Reader
}

func MakeReader(vm *VM, v Value) (Reader, error) {
	if v == nil {
		return emptyReader, nil
	}
	switch v := v.(type) {
	case Reader:
		return v, nil
	case Readable:
		return v.MakeReader(), nil
	default:
		return nil, fmt.Errorf("type %q %w", TypeName(v), ErrIsNotReadable)
	}
}

type Reader interface {
	Value
	io.Reader
}

// CloseReader closes r when it is an io.Closer, and returns the error of Close.
// A native that closes a reader returns that error when nothing else failed, and
// combines it with the error that is already leaving through CleanupError: the
// error that is leaving wins and the error of the close is dropped, unless the
// error of the close is a fault and the one leaving is not.
//
// Closing a reader that is closed already is not an error, as for the builtin
// close: the program, or another native, may have closed the file that a native
// closes when it is done with it.
func CloseReader(r io.Reader) error {
	return closeIfCloser(r)
}

// closeIfCloser closes v when it is an io.Closer. That it is closed already is
// not an error.
func closeIfCloser(v any) error {
	c, ok := v.(io.Closer)
	if !ok {
		return nil
	}
	err := c.Close()
	if errors.Is(err, os.ErrClosed) {
		return nil
	}
	return err
}

type emptyReaderImpl struct{}

var emptyReader = &emptyReaderImpl{}

func (r *emptyReaderImpl) String() string { return "<reader>" }
func (r *emptyReaderImpl) Type() *Type    { return ReaderType }

func (r *emptyReaderImpl) MakeReader() (Reader, error) {
	return r, nil
}

func (r *emptyReaderImpl) Read(b []byte) (int, error) {
	return 0, io.EOF
}
