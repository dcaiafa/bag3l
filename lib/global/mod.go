package global

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// mod0 evaluates the remainder operation of a with b. Its errors are runtime
// errors, like the ones of the / operator: they are plain errors, so faults, and
// a try does not catch them. They keep their text.
func mod0(m *vm.VM, a vm.Value, b vm.Value) (vm.Value, error) {
	op, ok := a.(vm.Operable)
	if !ok {
		return nil, fmt.Errorf("argument does not support operation")
	}

	res, err := op.EvalOp(vm.OpMod, b)
	if err != nil {
		return nil, err
	}
	return res, nil
}
