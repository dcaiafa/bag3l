package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func take_until0(m *vm.VM, iter vm.Iterator, fn vm.Callable) (vm.Iterator, error) {
	iter = stub.IterOrEmpty(m, iter)

	takeIter := &takeUntilIterator{
		inIter:    iter,
		untilFunc: fn,
	}

	return vm.NewIterator(takeIter.Next, takeIter.Close, iter.IterNRet()), nil
}

type takeUntilIterator struct {
	inIter    vm.Iterator
	untilFunc vm.Callable
	stopNext  bool
}

func (i *takeUntilIterator) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	if i.inIter.IsClosed() {
		return nil, nil
	}

	if i.stopNext {
		err := m.IterClose(i.inIter)
		if err != nil {
			return nil, err
		}
		return nil, nil
	}

	v, err := m.IterNext(i.inIter, i.inIter.IterNRet())
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, nil
	}

	res, err := m.Call(i.untilFunc, v, 1)
	if err != nil {
		return nil, err
	}

	i.stopNext = vm.CoerceToBool(res[0])

	return v, nil
}

func (i *takeUntilIterator) Close(m *vm.VM) error {
	return m.IterClose(i.inIter)
}
