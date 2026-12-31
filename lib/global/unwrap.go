package global

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

func unwrap0(m *vm.VM, v vm.Value) (vm.Value, error) {
	obj, ok := v.(*vm.Object)
	if !ok {
		return nil, fmt.Errorf(
			"unwrap: %v was not created by a program", vm.TypeName(v))
	}
	return obj.Payload(), nil
}
