package viewer

import (
	"fmt"
	"slices"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// fixtureDocs returns a small model for the tests of the viewer. Each call
// returns a new one. These are the things of it, by their keys:
//
//   - the packages builtins (the id is "global"), str and encoding/json;
//   - the builtin value types Int, Regex and Str;
//   - print, and encoding/json.decode and encoding/json.encode;
//   - str.replace, which has two overloads, an example with an output and, in its
//     doc, a link to guide#patterns whose text wraps at 80 and at 50 columns;
//   - str.lines, which takes the struct str.LinesOptions, whose only field is
//     str.LinesOptions.max_line_size;
//   - the topic guide, "Working with text", which is longer than 60 lines, has a
//     table, an address of the web and an example with a line of more than 80
//     cells.
//
// The sections of guide, by level and anchor:
//
//	2  guide#reading-input
//	3  guide#lines-at-a-time
//	2  guide#patterns
//	3  guide#groups
//	2  guide#printing-results
//
// guide links to its own section guide#patterns. The words that a search can
// count on:
//
//   - "zebra" is in the text of guide, near its end, and nowhere else;
//   - "replace" is in the key of str.replace and in the text of guide, so that a
//     search for it has results in both groups.
func fixtureDocs() *model.Docs {
	return &model.Docs{
		Schema:   model.Schema,
		Packages: fixturePackages(),
		Entities: append(fixtureTypes(), append(fixtureGlobalAndJSON(), fixtureStr()...)...),
		Topics:   []*model.Topic{fixtureGuide()},
	}
}

// fixturePackages returns the packages of fixtureDocs.
func fixturePackages() []*model.Package {
	return []*model.Package{
		{
			ID: "encoding/json", Documented: true, Summary: "Reads and writes JSON.",
			Doc: []*model.Block{fixturePara(
				fixtureText("JSON is the text format that most services speak. "),
				fixtureRef("encoding/json.decode"), fixtureText(" reads it and "),
				fixtureRef("encoding/json.encode"), fixtureText(" writes it."),
			)},
			Members:  []string{"encoding/json.decode", "encoding/json.encode"},
			Keywords: []string{"serialization"},
		},
		{
			ID: "global", Documented: true,
			Summary: "Provides the builtins, which a program uses without importing anything.",
			Doc: []*model.Block{fixturePara(
				fixtureText("The builtins are in scope in every program. The one that writes to the standard output is "),
				fixtureRef("global.print"), fixtureText("."),
			)},
			Members:  []string{"global.print"},
			Keywords: []string{"builtin"},
		},
		{
			ID: "str", Documented: true,
			Summary: "Works with strings: case, search, replacement, splitting and trimming.",
			Doc: []*model.Block{fixturePara(
				fixtureText("Strings are immutable sequences of bytes, as "), fixtureRef("Str"),
				fixtureText(" says. The functions of this package return new strings and leave their arguments as they are."),
			)},
			Members:  []string{"str.LinesOptions", "str.lines", "str.replace"},
			See:      []string{"topic:guide"},
			Keywords: []string{"string", "text"},
		},
	}
}

// fixtureTypes returns the builtin value types of fixtureDocs.
func fixtureTypes() []*model.Entity {
	integer := fixtureEntity("Int", model.KindBuiltinType, "", "Int", "Holds a whole number, a signed 64-bit integer.")
	integer.TakenBy = []string{"str.replace"}

	regex := fixtureEntity("Regex", model.KindBuiltinType, "", "Regex", "Represents a compiled regular expression that matches text.")
	regex.Doc = []*model.Block{fixturePara(
		fixtureText("A regex literal is "), fixtureCode("r"), fixtureText(" followed by the pattern between backquotes. The "),
		fixtureRef("topic:guide", fixtureText("guide to working with text")), fixtureText(" shows it at work."),
	)}
	regex.TakenBy = []string{"str.replace"}
	regex.Keywords = []string{"regexp", "pattern"}

	str := fixtureEntity("Str", model.KindBuiltinType, "", "Str", "Holds text as an immutable sequence of bytes, usually UTF-8.")
	str.See = []string{"str"}
	str.TakenBy = []string{"encoding/json.decode", "str.lines", "str.replace"}

	return []*model.Entity{integer, regex, str}
}

// fixtureGlobalAndJSON returns print and the functions of encoding/json.
func fixtureGlobalAndJSON() []*model.Entity {
	values := fixtureParam("args", "Any", "the values to write.")
	values.Variadic = true
	printFunc := fixtureFunc("global", "print", "Writes its arguments to the standard output on one line.",
		fixtureOverload("", values))
	printFunc.Doc = []*model.Block{
		fixturePara(fixtureText("The values are separated by spaces, and the line ends after the last of them.")),
		fixtureExample("print(\"total:\", 3)", "total: 3"),
	}
	printFunc.Keywords = []string{"output", "echo"}

	decode := fixtureFunc("encoding/json", "decode", "Returns the value that the JSON text s stands for.",
		fixtureOverload("Any", fixtureParam("s", "Str", "the JSON text.")))
	encode := fixtureFunc("encoding/json", "encode", "Returns v as JSON text.",
		fixtureOverload("Str", fixtureParam("v", "Any", "the value to write.")))

	return []*model.Entity{decode, encode, printFunc}
}

// fixtureStr returns what the package str has: its struct, the field of it and
// its functions.
func fixtureStr() []*model.Entity {
	options := fixtureEntity("str.LinesOptions", model.KindStruct, "str", "LinesOptions", "Holds the options of str.lines.")
	options.Doc = []*model.Block{fixturePara(
		fixtureText("The options are given to "), fixtureRef("str.lines"),
		fixtureText(" as a Map with the names of the fields as keys."),
	)}
	options.Fields = []string{"str.LinesOptions.max_line_size"}

	maxLineSize := fixtureEntity("str.LinesOptions.max_line_size", model.KindField, "str", "max_line_size",
		"Limits the length of a line, in bytes.")
	maxLineSize.Type = &model.TypeRef{Type: "Int"}
	maxLineSize.Doc = []*model.Block{fixturePara(
		fixtureText("A line has to be shorter than this, or the iteration raises an error when it reaches the line."),
	)}

	lines := fixtureFunc("str", "lines", "Returns an iterator over the lines of s, without their line endings.",
		fixtureOverload("Iter",
			fixtureParam("s", "Str", "the text to split."),
			fixtureOptional(fixtureParam("opts", "str.LinesOptions", "how to split it."), "nil")))
	lines.Doc = []*model.Block{
		fixturePara(fixtureText("A line ends with a line feed, and a carriage return before it is left out too.")),
		fixtureExample("import \"str\"\n\nfor line in str.lines(\"first\\nsecond\\n\", {max_line_size: 100}) {\n  print(line)\n}",
			"first\nsecond"),
	}
	lines.Keywords = []string{"split"}

	params := func(old string) []*model.Param {
		return []*model.Param{
			fixtureParam("s", "Str", "the text to search."),
			fixtureParam("old", old, "what to replace."),
			fixtureParam("rep", "Str", "what to put in place of each occurrence."),
		}
	}
	literal := fixtureOverload("Str", append(params("Str"),
		fixtureOptional(fixtureParam("n", "Int", "the most occurrences to replace."), "-1"))...)
	pattern := fixtureOverload("Str", params("Regex")...)
	replace := fixtureFunc("str", "replace", "Returns s with the occurrences of old replaced by rep.", literal, pattern)
	replace.Doc = []*model.Block{
		fixturePara(
			fixtureText("When old is a "), fixtureCode("Str"),
			fixtureText(" it is searched for as it is, and n limits how many occurrences are replaced, "+
				"counting from the start of s. A negative n, the default, replaces all of them."),
		),
		fixturePara(
			fixtureText("When old is a "), fixtureRef("Regex"),
			fixtureText(" it matches a pattern, and every match is replaced. How to write one is in "),
			fixtureRef("topic:guide#patterns", fixtureText(
				"the chapter of the guide about patterns, their groups and the names that a replacement can use")),
			fixtureText("."),
		),
		fixtureExample("import \"str\"\n\nvar text = \"one fish, two fish\"\n"+
			"print(str.replace(text, \"fish\", \"cat\"))\nprint(str.replace(text, \"fish\", \"cat\", 1))",
			"one cat, two cat\none cat, two fish"),
	}
	replace.See = []string{"str.lines"}
	replace.Keywords = []string{"substitute"}

	return []*model.Entity{options, maxLineSize, lines, replace}
}

// fixtureGuide returns the topic of fixtureDocs.
func fixtureGuide() *model.Topic {
	return &model.Topic{
		ID: "topic:guide", Title: "Working with text", Section: "language", Order: 10,
		Summary:  "How a program reads, searches and prints text.",
		Keywords: []string{"parsing"},
		Related:  []string{"str"},
		Headings: []*model.Heading{
			{Anchor: "reading-input", Level: 2, Title: "Reading input"},
			{Anchor: "lines-at-a-time", Level: 3, Title: "Lines at a time"},
			{Anchor: "patterns", Level: 2, Title: "Patterns"},
			{Anchor: "groups", Level: 3, Title: "Groups"},
			{Anchor: "printing-results", Level: 2, Title: "Printing results"},
		},
		Doc: []*model.Block{
			fixturePara(
				fixtureText("A program reads text, takes it apart and writes it out again. This guide goes through each "+
					"of those steps. When a plain search is not enough, read "),
				fixtureRef("topic:guide#patterns", fixtureText("the section on patterns")), fixtureText(" first."),
			),
			fixturePara(
				fixtureText("Text is held in a "), fixtureRef("Str"), fixtureText(", and the package "), fixtureRef("str"),
				fixtureText(" has the functions that work with it:"),
			),
			{
				T:    model.BlockTable,
				Head: [][]*model.Inline{{fixtureText("Function")}, {fixtureText("What it does")}},
				Rows: [][][]*model.Inline{
					{{fixtureRef("str.lines")}, {fixtureText("Gives the lines of a string, one at a time.")}},
					{{fixtureRef("str.replace")}, {fixtureText("Puts other text in the place of what it finds.")}},
					{{fixtureRef("global.print")}, {fixtureText("Writes values to the standard output, on one line.")}},
				},
			},

			fixtureHeading(2, "reading-input", "Reading input"),
			fixturePara(
				fixtureText("The text that a program reads is usually UTF-8, which "),
				fixtureURL("https://www.rfc-editor.org/rfc/rfc3629", "RFC 3629"),
				fixtureText(" defines. A character can take several bytes, so the length of a string is not always "+
					"the number of characters that it shows."),
			),
			fixtureExample("var name = \"héllo\"\nprint(len(name))", "6"),
			fixtureHeading(3, "lines-at-a-time", "Lines at a time"),
			fixturePara(
				fixtureText("A file is often read line by line. The function "), fixtureRef("str.lines"),
				fixtureText(" gives one line on each turn of a loop, without its line ending, so that a program "+
					"can handle a large input without holding all of it."),
			),
			fixtureExample("import \"str\"\n\n"+
				"var report = \"the quick brown fox jumps over the lazy dog\\nand keeps on running until dusk\\n\"\n\n"+
				"for line in str.lines(report) {\n  print(line)\n}",
				"the quick brown fox jumps over the lazy dog\nand keeps on running until dusk"),

			fixtureHeading(2, "patterns", "Patterns"),
			fixturePara(
				fixtureText("A pattern says what to look for when the text is not known exactly: a date, a number, "+
					"a word at the start of a line. A "),
				fixtureRef("Regex"), fixtureText(" holds one."),
			),
			fixtureExample("import \"str\"\n\nvar date = r`(\\d+)-(\\d+)`\nprint(str.replace(\"due 2024-05\", date, \"soon\"))",
				"due soon"),
			{T: model.BlockList, Items: [][]*model.Block{
				{fixturePara(fixtureText("A dot matches any character."))},
				{fixturePara(fixtureText("A plus repeats what is before it."))},
				{fixturePara(fixtureText("Parentheses make a group."))},
			}},
			fixtureHeading(3, "groups", "Groups"),
			fixturePara(fixtureText("A group is the part of a pattern between parentheses. What each group matched can be " +
				"named in the new text, so that a program can put the parts of a match in another order.")),
			fixtureExample("import \"str\"\n\nvar date = r`(\\d+)-(\\d+)`\nprint(str.replace(\"2024-05\", date, \"$2/$1\"))",
				"05/2024"),

			fixtureHeading(2, "printing-results", "Printing results"),
			fixturePara(
				fixtureText("Results are written with "), fixtureRef("global.print"),
				fixtureText(", which takes any number of values and puts a space between them. To replace a value "+
					"before it is shown, give it to "),
				fixtureRef("str.replace"), fixtureText(" first, as the examples above do."),
			),
			fixturePara(fixtureText("A table is easier to read when every name has the same width. Try it with a long " +
				"name as well as a short one, such as zebra, before you trust the layout.")),
		},
	}
}

// fixtureEntity returns a documented entity with no doc yet.
func fixtureEntity(id, kind, pkg, name, summary string) *model.Entity {
	return &model.Entity{ID: id, Kind: kind, Package: pkg, Name: name, Documented: true, Summary: summary}
}

// fixtureFunc returns the function pkg.name with the overloads.
func fixtureFunc(pkg, name, summary string, overloads ...*model.Overload) *model.Entity {
	e := fixtureEntity(pkg+"."+name, model.KindFunc, pkg, name, summary)
	e.Overloads = overloads
	return e
}

// fixtureOverload returns an overload that returns a value of the type with the
// id returns, and nothing when it is "".
func fixtureOverload(returns string, params ...*model.Param) *model.Overload {
	o := &model.Overload{Params: params, Returns: []*model.TypeRef{}}
	if returns != "" {
		o.Returns = append(o.Returns, &model.TypeRef{Type: returns})
	}
	return o
}

// fixtureParam returns a parameter of the type with the id typ.
func fixtureParam(name, typ, doc string) *model.Param {
	return &model.Param{Name: name, Type: &model.TypeRef{Type: typ}, Doc: []*model.Inline{fixtureText(doc)}}
}

// fixtureOptional gives p the default, and returns p.
func fixtureOptional(p *model.Param, value string) *model.Param {
	p.Default = &value
	return p
}

// fixtureText returns an inline of plain text.
func fixtureText(s string) *model.Inline {
	return &model.Inline{T: model.InlineText, S: s}
}

// fixtureCode returns an inline of code.
func fixtureCode(s string) *model.Inline {
	return &model.Inline{T: model.InlineCode, S: s}
}

// fixtureRef returns a link to the thing with the id, shown as text, or as the
// name of the thing when there is none.
func fixtureRef(id string, text ...*model.Inline) *model.Inline {
	return &model.Inline{T: model.InlineRef, ID: id, C: text}
}

// fixtureURL returns a link to the web.
func fixtureURL(href, text string) *model.Inline {
	return &model.Inline{T: model.InlineURL, Href: href, C: []*model.Inline{fixtureText(text)}}
}

// fixturePara returns a paragraph of the inlines.
func fixturePara(c ...*model.Inline) *model.Block {
	return &model.Block{T: model.BlockPara, C: c}
}

// fixtureHeading returns a heading of the doc of a topic.
func fixtureHeading(level int, anchor, title string) *model.Block {
	return &model.Block{T: model.BlockHeading, Level: level, Anchor: anchor, C: []*model.Inline{fixtureText(title)}}
}

// fixtureExample returns a Bag3l example with its output.
func fixtureExample(code, output string) *model.Block {
	return &model.Block{T: model.BlockCode, Lang: "b3", Text: code, Output: &output}
}

// TestFixtureDocs checks what the comment of fixtureDocs says that tests can
// count on.
func TestFixtureDocs(t *testing.T) {
	index := lookup.New(fixtureDocs())
	guide, ok := index.Thing("topic:guide")
	require.True(t, ok)
	replace, ok := index.Thing("str.replace")
	require.True(t, ok)

	lines := render.New(render.Config{Index: index, Width: 80}).Page(guide)
	require.GreaterOrEqual(t, len(lines), 60)
	require.True(t, slices.ContainsFunc(lines, func(l render.Line) bool {
		return l.Code != nil && newPageLine(l).Width() > 80
	}), "an example with a line of more than 80 cells")

	var anchors []string
	for _, h := range guide.Topic().Headings {
		_, found := index.Thing("topic:guide#" + h.Anchor)
		require.True(t, found, h.Anchor)
		anchors = append(anchors, fmt.Sprintf("%d %s", h.Level, h.Anchor))
	}
	require.Equal(t, []string{
		"2 reading-input", "3 lines-at-a-time", "2 patterns", "3 groups", "2 printing-results",
	}, anchors)

	for _, width := range []int{80, 50} {
		p := newPage("str.replace", width, render.New(render.Config{Index: index, Width: width}).Page(replace))
		i := slices.IndexFunc(p.Links(), func(l pageLink) bool { return l.Link.ID == "topic:guide#patterns" })
		require.GreaterOrEqual(t, i, 0)
		start := p.Links()[i].Start
		require.Equal(t, i, p.CurrentLink(cellPos{Line: start.Line + 1}), "the link wraps at %d", width)
	}

	var zebra []string
	for _, m := range index.Search("zebra") {
		zebra = append(zebra, m.Thing().Key())
	}
	require.Equal(t, []string{"guide"}, zebra)

	tiers := make(map[string]int)
	for _, m := range index.Search("replace") {
		tiers[m.Thing().Key()] = m.Tier()
	}
	require.Less(t, tiers["str.replace"], lookup.TierText)
	require.Equal(t, lookup.TierText, tiers["guide"])
}
