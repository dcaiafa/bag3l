package viewer

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// foundPage returns a page whose first paragraph wraps.
func foundPage() *page {
	return newPage("", 80, []render.Line{
		pageTextLine("    Read, then replaced by"),
		pageContinuedLine("    rep and f(x), read_all."),
		pageTextLine(""),
		pageTextLine("    A reader reads: READ."),
	})
}

// foundStarts returns the first cell of each match.
func foundStarts(f *found) []cellPos {
	var out []cellPos
	for i := range f.Len() {
		out = append(out, f.Start(i))
	}
	return out
}

func TestFoundText(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []cellPos
	}{
		{
			"case is ignored", "read",
			[]cellPos{{Line: 0, Col: 4}, {Line: 1, Col: 18}, {Line: 3, Col: 6}, {Line: 3, Col: 13}, {Line: 3, Col: 20}},
		},
		{"a capital", "Read", []cellPos{{Line: 0, Col: 4}}},
		{"all capitals", "READ", []cellPos{{Line: 3, Col: 20}}},
		{"a special character", "f(x)", []cellPos{{Line: 1, Col: 12}}},
		{"not a regular expression", "f.x", nil},
		{"no match", "uper", nil},
		{"the indent of a wrap", "by    rep", nil},
		{"a space of a wrap first", " rep and", []cellPos{{Line: 1, Col: 4}}},
		{"not valid UTF-8", "\xff", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			q := textQuery(tc.text)
			require.False(t, q.IsZero())
			require.Equal(t, tc.text, q.Text())
			require.Equal(t, tc.want, foundStarts(newFound(foundPage(), q)))
		})
	}
}

func TestFoundOverAWrap(t *testing.T) {
	f := newFound(foundPage(), textQuery("by rep"))

	require.Equal(t, 1, f.Len())
	require.Equal(t, cellPos{Line: 0, Col: 24}, f.Start(0))
	require.Equal(t, []cellRange{{Line: 0, From: 24, To: 26}}, f.Cells(0))
	require.Equal(t, []cellRange{{Line: 1, From: 4, To: 7}}, f.Cells(1))
	require.Empty(t, f.Cells(2))
	require.Empty(t, f.Cells(-1))

	tests := []struct {
		name string
		pos  cellPos
		want int
	}{
		{"before it", cellPos{Line: 0, Col: 23}, -1},
		{"its first cell", cellPos{Line: 0, Col: 24}, 0},
		{"the end of its first line", cellPos{Line: 0, Col: 25}, 0},
		{"past the end of its first line", cellPos{Line: 0, Col: 26}, -1},
		{"the indent of its second line", cellPos{Line: 1, Col: 0}, -1},
		{"its second line", cellPos{Line: 1, Col: 6}, 0},
		{"after it", cellPos{Line: 1, Col: 7}, -1},
		{"a later line", cellPos{Line: 3, Col: 4}, -1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, f.At(tc.pos))
		})
	}
}

func TestFoundSeveralOnALine(t *testing.T) {
	f := newFound(foundPage(), textQuery("read"))

	require.Equal(t, []cellRange{
		{Line: 3, From: 6, To: 10},
		{Line: 3, From: 13, To: 17},
		{Line: 3, From: 20, To: 24},
	}, f.Cells(3))
	require.Equal(t, 3, f.At(cellPos{Line: 3, Col: 16}))
}

func TestFoundFromAndStep(t *testing.T) {
	// The matches are at (0, 4), (1, 18), (3, 6), (3, 13) and (3, 20).
	f := newFound(foundPage(), textQuery("read"))

	tests := []struct {
		name            string
		pos             cellPos
		from            int
		next            int
		nextWrapped     bool
		previous        int
		previousWrapped bool
	}{
		{"before the first", cellPos{}, 0, 0, false, 4, true},
		{"at the first", cellPos{Line: 0, Col: 4}, 0, 1, false, 4, true},
		{"inside a match", cellPos{Line: 0, Col: 5}, 1, 1, false, 0, false},
		{"at one in the middle", cellPos{Line: 3, Col: 6}, 2, 3, false, 1, false},
		{"between two", cellPos{Line: 2}, 2, 2, false, 1, false},
		{"at the last", cellPos{Line: 3, Col: 20}, 4, 0, true, 3, false},
		{"after the last", cellPos{Line: 3, Col: 24}, 0, 0, true, 4, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.from, f.From(tc.pos))

			i, wrapped := f.Step(tc.pos, 1)
			require.Equal(t, tc.next, i)
			require.Equal(t, tc.nextWrapped, wrapped)

			i, wrapped = f.Step(tc.pos, -1)
			require.Equal(t, tc.previous, i)
			require.Equal(t, tc.previousWrapped, wrapped)
		})
	}
}

func TestFoundStepWithOneMatch(t *testing.T) {
	f := newFound(foundPage(), textQuery("f(x)"))

	for _, dir := range []int{1, -1} {
		i, wrapped := f.Step(f.Start(0), dir)
		require.Zero(t, i, "dir %d", dir)
		require.True(t, wrapped, "dir %d", dir)
	}
}

func TestFoundOnlyAWrap(t *testing.T) {
	p := newPage("", 80, []render.Line{pageTextLine("a b"), pageContinuedLine("cd")})

	// The other space of the text stands for the wrap, and no cell shows it.
	require.Equal(t, []cellPos{{Line: 0, Col: 1}}, foundStarts(newFound(p, textQuery(" "))))
}

func TestFoundNothing(t *testing.T) {
	zero := []struct {
		name string
		q    query
	}{
		{"the zero query", query{}},
		{"an empty text", textQuery("")},
		{"an empty term", wordsQuery("")},
		{"a term with no word", wordsQuery(" (_) ")},
	}
	for _, tc := range zero {
		t.Run(tc.name, func(t *testing.T) {
			require.True(t, tc.q.IsZero())
			require.Empty(t, tc.q.Text())
			require.Zero(t, newFound(foundPage(), tc.q).Len())
		})
	}

	none := []struct {
		name string
		f    *found
	}{
		{"no search", newFound(foundPage(), query{})},
		{"no match", newFound(foundPage(), textQuery("uper"))},
		{"empty page", newFound(newPage("", 80, nil), textQuery("a"))},
	}
	for _, tc := range none {
		t.Run(tc.name, func(t *testing.T) {
			require.Zero(t, tc.f.Len())
			require.Equal(t, -1, tc.f.At(cellPos{}))
			require.Equal(t, -1, tc.f.From(cellPos{}))
			require.Empty(t, tc.f.Cells(0))
			for _, dir := range []int{1, -1} {
				i, wrapped := tc.f.Step(cellPos{}, dir)
				require.Equal(t, -1, i)
				require.False(t, wrapped)
			}
		})
	}
}

func TestFoundWords(t *testing.T) {
	tests := []struct {
		name string
		term string
		want []cellPos
	}{
		{
			"a whole word", "read",
			[]cellPos{{Line: 0, Col: 4}, {Line: 1, Col: 18}, {Line: 3, Col: 20}},
		},
		{"case of the term", "Reader", []cellPos{{Line: 3, Col: 6}}},
		{
			"any of the words", "all_reads, f",
			[]cellPos{{Line: 1, Col: 12}, {Line: 1, Col: 23}, {Line: 3, Col: 13}},
		},
		{"the start of a word", "rea", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			q := wordsQuery(tc.term)
			require.False(t, q.IsZero())
			require.Equal(t, tc.term, q.Text())
			require.Equal(t, tc.want, foundStarts(newFound(foundPage(), q)))
		})
	}
}

// TestFoundWordsAfterALetterThatShrinks has a capital whose lower case is of
// fewer bytes before the match.
func TestFoundWordsAfterALetterThatShrinks(t *testing.T) {
	f := newFound(pageOfTexts("\u0130\u0130 read."), wordsQuery("read"))

	require.Equal(t, 1, f.Len())
	require.Equal(t, []cellRange{{From: 3, To: 7}}, f.Cells(0))
}
