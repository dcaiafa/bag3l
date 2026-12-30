package global

import "github.com/dcaiafa/bag3l/internal/vm"

func dont_close0(m *vm.VM, iter vm.Iterator) (vm.Iterator, error) {
	res := vm.NewIterator(
		func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			// A native iterator that returns no values has ended, so one is taken
			// also when none is asked for. Every iterator has at least one.
			return m.IterNext(iter, max(nret, 1))
		},
		nil, // Don't close.
		iter.IterNRet(),
	)

	return res, nil
}
