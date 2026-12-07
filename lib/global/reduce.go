package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/accum"
)

// reduce0 implements reduce(iter, reducer): it starts an accumulator with
// reducer, adds every value of iter to it and returns its result. The reducer
// is called once, also when iter is empty. The iterator is closed on every
// path, and that includes a reducer that fails.
func reduce0(m *vm.VM, iter vm.Iterator, reducer vm.Callable) (vm.Value, error) {
	iter = stub.IterOrEmpty(m, iter)
	defer m.IterClose(iter)

	acc, err := accum.Start(m, reducer)
	if err != nil {
		return nil, err
	}
	err = addAll(m, acc, iter)
	if err != nil {
		return nil, err
	}
	return acc.Result(m)
}
