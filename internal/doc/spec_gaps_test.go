package doc_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// Section 4.3 of specs/docs.md says which doc comments can have each tag. There
// are 8 tags and 8 kinds of doc comment, which are 64 pairs: 30 are allowed and
// 34 are an error. TestSpecGapsTagsOnKinds checks each one; the pairs that it
// allows are written from the table of the design, not from the code.

// gapsTag is a tag: how it is written on a line of a doc comment that is right
// wherever the tag is allowed, and the kinds of doc comment that can have it.
type gapsTag struct {
	name  string
	line  string
	kinds []string
}

// gapsEntityKinds are the kinds of doc comment of what a spec declares: the
// "any" of the table of section 4.3, which does not include the note of an
// overload, as section 4.2 says that it carries @param, @return and @default only.
var gapsEntityKinds = []string{"package", "func", "const", "type", "struct", "field"}

var gapsTags = []gapsTag{
	{"param", "@param a the a.", []string{"func", "note", "constructor"}},
	{"return", "@return the value.", []string{"func", "note", "constructor"}},
	{"error", "@error error.IO when it fails.", []string{"func", "constructor"}},
	{"default", "@default a the usual.", []string{"func", "note", "constructor"}},
	{"see", "@see p.g", gapsEntityKinds},
	{"keywords", "@keywords one, two", gapsEntityKinds},
	{"typename", "@typename t", []string{"type"}},
	{"deprecated", "@deprecated use g instead.", gapsEntityKinds},
}

// gapsKind is a kind of doc comment: how the message of an error calls what it
// documents, and a spec in which the doc comment ends with the line TAG, where
// the tag goes. In the specs of func, note and constructor, PARAMS is the
// parameter list of what the comment documents: one parameter, a.
type gapsKind struct {
	name   string
	target string
	spec   string
}

var gapsKinds = []gapsKind{
	{"package", "a package", `// Doc.
//
// TAG
package "p"
`},
	{"func", "a function", `package "p"

// Doc.
//
// TAG
func f(PARAMS) Str
`},
	{"note", "the note of an overload", `package "p"

// Doc.
func f(a Str) Str

// Note.
//
// TAG
func f(PARAMS) Str
`},
	{"constructor", "the note of a constructor", `package "p"

type T T

// Note.
//
// TAG
func T(PARAMS) T
`},
	{"const", "a constant", `package "p"

// Doc.
//
// TAG
const C Int = "1"
`},
	{"type", "a type", `package "p"

// Doc.
//
// TAG
type T T
`},
	{"struct", "a struct", `package "p"

// Doc.
//
// TAG
struct S {
  a Int
}
`},
	{"field", "a struct field", `package "p"

struct S {
  // Doc.
  //
  // TAG
  a Int
}
`},
}

// gapsSpec returns the spec of kind with tag on its doc comment, and the line of
// the spec that the tag is on.
func gapsSpec(kind gapsKind, tag gapsTag) (string, int) {
	line := 1 + strings.Count(kind.spec[:strings.Index(kind.spec, "TAG")], "\n")
	params := "a Int"
	if tag.name == "default" {
		// A default that cannot be derived, which is what a @default is for.
		params = `a Int = "1.5"`
	}
	return strings.NewReplacer("TAG", tag.line, "PARAMS", params).Replace(kind.spec), line
}

// A tag that the doc comment can have gives no diagnostic, and one that it
// cannot have gives one error, at the line of the tag.
func TestSpecGapsTagsOnKinds(t *testing.T) {
	// The table has all the pairs, 26 of them allowed.
	allowed := 0
	for _, tag := range gapsTags {
		allowed += len(tag.kinds)
	}
	require.Len(t, gapsTags, 8)
	require.Len(t, gapsKinds, 8)
	require.Equal(t, 30, allowed)

	for _, tag := range gapsTags {
		for _, kind := range gapsKinds {
			t.Run(tag.name+"/"+kind.name, func(t *testing.T) {
				src, line := gapsSpec(kind, tag)
				spec, diags := doc.LoadSpec(specFile, "p", []byte(src))
				require.NotNil(t, spec)
				if slices.Contains(tag.kinds, kind.name) {
					require.Empty(t, diags)
					return
				}
				want := doc.Diag{
					Pos:      model.Source{File: specFile, Line: line},
					Severity: doc.Error,
					Msg:      "@" + tag.name + " cannot be used on " + kind.target,
				}
				require.Equal(t, []doc.Diag{want}, diags)
			})
		}
	}
}
