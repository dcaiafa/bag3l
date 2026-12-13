package doc_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/docdata"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// TestRoundTrip is the round trip of section 11 of specs/doc_cli.md. The model
// of this repository is written as docgen writes it, decoded as the binary
// decodes it, and encoded again: the bytes are the same. The model that is
// decoded and the one that was built differ by the Pos that the JSON leaves out,
// and by nothing that it holds.
func TestRoundTrip(t *testing.T) {
	built, diags := doc.Build("../..")
	require.False(t, doc.HasErrors(diags), "the documentation has errors")
	require.NotEmpty(t, built.Entities, "the model of the repository is empty")

	first, err := docdata.Encode(built)
	require.NoError(t, err)
	decoded, err := docdata.Decode(first)
	require.NoError(t, err)
	second, err := docdata.Encode(decoded)
	require.NoError(t, err)

	// The JSON first: when the two models differ, the lines that differ are
	// shown, which the gzipped bytes cannot be.
	require.Equal(t, indented(t, built), indented(t, decoded))
	require.True(t, bytes.Equal(first, second), "the same JSON has been encoded to other bytes")
}

// indented returns the JSON of d with a line for each field.
func indented(t *testing.T, d *model.Docs) string {
	t.Helper()
	data, err := json.MarshalIndent(d, "", "  ")
	require.NoError(t, err)
	return string(data)
}
