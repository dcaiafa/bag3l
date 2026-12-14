package docdata_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/docdata"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// testDocs returns a small model: a package, a function with a default, and a
// topic, with prose of a few kinds. It is what Decode gives back for its JSON,
// field by field: a list that the JSON always writes is not nil, and one that it
// leaves out when empty is.
func testDocs() *model.Docs {
	text := func(s string) []*model.Inline {
		return []*model.Inline{{T: model.InlineText, S: s}}
	}
	para := func(s string) *model.Block {
		return &model.Block{T: model.BlockPara, C: text(s)}
	}
	output := "HÉLLO\n"
	minusOne := "-1"
	return &model.Docs{
		Schema: model.Schema,
		Packages: []*model.Package{{
			ID: "str", Documented: true, Summary: "Text.",
			Doc:     []*model.Block{para("Text.")},
			Members: []string{"str.to_upper"},
			Source:  model.Source{File: "lib/str/str.stubgen", Line: 1},
		}},
		Entities: []*model.Entity{{
			ID: "str.to_upper", Kind: model.KindFunc, Package: "str", Name: "to_upper",
			Documented: true, Summary: "Returns s in upper case.",
			Doc: []*model.Block{
				para("Returns s in upper case."),
				{T: model.BlockCode, Lang: "b3", Text: `print(str.to_upper("héllo"))`, Output: &output},
			},
			Overloads: []*model.Overload{{
				Signature: "to_upper(s Str, n Int) Str",
				Params: []*model.Param{
					{Name: "s", Type: &model.TypeRef{Type: "Str"}, Doc: text("The text.")},
					{Name: "n", Type: &model.TypeRef{Type: "Int"}, Default: &minusOne},
				},
				Returns: []*model.TypeRef{{Type: "Str"}},
				Source:  model.Source{File: "lib/str/str.stubgen", Line: 5},
			}},
			See:    []string{"str.to_lower"},
			Source: model.Source{File: "lib/str/str.stubgen", Line: 5},
		}},
		Topics: []*model.Topic{{
			ID: "topic:errors", Title: "Errors", Section: "language", Order: 1,
			Summary: "How errors work.", Related: []string{"str"},
			Headings: []*model.Heading{{Anchor: "faults", Level: 2, Title: "Faults"}},
			Doc: []*model.Block{
				para("How errors work."),
				{T: model.BlockHeading, Level: 2, Anchor: "faults", C: text("Faults")},
			},
			Source: model.Source{File: "docs/topics/errors.md", Line: 1},
		}},
	}
}

// gunzip returns what the gzip stream gz holds, and its header.
func gunzip(t *testing.T, gz []byte) ([]byte, gzip.Header) {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	require.NoError(t, err)
	data, err := io.ReadAll(zr)
	require.NoError(t, err)
	return data, zr.Header
}

// TestRoundTrip checks that Decode is the inverse of Encode.
func TestRoundTrip(t *testing.T) {
	want := testDocs()
	gz, err := docdata.Encode(want)
	require.NoError(t, err)
	got, err := docdata.Decode(gz)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

// TestEncode checks that the same model gives the same bytes (section 4.1 of
// specs/doc_cli.md): the file is the compact JSON, and nothing in the header of
// its gzip stream depends on the time or on a name. The header is checked on its
// own, since two encodings in the same second are equal even when it holds the
// time.
func TestEncode(t *testing.T) {
	d := testDocs()
	first, err := docdata.Encode(d)
	require.NoError(t, err)
	second, err := docdata.Encode(d)
	require.NoError(t, err)
	require.Equal(t, first, second)

	data, header := gunzip(t, first)
	require.True(t, header.ModTime.IsZero(), "the header has the time %v", header.ModTime)
	require.Empty(t, header.Name)
	require.Empty(t, header.Comment)
	require.Empty(t, header.Extra)
	want, err := json.Marshal(d)
	require.NoError(t, err)
	require.Equal(t, string(want), string(data))
}

// TestDecodeErrors checks what Decode does with a file that it cannot read: it
// returns an error that says why, and no model.
func TestDecodeErrors(t *testing.T) {
	// A file that is whole, of a schema that this binary does not read.
	other := testDocs()
	other.Schema = model.Schema + 1
	otherSchema, err := docdata.Encode(other)
	require.NoError(t, err)

	// gzipped returns a gzip stream that holds text.
	gzipped := func(text string) []byte {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, err := zw.Write([]byte(text))
		require.NoError(t, err)
		require.NoError(t, zw.Close())
		return buf.Bytes()
	}
	// A file of a later schema, with a kind of block that this binary does not know.
	later := fmt.Sprintf(`{"schema":%d,"packages":[{"id":"x","doc":[{"t":"quote"}]}]}`, model.Schema+1)

	tests := []struct {
		name string
		gz   []byte
		want []string // What the error says.
	}{
		{"not gzip", []byte("this is not gzip data"), []string{"decompressing"}},
		{"gzip that is not JSON", gzipped("this is not JSON"), []string{"decoding"}},
		{"a block that the schema does not have", gzipped(`{"schema":1,"packages":[{"id":"x","doc":[{"t":"quote"}]}]}`),
			[]string{"decoding", `"quote"`}},
		{
			"another schema", otherSchema,
			[]string{fmt.Sprintf("schema %d", model.Schema+1), fmt.Sprintf("schema %d", model.Schema)},
		},
		{
			"another schema, which does not decode as this one", gzipped(later),
			[]string{fmt.Sprintf("schema %d", model.Schema+1), fmt.Sprintf("schema %d", model.Schema)},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := docdata.Decode(test.gz)
			require.Error(t, err)
			for _, want := range test.want {
				require.ErrorContains(t, err, want)
			}
			require.Nil(t, got)
		})
	}
}
