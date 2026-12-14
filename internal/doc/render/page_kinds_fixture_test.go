package render_test

import (
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// The fixture of the tests of the pages of the kinds other than a function
// (sections 7.2 to 7.6 of specs/doc_cli.md) is a model that they build in Go, like
// the one of page_fixture_test.go, whose builders of entities, parameters and
// overloads it uses. It has one thing of each kind, with the ids that docgen
// writes: the packages global, str, time and error, the things of them that the
// pages show, and the topic errors. The members of a package are filled as docgen
// does it; the taken_by of a type that a golden file shows is written from the first
// parameter of the functions of the model, which is how docgen derives it.

// pageKindsConst returns the constant pkg.name, of the type with the id typ.
func pageKindsConst(pkg, name, typ, summary string) *model.Entity {
	e := pageEntity(pkg+"."+name, model.KindConst, pkg, name, summary)
	e.Type = &model.TypeRef{Type: typ}
	return e
}

// pageKindsStruct returns the struct pkg.name, whose fields are the entities that
// pageKindsField makes with the names.
func pageKindsStruct(pkg, name, summary string, fields ...string) *model.Entity {
	e := pageEntity(pkg+"."+name, model.KindStruct, pkg, name, summary)
	for _, field := range fields {
		e.Fields = append(e.Fields, e.ID+"."+field)
	}
	return e
}

// pageKindsField returns the field name of the struct pkg.owner, of the type with
// the id typ.
func pageKindsField(pkg, owner, name, typ, summary string) *model.Entity {
	e := pageEntity(pkg+"."+owner+"."+name, model.KindField, pkg, name, summary)
	e.Type = &model.TypeRef{Type: typ}
	return e
}

// pageKindsType returns the type pkg.name, with a typename and the ids of the
// functions that take it.
func pageKindsType(pkg, name, typename, summary string, takenBy ...string) *model.Entity {
	e := pageEntity(pkg+"."+name, model.KindType, pkg, name, summary)
	e.TypeName = typename
	e.TakenBy = takenBy
	return e
}

// pageKindsFunc returns the function pkg.name of one overload that takes a value of
// the type with the id first, and nothing else; none when first is "".
func pageKindsFunc(pkg, name, summary, first string) *model.Entity {
	o := pageOverload("")
	if first != "" {
		o.Params = []*model.Param{pageParam("x", first)}
	}
	return pageFuncEntity(pkg, name, summary, o)
}

// pageKindsHeading returns a heading of the doc of a topic: it has the anchor that
// the heading of the topic with the same anchor has.
func pageKindsHeading(level int, anchor, title string) *model.Block {
	b := headingBlock(level, title)
	b.Anchor = anchor
	return b
}

// pageKindsDocs returns the model of the tests of the pages of every kind but a
// function. The pages that its golden files show are:
//
//   - the packages time, which has constants, types and functions, and global, the
//     builtins;
//   - the type time.Time, with a typename and a TAKEN BY of two packages that is
//     long enough to wrap, and the builtin value type Str, whose doc has headings;
//   - the struct str.LinesOptions, whose fields have docs and one of them a link
//     with a text of its own; the field global.PrintTableOptions.padding of a struct
//     of global; the constant time.HOUR;
//   - the topic errors, which has headings of levels 2 and 3 and a related, and its
//     section Catching errors, which holds two of level 3;
//   - the topic installing, whose headings are also in the items of a list, at two
//     depths: its section Steps, which holds the list, and its section On Linux, whose
//     item holds a list of its own;
//   - the package encoding/xml, whose id has a "/", and what is in it, all
//     deprecated: a constant, a type, a struct, a field of it, and functions (see
//     pageKindsXML).
func pageKindsDocs() *model.Docs {
	str := pageEntity("Str", model.KindBuiltinType, "", "Str", "Holds text as an immutable sequence of bytes, usually UTF-8.")
	str.See = []string{"str"}
	str.TakenBy = []string{"error.new", "global.prompt", "str.contains", "str.count_lines", "str.lines", "str.to_upper"}
	str.Doc = []*model.Block{
		paraBlock(
			textInline("A "), codeInline("Str"), textInline(" is a string, such as "), codeInline(`"héllo"`),
			textInline(". What a program does with strings is in the "), refInline("str"),
			textInline(" package: this page is about the strings themselves."),
		),
		headingBlock(2, "Bytes, not characters"),
		paraBlock(
			textInline("The length of a string, and every index into it, count bytes. "), codeInline(`"héllo"`),
			textInline(" has five characters and six bytes, because "), codeInline("é"), textInline(" takes two bytes in UTF-8."),
		),
		outputBlock("var s = \"héllo\"\n\nprint(len(s))\nprint(s[1])", "6\n195"),
		headingBlock(2, "Slices"),
		paraBlock(
			codeInline("s[begin:end]"), textInline(" is the part of a string from "), codeInline("begin"),
			textInline(" up to, but not including, "), codeInline("end"), textInline("."),
		),
	}

	maxLineSize := pageKindsField("str", "LinesOptions", "max_line_size", "Int", "Limits the length of a line, in bytes.")
	maxLineSize.Doc = []*model.Block{
		paraBlock(
			textInline("A line has to be shorter than "), codeInline("max_line_size"), textInline(" bytes. The iteration raises a "),
			refInline("error.Parse", textInline("parse error")), textInline(" when it reaches a line that is not shorter."),
		),
		outputBlock("import \"error\"\nimport \"str\"\n\ntry {\n  for line in str.lines(\"12345\\n123456\\n\", {max_line_size: 6}) {\n"+
			"    print(line)\n  }\n} catch e of error.Parse {\n  print(\"a line is too long\")\n}", "12345\na line is too long"),
	}
	linesOptions := pageKindsStruct("str", "LinesOptions", "Holds the options of str.lines.", "max_line_size", "keep_ends")
	linesOptions.Doc = []*model.Block{paraBlock(
		textInline("The options are given to "), refInline("str.lines"), textInline(" as a Map with the names of the fields as keys."),
	)}

	padding := pageKindsField("global", "PrintTableOptions", "padding", "Int", "Sets how much padding is added to the longest text of a column.")
	padding.Doc = []*model.Block{
		paraBlock(
			textInline("The width of a column is the length of its longest text plus the padding. It is 1 when the option is omitted or is 0."),
		),
		outputBlock("var rows = [{name: \"a\"}, {name: \"bcd\"}]\n\nprint_table(rows, {padding: 3})", "name\n----\na\nbcd"),
	}

	hour := pageKindsConst("time", "HOUR", "time.Duration", "Is the duration of one hour, 60 minutes.")
	hour.Doc = []*model.Block{outputBlock("import \"time\"\n\nprint(time.HOUR)\nprint(36 * time.HOUR)", "1h0m0s\n36h0m0s")}
	hour.See = []string{"time.MINUTE", "time.Duration"}

	timeType := pageKindsType("time", "Time", "time", "Holds a point in time, with nanosecond precision.",
		"global.sleep_until", "time.add", "time.after", "time.before", "time.format", "time.in", "time.local",
		"time.to_map", "time.unix", "time.unix_nano", "time.utc")
	timeType.Doc = []*model.Block{
		paraBlock(
			textInline("A time comes from "), refInline("time.now"), textInline(" or "), refInline("time.from_unix"),
			textInline(", and is shown in a time zone, which "), refInline("time.in"),
			textInline(" changes without changing the instant. Subtracting one time from another gives "),
			refInline("time.Duration", textInline("a length of time")), textInline("."),
		),
		outputBlock("import \"time\"\n\nvar start = time.from_unix(1700000000)\nvar end = start + 90 * time.MINUTE\n\nprint(end - start)\nprint(start < end)", "1h30m0s\ntrue"),
	}

	entities := []*model.Entity{
		pageEntity("Any", model.KindBuiltinType, "", "Any", "Stands for a value of any type in the signature of a function."),
		pageEntity("Bool", model.KindBuiltinType, "", "Bool", "Holds a truth value, either true or false."),
		pageEntity("Int", model.KindBuiltinType, "", "Int", "Holds a whole number, a signed 64-bit integer."),
		pageEntity("Iter", model.KindBuiltinType, "", "Iter", "Represents a sequence of values that is produced one at a time."),
		pageEntity("Reader", model.KindBuiltinType, "", "Reader", "Represents a source of bytes that is read in order."),
		str,

		pageEntity("error.ErrorType", model.KindType, "error", "ErrorType", "Represents a kind of error, which a program creates errors of."),
		pageKindsConst("error", "Parse", "error.ErrorType", "Is the type of the errors where a builtin cannot parse its input."),
		pageKindsFunc("error", "is", "Reports whether a value is an error of a type, or of one that descends from it.", "Any"),
		pageKindsFunc("error", "new", "Creates a new error type, a child of the type that is given.", "Str"),

		pageKindsType("global", "Iterator", "", "Represents an iterator: a sequence of values that is produced one at a time.", "global.next"),
		pageKindsStruct("global", "PrintTableOptions", "Holds the options of print_table.", "minwidth", "padding"),
		pageKindsField("global", "PrintTableOptions", "minwidth", "Int", "Sets the least width of a column, in characters."),
		padding,
		pageKindsFunc("global", "next", "Takes the next value of an iterator, and reports whether there was one.", "global.Iterator"),
		pageKindsFunc("global", "print", "Writes its arguments to the standard output on one line.", "Any"),
		pageFuncEntity("global", "print_table", "Prints the maps of an iterator as a table with aligned columns.",
			pageOverload("", pageParam("iter", "Iter"), pageDerived(pageParam("opts", "global.PrintTableOptions"), "nil"))),
		pageKindsFunc("global", "prompt", "Asks the user a question at the terminal, and returns the answer.", "Str"),
		pageKindsFunc("global", "sleep_until", "Pauses the program until a time, and then goes on.", "time.Time"),

		linesOptions,
		pageKindsField("str", "LinesOptions", "keep_ends", "Bool", "Keeps the line ending at the end of each line."),
		maxLineSize,
		pageKindsFunc("str", "contains", "Reports whether substr occurs in s.", "Str"),
		pageFuncEntity("str", "count_lines", "Returns how many lines s has.",
			pageOverload("Int", pageParam("s", "Str"), pageDerived(pageParam("opts", "str.LinesOptions"), "nil"))),
		pageFuncEntity("str", "lines", "Returns an iterator over the lines of input, without their line endings.",
			pageOverload("Iter", pageParam("input", "Reader"), pageDerived(pageParam("opts", "str.LinesOptions"), "nil")),
			pageOverload("Iter", pageParam("s", "Str"), pageDerived(pageParam("opts", "str.LinesOptions"), "nil"))),
		pageKindsFunc("str", "to_upper", "Returns s with every letter mapped to its upper case.", "Str"),

		pageKindsType("time", "Duration", "duration", "Represents a length of time, with nanosecond precision."),
		hour,
		pageKindsType("time", "Location", "location", "Represents a time zone."),
		pageKindsConst("time", "MICROSECOND", "time.Duration", "Is the duration of one microsecond, 1000 nanoseconds."),
		pageKindsConst("time", "MINUTE", "time.Duration", "Is the duration of one minute, 60 seconds."),
		timeType,
		pageKindsFunc("time", "add", "Returns t moved by a duration.", "time.Time"),
		pageKindsFunc("time", "after", "Reports whether t is after another time.", "time.Time"),
		pageKindsFunc("time", "before", "Reports whether t is before another time.", "time.Time"),
		pageKindsFunc("time", "format", "Returns t as text, written the way that layout shows.", "time.Time"),
		pageKindsFunc("time", "from_unix", "Returns the time that is sec seconds after 1970-01-01 00:00:00 UTC.", "Int"),
		pageKindsFunc("time", "in", "Returns t, shown in another time zone.", "time.Time"),
		pageKindsFunc("time", "local", "Returns t, shown in the time zone of the machine.", "time.Time"),
		pageKindsFunc("time", "now", "Returns the time of the moment that it is called.", ""),
		pageKindsFunc("time", "to_map", "Returns the fields of t, in a Map.", "time.Time"),
		pageKindsFunc("time", "unix", "Returns the number of whole seconds from 1970-01-01 00:00:00 UTC to t.", "time.Time"),
		pageKindsFunc("time", "unix_nano", "", "time.Time"), // It has no doc yet: its row is its name.
		pageKindsFunc("time", "utc", "Returns t, shown in UTC.", "time.Time"),
	}

	timePackage := &model.Package{
		ID: "time", Documented: true, Summary: "Works with points in time, lengths of time and time zones.",
		See: []string{"time.Time", "time.Duration"},
		Doc: []*model.Block{
			paraBlock(
				textInline("A "), refInline("time.Time"), textInline(" is a point in time and a "), refInline("time.Duration"),
				textInline(" is a length of time, such as "), refInline("time.HOUR"), textInline(". Times come from "),
				refInline("time.now"), textInline(" and "), refInline("time.from_unix"), textInline("."),
			),
			outputBlock("import \"time\"\n\nvar start = time.from_unix(1700000000)\nvar later = start + 36 * time.HOUR\n\nprint(time.utc(later))", "2023-11-16T10:13:20Z"),
		},
	}
	globalPackage := &model.Package{
		ID: "global", Documented: true, Summary: "Provides the builtins, which a program uses without importing anything.",
		Doc: []*model.Block{paraBlock(
			textInline("Every other package is imported by name, as in "), codeInline(`import "str"`),
			textInline(", and its functions are called through it. The builtins are in scope in every program: they show values ("),
			refInline("global.print"), textInline("), step through iterators ("), refInline("global.next"),
			textInline(") and wait ("), refInline("global.sleep_until"), textInline(")."),
		)},
	}

	xmlPackage, xmlEntities := pageKindsXML()
	docs := &model.Docs{
		Schema: model.Schema,
		Packages: []*model.Package{
			xmlPackage,
			{ID: "error", Documented: true, Summary: "Creates error types, and tests whether a value is an error of one."},
			globalPackage,
			{ID: "str", Documented: true, Summary: "Works with strings: case, search, replacement, splitting and trimming."},
			timePackage,
		},
		Entities: append(entities, xmlEntities...),
		Topics:   []*model.Topic{pageKindsErrors(), pageKindsInstalling()},
	}
	pageKindsMembers(docs)
	return docs
}

// pageKindsXML returns the package encoding/xml, whose id has a "/", and its entities.
// The package, and the constant, the type, the struct and the field of it that have a
// page of their own, are deprecated, each with a text of its own, so that a page that
// has none, or the text of another, is seen:
//
//   - HEADER is a constant;
//   - Node is a type with a typename, taken by children and encode: its TAKEN BY has
//     one row, the package, whose key has the "/";
//   - DecodeOptions is a struct with a field that is deprecated, strict, and one that
//     is not; strict has a doc and a see, so that its page has a SEE ALSO;
//   - decode has two overloads, and only the second takes DecodeOptions: it is one row
//     of its package, and USED BY lists it.
//
// The entities are in the order of their ids, as docgen has them.
func pageKindsXML() (*model.Package, []*model.Entity) {
	deprecated := func(text string) []*model.Inline {
		return []*model.Inline{textInline(text)}
	}

	options := pageKindsStruct("encoding/xml", "DecodeOptions", "Holds the options of encoding/xml.decode.", "strict", "trim")
	options.Deprecated = deprecated("Use encoding/json, which takes no options, instead.")

	strict := pageKindsField("encoding/xml", "DecodeOptions", "strict", "Bool", "Makes decode raise an error for a document that is not well formed.")
	strict.Deprecated = deprecated("Every document is read strictly now, so this has no effect.")
	strict.Doc = []*model.Block{textBlock("An element that is not closed is an error, and so is an attribute that has no value.")}
	strict.See = []string{"encoding/xml.decode"}

	header := pageKindsConst("encoding/xml", "HEADER", "Str", "Is the declaration that starts an XML document.")
	header.Deprecated = deprecated("Leave it out: encode writes none.")

	node := pageKindsType("encoding/xml", "Node", "node", "Holds an element of an XML document, with its attributes and its children.",
		"encoding/xml.children", "encoding/xml.encode")
	node.Deprecated = deprecated("Use a Map, which encoding/json.decode returns, instead.")

	pkg := &model.Package{
		ID: "encoding/xml", Documented: true, Summary: "Reads and writes XML.",
		Deprecated: deprecated("Use encoding/json instead."),
		Doc: []*model.Block{paraBlock(
			textInline("A document is read into a tree of "), refInline("encoding/xml.Node"), textInline(" values by "),
			refInline("encoding/xml.decode"), textInline(", and written by "), refInline("encoding/xml.encode"), textInline("."),
		)},
	}
	return pkg, []*model.Entity{
		options,
		strict,
		pageKindsField("encoding/xml", "DecodeOptions", "trim", "Bool", "Removes the white space around the text of an element."),
		header,
		node,
		pageKindsFunc("encoding/xml", "children", "Returns the elements that are inside n, in a List.", "encoding/xml.Node"),
		pageFuncEntity("encoding/xml", "decode", "Parses XML text into a Node.",
			pageOverload("encoding/xml.Node", pageParam("s", "Str")),
			pageOverload("encoding/xml.Node", pageParam("r", "Reader"), pageDerived(pageParam("opts", "encoding/xml.DecodeOptions"), "nil"))),
		pageKindsFunc("encoding/xml", "encode", "Returns the XML text of n.", "encoding/xml.Node"),
	}
}

// pageKindsMembers fills the members of the packages of docs as docgen does: the ids
// of their entities but the fields, in the order of the entities.
func pageKindsMembers(docs *model.Docs) {
	for _, pkg := range docs.Packages {
		for _, e := range docs.Entities {
			if e.Package == pkg.ID && e.Kind != model.KindField {
				pkg.Members = append(pkg.Members, e.ID)
			}
		}
	}
}

// pageKindsErrors returns the topic errors: an introduction, and sections of level 2
// with two of level 3 in the second. Its introduction links to its own section Faults,
// to two functions, and to print with a text of its own; its related is a package and
// two functions.
func pageKindsErrors() *model.Topic {
	return &model.Topic{
		ID: "topic:errors", Title: "Errors, try and catch", Section: "language", Order: 30,
		Summary: "How a program raises errors, catches them by type, and what faults are.",
		Related: []string{"error", "error.new", "error.is"},
		Headings: []*model.Heading{
			{Anchor: "error-types", Level: 2, Title: "Error types"},
			{Anchor: "catching-errors", Level: 2, Title: "Catching errors"},
			{Anchor: "typed-clauses", Level: 3, Title: "Typed clauses"},
			{Anchor: "the-last-resort", Level: 3, Title: "The last resort"},
			{Anchor: "faults", Level: 2, Title: "Faults"},
		},
		Doc: []*model.Block{
			paraBlock(
				textInline("A program can fail in two ways. It can raise an error, which it catches and recovers from, or it can run into a fault, which ends it: "),
				refInline("topic:errors#faults"), textInline(" says which failures those are. The types of the errors come from "),
				refInline("error.new"), textInline(", and "), refInline("error.is"), textInline(" tests them. The examples "),
				refInline("global.print", textInline("print")), textInline(" what they do."),
			),
			pageKindsHeading(2, "error-types", "Error types"),
			textBlock("An error type is a value that error.new creates. It takes a description, which is a string, and optionally a parent type."),
			outputBlock("import \"error\"\n\nvar ParseError = error.new(\"failed to parse\")\n\nprint(ParseError(\"line 3\").message)", "failed to parse: line 3"),
			pageKindsHeading(2, "catching-errors", "Catching errors"),
			textBlock("A try statement runs a block. When the block raises an error, the catch clauses that follow it are tried in order."),
			pageKindsHeading(3, "typed-clauses", "Typed clauses"),
			textBlock("The clause catch e of T catches an error whose type is T or descends from T, and the first clause that fits runs."),
			outputBlock("import \"error\"\n\ntry {\n  throw error.IO(\"disk full\")\n} catch e of error.IO {\n  print(e.message)\n}", "I/O error: disk full"),
			pageKindsHeading(3, "the-last-resort", "The last resort"),
			textBlock("A catch with no type catches every error, so it comes after the clauses that have one."),
			pageKindsHeading(2, "faults", "Faults"),
			textBlock("Some failures are not errors but faults: mistakes of the program itself. No clause catches a fault, and the program ends."),
		},
	}
}

// pageKindsInstalling returns the topic installing: a numbered list under its first
// heading, whose first item has headings of its own. They are sections of the topic as
// much as the heading of the list is (docfile.go puts them in headings), and what is
// under each is in its item:
//
//   - On Linux and On Windows are in the item, and the next heading of the same level
//     in it ends On Linux; On Windows ends with the item, and has nothing of the
//     second item;
//   - From a package and From the source are in the items of a list that is in the
//     item: two levels down, and of the level of On Linux, which they do not end, as
//     they are not in its sequence;
//   - Steps holds the list, and what follows it.
//
// Troubleshooting has headings of levels 3 and 4, which are not in a list: Slow starts
// holds Imports, and a heading of level 2 ends both. The second item of the list, and
// Slow starts, have a link with a text of its own, which no section page lists.
func pageKindsInstalling() *model.Topic {
	return &model.Topic{
		ID: "topic:installing", Title: "Installing bag3l", Section: "tools", Order: 40,
		Summary: "How to get bag3l onto a machine, and check that it runs.",
		Headings: []*model.Heading{
			{Anchor: "steps", Level: 2, Title: "Steps"},
			{Anchor: "on-linux", Level: 3, Title: "On Linux"},
			{Anchor: "from-a-package", Level: 3, Title: "From a package"},
			{Anchor: "from-the-source", Level: 3, Title: "From the source"},
			{Anchor: "on-windows", Level: 3, Title: "On Windows"},
			{Anchor: "troubleshooting", Level: 2, Title: "Troubleshooting"},
			{Anchor: "slow-starts", Level: 3, Title: "Slow starts"},
			{Anchor: "imports", Level: 4, Title: "Imports"},
			{Anchor: "getting-help", Level: 2, Title: "Getting help"},
		},
		Doc: []*model.Block{
			textBlock("Installing bag3l is getting one program onto the machine, and checking that it runs."),
			pageKindsHeading(2, "steps", "Steps"),
			numberedList(1,
				itemBlocks(
					textBlock("Get the program."),
					pageKindsHeading(3, "on-linux", "On Linux"),
					textBlock("Use the package of your distribution, or build the source."),
					bulletList(
						itemBlocks(
							textBlock("A package comes with the system."),
							pageKindsHeading(3, "from-a-package", "From a package"),
							textBlock("Run the package manager of your distribution."),
						),
						itemBlocks(
							textBlock("The source comes with the repository."),
							pageKindsHeading(3, "from-the-source", "From the source"),
							textBlock("Build the program with the Go tool."),
							codeBlock("sh", "go build ./cmd/bag3l"),
						),
					),
					pageKindsHeading(3, "on-windows", "On Windows"),
					textBlock("Download the installer, and run it."),
				),
				itemBlocks(
					textBlock("Check that it runs."),
					paraBlock(
						textInline("Run a program that calls "), refInline("global.print", textInline("print")),
						textInline(", and see what it writes."),
					),
				),
			),
			textBlock("Nothing else is needed: the program has no other file."),
			pageKindsHeading(2, "troubleshooting", "Troubleshooting"),
			pageKindsHeading(3, "slow-starts", "Slow starts"),
			paraBlock(
				textInline("A slow start is a lot to compile. Time it with "),
				refInline("time", textInline("the time package")), textInline("."),
			),
			pageKindsHeading(4, "imports", "Imports"),
			textBlock("Each import is compiled, even one that is not used."),
			pageKindsHeading(2, "getting-help", "Getting help"),
			textBlock("Ask where you got the program."),
		},
	}
}
