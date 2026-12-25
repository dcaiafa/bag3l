package render_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// cellsOfLine returns the width of the text of l in display cells.
func cellsOfLine(t *testing.T, l render.Line) int {
	t.Helper()
	return ansi.StringWidth(strings.TrimSuffix(plainText(t, []render.Line{l}), "\n"))
}

// TestTargets checks the targets that Blocks returns for the fixture (section 6.4
// of specs/doc_cli.md): the links that are not shown as their key, in the order of
// the text and each once. The keys of an entity, of a builtin and of a package are
// not targets when a link shows them, and are when the link has a text of its own;
// a topic and a section never are keys, so they are targets either way.
func TestTargets(t *testing.T) {
	_, targets := newTestRenderer(80).Blocks(fixtureProse(), 4)
	want := []string{
		"topic:errors",             // No text: its title is not its key.
		"topic:errors#faults",      // No text: Title › Heading.
		"global.print",             // Shown as its key before, and with a text now.
		"str.LinesOptions",         // With a text, in an item of a list.
		"topic:errors#error-types", // With a text, in a cell of a table.
	}
	require.Equal(t, want, targets)

	// Inlines returns them as well, and a link to a thing that the index does not
	// know is shown as its id, and is no target.
	lines, targets := newTestRenderer(80).Inlines([]*model.Inline{
		refInline("str.to_upper"), textInline(" "), refInline("topic:errors"), textInline(" "),
		refInline("str.to_upper", textInline("again")), textInline(" "), refInline("Nothing"),
	}, 0, 0)
	require.Equal(t, []string{"topic:errors", "str.to_upper"}, targets)
	require.Equal(t, "str.to_upper Errors, try and catch again Nothing\n", plainText(t, lines))
}

// TestProseLinesFitTheWidth checks that no Prose line is wider than the width, and
// that nothing of the fixture is: its code and its tables fit as well.
func TestProseLinesFitTheWidth(t *testing.T) {
	for _, width := range []int{80, 40} {
		lines, _ := newTestRenderer(width).Blocks(fixtureProse(), 4)
		prose := 0
		for _, l := range lines {
			require.LessOrEqual(t, cellsOfLine(t, l), width, "%q", plainText(t, []render.Line{l}))
			if l.Prose {
				prose++
			}
		}
		require.Greater(t, prose, 20, "width %d", width)
	}
}

// TestWideCharactersWrapByCells checks that prose wraps by display cells: "héllo"
// is 5 wide, though it is 6 bytes, and "日本語" is 6, though it is 3 runes.
func TestWideCharactersWrapByCells(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		width int
		want  string
	}{
		{"accents fit exactly", "héllo héllo héllo", 17, "héllo héllo héllo\n"},
		{"accents do not fit", "héllo héllo héllo", 16, "héllo héllo\nhéllo\n"},
		{"wide characters fit exactly", "日本語 日本語 日本語", 20, "日本語 日本語 日本語\n"},
		{"wide characters do not fit", "日本語 日本語 日本語", 19, "日本語 日本語\n日本語\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := render.New(render.Config{Width: tc.width})
			lines, _ := r.Blocks([]*model.Block{textBlock(tc.text)}, 0)
			require.Equal(t, tc.want, plainText(t, lines))
		})
	}
}

// TestTableAlignsByCells checks that the columns of a table start at one cell on
// every line, whatever the width of the characters of the first column.
func TestTableAlignsByCells(t *testing.T) {
	table := tableBlock(
		plainCells("Word", "Cells"),
		plainCells("héllo", "5"),
		plainCells("日本語", "6"),
		plainCells("abc", "3"),
	)
	lines, _ := newTestRenderer(80).Blocks([]*model.Block{table}, 0)
	got := strings.Split(strings.TrimSuffix(plainText(t, lines), "\n"), "\n")
	require.Len(t, got, 5)
	for i, second := range []string{"Cells", "-----", "5", "6", "3"} {
		at := strings.LastIndex(got[i], second)
		require.Equal(t, 8, ansi.StringWidth(got[i][:at]), "line %d: %q", i, got[i])
	}
}

// TestInlinesFirstAndIndent checks what the comment of Inlines says to the callers
// that print a label before it: the first line has no indent and has room for the
// width less first, and the other lines have indent spaces and room for the width
// less indent.
func TestInlinesFirstAndIndent(t *testing.T) {
	// The parameters of a page: the name, padded, and the text hanging under itself.
	r := render.New(render.Config{Width: 40})
	text := cellInlines(textInline("what to replace: a Str, which is searched for as it is, or a Regex, which matches a pattern."))
	lines, targets := r.Inlines(text, 10, 10)
	require.Empty(t, targets)
	require.Equal(t, "what to replace: a Str, which", lines[0].Spans[0].Text, "no indent on the first line")
	require.True(t, strings.HasPrefix(lines[1].Spans[0].Text, strings.Repeat(" ", 10)+"is"))

	lines[0] = render.Line{Spans: append([]render.Span{{Text: "    old   "}}, lines[0].Spans...), Prose: true}
	want := `    old   what to replace: a Str, which
          is searched for as it is, or a
          Regex, which matches a
          pattern.
`
	require.Equal(t, want, plainText(t, lines))
	for _, l := range lines {
		require.True(t, l.Prose)
	}

	// A first that is not the indent: a label of 12 cells, and the rest at 4.
	r = render.New(render.Config{Width: 20})
	lines, _ = r.Inlines(cellInlines(textInline("aaa bbb ccc ddd eee fff ggg hhh iii jjj")), 12, 4)
	require.Equal(t, "aaa bbb\n    ccc ddd eee fff\n    ggg hhh iii jjj\n", plainText(t, lines))

	// No text, no line.
	lines, _ = r.Inlines(cellInlines(textInline("  ")), 12, 4)
	require.Empty(t, lines)
}

// TestDesignExample checks the layout of the example of section 1 of
// specs/doc_cli.md: a doc at an indent of 4, the code at 8, and the output after
// a line Output: at 4, with a blank line between each.
func TestDesignExample(t *testing.T) {
	doc := []*model.Block{
		textBlock("Returns s with every letter mapped to its upper case."),
		outputBlock("import \"str\"\n\nprint(str.to_upper(\"héllo\"))", "HÉLLO"),
	}
	lines, targets := newTestRenderer(80).Blocks(doc, 4)
	require.Empty(t, targets)
	want := `    Returns s with every letter mapped to its upper case.

        import "str"

        print(str.to_upper("héllo"))

    Output:

        HÉLLO
`
	require.Equal(t, want, plainText(t, lines))
}

// TestWrongWidths checks what Line says about the lines that pass the width: a word
// that is wider than the room is not broken, its line is not Prose, and neither is
// a table that cannot be narrowed enough; a table that can be is narrowed, and
// still as wide as the width lets it be.
func TestWrongWidths(t *testing.T) {
	word := "encoding/json.EncodeOptions.some_name_that_is_wider_than_forty_cells"
	lines, _ := render.New(render.Config{Width: 40}).Blocks([]*model.Block{textBlock("See " + word + " for more.")}, 4)
	require.Equal(t, "    See\n    "+word+"\n    for more.\n", plainText(t, lines))
	require.Len(t, lines, 3)
	require.Equal(t, []bool{true, false, true}, []bool{lines[0].Prose, lines[1].Prose, lines[2].Prose})

	// Narrowed, the two columns together, which is a line shorter than B alone:
	// both are wrapped at 9, which leaves A 7 cells wide and B 5, and B, the widest
	// as written, takes the 6 cells that this leaves.
	r := render.New(render.Config{Width: 20})
	lines, _ = r.Blocks([]*model.Block{tableBlock(
		plainCells("A", "B"),
		plainCells("one two three four", "alpha beta gamma delta"),
	)}, 0)
	want := `A        B
-------  -----------
one two  alpha beta
three    gamma delta
four
`
	require.Equal(t, want, plainText(t, lines))
	for _, l := range lines {
		require.True(t, l.Prose)
	}

	// Not narrowed enough: the word of A is as wide as the width.
	lines, _ = r.Blocks([]*model.Block{tableBlock(
		plainCells("A", "B"),
		plainCells("abcdefghijklmnopqrst", "one two three four five"),
	)}, 0)
	got := plainText(t, lines)
	require.Contains(t, got, "abcdefghijklmnopqrst  one\n")
	for _, l := range lines {
		require.False(t, l.Prose)
		require.LessOrEqual(t, cellsOfLine(t, l), 20+2+5)
	}
}

// TestWriteANSI checks the sequences that WriteANSI writes, and what WritePlain
// writes of the same lines: no escape at all.
func TestWriteANSI(t *testing.T) {
	span := func(text string, style render.Style) render.Span {
		return render.Span{Text: text, Style: style}
	}
	all := render.Bold | render.Dim | render.Italic | render.Underline | render.Code
	tests := []struct {
		name  string
		line  render.Line
		color bool
		want  string
	}{
		{"plain text has nothing around it", render.Line{Spans: []render.Span{span("plain", 0)}}, true, "plain\n"},
		{"reset after a span", render.Line{Spans: []render.Span{span("a ", 0), span("b", render.Bold), span(" c", 0)}}, true,
			"a \x1b[1mb\x1b[0m c\n"},
		{"each attribute", render.Line{Spans: []render.Span{
			span("b", render.Bold), span("d", render.Dim), span("i", render.Italic), span("u", render.Underline),
		}}, true, "\x1b[1mb\x1b[0m\x1b[2md\x1b[0m\x1b[3mi\x1b[0m\x1b[4mu\x1b[0m\n"},
		{"styles combine", render.Line{Spans: []render.Span{span("x", render.Bold|render.Italic)}}, true, "\x1b[1;3mx\x1b[0m\n"},
		{"code is cyan", render.Line{Spans: []render.Span{span("x", render.Code)}}, true, "\x1b[36mx\x1b[0m\n"},
		{"a keyword is bold and magenta", render.Line{Spans: []render.Span{span("x", render.Keyword)}}, true,
			"\x1b[1;35mx\x1b[0m\n"},
		{"a string is green", render.Line{Spans: []render.Span{span("x", render.String)}}, true, "\x1b[32mx\x1b[0m\n"},
		{"a number is cyan", render.Line{Spans: []render.Span{span("x", render.Number)}}, true, "\x1b[36mx\x1b[0m\n"},
		{"a comment is dim and italic", render.Line{Spans: []render.Span{span("x", render.Comment)}}, true,
			"\x1b[2;3mx\x1b[0m\n"},
		{"all of them", render.Line{Spans: []render.Span{span("x", all)}}, true, "\x1b[1;2;3;4;36mx\x1b[0m\n"},
		{"no color: code is plain", render.Line{Spans: []render.Span{span("x", render.Code)}}, false, "x\n"},
		{"no color: a keyword is bold", render.Line{Spans: []render.Span{span("x", render.Keyword)}}, false,
			"\x1b[1mx\x1b[0m\n"},
		{"no color: a string is plain", render.Line{Spans: []render.Span{span("x", render.String)}}, false, "x\n"},
		{"no color: a number is plain", render.Line{Spans: []render.Span{span("x", render.Number)}}, false, "x\n"},
		{"no color: a comment is dim and italic", render.Line{Spans: []render.Span{span("x", render.Comment)}}, false,
			"\x1b[2;3mx\x1b[0m\n"},
		{"no color: the attributes stay", render.Line{Spans: []render.Span{span("x", all)}}, false, "\x1b[1;2;3;4mx\x1b[0m\n"},
		{"a blank line", render.Line{}, true, "\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, ansiText(t, []render.Line{tc.line}, tc.color))
			plain := plainText(t, []render.Line{tc.line})
			requireNoEscape(t, plain)
			require.Equal(t, ansi.Strip(tc.want), plain)
		})
	}
}

// failingWriter is a writer that fails.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// TestWritersReturnTheError checks that the writers return the error of the
// writer that they write to.
func TestWritersReturnTheError(t *testing.T) {
	lines := []render.Line{{Spans: []render.Span{{Text: "x"}}}}
	require.EqualError(t, render.WritePlain(failingWriter{}, lines), "disk full")
	require.EqualError(t, render.WriteANSI(failingWriter{}, lines, true), "disk full")
}

// TestTableWithoutHead checks a table whose head cells are empty, as one that is
// written without a head is: it has no head line and no rule under it, and neither
// it nor a row of empty cells gives a blank line, which would pass for the end of
// the block.
func TestTableWithoutHead(t *testing.T) {
	table := tableBlock(
		plainCells("", ""),
		plainCells("a", "b"),
		plainCells("", ""),
		plainCells("ccc", "d"),
	)
	lines, _ := newTestRenderer(80).Blocks([]*model.Block{textBlock("Before."), table, textBlock("After.")}, 4)
	require.Equal(t, "    Before.\n\n    a    b\n    ccc  d\n\n    After.\n", plainText(t, lines))
	for _, l := range lines {
		require.Equal(t, len(l.Spans) > 0, l.Prose, "only a blank line is not Prose here: %q", plainText(t, []render.Line{l}))
	}

	// A table that has only empty cells is no block at all.
	lines, _ = newTestRenderer(80).Blocks([]*model.Block{tableBlock(plainCells("", ""), plainCells("", ""))}, 4)
	require.Empty(t, lines)
}

// TestTableTakesTheShorterLayout checks how a table that is too wide is narrowed
// (section 6.3 of specs/doc_cli.md): its widest column wraps and the others are as
// written, unless that leaves the column so narrow that wrapping the widest
// columns together makes the table shorter.
func TestTableTakesTheShorterLayout(t *testing.T) {
	a := "aa aa aa aa aa aa aa aa aa aa" // 29 cells.

	// The widest column alone: it is still 14 wide, and the table would be as long
	// with both wrapped.
	lines, _ := render.New(render.Config{Width: 40}).Blocks([]*model.Block{tableBlock(
		plainCells("A", "B"),
		plainCells(a, "bb bb bb bb bb bb bb bb"),
	)}, 0)
	want := "A" + strings.Repeat(" ", 15) + "B\n" +
		strings.Repeat("-", 14) + "  " + strings.Repeat("-", 23) + "\n" +
		"aa aa aa aa aa  bb bb bb bb bb bb bb bb\n" +
		"aa aa aa aa aa\n"
	require.Equal(t, want, plainText(t, lines))

	// Together: alone, the widest column would be 8 wide beside one of 20, and the
	// table two lines longer.
	lines, _ = render.New(render.Config{Width: 30}).Blocks([]*model.Block{tableBlock(
		plainCells("A", "B"),
		plainCells(a, "cccccc cccccc cccccc cccccc"),
	)}, 0)
	want = "A" + strings.Repeat(" ", 15) + "B\n" +
		strings.Repeat("-", 14) + "  " + strings.Repeat("-", 13) + "\n" +
		"aa aa aa aa aa  cccccc cccccc\n" +
		"aa aa aa aa aa  cccccc cccccc\n"
	require.Equal(t, want, plainText(t, lines))
}

// TestLabelLinksAreTargets checks that a link in a heading of level 2, which is
// printed in upper case, is a target though it has no text of its own:
// STR.TO_UPPER is not a key (section 6.4 of specs/doc_cli.md). In a heading of
// level 3 the same link shows its key, and is no target.
func TestLabelLinksAreTargets(t *testing.T) {
	heading := func(level int) *model.Block {
		return &model.Block{T: model.BlockHeading, Level: level, Anchor: "using", C: []*model.Inline{
			textInline("Using "), refInline("topic:errors"), textInline(" and "), refInline("str.to_upper"),
		}}
	}
	lines, targets := newTestRenderer(80).Blocks([]*model.Block{heading(2)}, 4)
	require.Equal(t, "USING ERRORS, TRY AND CATCH AND STR.TO_UPPER\n", plainText(t, lines))
	require.Equal(t, []string{"topic:errors", "str.to_upper"}, targets)

	lines, targets = newTestRenderer(80).Blocks([]*model.Block{heading(3)}, 4)
	require.Equal(t, "    Using Errors, try and catch and str.to_upper\n", plainText(t, lines))
	require.Equal(t, []string{"topic:errors"}, targets)
}

// TestCodeOfSpaces checks that an inline code that is only spaces, which shows
// nothing, is white space and no word: alone it gives no line, where a blank one
// would double the blank line between two blocks, and between two words it is the
// space between them.
func TestCodeOfSpaces(t *testing.T) {
	r := newTestRenderer(80)
	lines, _ := r.Blocks([]*model.Block{textBlock("Before."), paraBlock(codeInline(" ")), textBlock("After.")}, 4)
	require.Equal(t, "    Before.\n\n    After.\n", plainText(t, lines))

	lines, _ = r.Inlines([]*model.Inline{codeInline("  ")}, 4, 4)
	require.Empty(t, lines)

	lines, _ = r.Inlines([]*model.Inline{textInline("a"), codeInline(" "), textInline("b")}, 0, 0)
	require.Equal(t, "a b\n", plainText(t, lines))
}
