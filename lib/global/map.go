package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func map0(m *vm.VM, inIter vm.Iterator, fn vm.Callable) (vm.Iterator, error) {
	inIter = stub.IterOrEmpty(m, inIter)

	mapIter := &mapIter{
		inIter: inIter,
		fn:     fn,
	}

	outIter := vm.NewIterator(mapIter.Next, mapIter.Close, 1)
	return outIter, nil
}

type mapIter struct {
	inIter vm.Iterator
	fn     vm.Value
}

func (i *mapIter) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	v, err := m.IterNext(i.inIter, i.inIter.IterNRet())
	if err != nil {
		return nil, vm.CleanupError(err, i.Close(m))
	}
	if v == nil {
		i.Close(m)
		return nil, nil
	}
	res, err := m.Call(i.fn, v, 1)
	if err != nil {
		return nil, vm.CleanupError(err, i.Close(m))
	}

	return []vm.Value{res[0]}, nil
}

func (i *mapIter) Close(m *vm.VM) error {
	return m.IterClose(i.inIter)
}
