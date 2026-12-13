package doc_test

import (
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

const specFile = "lib/p/p.stubgen"

// specLoad loads src as the spec of the package p, which must have no
// diagnostics.
func specLoad(t *testing.T, src string) *doc.Spec {
	t.Helper()
	spec, diags := doc.LoadSpec(specFile, "p", []byte(src))
	require.Empty(t, diags)
	require.NotNil(t, spec)
	return spec
}

// specEntity returns the entity of spec that has the id.
func specEntity(t *testing.T, spec *doc.Spec, id string) *model.Entity {
	t.Helper()
	for _, e := range spec.Entities {
		if e.ID == id {
			return e
		}
	}
	require.Failf(t, "entity not found", "%s", id)
	return nil
}

// specRequireDiag requires that loading src gives one diagnostic, an error on
// the given line of the file with a message that has msg.
func specRequireDiag(t *testing.T, src string, line int, msg string) {
	t.Helper()
	spec, diags := doc.LoadSpec(specFile, "p", []byte(src))
	require.NotNil(t, spec)
	require.Len(t, diags, 1)
	require.Equal(t, model.Source{File: specFile, Line: line}, diags[0].Pos)
	require.Equal(t, doc.Error, diags[0].Severity)
	require.Contains(t, diags[0].Msg, msg)
}

// specSignatures returns the signatures of the overloads of e.
func specSignatures(e *model.Entity) []string {
	var sigs []string
	for _, o := range e.Overloads {
		sigs = append(sigs, o.Signature)
	}
	return sigs
}

const specFunctionsSrc = `package "p"

func avg(acc Accum) Accum

// Returns the mean of iter, or of the arguments.
//
// An empty iter yields nil.
//
// @param iter the numbers; nil is an empty sequence.
// @keywords average, mean
func avg(iter Iter?) Any
func avg(n Int, rest ...Any) Any

func cut(s Str, sep Str) (Str, Str, Bool)
func first(iter Iter?) ...Any
func print(args ...Any)
func avg(n Float, rest ...Any) Any
`

const specDeclsSrc = `// Works with things.
//
// More, with [p.Time].
package "p"

import gotime "time"

// Is a point in time.
//
// @typename time
type Time Time

// Refers to the type of another package.
type Accum *"github.com/dcaiafa/bag3l/lib/accum".Accum

type ErrorType *"github.com/dcaiafa/bag3l/internal/vm".ErrorType

// Is one hour.
//
// @see p.Time
// @keywords hour
// @deprecated use something else.
const HOUR Time = ` + "`NewDuration(#gotime.Hour)`" + `

// Options of open.
//
// @keywords flags
struct Options {
  // Whether to read.
  //
  // @see p.Time
  read Bool
  write Bool
  name Str?
}
`

const specParamsSrc = `package "p"

// Replaces matches.
//
// @param s the text.
// @param rep the replacement.
// @return the new text.
func replace(s Str, old Str, rep Str) Str

// The callable is called for each match
//
// - it gets the match
//
// @param rep a callable that gets the match.
// @return the new text, as a Str.
func replace(s Str, old Regex, rep Callable) Str
func replace(s Str, old Regex, rep Regex) Str
`

const specDefaultTagSrc = `package "p"

// Converts s.
//
// @default convert os dependent
// @default n many
func conv(s Str, convert Bool = "#a.B", n Int = "1.5") Str
func conv(r Reader, convert Bool = "#a.B") Reader

// Always converts.
//
// @default convert always true
func conv(w Writer, convert Bool = "#a.C") Writer
func conv(x Str, convert Bool = "true") Str
`

func TestLoadSpecPackage(t *testing.T) {
	spec := specLoad(t, specDeclsSrc)
	p := spec.Package
	require.Equal(t, "p", p.ID)
	require.True(t, p.Documented)
	require.Equal(t, "Works with things.", p.Summary)
	require.Len(t, p.Doc, 1)
	require.Equal(t, "More, with p.Time.", model.PlainText(p.Doc[0].C))
	require.Equal(t, model.Source{File: specFile, Line: 4}, p.Source)
	require.Empty(t, p.Members)

	// Without a doc, and a nested package: the ids are those of the package.
	spec, diags := doc.LoadSpec("lib/encoding/json/json.stubgen", "encoding/json", []byte("package \"json\"\n\nfunc encode(v Any) Str\n"))
	require.Empty(t, diags)
	require.Equal(t, "encoding/json", spec.Package.ID)
	require.False(t, spec.Package.Documented)
	require.Empty(t, spec.Package.Summary)
	require.Empty(t, spec.Package.Doc)
	require.Equal(t, model.Source{File: "lib/encoding/json/json.stubgen", Line: 1}, spec.Package.Source)
	require.Equal(t, "encoding/json.encode", spec.Entities[0].ID)
	require.Equal(t, "encoding/json", spec.Entities[0].Package)
	requireJSON(t, `{"id":"encoding/json","documented":false,"summary":"","doc":[],"members":[],`+
		`"source":{"file":"lib/encoding/json/json.stubgen","line":1}}`, spec.Package)

	// A package takes the tags that every entity can have, as written.
	spec = specLoad(t, "// Works.\n//\n// @see str, topic:errors\n// @keywords things, stuff\n// @deprecated use [str] instead.\npackage \"p\"\n")
	require.Equal(t, []string{"str", "topic:errors"}, spec.Package.See)
	require.Equal(t, []string{"things", "stuff"}, spec.Package.Keywords)
	require.Equal(t, "use str instead.", model.PlainText(spec.Package.Deprecated))
	requireJSON(t, `{"id":"p","documented":true,"summary":"Works.","doc":[],"members":[],`+
		`"see":["str","topic:errors"],"keywords":["things","stuff"],`+
		`"deprecated":[{"t":"text","s":"use "},{"t":"ref","id":"str","c":[]},{"t":"text","s":" instead."}],`+
		`"source":{"file":"lib/p/p.stubgen","line":6}}`, spec.Package)
}

// The overloads of a name are one function, in source order, wherever they are.
// The first overload that has a doc gives the function doc, which is the case of
// avg: its first overload has none.
func TestLoadSpecFunctions(t *testing.T) {
	spec := specLoad(t, specFunctionsSrc)
	var ids []string
	for _, e := range spec.Entities {
		ids = append(ids, e.ID)
		require.Equal(t, model.KindFunc, e.Kind)
		require.Equal(t, "p", e.Package)
	}
	require.Equal(t, []string{"p.avg", "p.cut", "p.first", "p.print"}, ids)

	avg := specEntity(t, spec, "p.avg")
	require.Equal(t, "avg", avg.Name)
	require.True(t, avg.Documented)
	require.Equal(t, "Returns the mean of iter, or of the arguments.", avg.Summary)
	require.Len(t, avg.Doc, 1)
	require.Equal(t, "An empty iter yields nil.", model.PlainText(avg.Doc[0].C))
	require.Equal(t, []string{"average", "mean"}, avg.Keywords)
	require.Equal(t, model.Source{File: specFile, Line: 3}, avg.Source)
	require.Equal(t, []string{
		"avg(acc Accum) Accum",
		"avg(iter Iter?) Any",
		"avg(n Int, rest ...Any) Any",
		"avg(n Float, rest ...Any) Any",
	}, specSignatures(avg))
	require.Equal(t, model.Source{File: specFile, Line: 11}, avg.Overloads[1].Source)
	require.Empty(t, avg.Overloads[0].Params[0].Doc)
	iter := avg.Overloads[1].Params[0]
	require.Equal(t, "iter", iter.Name)
	require.Equal(t, &model.TypeRef{Type: "Iter", Nullable: true}, iter.Type)
	require.Equal(t, "the numbers; nil is an empty sequence.", model.PlainText(iter.Doc))
	rest := avg.Overloads[2].Params[1]
	require.True(t, rest.Variadic)
	require.Equal(t, &model.TypeRef{Type: "Any"}, rest.Type)

	cut := specEntity(t, spec, "p.cut")
	require.False(t, cut.Documented)
	require.Empty(t, cut.Summary)
	require.Equal(t, []string{"cut(s Str, sep Str) (Str, Str, Bool)"}, specSignatures(cut))
	require.Len(t, cut.Overloads[0].Returns, 3)
	require.False(t, cut.Overloads[0].VariadicReturn)

	first := specEntity(t, spec, "p.first").Overloads[0]
	require.Equal(t, "first(iter Iter?) ...Any", first.Signature)
	require.True(t, first.VariadicReturn)
	require.Equal(t, []*model.TypeRef{{Type: "Any"}}, first.Returns)

	print := specEntity(t, spec, "p.print").Overloads[0]
	require.Equal(t, "print(args ...Any)", print.Signature)
	require.Empty(t, print.Returns)
}

// A doc on a later overload is its note, whose first paragraph is not a summary
// and which keeps all its blocks.
func TestLoadSpecNotes(t *testing.T) {
	spec := specLoad(t, specParamsSrc)
	e := specEntity(t, spec, "p.replace")
	require.Equal(t, "Replaces matches.", e.Summary)
	require.Empty(t, e.Doc)
	require.Empty(t, e.Overloads[0].Note)
	require.Empty(t, e.Overloads[2].Note)
	note := e.Overloads[1].Note
	require.Len(t, note, 2)
	require.Equal(t, "The callable is called for each match", model.PlainText(note[0].C))
	require.Equal(t, "list", note[1].T)
}

// A @param applies to every overload that has the parameter, and a @return to
// every overload: but not where the note of the overload has its own.
func TestLoadSpecParamAndReturn(t *testing.T) {
	spec := specLoad(t, specParamsSrc)
	e := specEntity(t, spec, "p.replace")
	var got [][]string // For each overload: the docs of s, old and rep, and its return.
	for _, o := range e.Overloads {
		got = append(got, []string{
			model.PlainText(o.Params[0].Doc), model.PlainText(o.Params[1].Doc), model.PlainText(o.Params[2].Doc), model.PlainText(o.Return),
		})
	}
	require.Equal(t, [][]string{
		{"the text.", "", "the replacement.", "the new text."},
		{"the text.", "", "a callable that gets the match.", "the new text, as a Str."},
		{"the text.", "", "the replacement.", "the new text."},
	}, got)

	// The docs of an overload are its own: they are not shared.
	require.NotSame(t, e.Overloads[0].Params[0].Doc[0], e.Overloads[1].Params[0].Doc[0])
	require.NotSame(t, e.Overloads[0].Return[0], e.Overloads[2].Return[0])
}

// A default is derived when it is an integer, nil, true, false or a string with
// the escapes that Go and Bag3l share. Any other needs a @default.
func TestLoadSpecDefaults(t *testing.T) {
	derived := []struct{ name, expr, want string }{
		{"negative", "-1", "-1"},
		{"zero", "0", "0"},
		{"integer", "42", "42"},
		{"nil", "nil", "nil"},
		{"true", "true", "true"},
		{"false", "false", "false"},
		{"empty_string", `""`, `""`},
		{"string_with_escapes", `"a\tb\n\"c\\"`, `"a\tb\n\"c\\"`},
	}
	for _, tc := range derived {
		t.Run(tc.name, func(t *testing.T) {
			spec := specLoad(t, fmt.Sprintf("package \"p\"\n\nfunc f(a Int, x Any = `%s`)\n", tc.expr))
			o := specEntity(t, spec, "p.f").Overloads[0]
			require.Equal(t, "f(a Int, x Any)", o.Signature)
			require.Nil(t, o.Params[0].Default)
			require.Equal(t, tc.want, *o.Params[1].Default)
		})
	}

	notDerived := []struct{ name, expr string }{
		{"float", `1.5`},
		{"leading_zero", `007`},
		{"plus_sign", `+1`},
		{"hex_escape", `"\x41"`},
		{"concatenation", `"a" + "b"`},
		{"go_expression", `#goruntime.GOOS == "windows"`},
	}
	for _, tc := range notDerived {
		t.Run(tc.name, func(t *testing.T) {
			specRequireDiag(t, fmt.Sprintf("package \"p\"\n\nfunc f(x Any = `%s`)\n", tc.expr), 3, "cannot be derived")
		})
	}

	// A @default of the function applies to every overload with a default that
	// cannot be derived, but not to one with a derived default or one whose note
	// has its own. It is prose (DefaultDoc) and the parameter has no Default,
	// which is for the derived ones (the last overload).
	spec := specLoad(t, specDefaultTagSrc)
	overloads := specEntity(t, spec, "p.conv").Overloads
	var got [][]string
	for _, o := range overloads {
		var defaults []string
		for _, p := range o.Params {
			if p.DefaultDoc != nil {
				require.Nil(t, p.Default, p.Name)
				defaults = append(defaults, p.Name+": "+model.PlainText(p.DefaultDoc))
			}
			if p.Default != nil {
				defaults = append(defaults, p.Name+"="+*p.Default)
			}
		}
		got = append(got, defaults)
	}
	require.Equal(t, [][]string{
		{"convert: os dependent", "n: many"},
		{"convert: os dependent"},
		{"convert: always true"},
		{"convert=true"},
	}, got)

	// The prose of the function's @default is each overload's own.
	require.NotSame(t, overloads[0].Params[1].DefaultDoc[0], overloads[1].Params[1].DefaultDoc[0])
}

// The text of a @default is parsed as that of a @param: its markup is inlines,
// and a link is a ref that Build resolves, like every other link of the model.
func TestLoadSpecDefaultDoc(t *testing.T) {
	spec := specLoad(t, "package \"p\"\n\n// Doc.\n//\n// @default a `true` on Windows,\n//   see [print].\nfunc f(a Bool = `#goruntime.GOOS == \"windows\"`)\n")
	p := specEntity(t, spec, "p.f").Overloads[0].Params[0]
	require.Nil(t, p.Default)
	require.Len(t, p.DefaultDoc, 4)
	require.Equal(t, model.InlineCode, p.DefaultDoc[0].T)
	require.Equal(t, "true", p.DefaultDoc[0].S)
	require.Equal(t, model.InlineRef, p.DefaultDoc[2].T)
	require.Equal(t, "print", p.DefaultDoc[2].ID)
	require.Equal(t, "true on Windows, see print.", model.PlainText(p.DefaultDoc))
}

// specBuild builds a repository with the package global (which has print) and
// the package p, whose spec is src.
func specBuild(t *testing.T, src string) (*model.Docs, []doc.Diag) {
	t.Helper()
	root := t.TempDir()
	buildWrite(t, root, "lib/global/global.stubgen", "package \"global\"\n\nfunc print(args ...Any)\n")
	buildWrite(t, root, "lib/p/p.stubgen", src)
	return doc.Build(root)
}

// A link in a @default is resolved to its canonical id (print is global.print)
// in every overload that the @default applies to, and one that resolves to
// nothing is an error at its line, told once though two overloads have the
// prose.
func TestBuildResolvesTheLinksOfADefault(t *testing.T) {
	const src = `package "p"

// Converts s.
//
// @default convert on Windows, see [%s].
func conv(s Str, convert Bool = ` + "`#goruntime.GOOS == \"windows\"`" + `) Str
func conv(r Reader, convert Bool = ` + "`#goruntime.GOOS == \"windows\"`" + `) Reader
`

	t.Run("resolves", func(t *testing.T) {
		d, diags := specBuild(t, fmt.Sprintf(src, "print"))
		require.Empty(t, buildDiagStrings(buildErrorsOf(diags)))
		for i, o := range buildEntity(t, d, "p.conv").Overloads {
			convert := o.Params[1]
			require.Nil(t, convert.Default, i)
			require.Equal(t, "on Windows, see global.print.", model.PlainText(convert.DefaultDoc), i)
			require.Equal(t, "global.print", convert.DefaultDoc[1].ID, i)
		}
	})

	t.Run("resolves_to_nothing", func(t *testing.T) {
		_, diags := specBuild(t, fmt.Sprintf(src, "nosuch"))
		require.Equal(t, []string{
			"lib/p/p.stubgen:5: error: the link [nosuch] does not resolve: " + buildNoSuch,
		}, buildDiagStrings(buildErrorsOf(diags)))
	})
}

func TestLoadSpecDeclarations(t *testing.T) {
	spec := specLoad(t, specDeclsSrc)
	var ids []string
	for _, e := range spec.Entities {
		ids = append(ids, e.ID)
	}
	// The types that the package does not own are not its entities.
	require.Equal(t, []string{"p.Time", "p.HOUR", "p.Options", "p.Options.read", "p.Options.write", "p.Options.name"}, ids)

	time := specEntity(t, spec, "p.Time")
	require.Equal(t, model.KindType, time.Kind)
	require.Equal(t, "Time", time.Name)
	require.Equal(t, "time", time.TypeName)
	require.Equal(t, "Is a point in time.", time.Summary)
	require.Equal(t, model.Source{File: specFile, Line: 11}, time.Source)

	hour := specEntity(t, spec, "p.HOUR")
	require.Equal(t, model.KindConst, hour.Kind)
	require.Equal(t, &model.TypeRef{Type: "Time"}, hour.Type)
	require.Equal(t, "Is one hour.", hour.Summary)
	require.Equal(t, []string{"p.Time"}, hour.See)
	require.Equal(t, []string{"hour"}, hour.Keywords)
	require.Equal(t, "use something else.", model.PlainText(hour.Deprecated))

	opts := specEntity(t, spec, "p.Options")
	require.Equal(t, model.KindStruct, opts.Kind)
	require.Equal(t, []string{"flags"}, opts.Keywords)
	require.Equal(t, []string{"p.Options.read", "p.Options.write", "p.Options.name"}, opts.Fields)
	read := specEntity(t, spec, "p.Options.read")
	require.Equal(t, model.KindField, read.Kind)
	require.Equal(t, "read", read.Name)
	require.Equal(t, &model.TypeRef{Type: "Bool"}, read.Type)
	require.Equal(t, "Whether to read.", read.Summary)
	require.Equal(t, []string{"p.Time"}, read.See)
	require.False(t, specEntity(t, spec, "p.Options.write").Documented)
	require.Equal(t, &model.TypeRef{Type: "Str", Nullable: true}, specEntity(t, spec, "p.Options.name").Type)

	// Every type declaration is a SpecType, with its entity, which is one of the
	// package only if the Go type is its own.
	require.Len(t, spec.Types, 3)
	accum := spec.Types[1]
	require.Equal(t, "Accum", accum.Name)
	require.Equal(t, "github.com/dcaiafa/bag3l/lib/accum", accum.GoPkg)
	require.Equal(t, "Accum", accum.GoName)
	require.Equal(t, model.Source{File: specFile, Line: 14}, accum.Pos)
	require.Equal(t, "p.Accum", accum.Entity.ID)
	require.Equal(t, model.KindType, accum.Entity.Kind)
	require.True(t, accum.Entity.Documented)
	require.Equal(t, "Refers to the type of another package.", accum.Entity.Summary)
	require.Equal(t, "github.com/dcaiafa/bag3l/internal/vm", spec.Types[2].GoPkg)
	require.Equal(t, "p.ErrorType", spec.Types[2].Entity.ID)
	require.Equal(t, "", spec.Types[0].GoPkg)
	require.Same(t, time, spec.Types[0].Entity)
}

func TestLoadSpecTags(t *testing.T) {
	spec := specLoad(t, `package "p"

// Reads a file.
//
// @error error.NotFound when the file does not exist.
// @error error.IO when it cannot be read: see [p.g].
// @see p.g, topic:errors#faults
// @keywords load, slurp
// @deprecated use [p.g] instead.
func read_all(name Str) Str
`)
	e := specEntity(t, spec, "p.read_all")
	require.Len(t, e.Errors, 2)
	require.Equal(t, "error.NotFound", e.Errors[0].Type)
	require.Equal(t, "when the file does not exist.", model.PlainText(e.Errors[0].Doc))
	require.Equal(t, "error.IO", e.Errors[1].Type)
	require.Equal(t, &model.Inline{T: "ref", ID: "p.g", Pos: model.Source{File: specFile, Line: 6}}, e.Errors[1].Doc[1])
	require.Equal(t, []string{"p.g", "topic:errors#faults"}, e.See)
	require.Equal(t, []string{"load", "slurp"}, e.Keywords)
	require.Equal(t, "use p.g instead.", model.PlainText(e.Deprecated))
}

func TestLoadSpecErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		line int
		msg  string
	}{
		{"syntax_error", "package \"p\"\n\nfunc f() ?\n", 3, "Unexpected"},
		{"param_on_a_const", "package \"p\"\n\n// A constant.\n//\n// @param x nope\nconst C Int = \"1\"\n", 5, "@param cannot be used on a constant"},
		{"error_on_a_type", "package \"p\"\n\n// A type.\n//\n// @error error.IO nope\ntype T T\n", 5, "@error cannot be used on a type"},
		{"error_on_a_field", "package \"p\"\n\nstruct S {\n  // A field.\n  //\n  // @error error.IO nope\n  a Int\n}\n", 6, "@error cannot be used on a struct field"},
		{"typename_on_a_func", "package \"p\"\n\n// A function.\n//\n// @typename f\nfunc f()\n", 5, "@typename cannot be used on a function"},
		{"typename_on_a_struct", "package \"p\"\n\n// A struct.\n//\n// @typename S\nstruct S {\n  a Int\n}\n", 5, "@typename cannot be used on a struct"},
		{"param_on_a_package", "// Works.\n//\n// @param x nope\npackage \"p\"\n", 3, "@param cannot be used on a package"},
		{"see_on_a_note", "package \"p\"\n\n// Doc.\nfunc f(a Int)\n\n// Note.\n//\n// @see p.f\nfunc f(a Str)\n", 8, "@see cannot be used on the note of an overload"},
		{"error_on_a_note", "package \"p\"\n\n// Doc.\nfunc f(a Int)\n\n// Note.\n//\n// @error error.IO nope\nfunc f(a Str)\n", 8, "@error cannot be used on the note of an overload"},
		{"param_given_twice", "package \"p\"\n\n// Doc.\n//\n// @param a one.\n// @param a two.\nfunc f(a Int)\n", 6, "@param a is given twice"},
		{"deprecated_given_twice", "package \"p\"\n\n// Doc.\n//\n// @deprecated old.\n// @deprecated older.\nfunc f()\n", 6, "@deprecated is given twice"},
		{"typename_given_twice", "package \"p\"\n\n// Doc.\n//\n// @typename t\n// @typename u\ntype T T\n", 6, "@typename is given twice"},
		{"default_given_twice", "package \"p\"\n\n// Doc.\n//\n// @default a one\n// @default a two\nfunc f(a Int = \"1.5\")\n", 6, "@default a is given twice"},
		{"param_names_no_parameter", "package \"p\"\n\n// Doc.\n//\n// @param z nope\nfunc f(a Int)\nfunc f(a Str)\n", 5, "no overload has a parameter z"},
		// A note's @param is for its overload only, though another has the parameter.
		{"note_param_names_no_parameter", "package \"p\"\n\n// Doc.\nfunc f(a Int)\n\n// Note.\n//\n// @param a nope\nfunc f(b Str)\n", 8, "f(b Str) has no parameter a"},
		{"default_not_derived", "package \"p\"\n\n// Doc.\nfunc f(a Int = \"1.5\")\n", 4, "cannot be derived"},
		{"default_of_a_derived_default", "package \"p\"\n\n// Doc.\n//\n// @default a nope\nfunc f(a Int = \"-1\")\n", 5, "no overload has a parameter a with a default that cannot be derived"},
		{"default_of_no_default", "package \"p\"\n\n// Doc.\n//\n// @default a nope\nfunc f(a Int)\n", 5, "no overload has a parameter a with a default that cannot be derived"},
		{"default_of_no_parameter", "package \"p\"\n\n// Doc.\n//\n// @default b nope\nfunc f(a Int)\n", 5, "no overload has a parameter b"},
		{"note_default_of_a_derived_default", "package \"p\"\n\n// Doc.\nfunc f(a Int)\n\n// Note.\n//\n// @default a nope\nfunc f(a Int = \"-1\")\n", 8, "the default of a is derived from the spec (-1)"},
		{"note_default_of_no_default", "package \"p\"\n\n// Doc.\nfunc f(a Int)\n\n// Note.\n//\n// @default a nope\nfunc f(a Str)\n", 8, "parameter a has no default"},
		{"note_default_of_no_parameter", "package \"p\"\n\n// Doc.\nfunc f(a Int)\n\n// Note.\n//\n// @default b nope\nfunc f(a Str)\n", 8, "has no parameter b"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			specRequireDiag(t, tc.src, tc.line, tc.msg)
		})
	}

	// A spec that does not parse gives a Spec with a package and nothing else.
	spec, _ := doc.LoadSpec(specFile, "p", []byte("package \"p\"\n\nfunc f() ?\n"))
	require.Equal(t, "p", spec.Package.ID)
	require.Empty(t, spec.Entities)
	require.Empty(t, spec.Types)
}

// FuzzLoadSpec checks that LoadSpec returns, whatever the spec: the tags are
// parsed by hand, and docgen must report a malformed comment, not crash on it.
func FuzzLoadSpec(f *testing.F) {
	for _, seed := range []string{
		specFunctionsSrc, specDeclsSrc, specParamsSrc, specDefaultTagSrc,
		commentSrc("Returns x.\n\n```b3\n@see not_a_tag\n```\n\n@see a,\n  b\n@bogus"),
		commentSrc("@param a"),
		commentSrc("Returns x.\n\n- ```b3\n  print(1)\n  ```\n\n@see Str\n @param a\n"),
		commentSrc(" Returns x.\n\n  @param a the a.\n- ```b3\n  @see x"),
		"// Works.\n//\n// @see a\n// @keywords k\n// @deprecated old.\n// @param x y\npackage \"p\"\n",
		"package \"p\"\n\n// A doc.\n//\n// @default a nope\nfunc f(a Int = \"1.5\") // trailing\n",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, src string) {
		doc.LoadSpec(specFile, "p", []byte(src))
	})
}
