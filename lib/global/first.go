package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func first0(m *vm.VM, nret int, iter vm.Iterator) (_ []vm.Value, err error) {
	iter = stub.IterOrEmpty(m, iter)

	defer core.CloseIter(m, iter, &err)

	v, err := m.IterNext(iter, iter.IterNRet())
	if err != nil {
		return nil, err
	}

	if v == nil {
		return make([]vm.Value, nret), nil
	}

	return v, nil
}
