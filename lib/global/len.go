package global

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

func len0(m *vm.VM, v vm.Value) (int64, error) {
	if v == nil {
		return 0, nil
	}

	l, ok := v.(interface {
		Len() int
	})
	if !ok {
		return 0, fmt.Errorf(
			"argument %v does not have length",
			vm.TypeName(v))
	}

	return int64(l.Len()), nil
}
