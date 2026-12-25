package render_test

import (
	"slices"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// The tests of this file check the home page (section 4.3 of specs/docs-tui.md).

// homeDocs returns the model of pageKindsDocs, which has topics in two sections,
// with a package whose id is so long that, on a narrow terminal, the names of
// PACKAGES leave no room beside them.
func homeDocs() *model.Docs {
	docs := pageKindsDocs()
	docs.Packages = append(docs.Packages, &model.Package{
		ID: "encoding/base64", Documented: true, Summary: "Encodes bytes as base64 text, and decodes them.",
	})
	return docs
}

// homeLines returns the home page of docs, laid out at the width.
func homeLines(docs *model.Docs, width int) []render.Line {
	return render.New(render.Config{Index: lookup.New(docs), Width: width}).Home()
}

// TestHomeGolden checks the home page, plain, at the widths of 80 and 40 against
// its golden files.
func TestHomeGolden(t *testing.T) {
	tests := []struct {
		width  int
		golden string
	}{
		{80, "home.txt"},
		{40, "home_40.txt"},
	}
	for _, tc := range tests {
		t.Run(tc.golden, func(t *testing.T) {
			lines := homeLines(homeDocs(), tc.width)
			for _, l := range lines {
				if l.Prose {
					require.LessOrEqual(t, cellsOfLine(t, l), tc.width)
				}
			}
			got := plainText(t, lines)
			requireNoEscape(t, got)
			requireGolden(t, tc.golden, got)
		})
	}
}

// homeTopic returns a topic with what the home page reads of one.
func homeTopic(id, title, section string, order int) *model.Topic {
	return &model.Topic{ID: id, Title: title, Section: section, Order: order}
}

// homeType returns a builtin value type that has no summary.
func homeType(name string) *model.Entity {
	return pageEntity(name, model.KindBuiltinType, "", name, "")
}

// TestHomeOrder checks the order of the sections and of their rows, which does
// not depend on the order of the model.
func TestHomeOrder(t *testing.T) {
	docs := &model.Docs{
		Schema:   model.Schema,
		Packages: []*model.Package{{ID: "maps"}, {ID: "accum"}, {ID: "global"}, {ID: "Zed"}},
		Entities: []*model.Entity{homeType("map"), homeType("Str"), homeType("any"), homeType("Map"), homeType("Bool")},
		Topics: []*model.Topic{
			homeTopic("topic:tool", "Tool", "tools", 1),
			homeTopic("topic:odd", "Odd", "recipes", 2),
			homeTopic("topic:same-b", "Same", "language", 3),
			homeTopic("topic:beta", "Beta", "language", 2),
			homeTopic("topic:prog", "Prog", "programs", 1),
			homeTopic("topic:none", "None", "", 1),
			homeTopic("topic:same-a", "Same", "language", 3),
			homeTopic("topic:alpha", "Alpha", "language", 2),
			homeTopic("topic:lib", "Lib", "library", 1),
			homeTopic("topic:zeta", "Zeta", "language", 1),
		},
	}
	const want = `Bag3l documentation

LANGUAGE
    zeta    Zeta
    alpha   Alpha
    beta    Beta
    same-a  Same
    same-b  Same

LIBRARY
    lib  Lib

PROGRAMS
    prog  Prog

TOOLS
    tool  Tool

OTHER
    none  None
    odd   Odd

TYPES
    any
    Bool
    Map
    map
    Str

PACKAGES
    builtins
    Zed
    accum
    maps
`
	lines := homeLines(docs, 80)
	require.Equal(t, want, plainText(t, lines))

	slices.Reverse(docs.Packages)
	slices.Reverse(docs.Entities)
	slices.Reverse(docs.Topics)
	require.Equal(t, lines, homeLines(docs, 80))
}

// TestHomeHeadings checks that the title is a heading of level 1 and each label
// one of level 2, and that a section with no row is left out.
func TestHomeHeadings(t *testing.T) {
	require.Equal(t, []headingLine{
		{Text: "Bag3l documentation", Level: 1},
		{Text: "LANGUAGE", Level: 2},
		{Text: "TOOLS", Level: 2},
		{Text: "TYPES", Level: 2},
		{Text: "PACKAGES", Level: 2},
	}, headingLines(t, homeLines(homeDocs(), 80)))
}

// TestHomeLinks checks that the name of every row is a link to its thing, with no
// style, also when the rows of a section are stacked. Sections of topics and the
// members of packages have no row.
func TestHomeLinks(t *testing.T) {
	want := []pageLink{
		{"errors", "topic:errors"},
		{"installing", "topic:installing"},
		{"Any", "Any"}, {"Bool", "Bool"}, {"Int", "Int"}, {"Iter", "Iter"}, {"Reader", "Reader"}, {"Str", "Str"},
		{"builtins", "global"},
		{"encoding/base64", "encoding/base64"},
		{"encoding/xml", "encoding/xml"},
		{"error", "error"},
		{"str", "str"},
		{"time", "time"},
	}
	for _, width := range []int{80, 40} {
		lines := homeLines(homeDocs(), width)
		require.Equal(t, want, pageOwnLinks(t, lines), "at %d", width)
		for _, s := range linkSpans(lines) {
			require.Zero(t, s.Style, "%q at %d", s.Text, width)
		}
	}
}

// TestHomeOfEmptyModel checks that the home page of a model with nothing in it is
// the title alone, in bold.
func TestHomeOfEmptyModel(t *testing.T) {
	const want = "\x1b[1mBag3l documentation\x1b[0m\n"
	require.Equal(t, want, ansiText(t, homeLines(&model.Docs{}, 80), true))
	require.Equal(t, want, ansiText(t, render.New(render.Config{}).Home(), true))
}
