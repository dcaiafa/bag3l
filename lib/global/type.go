package global

import "github.com/dcaiafa/bag3l/internal/vm"

func type0(m *vm.VM, v vm.Value) (string, error) {
	return vm.TypeName(v), nil
}
