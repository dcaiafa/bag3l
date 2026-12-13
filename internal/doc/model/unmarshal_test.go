package model_test

import (
	"encoding/json"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// The values of these tests are built in Go, as in plain_text_test.go: the ones
// that the Markdown parser gives are in internal/doc, which model cannot import.
// None of them has a nil list, so that a value that is decoded is equal to it.

func inlineText(s string) *model.Inline { return &model.Inline{T: model.InlineText, S: s} }

func paragraph(inlines ...*model.Inline) *model.Block {
	return &model.Block{T: model.BlockPara, C: inlines}
}

// requireRoundTrip requires that v is encoded to JSON, decoded to a value that
// is equal to v, and encoded again to the same bytes (section 11 of
// specs/doc_cli.md).
func requireRoundTrip[T any](t *testing.T, v *T) {
	t.Helper()
	first, err := json.Marshal(v)
	require.NoError(t, err)
	got := new(T)
	require.NoError(t, json.Unmarshal(first, got))
	second, err := json.Marshal(got)
	require.NoError(t, err)
	require.Equal(t, string(first), string(second))
	require.Equal(t, v, got)
}

// Each kind of block, with the blocks and the inlines that it holds, is decoded
// to what it was and written again as it was.
func TestUnmarshalBlockRoundTrip(t *testing.T) {
	output := "1\n"
	tests := []struct {
		name string
		b    *model.Block
	}{
		{"paragraph", paragraph(
			inlineText("a "),
			&model.Inline{T: model.InlineCode, S: "b"},
			&model.Inline{T: model.InlineRef, ID: "x.y", C: []*model.Inline{}},
			&model.Inline{T: model.InlineRef, ID: "x.y", C: []*model.Inline{inlineText("see")}},
			&model.Inline{T: model.InlineURL, Href: "https://go.dev", C: []*model.Inline{inlineText("Go")}},
		)},
		{"paragraph_with_em_in_strong", paragraph(
			&model.Inline{T: model.InlineStrong, C: []*model.Inline{
				inlineText("a "),
				&model.Inline{T: model.InlineEm, C: []*model.Inline{inlineText("b")}},
			}},
		)},
		{"heading", &model.Block{T: model.BlockHeading, Level: 3, Anchor: "faults", C: []*model.Inline{inlineText("Faults")}}},
		{"code", &model.Block{T: model.BlockCode, Lang: "b3", Text: "print(1)"}},
		{"code_with_output", &model.Block{T: model.BlockCode, Lang: "b3", Text: "print(1)", Output: &output}},
		{"bullet_list", &model.Block{T: model.BlockList, Items: [][]*model.Block{
			{paragraph(inlineText("a"))},
			{paragraph(inlineText("b"))},
		}}},
		{"ordered_list_from_1", &model.Block{T: model.BlockList, Ordered: true, Start: 1, Items: [][]*model.Block{
			{paragraph(inlineText("a"))},
		}}},
		{"ordered_list_from_3", &model.Block{T: model.BlockList, Ordered: true, Start: 3, Items: [][]*model.Block{
			{paragraph(inlineText("a"))},
		}}},
		{"ordered_list_from_0", &model.Block{T: model.BlockList, Ordered: true, Start: 0, Items: [][]*model.Block{
			{paragraph(inlineText("a"))},
		}}},
		{"list_in_a_list_item", &model.Block{T: model.BlockList, Ordered: true, Start: 1, Items: [][]*model.Block{
			{
				paragraph(inlineText("a")),
				{T: model.BlockList, Items: [][]*model.Block{{paragraph(inlineText("b"))}}},
			},
			{paragraph(inlineText("c"))},
		}}},
		{"table", &model.Block{
			T:    model.BlockTable,
			Head: [][]*model.Inline{{inlineText("a")}, {inlineText("b")}},
			Rows: [][][]*model.Inline{
				{{inlineText("1")}, {&model.Inline{T: model.InlineCode, S: "x"}}},
				{{inlineText("2")}, {}},
			},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			requireRoundTrip(t, tc.b)
		})
	}
}

// The same for each kind of inline, decoded on its own.
func TestUnmarshalInlineRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		in   *model.Inline
	}{
		{"text", inlineText("a")},
		{"code", &model.Inline{T: model.InlineCode, S: "a"}},
		{"em", &model.Inline{T: model.InlineEm, C: []*model.Inline{inlineText("a")}}},
		{"strong", &model.Inline{T: model.InlineStrong, C: []*model.Inline{inlineText("a")}}},
		{"em_in_strong", &model.Inline{T: model.InlineStrong, C: []*model.Inline{
			&model.Inline{T: model.InlineEm, C: []*model.Inline{inlineText("a")}},
		}}},
		{"ref_without_text", &model.Inline{T: model.InlineRef, ID: "x.y", C: []*model.Inline{}}},
		{"ref_with_text", &model.Inline{T: model.InlineRef, ID: "x.y", C: []*model.Inline{inlineText("a")}}},
		{"url", &model.Inline{T: model.InlineURL, Href: "https://go.dev", C: []*model.Inline{inlineText("a")}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			requireRoundTrip(t, tc.in)
		})
	}
}

// A key that MarshalJSON leaves out because it has the value that it is read as
// when it is absent is read as that value: an ordered list starts at 1 (and a
// start of 0 is a start), a bullet list has no start, and a code block has no
// output (and an empty output is one).
func TestUnmarshalAbsentKeys(t *testing.T) {
	empty := ""
	tests := []struct {
		name string
		json string
		want model.Block
	}{
		{"ordered_list_without_start", `{"t":"list","ordered":true,"items":[]}`,
			model.Block{T: model.BlockList, Ordered: true, Start: 1, Items: [][]*model.Block{}}},
		{"ordered_list_from_0", `{"t":"list","ordered":true,"start":0,"items":[]}`,
			model.Block{T: model.BlockList, Ordered: true, Start: 0, Items: [][]*model.Block{}}},
		{"bullet_list", `{"t":"list","ordered":false,"items":[]}`,
			model.Block{T: model.BlockList, Start: 0, Items: [][]*model.Block{}}},
		{"code_without_output", `{"t":"code","lang":"b3","text":"x"}`,
			model.Block{T: model.BlockCode, Lang: "b3", Text: "x", Output: nil}},
		{"code_with_empty_output", `{"t":"code","lang":"b3","text":"x","output":""}`,
			model.Block{T: model.BlockCode, Lang: "b3", Text: "x", Output: &empty}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got model.Block
			require.NoError(t, json.Unmarshal([]byte(tc.json), &got))
			require.Equal(t, tc.want, got)
		})
	}
}

// A "t" that section 7.3 of specs/docs.md does not have is an error that names
// it, for a block and for an inline, and wherever it is in the tree: in an item
// of a list, and in the inlines of a block.
func TestUnmarshalUnknownType(t *testing.T) {
	tests := []struct {
		name string
		json string
		into any
	}{
		{"block", `{"t":"bogus","c":[]}`, &model.Block{}},
		{"inline", `{"t":"bogus","s":""}`, &model.Inline{}},
		{"block_in_a_list_item", `{"t":"list","ordered":false,"items":[[{"t":"bogus"}]]}`, &model.Block{}},
		{"inline_in_a_block", `{"t":"p","c":[{"t":"strong","c":[{"t":"bogus"}]}]}`, &model.Block{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := json.Unmarshal([]byte(tc.json), tc.into)
			require.ErrorContains(t, err, `"bogus"`)
		})
	}
}
