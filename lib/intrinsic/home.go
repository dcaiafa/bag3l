package intrinsic

import (
	"os"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// home0 is $home, which the ~ of an exec literal is rewritten to.
func home0(m *vm.VM) (string, error) {
	dir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return dir, nil
}
