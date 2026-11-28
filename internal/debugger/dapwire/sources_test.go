package dapwire_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// forbidden are the go-dap functions that the non-test code of the DAP stack must
// never use (docs/debugger_notes/S5.md section 10, item 3): the reader cannot
// be bounded (a fixed 4 MiB cap, a body allocated before it is read, an
// unbounded header line), and the writer makes two Write calls per message.
// dapwire.Reader and dapwire.Conn replace them.
var forbidden = map[string]bool{
	"ReadProtocolMessage":  true,
	"ReadBaseMessage":      true,
	"WriteProtocolMessage": true,
	"WriteBaseMessage":     true,
}

// forbiddenIn returns the forbidden identifiers that the source uses, with their
// positions. It looks at identifiers, not at text, so that a comment that says
// what must not be called is not a finding, and a call through an alias or a dot
// import is.
func forbiddenIn(t *testing.T, filename string, src any) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.SkipObjectResolution)
	require.NoError(t, err)

	var found []string
	ast.Inspect(file, func(n ast.Node) bool {
		ident, ok := n.(*ast.Ident)
		if ok && forbidden[ident.Name] {
			found = append(found, fset.Position(ident.Pos()).String()+": "+ident.Name)
		}
		return true
	})
	return found
}

// The non-test sources of dapwire and dapserver (and of the test support
// package, which would defeat the tests if it read frames with go-dap's reader)
// do not use go-dap's framing.
func TestNonTestSourcesDoNotUseGoDapFraming(t *testing.T) {
	dirs := []string{".", "../dapserver", "../dapserver/daptest"}
	checked := 0
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		require.NoError(t, err, dir)
		files := 0
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			files++
			path := filepath.Join(dir, name)
			require.Empty(t, forbiddenIn(t, path, nil), "%s uses go-dap's framing", path)
		}
		require.Positive(t, files, "no sources found in %s: the check looked in the wrong place", dir)
		checked += files
	}
	t.Logf("checked %d files", checked)
}

// The check itself finds a call, a dot import and an alias, and ignores a comment.
func TestForbiddenIdentifierCheckFindsWhatItShould(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want int
	}{
		{"a call", "package p\nimport \"github.com/google/go-dap\"\nfunc f() { dap.ReadProtocolMessage(nil) }\n", 1},
		{"a value", "package p\nimport \"github.com/google/go-dap\"\nvar w = dap.WriteProtocolMessage\n", 1},
		{"a dot import", "package p\nimport . \"github.com/google/go-dap\"\nfunc f() { ReadBaseMessage(nil) }\n", 1},
		{"an alias", "package p\nimport d \"github.com/google/go-dap\"\nfunc f() { d.WriteBaseMessage(nil, nil) }\n", 1},
		{"a comment", "package p\n// Never call dap.ReadProtocolMessage or WriteBaseMessage.\nfunc f() {}\n", 0},
		{"a string", "package p\nvar s = \"ReadBaseMessage\"\n", 0},
		{"nothing", "package p\nfunc f() {}\n", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Len(t, forbiddenIn(t, "x.go", tt.src), tt.want)
		})
	}
}
