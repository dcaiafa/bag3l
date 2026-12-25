package render_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// listTerminal returns the configuration of a list for a terminal of width columns.
func listTerminal(width int) render.ListConfig {
	return render.ListConfig{Terminal: true, Width: width}
}

// TestListPiped lists the search "read file" as it is when the output is not a
// terminal (section 8.3 of specs/doc_cli.md): nothing is cut, and the matches that
// are in the text only follow a blank line and their label.
func TestListPiped(t *testing.T) {
	lines := listSearch(t, listFixtureDocs(), "read file", render.ListConfig{})
	listRequireGolden(t, "list_piped.txt", lines, 0)
}

// TestListTerminalPlain lists the same search at a terminal of 60 columns: the
// summaries that do not fit are cut with an ellipsis, and no line is wider than 59
// cells, so that the last column of the terminal is free.
func TestListTerminalPlain(t *testing.T) {
	lines := listSearch(t, listFixtureDocs(), "read file", listTerminal(60))
	listRequireGolden(t, "list_terminal.txt", lines, 60)
}

// TestListTerminalANSI writes the same lines with their styles: the kinds are dim
// and the label is bold (section 6.2).
func TestListTerminalANSI(t *testing.T) {
	lines := listSearch(t, listFixtureDocs(), "read file", listTerminal(60))
	requireGolden(t, "list_terminal.ansi", ansiText(t, lines, true))
}

// TestListMany lists 25 matches, 18 by their key and 7 in the text only, at a
// terminal of 80 columns and piped. At the terminal the list stops at 20 things,
// the two groups counted together, so that the label of the second group has two
// things under it, and the last line says that 5 are left out; the label, the blank
// line and that line are not things. The column of keys is as wide as the longest
// key of what is shown, so the key that the cut leaves out does not widen it. Piped
// has all 25, and the matches and the model are as they were.
func TestListMany(t *testing.T) {
	docs := listManyDocs(18, 7)
	docsBefore, err := json.Marshal(docs)
	require.NoError(t, err)
	index := lookup.New(docs)
	matches := index.Search("item")
	require.Len(t, matches, 25)
	matchesBefore := slices.Clone(matches)
	r := render.New(render.Config{Index: index})

	t.Run("terminal", func(t *testing.T) {
		lines := r.SearchList(matches, listTerminal(80))
		require.Equal(t, 20, listThingCount(lines))
		require.Len(t, lines, 20+3)
		listRequireGolden(t, "list_many_terminal.txt", lines, 80)
	})
	t.Run("piped", func(t *testing.T) {
		lines := r.SearchList(matches, render.ListConfig{})
		require.Equal(t, 25, listThingCount(lines))
		require.Len(t, lines, 25+2)
		listRequireGolden(t, "list_many_piped.txt", lines, 0)
	})

	require.Equal(t, matchesBefore, matches)
	docsAfter, err := json.Marshal(docs)
	require.NoError(t, err)
	require.Equal(t, string(docsBefore), string(docsAfter))
}

// TestListCutsAtTheCap checks the two edges of the cut of 20 things: a list of
// exactly 20 is complete, with its label and nothing after it; and when the first
// group has the 20 things, the label of the second has nothing under it, so it is
// left out, and the last line counts the matches of both groups that are not shown.
func TestListCutsAtTheCap(t *testing.T) {
	tests := []struct {
		name             string
		keyed, mentioned int
		label            bool
		last             string
	}{
		{"exactly 20", 15, 5, true, "list.insert"},
		{"the first group fills the list", 20, 5, false, "… and 5 more"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lines := listSearch(t, listManyDocs(tc.keyed, tc.mentioned), "item", listTerminal(80))
			require.Equal(t, 20, listThingCount(lines))
			text := plainText(t, lines)
			require.Equal(t, tc.label, strings.Contains(text, "MENTIONED IN\n"))
			rows := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
			require.Contains(t, rows[len(rows)-1], tc.last)
		})
	}
}

// TestListOnlyText lists a search whose matches are all in the text: with no other
// match before it, the label is the first line, and no blank line is before it.
func TestListOnlyText(t *testing.T) {
	lines := listSearch(t, listFixtureDocs(), "checksum", render.ListConfig{})
	require.Equal(t, "MENTIONED IN\n", plainText(t, lines[:1]))
	listRequireGolden(t, "list_text_only.txt", lines, 0)
}

// TestListTopicAndSection lists a section, which shows the title of its topic and its
// heading, and a topic, which shows its title, first by its heading and then, in
// the text only, by what it says.
func TestListTopicAndSection(t *testing.T) {
	lines := listSearch(t, listFixtureDocs(), "fault", render.ListConfig{})
	listRequireGolden(t, "list_topic.txt", lines, 0)
}

// TestListEmptySummary lists a thing that has no summary yet between two that have
// one: its line ends with its key, with no space after it, and at a terminal where
// everything fits the list is the same, with no ellipsis for the summary that is not
// there.
func TestListEmptySummary(t *testing.T) {
	piped := listSearch(t, listFixtureDocs(), "flush", render.ListConfig{})
	listRequireGolden(t, "list_empty_summary.txt", piped, 0)

	terminal := listSearch(t, listFixtureDocs(), "flush", listTerminal(80))
	require.Equal(t, piped, terminal)
}

// TestListWide cuts summaries that have wide characters (2 cells each, 3 bytes)
// and accents (1 cell, 2 bytes) at a terminal of 40 columns, by cells: no line is
// wider than 39 cells, so that the last column is free, a summary that fits to the
// last of them is whole and has no ellipsis, and the others end in one. A wide
// character that would pass that width is not cut in half, so its line is a cell
// short.
func TestListWide(t *testing.T) {
	lines := listSearch(t, listFixtureDocs(), "width", listTerminal(40))
	require.Equal(t, 4, listThingCount(lines))
	for _, l := range lines {
		row := strings.TrimSuffix(plainText(t, []render.Line{l}), "\n")
		require.Equal(t, !strings.Contains(row, "width.fit"), strings.HasSuffix(row, "…"), "%q", row)
	}
	listRequireGolden(t, "list_wide.txt", lines, 40)
}

// TestListNarrow lists at a terminal that is too narrow for the kinds and the keys.
// A kind and a key are never cut, since a key has to work with --doc-get, so the
// lines have no summary, and no ellipsis, and the long ones pass the width.
func TestListNarrow(t *testing.T) {
	lines := listSearch(t, listFixtureDocs(), "read file", listTerminal(20))
	require.NotContains(t, plainText(t, lines), "…")
	listRequireGolden(t, "list_narrow.txt", lines, 0)
}

// TestListNoMatch checks that no match is no line: the command says that nothing
// matches, and prints no list.
func TestListNoMatch(t *testing.T) {
	r := render.New(render.Config{})
	require.Empty(t, r.SearchList(nil, listTerminal(80)))
	require.Empty(t, r.SearchList(nil, render.ListConfig{}))
}

// TestListAll lists at a terminal every one of 25 matches: none is left out and no
// line says so, while the summaries are still cut to the width. Without a terminal
// the list is complete as it is, and All changes nothing.
func TestListAll(t *testing.T) {
	docs := listManyDocs(18, 7)
	all := listTerminal(40)
	all.All = true

	lines := listSearch(t, docs, "item", all)
	require.Equal(t, 25, listThingCount(lines))
	require.Len(t, lines, 25+2) // The blank line and the label.
	require.Contains(t, plainText(t, lines), "…\n")
	require.NotContains(t, plainText(t, lines), "more")
	for _, l := range lines {
		require.LessOrEqual(t, cellsOfLine(t, l), 39, "%q", plainText(t, []render.Line{l}))
	}

	require.Equal(t,
		listSearch(t, docs, "item", render.ListConfig{}),
		listSearch(t, docs, "item", render.ListConfig{All: true}))
}

// TestListKeyIsALink checks that the key of each row of a search is a link to its
// thing, by its id, and that nothing else of a list is: not the padding after the
// key, and not the label.
func TestListKeyIsALink(t *testing.T) {
	lines := listSearch(t, listFixtureDocs(), "read file", render.ListConfig{})
	index := lookup.New(listFixtureDocs())
	matches := index.Search("read file")

	spans := linkSpans(lines)
	require.Len(t, spans, len(matches))
	for i, s := range spans {
		thing := matches[i].Thing()
		require.Equal(t, thing.Key(), s.Text)
		require.Equal(t, &render.Link{ID: thing.ID()}, s.Link)
		require.Zero(t, s.Style, "%q", s.Text)
	}
}

// TestThingList lists things that no search found: a row for each, in their order
// and in columns that they share, as SearchList lays a row out, with no label and
// no limit, and with the summaries cut at a terminal.
func TestThingList(t *testing.T) {
	docs := listManyDocs(18, 7)
	index := lookup.New(docs)
	things := index.Things()
	require.Len(t, things, 25)
	before := slices.Clone(things)
	r := render.New(render.Config{Index: index})

	lines := r.ThingList(things, listTerminal(40))
	require.Len(t, lines, 25)
	require.Equal(t, 25, listThingCount(lines))
	require.NotContains(t, plainText(t, lines), "MENTIONED IN")
	require.Contains(t, plainText(t, lines), "…\n")
	for i, l := range lines {
		require.LessOrEqual(t, cellsOfLine(t, l), 39, "%q", plainText(t, []render.Line{l}))
		spans := linkSpans(lines[i : i+1])
		require.Len(t, spans, 1)
		require.Equal(t, things[i].Key(), spans[0].Text)
		require.Equal(t, things[i].ID(), spans[0].Link.ID)
	}
	require.Equal(t, before, things)

	// The rows are those of a search that finds the things in this order.
	matches := index.Search("item")
	found := make([]lookup.Thing, len(matches))
	for i, m := range matches {
		found[i] = m.Thing()
	}
	searched := r.SearchList(matches, render.ListConfig{})
	searched = slices.DeleteFunc(searched, func(l render.Line) bool { return listThingCount([]render.Line{l}) == 0 })
	require.Equal(t, searched, r.ThingList(found, render.ListConfig{}))

	require.Empty(t, r.ThingList(nil, listTerminal(80)))
}

// TestSummary checks what Summary gives of a thing of each way that it is found:
// the summary of an entity and of a package, the title of a topic, Title › Heading
// for a section, and nothing for a thing with no doc.
func TestSummary(t *testing.T) {
	index := lookup.New(listFixtureDocs())
	tests := []struct{ id, want string }{
		{"file", "Provides functions to open, read and write files."},
		{"file.read_all", "Returns the whole content of a file, as a Str."},
		{"topic:errors", "Errors, try and catch"},
		{"topic:errors#faults", "Errors, try and catch › Faults"},
		{"file.flush", ""},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			thing, ok := index.Thing(tc.id)
			require.True(t, ok)
			require.Equal(t, tc.want, render.Summary(thing))
		})
	}
}
