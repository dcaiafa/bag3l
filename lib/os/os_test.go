package os_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestSetWorkdirOfAMissingDirectoryIsNotFound(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	btesting.RunO(t, fmt.Sprintf(`
		try {
			os.set_workdir(%q)
		} catch e of error.NotFound {
			print(e.message)
		}
	`, missing), fmt.Sprintf("chdir %s: no such file or directory", missing))
}
