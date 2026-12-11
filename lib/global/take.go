package global

import (
	"io"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func take0(m *vm.VM, iter vm.Iterator, n int64) (vm.Iterator, error) {
	iter = stub.IterOrEmpty(m, iter)

	takeIter := &takeIterator{inIter: iter, count: int(n)}
	return vm.NewIterator(takeIter.Next, takeIter.Close, iter.IterNRet()), nil
}

func take1(m *vm.VM, r vm.Reader, n int64) (vm.Reader, error) {
	return newLimitedReader(r, n), nil
}

type takeIterator struct {
	inIter vm.Iterator
	count  int
}

func (i *takeIterator) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	// A count of 0 or less takes nothing, as it does for a reader
	// (io.LimitReader) and as skip(x, -1) skips nothing.
	if i.count <= 0 {
		return nil, i.Close(m)
	}

	v, err := m.IterNext(i.inIter, i.inIter.IterNRet())
	if err != nil {
		return nil, vm.CleanupError(err, i.Close(m))
	}
	if v == nil {
		i.Close(m)
		return nil, nil
	}
	i.count--
	return v, nil
}

func (i *takeIterator) Close(m *vm.VM) error {
	return m.IterClose(i.inIter)
}

type limitedReader struct {
	baseReader    vm.Reader
	limitedReader io.Reader
}

func newLimitedReader(r vm.Reader, n int64) *limitedReader {
	return &limitedReader{
		baseReader:    r,
		limitedReader: io.LimitReader(r, n),
	}
}

func (r *limitedReader) String() string    { return r.baseReader.String() }
func (r *limitedReader) Type() string      { return r.baseReader.Type() }
func (r *limitedReader) Traits() vm.Traits { return vm.TraitNone }

func (r *limitedReader) Read(buf []byte) (int, error) {
	return r.limitedReader.Read(buf)
}

func (r *limitedReader) Close() error {
	closer, ok := r.baseReader.(io.Closer)
	if ok {
		return closer.Close()
	}
	return nil
}
