package render_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// TestPageRepository renders every thing of the documentation of this repository,
// as docgen builds it, plain at the widths of 80 and 40, and checks only that no
// page is empty and that no Prose line is wider than the width: the documentation
// changes too often for golden files (section 11 of specs/doc_cli.md). Every kind of
// thing is in it, so a page of each is rendered.
func TestPageRepository(t *testing.T) {
	d, diags := doc.Build("../../..")
	var errs []string
	for _, diag := range diags {
		if diag.Severity == doc.Error {
			errs = append(errs, diag.String())
		}
	}
	require.Empty(t, errs, "the documentation has errors:\n%s", strings.Join(errs, "\n"))

	index := lookup.New(d)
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
