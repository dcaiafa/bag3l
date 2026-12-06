package global

import (
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/accum"
)

// setupMin sets up acc to keep the smallest value that was added, which is its
// result. Values are compared with the < operator, so min takes every type that
// it takes, and an Int stays an Int.
func setupMin(acc *accum.Accum) error {
	return setupExtreme(acc, vm.OpLT)
}

// min0 implements min(acc).
func min0(m *vm.VM, acc *accum.Accum) (*accum.Accum, error) {
	return statAccum(acc, setupMin)
}

// min1 implements min(iter).
func min1(m *vm.VM, iter vm.Iterator) (vm.Value, error) {
	return statIter(m, setupMin, iter)
}

// min2 implements min(v, rest...).
func min2(m *vm.VM, v vm.Value, rest []vm.Value) (vm.Value, error) {
	return statValues(m, setupMin, v, rest)
}
