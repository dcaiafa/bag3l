package global

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

func len0(m *vm.VM, v vm.Value) (int64, error) {
	if v == nil {
		return 0, nil
	}

	length := vm.TypeOf(v).Traits().Len
	if length == nil {
		return 0, fmt.Errorf(
			"argument %v does not have length",
			vm.TypeName(v))
	}

	n, err := length(m, v)
	if err != nil {
		return 0, err
	}

	return int64(n), nil
}
