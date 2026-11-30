package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func skip_while0(m *vm.VM, iter vm.Iterator, fn vm.Callable) (vm.Iterator, error) {
	iter = stub.IterOrEmpty(m, iter)

	skipIter := &skipWhileIterator{
		inIter:    iter,
		whichFunc: fn,
	}

	return vm.NewIterator(skipIter.Next, skipIter.Close, iter.IterNRet()), nil
}

type skipWhileIterator struct {
	inIter    vm.Iterator
	whichFunc vm.Callable
	open      bool
}

func (i *skipWhileIterator) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	for {
		v, err := m.IterNext(i.inIter, i.inIter.IterNRet())
		if err != nil {
			return nil, err
		}
		if v == nil {
			return nil, nil
		}
		if !i.open {
			res, err := m.Call(i.whichFunc, v, 1)
			if err != nil {
				return nil, err
			}
			i.open = !vm.CoerceToBool(res[0])
		}
		if !i.open {
			continue
		}
		return v, nil
	}
}

func (i *skipWhileIterator) Close(m *vm.VM) error {
	return m.IterClose(i.inIter)
}
