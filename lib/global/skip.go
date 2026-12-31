package global

import (
	"io"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func skip0(m *vm.VM, iter vm.Iterator, n int64) (vm.Iterator, error) {
	iter = stub.IterOrEmpty(m, iter)

	skipIter := &skipIterator{inIter: iter, skip: int(n)}

	return vm.NewIterator(skipIter.Next, skipIter.Close, iter.IterNRet()), nil
}

func skip1(m *vm.VM, r vm.Reader, n int64) (vm.Reader, error) {
	_, err := io.Copy(io.Discard, io.LimitReader(r, n))
	if err != nil {
		return nil, vm.CloseMadeReader(m.GetArg(0), r, err)
	}

	return r, nil
}

type skipIterator struct {
	inIter vm.Iterator
	skip   int
}

func (i *skipIterator) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	for {
		v, err := m.IterNext(i.inIter, i.inIter.IterNRet())
		if err != nil {
			return nil, err
		}
		if v == nil {
			return nil, nil
		}
		if i.skip > 0 {
			i.skip--
			continue
		}
		return v, nil
	}
}

func (i *skipIterator) Close(m *vm.VM) error {
	return m.IterClose(i.inIter)
}
