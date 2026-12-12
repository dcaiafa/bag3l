package dbgtest

import (
	"os"
	"testing"
)

// ShortTempDir returns a new empty directory with a short path, removed when the
// test ends. t.TempDir is not for a test that needs a short path, such as one
// that makes a Unix socket or that shows a path in a pane of limited width: its
// path starts with TMPDIR and the name of the test, which together exceed what a
// sockaddr_un holds on macOS.
func ShortTempDir(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "dbg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}
