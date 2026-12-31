package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func flatten0(m *vm.VM, inIter vm.Iterator) (vm.Iterator, error) {
	inIter = stub.IterOrEmpty(m, inIter)

	flattenIter := &flattenIter{
		first: inIter,
	}

	outIter := vm.NewIterator(flattenIter.Next, flattenIter.Close, 1)

	return outIter, nil
}

type flattenIter struct {
	first  vm.Iterator
	second vm.Iterator
}

func (i *flattenIter) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	// The values that give nothing, such as empty lists, are gone past in a loop:
	// a call of Next for each could fill the stack of Go.
	for {
		if i.second != nil {
			v, err := m.IterNext(i.second, 1)
			if err != nil {
				return nil, vm.CleanupError(err, i.Close(m))
			}
			if v != nil {
				return v, nil
			}
			i.second = nil
		}

		v, err := m.IterNext(i.first, 1)
		if err != nil {
			return nil, vm.CleanupError(err, i.Close(m))
		}

		if v == nil {
			i.Close(m)
			return nil, nil
		}

		// A nil is not iterable, but MakeIterator takes it: it adds nothing.
		if v[0] != nil && !vm.IsIterable(v[0]) {
			return v, nil
		}

		second, err := vm.MakeIterator(m, v[0])
		if err != nil {
			return nil, vm.CleanupError(err, i.Close(m))
		}
		i.second = second
	}
}

func (i *flattenIter) Close(m *vm.VM) error {
	err := m.IterClose(i.first)
	if i.second != nil {
		err = vm.CleanupError(err, m.IterClose(i.second))
	}
	return err
}
