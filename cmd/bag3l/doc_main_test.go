package main_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// These tests run the bag3l command that TestMain builds, with a plain go build: it has no
// documentation (R5). They are of what main does with --doc-get and --doc-search, which the tests
// of doc_test.go, of package main, cannot run: that it ends the command with the error of the
// flags, before the program of the command line runs, and with the status of runDoc.

// A command line that --doc-get and --doc-search do not take ends the command with its error and
// status 2, and so does a binary that has no documentation, with its message alone (section 10 of
// the design). Either way nothing goes to the standard output: the command of -c, which would
// print, does not run.
func TestDocExitStatus(t *testing.T) {
	t.Parallel()

	// The message of docdata.ErrNoDocs, written out: this package does not import it.
	const noDocs = "bag3l was built without documentation; build it with \"make build\"\n"
	tests := []struct {
		name   string
		args   []string
		stderr string // The whole of it.
	}{
		{"both flags", []string{"--doc-get", "print", "--doc-search", "x"},
			"Error: --doc-get cannot be used with --doc-search\n"},
		{"a program", []string{"--doc-get", "print", "prog.b3"},
			"Error: --doc-get takes one value: unexpected argument \"prog.b3\"\n"},
		{"a command", []string{"--doc-get", "print", "-c", "print(1)"},
			"Error: -c cannot be used with --doc-get\n"},
		{"get without documentation", []string{"--doc-get", "print"}, noDocs},
		{"search without documentation", []string{"--doc-search", "x"}, noDocs},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := start(t, tt.args...)

			require.Equal(t, 2, p.wait(t))
			require.Equal(t, tt.stderr, p.stderr.String())
			require.Empty(t, p.stdout.String())
		})
	}
}

// The usage lists the two flags among the ways to run bag3l (section 10 of the design).
func TestDocUsage(t *testing.T) {
	t.Parallel()
	p := start(t, "-h")

	p.wait(t)
	lines := strings.Split(p.stderr.String(), "\n")
	require.Contains(t, lines, "  bag3l --doc-get KEY")
	require.Contains(t, lines, "  bag3l --doc-search TERM")
}
