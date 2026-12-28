package doc_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// The fixtures are the repositories of testdata/build. ok has no problem and
// exercises the rules of Build that give a model; errors has one case of each
// problem that Build reports.

func buildFixture(name string) string {
	return filepath.Join("testdata", "build", name)
}

// buildErrorsOf returns the errors of diags. Build also reports the warnings of
// lint.go, which the tests of the other rules leave out: lint_test.go has theirs.
func buildErrorsOf(diags []doc.Diag) []doc.Diag {
	var errs []doc.Diag
	for _, d := range diags {
		if d.Severity == doc.Error {
			errs = append(errs, d)
		}
	}
	return errs
}

// buildWarningsOf returns the warnings of diags.
func buildWarningsOf(diags []doc.Diag) []doc.Diag {
	var warnings []doc.Diag
	for _, d := range diags {
		if d.Severity == doc.Warning {
			warnings = append(warnings, d)
		}
	}
	return warnings
}

// buildOK builds the fixture ok, which must have no error.
func buildOK(t *testing.T) *model.Docs {
	t.Helper()
	d, diags := doc.Build(buildFixture("ok"))
	require.Empty(t, buildDiagStrings(buildErrorsOf(diags)))
	require.NotNil(t, d)
	return d
}

func buildEntity(t *testing.T, d *model.Docs, id string) *model.Entity {
	t.Helper()
	for _, e := range d.Entities {
		if e.ID == id {
			return e
		}
	}
	require.Failf(t, "entity not found", "%s", id)
	return nil
}

func buildPackage(t *testing.T, d *model.Docs, id string) *model.Package {
	t.Helper()
	for _, p := range d.Packages {
		if p.ID == id {
			return p
		}
	}
	require.Failf(t, "package not found", "%s", id)
	return nil
}

func buildTopic(t *testing.T, d *model.Docs, id string) *model.Topic {
	t.Helper()
	for _, topic := range d.Topics {
		if topic.ID == id {
			return topic
		}
	}
	require.Failf(t, "topic not found", "%s", id)
	return nil
}

func buildDiagStrings(diags []doc.Diag) []string {
	out := make([]string, len(diags))
	for i, d := range diags {
		out[i] = d.String()
	}
	return out
}

// buildTypeText returns a type of a signature as it reads: "...Iter?".
func buildTypeText(r *model.TypeRef, variadic bool) string {
	s := r.Type
	if r.Nullable {
		s += "?"
	}
	if variadic {
		s = "..." + s
	}
	return s
}

// buildOverloadTypes returns the types of an overload, as Build resolved them:
// "acc accum.Accum -> accum.Accum".
func buildOverloadTypes(o *model.Overload) string {
	var params, returns []string
	for _, p := range o.Params {
		params = append(params, p.Name+" "+buildTypeText(p.Type, p.Variadic))
	}
	for _, r := range o.Returns {
		returns = append(returns, buildTypeText(r, o.VariadicReturn))
	}
	return strings.TrimSpace(strings.Join(params, ", ") + " -> " + strings.Join(returns, ", "))
}

func TestBuildPackages(t *testing.T) {
	d := buildOK(t)
	require.Equal(t, model.Schema, d.Schema)

	var ids []string
	members := make(map[string][]string)
	for _, p := range d.Packages {
		ids = append(ids, p.ID)
		members[p.ID] = p.Members
	}

	// The id of a package is its path under lib/, and lib/intrinsic is not a
	// package.
	require.Equal(t, []string{"accum", "bare", "buf", "encoding/json", "error", "file", "global", "list", "str"}, ids)
	require.Equal(t, model.Source{File: "lib/encoding/json/json.stubgen", Line: 2}, buildPackage(t, d, "encoding/json").Source)

	// Members are sorted, and a struct lists its fields itself.
	require.Equal(t, []string{"encoding/json.decode"}, members["encoding/json"])
	require.Equal(t, []string{"file.File", "file.OpenOptions", "file.open", "file.read_all", "file.stat"}, members["file"])
	// The types that a package owns are its members, the ones that refer to
	// another package's are not.
	require.Equal(t, []string{"error.ErrorType", "error.IO", "error.NotFound", "error.new"}, members["error"])
	// A constructor is not a member: its type is.
	require.Equal(t, []string{"buf.Buffer"}, members["buf"])
	require.Equal(t, []string{"list.Cursor", "list.sort"}, members["list"])
	// Neither are the constants of the types of the language, nor their
	// constructors.
	require.Equal(t, []string{
		"global.Iterator", "global.PrintTableOptions", "global.Str", "global.advance", "global.avg", "global.flush",
		"global.format_options", "global.list", "global.next", "global.print", "global.print_table", "global.raise",
		"global.type",
	}, members["global"])
}

func TestBuildTypeOwners(t *testing.T) {
	d := buildOK(t)

	// The entities, sorted by id, tell who owns each type:
	//   - accum.Accum: global re-declares it (its Go type is in lib/accum), and
	//     is not an owner.
	//   - error.ErrorType and list.Cursor: a Go type outside lib that global
	//     declares too; the package that is not global owns it, whether it comes
	//     before global (error) or after it (list).
	//   - global.Iterator: only global declares it, since lib/intrinsic is not a
	//     package.
	//   - file.File: the Go type of file is fileHandle, and global.F refers to it
	//     by that Go type. The owner is found by the Go type, not by the name:
	//     File is not F, and not fileHandle.
	//   - buf.Buffer: its constructor is no entity.
	//   - Int, List, Str, Type and nil: the pages of docs/types, which are for
	//     builtin value types. Int, List and Type are types of the language, so
	//     the constants of global and their constructors are no entities. Str
	//     has no constant, so global.Str is an ordinary function.
	var ids []string
	for _, e := range d.Entities {
		ids = append(ids, e.ID)
	}
	require.Equal(t, []string{
		"Int", "List", "Str", "Type",
		"accum.Accum", "accum.add", "accum.new",
		"bare.ping",
		"buf.Buffer",
		"encoding/json.decode",
		"error.ErrorType", "error.IO", "error.NotFound", "error.new",
		"file.File", "file.OpenOptions", "file.OpenOptions.read", "file.OpenOptions.write",
		"file.open", "file.read_all", "file.stat",
		"global.Iterator", "global.PrintTableOptions", "global.PrintTableOptions.alignright", "global.Str",
		"global.advance", "global.avg", "global.flush", "global.format_options", "global.list", "global.next",
		"global.print", "global.print_table", "global.raise", "global.type",
		"list.Cursor", "list.sort",
		"nil",
		"str.replace", "str.to_upper",
	}, ids)

	// The doc comment of the declaration of an owner is the entity's.
	e := buildEntity(t, d, "error.ErrorType")
	require.Equal(t, model.KindType, e.Kind)
	require.True(t, e.Documented)
	require.Equal(t, "Is the type of the errors that a program catches.", e.Summary)
	require.Equal(t, "File", buildEntity(t, d, "file.File").TypeName)
}

func TestBuildTypeIDs(t *testing.T) {
	d := buildOK(t)

	cases := []struct {
		id        string
		overloads []string
	}{
		// A type that refers to another package's, and a variadic.
		{"global.avg", []string{"acc accum.Accum -> accum.Accum", "n Int, rest ...Any -> Any"}},
		// A type that global owns, and a variadic return.
		{"global.next", []string{"iter global.Iterator -> ...Any"}},
		// A Go type outside lib that global declares and another package owns.
		{"global.raise", []string{"t error.ErrorType ->"}},
		{"global.advance", []string{"c list.Cursor ->"}},
		// A type that refers to another package's by its Go type, with a name
		// (F) that is neither the owner's (File) nor the Go type's (fileHandle).
		{"global.flush", []string{"f file.File ->"}},
		// A struct; a nullable; a builtin type stays as it is.
		{"file.open", []string{"name Str, opt file.OpenOptions -> file.File"}},
		{"error.new", []string{"description Str, parent error.ErrorType? -> error.ErrorType"}},
		{"global.list", []string{"iter Iter? -> List"}},
		// The constructors of a type of a package and of types of the language,
		// whose names are those of the spec that declares them.
		{"buf.Buffer", []string{"init Str -> buf.Buffer", "r Reader -> buf.Buffer"}},
		{"Int", []string{"v Any -> Int"}},
		{"List", []string{"iter global.Iterator -> List"}},
		{"global.type", []string{"v Any? -> Type"}},
		{"str.replace", []string{
			"s Str, old Str, rep Str, n Int -> Str",
			"s Str, old Regex, rep Str -> Str",
			"s Str, old Regex, rep Callable -> Str",
		}},
	}
	for _, tc := range cases {
		var got []string
		for _, o := range buildEntity(t, d, tc.id).Overloads {
			got = append(got, buildOverloadTypes(o))
		}
		require.Equal(t, tc.overloads, got, tc.id)
	}

	// The signature keeps the names as the spec writes them.
	avg := buildEntity(t, d, "global.avg")
	require.Equal(t, "avg(acc Accum) Accum", avg.Overloads[0].Signature)
	require.Equal(t, "new(description Str, parent ErrorType?) ErrorType", buildEntity(t, d, "error.new").Overloads[0].Signature)

	// The type of a constant and of a field.
	require.Equal(t, &model.TypeRef{Type: "error.ErrorType"}, buildEntity(t, d, "error.NotFound").Type)
	require.Equal(t, &model.TypeRef{Type: "Bool"}, buildEntity(t, d, "file.OpenOptions.read").Type)
}

func TestBuildTakenBy(t *testing.T) {
	d := buildOK(t)

	cases := []struct {
		id    string
		taken []string
	}{
		// A type, listed once for a function that has two overloads that take it,
		// and for a function of a package that refers to it by another name.
		{"file.File", []string{"file.read_all", "file.stat", "global.flush"}},
		// A type that is the first parameter of a function that global
		// declares, and one that it owns.
		{"accum.Accum", []string{"accum.add", "global.avg"}},
		{"error.ErrorType", []string{"global.raise"}},
		{"list.Cursor", []string{"global.advance"}},
		{"global.Iterator", []string{"global.next"}},
		// A struct. file.open takes its options second.
		{"global.PrintTableOptions", []string{"global.format_options"}},
		{"file.OpenOptions", nil},
		// A constructor takes these too, and is not listed: List takes an
		// Iterator above, and buf.Buffer a Str below.
		{"Int", []string{"global.avg"}},
		// A builtin type with a page. file.read_all takes a Str with its second
		// overload.
		{"Str", []string{"encoding/json.decode", "error.new", "file.open", "file.read_all", "str.replace", "str.to_upper"}},
	}
	for _, tc := range cases {
		require.Equal(t, tc.taken, buildEntity(t, d, tc.id).TakenBy, tc.id)
	}
}

// buildRefs returns the ids of the links of the prose of d, which Build has
// resolved, by what holds the prose and where.
func buildRefs(d *model.Docs) map[string][]string {
	refs := make(map[string][]string)
	var inlines func(key string, is []*model.Inline)
	inlines = func(key string, is []*model.Inline) {
		for _, in := range is {
			if in.T == "ref" {
				refs[key] = append(refs[key], in.ID)
			}
			inlines(key, in.C)
		}
	}
	var blocks func(key string, bs []*model.Block)
	blocks = func(key string, bs []*model.Block) {
		for _, b := range bs {
			inlines(key, b.C)
			for _, cell := range b.Head {
				inlines(key, cell)
			}
			for _, row := range b.Rows {
				for _, cell := range row {
					inlines(key, cell)
				}
			}
			for _, item := range b.Items {
				blocks(key, item)
			}
		}
	}
	for _, p := range d.Packages {
		blocks("package "+p.ID+" doc", p.Doc)
		inlines("package "+p.ID+" deprecated", p.Deprecated)
	}
	for _, e := range d.Entities {
		blocks("entity "+e.ID+" doc", e.Doc)
		inlines("entity "+e.ID+" deprecated", e.Deprecated)
		for i, o := range e.Overloads {
			inlines(fmt.Sprintf("entity %s overload %d return", e.ID, i), o.Return)
			blocks(fmt.Sprintf("entity %s overload %d note", e.ID, i), o.Note)
			for _, p := range o.Params {
				inlines(fmt.Sprintf("entity %s overload %d param %s", e.ID, i, p.Name), p.Doc)
			}
		}
		for i, x := range e.Errors {
			inlines(fmt.Sprintf("entity %s error %d", e.ID, i), x.Doc)
		}
	}
	for _, topic := range d.Topics {
		blocks("topic "+topic.ID+" doc", topic.Doc)
	}
	return refs
}

func TestBuildResolvesLinks(t *testing.T) {
	d := buildOK(t)

	// Each form of a link, in the order of the topic that has them: an id, a
	// package, a package with a slash, a field, a builtin type, a member of
	// global without and with "global.", the package list and the function
	// global.list, a topic with and without "topic:", and a heading of a topic
	// with and without it; then a link with a text, two topics by their ids, and
	// the ones of a table.
	//
	// The order in which a name is tried matters where it is of several things.
	// The fixture has a topic print, as the builtin print is, and a topic str, as
	// the package str is: the id as it is comes first (so [str] is the package,
	// and [list] is too, though a function global.list has its name), then a
	// member of global ([print] is the builtin), then a topic, which a link
	// reaches with "topic:" ([topic:print], [topic:str]).
	refs := buildRefs(d)
	require.Equal(t, []string{
		"str.to_upper", "str", "encoding/json", "file.OpenOptions.read", "Str",
		"global.print", "global.print", "list", "global.list",
		"topic:basics", "topic:basics", "topic:errors#faults", "topic:errors#faults",
		"str.to_upper", "topic:print", "topic:str",
		"str", "global.print",
	}, refs["topic topic:errors doc"])
	delete(refs, "topic topic:errors doc")

	errors := buildTopic(t, d, "topic:errors")
	ref := errors.Doc[1].Items[13][0].C[0] // The last item of the list.
	require.Equal(t, "ref", ref.T)
	require.Equal(t, "str.to_upper", ref.ID)
	require.Equal(t, "with text", model.PlainText(ref.C))

	// Every other place that has prose: the doc of a package, an entity, a
	// builtin type and a topic, a note, a deprecation, a return, a parameter
	// and an error. Each of the links is written in a form that has to be
	// resolved. A function-level @param and @return are resolved for each
	// overload that has them.
	require.Equal(t, map[string][]string{
		"entity buf.Buffer overload 0 param init":    {"topic:basics"},
		"entity buf.Buffer overload 1 note":          {"global.print"},
		"package list deprecated":                    {"global.print"},
		"package str doc":                            {"topic:errors"},
		"entity Str doc":                             {"str", "global.print"},
		"entity file.read_all overload 0 return":     {"global.print"},
		"entity file.read_all overload 1 return":     {"global.print"},
		"entity file.read_all overload 1 param name": {"topic:basics"},
		"entity file.read_all error 0":               {"topic:errors#faults"},
		"entity file.stat deprecated":                {"global.print"},
		"entity str.replace overload 2 note":         {"global.print"},
		"entity str.to_upper doc":                    {"global.print"},
		"topic topic:basics doc":                     {"global.print"},
		"topic topic:files doc":                      {"file"},
	}, refs)
}

func TestBuildResolvesIDs(t *testing.T) {
	d := buildOK(t)

	// @see, with an id, a field and a heading of a topic without "topic:".
	read := buildEntity(t, d, "file.read_all")
	require.Equal(t, []string{"file.OpenOptions.read", "topic:errors#faults"}, read.See)
	require.Equal(t, []string{"Str", "str.replace"}, buildEntity(t, d, "str.to_upper").See)
	// The related key of a page of a builtin type.
	require.Equal(t, []string{"str"}, buildEntity(t, d, "Str").See)
	// @error.
	require.Len(t, read.Errors, 1)
	require.Equal(t, "error.NotFound", read.Errors[0].Type)
	// The types of the constants that an @error names: the two that an error
	// type has.
	require.Equal(t, "Type", buildEntity(t, d, "error.IO").Type.Type)
	require.Equal(t, "error.ErrorType", buildEntity(t, d, "error.NotFound").Type.Type)
	// The @see of a package.
	require.Equal(t, []string{"global.list", "topic:basics"}, buildPackage(t, d, "list").See)
	// The related key of a topic, where print is the builtin though a topic has
	// that name.
	require.Equal(t, []string{"error", "error.NotFound", "global.print", "topic:basics"}, buildTopic(t, d, "topic:errors").Related)
}

func TestBuildTopicOrder(t *testing.T) {
	d := buildOK(t)

	// By section (language comes before library, though its order is greater),
	// then order, then title (not id: alpha is titled Zeta, so it follows errors).
	var ids []string
	for _, topic := range d.Topics {
		ids = append(ids, topic.ID)
	}
	require.Equal(t, []string{"topic:basics", "topic:errors", "topic:alpha", "topic:str", "topic:print", "topic:files"}, ids)
}

func TestBuildExamples(t *testing.T) {
	d := buildOK(t)

	// In the order of the model: the packages, then the entities, then the
	// topics. The code blocks of an entity are the ones of its doc, then the ones
	// of the notes of its overloads, which for a type are those of its
	// constructor. One in a list item (the topic files) is
	// found too, and a block that is not b3 (the sh block of the topic basics) is
	// not an example.
	output, topicOutput := "A", "1"
	require.Equal(t, []doc.Example{
		{Where: "str", Pos: model.Source{File: "lib/str/str.stubgen", Line: 5},
			Code: "import \"str\"\n\nprint(str.to_upper(\"a\"))", Output: &output},
		{Where: "Int", Pos: model.Source{File: "lib/global/global.stubgen", Line: 31}, Code: `print(Int("4"))`},
		{Where: "Str", Pos: model.Source{File: "docs/types/Str.md", Line: 10}, Code: `print("a")`},
		{Where: "buf.Buffer", Pos: model.Source{File: "lib/buf/buf.stubgen", Line: 9},
			Code: "import \"buf\"\n\nprint(buf.Buffer(\"a\"))"},
		{Where: "str.replace", Pos: model.Source{File: "lib/str/str.stubgen", Line: 24}, Code: "print(1)"},
		{Where: "str.replace", Pos: model.Source{File: "lib/str/str.stubgen", Line: 34}, Code: "print(2)"},
		{Where: "topic:errors", Pos: model.Source{File: "docs/topics/errors.md", Line: 38}, Code: "print(1)", Output: &topicOutput},
		{Where: "topic:files", Pos: model.Source{File: "docs/topics/files.md", Line: 11}, Code: "print(3)"},
	}, doc.Examples(d))
}

const (
	buildNoSuch       = "no package, entity or topic has that id"
	buildStray        = "a Markdown file of docs/ must be in docs/topics/ (a topic) or in docs/types/ (a builtin type)"
	buildUnknownType  = ": it is not a builtin type, and the spec declares no type or struct of that name"
	buildNotErrorType = "it must be a constant of the error package whose type is Type or error.ErrorType"
	buildNotPageType  = "File is not a builtin value type, and docs/types has pages for those only: " +
		"Any, Bool, Callable, Float, Func, Int, Iter, Iterable, List, Map, Nil, Reader, Regex, Str, Type, Writer, nil"
)

func TestBuildErrors(t *testing.T) {
	d, diags := doc.Build(buildFixture("errors"))
	require.True(t, doc.HasErrors(diags))

	// Sorted by file and then by line. One of each:
	//   - a Markdown file that is not in docs/topics or docs/types, directly in
	//     docs or deeper in docs/topics;
	//   - a topic whose front matter has no id (from LoadTopic);
	//   - a related that resolves to nothing; two topics with one id; two topics
	//     that claim one keyword;
	//   - a page of docs/types for a type that is not a builtin value type (File);
	//   - a type that refers to a package that is not one, to a type that the
	//     package does not own, and with a doc comment; two packages other than
	//     global that declare one Go type; a doc comment on the declaration of
	//     global of a Go type that another package owns;
	//   - an unknown type in a signature (not again in the use of the types that
	//     are wrong);
	//   - a type and a constant of one spec with one id, which is told at the one
	//     declared later, also when the type is the one that Build adds to the
	//     entities of the spec (a Go type outside lib); two specs in one
	//     directory, so two packages with one id;
	//   - a link, a @see and an @error that resolve to nothing, a link with an
	//     anchor to something that is not a topic, and to a topic that has no
	//     such heading, a @deprecated of a package; and an @error that is not a
	//     constant of the error package that is of the type error.ErrorType: a
	//     function, a constant of another type, and a constant of that type that
	//     is of another package;
	//   - in a constructor: a tag that a note does not have, a @param that names
	//     no parameter, a default that cannot be derived, an unknown type, and an
	//     @error that resolves to nothing, each at the line of the overload; and
	//     a function with the name of a struct, which is no constructor;
	//   - in global: a doc comment on the constant of a type of the language, and
	//     such a constant with no page. A link to the latter is not one more
	//     error.
	require.Equal(t, []string{
		"docs/stray.md:1: error: " + buildStray,
		`docs/topics/noid.md:1: error: the key "id" is required and must not be empty`,
		"docs/topics/one.md:1: error: related nosuch does not resolve: " + buildNoSuch,
		"docs/topics/sub/deep.md:1: error: " + buildStray,
		`docs/topics/three.md:1: error: the keyword "try" is also claimed by docs/topics/one.md`,
		`docs/topics/two.md:1: error: the topic id "topic:one" is also the id of docs/topics/one.md`,
		`docs/topics/two.md:2: error: the id "one" must be the name of the file, "two"`,
		`docs/topics/typo.md:6: error: unknown key "keyword": the keys of a topic are id, title, summary, section, order, keywords and related`,
		"docs/types/File.md:1: error: " + buildNotPageType,
		"lib/a/a.stubgen:4: error: the type Gone refers to the Go type nosuch.Gone, but nosuch is not a package of lib/",
		"lib/a/a.stubgen:5: error: the type Missing refers to the Go type b.Missing, but the package b declares no type whose Go type is its own Missing",
		"lib/a/a.stubgen:8: error: the type Own is documented where it is owned, in b.Own: remove this doc comment",
		"lib/a/a.stubgen:10: error: unknown type Foo in the parameter x of f(x Foo, y Gone) Bar" + buildUnknownType,
		"lib/a/a.stubgen:10: error: unknown type Bar in the returns of f(x Foo, y Gone) Bar" + buildUnknownType,
		"lib/a/a.stubgen:13: error: a.X is also the id of the type declared at lib/a/a.stubgen:12",
		"lib/a/a.stubgen:16: error: a.Widget is also the id of the type declared at lib/a/a.stubgen:15",
		"lib/b/b.stubgen:3: error: the Go type vm.Thing is also declared by the package a, which owns it: only global may declare a Go type that another package owns",
		"lib/c/c.stubgen:4: error: the link [nosuch.other] does not resolve: " + buildNoSuch,
		"lib/c/c.stubgen:5: error: @see nosuch.thing does not resolve: " + buildNoSuch,
		"lib/c/c.stubgen:9: error: the link [nosuch] does not resolve: " + buildNoSuch,
		"lib/c/c.stubgen:9: error: the link [c.f#x] does not resolve: only a topic has headings to link to, and c.f is not a topic",
		`lib/c/c.stubgen:9: error: the link [topic:one#nope] does not resolve: the topic topic:one has no heading with the anchor "nope"`,
		`lib/c/c.stubgen:9: error: the link [one#nope] does not resolve: the topic topic:one has no heading with the anchor "nope"`,
		"lib/c/c.stubgen:11: error: the link [nowhere] does not resolve: " + buildNoSuch,
		"lib/c/c.stubgen:16: error: @see c.g does not resolve: " + buildNoSuch,
		"lib/c/c.stubgen:16: error: @error c.f is not an error type: " + buildNotErrorType,
		"lib/c/c.stubgen:16: error: @error error.Plain is not an error type: " + buildNotErrorType,
		"lib/c/c.stubgen:16: error: @error nosuch.Err does not resolve: " + buildNoSuch,
		"lib/c/c.stubgen:22: error: @error global.Oops is not an error type: " + buildNotErrorType,
		"lib/c/more.stubgen:1: error: the package c is also declared in lib/c/c.stubgen",
		"lib/d/d.stubgen:9: error: @see cannot be used on the note of a constructor",
		"lib/d/d.stubgen:10: error: @param y: T(x Str) T has no parameter y",
		"lib/d/d.stubgen:12: error: the default of parameter x of T(x Str) T cannot be derived from the spec: document it with @default x TEXT",
		"lib/d/d.stubgen:12: error: @error error.Plain is not an error type: " + buildNotErrorType,
		"lib/d/d.stubgen:14: error: @keywords cannot be used on the note of a constructor",
		"lib/d/d.stubgen:15: error: @deprecated cannot be used on the note of a constructor",
		"lib/d/d.stubgen:17: error: unknown type Foo in the parameter x of T(x Foo) T" + buildUnknownType,
		"lib/d/d.stubgen:17: error: @error nosuch.Err does not resolve: " + buildNoSuch,
		"lib/d/d.stubgen:24: error: d.S is also the id of the struct declared at lib/d/d.stubgen:20",
		"lib/global/global.stubgen:4: error: the type Widget is documented where it is owned, in a.Widget: remove this doc comment",
		"lib/global/global.stubgen:11: error: the type Int is documented in docs/types/Int.md",
		"lib/global/global.stubgen:14: error: unknown type Foo in the parameter v of Int(v Foo) Int" + buildUnknownType,
		"lib/global/global.stubgen:14: error: @error nosuch.Int does not resolve: " + buildNoSuch,
		"lib/global/global.stubgen:16: error: the type Str has no page: write docs/types/Str.md",
	}, buildDiagStrings(diags))

	// The list above is every diagnostic: with an error there is no warning,
	// though the fixture has plenty of what is not documented.
	require.Empty(t, buildDiagStrings(buildWarningsOf(diags)))

	// A topic with a mistake in its front matter is still in the model, so
	// that the link to it (typo, in c.stubgen) is not one more error. So is one
	// whose front matter gives no id: it has the name of its file.
	var files []string
	for _, topic := range d.Topics {
		files = append(files, topic.Source.File)
	}
	require.Equal(t, []string{
		"docs/topics/noid.md", "docs/topics/one.md", "docs/topics/three.md", "docs/topics/two.md", "docs/topics/typo.md",
	}, files)
}

func TestBuildReportsAParamOfOverloadsOnce(t *testing.T) {
	// c.f has two overloads with a parameter x, and the @param of its doc has a
	// link that resolves to nothing. The text of the tag is cloned for each
	// overload, but the mistake is one.
	_, diags := doc.Build(buildFixture("errors"))
	var got []string
	for _, d := range diags {
		if strings.Contains(d.Msg, "[nowhere]") {
			got = append(got, d.String())
		}
	}
	require.Equal(t, []string{"lib/c/c.stubgen:11: error: the link [nowhere] does not resolve: " + buildNoSuch}, got)
}

// buildRequireNoNull requires that v, a decoded JSON value, has no null.
func buildRequireNoNull(t *testing.T, path string, v any) {
	t.Helper()
	switch v := v.(type) {
	case nil:
		require.Failf(t, "null in the JSON", "at %s", path)
	case []any:
		for i, e := range v {
			buildRequireNoNull(t, fmt.Sprintf("%s[%d]", path, i), e)
		}
	case map[string]any:
		for k, e := range v {
			buildRequireNoNull(t, path+"."+k, e)
		}
	}
}

// buildRequireJSONHasNoNull encodes d as JSON and requires that it has no null.
// The text "null" itself would not do: the JSON has the key "nullable".
func buildRequireJSONHasNoNull(t *testing.T, d *model.Docs) {
	t.Helper()
	data, err := json.Marshal(d)
	require.NoError(t, err)
	var v any
	require.NoError(t, json.Unmarshal(data, &v))
	buildRequireNoNull(t, "$", v)
}

func TestBuildJSONHasNoNull(t *testing.T) {
	d := buildOK(t)

	// The fixture has what is likely to leave a list nil: a package with no doc,
	// a function with no parameter and no return, and a topic with no related.
	require.False(t, buildPackage(t, d, "bare").Documented)
	require.Empty(t, buildEntity(t, d, "bare.ping").Overloads[0].Params)
	require.Empty(t, buildEntity(t, d, "bare.ping").Overloads[0].Returns)
	require.Empty(t, buildTopic(t, d, "topic:basics").Related)

	buildRequireJSONHasNoNull(t, d)
}

func TestBuildIsDeterministic(t *testing.T) {
	// Ranging over a map is the risk: go does not repeat the order of one, so
	// the same build several times is likely to show it.
	for _, name := range []string{"ok", "errors"} {
		t.Run(name, func(t *testing.T) {
			first, firstDiags := doc.Build(buildFixture(name))
			want, err := json.Marshal(first)
			require.NoError(t, err)
			for range 10 {
				d, diags := doc.Build(buildFixture(name))
				got, err := json.Marshal(d)
				require.NoError(t, err)
				require.Equal(t, string(want), string(got))
				require.Equal(t, firstDiags, diags)
			}
		})
	}
}

func buildWrite(t *testing.T, root, file, content string) {
	t.Helper()
	name := filepath.Join(root, filepath.FromSlash(file))
	require.NoError(t, os.MkdirAll(filepath.Dir(name), 0o755))
	require.NoError(t, os.WriteFile(name, []byte(content), 0o644))
}

func TestBuildMissingDirectories(t *testing.T) {
	t.Run("lib", func(t *testing.T) {
		d, diags := doc.Build(t.TempDir())
		require.NotNil(t, d)
		require.Len(t, diags, 1)
		require.Equal(t, model.Source{File: "lib", Line: 1}, diags[0].Pos)
		require.Equal(t, doc.Error, diags[0].Severity)
	})

	// A repository without docs/ is fine, and its model has an empty list where
	// it has no topic, no entity and no member.
	t.Run("docs", func(t *testing.T) {
		root := t.TempDir()
		buildWrite(t, root, "lib/p/p.stubgen", "package \"p\"\n")
		d, diags := doc.Build(root)
		require.Empty(t, buildDiagStrings(buildErrorsOf(diags)))
		require.Equal(t, []*model.Topic{}, d.Topics)
		require.Equal(t, []*model.Entity{}, d.Entities)
		require.Equal(t, []string{}, buildPackage(t, d, "p").Members)
		buildRequireJSONHasNoNull(t, d)
	})
}
