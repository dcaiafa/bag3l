package main_test

import (
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestDependencies is the dependency test of section 11 of specs/doc_cli.md: the
// binary carries the built documentation and never its sources (R3), so neither
// internal/doc, which builds the documentation, nor internal/stub/parser2, which
// parses the specs, is among the packages that cmd/bag3l depends on. It holds
// with the tag bag3ldocs, which embeds the documentation, and without it. In
// both, internal/doc/docdata is among the packages too: the command of --doc-get
// and --doc-search imports it, so the test shows that it looked at a build that
// carries the loader, and that its check of the other two is of real imports.
func TestDependencies(t *testing.T) {
	t.Parallel()

	const self = "github.com/dcaiafa/bag3l/cmd/bag3l"
	const loader = "github.com/dcaiafa/bag3l/internal/doc/docdata"
	forbidden := []string{
		"github.com/dcaiafa/bag3l/internal/doc",
		"github.com/dcaiafa/bag3l/internal/stub/parser2",
	}

	for _, tags := range []string{"", "bag3ldocs"} {
		t.Run("tags="+tags, func(t *testing.T) {
			t.Parallel()

			deps := listDeps(t, tags)

			// With a list that has no cmd/bag3l (go list -e prints "." for a
			// package that it did not find, which is what a wrong directory
			// gives) the checks below would pass with nothing checked.
			require.Contains(t, deps, self, "go list did not list the package of the command")
			// As for the forbidden ones below, a failure does not print the whole list.
			require.True(t, slices.Contains(deps, loader),
				"cmd/bag3l does not depend on %s: the command of --doc-get and --doc-search is not in this build", loader)
			for _, pkg := range forbidden {
				// Not NotContains, which prints the whole list.
				require.False(t, slices.Contains(deps, pkg),
					"cmd/bag3l depends on %s: the binary carries the built documentation only (R3)", pkg)
			}
		})
	}
}

// listDeps returns the import paths of the package of cmd/bag3l and of all its
// dependencies, built with the tags (a list separated by commas, or empty). It
// runs go list in the working directory of the test, which go test makes the
// directory of the package, so that the result does not depend on where go test
// was started. The -e is for the tag bag3ldocs, which embeds docs.json.gz: where
// "make build" has not written it, go list fails without -e.
func listDeps(t *testing.T, tags string) []string {
	t.Helper()
	args := []string{"list", "-e", "-deps"}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	args = append(args, ".")

	out, err := exec.Command("go", args...).Output()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, exitErr.Stderr)
	}
	require.NoError(t, err)
	return strings.Fields(string(out))
}
