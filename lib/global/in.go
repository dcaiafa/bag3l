package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func in0(m *vm.VM, v vm.Value, rest []vm.Value) (bool, error) {
	// The declaration only requires v: in needs at least one value to look
	// for it in, as it always did.
	if len(rest) == 0 {
		return false, stub.ErrInsufficientArgs
	}

	found := false
	for _, arg := range rest {
		if v == arg {
			found = true
			break
		}
	}

	return found, nil
}
