package render_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// pageKindsPage returns the page of the thing with the id in the model of
// pageKindsDocs, laid out at the width.
func pageKindsPage(t *testing.T, width int, id string) []render.Line {
	t.Helper()
	return pageLines(t, pageKindsDocs(), width, id)
}

// TestPageKindsGolden checks the page of one thing of each kind but a function,
// plain at the width of 80, against its golden file. The golden files are read next
// to the examples of sections 7.2 to 7.6 of specs/doc_cli.md: the two packages (time,
// whose names are in one column across its constants, types and functions, and
// global), a type with a typename and a TAKEN BY of two packages that wraps, a
// builtin value type whose doc has headings of level 2, a struct, a field, a
// constant, a topic with headings of levels 2 and 3, and one of its sections that
// holds two of level 3. Of the topic installing, whose headings are in the items of a
// list as well and go down to level 4: the topic, with its contents at three levels;
// the section that holds the list, which prints it whole; and a section whose item
// holds a list of its own.
func TestPageKindsGolden(t *testing.T) {
	tests := []struct{ id, golden string }{
		{"time", "page_package.txt"},
		{"global", "page_package_global.txt"},
		{"time.Time", "page_type.txt"},
		{"Str", "page_type_builtin.txt"},
		{"str.LinesOptions", "page_struct.txt"},
		{"global.PrintTableOptions.padding", "page_field.txt"},
		{"time.HOUR", "page_const.txt"},
		{"topic:errors", "page_topic.txt"},
		{"topic:errors#catching-errors", "page_section.txt"},
		{"topic:installing", "page_topic_installing.txt"},
		{"topic:installing#steps", "page_section_with_list.txt"},
		{"topic:installing#on-linux", "page_section_in_item.txt"},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			got := plainText(t, pageKindsPage(t, 80, tc.id))
			requireNoEscape(t, got)
			requireGolden(t, tc.golden, got)
		})
	}
}

// TestPageKindsSectionsInItems checks the pages of the sections whose heading is in
// an item of a list (section 7.6 of specs/doc_cli.md, and docfile.go: such a heading
// is in headings, so it has a key): what is under the heading in its item, up to the
// next heading of the same or a higher level in the item, or to the end of the item,
// and nothing of what follows the item or the list.
func TestPageKindsSectionsInItems(t *testing.T) {
	tests := []struct{ id, want string }{
		// Two levels down: an item of a list that is in an item.
		{"topic:installing#from-a-package", "Installing bag3l › From a package\n\n" +
			"    Run the package manager of your distribution.\n"},
		{"topic:installing#from-the-source", "Installing bag3l › From the source\n\n" +
			"    Build the program with the Go tool.\n\n        go build ./cmd/bag3l\n"},
		// The last heading of its item: neither the second item nor the paragraph that
		// follows the list is under it.
		{"topic:installing#on-windows", "Installing bag3l › On Windows\n\n" +
			"    Download the installer, and run it.\n"},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			require.Equal(t, tc.want, plainText(t, pageKindsPage(t, 80, tc.id)))
		})
	}
}

// TestPageKindsDeclarations checks the first line of the page of each kind: bold, not
// Prose, and naming the thing by its shortest key (D6), which is its id but for a
// thing of global (type Iterator), with the type of a constant and of a field as
// section 6.5 says (a type of the own package is unqualified).
func TestPageKindsDeclarations(t *testing.T) {
	tests := []struct{ id, want string }{
		{"time", `import "time"`},
		{"encoding/xml", `import "encoding/xml"`}, // The import has the whole id, not "xml".
		{"global", "builtins (no import needed)"},
		{"time.Time", "type time.Time"},
		{"global.Iterator", "type Iterator"},
		{"Str", "type Str"},
		{"str.LinesOptions", "struct str.LinesOptions"},
		{"global.PrintTableOptions", "struct PrintTableOptions"},
		{"str.LinesOptions.max_line_size", "str.LinesOptions.max_line_size Int"},
		{"global.PrintTableOptions.padding", "PrintTableOptions.padding Int"},
		{"time.HOUR", "const time.HOUR Duration"},
		{"error.Parse", "const error.Parse ErrorType"},
		{"topic:errors", "Errors, try and catch"},
		{"topic:errors#faults", "Errors, try and catch › Faults"},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			lines := pageKindsPage(t, 80, tc.id)
			require.NotEmpty(t, lines)
			var text strings.Builder
			for _, s := range lines[0].Spans {
				require.Equal(t, render.Bold, s.Style, "%q", s.Text)
				text.WriteString(s.Text)
			}
			require.Equal(t, tc.want, text.String())
			require.False(t, lines[0].Prose)
		})
	}
}

// TestPageKindsStyles checks that what a page adds to its prose has no style, but
// the declaration and the labels, which are bold (section 6.2), and which lines are
// Prose: the rows that hold wrapped text are, and the line type(v) is, a name and
// a type under FIELDS, and a key under USED BY are not.
func TestPageKindsStyles(t *testing.T) {
	tests := []struct {
		id     string
		prefix string // What the line starts with.
		bold   bool
		prose  bool
	}{
		{"time.Time", "TAKEN BY", true, false},
		{"time.Time", `    type(v) is "time"`, false, false},
		{"time.Time", "    builtins  ", false, true},
		{"str.LinesOptions", "FIELDS", true, false},
		{"str.LinesOptions", "    keep_ends Bool", false, false},
		{"str.LinesOptions", "USED BY", true, false},
		{"str.LinesOptions", "    str.count_lines", false, false},
		{"topic:errors", "CONTENTS", true, false},
		{"topic:errors", "    errors#faults  ", false, true},
		{"time", "CONSTANTS", true, false},
		{"time", "    HOUR  ", false, true},
		{"time", "    unix_nano", false, false}, // No summary: its row is its name.
	}
	for _, tc := range tests {
		t.Run(tc.id+"/"+strings.TrimSpace(tc.prefix), func(t *testing.T) {
			l := pageFindLine(t, pageKindsPage(t, 80, tc.id), tc.prefix)
			for _, s := range l.Spans {
				if tc.bold {
					require.Equal(t, render.Bold, s.Style, "%q", s.Text)
				} else {
					require.Zero(t, s.Style, "%q", s.Text)
				}
			}
			require.Equal(t, tc.prose, l.Prose)
		})
	}
}

// TestPageKindsFieldLinks checks that a link in the doc of a field that FIELDS
// prints is a link of the page of the struct: it is shown with its text under
// FIELDS, and its target is under SEE ALSO. The struct's own links, which show their
// keys, are not there.
func TestPageKindsFieldLinks(t *testing.T) {
	text := plainText(t, pageKindsPage(t, 80, "str.LinesOptions"))
	fields, seeAlso, found := strings.Cut(text, "\nSEE ALSO\n")
	require.True(t, found, "the page has no SEE ALSO:\n%s", text)
	require.Contains(t, pageKindsFlat(fields), "raises a parse error when it reaches a line")
	require.Equal(t, []string{"error.Parse"}, pageKindsKeysOf(seeAlso))
}

// TestPageKindsTopic checks what the golden file of the topic does not show: at the
// width of 40 the keys of CONTENTS leave no room beside them, so each title is under
// its key, and the title of a heading of level 3 is 2 further in; and SEE ALSO has
// the related, then the target of the link with a text of its own, and not the
// section Faults, which the doc links to and CONTENTS lists.
func TestPageKindsTopic(t *testing.T) {
	narrow := plainText(t, pageKindsPage(t, 40, "topic:errors"))
	require.Contains(t, narrow, "    errors#catching-errors\n        Catching errors\n    errors#typed-clauses\n          Typed clauses\n")

	wide := plainText(t, pageKindsPage(t, 80, "topic:errors"))
	require.Contains(t, pageKindsFlat(wide), "which ends it: Errors, try and catch › Faults says which failures")
	_, seeAlso, found := strings.Cut(wide, "\nSEE ALSO\n")
	require.True(t, found, wide)
	require.Equal(t, []string{"error", "error.new", "error.is", "print"}, pageKindsKeysOf(seeAlso))
}

// pageKindsFlat returns text on one line, with one space where it has white space, so
// that what it says can be found wherever its lines break.
func pageKindsFlat(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// pageKindsKeysOf returns the first word of each line of a section that is not a
// continuation of the one before: the keys of SEE ALSO.
func pageKindsKeysOf(section string) []string {
	var keys []string
	for line := range strings.Lines(section) {
		if strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "     ") {
			keys = append(keys, strings.Fields(line)[0])
		}
	}
	return keys
}

// TestPageKindsEmptySection checks the page of a section that has nothing under its
// heading: its declaration alone, with no SEE ALSO either.
func TestPageKindsEmptySection(t *testing.T) {
	docs := &model.Docs{Schema: model.Schema, Topics: []*model.Topic{{
		ID: "topic:t", Title: "T",
		Headings: []*model.Heading{{Anchor: "a", Level: 2, Title: "A"}, {Anchor: "b", Level: 2, Title: "B"}},
		Doc:      []*model.Block{pageKindsHeading(2, "a", "A"), pageKindsHeading(2, "b", "B"), textBlock("Text of B.")},
	}}}
	require.Equal(t, "T › A\n", plainText(t, pageLines(t, docs, 80, "topic:t#a")))
	require.Equal(t, "T › B\n\n    Text of B.\n", plainText(t, pageLines(t, docs, 80, "topic:t#b")))
}

// TestPageKindsSectionEnds checks where the body of a section ends at the top level of
// the doc (section 7.6 of specs/doc_cli.md): at the next heading of a higher level as
// well as at one of the same level. Slow starts, of level 3, holds Imports, of level
// 4, and the heading of level 2 that follows ends both of them.
func TestPageKindsSectionEnds(t *testing.T) {
	tests := []struct{ id, want string }{
		{"topic:installing#slow-starts", "Installing bag3l › Slow starts\n\n" +
			"    A slow start is a lot to compile. Time it with the time package.\n\n" +
			"    Imports\n\n" +
			"    Each import is compiled, even one that is not used.\n"},
		{"topic:installing#imports", "Installing bag3l › Imports\n\n" +
			"    Each import is compiled, even one that is not used.\n"},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			require.Equal(t, tc.want, plainText(t, pageKindsPage(t, 80, tc.id)))
		})
	}
}

// TestPageKindsSectionHasNoSeeAlso checks that the page of a section has no SEE ALSO
// (section 7.6 of specs/doc_cli.md), though what is under its heading has a link with
// a text of its own: the link is in the text, and its target is not listed.
func TestPageKindsSectionHasNoSeeAlso(t *testing.T) {
	tests := []struct{ id, link string }{
		{"topic:installing#steps", "Run a program that calls print, and see"},
		{"topic:installing#slow-starts", "Time it with the time package."},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			text := plainText(t, pageKindsPage(t, 80, tc.id))
			require.Contains(t, pageKindsFlat(text), tc.link)
			require.NotContains(t, text, "SEE ALSO")
		})
	}
}

// TestPageKindsDeprecated checks the pages of the things of encoding/xml, which are
// deprecated, against their golden files, plain at the width of 80. DEPRECATED: and its
// text come after the declaration of a package, a type, a struct, a constant and a field,
// and in the entry of a field under FIELDS; in a type, after the line type(v) is
// (section 7 of specs/doc_cli.md). The pages show as well, for encoding/xml:
//
//   - a function with two overloads is one row of its package, and the import has the
//     whole id (section 7.2);
//   - TAKEN BY names the package by its key (section 7.3);
//   - USED BY has a function whose second overload alone takes the struct (section
//     7.4);
//   - Field of KEY. is before SEE ALSO (section 7.4).
func TestPageKindsDeprecated(t *testing.T) {
	tests := []struct{ id, golden string }{
		{"encoding/xml", "page_package_deprecated.txt"},
		{"encoding/xml.Node", "page_type_deprecated.txt"},
		{"encoding/xml.DecodeOptions", "page_struct_deprecated.txt"},
		{"encoding/xml.HEADER", "page_const_deprecated.txt"},
		{"encoding/xml.DecodeOptions.strict", "page_field_deprecated.txt"},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			got := plainText(t, pageKindsPage(t, 80, tc.id))
			requireNoEscape(t, got)
			require.Contains(t, got, "DEPRECATED: ", "a golden file made with -update has to have it")
			requireGolden(t, tc.golden, got)
		})
	}
}

// TestPageKindsUsedBy checks that USED BY lists the shortest key of each function
// (D6, section 7.4 of specs/doc_cli.md): print_table, for a struct of global, and not
// global.print_table.
func TestPageKindsUsedBy(t *testing.T) {
	text := plainText(t, pageKindsPage(t, 80, "global.PrintTableOptions"))
	_, usedBy, found := strings.Cut(text, "\nUSED BY\n")
	require.True(t, found, text)
	require.Equal(t, []string{"print_table"}, pageKindsKeysOf(usedBy))
}

// TestPageKindsMembersAreSorted checks that CONSTANTS, TYPES and FUNCTIONS list the
// members of a package by name, whatever the order of the model (section 7.2 of
// specs/doc_cli.md): with the members of time reversed, its page is what it was.
func TestPageKindsMembersAreSorted(t *testing.T) {
	docs := pageKindsDocs()
	for _, pkg := range docs.Packages {
		if pkg.ID == "time" {
			slices.Reverse(pkg.Members)
		}
	}
	require.Equal(t, plainText(t, pageKindsPage(t, 80, "time")), plainText(t, pageLines(t, docs, 80, "time")))
}

// TestPageKindsLeavesOutWhatTheIndexLacks checks that an id that the index does not
// have is left out of the members of a package, the fields of a struct and the taken_by
// of a type (sections 7.2, 7.3 and 7.4 of specs/doc_cli.md): with one in each, the
// pages are what they were.
func TestPageKindsLeavesOutWhatTheIndexLacks(t *testing.T) {
	docs := pageKindsDocs()
	for _, pkg := range docs.Packages {
		if pkg.ID == "time" {
			pkg.Members = slices.Insert(pkg.Members, 1, "time.gone")
		}
	}
	for _, e := range docs.Entities {
		switch e.ID {
		case "str.LinesOptions":
			e.Fields = slices.Insert(e.Fields, 1, "str.LinesOptions.gone")
		case "time.Time":
			e.TakenBy = slices.Insert(e.TakenBy, 1, "time.gone")
		}
	}
	for _, id := range []string{"time", "str.LinesOptions", "time.Time"} {
		t.Run(id, func(t *testing.T) {
			require.Equal(t, plainText(t, pageKindsPage(t, 80, id)), plainText(t, pageLines(t, docs, 80, id)))
		})
	}
}

// TestPageKindsANSI checks the page of a field and the page of a topic styled, with
// color, against their golden files, which are the pages of page_field.txt and
// page_topic.txt (section 6.2 of specs/doc_cli.md): the declaration and the labels are
// bold, the prose has the styles of its inlines, and what a page lists or says of its
// own, such as Field of KEY. and the keys of CONTENTS and SEE ALSO, is plain.
func TestPageKindsANSI(t *testing.T) {
	tests := []struct{ id, golden string }{
		{"global.PrintTableOptions.padding", "page_field.ansi"},
		{"topic:errors", "page_topic.ansi"},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			requireGolden(t, tc.golden, ansiText(t, pageKindsPage(t, 80, tc.id), true))
		})
	}
}
