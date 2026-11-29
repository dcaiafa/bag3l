package tuitest

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "rewrite the golden frames of the TUI tests")

// RequireGolden requires the text, which is a frame (Harness.Frame), to be the content of the
// file testdata/<name of the test>.golden of the package that is tested, and with the flag
// -update it writes the file instead: read the diff of the files before committing them. A
// subtest has its own file, in the directory of its test. A frame is plain text and has the
// spaces at the end of its lines, since each line is as wide as the screen.
func RequireGolden(tb testing.TB, text string) {
	tb.Helper()
	path := filepath.Join("testdata", tb.Name()+".golden")
	if *update {
		require.NoError(tb, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(tb, os.WriteFile(path, []byte(text), 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(tb, err, "run the test with -update to make the golden file")
	require.Equal(tb, string(want), text, "the frame is not the golden file %s", path)
}
