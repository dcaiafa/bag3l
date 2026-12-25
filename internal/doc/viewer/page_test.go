package viewer

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// pageSpanOf returns a span of the text, of link when it is not nil.
func pageSpanOf(text string, link *render.Link) render.Span {
	return render.Span{Text: text, Link: link}
}

// pageLineOf returns a line of the spans.
func pageLineOf(spans ...render.Span) render.Line {
	return render.Line{Spans: spans}
}

// pageTextLine returns a line of plain text, and a blank line for "".
func pageTextLine(text string) render.Line {
	if text == "" {
		return render.Line{}
	}
	return pageLineOf(pageSpanOf(text, nil))
}

// pageContinuedLine returns a line of plain text that wrapping made.
func pageContinuedLine(text string) render.Line {
	l := pageTextLine(text)
	l.Continued = true
	return l
}

// pageOfTexts returns a page of lines of plain text.
func pageOfTexts(texts ...string) *page {
	lines := make([]render.Line, len(texts))
	for i, text := range texts {
		lines[i] = pageTextLine(text)
	}
	return newPage("", 80, lines)
}

func TestPageBasics(t *testing.T) {
	lines := []render.Line{pageTextLine("    a漢\te\u0301"), pageTextLine("")}
	p := newPage("str.cut", 40, lines)

	require.Equal(t, "str.cut", p.ID())
	require.Equal(t, 40, p.Width())
	require.Equal(t, 2, p.Len())
	require.Equal(t, lines[0], p.Line(0))
	require.Equal(t, 12, p.LineWidth(0))
	require.Equal(t, 4, p.Indent(0))
	require.Equal(t, 0, p.LineWidth(1))
	require.Equal(t, 0, p.Indent(1))

	for _, i := range []int{-1, 2} {
		require.Equal(t, render.Line{}, p.Line(i))
		require.Zero(t, p.LineWidth(i))
		require.Zero(t, p.Indent(i))
		require.Nil(t, p.CodeAt(i))
		require.Equal(t, -1, p.LinkAt(cellPos{Line: i}))
		require.Equal(t, -1, p.CurrentLink(cellPos{Line: i}))
		require.Equal(t, place{}, p.Place(cellPos{Line: i}))
	}
}

func TestPageEmpty(t *testing.T) {
	p := newPage("", 80, nil)

	require.Zero(t, p.Len())
	require.Equal(t, cellPos{}, p.Snap(cellPos{Line: 3, Col: 3}))
	require.Empty(t, p.Links())
	require.Empty(t, p.Headings())
	require.Empty(t, p.Text())
	require.Equal(t, cellPos{}, p.Pos(5))
	require.Empty(t, p.Cells(0, 5))
	require.Equal(t, place{}, p.Place(cellPos{}))
	require.Equal(t, cellPos{}, p.Find(place{Heading: 2, Chars: 7, Col: 3}))
}

func TestPageSnap(t *testing.T) {
	p := pageOfTexts("a漢\tb", "", "cd")

	tests := []struct {
		name      string
		pos, want cellPos
	}{
		{"start of a glyph", cellPos{Line: 0, Col: 1}, cellPos{Line: 0, Col: 1}},
		{"second cell of a wide character", cellPos{Line: 0, Col: 2}, cellPos{Line: 0, Col: 1}},
		{"inside a tab", cellPos{Line: 0, Col: 6}, cellPos{Line: 0, Col: 3}},
		{"past the end", cellPos{Line: 0, Col: 90}, cellPos{Line: 0, Col: 7}},
		{"before the start", cellPos{Line: 0, Col: -2}, cellPos{Line: 0, Col: 0}},
		{"empty line", cellPos{Line: 1, Col: 5}, cellPos{Line: 1, Col: 0}},
		{"before the first line", cellPos{Line: -4, Col: 1}, cellPos{Line: 0, Col: 1}},
		{"after the last line", cellPos{Line: 9, Col: 1}, cellPos{Line: 2, Col: 1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, p.Snap(tc.pos))
		})
	}
}

func TestPageLinks(t *testing.T) {
	wrapped := &render.Link{ID: "str"}
	first := &render.Link{ID: "Str"}
	second := &render.Link{ID: "Str"}
	p := newPage("", 80, []render.Line{
		pageLineOf(pageSpanOf("see ", nil), pageSpanOf("the 漢", wrapped)),
		pageLineOf(pageSpanOf("    ", nil), pageSpanOf("package", wrapped), pageSpanOf(" here", nil)),
		pageLineOf(pageSpanOf("    ", nil), pageSpanOf("ab", first), pageSpanOf("cd", second)),
		pageLineOf(pageSpanOf("- ", nil), pageSpanOf("item", first)),
	})

	require.Equal(t, []pageLink{
		{Link: wrapped, Start: cellPos{Line: 0, Col: 4}},
		{Link: first, Start: cellPos{Line: 2, Col: 4}},
		{Link: second, Start: cellPos{Line: 2, Col: 6}},
	}, p.Links())

	tests := []struct {
		name    string
		pos     cellPos
		at      int // What LinkAt returns.
		current int // What CurrentLink returns.
	}{
		{"before a link", cellPos{Line: 0, Col: 0}, -1, -1},
		{"first half", cellPos{Line: 0, Col: 4}, 0, 0},
		{"second cell of a wide character", cellPos{Line: 0, Col: 9}, 0, 0},
		{"second half", cellPos{Line: 1, Col: 4}, 0, 0},
		{"blank before the second half", cellPos{Line: 1, Col: 0}, -1, 0},
		{"blank inside a line", cellPos{Line: 1, Col: 11}, -1, -1},
		{"first of two adjacent", cellPos{Line: 2, Col: 5}, 1, 1},
		{"second of two adjacent", cellPos{Line: 2, Col: 6}, 2, 2},
		{"blank before two adjacent", cellPos{Line: 2, Col: 3}, -1, 1},
		{"marker of an item", cellPos{Line: 3, Col: 0}, -1, -1},
		{"link of several lines", cellPos{Line: 3, Col: 2}, 1, 1},
		{"negative column", cellPos{Line: 2, Col: -1}, -1, -1},
		{"past the end", cellPos{Line: 2, Col: 8}, -1, -1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.at, p.LinkAt(tc.pos))
			require.Equal(t, tc.current, p.CurrentLink(tc.pos))
		})
	}
}

func TestPageHeadings(t *testing.T) {
	declaration := pageTextLine("str.cut(s Str)")
	declaration.Heading = 1
	heading := pageTextLine("    Faults")
	heading.Heading, heading.Anchor = 3, "faults"
	p := newPage("", 80, []render.Line{declaration, pageTextLine(""), heading})

	require.Equal(t, []pageHeading{
		{Line: 0, Level: 1, Text: "str.cut(s Str)"},
		{Line: 2, Level: 3, Text: "Faults", Anchor: "faults"},
	}, p.Headings())

	line, ok := p.AnchorLine("faults")
	require.True(t, ok)
	require.Equal(t, 2, line)

	for _, anchor := range []string{"", "nothing"} {
		_, ok = p.AnchorLine(anchor)
		require.False(t, ok, "anchor %q", anchor)
	}
}

func TestPageCodeAt(t *testing.T) {
	code := &render.CodeBlock{Text: "x"}
	line := pageTextLine("    x")
	line.Code = code
	p := newPage("", 80, []render.Line{pageTextLine("a"), line})

	require.Nil(t, p.CodeAt(0))
	require.Same(t, code, p.CodeAt(1))
}

func TestPageText(t *testing.T) {
	p := newPage("", 80, []render.Line{
		pageTextLine("    replaced by"),
		pageContinuedLine("    rep, a漢"),
		pageTextLine(""),
		pageTextLine("\tx"),
	})

	const text = "    replaced by rep, a漢\n\n\tx"
	require.Equal(t, text, p.Text())

	at := func(sub string) int { return strings.Index(text, sub) }
	tests := []struct {
		name   string
		offset int
		want   cellPos
	}{
		{"start", 0, cellPos{Line: 0, Col: 0}},
		{"before the start", -3, cellPos{Line: 0, Col: 0}},
		{"the joint of a wrap", at("rep,") - 1, cellPos{Line: 0, Col: 15}},
		{"after a wrap", at("rep,"), cellPos{Line: 1, Col: 4}},
		{"inside a character", at("漢") + 1, cellPos{Line: 1, Col: 10}},
		{"the joint before an empty line", at("\n"), cellPos{Line: 1, Col: 12}},
		{"empty line", at("\n") + 1, cellPos{Line: 2, Col: 0}},
		{"a tab", at("\t"), cellPos{Line: 3, Col: 0}},
		{"after a tab", at("x"), cellPos{Line: 3, Col: 4}},
		{"the end", len(text), cellPos{Line: 3, Col: 5}},
		{"past the end", len(text) + 9, cellPos{Line: 3, Col: 5}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, p.Pos(tc.offset))
		})
	}

	ranges := []struct {
		name       string
		start, end int
		want       []cellRange
	}{
		{"within a line", at("replaced"), at(" by"), []cellRange{{Line: 0, From: 4, To: 12}}},
		{
			"over a wrap", at("by"), at("rep,") + len("rep"),
			[]cellRange{{Line: 0, From: 13, To: 15}, {Line: 1, From: 4, To: 7}},
		},
		{"part of a wide character", at("漢") + 1, at("漢") + 2, []cellRange{{Line: 1, From: 10, To: 12}}},
		{
			"over an empty line", at("漢"), at("x") + 1,
			[]cellRange{{Line: 1, From: 10, To: 12}, {Line: 3, From: 0, To: 5}},
		},
		{"a tab", at("\t"), at("\t") + 1, []cellRange{{Line: 3, From: 0, To: 4}}},
		{"outside the text", -5, 4, []cellRange{{Line: 0, From: 0, To: 4}}},
		{"nothing", 4, 4, nil},
		{"backwards", 8, 4, nil},
		{"only a joint", at("rep,") - 1, at("rep,"), nil},
	}
	for _, tc := range ranges {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, p.Cells(tc.start, tc.end))
		})
	}
}

func TestPageCombiningAccent(t *testing.T) {
	p := pageOfTexts("ae\u0301b")

	require.Equal(t, 3, p.LineWidth(0))
	require.Equal(t, cellPos{Col: 1}, p.Pos(2)) // Inside the accent.
	require.Equal(t, cellPos{Col: 2}, p.Pos(4))
	require.Equal(t, []cellRange{{From: 1, To: 2}}, p.Cells(2, 3))
}

func TestPagePlace(t *testing.T) {
	heading := pageTextLine("LABEL")
	heading.Heading = 2
	p := newPage("", 80, []render.Line{
		pageTextLine("    ab cd"),      // 0
		pageTextLine(""),               // 1
		heading,                        // 2
		pageTextLine("    Name  Type"), // 3
		pageTextLine("    ----  ----"), // 4
		pageTextLine("    x     y"),    // 5
	})

	tests := []struct {
		name string
		pos  cellPos
		want place
		find cellPos // What Find returns for the place.
	}{
		{"a character", cellPos{Line: 0, Col: 7}, place{Heading: -1, Chars: 2, Col: -1}, cellPos{Line: 0, Col: 7}},
		{"a space inside a line", cellPos{Line: 0, Col: 6}, place{Heading: -1, Chars: 2, Col: -1}, cellPos{Line: 0, Col: 7}},
		{"the blank at the start", cellPos{Line: 0, Col: 2}, place{Heading: -1, Col: 2}, cellPos{Line: 0, Col: 2}},
		{"an empty line", cellPos{Line: 1}, place{Heading: -1, Chars: 4, Up: 1, Col: 0}, cellPos{Line: 1}},
		{"a heading", cellPos{Line: 2, Col: 1}, place{Heading: 0, Chars: 1, Col: -1}, cellPos{Line: 2, Col: 1}},
		{"the rule of a table", cellPos{Line: 4}, place{Heading: 0, Chars: 13, Up: 1, Col: 0}, cellPos{Line: 4}},
		{"after the rule", cellPos{Line: 5, Col: 4}, place{Heading: 0, Chars: 13, Col: -1}, cellPos{Line: 5, Col: 4}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pl := p.Place(tc.pos)
			require.Equal(t, tc.want, pl)
			require.Equal(t, tc.find, p.Find(pl))
		})
	}
}

func TestPagePlaceOfDashesThatAreText(t *testing.T) {
	output := pageTextLine("    ----------")
	output.Code = &render.CodeBlock{Text: "print(1)"}
	p := newPage("", 80, []render.Line{pageTextLine("    as in a"), pageContinuedLine("    -"), output})

	tests := []struct {
		name string
		pos  cellPos
		want place
	}{
		{"left alone by wrapping", cellPos{Line: 1, Col: 4}, place{Heading: -1, Chars: 5, Col: -1}},
		{"in an example", cellPos{Line: 2, Col: 9}, place{Heading: -1, Chars: 11, Col: -1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pl := p.Place(tc.pos)
			require.Equal(t, tc.want, pl)
			require.Equal(t, tc.pos, p.Find(pl))
		})
	}
}

func TestPagePlaceAtTheEnd(t *testing.T) {
	p := pageOfTexts("ab", "", "")

	// No line with text is after it, so it is no number of lines above one.
	require.Equal(t, place{Heading: -1, Chars: 2}, p.Place(cellPos{Line: 1}))
	require.Equal(t, cellPos{Line: 0}, p.Find(p.Place(cellPos{Line: 1})))
}

func TestPageFindOutOfRange(t *testing.T) {
	heading := pageTextLine("AB")
	heading.Heading = 2
	p := newPage("", 80, []render.Line{pageTextLine("xy"), heading, pageTextLine("    cd")})
	bare := pageOfTexts("xy", "    cd")

	last := cellPos{Line: 2, Col: 5}
	require.Equal(t, last, p.Find(place{Heading: 0, Chars: 99, Col: -1}))
	require.Equal(t, cellPos{Line: 2, Col: 4}, p.Find(place{Heading: 7, Chars: 2, Col: -1}))
	require.Equal(t, cellPos{Line: 1}, bare.Find(place{Heading: 3, Chars: 2, Col: 0}))
	require.Equal(t, cellPos{}, bare.Find(place{Heading: -1, Chars: -4, Col: -1}))
	require.Equal(t, cellPos{}, bare.Find(place{Heading: -1, Up: 40, Col: 0}))
}
