package render_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// The tests of this file check what a line says about its text, besides how it
// looks (section 8 of specs/docs-tui.md): its links, the lines that wrapping
// made, its headings, and its examples.

// linkSpans returns the spans of lines that are of a link, in order.
func linkSpans(lines []render.Line) []render.Span {
	var spans []render.Span
	for _, l := range lines {
		for _, s := range l.Spans {
			if s.Link != nil {
				spans = append(spans, s)
			}
		}
	}
	return spans
}

// continuedOf returns Continued of each of lines.
func continuedOf(lines []render.Line) []bool {
	out := make([]bool, len(lines))
	for i, l := range lines {
		out[i] = l.Continued
	}
	return out
}

// headingLine is what a test expects of a line that is a heading.
type headingLine struct {
	Text   string
	Level  int
	Anchor string
}

// headingLines returns the lines of lines that are headings.
func headingLines(t *testing.T, lines []render.Line) []headingLine {
	t.Helper()
	var out []headingLine
	for _, l := range lines {
		if l.Heading == 0 {
			require.Empty(t, l.Anchor)
			continue
		}
		text := plainText(t, []render.Line{l})
		out = append(out, headingLine{Text: text[:len(text)-1], Level: l.Heading, Anchor: l.Anchor})
	}
	return out
}

func TestLinkThatWraps(t *testing.T) {
	lines, _ := newTestRenderer(20).Inlines([]*model.Inline{
		textInline("See "),
		refInline("str.to_upper", textInline("the function that maps to upper case")),
		textInline(" for more."),
	}, 0, 0)
	require.Len(t, lines, 3)

	link := lines[0].Spans[1].Link
	require.Equal(t, &render.Link{ID: "str.to_upper"}, link)

	// The spaces between the words of the link are part of its spans, and the
	// spaces before and after it are not.
	require.Equal(t, []render.Span{
		{Text: "See "},
		{Text: "the function", Style: render.Underline, Link: link},
	}, lines[0].Spans)
	require.Equal(t, []render.Span{
		{Text: "that maps to upper", Style: render.Underline, Link: link},
	}, lines[1].Spans)
	require.Equal(t, []render.Span{
		{Text: "case", Style: render.Underline, Link: link},
		{Text: " for more."},
	}, lines[2].Spans)

	spans := linkSpans(lines)
	require.Len(t, spans, 3)
	for _, s := range spans {
		require.Same(t, link, s.Link)
	}
}

func TestLinksSideBySide(t *testing.T) {
	ref := func(text string) *model.Inline {
		return refInline("str.to_upper", textInline(text))
	}
	tests := []struct {
		name    string
		inlines []*model.Inline
		want    []string // The texts of the spans.
	}{
		{"touching", []*model.Inline{ref("ab"), ref("cd")}, []string{"ab", "cd"}},
		{"a space between", []*model.Inline{ref("ab"), textInline(" "), ref("cd")}, []string{"ab", " ", "cd"}},
		{"a space of both", []*model.Inline{ref("ab "), ref(" cd")}, []string{"ab", " ", "cd"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lines, _ := newTestRenderer(80).Inlines(tc.inlines, 0, 0)
			require.Len(t, lines, 1)
			spans := lines[0].Spans
			require.Len(t, spans, len(tc.want))
			for i, s := range spans {
				require.Equal(t, tc.want[i], s.Text)
			}

			first, last := spans[0].Link, spans[len(spans)-1].Link
			require.Equal(t, first, last)
			require.NotSame(t, first, last)
			if len(spans) == 3 {
				require.Nil(t, spans[1].Link)
			}
		})
	}
}

func TestLinkOfSeveralStyles(t *testing.T) {
	lines, _ := newTestRenderer(80).Inlines([]*model.Inline{
		refInline("str.to_upper", textInline("call "), codeInline("to_upper(s)"), strongInline(textInline(" now"))),
	}, 0, 0)
	require.Len(t, lines, 1)
	link := lines[0].Spans[0].Link
	require.NotNil(t, link)
	require.Equal(t, []render.Span{
		{Text: "call ", Style: render.Underline, Link: link},
		{Text: "to_upper(s)", Style: render.Underline | render.Code, Link: link},
		{Text: " now", Style: render.Underline | render.Bold, Link: link},
	}, lines[0].Spans)
	for _, s := range lines[0].Spans {
		require.Same(t, link, s.Link)
	}
}

func TestRefToUnknownID(t *testing.T) {
	for _, in := range []*model.Inline{
		refInline("Nothing"),
		refInline("Nothing", textInline("some text")),
	} {
		lines, _ := newTestRenderer(80).Inlines([]*model.Inline{in}, 0, 0)
		require.Len(t, lines, 1)
		require.Len(t, lines[0].Spans, 1)
		require.Equal(t, render.Underline, lines[0].Spans[0].Style)
		require.Nil(t, lines[0].Spans[0].Link)
	}
}

func TestURLLinks(t *testing.T) {
	lines, _ := newTestRenderer(80).Inlines([]*model.Inline{
		urlInline("https://go.dev", textInline("the Go site")),
		textInline(" and "),
		urlInline("https://go.dev/doc"),
	}, 0, 0)
	require.Len(t, lines, 1)
	spans := linkSpans(lines)
	require.Len(t, spans, 2)
	require.Equal(t, "the Go site (https://go.dev)", spans[0].Text)
	require.Equal(t, &render.Link{URL: "https://go.dev"}, spans[0].Link)
	require.Equal(t, "https://go.dev/doc", spans[1].Text)
	require.Equal(t, &render.Link{URL: "https://go.dev/doc"}, spans[1].Link)
}

func TestContinued(t *testing.T) {
	long := "one two three four five six seven eight nine ten"
	r := newTestRenderer(24)

	t.Run("paragraphs", func(t *testing.T) {
		lines, _ := r.Blocks([]*model.Block{textBlock(long), textBlock("short")}, 4)
		require.Equal(t, []bool{false, true, true, false, false}, continuedOf(lines))
	})

	t.Run("after a label", func(t *testing.T) {
		lines, _ := r.Inlines([]*model.Inline{textInline(long)}, 12, 4)
		require.Equal(t, []bool{false, true, true}, continuedOf(lines))
	})

	t.Run("items of a list", func(t *testing.T) {
		lines, _ := r.Blocks([]*model.Block{bulletList(
			itemBlocks(textBlock(long)),
			itemBlocks(textBlock(long)),
		)}, 4)
		require.Equal(t, []bool{false, true, true, false, true, true}, continuedOf(lines))
	})

	t.Run("table", func(t *testing.T) {
		lines, _ := r.Blocks([]*model.Block{tableBlock(
			plainCells("A", "B"),
			[][]*model.Inline{
				cellInlines(textInline("a")),
				cellInlines(refInline("str.to_upper", textInline(long))),
			},
		)}, 0)
		require.Greater(t, len(lines), 3)
		for _, l := range lines {
			require.False(t, l.Continued, "%q", plainText(t, []render.Line{l}))
		}

		// A link of a cell is one link on all the lines of the cell.
		spans := linkSpans(lines)
		require.Greater(t, len(spans), 1)
		for _, s := range spans {
			require.Same(t, spans[0].Link, s.Link)
		}
	})
}

// TestIndentedLinesKeepWhatTheySay checks the lines that are indented after they
// are made: the first line of a paragraph and of an item of a list.
func TestIndentedLinesKeepWhatTheySay(t *testing.T) {
	ref := paraBlock(refInline("str.to_upper", textInline("here")))
	lines, _ := newTestRenderer(80).Blocks([]*model.Block{
		ref,
		bulletList(
			itemBlocks(ref),
			itemBlocks(pageKindsHeading(3, "three", "Three")),
			itemBlocks(pageKindsHeading(2, "two", "Two")),
		),
	}, 4)
	require.Equal(t, "    here\n\n    - here\n    - Three\n    - TWO\n", plainText(t, lines))

	require.Len(t, linkSpans(lines), 2)
	require.Equal(t, []headingLine{
		{Text: "    - Three", Level: 3, Anchor: "three"},
		{Text: "    - TWO", Level: 2, Anchor: "two"},
	}, headingLines(t, lines))
}

func TestHeadingsOfADoc(t *testing.T) {
	lines, _ := newTestRenderer(80).Blocks([]*model.Block{
		pageKindsHeading(2, "label", "Label"),
		textBlock("Text."),
		pageKindsHeading(3, "three", "Three"),
		pageKindsHeading(4, "four", "Four"),
	}, 4)
	require.Equal(t, []headingLine{
		{Text: "LABEL", Level: 2, Anchor: "label"},
		{Text: "    Three", Level: 3, Anchor: "three"},
		{Text: "    Four", Level: 4, Anchor: "four"},
	}, headingLines(t, lines))
}

// TestHeadingsOfAPage checks that the lines of the declaration and the labels of
// the sections are headings, and that the signatures under OVERLOADS are not.
func TestHeadingsOfAPage(t *testing.T) {
	docs := &model.Docs{
		Schema:   model.Schema,
		Packages: []*model.Package{{ID: "str"}},
		Entities: []*model.Entity{
			pageEntity("Str", model.KindBuiltinType, "", "Str", "Holds text."),
			pageEntity("Int", model.KindBuiltinType, "", "Int", "Holds an integer."),
			pageFuncEntity("str", "cut", "Cuts s.",
				pageOverload("Str", pageParam("s", "Str", textInline("what is cut."))),
				pageOverload("Str", pageParam("s", "Str"), pageParam("n", "Int", textInline("where."))),
			),
		},
	}
	require.Equal(t, []headingLine{
		{Text: "str.cut(s Str) Str", Level: 1},
		{Text: "str.cut(s Str, n Int) Str", Level: 1},
		{Text: "PARAMETERS", Level: 2},
		{Text: "OVERLOADS", Level: 2},
	}, headingLines(t, pageLines(t, docs, 80, "str.cut")))
}

// codeTexts returns, for each of lines, the text of the CodeBlock that it is of,
// and "-" when it is of none.
func codeTexts(lines []render.Line) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = "-"
		if l.Code != nil {
			out[i] = l.Code.Text
		}
	}
	return out
}

// TestExamples checks that every line of the code of an example is of one
// CodeBlock, its blank lines included, that every line of its output is of
// another, and that the line Output: and the blank lines around it are of none.
func TestExamples(t *testing.T) {
	code, output := "print(1)\n\nprint(2)\n", "1\n\n2\n"
	lines, _ := newTestRenderer(80).Blocks([]*model.Block{
		textBlock("Before."),
		outputBlock(code, output),
		textBlock("After."),
	}, 0)
	require.Equal(t, "Before.\n\n    print(1)\n\n    print(2)\n\nOutput:\n\n    1\n\n    2\n\nAfter.\n",
		plainText(t, lines))
	require.Equal(t, []string{
		"-", "-",
		code, code, code,
		"-", "-", "-",
		output, output, output,
		"-", "-",
	}, codeTexts(lines))

	for _, i := range []int{3, 4} {
		require.Same(t, lines[2].Code, lines[i].Code)
	}
	for _, i := range []int{9, 10} {
		require.Same(t, lines[8].Code, lines[i].Code)
	}
}

// TestExamplesOfOneText checks that two blocks of the same text, and an example
// whose output is its code, are not one CodeBlock.
func TestExamplesOfOneText(t *testing.T) {
	lines, _ := newTestRenderer(80).Blocks([]*model.Block{
		outputBlock("x", "x"),
		codeBlock("b3", "x"),
	}, 0)
	require.Equal(t, "    x\n\nOutput:\n\n    x\n\n    x\n", plainText(t, lines))
	require.NotSame(t, lines[0].Code, lines[4].Code)
	require.NotSame(t, lines[0].Code, lines[6].Code)
	require.NotSame(t, lines[4].Code, lines[6].Code)
}

// TestExampleThatStartsAnItem checks that the first line of an item of a list,
// which takes the marker of the item, is still of its example.
func TestExampleThatStartsAnItem(t *testing.T) {
	code := "a\nb"
	lines, _ := newTestRenderer(80).Blocks([]*model.Block{
		bulletList(itemBlocks(codeBlock("b3", code))),
	}, 0)
	require.Equal(t, "-     a\n      b\n", plainText(t, lines))
	require.Equal(t, []string{code, code}, codeTexts(lines))
	require.Same(t, lines[0].Code, lines[1].Code)
}

// TestWriteANSIRuns checks that WriteANSI writes neighbors of one Style as one
// run, whatever their links, and neighbors of two styles as two, even when both
// have the same sequence.
func TestWriteANSIRuns(t *testing.T) {
	line := render.Line{Spans: []render.Span{
		{Text: "a", Style: render.Bold, Link: &render.Link{ID: "str"}},
		{Text: "b", Style: render.Bold, Link: &render.Link{ID: "str"}},
		{Text: "c", Style: render.Bold},
		{Text: "d", Style: render.Bold | render.Code},
		{Text: "e"},
		{Text: "f", Link: &render.Link{ID: "str"}},
	}}
	require.Equal(t, "\x1b[1mabc\x1b[0m\x1b[1md\x1b[0mef\n", ansiText(t, []render.Line{line}, false))
	require.Equal(t, "\x1b[1mabc\x1b[0m\x1b[1;36md\x1b[0mef\n", ansiText(t, []render.Line{line}, true))
	require.Equal(t, "abcdef\n", plainText(t, []render.Line{line}))
}
