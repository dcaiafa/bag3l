package global

import (
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/accum"
)

// setupMax sets up acc to keep the greatest value that was added, which is its
// result. Values are compared with the > operator, so max takes every type that
// it takes, and an Int stays an Int.
func setupMax(acc *accum.Accum) error {
	return setupExtreme(acc, vm.OpGT)
}

// max0 implements max(acc).
func max0(m *vm.VM, acc *accum.Accum) (*accum.Accum, error) {
	return statAccum(acc, setupMax)
}

// max1 implements max(iter).
func max1(m *vm.VM, iter vm.Iterator) (vm.Value, error) {
	return statIter(m, setupMax, iter)
}

// max2 implements max(v, rest...).
func max2(m *vm.VM, v vm.Value, rest []vm.Value) (vm.Value, error) {
	return statValues(m, setupMax, v, rest)
}
