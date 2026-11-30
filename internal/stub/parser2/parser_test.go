package parser_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/errlogger"
	"github.com/dcaiafa/bag3l/internal/stub/ast"
	parser "github.com/dcaiafa/bag3l/internal/stub/parser2"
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
