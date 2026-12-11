package doc_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/stretchr/testify/require"
)

var testAt = doc.Source{File: "t.md", Line: 1}

// jt is the JSON of a text inline, and jp of a paragraph of that text.
func jt(s string) string { return `{"t":"text","s":"` + s + `"}` }
func jp(s string) string { return `{"t":"p","c":[` + jt(s) + `]}` }

// requireJSON checks that v encodes to the JSON want: the keys, and the fields
// that are left out when they are empty.
func requireJSON(t *testing.T, want string, v any) {
	t.Helper()
	got, err := json.Marshal(v)
	require.NoError(t, err)
	require.JSONEq(t, want, string(got))
}

func TestParseMarkdownBlocks(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"paragraphs", "one\ntwo\n\nthree",
			"[" + jp("one two") + "," + jp("three") + "]"},
		{"crlf", "one\r\ntwo\r\n\r\nthree",
			"[" + jp("one two") + "," + jp("three") + "]"},
		{"heading", "## A `b` c ##",
			`[{"t":"h","level":2,"anchor":"a-b-c","c":[` + jt("A ") + `,{"t":"code","s":"b"},` + jt(" c") + `]}]`},
		{"bullet_list", "- a\n* b",
			`[{"t":"list","ordered":false,"items":[[` + jp("a") + `],[` + jp("b") + `]]}]`},
		{"numbered_list", "1. a\n2. b",
			`[{"t":"list","ordered":true,"items":[[` + jp("a") + `],[` + jp("b") + `]]}]`},
		{"nested_lists", "- a\n  - b\n  - c\n\n    more c\n- d\n  ```b3\n  print(1)\n  ```\n1. n",
			`[{"t":"list","ordered":false,"items":[` +
				`[` + jp("a") + `,{"t":"list","ordered":false,"items":[[` + jp("b") + `],[` + jp("c") + `,` + jp("more c") + `]]}],` +
				`[` + jp("d") + `,{"t":"code","lang":"b3","text":"print(1)"}]]},` +
				`{"t":"list","ordered":true,"items":[[` + jp("n") + `]]}]`},
		{"tabs_indent_the_content", "-\ta\n\t- b",
			`[{"t":"list","ordered":false,"items":[[` + jp("a") + `,{"t":"list","ordered":false,"items":[[` + jp("b") + `]]}]]}]`},
		{"list_interrupts_paragraph", "text\n- a\n\ntext\n1. b",
			"[" + jp("text") + `,{"t":"list","ordered":false,"items":[[` + jp("a") + `]]},` + jp("text") +
				`,{"t":"list","ordered":true,"items":[[` + jp("b") + `]]}]`},
		// A line that is not indented to the content of an item, and starts no
		// block, continues the paragraph of the item: the innermost one.
		{"lazy_numbered", "1. one\n  continued\n2. two",
			`[{"t":"list","ordered":true,"items":[[` + jp("one continued") + `],[` + jp("two") + `]]}]`},
		{"lazy_bullet", "- one\ncontinued\n- two",
			`[{"t":"list","ordered":false,"items":[[` + jp("one continued") + `],[` + jp("two") + `]]}]`},
		{"lazy_after_blank_is_a_paragraph", "- one\n\ntext",
			`[{"t":"list","ordered":false,"items":[[` + jp("one") + `]]},` + jp("text") + `]`},
		{"lazy_nested", "- a\n  - b\nlazy",
			`[{"t":"list","ordered":false,"items":[[` + jp("a") + `,{"t":"list","ordered":false,"items":[[` + jp("b lazy") + `]]}]]}]`},
		{"lazy_not_before_a_block", "- one\n## Two\n```sh\nls\n```",
			`[{"t":"list","ordered":false,"items":[[` + jp("one") + `]]},` + `{"t":"h","level":2,"anchor":"two","c":[` + jt("Two") + `]},` +
				`{"t":"code","lang":"sh","text":"ls"}]`},
		{"lazy_not_after_code", "- one\n  ```sh\n  ls\n  ```\ntext",
			`[{"t":"list","ordered":false,"items":[[` + jp("one") + `,{"t":"code","lang":"sh","text":"ls"}]]},` + jp("text") + `]`},
		// A number other than 1 does not start a list in the middle of a paragraph.
		{"number_does_not_interrupt_paragraph", "text\n2019. more text", "[" + jp("text 2019. more text") + "]"},
		{"code_and_output", "```b3\nprint(1)\n\n  x\n```\n```output\n1\n```\n\n```text\nplain\n```",
			`[{"t":"code","lang":"b3","text":"print(1)\n\n  x","output":"1"},{"t":"code","lang":"text","text":"plain"}]`},
		{"empty_output", "```b3\nx\n```\n\n```output\n```",
			`[{"t":"code","lang":"b3","text":"x","output":""}]`},
		{"table", "| Name | Type |\n|:-----|-----:|\n| a \\| b | `x` |\n| only one |",
			`[{"t":"table","head":[[` + jt("Name") + `],[` + jt("Type") + `]],"rows":[` +
				`[[` + jt("a | b") + `],[{"t":"code","s":"x"}]],[[` + jt("only one") + `],[]]]}]`},
		// A table ends at a list item of any number, as a paragraph does not.
		{"table_ends_at_a_list_item", "| a |\n|---|\n| 1 |\n2. two",
			`[{"t":"table","head":[[` + jt("a") + `]],"rows":[[[` + jt("1") + `]]]},` +
				`{"t":"list","ordered":true,"start":2,"items":[[` + jp("two") + `]]}]`},
		// A list that is not numbered from 1 says where it starts.
		{"ordered_list_start", "1. a\n```sh\nx\n```\n2. b",
			`[{"t":"list","ordered":true,"items":[[` + jp("a") + `]]},{"t":"code","lang":"sh","text":"x"},` +
				`{"t":"list","ordered":true,"start":2,"items":[[` + jp("b") + `]]}]`},
		{"fence_of_four_backticks", "````b3\n```\nprint(1)\n````",
			`[{"t":"code","lang":"b3","text":"` + "```" + `\nprint(1)"}]`},
		{"output_in_list_item", "- ```b3\n  print(1)\n  ```\n  ```output\n  1\n  ```",
			`[{"t":"list","ordered":false,"items":[[{"t":"code","lang":"b3","text":"print(1)","output":"1"}]]}]`},
		// What the subset does not list as an error is text.
		{"ordinary_text", "> quote\n\n---\n\ntext  \nmore",
			"[" + jp("> quote") + "," + jp("---") + "," + jp("text more") + "]"},
		{"tree", "## Title\n\nSee `code` and [error.new].\n\n```b3\nprint(1)\n```\n```output\n1\n```",
			`[{"t":"h","level":2,"anchor":"title","c":[` + jt("Title") + `]},` +
				`{"t":"p","c":[` + jt("See ") + `,{"t":"code","s":"code"},` + jt(" and ") + `,{"t":"ref","id":"error.new","c":[]},` + jt(".") + `]},` +
				`{"t":"code","lang":"b3","text":"print(1)","output":"1"}]`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			blocks, diags := doc.ParseMarkdown(tc.src, testAt, 2)
			require.Empty(t, diags)
			requireJSON(t, tc.want, blocks)
		})
	}
}

func TestParseInlines(t *testing.T) {
	em := func(s string) string { return `{"t":"em","c":[` + jt(s) + `]}` }
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"line_breaks_are_spaces", "a\n  b", "[" + jt("a b") + "]"},
		{"code_spans", "`a` `` b`c ``",
			`[{"t":"code","s":"a"},` + jt(" ") + `,{"t":"code","s":"b` + "`" + `c"}]`},
		{"emphasis", "*a* _b_ **c** __d__",
			"[" + em("a") + "," + jt(" ") + "," + em("b") + "," + jt(" ") +
				`,{"t":"strong","c":[` + jt("c") + `]},` + jt(" ") + `,{"t":"strong","c":[` + jt("d") + `]}]`},
		{"nested_emphasis", "***a*** **b *c***",
			`[{"t":"em","c":[{"t":"strong","c":[` + jt("a") + `]}]},` + jt(" ") +
				`,{"t":"strong","c":[` + jt("b ") + `,` + em("c") + `]}]`},
		{"refs", "[error.new] [see **x**][str.to_upper]",
			`[{"t":"ref","id":"error.new","c":[]},` + jt(" ") +
				`,{"t":"ref","id":"str.to_upper","c":[` + jt("see ") + `,{"t":"strong","c":[` + jt("x") + `]}]}]`},
		{"url", "[the *Go* site](https://go.dev/doc)",
			`[{"t":"url","href":"https://go.dev/doc","c":[` + jt("the ") + `,` + em("Go") + `,` + jt(" site") + `]}]`},
		{"escapes", `\*a\* \[b\] \a`, "[" + jt(`*a* [b] \\a`) + "]"},
		// A bare URL is text, and its underscores are not emphasis (a * is: it
		// works around the URL).
		{"bare_url_is_text", "see https://github.com/x/y/pkg/__init__.py or **https://x.y**",
			"[" + jt("see https://github.com/x/y/pkg/__init__.py or ") + `,{"t":"strong","c":[` + jt("https://x.y") + `]}]`},
		// The anchor of a heading can have any letter.
		{"ref_to_a_heading", "[topic:x#\u00fcber-uns]", `[{"t":"ref","id":"topic:x#\u00fcber-uns","c":[]}]`},
		{"unmatched_delimiters_are_text", "*a _b **c ` [d", "[" + jt("*a _b **c ` [d") + "]"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inlines, diags := doc.ParseInlines(tc.src, testAt)
			require.Empty(t, diags)
			requireJSON(t, tc.want, inlines)
		})
	}
}

// An underscore inside a word is text, never emphasis: prose names snake case
// identifiers all the time.
func TestUnderscoreInWord(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"identifier", "max_line_size", "[" + jt("max_line_size") + "]"},
		{"several", "a_b_c and snake_case_", "[" + jt("a_b_c and snake_case_") + "]"},
		{"with_emphasis_around", "use max_line_size or _x_ (_y_)",
			"[" + jt("use max_line_size or ") + `,{"t":"em","c":[` + jt("x") + `]},` + jt(" (") +
				`,{"t":"em","c":[` + jt("y") + `]},` + jt(")") + "]"},
		{"unmatched", "_x and y_z", "[" + jt("_x and y_z") + "]"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inlines, diags := doc.ParseInlines(tc.src, testAt)
			require.Empty(t, diags)
			requireJSON(t, tc.want, inlines)
		})
	}
}

func TestParseMarkdownErrors(t *testing.T) {
	tests := []struct {
		name       string
		src        string
		minHeading int
		line       int
		msg        string
	}{
		{"heading_level", "text\n\n# Title", 2, 3, "level 1 heading"},
		{"heading_level_in_comment", "### ok\n## no", 3, 2, "level 2 heading"},
		{"fence_without_language", "text\n\n```\nx\n```", 2, 3, "needs a language"},
		{"unclosed_fence", "text\n\n```b3\nx\ny", 2, 3, "unclosed"},
		{"output_alone", "```output\nx\n```", 2, 1, "output block"},
		{"output_after_other_code", "```sh\nls\n```\n```output\nx\n```", 2, 4, "output block"},
		{"output_twice", "```b3\nx\n```\n```output\nx\n```\n```output\nx\n```", 2, 7, "output block"},
		{"html", "a\nb <div> c", 2, 2, "raw HTML"},
		{"image", "![alt](https://example.com/a.png)", 2, 1, "images"},
		{"footnote", "a\n\nb[^1]", 2, 3, "footnotes"},
		{"setext_heading", "Title\n=====", 2, 2, "setext"},
		{"setext_heading_dashes", "text\nmore\n---", 2, 3, "setext"},
		{"indented_code", "text\n\n    code", 2, 3, "indented code"},
		{"relative_link", "[x](docs/a.md)", 2, 1, "http(s)"},
		{"link_text_is_not_an_id", "a\nb [see below]", 2, 2, "escape the bracket"},
		{"empty_brackets", "[ ]", 2, 1, "escape the bracket"},
		{"link_target_is_not_an_id", "[text][not an id]", 2, 1, "escape the bracket"},
		{"in_list_item", "- a\n\n  ```\n  x\n  ```", 2, 3, "needs a language"},
		{"in_table_cell", "| a |\n|---|\n| <b> |", 2, 3, "raw HTML"},
		{"table_row_with_more_cells", "| a | b |\n|---|---|\n| `range(3) | sum()` | x |", 2, 3, "as \\|"},
		{"table_ends_at_an_indented_line", "| a |\n|---|\n| 1 |\n    code", 2, 4, "indented code"},
		{"fence_info_is_the_language", "```b3 title=x\nx\n```", 2, 1, `"b3 title=x"`},
		{"url_link_without_text", "[](https://x.y)", 2, 1, "needs text"},
		{"setext_in_list_item", "- Title\n  =====", 2, 2, "setext"},
		{"indented_code_in_list_item", "- a\n\n      code", 2, 3, "indented code"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, diags := doc.ParseMarkdown(tc.src, testAt, tc.minHeading)
			require.True(t, doc.HasErrors(diags))
			require.Len(t, diags, 1)
			require.Equal(t, tc.line, diags[0].Pos.Line)
			require.Contains(t, diags[0].Msg, tc.msg)
			require.True(t, strings.HasPrefix(diags[0].String(), fmt.Sprintf("t.md:%d: error: ", tc.line)), diags[0].String())
		})
	}
}

// The language of a code block is one of the four of the subset: a typo would
// leave an example unchecked, without anyone noticing. The block is kept.
func TestParseMarkdownCodeLanguage(t *testing.T) {
	blocks, diags := doc.ParseMarkdown("text\n\n```bag3l\nx\n```", testAt, 2)
	require.Len(t, diags, 1)
	require.Equal(t, 3, diags[0].Pos.Line)
	require.Contains(t, diags[0].Msg, `"bag3l"`)
	require.Contains(t, diags[0].Msg, "b3, output, sh or text")
	require.Len(t, blocks, 2)
	require.Equal(t, "bag3l", blocks[1].Lang)
	require.Equal(t, "x", blocks[1].Text)

	_, diags = doc.ParseMarkdown("```b3\nx\n```\n```output\nx\n```\n```sh\nx\n```\n```text\nx\n```", testAt, 2)
	require.Empty(t, diags)
}

// Lists nest 100 levels deep and no more: the parser recurses once for each.
func TestParseMarkdownNestingLimit(t *testing.T) {
	_, diags := doc.ParseMarkdown(strings.Repeat("- ", 100)+"x", testAt, 2)
	require.Empty(t, diags)

	for _, n := range []int{101, 200000} {
		src := strings.Repeat("- ", n) + "x"
		_, diags = doc.ParseMarkdown(src, testAt, 2)
		require.Len(t, diags, 1)
		require.Contains(t, diags[0].Msg, "lists are nested more than 100 levels deep")
		_, diags = doc.ParseInlines(src, testAt)
		require.True(t, doc.HasErrors(diags))
	}
}

func TestParseInlinesBlockConstructs(t *testing.T) {
	tests := []struct {
		name string
		src  string
		line int
	}{
		{"second_paragraph", "a\n\nb", 3},
		{"heading", "# h", 1},
		{"list", "- item", 1},
		{"numbered_list", "text\n1. item", 2},
		{"fenced_code", "```b3\nx\n```", 1},
		{"table", "a\n| a |\n|---|\n| 1 |", 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, diags := doc.ParseInlines(tc.src, testAt)
			require.Len(t, diags, 1)
			require.Equal(t, tc.line, diags[0].Pos.Line)
			require.Contains(t, diags[0].Msg, "only inline text")
		})
	}
}

// The lines of the blocks and of the inlines are the lines of the file, also
// after a fence and inside a list.
func TestParseMarkdownPos(t *testing.T) {
	src := strings.Join([]string{
		"Intro.",                    // 10
		"",                          // 11
		"```b3",                     // 12
		"print(1)",                  // 13
		"```",                       // 14
		"",                          // 15
		"Text after the fence,",     // 16
		"with a [ref] and a <tag>.", // 17
		"",                          // 18
		"- item",                    // 19
		"  ```sh",                   // 20
		"  ls",                      // 21
		"  ```",                     // 22
		"  tail",                    // 23
		"",                          // 24
		"## Heading",                // 25
		"| a |",                     // 26
		"|---|",                     // 27
		"| [row] |",                 // 28
	}, "\n")
	at := doc.Source{File: "docs/x.md", Line: 10}
	blocks, diags := doc.ParseMarkdown(src, at, 2)

	var lines func(blocks []*doc.Block) []string
	lines = func(blocks []*doc.Block) []string {
		var out []string
		for _, b := range blocks {
			out = append(out, fmt.Sprintf("%s:%d", b.T, b.Pos.Line))
			for _, item := range b.Items {
				out = append(out, lines(item)...)
			}
		}
		return out
	}
	require.Equal(t, []string{"p:10", "code:12", "p:16", "list:19", "p:19", "code:20", "p:23", "h:25", "table:26"}, lines(blocks))

	ref := blocks[2].C[1]
	require.Equal(t, "ref", ref.T)
	require.Equal(t, doc.Source{File: "docs/x.md", Line: 17}, ref.Pos)
	cell := blocks[5].Rows[0][0][0]
	require.Equal(t, doc.Source{File: "docs/x.md", Line: 28}, cell.Pos)

	require.Len(t, diags, 1)
	require.Equal(t, "docs/x.md:17: error: raw HTML is not allowed: write \\< for a literal <, or put it in backticks", diags[0].String())
}

// ParseInlines gives the lines of the file, from the line that it is given.
func TestParseInlinesPos(t *testing.T) {
	at := doc.Source{File: "lib/str/str.stubgen", Line: 40}
	inlines, diags := doc.ParseInlines("the [str.lower] and\nthen `code`", at)
	require.Empty(t, diags)
	require.Len(t, inlines, 4)
	require.Equal(t, doc.Source{File: at.File, Line: 40}, inlines[1].Pos)
	require.Equal(t, "code", inlines[3].T)
	require.Equal(t, doc.Source{File: at.File, Line: 41}, inlines[3].Pos)

	_, diags = doc.ParseInlines("a\nb [ ]", at)
	require.Len(t, diags, 1)
	require.Equal(t, doc.Source{File: at.File, Line: 41}, diags[0].Pos)
}

func TestDiag(t *testing.T) {
	warning := doc.Diag{Pos: doc.Source{File: "lib/str/str.stubgen", Line: 12}, Severity: doc.Warning, Msg: "no doc"}
	failure := doc.Diag{Pos: doc.Source{File: "docs/topics/errors.md", Line: 3}, Severity: doc.Error, Msg: "bad"}
	require.Equal(t, "lib/str/str.stubgen:12: warning: no doc", warning.String())
	require.Equal(t, "docs/topics/errors.md:3: error: bad", failure.String())
	require.False(t, doc.HasErrors(nil))
	require.False(t, doc.HasErrors([]doc.Diag{warning, warning}))
	require.True(t, doc.HasErrors([]doc.Diag{warning, failure}))
}

func TestPlainText(t *testing.T) {
	inlines, diags := doc.ParseInlines("`code` **bold _em_** [error.new] [see][str.to_upper] [Go](https://go.dev) \\*x", testAt)
	require.Empty(t, diags)
	require.Equal(t, "code bold em error.new see Go *x", doc.PlainText(inlines))
	require.Equal(t, "", doc.PlainText(nil))
}

func TestAnchor(t *testing.T) {
	tests := []struct{ title, want string }{
		{"Faults and defers", "faults-and-defers"},
		{"Errors, try and catch", "errors-try-and-catch"},
		{"What's new in v1.2?", "whats-new-in-v12"},
		{"  Spaces   and -- hyphens - ", "spaces-and-hyphens"},
		{"Rock & Roll", "rock-roll"},
		{"Über straße", "über-straße"},
		{"", ""},
	}
	for _, tc := range tests {
		require.Equal(t, tc.want, doc.Anchor(tc.title), tc.title)
	}
}

// The keys of the JSON are the names of the fields in snake case; the fields
// that are optional are left out when empty, and a Param's type is an object.
func TestModelJSON(t *testing.T) {
	src := doc.Source{File: "lib/str/str.stubgen", Line: 18}
	docs := &doc.Docs{
		Schema:   doc.Schema,
		Packages: []*doc.Package{{ID: "str", Doc: []*doc.Block{}, Members: []string{"str.to_upper"}, Source: src}},
		Entities: []*doc.Entity{{
			ID: "str.to_upper", Kind: doc.KindFunc, Package: "str", Name: "to_upper", Documented: true,
			Summary: "Returns s in upper case.", Doc: []*doc.Block{},
			Overloads: []*doc.Overload{{
				Signature: "to_upper(s Str) Str",
				Params:    []*doc.Param{{Name: "s", Type: &doc.TypeRef{Type: "Str"}}},
				Returns:   []*doc.TypeRef{{Type: "Str"}},
				Source:    src,
			}},
			Errors: []*doc.ErrorDoc{{Type: "error.IO", Doc: []*doc.Inline{}}},
			See:    []string{"str.to_lower"},
			Source: src,
		}, {
			ID: "file.File", Kind: doc.KindType, Package: "file", Name: "File", Doc: []*doc.Block{},
			TypeName: "File", TakenBy: []string{"file.stat"}, Source: src,
		}},
		Topics: []*doc.Topic{{
			ID: "topic:errors", Title: "Errors", Section: "language", Order: 30,
			Related:  []string{},
			Headings: []*doc.Heading{{Anchor: "faults", Level: 2, Title: "Faults"}},
			Doc:      []*doc.Block{}, Source: src,
		}},
	}
	srcJSON := `{"file":"lib/str/str.stubgen","line":18}`
	want := `{"schema":1,
	"packages":[{"id":"str","documented":false,"summary":"","doc":[],"members":["str.to_upper"],"source":` + srcJSON + `}],
	"entities":[
		{"id":"str.to_upper","kind":"func","package":"str","name":"to_upper","documented":true,
		 "summary":"Returns s in upper case.","doc":[],
		 "overloads":[{"signature":"to_upper(s Str) Str",
		   "params":[{"name":"s","type":{"type":"Str","nullable":false},"variadic":false}],
		   "returns":[{"type":"Str","nullable":false}],"variadic_return":false,"source":` + srcJSON + `}],
		 "errors":[{"type":"error.IO","doc":[]}],"see":["str.to_lower"],"source":` + srcJSON + `},
		{"id":"file.File","kind":"type","package":"file","name":"File","documented":false,"summary":"","doc":[],
		 "typename":"File","taken_by":["file.stat"],"source":` + srcJSON + `}],
	"topics":[{"id":"topic:errors","title":"Errors","section":"language","order":30,"summary":"",
		"related":[],"headings":[{"anchor":"faults","level":2,"title":"Faults"}],"doc":[],"source":` + srcJSON + `}]}`
	requireJSON(t, want, docs)
}

// jsonMarshal returns the JSON that v encodes to, as written: the order of the
// keys is part of it.
func jsonMarshal(t *testing.T, v any) string {
	t.Helper()
	got, err := json.Marshal(v)
	require.NoError(t, err)
	return string(got)
}

// Each kind of block is written with the keys that section 7.3 of the design
// gives it, in the order of that section. The bytes are compared, since JSONEq
// does not see the order of the keys.
func TestBlockJSON(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"paragraph", "a", jp("a")},
		{"heading", "## A", `{"t":"h","level":2,"anchor":"a","c":[` + jt("A") + `]}`},
		{"heading_with_no_anchor", "## !", `{"t":"h","level":2,"anchor":"","c":[` + jt("!") + `]}`},
		{"code", "```b3\nx\n```", `{"t":"code","lang":"b3","text":"x"}`},
		{"empty_code", "```sh\n```", `{"t":"code","lang":"sh","text":""}`},
		{"code_with_output", "```b3\nx\n```\n```output\ny\n```", `{"t":"code","lang":"b3","text":"x","output":"y"}`},
		{"code_with_empty_output", "```b3\nx\n```\n```output\n```", `{"t":"code","lang":"b3","text":"x","output":""}`},
		{"bullet_list", "- a", `{"t":"list","ordered":false,"items":[[` + jp("a") + `]]}`},
		{"list_from_0", "0. a", `{"t":"list","ordered":true,"start":0,"items":[[` + jp("a") + `]]}`},
		{"list_from_1", "1. a", `{"t":"list","ordered":true,"items":[[` + jp("a") + `]]}`},
		{"list_from_3", "3. a", `{"t":"list","ordered":true,"start":3,"items":[[` + jp("a") + `]]}`},
		{"table", "| a |\n|---|\n| 1 |", `{"t":"table","head":[[` + jt("a") + `]],"rows":[[[` + jt("1") + `]]]}`},
		{"table_with_only_a_header", "| a |\n|---|", `{"t":"table","head":[[` + jt("a") + `]],"rows":[]}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			blocks, diags := doc.ParseMarkdown(tc.src, testAt, 2)
			require.Empty(t, diags)
			require.Equal(t, "["+tc.want+"]", jsonMarshal(t, blocks))
		})
	}
}

// The same for each kind of inline.
func TestInlineJSON(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"text", "a", jt("a")},
		{"code", "`a`", `{"t":"code","s":"a"}`},
		{"em", "*a*", `{"t":"em","c":[` + jt("a") + `]}`},
		{"strong", "**a**", `{"t":"strong","c":[` + jt("a") + `]}`},
		{"ref_without_text", "[x.y]", `{"t":"ref","id":"x.y","c":[]}`},
		{"ref_with_text", "[a][x.y]", `{"t":"ref","id":"x.y","c":[` + jt("a") + `]}`},
		{"url", "[a](https://x.y)", `{"t":"url","href":"https://x.y","c":[` + jt("a") + `]}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inlines, diags := doc.ParseInlines(tc.src, testAt)
			require.Empty(t, diags)
			require.Equal(t, "["+tc.want+"]", jsonMarshal(t, inlines))
		})
	}
}

// A key that section 7.3 gives without a "?" is written also when it is empty,
// and a list that is nil, at any depth, is [] and never null: in a value that is
// built by hand, since the parser leaves none. Encoding does not change the
// value, so the lists that were nil still are.
func TestJSONEmptyKeys(t *testing.T) {
	list := doc.Block{T: "list", Items: [][]*doc.Block{nil}}
	table := doc.Block{T: "table", Head: [][]*doc.Inline{nil}, Rows: [][][]*doc.Inline{nil, {nil}}}
	tests := []struct {
		name string
		v    any
		want string
	}{
		{"paragraph", doc.Block{T: "p"}, `{"t":"p","c":[]}`},
		{"heading", doc.Block{T: "h"}, `{"t":"h","level":0,"anchor":"","c":[]}`},
		{"code", doc.Block{T: "code"}, `{"t":"code","lang":"","text":""}`},
		{"list", doc.Block{T: "list"}, `{"t":"list","ordered":false,"items":[]}`},
		{"list_item", list, `{"t":"list","ordered":false,"items":[[]]}`},
		{"table", doc.Block{T: "table"}, `{"t":"table","head":[],"rows":[]}`},
		{"table_row_and_cells", table, `{"t":"table","head":[[]],"rows":[[],[[]]]}`},
		{"text", doc.Inline{T: "text"}, `{"t":"text","s":""}`},
		{"code_inline", doc.Inline{T: "code"}, `{"t":"code","s":""}`},
		{"em", doc.Inline{T: "em"}, `{"t":"em","c":[]}`},
		{"strong", doc.Inline{T: "strong"}, `{"t":"strong","c":[]}`},
		{"ref", doc.Inline{T: "ref"}, `{"t":"ref","id":"","c":[]}`},
		{"url", doc.Inline{T: "url"}, `{"t":"url","href":"","c":[]}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, jsonMarshal(t, tc.v))
		})
	}

	require.Nil(t, list.Items[0])
	require.Nil(t, table.Head[0])
	require.Nil(t, table.Rows[0])
	require.Nil(t, table.Rows[1][0])
}

// A Block and a *Block encode alike, and so do an Inline and an *Inline: with a
// method of a pointer receiver, the value would be written by its tags.
func TestJSONValueAndPointer(t *testing.T) {
	b := doc.Block{T: "list"}
	require.Equal(t, `{"t":"list","ordered":false,"items":[]}`, jsonMarshal(t, b))
	require.Equal(t, jsonMarshal(t, b), jsonMarshal(t, &b))

	in := doc.Inline{T: "ref", ID: "x.y"}
	require.Equal(t, `{"t":"ref","id":"x.y","c":[]}`, jsonMarshal(t, in))
	require.Equal(t, jsonMarshal(t, in), jsonMarshal(t, &in))
}

// A T that is none of the kinds of section 7.3 is a bug of the package: the
// encoding fails, also deep in a tree, instead of guessing a shape.
func TestJSONUnknownType(t *testing.T) {
	_, err := json.Marshal(doc.Block{T: "bogus"})
	require.ErrorContains(t, err, "bogus")
	_, err = json.Marshal(doc.Inline{T: "bogus"})
	require.ErrorContains(t, err, "bogus")

	deep := &doc.Block{T: "list", Items: [][]*doc.Block{{{T: "p", C: []*doc.Inline{{T: "bogus"}}}}}}
	_, err = json.Marshal(deep)
	require.ErrorContains(t, err, "bogus")
}

var fuzzSeeds = []string{
	"one\ntwo\n\n## Title ##\n\n- a\n  - b\n\n    more\n1. n\n",
	"```b3\nprint(1)\n```\n```output\n1\n```\n",
	"| a | b |\n|:--|--:|\n| 1 | `x\\|y` |\n| 2 |\n",
	"*a* _b_ **c** ***d*** max_line_size [x] [t][x] [t](https://go.dev) \\* `code` ``a ` b``",
	"![i](a.png) [^1] <b>x</b> [see below] [ ] [x](a.md)\nTitle\n=====\n    code\n```\nx",
	"- - - - x\n  ```\n\t- y\n\n[[[[a]]]](((\n",
	"0\xf7*![* 0", // Delimiters on both sides of an image that is reported.
	"1. a\n  b\n2. c\n- d\n  - e\nf\n\ng\n- ```\nh\n",
	"| a |\n|---|\n| 1 | 2 |\n2. x\n    y\nhttps://x/__a__ _b_ [topic:x#\u00fcber] [](https://x)\n```b3 t\n",
}

// ParseMarkdown and ParseInlines report a malformed text, and never fail on it.
func FuzzParseMarkdown(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		doc.ParseMarkdown(src, testAt, 2)
		doc.ParseInlines(src, testAt)
	})
}
