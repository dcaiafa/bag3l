package parser_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/errlogger"
	"github.com/dcaiafa/bag3l/internal/stub/ast"
	parser "github.com/dcaiafa/bag3l/internal/stub/parser2"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/stretchr/testify/require"
)

// parseAndCheck parses a stubgen file and runs the Check pass on it, as the
// generator does, and returns the first error of either.
func parseAndCheck(t *testing.T, src string) error {
	t.Helper()
	l := errlogger.NewErrLoggerBase(&errlogger.ConsoleErrLogger{})
	unit, err := parser.Parse("test.stubgen", []byte(src), l)
	if err != nil {
		return err
	}
	ctx := ast.NewContext(l)
	unit.RunPass(ctx, ast.Check)
	return ctx.Error()
}

// The only variadic return is "...Any", and it cannot be combined with other
// return types. Any other shape is an error, not silently accepted.
func TestVariadicReturnShape(t *testing.T) {
	tests := []struct {
		name    string
		decls   string
		wantErr string // empty when the declarations are valid.
	}{
		// Nothing ends a declaration, so this also checks that a variadic return
		// is followed by another func without trouble.
		{"valid", "func f() ...Any\nfunc g() Int", ""},
		{"not_any", "func f() ...Str", "must be ...Any"},
		{"nilable", "func f() ...Any?", "must be ...Any"},
		{"with_other_returns", "func f() (Int, ...Any)", "Unexpected"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := parseAndCheck(t, "package \"p\"\n"+tc.decls+"\n")
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

// parse parses a stubgen file, without the Check pass, and requires it to
// parse.
func parse(t *testing.T, src string) *ast.Unit {
	t.Helper()
	l := errlogger.NewErrLoggerBase(&errlogger.ConsoleErrLogger{})
	unit, err := parser.Parse("test.stubgen", []byte(src), l)
	require.NoError(t, err)
	return unit
}

// decl returns the i-th declaration of unit, as a T.
func decl[T ast.AST](t *testing.T, unit *ast.Unit, i int) T {
	t.Helper()
	d, ok := unit.Decls[i].(T)
	require.True(t, ok, "declaration %d is a %T", i, unit.Decls[i])
	return d
}

// pos is a position in the file that parse parses.
func pos(line, col int) token.Pos {
	return token.Pos{Filename: "test.stubgen", Line: line, Col: col}
}

// A doc comment is on every kind of declaration that has one, and on a struct
// field. Each declaration has the position of its first token. An import has
// no doc. A doc is the doc of one declaration: the first that starts on the line
// after it.
func TestDocOnEachDeclaration(t *testing.T) {
	unit := parse(t, `// The package.
package "p"

// A constant.
// Second line.
const C Int = "1"

// An import has no doc.
import gotime "time"

// A type.
type T *T

// A struct.
struct S {
  // The first field.
  a Int
  b Int
}

// A function.
func f()

// A struct on one line: the doc is not also the doc of its field.
struct U { x Int }
`)

	require.Equal(t, &ast.Doc{Text: "The package.", Pos: pos(1, 1)}, unit.Doc)
	require.Equal(t, pos(2, 1), unit.Pos)

	c := decl[*ast.ConstDecl](t, unit, 0)
	require.Equal(t, &ast.Doc{Text: "A constant.\nSecond line.", Pos: pos(4, 1)}, c.Doc)
	require.Equal(t, pos(6, 1), c.Pos)

	i := decl[*ast.ImportDecl](t, unit, 1)
	require.Equal(t, pos(9, 1), i.Pos)

	ty := decl[*ast.TypeDecl](t, unit, 2)
	require.Equal(t, &ast.Doc{Text: "A type.", Pos: pos(11, 1)}, ty.Doc)
	require.Equal(t, pos(12, 1), ty.Pos)

	s := decl[*ast.StructDecl](t, unit, 3)
	require.Equal(t, &ast.Doc{Text: "A struct.", Pos: pos(14, 1)}, s.Doc)
	require.Equal(t, pos(15, 1), s.Pos)
	require.Len(t, s.Fields, 2)
	require.Equal(t, &ast.Doc{Text: "The first field.", Pos: pos(16, 3)}, s.Fields[0].Doc)
	require.Equal(t, pos(17, 3), s.Fields[0].Pos)
	require.Nil(t, s.Fields[1].Doc)
	require.Equal(t, pos(18, 3), s.Fields[1].Pos)

	f := decl[*ast.FuncDecl](t, unit, 4)
	require.Equal(t, &ast.Doc{Text: "A function.", Pos: pos(21, 1)}, f.Doc)
	require.Equal(t, pos(22, 1), f.Pos)

	u := decl[*ast.StructDecl](t, unit, 5)
	require.Equal(t, "A struct on one line: the doc is not also the doc of its field.", u.Doc.Text)
	require.Nil(t, u.Fields[0].Doc)
}

// A blank line between a comment and a declaration means the comment is not
// its doc. An empty comment line (`//`) does not end a doc.
func TestBlankLineEndsDoc(t *testing.T) {
	unit := parse(t, `// A header, not the doc of the package.

// The package.
package "p"

// Not the doc of f.

func f()

// The doc of g.
//
// Second paragraph.
func g()
`)

	require.Equal(t, "The package.", unit.Doc.Text)
	require.Nil(t, decl[*ast.FuncDecl](t, unit, 0).Doc)
	require.Equal(t, "The doc of g.\n\nSecond paragraph.", decl[*ast.FuncDecl](t, unit, 1).Doc.Text)
}

// A comment that follows a token on its line is a trailing comment: never a
// doc, and not part of the doc that follows it.
func TestTrailingCommentIsNotDoc(t *testing.T) {
	unit := parse(t, `package "p"
func f() // Trailing, not the doc of g.
func g()
func h() // Trailing, not part of the doc of i.
// The doc of i.
func i()
`)

	require.Nil(t, decl[*ast.FuncDecl](t, unit, 0).Doc)
	require.Nil(t, decl[*ast.FuncDecl](t, unit, 1).Doc)
	require.Nil(t, decl[*ast.FuncDecl](t, unit, 2).Doc)
	require.Equal(t, "The doc of i.", decl[*ast.FuncDecl](t, unit, 3).Doc.Text)
}

// A comment between two overloads is the doc of the second.
func TestDocBetweenOverloads(t *testing.T) {
	unit := parse(t, `package "p"
func f(a Int)
// Note.
func f(a Str)
`)

	require.Nil(t, decl[*ast.FuncDecl](t, unit, 0).Doc)
	require.Equal(t, "Note.", decl[*ast.FuncDecl](t, unit, 1).Doc.Text)
}

// A "//" inside a quoted string and inside a backtick string, also at the
// start of a line of one, is part of the string.
func TestSlashesInStringsAreNotComments(t *testing.T) {
	unit := parse(t, "package \"p\"\n"+
		"const A Str = \"a // b\"\n"+
		"const B Str = `c // d\n"+
		"// e`\n"+
		"// The doc of f.\n"+
		"func f(s Str = \"http://x\")\n")

	require.Equal(t, "a // b", decl[*ast.ConstDecl](t, unit, 0).Value.Expr)
	require.Equal(t, "c // d\n// e", decl[*ast.ConstDecl](t, unit, 1).Value.Expr)
	f := decl[*ast.FuncDecl](t, unit, 2)
	require.Equal(t, "The doc of f.", f.Doc.Text)
	require.Equal(t, "http://x", f.Params[0].DefaultValue.Expr)
}

// `//` is the only comment: a `#` outside a string is a lexical error.
func TestHashIsStillAnError(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"own_line", "package \"p\"\n# note\n"},
		{"after_declaration", "package \"p\"\nfunc f() # note\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorContains(t, parseAndCheck(t, tc.src), "unexpected character '#'")
		})
	}
}

// A comment at the end of a file, with or without a final newline, documents
// nothing and is not an error. Neither is a file of only comments after
// `package`.
func TestCommentsAtEndOfFile(t *testing.T) {
	tests := []struct {
		name  string
		src   string
		decls int
	}{
		{"after_declaration", "package \"p\"\nfunc f()\n// The end.\n", 1},
		{"after_declaration_no_newline", "package \"p\"\nfunc f()\n// The end.", 1},
		{"only_comments", "package \"p\"\n// One.\n// Two.\n", 0},
		{"only_comments_no_newline", "package \"p\"\n// One.\n// Two.", 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			unit := parse(t, tc.src)
			require.Len(t, unit.Decls, tc.decls)
			if tc.decls == 1 {
				require.Nil(t, decl[*ast.FuncDecl](t, unit, 0).Doc)
			}
		})
	}
}

// A backtick string can span lines. A comment after its closing backtick is
// trailing, because the token before it ends on the comment's line, though it
// starts on an earlier one.
func TestCommentAfterMultiLineStringIsTrailing(t *testing.T) {
	unit := parse(t, "package \"p\"\n"+
		"const A Str = `a\n"+
		"b` // Trailing, not the doc of f.\n"+
		"func f()\n"+
		"const B Str = `a\n"+
		"b` // Trailing, not part of the doc of g.\n"+
		"// The doc of g.\n"+
		"func g()\n")

	require.Nil(t, decl[*ast.FuncDecl](t, unit, 1).Doc)
	require.Equal(t, "The doc of g.", decl[*ast.FuncDecl](t, unit, 3).Doc.Text)
}

// In a file with CRLF line ends, the "\r" is not part of a comment's text.
func TestDocInFileWithCRLF(t *testing.T) {
	unit := parse(t, "// The package.\r\n//\r\n// More.\r\npackage \"p\"\r\n"+
		"// The doc of f.\r\nfunc f()\r\n")

	require.Equal(t, "The package.\n\nMore.", unit.Doc.Text)
	require.Equal(t, "The doc of f.", decl[*ast.FuncDecl](t, unit, 0).Doc.Text)
}
