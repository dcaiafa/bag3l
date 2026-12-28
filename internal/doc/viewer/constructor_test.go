package viewer

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// constructorDocs returns a model with str.Builder, a type whose constructor has
// two overloads, takes a type and raises an error.
func constructorDocs() *model.Docs {
	docs := fixtureDocs()

	empty := fixtureOverload("str.Builder")
	sized := fixtureOverload("str.Builder", fixtureParam("size", "Int", "the bytes to make room for."))
	sized.Note = []*model.Block{fixturePara(fixtureText("Makes room at once."))}

	builder := fixtureEntity("str.Builder", model.KindType, "str", "Builder", "Builds a string piece by piece.")
	builder.Overloads = []*model.Overload{empty, sized}
	builder.Errors = []*model.ErrorDoc{{Type: "encoding/json", Doc: []*model.Inline{fixtureText("there is no room.")}}}
	docs.Entities = append(docs.Entities, builder)
	return docs
}

func constructorViewer(t *testing.T) *harness {
	t.Helper()
	return newHarness(t, Config{Docs: constructorDocs(), Key: "str.Builder"}, 80, 24)
}

func TestViewerFollowsTheLinksOfAConstructor(t *testing.T) {
	// A type of a signature.
	h := constructorViewer(t)
	viewerTabTo(h, "Int")
	h.Press("enter")
	require.Equal(t, "Docs › Int", viewerPath(h))

	// The type of an error, which here is a package so that it is a thing of the
	// fixture.
	h = constructorViewer(t)
	viewerTabTo(h, "encoding/json")
	h.Press("enter")
	require.Equal(t, "Docs › encoding/json", viewerPath(h))
}

func TestViewerOutlineOfATypeWithAConstructor(t *testing.T) {
	h := constructorViewer(t)
	h.Press("o")

	// The declaration and the signatures are one row.
	require.Equal(t, []string{"type str.Builder", "  PARAMETERS", "  ERRORS", "  OVERLOADS"}, outlineRows(h))
}
