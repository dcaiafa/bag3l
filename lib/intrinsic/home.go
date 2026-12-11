package intrinsic

import (
	"os"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

// home0 is $home, which the ~ of an exec literal is rewritten to.
func home0(m *vm.VM) (string, error) {
	dir, err := os.UserHomeDir()
	if err != nil {
		return "", core.IOError(err)
	}
	return dir, nil
}
