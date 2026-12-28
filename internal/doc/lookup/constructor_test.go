package lookup_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// A type is searched by what its constructor says as a function is by what it
// says: by the docs of its parameters, and not by their names alone.
func TestSearchTypeAsItsConstructor(t *testing.T) {
	overloads := []*model.Overload{{
		Params: []*model.Param{{Name: "capacity", Doc: []*model.Inline{{T: model.InlineText, S: "room for bytes"}}}},
		Note:   []*model.Block{searchPara("golf")},
	}}
	typ := &model.Entity{ID: "x.Sample", Kind: model.KindType, Package: "x", Name: "Sample", Overloads: overloads}
	function := &model.Entity{ID: "x.sampled", Kind: model.KindFunc, Package: "x", Name: "sampled", Overloads: overloads}
	x := lookup.New(&model.Docs{Entities: []*model.Entity{typ, function}})

	// Each match is its key and its tier, which for a word of the text is the
	// last.
	text := []string{"x.Sample:6", "x.sampled:6"}
	require.Equal(t, text, foundKeys(x.Search("room")))
	require.Equal(t, text, foundKeys(x.Search("golf")))
	require.Empty(t, foundKeys(x.Search("capacity")))
}
