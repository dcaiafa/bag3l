package render_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// The models of the tests of SearchList are built in Go, and the matches come from
// Search, as the command gets them: each term below gives the tiers that its test
// needs (a word that is only in a body is a match of lookup.TierText).

// listEntity returns the entity of the kind that has the id, whose name is the last
// element of the id. A thing with no summary is not documented yet.
func listEntity(kind, id, summary string, keywords ...string) *model.Entity {
	return &model.Entity{
		ID:         id,
		Kind:       kind,
		Name:       id[strings.LastIndex(id, ".")+1:],
		Documented: summary != "",
		Summary:    summary,
		Keywords:   keywords,
	}
}

// listWithBody sets the doc of e to a paragraph of text, which is what the search
// reads of its body, and returns e.
func listWithBody(e *model.Entity, text string) *model.Entity {
	e.Doc = []*model.Block{textBlock(text)}
	return e
}

// listFixtureDocs returns the model that most tests search. A term finds in it:
//
//	read file  The things of the example of section 8.3 of specs/doc_cli.md, with
//	           a package, a constant, a type and a struct: every tier from 3, and
//	           every kind but the topic and the section.
//	fault      A section of a topic, the topic by its title, and another topic
//	           that mentions it.
//	checksum   Three functions that mention it in their docs, and nothing else.
//	flush      Three functions, the one in the middle with no summary.
//	width      Four functions whose summaries need the width in cells, which is
//	           neither their length in bytes nor in characters.
func listFixtureDocs() *model.Docs {
	return &model.Docs{
		Schema: model.Schema,
		Packages: []*model.Package{
			{ID: "file", Documented: true, Summary: "Provides functions to open, read and write files."},
		},
		Entities: []*model.Entity{
			// The words of the key (tier 3).
			listEntity(model.KindFunc, "file.read_all", "Returns the whole content of a file, as a Str."),
			listEntity(model.KindConst, "file.READ_ONLY", "The read-only mode."),
			listEntity(model.KindField, "file.OpenOptions.read", "Allows reading from the file."),
			// A word of the key, and a keyword (tier 4).
			listEntity(model.KindBuiltinType, "Reader", "Represents a source of bytes that is read in order.", "file"),
			listEntity(model.KindFunc, "file.open", "Opens an existing file for reading, or a file for writing.", "read"),
			listEntity(model.KindFunc, "path/filepath.ls", "Returns an iterator over the files and directories of a path.", "read directory"),
			// A word of the key, and a word of the summary (tier 5).
			listEntity(model.KindType, "file.File", "A handle to an open file, which can be read from and written to."),
			listEntity(model.KindStruct, "file.OpenOptions", "The options of file.open: what to read or write, and whether to create the file."),
			// A word of the body (tier 6): both words in Str, one in read.
			listWithBody(listEntity(model.KindBuiltinType, "Str", "Holds text as an immutable sequence of bytes, usually UTF-8."),
				"A text that was read from a file is a Str."),
			listWithBody(listEntity(model.KindFunc, "global.read", "Reads from a reader and returns what it read, as a Str."),
				"The reader may be a file."),

			listWithBody(listEntity(model.KindFunc, "io.copy", "Copies the content of a reader to a writer."),
				"Checks the checksum that the reader provides, and fails when the checksum differs."),
			listWithBody(listEntity(model.KindFunc, "file.copy", "Copies a file."),
				"The checksum of the copy is not computed."),
			listWithBody(listEntity(model.KindFunc, "buf.write_to", "Writes the content of a buffer to a writer."),
				"A checksum can be taken of what it wrote."),

			listEntity(model.KindFunc, "buf.flush", "Writes the buffered data to its writer."),
			listEntity(model.KindFunc, "file.flush", ""),
			listEntity(model.KindFunc, "file.flush_all", "Writes the buffered data of every open file."),

			// At a terminal of 40 columns a line has 39 cells, and these have 17 for
			// the summary. The first one has 17 wide characters, 34 cells: it is cut
			// to the last cell, with 8 of them and the ellipsis. The second one has
			// 17 cells, and fits to the last one. The third one has Latin letters
			// and wide characters, and the next wide character would pass the width,
			// so it is cut a cell short. The fourth one has accents, which are 2
			// bytes and one cell, and is cut to the last cell.
			listEntity(model.KindFunc, "width.of", "文字列の表示幅をセル数で返します。"),
			listEntity(model.KindFunc, "width.fit", "全角文字は2倍幅。"),
			listEntity(model.KindFunc, "width.count", "Counts 日本語の文字を数えます。"),
			listEntity(model.KindFunc, "width.pad", "Añade espacios a un Str hasta un ancho dado."),
		},
		Topics: []*model.Topic{
			{
				ID:      "topic:errors",
				Title:   "Errors, try and catch",
				Summary: "How a program raises errors and catches them.",
				Headings: []*model.Heading{
					{Anchor: "error-types", Level: 2, Title: "Error types"},
					{Anchor: "faults", Level: 2, Title: "Faults"},
				},
				Doc: []*model.Block{
					headingBlock(2, "Error types"),
					textBlock("An error type is a value that describes a failure."),
					headingBlock(2, "Faults"),
					textBlock("A fault ends the program, and nothing can catch it."),
				},
			},
			{
				ID:      "topic:programs",
				Title:   "Programs",
				Summary: "How a program is run, and how it ends.",
				Doc:     []*model.Block{textBlock("A fault that nothing handles ends the program.")},
			},
		},
	}
}

// listManyDocs returns a model in which the term "item" finds keyed functions by
// their keys (tier 3), and mentioned more by their docs only (TierText). The
// functions of the second group have longer keys the further they are in the list,
// so that the keys of the things that a cut leaves out are the longest.
func listManyDocs(keyed, mentioned int) *model.Docs {
	docs := &model.Docs{Schema: model.Schema}
	for i := 1; i <= keyed; i++ {
		summary := fmt.Sprintf("Applies operation %d to an element.", i)
		if i%2 == 0 {
			summary = fmt.Sprintf("Applies operation %d to each element of a list, in order, and returns the results.", i)
		}
		docs.Entities = append(docs.Entities,
			listEntity(model.KindFunc, fmt.Sprintf("items.op%02d", i), summary))
	}
	names := []string{"pop", "push", "sort", "insert", "append", "reverse", "shrink_to_fit"}
	for _, name := range names[:mentioned] {
		docs.Entities = append(docs.Entities, listWithBody(
			listEntity(model.KindFunc, "list."+name, fmt.Sprintf("Does %s on a list, and returns the list.", name)),
			"It works on the item at one end of the list."))
	}
	return docs
}

// listSearch returns the list of the search for term in docs, as a Renderer lays
// it out. The term has to find something.
func listSearch(t *testing.T, docs *model.Docs, term string, cfg render.ListConfig) []render.Line {
	t.Helper()
	index := lookup.New(docs)
	matches := index.Search(term)
	require.NotEmpty(t, matches, "nothing matches %q", term)
	return render.New(render.Config{Index: index}).SearchList(matches, cfg)
}

// listRequireGolden requires the plain text of lines to be the golden file
// testdata/name, after it has checked what every list has: no escape sequence in
// the plain text, no Prose line, no space at the end of a line, and, when width is
// positive, which is the width of the terminal, no line wider than width-1, so that
// the last column of the terminal is free.
func listRequireGolden(t *testing.T, name string, lines []render.Line, width int) {
	t.Helper()
	text := plainText(t, lines)
	requireNoEscape(t, text)
	for _, l := range lines {
		require.False(t, l.Prose)
		row := strings.TrimSuffix(plainText(t, []render.Line{l}), "\n")
		require.False(t, strings.HasSuffix(row, " "), "%q", row)
		if width > 0 {
			require.LessOrEqual(t, cellsOfLine(t, l), width-1, "%q", row)
		}
	}
	requireGolden(t, name, text)
}

// listThingCount returns how many lines of the list are a thing: those that start
// with a kind, which is dim, and not the blank line, the label or the line that
// counts what is left out.
func listThingCount(lines []render.Line) int {
	n := 0
	for _, l := range lines {
		if len(l.Spans) > 0 && l.Spans[0].Style == render.Dim {
			n++
		}
	}
	return n
}
