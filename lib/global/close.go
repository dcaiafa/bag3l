package global

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

func close0(m *vm.VM, v vm.Value) error {
	// CloseValue fails for such a value too, with a text that does not say which
	// argument it is.
	if vm.TypeOf(v).Traits().Close == nil {
		return fmt.Errorf(
			"arg #1 %v is not closeable",
			vm.TypeName(v))
	}

	return m.CloseValue(v)
}
