package render_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// TestPageRowsOfLongNames checks the rows of a section whose names leave the text
// too little room, as a long key under SEE ALSO does on a narrow terminal: the
// text goes under each name, wrapped to the width, where beside the name it would
// have had a word on each line, past the width. With room, it is beside the names.
func TestPageRowsOfLongNames(t *testing.T) {
	long := &model.Entity{
		ID: "p.a_function_with_a_very_long_name", Kind: model.KindFunc, Package: "p",
		Name: "a_function_with_a_very_long_name", Documented: true,
		Summary:   "Does something that takes a few words to say.",
		Overloads: []*model.Overload{{Signature: "a_function_with_a_very_long_name()"}},
	}
	short := &model.Entity{
		ID: "p.g", Kind: model.KindFunc, Package: "p", Name: "g", Documented: true,
		Summary:   "Does something else.",
		Overloads: []*model.Overload{{Signature: "g()"}},
	}
	f := &model.Entity{
		ID: "p.f", Kind: model.KindFunc, Package: "p", Name: "f",
		Overloads: []*model.Overload{{Signature: "f()"}},
		See:       []string{long.ID, short.ID},
	}
	x := lookup.New(&model.Docs{
		Schema:   model.Schema,
		Packages: []*model.Package{{ID: "p", Members: []string{long.ID, f.ID, short.ID}}},
		Entities: []*model.Entity{long, f, short},
	})
	thing, ok := x.Thing(f.ID)
	require.True(t, ok)

	lines := render.New(render.Config{Index: x, Width: 40}).Page(thing)
	want := `p.f()

SEE ALSO
    p.a_function_with_a_very_long_name
        Does something that takes a few
        words to say.
    p.g
        Does something else.
`
	require.Equal(t, want, plainText(t, lines))
	for _, l := range lines {
		require.LessOrEqual(t, cellsOfLine(t, l), 40, "%q", plainText(t, []render.Line{l}))
	}
	require.True(t, lines[4].Prose, "the text under a name is wrapped text")
	require.False(t, lines[3].Prose, "a name alone is not")

	lines = render.New(render.Config{Index: x, Width: 80}).Page(thing)
	want = `p.f()

SEE ALSO
    p.a_function_with_a_very_long_name  Does something that takes a few words to
                                        say.
    p.g                                 Does something else.
`
	require.Equal(t, want, plainText(t, lines))
}
