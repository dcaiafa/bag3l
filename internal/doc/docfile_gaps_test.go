package doc_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
)

// A value of a front matter has the shape that its key takes (section 5.2 of
// specs/docs.md): text where a string goes, a list for keywords and related; and
// a key is a word. What has another shape is an error that says what it is, at
// the line of the value, which is after the line of its key when the value
// starts on the next line. The rows check the message: without the check there
// is still an error, but another one ("must not be empty", `unknown key ""`),
// which says nothing about the mistake, or none at all.
func TestDocfileGapsFrontMatterShapes(t *testing.T) {
	const file = "docs/topics/errors.md"
	edit := func(from, to string) string { return docfileEdit(docfileTopic, from, to) }
	tests := []docfileCase{
		// A list or a map where a string goes.
		{"title_is_a_list", edit("Errors, try and catch", "[a, b]"), 3, "must be text, not a list"},
		{"summary_is_a_map", edit("How a program raises errors.", "{a: b}"), 4, "must be text, not a map"},
		{"title_is_a_list_on_the_next_lines", edit("title: Errors, try and catch", "title:\n  - a\n  - b"), 4, "must be text, not a list"},
		{"summary_is_a_map_on_the_next_line", edit("summary: How a program raises errors.", "summary:\n  a: b"), 5, "must be text, not a map"},
		// A scalar where a list goes.
		{"keywords_is_text", edit("keywords: [try, catch]", "keywords: try"), 7, "must be a list"},
		{"keywords_is_text_on_the_next_line", edit("keywords: [try, catch]", "keywords:\n  try"), 8, "must be a list"},
		// A key that is a list or a map.
		{"key_is_a_list", edit("order: 30\n", "[a, b]: c\n"), 6, "a key must be a word, not a list"},
		{"key_is_a_map", edit("order: 30\n", "{a: b}: c\n"), 6, "a key must be a word, not a map"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, diags := doc.LoadTopic(file, []byte(tc.src))
			docfileRequireError(t, tc, file, diags)
		})
	}
}
