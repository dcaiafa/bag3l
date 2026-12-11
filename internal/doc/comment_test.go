package doc_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/stretchr/testify/require"
)

// commentSrc returns a spec whose function f has the doc comment text: its
// first line is line 3 of the file.
func commentSrc(text string) string {
	var b strings.Builder
	b.WriteString("package \"p\"\n\n")
	for _, line := range strings.Split(text, "\n") {
		b.WriteString(strings.TrimRight("// "+line, " ") + "\n")
	}
	b.WriteString("func f(a Int)\n")
	return b.String()
}

// The summary is the first paragraph, in plain text; the body is the blocks
// after it, without it; the tags start at the first line that begins with @,
// whether or not a blank line precedes it. A tag's text continues on indented
// lines, blank lines between tags are allowed, and a line in a fenced code block
// never starts the tags.
func TestCommentParts(t *testing.T) {
	tests := []struct {
		name     string
		comment  string
		summary  string
		body     []string // The "t" of each block of the body.
		see      []string
		keywords []string
	}{
		{"summary_only", "Returns x.", "Returns x.", nil, nil, nil},
		{"summary_is_plain_text", "Returns `x` and *y* ([error.new]).", "Returns x and y (error.new).", nil, nil, nil},
		{"summary_lines_are_joined", "Returns x\nand y.\n\nMore.", "Returns x and y.", []string{"p"}, nil, nil},
		{"body", "Returns x.\n\nMore.\n\n### Details\n\n- a\n\n```b3\nprint(1)\n```",
			"Returns x.", []string{"p", "h", "list", "code"}, nil, nil},
		{"tags_directly_after_the_prose", "Returns x.\n@see p.g", "Returns x.", nil, []string{"p.g"}, nil},
		{"continuation_lines", "Returns x.\n\n@see a,\n  b,\n\tc\n@keywords k",
			"Returns x.", nil, []string{"a", "b", "c"}, []string{"k"}},
		{"blank_lines_between_tags", "Returns x.\n\n@see a\n\n\n@keywords k\n\n@see b",
			"Returns x.", nil, []string{"a", "b"}, []string{"k"}},
		{"at_in_a_fenced_block_is_not_a_tag", "Returns x.\n\n```b3\n@see not_a_tag\n```\n\n@keywords k",
			"Returns x.", []string{"code"}, nil, []string{"k"}},
		{"at_inside_a_line_is_text", "Returns x@y.\n\nWrite to me @ home.", "Returns x@y.", []string{"p"}, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			spec := specLoad(t, commentSrc(tc.comment))
			e := specEntity(t, spec, "p.f")
			require.True(t, e.Documented)
			require.Equal(t, tc.summary, e.Summary)
			var body []string
			for _, b := range e.Doc {
				body = append(body, b.T)
			}
			require.Equal(t, tc.body, body)
			require.Equal(t, tc.see, e.See)
			require.Equal(t, tc.keywords, e.Keywords)
		})
	}

	// The code of the fenced block keeps its line that begins with @.
	spec := specLoad(t, commentSrc("Returns x.\n\n```b3\n@see not_a_tag\n```"))
	require.Equal(t, "@see not_a_tag", specEntity(t, spec, "p.f").Doc[0].Text)
}

// Every problem of a comment is reported at the line of the file that it is on,
// whether it is in the prose, in a tag, or in the text of a tag.
func TestCommentErrors(t *testing.T) {
	tests := []struct {
		name    string
		comment string
		line    int
		msg     string
	}{
		{"summary_without_period", "Returns x\n\nMore.", 3, "must end in a period"},
		{"no_summary", "@see p.g", 3, "no summary"},
		{"summary_is_not_first", "```b3\nprint(1)\n```\n\nReturns x.", 3, "must start with its summary"},
		{"prose_after_tags", "Returns x.\n\n@keywords a\n\nMore prose.", 7, "prose after the tags"},
		{"unindented_continuation", "Returns x.\n@see a\nb", 5, "prose after the tags"},
		{"heading_level", "Returns x.\n\n## Big", 5, "level 2 heading"},
		{"bad_link_in_the_body", "Returns x.\n\nSee [no way].", 5, "escape the bracket"},
		{"bad_link_in_a_tag", "Returns x.\n@return the value,\n  see [no way].", 5, "escape the bracket"},
		{"unknown_tag", "Returns x.\n@bogus a", 4, "unknown tag @bogus"},
		{"tag_without_text", "Returns x.\n@return", 4, "@return is malformed"},
		{"empty_list_item", "Returns x.\n@see a,, b", 4, "@see is malformed"},
		{"tag_given_twice", "Returns x.\n@return a.\n@return b.", 5, "@return is given twice"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			specRequireDiag(t, commentSrc(tc.comment), tc.line, tc.msg)
		})
	}

	// The diagnostic is a line of output: the file, the line, the severity.
	_, diags := doc.LoadSpec(specFile, "p", []byte(commentSrc("Returns x\n")))
	require.Len(t, diags, 1)
	require.True(t, strings.HasPrefix(diags[0].String(), "lib/p/p.stubgen:3: error: "), diags[0].String())
}
