package doc_test

import (
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

func TestBuildConstructorOfAPackageType(t *testing.T) {
	d := buildOK(t)

	// The type has its own doc, and the overloads of the constructor, each with
	// its note and its line of the spec.
	e := buildEntity(t, d, "buf.Buffer")
	require.Equal(t, model.KindType, e.Kind)
	require.Equal(t, "Holds bytes in memory.", e.Summary)
	require.Equal(t, model.Source{File: "lib/buf/buf.stubgen", Line: 5}, e.Source)
	require.Len(t, e.Overloads, 2)
	require.Equal(t, `Buffer(init Str) Buffer`, e.Overloads[0].Signature)
	require.Equal(t, model.Source{File: "lib/buf/buf.stubgen", Line: 18}, e.Overloads[0].Source)
	require.Equal(t, `""`, *e.Overloads[0].Params[0].Default)
	require.Equal(t, "the new buffer.", model.PlainText(e.Overloads[0].Return))
	require.NotEmpty(t, e.Overloads[0].Note)
	require.NotEmpty(t, e.Overloads[1].Note)

	// The errors of both notes, in source order, and the one that both say once.
	require.Len(t, e.Errors, 2)
	require.Equal(t, "error.IO", e.Errors[0].Type)
	require.Equal(t, "error.NotFound", e.Errors[1].Type)
}

func TestBuildTypeOfTheLanguage(t *testing.T) {
	d := buildOK(t)

	// The page is the documentation, and takes the overloads of the constructor.
	e := buildEntity(t, d, "Int")
	require.Equal(t, model.KindBuiltinType, e.Kind)
	require.Empty(t, e.Package)
	require.Equal(t, "Is the type Int.", e.Summary)
	require.Equal(t, model.Source{File: "docs/types/Int.md", Line: 1}, e.Source)
	require.Len(t, e.Overloads, 1)
	require.Equal(t, "Int(v Any) Int", e.Overloads[0].Signature)
	require.Equal(t, model.Source{File: "lib/global/global.stubgen", Line: 34}, e.Overloads[0].Source)

	// A type needs no constructor.
	require.Empty(t, buildEntity(t, d, "Type").Overloads)
}

// Nil, Func and Iterable have pages, and a signature cannot name them.
func TestBuildPagesOfTypesThatNoSignatureNames(t *testing.T) {
	root := t.TempDir()
	buildWrite(t, root, "lib/p/p.stubgen", "package \"p\"\n\nfunc f(a Nil, b Func, c Iterable, d Type)\n")
	for _, name := range []string{"Nil", "Func", "Iterable", "Type"} {
		buildWrite(t, root, "docs/types/"+name+".md", "---\nname: "+name+"\nsummary: Is a type.\n---\n")
	}

	_, diags := doc.Build(root)

	const unknown = "lib/p/p.stubgen:3: error: unknown type %s in the parameter %s of f(a Nil, b Func, c Iterable, d Type)" +
		buildUnknownType
	require.Equal(t, []string{
		fmt.Sprintf(unknown, "Nil", "a"),
		fmt.Sprintf(unknown, "Func", "b"),
		fmt.Sprintf(unknown, "Iterable", "c"),
	}, buildDiagStrings(diags))
}
