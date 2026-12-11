package doc_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/stretchr/testify/require"
)

// TestDocsCheck builds the documentation of this repository, as docgen does, and
// requires that it has no error (section 8.3 of specs/docs.md). It has warnings:
// most builtins are not documented yet.
func TestDocsCheck(t *testing.T) {
	_, diags := doc.Build("../..")

	var errs []string
	for _, d := range diags {
		if d.Severity == doc.Error {
			errs = append(errs, d.String())
		}
	}
	require.Emptyf(t, errs, "the documentation has errors:\n%s", strings.Join(errs, "\n"))
}
