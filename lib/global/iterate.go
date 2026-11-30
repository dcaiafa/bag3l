package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func iterate0(m *vm.VM, iter vm.Iterator) (vm.Iterator, error) {
	iter = stub.IterOrEmpty(m, iter)

	if iter.IsClosed() {
		return nil, vm.ErrIteratorClosed
	}

	return iter, nil
}
