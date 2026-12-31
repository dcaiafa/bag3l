package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// Iterate is the implementation of the `$iterate` global function, which backs
// the for statement.
var Iterate = _iterate

func iterate0(m *vm.VM, iter vm.Iterator) (vm.Iterator, error) {
	iter = stub.IterOrEmpty(m, iter)

	if iter.IsClosed() {
		return nil, vm.ErrIteratorClosed
	}

	return iter, nil
}
