package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func has0(m *vm.VM, c vm.Value, v vm.Value) (_ bool, err error) {
	if c == nil {
		return false, nil
	}

	obj, ok := c.(interface {
		// TODO: Has should also return an error.
		Has(k vm.Value) bool
	})
	if ok {
		return obj.Has(v), nil
	}

	iter, err := vm.MakeIterator(m, c)
	if err != nil {
		return false, stub.InvalidArgErr([]vm.Value{c, v}, 0, err)
	}
	defer core.CloseIter(m, iter, &err)

	for {
		res, err := m.IterNext(iter, 1)
		if err != nil {
			return false, err
		}
		if res == nil {
			return false, nil
		}
		if res[0] == v {
			return true, nil
		}
	}
}
