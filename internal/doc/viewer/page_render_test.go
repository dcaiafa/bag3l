package viewer

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// pageModelText returns an inline of plain text.
func pageModelText(s string) *model.Inline {
	return &model.Inline{T: model.InlineText, S: s}
}

// pageModelRef returns a link to the thing with the id, shown as text.
func pageModelRef(id, text string) *model.Inline {
	return &model.Inline{T: model.InlineRef, ID: id, C: []*model.Inline{pageModelText(text)}}
}

// pageModelPara returns a paragraph of the inlines.
func pageModelPara(c ...*model.Inline) *model.Block {
	return &model.Block{T: model.BlockPara, C: c}
}

// pageModelHeading returns a heading of the level, whose anchor is its title.
func pageModelHeading(level int, title string) *model.Block {
	return &model.Block{T: model.BlockHeading, Level: level, Anchor: title, C: []*model.Inline{pageModelText(title)}}
}

// pageModelDocs returns a small model with a topic of prose, lists, examples and
// a table.
func pageModelDocs() *model.Docs {
	const long = "When old is a string it is searched for as it is, and n limits how many " +
		"occurrences are replaced, counting from the start. A negative n replaces all of them."
	output := "one cat, two cat\n\none cat, two fish\n"
	item := func(c ...*model.Inline) []*model.Block { return []*model.Block{pageModelPara(c...)} }
	return &model.Docs{
		Schema:   model.Schema,
		Packages: []*model.Package{{ID: "str"}},
		Topics: []*model.Topic{{
			ID:      "topic:guide",
			Title:   "Guide",
			Section: "language",
			Doc: []*model.Block{
				pageModelPara(pageModelText(long)),
				pageModelPara(
					pageModelText("Read about "),
					pageModelRef("str", "the package that works with strings of text"),
					pageModelText(" before anything else, 漢字 and e\u0301 included."),
				),
				pageModelHeading(2, "lists"),
				{T: model.BlockList, Items: [][]*model.Block{
					item(pageModelText(long)),
					{
						pageModelPara(pageModelText("A short one, with a list of its own:")),
						{T: model.BlockList, Ordered: true, Start: 9, Items: [][]*model.Block{
							item(pageModelText(long)),
							item(pageModelRef("str", "str")),
						}},
					},
				}},
				pageModelHeading(3, "examples"),
				{
					T:      model.BlockCode,
					Lang:   "b3",
					Text:   "import \"str\"\n\nfunc f() {\n\tprint(\"漢\")\n}\n",
					Output: &output,
				},
				pageModelPara(pageModelText("After the example.")),
			},
		}, {
			ID:      "topic:table",
			Title:   "Table",
			Section: "language",
			Doc: []*model.Block{
				{
					T:    model.BlockTable,
					Head: [][]*model.Inline{{pageModelText("Name")}, {pageModelText("What it does")}},
					Rows: [][][]*model.Inline{
						{{pageModelRef("str", "the package of all the strings and text")}, {pageModelText(long)}},
					},
				},
			},
		}},
	}
}

// renderedPage returns the page of the thing of pageModelDocs that has the id,
// laid out for width.
func renderedPage(t *testing.T, id string, width int) *page {
	t.Helper()
	index := lookup.New(pageModelDocs())
	thing, ok := index.Thing(id)
	require.True(t, ok)
	return newPage(id, width, render.New(render.Config{Index: index, Width: width}).Page(thing))
}

// restOfPage returns the characters of p from pos to its end. Two positions of
// one page, at any widths, are of the same character when they have the same
// rest.
func restOfPage(p *page, pos cellPos) string {
	var b strings.Builder
	for i := pos.Line; i < p.Len(); i++ {
		for _, g := range glyphs(p.Line(i)) {
			if (i > pos.Line || g.Col >= pos.Col) && !g.Blank() {
				b.WriteString(g.Text)
			}
		}
	}
	return b.String()
}

// characterPositions returns the positions of p that are on a character.
func characterPositions(p *page) []cellPos {
	var out []cellPos
	for i := range p.Len() {
		for _, g := range glyphs(p.Line(i)) {
			if !g.Blank() {
				out = append(out, cellPos{Line: i, Col: g.Col})
			}
		}
	}
	return out
}

func TestRenderedPagePlaceAtOneWidth(t *testing.T) {
	for _, width := range []int{80, 40} {
		for _, id := range []string{"topic:guide", "topic:table"} {
			p := renderedPage(t, id, width)
			positions := characterPositions(p)
			for i := range p.Len() {
				positions = append(positions, cellPos{Line: i})
			}
			for _, pos := range positions {
				// A place does not count the "-" of the rule of a table, whose number
				// changes with the width.
				if pos.Col > 0 && strings.Trim(lineText(p.Line(pos.Line)), " -") == "" {
					continue
				}
				require.Equal(t, pos, p.Find(p.Place(pos)), "%s at %d: %v", id, width, pos)
			}
		}
	}
}

func TestRenderedPagePlaceAtTwoWidths(t *testing.T) {
	wide := renderedPage(t, "topic:guide", 80)
	narrow := renderedPage(t, "topic:guide", 40)
	require.Greater(t, narrow.Len(), wide.Len())

	for _, pages := range [][2]*page{{wide, narrow}, {narrow, wide}} {
		from, to := pages[0], pages[1]
		for _, pos := range characterPositions(from) {
			found := to.Find(from.Place(pos))
			require.Equal(t, restOfPage(from, pos), restOfPage(to, found),
				"from width %d: %v", from.Width(), pos)
		}
	}
}

func TestRenderedPage(t *testing.T) {
	p := renderedPage(t, "topic:guide", 40)

	t.Run("a link that wraps", func(t *testing.T) {
		require.NotEmpty(t, p.Links())
		link := p.Links()[0]
		require.Equal(t, "str", link.Link.ID)
		next := link.Start.Line + 1
		require.True(t, p.Line(next).Continued)
		require.Equal(t, 0, p.LinkAt(link.Start))
		require.Equal(t, 0, p.LinkAt(cellPos{Line: next, Col: p.Indent(next)}))
		require.Equal(t, 0, p.CurrentLink(cellPos{Line: next}))
	})

	t.Run("text over a wrap", func(t *testing.T) {
		const phrase = "the package that works with strings of text"
		start := strings.Index(p.Text(), phrase)
		require.GreaterOrEqual(t, start, 0)
		ranges := p.Cells(start, start+len(phrase))
		require.Len(t, ranges, 2)
		require.Equal(t, ranges[0].Line+1, ranges[1].Line)
		require.Equal(t, p.LineWidth(ranges[0].Line), ranges[0].To)
		require.Equal(t, p.Indent(ranges[1].Line), ranges[1].From)
		require.Equal(t, cellPos{Line: ranges[0].Line, Col: ranges[0].From}, p.Pos(start))
	})

	t.Run("headings", func(t *testing.T) {
		var texts []string
		for _, h := range p.Headings() {
			texts = append(texts, h.Text)
		}
		require.Equal(t, []string{"Guide", "LISTS", "examples", "SEE ALSO"}, texts)
		line, ok := p.AnchorLine("examples")
		require.True(t, ok)
		require.Equal(t, p.Headings()[2].Line, line)
	})

	t.Run("an example", func(t *testing.T) {
		start := strings.Index(p.Text(), "\tprint")
		require.GreaterOrEqual(t, start, 0)
		pos := p.Pos(start)
		require.NotNil(t, p.CodeAt(pos.Line))
		require.Equal(t, []cellRange{{Line: pos.Line, From: pos.Col, To: pos.Col + 4}}, p.Cells(start, start+1))
		require.Equal(t, cellPos{Line: pos.Line, Col: pos.Col + 4}, p.Pos(start+1))
	})
}

// TestRenderedTableLink checks that a link of a cell that wraps is one link,
// though the cells of the other columns are between its lines.
func TestRenderedTableLink(t *testing.T) {
	p := renderedPage(t, "topic:table", 40)

	// The other link is the one of SEE ALSO, which the page makes itself.
	require.Len(t, p.Links(), 2)
	start := p.Links()[0].Start
	require.Equal(t, 0, p.LinkAt(start))
	require.Equal(t, 0, p.LinkAt(cellPos{Line: start.Line + 1, Col: start.Col}))
}
