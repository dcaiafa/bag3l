package buf

import (
	"bytes"
	"errors"
	"io"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

//go:generate go run ../../internal/stub/stubgen buf.stubgen

type Buffer struct {
	core.WriterBase
	buf *bytes.Buffer
}

func (b *Buffer) Read(buf []byte) (int, error) {
	return b.buf.Read(buf)
}

func (b *Buffer) Len() int {
	return b.buf.Len()
}

func (b *Buffer) String() string {
	return b.buf.String()
}

func (b *Buffer) Type() *vm.Type {
	return BufferType
}

func newBuffer(data string) *Buffer {
	b := &Buffer{}
	if data != "" {
		b.buf = bytes.NewBufferString(data)
	} else {
		b.buf = new(bytes.Buffer)
	}
	b.WriterBase = core.NewWriterBase(b.buf)
	return b
}

// Buffer0 is the constructor of the type Buffer.
func Buffer0(m *vm.VM, init string) (*Buffer, error) {
	return newBuffer(init), nil
}

func new0(m *vm.VM, init string) (*Buffer, error) {
	return Buffer0(m, init)
}

func read0(m *vm.VM, r vm.Reader, n int64) (string, error) {
	r = stub.ReaderOrEmpty(m, r)
	return core.ReadString(r, n)
}

// read_byte0 returns the next byte of b, or nil at EOF.
func read_byte0(m *vm.VM, b *Buffer) (vm.Value, error) {
	c, err := b.buf.ReadByte()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, err
	}
	return vm.NewInt(int64(c)), nil
}

// read_rune0 returns the next rune of b and its size in bytes, or two nils at
// EOF.
func read_rune0(m *vm.VM, b *Buffer) (vm.Value, vm.Value, error) {
	r, l, err := b.buf.ReadRune()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	return vm.NewInt(int64(r)), vm.NewInt(int64(l)), nil
}

func read_from0(m *vm.VM, b *Buffer, r vm.Reader) (err error) {
	r = stub.ReaderOrEmpty(m, r)
	defer func() {
		err = vm.CleanupError(err, core.CloseReader(r))
	}()
	_, err = b.buf.ReadFrom(r)
	return err
}

func len0(m *vm.VM, b *Buffer) (int64, error) {
	return int64(b.Len()), nil
}

func cap0(m *vm.VM, b *Buffer) (int64, error) {
	return int64(b.buf.Cap()), nil
}

func unread_byte0(m *vm.VM, b *Buffer) error {
	return b.buf.UnreadByte()
}
