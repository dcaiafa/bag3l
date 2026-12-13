//go:build bag3ldocs

package docdata_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/docdata"
	"github.com/stretchr/testify/require"
)

// TestLoadWithDocs checks that a build with the tag bag3ldocs carries the
// documentation (R1 of specs/doc_cli.md), and decodes it once. It is built only
// with the tag, which needs the file that "make build" writes, so "make test"
// does not run it: go test -tags bag3ldocs ./internal/doc/docdata does.
func TestLoadWithDocs(t *testing.T) {
	d, err := docdata.Load()
	require.NoError(t, err)
	require.NotEmpty(t, d.Packages)
	require.NotEmpty(t, d.Entities)

	again, err := docdata.Load()
	require.NoError(t, err)
	require.Same(t, d, again)
}
