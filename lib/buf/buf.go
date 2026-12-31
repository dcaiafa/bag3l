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

func init() {
	BufferType.SetTraits(vm.Traits{
		Call:     bufferCall,
		Len:      bufferLen,
		Reader:   bufferReader,
		IsReader: true,
		Writer:   bufferWriter,
	})
}

func bufferCall(m *vm.VM, v vm.Value, args []vm.Value, _ int) ([]vm.Value, error) {
	return vm.CallWriter(m, v.(*Buffer).buf, args)
}

func bufferLen(_ *vm.VM, v vm.Value) (int, error) {
	return v.(*Buffer).Len(), nil
}

func bufferReader(_ *vm.VM, v vm.Value) (vm.Reader, error) {
	return v.(*Buffer), nil
}

func bufferWriter(_ *vm.VM, v vm.Value) (vm.Writer, error) {
	return v.(*Buffer), nil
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

func read0(m *vm.VM, r vm.Reader, n int64) (string, error) {
	r = stub.ReaderOrEmpty(m, r)

	s, err := core.ReadString(r, n)
	// ReadString closes r itself when n is negative.
	if n >= 0 {
		err = vm.CloseMadeReader(m.GetArg(0), r, err)
	}
	if err != nil {
		return "", err
	}
	return s, nil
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
