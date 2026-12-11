package doc_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/stretchr/testify/require"
)

// docfileTopic is a topic that has every key and no problem. The numbers are
// its lines: the cases of the errors say where a diagnostic is by them.
var docfileTopic = strings.Join([]string{
	"---",                                   // 1
	"id: errors",                            // 2
	"title: Errors, try and catch",          // 3
	"summary: How a program raises errors.", // 4
	"section: language",                     // 5
	"order: 30",                             // 6
	"keywords: [try, catch]",                // 7
	"related: [error, error.new]",           // 8
	"---",                                   // 9
	"",                                      // 10
	"Raised by [error.new].",                // 11
	"",                                      // 12
	"## Faults",                             // 13
	"",                                      // 14
	"Text.",                                 // 15
	"",
}, "\n")

// docfileType is a type that has every key and no problem.
var docfileType = strings.Join([]string{
	"---",       // 1
	"name: Str", // 2
	"summary: Holds an immutable sequence of bytes.", // 3
	"keywords: [string, text]",                       // 4
	"related: [str, str.to_upper]",                   // 5
	"---",                                            // 6
	"",                                               // 7
	"Operated by [str].",                             // 8
	"",                                               // 9
	"## Indexing",                                    // 10
	"",                                               // 11
	"More.",                                          // 12
	"",
}, "\n")

// docfileEdit returns src with the first from replaced by to: a valid file
// with one thing wrong.
func docfileEdit(src, from, to string) string {
	return strings.Replace(src, from, to, 1)
}

// docfileCase is a file that has one problem: the line of its only
// diagnostic, and what the message of it says.
type docfileCase struct {
	name string
	src  string
	line int
	msg  string
}

func docfileRequireError(t *testing.T, tc docfileCase, file string, diags []doc.Diag) {
	t.Helper()
	require.True(t, doc.HasErrors(diags))
	require.Len(t, diags, 1)
	require.Equal(t, doc.Source{File: file, Line: tc.line}, diags[0].Pos)
	require.Contains(t, diags[0].Msg, tc.msg)
}

func TestLoadTopic(t *testing.T) {
	const file = "docs/topics/errors.md"
	for _, eol := range []struct{ name, text string }{{"lf", "\n"}, {"crlf", "\r\n"}} {
		t.Run(eol.name, func(t *testing.T) {
			src := strings.ReplaceAll(docfileTopic, "\n", eol.text)
			topic, diags := doc.LoadTopic(file, []byte(src))
			require.Empty(t, diags)
			require.Equal(t, "topic:errors", topic.ID)
			require.Equal(t, "Errors, try and catch", topic.Title)
			require.Equal(t, "language", topic.Section)
			require.Equal(t, 30, topic.Order)
			require.Equal(t, "How a program raises errors.", topic.Summary)
			require.Equal(t, []string{"try", "catch"}, topic.Keywords)
			require.Equal(t, []string{"error", "error.new"}, topic.Related)
			require.Equal(t, doc.Source{File: file, Line: 1}, topic.Source)
			require.Equal(t, []*doc.Heading{{Anchor: "faults", Level: 2, Title: "Faults"}}, topic.Headings)

			// The body: the lines of the blocks are the lines of the file,
			// and a link is as written.
			require.Len(t, topic.Doc, 3)
			require.Equal(t, doc.Source{File: file, Line: 11}, topic.Doc[0].Pos)
			require.Equal(t, "ref", topic.Doc[0].C[1].T)
			require.Equal(t, "error.new", topic.Doc[0].C[1].ID)
			require.Equal(t, 13, topic.Doc[1].Pos.Line)
			require.Equal(t, 15, topic.Doc[2].Pos.Line)
		})
	}
}

// Only id, title, summary and section are required, and a file may end after
// its front matter.
func TestLoadTopicOptionalKeys(t *testing.T) {
	src := "---\nid: errors\ntitle: Errors\nsummary: How errors work.\nsection: tools\n---\n"
	topic, diags := doc.LoadTopic("docs/topics/errors.md", []byte(src))
	require.Empty(t, diags)
	require.Equal(t, "tools", topic.Section)
	require.Equal(t, 0, topic.Order)
	require.Empty(t, topic.Keywords)
	require.Empty(t, topic.Related)
	require.Empty(t, topic.Headings)
	require.Empty(t, topic.Doc)
}

func TestLoadTopicErrors(t *testing.T) {
	const file = "docs/topics/errors.md"
	tests := []docfileCase{
		{"no_id", docfileEdit(docfileTopic, "id: errors\n", ""), 1, `"id" is required`},
		{"no_title", docfileEdit(docfileTopic, "title: Errors, try and catch\n", ""), 1, `"title" is required`},
		{"no_summary", docfileEdit(docfileTopic, "summary: How a program raises errors.\n", ""), 1, `"summary" is required`},
		{"no_section", docfileEdit(docfileTopic, "section: language\n", ""), 1, `"section" is required`},
		{"unknown_key", docfileEdit(docfileTopic, "order: 30\n", "colour: red\n"), 6, `unknown key "colour"`},
		{"bad_id", docfileEdit(docfileTopic, "id: errors", "id: Errors"), 2, "not valid"},
		{"id_is_not_the_file_name", docfileEdit(docfileTopic, "id: errors", "id: faults"), 2, "name of the file"},
		{"bad_section", docfileEdit(docfileTopic, "section: language", "section: lang"), 5, `section "lang"`},
		{"summary_without_period", docfileEdit(docfileTopic, "raises errors.", "raises errors"), 4, "period"},
		{"no_front_matter", "Just text.\n", 1, "no front matter"},
		{"front_matter_not_closed", "---\nid: errors\ntitle: Errors\n", 1, "not closed"},
		// The line of an error of the YAML decoder is the line of the file: a
		// syntax error, and a value of the wrong type.
		{"yaml_syntax_error", docfileEdit(docfileTopic, "Errors, try", "Errors: try"), 3, "mapping values"},
		{"yaml_type_error", docfileEdit(docfileTopic, "order: 30", "order: abc"), 6, "cannot unmarshal"},
		{"heading_level", docfileEdit(docfileTopic, "## Faults", "# Faults"), 13, "level 1 heading"},
		{"body_error", docfileEdit(docfileTopic, "Text.\n", "Text <div> here.\n"), 15, "raw HTML"},
		// The headings that these two add after the text are on line 17.
		{"duplicate_anchor", docfileEdit(docfileTopic, "Text.\n", "Text.\n\n## Faults\n"), 17, "on line 13"},
		{"empty_anchor", docfileEdit(docfileTopic, "Text.\n", "Text.\n\n## `+`\n"), 17, "no anchor"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			topic, diags := doc.LoadTopic(file, []byte(tc.src))
			require.NotNil(t, topic)
			docfileRequireError(t, tc, file, diags)
		})
	}
}

// The diagnostics of the front matter, of the body and of the headings come in
// the order of the lines.
func TestLoadTopicDiagnosticOrder(t *testing.T) {
	src := docfileEdit(docfileTopic, "section: language", "section: lang")
	src = docfileEdit(src, "Text.\n", "Text.\n\n## Faults\n\nText <div> here.\n")
	_, diags := doc.LoadTopic("docs/topics/errors.md", []byte(src))
	require.Len(t, diags, 3)
	// The lines are those of the bad section, of the second heading with the
	// anchor faults, and of the HTML.
	require.Equal(t, 5, diags[0].Pos.Line)
	require.Equal(t, 17, diags[1].Pos.Line)
	require.Equal(t, 19, diags[2].Pos.Line)
}

func TestLoadTopicHeadings(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []*doc.Heading
	}{
		{"none", "Text.\n", []*doc.Heading{}},
		{"levels_and_anchors", "## Faults and defers\n\nText.\n\n### The `try` statement\n",
			[]*doc.Heading{
				{Anchor: "faults-and-defers", Level: 2, Title: "Faults and defers"},
				{Anchor: "the-try-statement", Level: 3, Title: "The try statement"},
			}},
		{"in_a_list_item", "## One\n\n- item\n\n  ### Two\n\n## Three\n",
			[]*doc.Heading{
				{Anchor: "one", Level: 2, Title: "One"},
				{Anchor: "two", Level: 3, Title: "Two"},
				{Anchor: "three", Level: 2, Title: "Three"},
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src := "---\nid: errors\ntitle: Errors\nsummary: How errors work.\nsection: language\n---\n" + tc.body
			topic, diags := doc.LoadTopic("docs/topics/errors.md", []byte(src))
			require.Empty(t, diags)
			require.Equal(t, tc.want, topic.Headings)
		})
	}
}

func TestLoadType(t *testing.T) {
	const file = "docs/types/Str.md"
	typ, diags := doc.LoadType(file, []byte(docfileType))
	require.Empty(t, diags)
	require.Equal(t, "Str", typ.ID)
	require.Equal(t, doc.KindBuiltinType, typ.Kind)
	require.Equal(t, "", typ.Package)
	require.Equal(t, "Str", typ.Name)
	require.True(t, typ.Documented)
	require.Equal(t, "Holds an immutable sequence of bytes.", typ.Summary)
	require.Equal(t, []string{"string", "text"}, typ.Keywords)
	require.Equal(t, []string{"str", "str.to_upper"}, typ.See)
	require.Equal(t, doc.Source{File: file, Line: 1}, typ.Source)
	require.Len(t, typ.Doc, 3)
	require.Equal(t, doc.Source{File: file, Line: 8}, typ.Doc[0].Pos)
	require.Equal(t, "str", typ.Doc[0].C[1].ID)
	require.Equal(t, 10, typ.Doc[1].Pos.Line)

	// Only name and summary are required.
	typ, diags = doc.LoadType(file, []byte("---\nname: Str\nsummary: Holds bytes.\n---\n"))
	require.Empty(t, diags)
	require.Empty(t, typ.Keywords)
	require.Empty(t, typ.See)
	require.Empty(t, typ.Doc)
}

func TestLoadTypeErrors(t *testing.T) {
	const file = "docs/types/Str.md"
	tests := []docfileCase{
		{"no_front_matter", "Just text.\n", 1, "no front matter"},
		{"no_name", docfileEdit(docfileType, "name: Str\n", ""), 1, `"name" is required`},
		{"no_summary", docfileEdit(docfileType, "summary: Holds an immutable sequence of bytes.\n", ""), 1, `"summary" is required`},
		// The keys of a topic are not the keys of a type.
		{"unknown_key", docfileEdit(docfileType, "keywords: [string, text]\n", "title: Str\n"), 4, `unknown key "title"`},
		{"name_is_not_the_file_name", docfileEdit(docfileType, "name: Str", "name: Int"), 2, "name of the file"},
		{"summary_without_period", docfileEdit(docfileType, "bytes.", "bytes"), 3, "period"},
		// A type page is a page of its own: its headings start at level 2, as
		// a topic's do.
		{"heading_level", docfileEdit(docfileType, "## Indexing", "# Indexing"), 10, "level 1 heading"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			typ, diags := doc.LoadType(file, []byte(tc.src))
			require.NotNil(t, typ)
			docfileRequireError(t, tc, file, diags)
		})
	}
}

// The summary of a topic and of a type is prose in the Markdown subset, as
// every summary of the model is, and Summary is its plain text. The period that
// ends it is the one of the plain text.
func TestLoadTopicAndTypeSummary(t *testing.T) {
	loaders := []struct {
		name string
		line int // The line of the summary key.
		load func(summary string) (string, []doc.Diag)
	}{
		{"topic", 4, func(summary string) (string, []doc.Diag) {
			src := docfileEdit(docfileTopic, "How a program raises errors.", summary)
			topic, diags := doc.LoadTopic("docs/topics/errors.md", []byte(src))
			return topic.Summary, diags
		}},
		{"type", 3, func(summary string) (string, []doc.Diag) {
			src := docfileEdit(docfileType, "Holds an immutable sequence of bytes.", summary)
			typ, diags := doc.LoadType("docs/types/Str.md", []byte(src))
			return typ.Summary, diags
		}},
	}
	for _, l := range loaders {
		t.Run(l.name, func(t *testing.T) {
			summary, diags := l.load("How `try` and [error.new] work.")
			require.Empty(t, diags)
			require.Equal(t, "How try and error.new work.", summary)

			summary, diags = l.load("Works with *strings.*")
			require.Empty(t, diags)
			require.Equal(t, "Works with strings.", summary)

			// What is outside the subset is an error at the line of the key.
			_, diags = l.load("How <b> works.")
			require.Len(t, diags, 1)
			require.Equal(t, l.line, diags[0].Pos.Line)
			require.Contains(t, diags[0].Msg, "raw HTML")
		})
	}
}
