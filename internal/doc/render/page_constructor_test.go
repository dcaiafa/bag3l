package render_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// The tests of this file check the pages of the types that have a constructor,
// with a model of their own.

// pageConstructorDocs returns a model with:
//
//   - buf.Buffer, a type of a package whose constructor has two overloads, each
//     with a note, and errors, and which a function takes;
//   - Int, a type of the language with a constructor of one overload that says
//     nothing of itself;
//   - buf.Options, a struct that the second constructor of buf.Buffer takes.
func pageConstructorDocs() *model.Docs {
	empty := pageOverload("buf.Buffer", pageDerived(pageParam("init", "Str", textInline("what it holds at first.")), `""`))
	empty.Return = []*model.Inline{textInline("the new buffer.")}
	empty.Note = []*model.Block{paraBlock(textInline("Holds a copy of init."))}

	read := pageOverload("buf.Buffer",
		pageParam("r", "Reader", textInline("what to read, see "), refInline("topic:errors"), textInline(".")),
		pageParam("opts", "buf.Options"))
	read.Return = []*model.Inline{textInline("the new buffer.")}
	read.Note = []*model.Block{paraBlock(textInline("Reads r to its end, as "), refInline("buf.len"), textInline(" counts it."))}

	buffer := pageEntity("buf.Buffer", model.KindType, "buf", "Buffer", "Holds bytes in memory.")
	buffer.Overloads = []*model.Overload{empty, read}
	buffer.Errors = []*model.ErrorDoc{{Type: "error.IO", Doc: cellInlines(textInline("r cannot be read."))}}
	buffer.TakenBy = []string{"buf.len"}

	integer := pageEntity("Int", model.KindBuiltinType, "", "Int", "Holds an integer.")
	integer.Overloads = []*model.Overload{pageOverload("Int", pageParam("v", "Any"))}

	length := pageFuncEntity("buf", "len", "Returns the number of bytes that b holds.",
		pageOverload("Int", pageParam("b", "buf.Buffer")))

	return &model.Docs{
		Schema: model.Schema,
		Packages: []*model.Package{
			{ID: "buf", Summary: "Works with buffers.", Members: []string{"buf.Buffer", "buf.Options", "buf.len"}},
		},
		Entities: []*model.Entity{
			integer,
			pageEntity("Reader", model.KindBuiltinType, "", "Reader", "Reads bytes."),
			pageEntity("Str", model.KindBuiltinType, "", "Str", "Holds text."),
			buffer,
			pageEntity("buf.Options", model.KindStruct, "buf", "Options", "Holds the options of a buffer."),
			length,
			pageEntity("error.IO", model.KindConst, "error", "IO", "Is the error of reading and writing."),
		},
		Topics: []*model.Topic{{ID: "topic:errors", Title: "Errors, try and catch"}},
	}
}

// TestPageConstructorGolden checks the page of a type of a package and that of a
// type of the language, both with a constructor, plain at the width of 80,
// against their golden files.
func TestPageConstructorGolden(t *testing.T) {
	tests := []struct{ id, golden string }{
		{"buf.Buffer", "page_type_constructor.txt"},
		{"Int", "page_type_builtin_constructor.txt"},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			got := plainText(t, pageLines(t, pageConstructorDocs(), 80, tc.id))
			requireNoEscape(t, got)
			requireGolden(t, tc.golden, got)
		})
	}
}

// TestPageConstructorDeclaration checks that the signatures of a constructor are
// part of the declaration of the page, and that the typename of a type follows
// them.
func TestPageConstructorDeclaration(t *testing.T) {
	docs := pageConstructorDocs()
	for _, e := range docs.Entities {
		if e.ID == "buf.Buffer" {
			e.TypeName = "buffer"
		}
	}
	lines := pageLines(t, docs, 80, "buf.Buffer")

	text := plainText(t, lines)
	require.True(t, strings.HasPrefix(text,
		"type buf.Buffer\n"+
			"buf.Buffer(init Str = \"\") Buffer\n"+
			"buf.Buffer(r Reader, opts Options) Buffer\n"+
			"\n"+
			"    type(v) is \"buffer\"\n"), text)
	for _, l := range lines[:3] {
		require.Equal(t, 1, l.Heading)
		require.False(t, l.Prose)
		for _, s := range l.Spans {
			require.Equal(t, render.Bold, s.Style, "%q", s.Text)
		}
	}
}

// TestPageConstructorLinks checks the links that the page of a type with a
// constructor makes: the types of its signatures, under OVERLOADS too, the types
// of ERRORS, TAKEN BY and SEE ALSO.
func TestPageConstructorLinks(t *testing.T) {
	lines := pageLines(t, pageConstructorDocs(), 80, "buf.Buffer")

	signatures := []pageLink{
		{"Str", "Str"}, {"Buffer", "buf.Buffer"},
		{"Reader", "Reader"}, {"Options", "buf.Options"}, {"Buffer", "buf.Buffer"},
	}
	var want []pageLink
	want = append(want, signatures...)
	want = append(want, pageSelfLinks("error.IO")...)
	want = append(want, signatures...) // OVERLOADS.
	want = append(want, pageLink{"buf", "buf"}, pageLink{"len", "buf.len"})
	// SEE ALSO lists the link that is not shown as its key, the topic's.
	want = append(want, pageLink{"errors", "topic:errors"})
	require.Equal(t, want, pageOwnLinks(t, lines))
}

// TestPageConstructorUsesAStruct checks that USED BY lists a type whose
// constructor takes the struct.
func TestPageConstructorUsesAStruct(t *testing.T) {
	text := plainText(t, pageLines(t, pageConstructorDocs(), 80, "buf.Options"))
	_, usedBy, found := strings.Cut(text, "\nUSED BY\n")
	require.True(t, found, text)
	require.Equal(t, []string{"buf.Buffer"}, pageKindsKeysOf(usedBy))
}
