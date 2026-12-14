package render_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// The fixture is a model that these tests build in Go, with an index over it,
// and the prose that the golden files show. The files of the package that test
// pages and lists build their own models, and use the builders below for the
// blocks and the inlines of their docs.

// textInline returns an inline of plain text.
func textInline(s string) *model.Inline {
	return &model.Inline{T: model.InlineText, S: s}
}

// codeInline returns an inline of code.
func codeInline(s string) *model.Inline {
	return &model.Inline{T: model.InlineCode, S: s}
}

// emInline returns an emphasis around inlines.
func emInline(c ...*model.Inline) *model.Inline {
	return &model.Inline{T: model.InlineEm, C: c}
}

// strongInline returns a strong emphasis around inlines.
func strongInline(c ...*model.Inline) *model.Inline {
	return &model.Inline{T: model.InlineStrong, C: c}
}

// refInline returns a link to the thing with the canonical id, as docgen writes
// it. Without text, it is shown as the name of its target.
func refInline(id string, text ...*model.Inline) *model.Inline {
	return &model.Inline{T: model.InlineRef, ID: id, C: text}
}

// urlInline returns a link to the web.
func urlInline(href string, text ...*model.Inline) *model.Inline {
	return &model.Inline{T: model.InlineURL, Href: href, C: text}
}

// paraBlock returns a paragraph of inlines.
func paraBlock(c ...*model.Inline) *model.Block {
	return &model.Block{T: model.BlockPara, C: c}
}

// textBlock returns a paragraph of plain text.
func textBlock(s string) *model.Block {
	return paraBlock(textInline(s))
}

// headingBlock returns a heading of the level.
func headingBlock(level int, title string) *model.Block {
	return &model.Block{T: model.BlockHeading, Level: level, C: []*model.Inline{textInline(title)}}
}

// codeBlock returns a block of code of the language (b3, sh or text).
func codeBlock(lang, text string) *model.Block {
	return &model.Block{T: model.BlockCode, Lang: lang, Text: text}
}

// outputBlock returns a b3 block with its expected output.
func outputBlock(text, output string) *model.Block {
	b := codeBlock("b3", text)
	b.Output = &output
	return b
}

// itemBlocks returns the blocks of an item of a list.
func itemBlocks(blocks ...*model.Block) []*model.Block {
	return blocks
}

// bulletList returns a bullet list of items.
func bulletList(items ...[]*model.Block) *model.Block {
	return &model.Block{T: model.BlockList, Items: items}
}

// numberedList returns a numbered list of items, the first one numbered start.
func numberedList(start int, items ...[]*model.Block) *model.Block {
	return &model.Block{T: model.BlockList, Ordered: true, Start: start, Items: items}
}

// cellInlines returns the inlines of a cell of a table.
func cellInlines(c ...*model.Inline) []*model.Inline {
	return c
}

// plainCells returns the cells of a row of a table, each of plain text.
func plainCells(texts ...string) [][]*model.Inline {
	cells := make([][]*model.Inline, len(texts))
	for i, s := range texts {
		cells[i] = cellInlines(textInline(s))
	}
	return cells
}

// tableBlock returns a table with the head and the rows.
func tableBlock(head [][]*model.Inline, rows ...[][]*model.Inline) *model.Block {
	return &model.Block{T: model.BlockTable, Head: head, Rows: rows}
}

// fixtureDocs returns the model of the fixture: the things that the links of its
// prose are to, one of each way that a link is shown (a package, a function of a
// package, a builtin, a struct, a topic and its sections). Its ids are the
// canonical ones that docgen writes.
func fixtureDocs() *model.Docs {
	entity := func(id, kind, pkg, name string) *model.Entity {
		return &model.Entity{ID: id, Kind: kind, Package: pkg, Name: name}
	}
	return &model.Docs{
		Schema:   model.Schema,
		Packages: []*model.Package{{ID: "str"}, {ID: "global"}},
		Entities: []*model.Entity{
			entity("str.to_upper", model.KindFunc, "str", "to_upper"),
			entity("global.print", model.KindFunc, "global", "print"),
			entity("str.LinesOptions", model.KindStruct, "str", "LinesOptions"),
		},
		Topics: []*model.Topic{{
			ID:    "topic:errors",
			Title: "Errors, try and catch",
			Headings: []*model.Heading{
				{Anchor: "error-types", Level: 2, Title: "Error types"},
				{Anchor: "faults", Level: 2, Title: "Faults"},
			},
		}},
	}
}

// fixtureIndex returns the index of fixtureDocs.
func fixtureIndex() *lookup.Index {
	return lookup.New(fixtureDocs())
}

// newTestRenderer returns a Renderer over the fixture, of the width.
func newTestRenderer(width int) *render.Renderer {
	return render.New(render.Config{Index: fixtureIndex(), Width: width})
}

// fixtureProse returns the blocks of the prose of the fixture: every kind of
// block and of inline of section 7.3 of specs/docs.md, laid out as a doc at an
// indent of 4. No line of its code is wider than 32 cells, so that nothing in it
// has to pass a width of 40.
func fixtureProse() []*model.Block {
	return []*model.Block{
		headingBlock(2, "Inlines"),
		paraBlock(
			textInline("A paragraph is wrapped at the width of the terminal. It has "),
			strongInline(textInline("strong")),
			textInline(" words, "),
			emInline(textInline("emphasized")),
			textInline(" ones, and "),
			strongInline(emInline(textInline("words that are both"))),
			textInline(". Inline code, such as "),
			codeInline("str.replace(s, old, rep)"),
			textInline(", keeps its spaces and has a color."),
		),
		paraBlock(
			textInline("A link with no text shows the name of its target: "),
			refInline("str.to_upper"), textInline(" and "), refInline("global.print"),
			textInline(" are keys, "), refInline("str"), textInline(" is a package, "),
			refInline("topic:errors"), textInline(" is a topic, and "),
			refInline("topic:errors#faults"), textInline(" is a section of it."),
		),
		paraBlock(
			textInline("A link can have a text of its own, which is not a key: "),
			refInline("global.print", textInline("the printer")), textInline(", "),
			refInline("topic:errors", textInline("how errors work")), textInline(", "),
			refInline("topic:errors#faults", textInline("what a fault is")),
			textInline(". A link to the web shows its address after its text, as in "),
			urlInline("https://go.dev", textInline("the Go site")),
			textInline(", unless its text is the address: "),
			urlInline("https://go.dev/doc", textInline("https://go.dev/doc")), textInline("."),
		),
		paraBlock(
			textInline("Widths are counted in cells: héllo is 5 wide, and 日本語 is 6. "),
			textInline("A word in a language of wide characters, 日本語の文章, is not broken."),
		),

		headingBlock(2, "Headings"),
		textBlock("A heading of level 2 is a label. One of level 3 or below is as written."),
		headingBlock(3, "A heading of level 3"),
		textBlock("The text under it."),
		headingBlock(4, "A heading of level 4"),
		textBlock("The text under that."),

		headingBlock(2, "Lists"),
		textBlock("A bullet list, with a list nested in it:"),
		bulletList(
			itemBlocks(textBlock("The first item is short.")),
			itemBlocks(
				textBlock("The second item is long enough to wrap, and what wraps hangs under the text of the item, not under its marker."),
				bulletList(
					itemBlocks(textBlock("A nested item.")),
					itemBlocks(paraBlock(
						textInline("Another one, with a "),
						refInline("str.LinesOptions", textInline("link")),
						textInline(" in it, which is also long enough to wrap."),
					)),
				),
			),
			itemBlocks(textBlock("The third item.")),
		),
		textBlock("A numbered list that starts at 8, so that its markers get wider:"),
		numberedList(8,
			itemBlocks(textBlock("Eighth.")),
			itemBlocks(
				textBlock("Ninth, with a numbered list in it:"),
				numberedList(1,
					itemBlocks(textBlock("First of the inner list.")),
					itemBlocks(textBlock("Second of the inner list, which wraps as well.")),
				),
			),
			itemBlocks(textBlock("Tenth, whose text starts where that of the others does.")),
		),
		textBlock("The items of a list that has more than a paragraph in one are apart:"),
		bulletList(
			itemBlocks(
				textBlock("Run this:"),
				codeBlock("sh", "bag3l --doc-get print"),
			),
			itemBlocks(textBlock("Then read what it prints.")),
		),

		headingBlock(2, "Tables"),
		textBlock("A table whose columns fit has them aligned, and a line under its head:"),
		tableBlock(
			plainCells("Word", "Cells"),
			plainCells("héllo", "5"),
			plainCells("日本語", "6"),
			plainCells("abc", "3"),
		),
		textBlock("A table that is too wide wraps its widest column:"),
		tableBlock(
			plainCells("Option", "Meaning", "See"),
			[][]*model.Inline{
				cellInlines(codeInline("max_size")),
				cellInlines(textInline("Limits the length of a line, counted in bytes and not in characters, so that a line with accents is shorter than it looks.")),
				cellInlines(refInline("topic:errors#error-types", textInline("types"))),
			},
			[][]*model.Inline{
				cellInlines(codeInline("keep")),
				cellInlines(textInline("Keeps the line ends in each line that it returns, and does not strip them.")),
				cellInlines(refInline("str.LinesOptions", textInline("struct"))),
			},
		),

		headingBlock(2, "Code"),
		textBlock("Code is indented by 4 more, and it is not wrapped:"),
		outputBlock("import \"str\"\n\nprint(str.to_upper(\"héllo\"))", "HÉLLO"),
		textBlock("A block of another language has no output, and no label:"),
		codeBlock("sh", "$ bag3l --doc-get str.to_upper"),
		codeBlock("text", "one\n  two\n\nfour"),
		outputBlock("print(1)\nprint(2)", "1\n2"),
	}
}

// requireNoEscape requires text to have no escape character: what WritePlain
// writes never does (R7 of specs/doc_cli.md).
func requireNoEscape(t *testing.T, text string) {
	t.Helper()
	require.NotContains(t, text, "\x1b")
}
