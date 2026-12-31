package vm

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// MakeReader returns a reader of v, which is empty for nil. It fails with
// ErrIsNotReadable for a value that cannot be read.
func MakeReader(m *VM, v Value) (Reader, error) {
	if v == nil {
		return emptyReader, nil
	}
	reader := v.Type().traits.Reader
	if reader == nil {
		return nil, fmt.Errorf("type %q %w", TypeName(v), ErrIsNotReadable)
	}
	return reader(m, v)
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

// CloseMadeReader ends the use of r, which MakeReader returned for v, by a
// native that is about to return err, nil when nothing failed, and returns the
// error that the native returns. A v that is a reader itself belongs to the
// program, so r is left open. Any other r was made for the native, which is its
// only owner: it is closed, and the two errors are combined with CleanupError.
func CloseMadeReader(v Value, r Reader, err error) error {
	if ReaderType.Is(v) {
		return err
	}
	return CleanupError(err, CloseReader(r))
}

type emptyReaderImpl struct{}

var emptyReader = &emptyReaderImpl{}

func (r *emptyReaderImpl) String() string { return "<reader>" }
func (r *emptyReaderImpl) Type() *Type    { return ReaderType }

func (r *emptyReaderImpl) Read(b []byte) (int, error) {
	return 0, io.EOF
}
