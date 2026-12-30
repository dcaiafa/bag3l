package core

import (
	"errors"
	"io"
	"os"

	"github.com/dcaiafa/bag3l/internal/vm"
)

type NativeReader interface {
	GetNativeReader() io.Reader
}

type NativeWriter interface {
	GetNativeWriter() io.Writer
}

type WriterBase struct {
	io.Writer
	typ string
}

func NewWriterBase(w io.Writer) WriterBase {
	return WriterBase{Writer: w}
}

func (b *WriterBase) String() string    { return "<Writer>" }
func (b *WriterBase) Type() *vm.Type    { return vm.WriterType }
func (b *WriterBase) Traits() vm.Traits { return vm.TraitNone }

var ErrWriterCallUsage = errors.New(
	`invalid usage. Expected <writer>(reader)`)

func (b *WriterBase) Call(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	return CallWriter(m, b.Writer, args)
}

// CallWriter is the call of a writer value, out(r): it copies the reader that is the
// only argument to w, closes it, and returns the number of bytes that were copied.
func CallWriter(m *vm.VM, w io.Writer, args []vm.Value) ([]vm.Value, error) {
	if len(args) != 1 {
		return nil, ErrWriterCallUsage
	}

	reader, err := vm.MakeReader(m, args[0])
	if err != nil {
		return nil, ErrWriterCallUsage
	}

	n, err := io.Copy(w, reader)
	if err != nil {
		return nil, err
	}

	err = CloseReader(reader)
	if err != nil {
		return nil, err
	}

	return []vm.Value{vm.NewInt(n)}, nil
}

// CloseReader closes r when it is an io.Closer, and returns the error of Close.
// A native that closes a reader returns that error when nothing else failed, and
// combines it with the error that is already leaving through vm.CleanupError: the
// error that is leaving wins and the error of the close is dropped, unless the
// error of the close is a fault and the one leaving is not (see CloseIter).
//
// Closing a reader that is closed already is not an error, as for the builtin
// close: the program, or another native, may have closed the file that a native
// closes when it is done with it.
func CloseReader(r io.Reader) error {
	c, ok := r.(io.Closer)
	if !ok {
		return nil
	}
	err := c.Close()
	if errors.Is(err, os.ErrClosed) {
		return nil
	}
	return err
}
