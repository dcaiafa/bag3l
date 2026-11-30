package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func first0(m *vm.VM, nret int, iter vm.Iterator) ([]vm.Value, error) {
	iter = stub.IterOrEmpty(m, iter)

	defer m.IterClose(iter)

	v, err := m.IterNext(iter, iter.IterNRet())
	if err != nil {
		return nil, err
	}

	if v == nil {
		return make([]vm.Value, nret), nil
	}

	return v, nil
}
