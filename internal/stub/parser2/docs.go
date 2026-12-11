package parser

import (
	"strings"

	"github.com/dcaiafa/bag3l/internal/stub/ast"
	"github.com/dcaiafa/bag3l/internal/token"
)

// attachDocs sets the Doc of the unit and of each declaration and struct field
// that has a doc comment, from the comments that the lexer took out of the
// token stream (section 4.1 of specs/docs.md): a run of consecutive comment
// lines, none of them trailing, whose last line is the line just before the
// Pos of a declaration is its doc comment. The doc of the unit is the run before
// `package`. Every other comment is dropped.
func attachDocs(unit *ast.Unit, comments []comment) {
	docs := docsByLine(comments)

	// take returns the doc that ends on the line before pos, or nil. It takes
	// the doc, so that it is the doc of one declaration only: not also of the
	// first field of `struct S { a Int }`, which starts on the same line.
	take := func(pos token.Pos) *ast.Doc {
		doc := docs[pos.Line]
		delete(docs, pos.Line)
		return doc
	}

	unit.Doc = take(unit.Pos)
	for _, decl := range unit.Decls {
		switch d := decl.(type) {
		case *ast.ConstDecl:
			d.Doc = take(d.Pos)
		case *ast.TypeDecl:
			d.Doc = take(d.Pos)
		case *ast.StructDecl:
			d.Doc = take(d.Pos)
			for _, f := range d.Fields {
				f.Doc = take(f.Pos)
			}
		case *ast.FuncDecl:
			d.Doc = take(d.Pos)
		}
	}
}

// docsByLine groups comments into runs of consecutive comment lines, none of
// them trailing, and returns the doc that each run makes, by the line that
// follows the run: the line that a declaration documented by the run starts on.
func docsByLine(comments []comment) map[int]*ast.Doc {
	docs := make(map[int]*ast.Doc)

	var run []comment
	endRun := func() {
		if len(run) == 0 {
			return
		}
		lines := make([]string, len(run))
		for i, c := range run {
			lines[i] = c.Text
		}
		docs[run[len(run)-1].Pos.Line+1] = &ast.Doc{
			Text: strings.Join(lines, "\n"),
			Pos:  run[0].Pos,
		}
		run = nil
	}

	for _, c := range comments {
		// A trailing comment is a plain comment, and ends the run before it.
		if c.Trailing {
			endRun()
			continue
		}
		if len(run) > 0 && c.Pos.Line != run[len(run)-1].Pos.Line+1 {
			endRun()
		}
		run = append(run, c)
	}
	endRun()

	return docs
}
