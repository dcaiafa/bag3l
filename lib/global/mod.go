package global

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

func mod0(m *vm.VM, a vm.Value, b vm.Value) (vm.Value, error) {
	op, ok := a.(vm.Operable)
	if !ok {
		return nil, fmt.Errorf("argument does not support operation")
	}

	return op.EvalOp(vm.OpMod, b)
}
