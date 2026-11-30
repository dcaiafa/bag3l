package global

import (
	"github.com/dcaiafa/bag3l/internal/vm"
)

// group0 is a reducer that collects the values in a list. A nil accumulator
// starts a new list, and a nil value is not added, which is also what an
// omitted value does.
func group0(m *vm.VM, accum *vm.List, v vm.Value) (*vm.List, error) {
	if accum == nil {
		accum = vm.NewList()
	}
	if v == nil {
		return accum, nil
	}
	accum.Add(v)
	return accum, nil
}
