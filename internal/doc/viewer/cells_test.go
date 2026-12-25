package viewer

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// spansOfTexts returns a line with one span for each of the texts.
func spansOfTexts(texts ...string) render.Line {
	var l render.Line
	for _, text := range texts {
		l.Spans = append(l.Spans, render.Span{Text: text})
	}
	return l
}

func TestCellPosBefore(t *testing.T) {
	require.True(t, cellPos{Line: 1, Col: 9}.Before(cellPos{Line: 2, Col: 0}))
	require.True(t, cellPos{Line: 1, Col: 1}.Before(cellPos{Line: 1, Col: 2}))
	require.False(t, cellPos{Line: 1, Col: 2}.Before(cellPos{Line: 1, Col: 2}))
	require.False(t, cellPos{Line: 2, Col: 0}.Before(cellPos{Line: 1, Col: 9}))
}

func TestGlyphs(t *testing.T) {
	const accent = "\u0301" // A combining acute accent.
	const joiner = "\u200b" // A space of no width.

	tests := []struct {
		name  string
		texts []string // The texts of the spans.
		want  []glyph
	}{
		{name: "no spans"},
		{
			name:  "ASCII in two spans",
			texts: []string{"a ", "b"},
			want: []glyph{
				{Text: "a", Col: 0, Width: 1, Start: 0, Span: 0},
				{Text: " ", Col: 1, Width: 1, Start: 1, Span: 0},
				{Text: "b", Col: 2, Width: 1, Start: 2, Span: 1},
			},
		},
		{
			name:  "wide character",
			texts: []string{"a漢b"},
			want: []glyph{
				{Text: "a", Col: 0, Width: 1, Start: 0},
				{Text: "漢", Col: 1, Width: 2, Start: 1},
				{Text: "b", Col: 3, Width: 1, Start: 4},
			},
		},
		{
			name:  "combining accent",
			texts: []string{"e" + accent + "x"},
			want: []glyph{
				{Text: "e" + accent, Col: 0, Width: 1, Start: 0},
				{Text: "x", Col: 1, Width: 1, Start: 3},
			},
		},
		{
			name:  "tab",
			texts: []string{"\ta\t"},
			want: []glyph{
				{Text: "    ", Col: 0, Width: 4, Start: 0},
				{Text: "a", Col: 4, Width: 1, Start: 1},
				{Text: "    ", Col: 5, Width: 4, Start: 2},
			},
		},
		{
			name:  "accent that starts a span",
			texts: []string{"e", accent + "x"},
			want: []glyph{
				{Text: "e" + accent, Col: 0, Width: 1, Start: 0, Span: 0},
				{Text: "x", Col: 1, Width: 1, Start: 3, Span: 1},
			},
		},
		{
			name:  "no width at the start of the line",
			texts: []string{joiner, "ab"},
			want: []glyph{
				{Text: joiner + "a", Col: 0, Width: 1, Start: 0, Span: 1},
				{Text: "b", Col: 1, Width: 1, Start: 4, Span: 1},
			},
		},
		{name: "nothing but no width", texts: []string{joiner}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, glyphs(spansOfTexts(tc.texts...)))
		})
	}
}
