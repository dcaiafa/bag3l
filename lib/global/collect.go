package global

import (
	"slices"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/accum"
)

// setupCollect sets up acc to collect the values that are added, but nil. The
// result is a list of them in the order they were added, which is empty with
// nothing added. It is a new list every time it is asked for, so that values
// added afterwards do not change a list that was returned before.
func setupCollect(acc *accum.Accum) error {
	var values []vm.Value
	return acc.Setup(
		func(m *vm.VM, v vm.Value) error {
			if v != nil {
				values = append(values, v)
			}
			return nil
		},
		func(m *vm.VM) (vm.Value, error) {
			return vm.NewListWithSlice(slices.Clone(values)), nil
		},
	)
}

// collect0 implements collect(acc).
func collect0(m *vm.VM, acc *accum.Accum) (*accum.Accum, error) {
	return statAccum(acc, setupCollect)
}
