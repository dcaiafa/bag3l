//go:build !bag3ldocs

package docdata_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/docdata"
	"github.com/stretchr/testify/require"
)

// TestLoadWithoutDocs checks that a build without the tag bag3ldocs has no
// documentation, and says so (R5 of specs/doc_cli.md). It is not built with the
// tag, so that go test -tags bag3ldocs passes where "make build" has written the
// file.
func TestLoadWithoutDocs(t *testing.T) {
	d, err := docdata.Load()
	require.ErrorIs(t, err, docdata.ErrNoDocs)
	require.Nil(t, d)
}
