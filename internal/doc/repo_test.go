package doc_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDocsCheck builds the documentation of this repository, as docgen does, and
// requires that it has no error (section 8.3 of specs/docs.md). It has warnings:
// most builtins are not documented yet.
func TestDocsCheck(t *testing.T) {
	_, diags := doc.Build("../..")

	var errs []string
	for _, d := range diags {
		if d.Severity == doc.Error {
			errs = append(errs, d.String())
		}
	}
	require.Emptyf(t, errs, "the documentation has errors:\n%s", strings.Join(errs, "\n"))
}

// TestEveryBuiltinHasAnExample requires that each function and constant of the
// library has an example of its own that names it. TestDocExamples compiles the
// examples against the packages that lib.RegisterAll registers, so the two tests
// together find a builtin that a spec declares and a program cannot use: nothing
// else checks that for every builtin.
func TestEveryBuiltinHasAnExample(t *testing.T) {
	docs, _ := doc.Build("../..")

	code := make(map[string]string) // By the id of the entity.
	for _, ex := range doc.Examples(docs) {
		code[ex.Where] += ex.Code + "\n"
	}

	var missing []string
	for _, e := range docs.Entities {
		if e.Kind != model.KindFunc && e.Kind != model.KindConst {
			continue
		}
		name := regexp.MustCompile(`\b` + regexp.QuoteMeta(e.Name) + `\b`)
		if !name.MatchString(code[e.ID]) {
			missing = append(missing, fmt.Sprintf("%s:%d: %s", e.Source.File, e.Source.Line, e.ID))
		}
	}
	require.Emptyf(t, missing, "no b3 example in the doc comment uses:\n%s", strings.Join(missing, "\n"))
}

// TestTypePagesMatchTheTypesOfTheLanguage requires that the pages of docs/types,
// but that of Any, which is not a type, and the constants of type Type that
// global declares are the same set. The constants take no doc comment, so
// nothing but their names ties them to their pages.
func TestTypePagesMatchTheTypesOfTheLanguage(t *testing.T) {
	const file = "lib/global/global.stubgen"

	src, err := os.ReadFile(filepath.Join("../..", file))
	require.NoError(t, err)
	spec, _ := doc.LoadSpec(file, "global", src)

	var constants []string
	for _, e := range spec.Entities {
		if e.Kind == model.KindConst && e.Type.Type == "Type" {
			constants = append(constants, e.Name)
		}
	}

	entries, err := os.ReadDir("../../docs/types")
	require.NoError(t, err)
	var pages []string
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".md")
		if ok && name != "Any" {
			pages = append(pages, name)
		}
	}

	require.NotEmpty(t, constants)
	for _, name := range constants {
		assert.Containsf(t, pages, name,
			"%s declares the type %s, which has no page docs/types/%s.md", file, name, name)
	}
	for _, name := range pages {
		assert.Containsf(t, constants, name,
			"docs/types/%s.md is the page of no type: %s has no constant %s of type Type",
			name, file, name)
	}
}
