package render_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// The tests of this file check the links that a page makes itself, of the names
// that it lists (section 5.1 of specs/docs-tui.md). They use the model of
// pageKindsDocs.

// pageLink is a span of a link as a test expects it: its text, and the id of its
// target.
type pageLink struct{ Text, ID string }

// pageOwnLinks returns the spans of lines that are of a link that the page made
// itself. Those of the links of the prose are underlined, and these are not.
func pageOwnLinks(t *testing.T, lines []render.Line) []pageLink {
	t.Helper()
	var links []pageLink
	for _, s := range linkSpans(lines) {
		if s.Style&render.Underline != 0 {
			continue
		}
		require.Empty(t, s.Link.URL, "%q", s.Text)
		links = append(links, pageLink{Text: s.Text, ID: s.Link.ID})
	}
	return links
}

// pageSelfLinks returns the links of texts that are the ids of their targets.
func pageSelfLinks(ids ...string) []pageLink {
	links := make([]pageLink, len(ids))
	for i, id := range ids {
		links[i] = pageLink{Text: id, ID: id}
	}
	return links
}

// pageTimeLinks returns the links of the names of the things of the package time,
// as the rows of its page and of a TAKEN BY have them: each without the package.
func pageTimeLinks(names ...string) []pageLink {
	links := make([]pageLink, len(names))
	for i, name := range names {
		links[i] = pageLink{Text: name, ID: "time." + name}
	}
	return links
}

// pageLinksDocs returns the model of pageKindsDocs with time.between, a function
// that has a signature of every shape: a nullable type, a variadic parameter, a
// type that the index does not have, several returns and a variadic one, errors of
// a type that the index has and of one that it does not, and an overload that
// OVERLOADS lists.
func pageLinksDocs() *model.Docs {
	first := pageReturnsNullable(pageReturns(pageOverload("",
		pageNullable(pageParam("start", "time.Time", textInline("where it starts."))),
		pageParam("step", "time.Duration"),
		pageVariadic(pageParam("rest", "List"))), false, "time.Time", "Str"))
	second := pageReturns(pageOverload("", pageDerived(pageParam("opts", "str.LinesOptions"), "nil")), true, "Any")
	second.Note = []*model.Block{textBlock("Takes the options only.")}

	between := pageFuncEntity("time", "between", "Returns the times between two times.", first, second)
	between.Errors = []*model.ErrorDoc{
		{Type: "error.Parse", Doc: cellInlines(textInline("the step is not a length of time."))},
		{Type: "error.Gone", Doc: cellInlines(textInline("the time is gone."))},
	}
	between.See = []string{"time.Time"}

	docs := pageKindsDocs()
	docs.Entities = append(docs.Entities, between)
	return docs
}

// TestPageLinksOfAFunction checks the links of the page of a function: each type
// of its signatures that is a thing, under OVERLOADS too, the types of ERRORS and
// the keys of SEE ALSO. "?", "..." and the names of the parameters are not links,
// and no type of a signature is listed under SEE ALSO.
func TestPageLinksOfAFunction(t *testing.T) {
	lines := pageLines(t, pageLinksDocs(), 80, "time.between")
	text := plainText(t, lines)
	require.True(t, strings.HasPrefix(text,
		"time.between(start Time?, step Duration, rest ...List) (Time?, Str)\n"+
			"time.between(opts str.LinesOptions = nil) ...Any\n"), text)

	signatures := []pageLink{
		{"Time", "time.Time"}, {"Duration", "time.Duration"}, {"Time", "time.Time"}, {"Str", "Str"},
		{"str.LinesOptions", "str.LinesOptions"}, {"Any", "Any"},
	}
	var want []pageLink
	want = append(want, signatures...)
	want = append(want, pageSelfLinks("error.Parse")...)
	want = append(want, pageSelfLinks("str.LinesOptions", "Any")...) // OVERLOADS.
	want = append(want, pageSelfLinks("time.Time")...)               // SEE ALSO.
	require.Equal(t, want, pageOwnLinks(t, lines))
	require.Len(t, linkSpans(lines), len(want), "the page has no link of prose")

	for _, s := range linkSpans(lines[:2]) {
		require.Equal(t, render.Bold, s.Style, "%q of a declaration", s.Text)
	}
	for _, s := range linkSpans(lines[2:]) {
		require.Zero(t, s.Style, "%q", s.Text)
	}

	_, seeAlso, found := strings.Cut(text, "\nSEE ALSO\n")
	require.True(t, found, text)
	require.Equal(t, []string{"time.Time"}, pageKindsKeysOf(seeAlso))
}

// TestPageLinksOfTypesSideBySide checks that a type that a signature has twice is
// two links.
func TestPageLinksOfTypesSideBySide(t *testing.T) {
	docs := pageKindsDocs()
	docs.Entities = append(docs.Entities, pageFuncEntity("str", "halve", "",
		pageReturns(pageOverload(""), false, "Str", "Str")))

	spans := linkSpans(pageLines(t, docs, 80, "str.halve"))
	require.Len(t, spans, 2)
	require.Equal(t, spans[0].Link, spans[1].Link)
	require.NotSame(t, spans[0].Link, spans[1].Link)
}

// TestPageLinks checks the links that the page of each other kind of thing makes,
// in the order of the page. The width of 40 is narrow enough to wrap a TAKEN BY,
// and to stack the rows of CONTENTS, which changes no link.
func TestPageLinks(t *testing.T) {
	join := func(parts ...[]pageLink) []pageLink {
		var links []pageLink
		for _, part := range parts {
			links = append(links, part...)
		}
		return links
	}
	timeType := join(
		[]pageLink{{"builtins", "global"}, {"sleep_until", "global.sleep_until"}, {"time", "time"}},
		pageTimeLinks("add", "after", "before", "format", "in", "local", "to_map", "unix", "unix_nano", "utc"),
		pageSelfLinks("time.Duration"), // SEE ALSO.
	)
	contents := []pageLink{
		{"errors#error-types", "topic:errors#error-types"},
		{"errors#catching-errors", "topic:errors#catching-errors"},
		{"errors#typed-clauses", "topic:errors#typed-clauses"},
		{"errors#the-last-resort", "topic:errors#the-last-resort"},
		{"errors#faults", "topic:errors#faults"},
	}
	topic := join(contents, pageSelfLinks("error", "error.new", "error.is"), []pageLink{{"print", "global.print"}})

	tests := []struct {
		name  string
		id    string
		width int
		want  []pageLink
	}{
		{"the members of a package", "time", 80, join(
			pageTimeLinks("HOUR", "MICROSECOND", "MINUTE", "Duration", "Location", "Time",
				"add", "after", "before", "format", "from_unix", "in", "local", "now", "to_map", "unix", "unix_nano", "utc"),
			pageSelfLinks("time.Time", "time.Duration"),
		)},
		{"the members of global", "global", 80, []pageLink{
			{"Any", "Any"}, {"Bool", "Bool"}, {"Int", "Int"}, {"Iter", "Iter"},
			{"Iterator", "global.Iterator"}, {"PrintTableOptions", "global.PrintTableOptions"},
			{"Reader", "Reader"}, {"Str", "Str"},
			{"next", "global.next"}, {"print", "global.print"}, {"print_table", "global.print_table"},
			{"prompt", "global.prompt"}, {"sleep_until", "global.sleep_until"},
		}},
		{"a type", "time.Time", 80, timeType},
		{"a type, narrow", "time.Time", 40, timeType},
		{"a builtin value type", "Str", 80, []pageLink{
			{"error", "error"}, {"new", "error.new"},
			{"builtins", "global"}, {"prompt", "global.prompt"},
			{"str", "str"}, {"contains", "str.contains"}, {"count_lines", "str.count_lines"},
			{"lines", "str.lines"}, {"to_upper", "str.to_upper"},
			{"str", "str"}, // SEE ALSO.
		}},
		{"a struct", "str.LinesOptions", 80, join(
			[]pageLink{
				{"max_line_size", "str.LinesOptions.max_line_size"}, {"Int", "Int"},
				{"keep_ends", "str.LinesOptions.keep_ends"}, {"Bool", "Bool"},
			},
			pageSelfLinks("str.count_lines", "str.lines"), // USED BY.
			pageSelfLinks("error.Parse"),
		)},
		{"a struct of global", "global.PrintTableOptions", 80, []pageLink{
			{"minwidth", "global.PrintTableOptions.minwidth"}, {"Int", "Int"},
			{"padding", "global.PrintTableOptions.padding"}, {"Int", "Int"},
			{"print_table", "global.print_table"},
		}},
		{"a field", "str.LinesOptions.max_line_size", 80,
			pageSelfLinks("Int", "str.LinesOptions", "error.Parse")},
		{"a field of a struct of global", "global.PrintTableOptions.padding", 80, []pageLink{
			{"Int", "Int"}, {"PrintTableOptions", "global.PrintTableOptions"},
		}},
		{"a constant", "time.HOUR", 80, []pageLink{
			{"Duration", "time.Duration"},
			{"time.MINUTE", "time.MINUTE"}, {"time.Duration", "time.Duration"},
		}},
		{"a constant of another type", "error.Parse", 80, []pageLink{{"ErrorType", "error.ErrorType"}}},
		{"a topic", "topic:errors", 80, topic},
		{"a topic, narrow", "topic:errors", 40, topic},
		{"a section", "topic:errors#catching-errors", 80, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, pageOwnLinks(t, pageKindsPage(t, tc.width, tc.id)))
		})
	}
}

// TestPageLinksOfStackedRows checks the links of rows whose names leave no room
// beside them, when the text of the row has links of its own, as that of TAKEN BY
// does.
func TestPageLinksOfStackedRows(t *testing.T) {
	docs := pageKindsDocs()
	docs.Packages = append(docs.Packages, &model.Package{ID: "encoding/base64"})
	docs.Entities = append(docs.Entities,
		pageKindsType("encoding/base64", "Alphabet", "Is an alphabet.",
			"encoding/base64.encode", "encoding/base64.decode"),
		pageKindsFunc("encoding/base64", "encode", "Encodes.", "encoding/base64.Alphabet"),
		pageKindsFunc("encoding/base64", "decode", "Decodes.", "encoding/base64.Alphabet"),
	)

	lines := pageLines(t, docs, 40, "encoding/base64.Alphabet")
	require.Contains(t, plainText(t, lines), "TAKEN BY\n    encoding/base64\n        encode, decode\n")
	require.Equal(t, []pageLink{
		{"encoding/base64", "encoding/base64"},
		{"encode", "encoding/base64.encode"},
		{"decode", "encoding/base64.decode"},
	}, pageOwnLinks(t, lines))
}

// TestPageLinksToWhatTheIndexLacks checks that a type and a struct that the index
// does not have are printed as they are, and are no links.
func TestPageLinksToWhatTheIndexLacks(t *testing.T) {
	docs := pageKindsDocs()
	docs.Entities = append(docs.Entities, pageKindsField("str", "Gone", "size", "mystery.Thing", "Is the size."))

	lines := pageLines(t, docs, 80, "str.Gone.size")
	require.Equal(t, "str.Gone.size mystery.Thing\n\n    Is the size.\n\n    Field of str.Gone.\n", plainText(t, lines))
	require.Empty(t, linkSpans(lines))
}

// TestPageLinksOfAFieldOwnerThatWraps checks the line "Field of KEY." of a key
// that does not fit beside its first words: it is wrapped text at the indent of
// the doc, and the key is the link, without the period.
func TestPageLinksOfAFieldOwnerThatWraps(t *testing.T) {
	const owner = "str.AStructWithAVeryLongNameIndeed"
	docs := pageKindsDocs()
	docs.Entities = append(docs.Entities,
		pageKindsStruct("str", "AStructWithAVeryLongNameIndeed", "Holds options.", "size"),
		pageKindsField("str", "AStructWithAVeryLongNameIndeed", "size", "Int", "Is the size."),
	)

	lines := pageLines(t, docs, 40, owner+".size")
	require.GreaterOrEqual(t, len(lines), 2)
	last := lines[len(lines)-2:]
	require.Equal(t, "    Field of\n    "+owner+".\n", plainText(t, last))
	require.True(t, last[0].Prose)
	require.True(t, last[1].Prose)
	require.False(t, last[0].Continued)
	require.True(t, last[1].Continued)
	require.Equal(t, []pageLink{{owner, owner}}, pageOwnLinks(t, last))
}
