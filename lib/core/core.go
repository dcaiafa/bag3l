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

func (b *WriterBase) Call(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	return CallWriter(m, b.Writer, args)
}

// CallWriter is the call of a writer value that writes to w. See vm.CallWriter.
func CallWriter(m *vm.VM, w io.Writer, args []vm.Value) ([]vm.Value, error) {
	return vm.CallWriter(m, w, args)
}

// CloseReader closes r when it is an io.Closer. A reader that is closed already
// is not an error. See vm.CloseReader.
func CloseReader(r io.Reader) error {
	return vm.CloseReader(r)
}
