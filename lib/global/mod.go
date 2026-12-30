package global

import (
	"github.com/dcaiafa/bag3l/internal/vm"
)

// mod0 evaluates the remainder operation of a with b. Its errors are runtime
// errors, like the ones of the / operator: they are plain errors, so faults, and
// a try does not catch them.
func mod0(m *vm.VM, a vm.Value, b vm.Value) (vm.Value, error) {
	return m.EvalOp(vm.OpMod, a, b)
}
