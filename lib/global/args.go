package global

import "github.com/dcaiafa/bag3l/internal/vm"

func args0(m *vm.VM) (vm.Value, error) {
	return vm.NewListWithSlice(m.GetCallerArgs()), nil
}
