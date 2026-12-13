package render_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// requireGolden requires got to be the content of the golden file testdata/name,
// or writes it there with -update. Any test file of the package calls it, with the
// name of a file of its own; the file is read before it is committed, as a reader
// at a terminal would read it.
func requireGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "run the test with -update to make the golden file")
	require.Equal(t, string(want), got)
}

// plainText returns what WritePlain writes of lines.
func plainText(t *testing.T, lines []render.Line) string {
	t.Helper()
	var b strings.Builder
	require.NoError(t, render.WritePlain(&b, lines))
	return b.String()
}

// ansiText returns what WriteANSI writes of lines.
func ansiText(t *testing.T, lines []render.Line, color bool) string {
	t.Helper()
	var b strings.Builder
	require.NoError(t, render.WriteANSI(&b, lines, color))
	return b.String()
}

// TestProsePlain renders the prose of the fixture as a doc at an indent of 4, plain
// at the width of 80, against its golden file.
func TestProsePlain(t *testing.T) {
	lines, _ := newTestRenderer(80).Blocks(fixtureProse(), 4)
	got := plainText(t, lines)
	requireNoEscape(t, got)
	requireGolden(t, "prose.txt", got)
}

// TestProseANSI renders the same lines styled, with color, against its golden file.
func TestProseANSI(t *testing.T) {
	lines, _ := newTestRenderer(80).Blocks(fixtureProse(), 4)
	requireGolden(t, "prose.ansi", ansiText(t, lines, true))
}

// TestProsePlain40 renders the prose of the fixture plain at the narrowest width
// that the command uses, 40.
func TestProsePlain40(t *testing.T) {
	lines, _ := newTestRenderer(40).Blocks(fixtureProse(), 4)
	got := plainText(t, lines)
	requireNoEscape(t, got)
	requireGolden(t, "prose_40.txt", got)
}
