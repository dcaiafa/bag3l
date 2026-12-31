package core

import (
	"io"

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

func (b *WriterBase) String() string { return "<Writer>" }
func (b *WriterBase) Type() *vm.Type { return vm.WriterType }

// ErrWriterCallUsage is vm.ErrWriterCallUsage.
var ErrWriterCallUsage = vm.ErrWriterCallUsage

// CloseReader closes r when it is an io.Closer. A reader that is closed already
// is not an error. See vm.CloseReader.
func CloseReader(r io.Reader) error {
	return vm.CloseReader(r)
}
