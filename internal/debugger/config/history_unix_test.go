//go:build unix

package config_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/config"
	"github.com/stretchr/testify/require"
)

// The history can have a secret that was typed in a command, so its file is private to the user
// whatever the umask says: made with mode 0600, in a directory made with 0700, and still 0600 when it
// is written again, which replaces a file that had the mode of someone else's choice.
func TestHistoryFileIsPrivate(t *testing.T) {
	// The mode that a file is made with is that of the call less the umask: with no umask, a call
	// that asked for more than 0600 is seen. The umask is the process's, so this test is not parallel.
	old := syscall.Umask(0)
	t.Cleanup(func() { syscall.Umask(old) })

	state := filepath.Join(t.TempDir(), "state")
	path := filepath.Join(state, "bag3l", "debug_history")
	h, err := config.LoadHistory(path)
	require.NoError(t, err)
	h.Add("print password")
	requireMode(t, filepath.Dir(path), 0o700)
	requireMode(t, path, 0o600)

	// A file that the user made, with a mode that lets others read it, and that has to be written
	// again because it is long, is private after.
	var long strings.Builder
	for i := range 3 * config.MaxHistory {
		fmt.Fprintf(&long, "print %d\n", i)
	}
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.WriteFile(path, []byte(long.String()), 0o644))
	requireMode(t, path, 0o644)
	_, err = config.LoadHistory(path)
	require.NoError(t, err)
	requireMode(t, path, 0o600)
}

func requireMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, want, info.Mode().Perm(), "the mode of %s", path)
}
