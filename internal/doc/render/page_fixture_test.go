package render_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// The fixture of the tests of Page is a model that they build in Go, with an index
// over it, like the one of fixture_test.go: the functions whose pages the golden
// files show, and the things that those pages link to and list under SEE ALSO. Its
// ids are the canonical ones that docgen writes. The builders of fixture_test.go
// make its blocks and inlines.

// pageAt returns the inlines with the position that a tag of a source file gives
// them, at the line. Two tags that say the same thing differ by it only.
func pageAt(line int, inlines ...*model.Inline) []*model.Inline {
	for _, in := range inlines {
		in.Pos = model.Source{File: "lib/page/page.stubgen", Line: line}
	}
	return inlines
}

// pageParam returns a parameter of the type with the id, with the inlines for its
// doc.
func pageParam(name, typ string, doc ...*model.Inline) *model.Param {
	return &model.Param{Name: name, Type: &model.TypeRef{Type: typ}, Doc: doc}
}

// pageNullable makes the type of p nullable, and returns p.
func pageNullable(p *model.Param) *model.Param {
	p.Type.Nullable = true
	return p
}

// pageVariadic makes p variadic, and returns it.
func pageVariadic(p *model.Param) *model.Param {
	p.Variadic = true
	return p
}

// pageDerived gives p the default that docgen derives from the spec, which is in
// Bag3l text, and returns p.
func pageDerived(p *model.Param, text string) *model.Param {
	p.Default = &text
	return p
}

// pageProse gives p a default that its doc says in prose, and returns p.
func pageProse(p *model.Param, inlines ...*model.Inline) *model.Param {
	p.DefaultDoc = inlines
	return p
}

// pageOverload returns an overload with the params and the type of one return, none
// when ret is "". Its Signature is what no page may print: a page makes the
// signature from the params and the returns.
func pageOverload(ret string, params ...*model.Param) *model.Overload {
	o := &model.Overload{Signature: "not(printed)", Params: params, Returns: []*model.TypeRef{}}
	if ret != "" {
		o.Returns = append(o.Returns, &model.TypeRef{Type: ret})
	}
	return o
}

// pageReturns makes the returns of o the types with the ids, the first of them
// variadic when variadic is true, and returns o.
func pageReturns(o *model.Overload, variadic bool, types ...string) *model.Overload {
	o.Returns = nil
	for _, typ := range types {
		o.Returns = append(o.Returns, &model.TypeRef{Type: typ})
	}
	o.VariadicReturn = variadic
	return o
}

// pageReturnsNullable makes the first return of o nullable, and returns o.
func pageReturnsNullable(o *model.Overload) *model.Overload {
	o.Returns[0].Nullable = true
	return o
}

// pageEntity returns an entity of the kind, documented when it has a summary.
func pageEntity(id, kind, pkg, name, summary string) *model.Entity {
	return &model.Entity{ID: id, Kind: kind, Package: pkg, Name: name, Documented: summary != "", Summary: summary}
}

// pageFuncEntity returns the function pkg.name, with the overloads. The doc, the
// errors and the rest are for the caller to set.
func pageFuncEntity(pkg, name, summary string, overloads ...*model.Overload) *model.Entity {
	e := pageEntity(pkg+"."+name, model.KindFunc, pkg, name, summary)
	e.Overloads = overloads
	return e
}

// pageFixtureDocs returns the model of the tests of Page. Its builtin value types are
// those that its functions use, except List: the functions that use List have
// a type that the index does not have, as the model of a build may.
func pageFixtureDocs() *model.Docs {
	entities := []*model.Entity{
		pageEntity("Str", model.KindBuiltinType, "", "Str", "Holds text."),
		pageEntity("Int", model.KindBuiltinType, "", "Int", "Holds an integer."),
		pageEntity("Bool", model.KindBuiltinType, "", "Bool", "Holds true or false."),
		pageEntity("Any", model.KindBuiltinType, "", "Any", "Stands for any value."),
		pageEntity("Iter", model.KindBuiltinType, "", "Iter", "Stands for something that can be iterated over."),
		pageEntity("Map", model.KindBuiltinType, "", "Map", "Holds values by key."),
		pageEntity("Reader", model.KindBuiltinType, "", "Reader", "Reads bytes."),
		pageEntity("file.File", model.KindType, "file", "File", "Represents an open file."),
		pageEntity("time.Time", model.KindType, "time", "Time", "Holds a point in time, with nanosecond precision."),
		pageEntity("global.Iterator", model.KindType, "global", "Iterator",
			"Represents an iterator: a sequence of values that is produced one at a time."),
		pageEntity("encoding/json.EncodeOptions", model.KindStruct, "encoding/json", "EncodeOptions",
			"Holds the options of encoding/json.encode."),

		// What the pages list under SEE ALSO.
		pageFuncEntity("str", "to_lower", "Returns s with every letter mapped to its lower case."),
		pageFuncEntity("str", "to_title", "Returns s with every letter mapped to its title case."),
		pageFuncEntity("file", "open", "Opens an existing file for reading, or a file as the options say."),
		pageFuncEntity("file", "seek", "Moves the position of a file and returns the new position."),
		pageFuncEntity("global", "stream", "Returns a reader that gives the values of an iterator as lines of text."),
		pageFuncEntity("global", "log", "Writes its arguments to the standard error on one line."),
		pageFuncEntity("global", "probe", ""), // It has no doc yet: it has no summary to list.
		pageFuncEntity("encoding/json", "pretty", "Returns the JSON text of a value, indented with two spaces."),
		pageFuncEntity("encoding/json", "decode", "Parses JSON text into a value."),

		// The functions of the golden files.
		pageToUpper(),
		pageReadAll(),
		pageUpcase(),
		pageReverse(),
		pagePrint(),
		pageEncode(),
	}
	return &model.Docs{
		Schema: model.Schema,
		Packages: []*model.Package{
			{ID: "global", Summary: "Holds the builtins."},
			{ID: "str", Summary: "Works with strings."},
			{ID: "file", Summary: "Works with files."},
			{ID: "encoding/json", Summary: "Reads and writes JSON."},
			{ID: "time", Summary: "Works with time."},
		},
		Entities: entities,
		Topics: []*model.Topic{{
			ID:    "topic:errors",
			Title: "Errors, try and catch",
			Headings: []*model.Heading{
				{Anchor: "library-errors", Level: 2, Title: "Library errors"},
				{Anchor: "faults", Level: 2, Title: "Faults"},
			},
			Doc: []*model.Block{headingBlock(2, "Faults"), textBlock("A fault is no error that a program catches.")},
		}},
	}
}

// pageIndex returns the index of pageFixtureDocs, and the thing that has the id.
func pageIndex(t *testing.T, docs *model.Docs, id string) (*lookup.Index, lookup.Thing) {
	t.Helper()
	index := lookup.New(docs)
	thing, ok := index.Thing(id)
	require.True(t, ok, "the fixture has no %s", id)
	return index, thing
}

// pageLines returns the page of the thing with the id in docs, laid out at the
// width.
func pageLines(t *testing.T, docs *model.Docs, width int, id string) []render.Line {
	t.Helper()
	index, thing := pageIndex(t, docs, id)
	return render.New(render.Config{Index: index, Width: width}).Page(thing)
}

// pageToUpper is the function of section 1 of specs/doc_cli.md: one overload, a
// doc that is an example with its output, and two functions that it is related to.
func pageToUpper() *model.Entity {
	e := pageFuncEntity("str", "to_upper", "Returns s with every letter mapped to its upper case.",
		pageOverload("Str", pageParam("s", "Str")))
	e.Doc = []*model.Block{outputBlock("import \"str\"\n\nprint(str.to_upper(\"héllo\"))", "HÉLLO")}
	e.See = []string{"str.to_lower", "str.to_title"}
	return e
}

// pageReadAll is a function of three overloads, with what the page of a function
// has to place:
//
//   - name is only in the first, f only in the second and r only in the third: each
//     is listed under PARAMETERS, and the first overload has nothing of its own, so
//     OVERLOADS does not repeat it;
//   - encoding is in the first and the third, with the same doc and the same prose
//     for its default, from two tags (their Pos differs): it is listed once;
//   - max is in the second and the third, and the note of the third says it
//     otherwise: of two docs neither is shared, so each overload has its own under
//     OVERLOADS;
//   - every overload has the same return doc, from three tags: RETURNS.
//
// Its links are to a topic, in the doc, to a function in the doc of a parameter and
// to two in the note, and its see names a section and a function, so that SEE ALSO
// has them in the order of the page. Its max has a derived default, and its encoding
// a prose one.
func pageReadAll() *model.Entity {
	encoding := func(line int) *model.Param {
		return pageProse(pageParam("encoding", "Str", pageAt(line, textInline("the encoding of the text that is read."))...),
			pageAt(line, textInline("utf-8, or the encoding that the file declares"))...)
	}
	e := pageFuncEntity("file", "read_all", "Returns the whole content of a file, as a Str.",
		&model.Overload{
			Signature: "not(printed)",
			Params: []*model.Param{
				pageParam("name", "Str", textInline("the name of the file to read.")),
				encoding(11),
			},
			Returns: []*model.TypeRef{{Type: "Str"}},
			Return:  pageAt(11, textInline("the text that was read.")),
		},
		&model.Overload{
			Signature: "not(printed)",
			Params: []*model.Param{
				pageParam("f", "file.File",
					textInline("the open file to read, from where it is: "),
					refInline("file.seek", textInline("seek")), textInline(" moves it.")),
				pageDerived(pageParam("max", "Int", textInline("the most bytes to read. A negative max reads them all.")), "-1"),
			},
			Returns: []*model.TypeRef{{Type: "Str"}},
			Return:  pageAt(12, textInline("the text that was read.")),
		},
		&model.Overload{
			Signature: "not(printed)",
			Params: []*model.Param{
				pageParam("r", "Reader", textInline("the reader to read.")),
				pageDerived(pageParam("max", "Int", textInline("the most bytes to read from r, counting from where it is.")), "-1"),
				encoding(13),
			},
			Returns: []*model.TypeRef{{Type: "Str"}},
			Return:  pageAt(13, textInline("the text that was read.")),
			Note: []*model.Block{
				paraBlock(
					textInline("Reads from where the reader is, not from its start. The readers that "),
					refInline("global.stream", textInline("stream")),
					textInline(" and "), refInline("file.open", textInline("open")),
					textInline(" return are two, and a "), codeInline("Reader"), textInline(" that is closed is an error."),
				),
				outputBlock("import \"buf\"\nimport \"file\"\n\nvar r = buf.new(\"one\\ntwo\\nthree\\n\")\nprint(file.read_all(r, 7))", "one\ntwo"),
			},
		},
	)
	e.Doc = []*model.Block{
		paraBlock(
			textInline("Reads the file from where it is, which is its start unless it was moved, to its end, and takes what it holds as text. "+
				"How a failed read is raised and caught is told in "),
			refInline("topic:errors"), textInline("."),
		),
		paraBlock(
			textInline("The "), strongInline(textInline("whole")), textInline(" file is held in memory: "),
			emInline(textInline("read a large one in parts")), textInline("."),
		),
	}
	e.Errors = []*model.ErrorDoc{
		{Type: "error.NotFound", Doc: cellInlines(textInline("name is the name of a file that does not exist."))},
		{Type: "error.IO", Doc: cellInlines(textInline("the file cannot be read for any other reason: it is a directory, say, or the read fails."))},
	}
	e.See = []string{"topic:errors#library-errors", "file.open"}
	return e
}

// pageUpcase is a function that is deprecated: its text has a link and a code that
// the bold of DEPRECATED: goes through, and it is long enough to wrap. Its doc links
// to the function itself, which SEE ALSO does not list.
func pageUpcase() *model.Entity {
	e := pageFuncEntity("str", "upcase", "Returns s with every letter mapped to its upper case.",
		pageOverload("Str", pageParam("s", "Str")))
	e.Doc = []*model.Block{paraBlock(
		textInline("It is kept so that the programs that call "), refInline("str.upcase", textInline("upcase")),
		textInline(" go on working."),
	)}
	e.Deprecated = []*model.Inline{
		textInline("Use "), refInline("str.to_upper"),
		textInline(" instead: the functions that map the case of a Str have names that start with "),
		codeInline("to_"), textInline(", and this is the one that does not."),
	}
	e.See = []string{"str.to_upper"}
	return e
}

// pageReverse is a function that has no doc yet (documented is false): the page
// of its two overloads is their signatures. One of them takes a List, a type that
// the index does not have.
func pageReverse() *model.Entity {
	return pageFuncEntity("str", "reverse", "",
		pageOverload("Str", pageParam("s", "Str")),
		pageOverload("List", pageParam("l", "List")))
}

// pagePrint is a builtin of global: its signature has no package, and its doc has
// a list and an example. It has a variadic parameter and no return.
func pagePrint() *model.Entity {
	e := pageFuncEntity("global", "print", "Writes its arguments to the standard output on one line.",
		pageOverload("", pageVariadic(pageParam("args", "Any", textInline("the values to write.")))))
	e.Doc = []*model.Block{
		paraBlock(
			textInline("The arguments are separated by a space and followed by a line feed; without arguments it writes an empty line. A "),
			codeInline("Str"), textInline(" is written as it is, with no quotes. The other values are written as follows:"),
		),
		bulletList(
			itemBlocks(paraBlock(textInline("A number is written in its shortest form: "), codeInline("3.0"), textInline(" as "), codeInline("3"), textInline("."))),
			itemBlocks(paraBlock(codeInline("nil"), textInline(" is "), codeInline("<nil>"), textInline(", and a list is written between brackets."))),
		),
		outputBlock("print(\"total:\", 3.0, nil, [1, \"a\"])", "total: 3 <nil> [1 a]"),
	}
	e.Errors = []*model.ErrorDoc{{Type: "error.IO", Doc: cellInlines(textInline("writing to the standard output fails."))}}
	e.See = []string{"global.log", "global.probe"}
	return e
}

// pageEncode is a function of encoding/json that takes a struct of its own package,
// EncodeOptions, and a type of another, file.File. Its two overloads say v, opts
// and their docs alike, and say their returns apart: the returns are left to
// OVERLOADS.
func pageEncode() *model.Entity {
	opts := func(line int) *model.Param {
		return pageDerived(pageParam("opts", "encoding/json.EncodeOptions", pageAt(line,
			textInline("the options, a Map with the fields of "), refInline("encoding/json.EncodeOptions"),
			textInline(". Leave it out for compact JSON."))...), "nil")
	}
	value := func(line int) *model.Param {
		return pageParam("v", "Any", pageAt(line, textInline("the value to encode."))...)
	}
	first := pageOverload("Str", value(1), opts(1))
	first.Return = pageAt(1, textInline("the JSON text of v."))
	second := pageOverload("Int", value(2), pageParam("f", "file.File", textInline("the file to write the JSON text to.")), opts(2))
	second.Return = pageAt(2, textInline("the number of bytes written to f."))

	e := pageFuncEntity("encoding/json", "encode", "Returns the JSON text of a value, or writes it to a file.", first, second)
	e.Doc = []*model.Block{textBlock("The text is on one line, with no space that JSON does not need.")}
	e.See = []string{"encoding/json.pretty", "encoding/json.decode"}
	return e
}
