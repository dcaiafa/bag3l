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
			`[{"t":"list","items":[[` + jp("a") + `],[` + jp("b") + `]]}]`},
		{"numbered_list", "1. a\n2. b",
			`[{"t":"list","ordered":true,"items":[[` + jp("a") + `],[` + jp("b") + `]]}]`},
		{"nested_lists", "- a\n  - b\n  - c\n\n    more c\n- d\n  ```b3\n  print(1)\n  ```\n1. n",
			`[{"t":"list","items":[` +
				`[` + jp("a") + `,{"t":"list","items":[[` + jp("b") + `],[` + jp("c") + `,` + jp("more c") + `]]}],` +
				`[` + jp("d") + `,{"t":"code","lang":"b3","text":"print(1)"}]]},` +
				`{"t":"list","ordered":true,"items":[[` + jp("n") + `]]}]`},
		{"tabs_indent_the_content", "-\ta\n\t- b",
			`[{"t":"list","items":[[` + jp("a") + `,{"t":"list","items":[[` + jp("b") + `]]}]]}]`},
		{"list_interrupts_paragraph", "text\n- a\n\ntext\n1. b",
			"[" + jp("text") + `,{"t":"list","items":[[` + jp("a") + `]]},` + jp("text") +
				`,{"t":"list","ordered":true,"items":[[` + jp("b") + `]]}]`},
		// A line that is not indented to the content of an item, and starts no
		// block, continues the paragraph of the item: the innermost one.
		{"lazy_numbered", "1. one\n  continued\n2. two",
			`[{"t":"list","ordered":true,"items":[[` + jp("one continued") + `],[` + jp("two") + `]]}]`},
		{"lazy_bullet", "- one\ncontinued\n- two",
			`[{"t":"list","items":[[` + jp("one continued") + `],[` + jp("two") + `]]}]`},
		{"lazy_after_blank_is_a_paragraph", "- one\n\ntext",
			`[{"t":"list","items":[[` + jp("one") + `]]},` + jp("text") + `]`},
		{"lazy_nested", "- a\n  - b\nlazy",
			`[{"t":"list","items":[[` + jp("a") + `,{"t":"list","items":[[` + jp("b lazy") + `]]}]]}]`},
		{"lazy_not_before_a_block", "- one\n## Two\n```sh\nls\n```",
			`[{"t":"list","items":[[` + jp("one") + `]]},` + `{"t":"h","level":2,"anchor":"two","c":[` + jt("Two") + `]},` +
				`{"t":"code","lang":"sh","text":"ls"}]`},
		{"lazy_not_after_code", "- one\n  ```sh\n  ls\n  ```\ntext",
			`[{"t":"list","items":[[` + jp("one") + `,{"t":"code","lang":"sh","text":"ls"}]]},` + jp("text") + `]`},
		// A number other than 1 does not start a list in the middle of a paragraph.
		{"number_does_not_interrupt_paragraph", "text\n2019. more text", "[" + jp("text 2019. more text") + "]"},
		{"code_and_output", "```b3\nprint(1)\n\n  x\n```\n```output\n1\n```\n\n```text\nplain\n```",
			`[{"t":"code","lang":"b3","text":"print(1)\n\n  x","output":"1"},{"t":"code","lang":"text","text":"plain"}]`},
		{"empty_output", "```b3\nx\n```\n\n```output\n```",
			`[{"t":"code","lang":"b3","text":"x","output":""}]`},
		{"table", "| Name | Type |\n|:-----|-----:|\n| a \\| b | `x` |\n| only one |",
			`[{"t":"table","head":[[` + jt("Name") + `],[` + jt("Type") + `]],"rows":[` +
				`[[` + jt("a | b") + `],[{"t":"code","s":"x"}]],[[` + jt("only one") + `],[]]]}]`},
		// What the subset does not list as an error is text.
		{"ordinary_text", "> quote\n\n---\n\ntext  \nmore",
			"[" + jp("> quote") + "," + jp("---") + "," + jp("text more") + "]"},
		{"tree", "## Title\n\nSee `code` and [error.new].\n\n```b3\nprint(1)\n```\n```output\n1\n```",
			`[{"t":"h","level":2,"anchor":"title","c":[` + jt("Title") + `]},` +
				`{"t":"p","c":[` + jt("See ") + `,{"t":"code","s":"code"},` + jt(" and ") + `,{"t":"ref","id":"error.new"},` + jt(".") + `]},` +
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
			`[{"t":"ref","id":"error.new"},` + jt(" ") +
				`,{"t":"ref","id":"str.to_upper","c":[` + jt("see ") + `,{"t":"strong","c":[` + jt("x") + `]}]}]`},
		{"url", "[the *Go* site](https://go.dev/doc)",
			`[{"t":"url","href":"https://go.dev/doc","c":[` + jt("the ") + `,` + em("Go") + `,` + jt(" site") + `]}]`},
		{"escapes", `\*a\* \[b\] \a`, "[" + jt(`*a* [b] \\a`) + "]"},
		{"bare_url_is_text", "see https://go.dev/x_y.", "[" + jt("see https://go.dev/x_y.") + "]"},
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

var fuzzSeeds = []string{
	"one\ntwo\n\n## Title ##\n\n- a\n  - b\n\n    more\n1. n\n",
	"```b3\nprint(1)\n```\n```output\n1\n```\n",
	"| a | b |\n|:--|--:|\n| 1 | `x\\|y` |\n| 2 |\n",
	"*a* _b_ **c** ***d*** max_line_size [x] [t][x] [t](https://go.dev) \\* `code` ``a ` b``",
	"![i](a.png) [^1] <b>x</b> [see below] [ ] [x](a.md)\nTitle\n=====\n    code\n```\nx",
	"- - - - x\n  ```\n\t- y\n\n[[[[a]]]](((\n",
	"0\xf7*![* 0", // Delimiters on both sides of an image that is reported.
	"1. a\n  b\n2. c\n- d\n  - e\nf\n\ng\n- ```\nh\n",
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
