package global

import (
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/accum"
)

// setupHist sets up acc to count how many times each distinct value was added,
// but nil. The result is a map from each value to its count, in the order the
// values first appeared, which is empty with nothing added. It is a new map
// every time it is asked for, so that values added afterwards do not change a
// map that was returned before.
func setupHist(acc *accum.Accum) error {
	counts := vm.NewMap()
	return acc.Setup(
		func(m *vm.VM, v vm.Value) error {
			if v == nil {
				return nil
			}
			var n int64
			prev, ok := counts.Get(v)
			if ok {
				n = prev.(vm.Int).Int64()
			}
			counts.Put(v, vm.NewInt(n+1))
			return nil
		},
		func(m *vm.VM) (vm.Value, error) {
			return counts.Clone(), nil
		},
	)
}

// hist0 implements hist(acc).
func hist0(m *vm.VM, acc *accum.Accum) (*accum.Accum, error) {
	return statAccum(acc, setupHist)
}

// hist1 implements hist(iter).
func hist1(m *vm.VM, iter vm.Iterator) (*vm.Map, error) {
	res, err := statIter(m, setupHist, iter)
	if err != nil {
		return nil, err
	}
	return res.(*vm.Map), nil
}
