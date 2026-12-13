package doc_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/model"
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

// commentParamDoc returns the doc of the parameter a of the function f that
// commentSrc declares, as plain text.
func commentParamDoc(t *testing.T, spec *doc.Spec) string {
	t.Helper()
	return model.PlainText(specEntity(t, spec, "p.f").Overloads[0].Params[0].Doc)
}

// The summary is the first paragraph, in plain text; the body is the blocks
// after it, without it; the tags start at the first line that begins with @,
// whether or not a blank line precedes it. A tag's text continues on indented
// lines, blank lines between tags are allowed, and a line in a fenced code block
// never starts the tags: the blocks are those that the Markdown parser sees, so
// a fence that opens on the marker line of a list item is a fence.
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
		{"fence_on_the_marker_line_of_a_list_item", "Returns x.\n\n- ```b3\n  print(1)\n  ```\n\n@see Str",
			"Returns x.", []string{"list"}, []string{"Str"}, nil},
		// What looks like a tag in the code of a fence, at any depth, is code; and
		// a word that is not the name of a tag is text.
		{"indented_at_in_the_fence_of_a_list_item", "Returns x.\n\n- ```b3\n  @param a\n  ```",
			"Returns x.", []string{"list"}, nil, nil},
		{"at_word_that_is_not_a_tag", "Returns x.\n\n @mention is text, and so is @see here.", "Returns x.", []string{"p"}, nil, nil},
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
		// The text of a tag continues on lines indented by two spaces, not one.
		{"one_space_continuation", "Returns x.\n@see a\n b", 5, "prose after the tags"},
		{"tag_one_column_to_the_right", "Returns x.\n\n @see Str", 5, "misplaced"},
		{"unclosed_fence_holds_the_tags", "Returns x.\n\n```b3\n@bogus", 5, "unclosed"},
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

// A fence in a list item ends with the item at the latest, so a line in the first
// column is not in it, though the fence is never closed.
func TestCommentFenceOfAListItemEndsWithTheItem(t *testing.T) {
	spec, diags := doc.LoadSpec(specFile, "p", []byte(commentSrc("Returns x.\n\n- ```b3\n  print(1)\n@see Str")))
	require.Len(t, diags, 1)
	require.Equal(t, 5, diags[0].Pos.Line)
	require.Contains(t, diags[0].Msg, "unclosed")
	require.Equal(t, []string{"Str"}, specEntity(t, spec, "p.f").See)
}

// A comment written with two spaces after // has every tag one column to the
// right, which would make them prose without a word: each one is reported.
func TestCommentMisplacedTags(t *testing.T) {
	src := "package \"p\"\n\n//  Returns x.\n//\n//  @param a the a.\n//  @see Str\nfunc f(a Int)\n"
	_, diags := doc.LoadSpec(specFile, "p", []byte(src))
	require.Len(t, diags, 2)
	for i, line := range []int{5, 6} {
		require.Equal(t, line, diags[i].Pos.Line)
		require.Contains(t, diags[i].Msg, "misplaced")
	}
}

// A line that continues a tag and begins with a tag, whichever it is, is an error
// at its line (the comment starts on line 3 of the file), as in the prose: a tag
// starts right after the "// ". It is not part of the text of the tag before it.
func TestCommentIndentedTag(t *testing.T) {
	names := []string{"param", "return", "error", "default", "see", "keywords", "typename", "deprecated"}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			src := commentSrc("Returns x.\n@param a the a.\n  @" + name + " b the b.")
			spec, diags := doc.LoadSpec(specFile, "p", []byte(src))
			require.Len(t, diags, 1)
			require.Equal(t, model.Source{File: specFile, Line: 5}, diags[0].Pos)
			require.Equal(t, doc.Error, diags[0].Severity)
			require.Contains(t, diags[0].Msg, "the tag @"+name+" is misplaced")
			require.Equal(t, "the a.", commentParamDoc(t, spec))
		})
	}
}

// The line that is reported is skipped and nothing else changes: the tag before it
// is still the one that the lines that follow it continue, and the mistake is
// reported once.
func TestCommentIndentedTagIsSkipped(t *testing.T) {
	src := commentSrc("Returns x.\n@param a the a.\n  @param b the b.\n  more of a.")
	spec, diags := doc.LoadSpec(specFile, "p", []byte(src))
	require.Len(t, diags, 1)
	require.Equal(t, 5, diags[0].Pos.Line)
	require.Contains(t, diags[0].Msg, "misplaced")
	require.Equal(t, "the a. more of a.", commentParamDoc(t, spec))
}

// A word after the @ that is not the name of a tag is text, as in the prose.
func TestCommentIndentedAtWordIsText(t *testing.T) {
	spec := specLoad(t, commentSrc("Returns x.\n@param a the a.\n  @foo bar"))
	require.Equal(t, "the a. @foo bar", commentParamDoc(t, spec))
}

// A line in the code of a fenced block is not reported, though it continues a
// tag. The fence is an error of its own, at its first line, since a tag has only
// inline text: that is the one diagnostic.
func TestCommentIndentedTagInAFence(t *testing.T) {
	src := commentSrc("Returns x.\n@param a the a.\n  ```b3\n  @param b\n  ```")
	specRequireDiag(t, src, 5, "only inline text")
}
