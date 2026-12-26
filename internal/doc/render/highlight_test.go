package render_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// The tests of this file check the styles of the examples (section 7.6 of
// specs/docs-tui.md).

// spansOfLines returns the spans of each of lines.
func spansOfLines(lines []render.Line) [][]render.Span {
	out := make([][]render.Span, len(lines))
	for i, l := range lines {
		out[i] = l.Spans
	}
	return out
}

// exampleSpans returns the spans of the lines of a code block of the language,
// which is at an indent of 4.
func exampleSpans(lang, text string) [][]render.Span {
	lines, _ := render.New(render.Config{}).Blocks([]*model.Block{codeBlock(lang, text)}, 0)
	return spansOfLines(lines)
}

// styled returns a span of text in style.
func styled(text string, style render.Style) render.Span {
	return render.Span{Text: text, Style: style}
}

// plain returns a span of text with no style.
func plain(text string) render.Span {
	return styled(text, 0)
}

func TestHighlightClasses(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []render.Span // The spans of the only line.
	}{
		{"keyword, names and punctuation", "var a = b.c(d)",
			[]render.Span{plain("    "), styled("var", render.Keyword), plain(" a = b.c(d)")}},
		{"string", `f("a b")`,
			[]render.Span{plain("    f("), styled(`"a b"`, render.String), plain(")")}},
		{"number", "f(1.5, x2)",
			[]render.Span{plain("    f("), styled("1.5", render.Number), plain(", x2)")}},
		{"regex and char", "r`a+` 'b'",
			[]render.Span{plain("    "), styled("r`a+`", render.String), plain(" "), styled("'b'", render.String)}},
		{"f-string with a hole", `f"a{n}"`,
			[]render.Span{plain("    "), styled(`f"a`, render.String), plain("{n}"), styled(`"`, render.String)}},
		{"exec literal", "e`ls -l`",
			[]render.Span{plain("    "), styled("e`ls", render.String), plain(" "), styled("-l`", render.String)}},
		{"comment after code", "x = 1  // one",
			[]render.Span{plain("    x = "), styled("1", render.Number), plain("  "), styled("// one", render.Comment)}},
		{"comment with a hash", "x # one",
			[]render.Span{plain("    x "), styled("# one", render.Comment)}},
		{"comment alone", "// one",
			[]render.Span{plain("    "), styled("// one", render.Comment)}},
		{"shebang", "#!/usr/bin/env bag3l\n",
			[]render.Span{plain("    "), styled("#!/usr/bin/env bag3l", render.Comment)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, [][]render.Span{tc.want}, exampleSpans("b3", tc.text))
		})
	}
}

// TestHighlightRows checks the lines of an example that has comments on lines of
// their own, blank lines, and a raw string that goes over three rows.
func TestHighlightRows(t *testing.T) {
	text := "  # first\r\n\r\nvar s = `one\r\n\r\n  two` # end\r\nif s {\r\n}\r\n"
	require.Equal(t, [][]render.Span{
		{plain("      "), styled("# first", render.Comment)},
		nil,
		{plain("    "), styled("var", render.Keyword), plain(" s = "), styled("`one", render.String)},
		nil,
		{plain("    "), styled("  two`", render.String), plain(" "), styled("# end", render.Comment)},
		{plain("    "), styled("if", render.Keyword), plain(" s {")},
		{plain("    }")},
	}, exampleSpans("b3", text))

	// The block keeps the text of the model, with its own line breaks.
	lines, _ := render.New(render.Config{}).Blocks([]*model.Block{codeBlock("b3", text)}, 0)
	for _, l := range lines {
		require.NotNil(t, l.Code)
		require.Equal(t, text, l.Code.Text)
		require.Same(t, lines[0].Code, l.Code)
		require.False(t, l.Prose)
	}
}

// TestHighlightTrimsRows checks that the white space at the end of a row goes,
// whatever the style of what it is in, and so do the blank rows at the ends.
func TestHighlightTrimsRows(t *testing.T) {
	text := "\n \t\nx # a\t \nvar s = `b\t\n\t\nc` \t\n\t\n"
	require.Equal(t, [][]render.Span{
		{plain("    x "), styled("# a", render.Comment)},
		{plain("    "), styled("var", render.Keyword), plain(" s = "), styled("`b", render.String)},
		nil,
		{plain("    "), styled("c`", render.String)},
	}, exampleSpans("b3", text))
}

// TestNotHighlighted checks the code that has no style: that which does not lex,
// all of it, and that of another language.
func TestNotHighlighted(t *testing.T) {
	tests := []struct {
		name string
		lang string
		text string
		want [][]render.Span
	}{
		{"an unknown character", "b3", "var a = 1\nb = @",
			[][]render.Span{{plain("    var a = 1")}, {plain("    b = @")}}},
		{"a string with no end", "b3", "var a = 1 # one\nb = \"two",
			[][]render.Span{{plain("    var a = 1 # one")}, {plain("    b = \"two")}}},
		{"sh", "sh", "if true; then echo \"a\" 1; fi # b",
			[][]render.Span{{plain("    if true; then echo \"a\" 1; fi # b")}}},
		{"text", "text", "var 1",
			[][]render.Span{{plain("    var 1")}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, exampleSpans(tc.lang, tc.text))
		})
	}
}

// FuzzHighlightKeepsTheText checks that highlighting changes no text: a b3 block
// reads as a block of text does, whether it lexes or not.
func FuzzHighlightKeepsTheText(f *testing.F) {
	for _, seed := range []string{
		"var a = 1 // one\n\t# two\t\n",
		"`a\r\n\n b` \r\nf\"x{ y # c\n}%\"",
		"e`ls 'a b' ~/{x}\n  -l`",
		"#!/bin/bag3l\n\na\rb \r",
		"\"no end",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		of := func(lang string) string {
			lines, _ := render.New(render.Config{}).Blocks([]*model.Block{codeBlock(lang, text)}, 0)
			return plainText(t, lines)
		}
		require.Equal(t, of("text"), of("b3"))
	})
}

func TestOutputIsNotHighlighted(t *testing.T) {
	lines, _ := render.New(render.Config{}).Blocks([]*model.Block{
		outputBlock("print(1)", "var 1 \"a\" # b"),
	}, 0)
	require.Equal(t, [][]render.Span{
		{plain("    print("), styled("1", render.Number), plain(")")},
		nil,
		{plain("Output:")},
		nil,
		{plain("    var 1 \"a\" # b")},
	}, spansOfLines(lines))
}

// TestHighlightedExampleThatStartsAnItem checks that the marker of an item of a
// list takes the place of the indent of an example that starts with a keyword.
func TestHighlightedExampleThatStartsAnItem(t *testing.T) {
	lines, _ := render.New(render.Config{}).Blocks([]*model.Block{
		bulletList(itemBlocks(codeBlock("b3", "var a\n  var b"))),
	}, 0)
	require.Equal(t, [][]render.Span{
		{plain("-     "), styled("var", render.Keyword), plain(" a")},
		{plain("        "), styled("var", render.Keyword), plain(" b")},
	}, spansOfLines(lines))
}
