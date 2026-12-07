package global

import (
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/accum"
)

// setupCount sets up acc to count the values that are added, but nil. The
// result is the count, which is 0 with nothing added.
func setupCount(acc *accum.Accum) error {
	var count int64
	return acc.Setup(
		func(m *vm.VM, v vm.Value) error {
			if v != nil {
				count++
			}
			return nil
		},
		func(m *vm.VM) (vm.Value, error) {
			return vm.NewInt(count), nil
		},
	)
}

// count0 implements count(acc).
func count0(m *vm.VM, acc *accum.Accum) (*accum.Accum, error) {
	return statAccum(acc, setupCount)
}

// count1 implements count(iter).
func count1(m *vm.VM, iter vm.Iterator) (int64, error) {
	res, err := statIter(m, setupCount, iter)
	if err != nil {
		return 0, err
	}
	return res.(vm.Int).Int64(), nil
}
