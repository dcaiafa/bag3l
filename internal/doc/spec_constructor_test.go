package doc_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// specIDs returns the ids of the entities of spec, in order.
func specIDs(spec *doc.Spec) []string {
	var ids []string
	for _, e := range spec.Entities {
		ids = append(ids, e.ID)
	}
	return ids
}

// specErrors returns the errors of e, each as its type and its text.
func specErrors(e *model.Entity) []string {
	var errs []string
	for _, x := range e.Errors {
		errs = append(errs, x.Type+" "+model.PlainText(x.Doc))
	}
	return errs
}

// specNotes returns the text of the note of each overload of e, "" for one that
// has none.
func specNotes(e *model.Entity) []string {
	var notes []string
	for _, o := range e.Overloads {
		text := ""
		for _, b := range o.Note {
			text += model.PlainText(b.C)
		}
		notes = append(notes, text)
	}
	return notes
}

// A constructor can be declared before its type. It is not an entity: its
// overloads and its errors are the type's, and every doc of it is a note.
func TestLoadSpecConstructor(t *testing.T) {
	spec := specLoad(t, `package "p"

// Makes one from a Str.
//
// @param s the text.
// @error error.Parse when s is not one.
// @error error.IO when it fails.
func T(s Str) T

// Is a thing.
type T T

func T() T

// Makes one of n parts.
//
// @default n one for each processor
// @return the thing.
// @error error.IO when it fails.
// @error error.IO when n is too great.
func T(n Int = "1.5") T

func f(t T)
`)
	require.Equal(t, []string{"p.T", "p.f"}, specIDs(spec))

	e := specEntity(t, spec, "p.T")
	require.Equal(t, model.KindType, e.Kind)
	require.True(t, e.Documented)
	require.Equal(t, "Is a thing.", e.Summary)
	require.Equal(t, []string{"T(s Str) T", "T() T", "T(n Int) T"}, specSignatures(e))
	require.Equal(t, []string{"Makes one from a Str.", "", "Makes one of n parts."}, specNotes(e))
	require.Equal(t, "the text.", model.PlainText(e.Overloads[0].Params[0].Doc))
	require.Equal(t, "one for each processor", model.PlainText(e.Overloads[2].Params[0].DefaultDoc))
	require.Equal(t, "the thing.", model.PlainText(e.Overloads[2].Return))

	// In source order. An error type that two overloads name with the same text
	// is there once, and with another text once more.
	require.Equal(t, []string{
		"error.Parse when s is not one.",
		"error.IO when it fails.",
		"error.IO when n is too great.",
	}, specErrors(e))
	// Each is reported at the declaration that it is on.
	require.Equal(t, model.Source{File: specFile, Line: 8}, e.Errors[0].Pos)
	require.Equal(t, model.Source{File: specFile, Line: 21}, e.Errors[2].Pos)
}

// The constructor of a type that has no doc does not make it documented.
func TestLoadSpecConstructorOfAnUndocumentedType(t *testing.T) {
	spec := specLoad(t, `package "p"

type T T

// Makes one.
func T() T
`)
	e := specEntity(t, spec, "p.T")
	require.False(t, e.Documented)
	require.Empty(t, e.Summary)
	require.Empty(t, e.Doc)
}

// A func with the name of a struct, or of a type that the spec only refers to, is
// a function, and so is one with the name of a constant of type Type in a package
// that is not global.
func TestLoadSpecFunctionsThatAreNoConstructors(t *testing.T) {
	spec := specLoad(t, `package "p"

type D "github.com/dcaiafa/bag3l/lib/time".Duration
type E *"github.com/dcaiafa/bag3l/internal/vm".ErrorType

struct S {
  a Int
}

// Is an error type.
const C Type = "c"

// Does D.
func D()

// Does E.
func E()

// Does S.
func S()

// Does C.
func C()
`)
	for _, id := range []string{"p.D", "p.E", "p.S", "p.C"} {
		var funcs []*model.Entity
		for _, e := range spec.Entities {
			if e.ID == id && e.Kind == model.KindFunc {
				funcs = append(funcs, e)
			}
		}
		require.Len(t, funcs, 1, id)
		require.True(t, funcs[0].Documented, id)
	}
}

const specGlobalFile = "lib/global/global.stubgen"

// In global a func with the name of a constant of type Type is a constructor. It
// stays an entity of the spec, which has no page to give its overloads to.
func TestLoadSpecConstructorOfATypeOfTheLanguage(t *testing.T) {
	spec, diags := doc.LoadSpec(specGlobalFile, "global", []byte(`package "global"

// Converts v.
//
// @error error.Parse when v is no number.
func Int(v Any) Int

const Int Type = "i"

const Other Str = "o"

// Returns other.
func Other() Str
`))
	require.Empty(t, diags)
	require.Equal(t, []string{"global.Int", "global.Int", "global.Other", "global.Other"}, specIDs(spec))

	constructor, constant, other := spec.Entities[0], spec.Entities[1], spec.Entities[3]
	require.Equal(t, model.KindFunc, constructor.Kind)
	require.False(t, constructor.Documented)
	require.Equal(t, []string{"Converts v."}, specNotes(constructor))
	require.Equal(t, []string{"error.Parse when v is no number."}, specErrors(constructor))
	require.Equal(t, model.KindConst, constant.Kind)
	require.True(t, other.Documented)
}

// The doc of a type of the language is its page, so a doc comment on its constant
// is one error, whatever else is wrong with it.
func TestLoadSpecDocOnATypeOfTheLanguage(t *testing.T) {
	_, diags := doc.LoadSpec(specGlobalFile, "global", []byte(`package "global"

// no period
//
// @param x y
const Int Type = "i"
`))
	require.Equal(t, []doc.Diag{{
		Pos:      model.Source{File: specGlobalFile, Line: 6},
		Severity: doc.Error,
		Msg:      "the type Int is documented in docs/types/Int.md",
	}}, diags)
}
