package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func reduce0(m *vm.VM, iter vm.Iterator, reducer vm.Callable) (vm.Value, error) {
	iter = stub.IterOrEmpty(m, iter)
	defer m.IterClose(iter)

	var accum vm.Value
	for {
		val, err := m.IterNext(iter, 1)
		if err != nil {
			return nil, err
		}
		if val == nil {
			break
		}
		res, err := m.Call(reducer, []vm.Value{accum, val[0]}, 1)
		if err != nil {
			return nil, err
		}
		accum = res[0]
	}

	res, err := m.Call(reducer, []vm.Value{accum}, 1)
	if err != nil {
		return nil, err
	}

	return res[0], nil
}
