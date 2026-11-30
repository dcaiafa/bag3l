package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func take_while0(m *vm.VM, iter vm.Iterator, fn vm.Callable, inclusive bool) (vm.Iterator, error) {
	iter = stub.IterOrEmpty(m, iter)

	takeIter := &takeWhileIterator{
		inIter:      iter,
		includeLast: inclusive,
		whileFunc:   fn,
	}

	return vm.NewIterator(takeIter.Next, takeIter.Close, iter.IterNRet()), nil
}

type takeWhileIterator struct {
	inIter      vm.Iterator
	includeLast bool
	whileFunc   vm.Callable
}

func (i *takeWhileIterator) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	if i.inIter.IsClosed() {
		return nil, nil
	}

	v, err := m.IterNext(i.inIter, i.inIter.IterNRet())
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, nil
	}

	res, err := m.Call(i.whileFunc, v, 1)
	if err != nil {
		return nil, err
	}

	stop := !vm.CoerceToBool(res[0])
	if stop {
		// We will no longer take anything from this iterator.
		// The iterator contract requires that we close it.
		err := m.IterClose(i.inIter)
		if err != nil {
			return nil, err
		}
		if i.includeLast {
			return v, nil
		}

		return nil, nil
	}

	return v, nil
}

func (i *takeWhileIterator) Close(m *vm.VM) error {
	return m.IterClose(i.inIter)
}
