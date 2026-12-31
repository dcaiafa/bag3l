package global

import "github.com/dcaiafa/bag3l/internal/vm"

func type_of0(m *vm.VM, v vm.Value) (*vm.Type, error) {
	return vm.TypeOf(v), nil
}

// Type0 is the constructor of Type.
func Type0(m *vm.VM, name string, traits *vm.Map) (*vm.Type, error) {
	return vm.NewProgramType(name, traits)
}
