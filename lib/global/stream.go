package global

import (
	"io"

	"github.com/dcaiafa/bag3l/internal/bytequeue"
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func stream0(m *vm.VM, iter vm.Iterator) (vm.Reader, error) {
	iter = stub.IterOrEmpty(m, iter)

	reader := &iterReader{
		m: m,
		e: iter,
	}

	return reader, nil
}

type iterReader struct {
	m   *vm.VM
	e   vm.Iterator
	buf bytequeue.ByteQueue

	// err is the failure to get the text of a value, which ends the reader. It
	// is returned once buf is empty, and by every Read after that, because a
	// consumer can drop the error of one Read and read again.
	err error
}

func (r *iterReader) String() string { return "<reader>" }
func (r *iterReader) Type() *vm.Type { return vm.ReaderType }

func (r *iterReader) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}

	if len(r.buf.Peek()) < len(b) && r.err == nil && !r.e.IsClosed() {
		v, err := r.m.IterNext(r.e, 1)
		if err != nil {
			return 0, err
		}
		if v != nil {
			text, err := r.m.ToText(v[0])
			if err != nil {
				r.err = vm.CleanupError(err, r.m.IterClose(r.e))
			} else {
				r.buf.Write([]byte(text))
				r.buf.Write([]byte{'\n'})
			}
		} else {
			err := r.m.IterClose(r.e)
			if err != nil {
				return 0, err
			}
		}
	}

	if len(r.buf.Peek()) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		return 0, io.EOF
	}

	n := len(r.buf.Peek())
	if n > len(b) {
		n = len(b)
	}

	copy(b, r.buf.Peek()[:n])
	r.buf.Pop(n)

	return n, nil
}

func (r *iterReader) Close() error {
	return r.m.IterClose(r.e)
}
