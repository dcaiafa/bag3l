package render_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/dcaiafa/bag3l/internal/parser"
	"github.com/stretchr/testify/require"
)

// pageRepoBuild builds the model once for all the tests of this file.
var pageRepoBuild = sync.OnceValues(func() (*model.Docs, []doc.Diag) {
	return doc.Build("../../..")
})

// pageRepoDocs returns the documentation of this repository, and fails the test
// when it has errors, since the model is not meant to be used then.
func pageRepoDocs(t *testing.T) *model.Docs {
	t.Helper()
	d, diags := pageRepoBuild()
	var errs []string
	for _, diag := range diags {
		if diag.Severity == doc.Error {
			errs = append(errs, diag.String())
		}
	}
	require.Empty(t, errs, "the documentation has errors:\n%s", strings.Join(errs, "\n"))
	return d
}

// TestPageRepository renders every thing of the documentation of this repository,
// as docgen builds it, plain at the widths of 80 and 40, and checks only that no
// page is empty and that no Prose line is wider than the width: the documentation
// changes too often for golden files (section 11 of specs/doc_cli.md). Every kind of
// thing is in it, so a page of each is rendered.
func TestPageRepository(t *testing.T) {
	index := lookup.New(pageRepoDocs(t))
	things := index.Things()
	kinds := make(map[lookup.Kind]bool)
	for _, thing := range things {
		kinds[thing.Kind()] = true
	}
	for _, kind := range []lookup.Kind{
		lookup.KindPackage, lookup.KindFunc, lookup.KindConst, lookup.KindType, lookup.KindBuiltinType,
		lookup.KindStruct, lookup.KindField, lookup.KindTopic, lookup.KindSection,
	} {
		require.True(t, kinds[kind], "the documentation has no thing of the kind %d", kind)
	}

	for _, width := range []int{80, 40} {
		r := render.New(render.Config{Index: index, Width: width})
		for _, thing := range things {
			lines := r.Page(thing)
			require.NotEmpty(t, lines, "the page of %s at %d", thing.ID(), width)
			for _, l := range lines {
				if l.Prose {
					require.LessOrEqual(t, cellsOfLine(t, l), width, "%s at %d: %q",
						thing.ID(), width, plainText(t, []render.Line{l}))
				}
			}
		}
	}
}

// TestPageRepositoryExamplesLex lexes every b3 block of the documentation of this
// repository, since an example that does not lex is shown with no colors.
func TestPageRepositoryExamplesLex(t *testing.T) {
	d := pageRepoDocs(t)

	examples := 0
	var faults []string
	// lex checks the b3 blocks of the thing with the id, at any depth.
	var lex func(id string, blocks []*model.Block)
	lex = func(id string, blocks []*model.Block) {
		for _, b := range blocks {
			for _, item := range b.Items {
				lex(id, item)
			}
			if b.T != model.BlockCode || b.Lang != "b3" {
				continue
			}
			examples++
			_, err := parser.Tokens([]byte(b.Text))
			if err != nil {
				faults = append(faults, fmt.Sprintf("%s: %v:\n%s", id, err, b.Text))
			}
		}
	}

	for _, p := range d.Packages {
		lex(p.ID, p.Doc)
	}
	for _, e := range d.Entities {
		lex(e.ID, e.Doc)
		for _, o := range e.Overloads {
			lex(e.ID, o.Note)
		}
	}
	for _, topic := range d.Topics {
		lex(topic.ID, topic.Doc)
	}

	// A walk that finds no example would pass whatever the examples are.
	require.Positive(t, examples, "no b3 block was found")
	require.Empty(t, faults, "examples that do not lex:\n%s", strings.Join(faults, "\n"))
}
