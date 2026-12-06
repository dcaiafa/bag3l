package global

import (
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/accum"
)

// setupSum sets up acc to add the values that are added, which is its result.
// The first value is the total as it is, and each next value is added with the
// + operator, so sum takes every type that + takes, and an Int stays an Int.
// The error of an addition that fails is returned as it is, and leaves the
// total as it was.
func setupSum(acc *accum.Accum) error {
	var total vm.Value
	return acc.Setup(
		func(m *vm.VM, v vm.Value) error {
			if v == nil {
				return nil
			}
			if total == nil {
				total = v
				return nil
			}
			next, err := vm.EvalOp(vm.OpAdd, total, v)
			if err != nil {
				return err
			}
			total = next
			return nil
		},
		func(m *vm.VM) (vm.Value, error) {
			return total, nil
		},
	)
}

// sum0 implements sum(acc).
func sum0(m *vm.VM, acc *accum.Accum) (*accum.Accum, error) {
	return statAccum(acc, setupSum)
}

// sum1 implements sum(iter).
func sum1(m *vm.VM, iter vm.Iterator) (vm.Value, error) {
	return statIter(m, setupSum, iter)
}

// sum2 implements sum(v, rest...).
func sum2(m *vm.VM, v vm.Value, rest []vm.Value) (vm.Value, error) {
	return statValues(m, setupSum, v, rest)
}
