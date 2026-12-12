package parser_test

import (
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/ast"
	"github.com/dcaiafa/bag3l/internal/parser"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/stretchr/testify/require"
)

// The tests in this file are about the `$name` identifier: the debugger
// pseudo-variables a debugger expression may name, and the lexical error `$name`
// is everywhere else.

// diagLogger collects the diagnostics a parse reports.
type diagLogger struct {
	diags []string
}

func (l *diagLogger) Failf(pos token.Pos, msg string, args ...interface{}) {
	l.diags = append(l.diags, pos.String()+": "+fmt.Errorf(msg, args...).Error())
}

func (l *diagLogger) Detailf(pos token.Pos, msg string, args ...interface{}) {
	l.diags = append(l.diags, pos.String()+": "+fmt.Errorf(msg, args...).Error())
}

// parseOrdinary parses text as a program with ParseUnit.
func parseOrdinary(text string) (*ast.Unit, []string, error) {
	var logger diagLogger
	unit, err := parser.ParseUnit("x.b3", []byte(text), &logger)
	return unit, logger.diags, err
}

// parseEval parses text as a debugger expression in which pseudoVars may be used.
func parseEval(text string, pseudoVars ...string) (*ast.Unit, []string, error) {
	var logger diagLogger
	unit, err := parser.ParseEvalUnit("<eval>", []byte(text), pseudoVars, &logger)
	return unit, logger.diags, err
}

// TestDollarIsStillALexicalErrorInOrdinaryPrograms pins what the parser says
// about a `$name` in a program. These are the messages and positions the parser
// had before the grammar had `$name`, taken from the compiler of that time: only
// the first error is ever reported, whether it is a lexical error or a syntax
// error, and a lexical error is at the `$` and has the same text for every name.
func TestDollarIsStillALexicalErrorInOrdinaryPrograms(t *testing.T) {
	const dollar = "unexpected character '$'"

	tests := []struct {
		name string
		text string
		want string
	}{
		{"name", "print($ret)", "x.b3:1:7: " + dollar},
		{"lone dollar", "print($)", "x.b3:1:7: " + dollar},
		{"digit", "print($1)", "x.b3:1:7: " + dollar},
		{"first token", "$a", "x.b3:1:1: " + dollar},
		{"second line", "print(1)\n$a", "x.b3:2:1: " + dollar},
		{"in an expression", "x = 1 $ 2", "x.b3:1:7: " + dollar},
		{"after a string", "print(\"a\" $ \"b\")\nprint(1)", "x.b3:1:11: " + dollar},
		{"first of two", "var a = $x\nvar b = $y\n", "x.b3:1:9: " + dollar},
		{"first of two on a line", "print(1 $x 2) var = =\nprint(3)", "x.b3:1:9: " + dollar},
		{"in a function", "func f() {\n  var a = $x\n}\nvar b = = 1\n", "x.b3:2:11: " + dollar},
		{"in an f-string", "print(f\"{$ret}\")", "x.b3:1:10: " + dollar},
		{"in an f-string, then text", "print(f\"a{$b}c\")\nprint(2)", "x.b3:1:11: " + dollar},
		{"in an f-string, after an operand", "print(f\"{1 $z \"}\")", "x.b3:1:12: " + dollar},
		{"in an exec expression", "print(e`echo $HOME {$x}`)", "x.b3:1:21: " + dollar},
		{"before an unterminated string", "print(1)\nprint(2 $q \"unterminated\nprint(3)", "x.b3:2:9: " + dollar},
		{"before a syntax error", "print($x)\nvar = =\n", "x.b3:1:7: " + dollar},
		{"after a syntax error", "var = =\nprint($x)\n", "x.b3:1:5: unexpected ASSIGN"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			unit, diags, err := parseOrdinary(test.text)
			require.Nil(t, unit)
			require.EqualError(t, err, test.want)
			require.Equal(t, []string{test.want}, diags)
		})
	}
}

// TestDollarInsideTextIsNotAToken checks that `$` is only special where an
// identifier could stand: strings, comments, and the literal parts of f-strings
// and exec expressions hold it as the ordinary character it is, in ordinary
// programs and in debugger expressions.
func TestDollarInsideTextIsNotAToken(t *testing.T) {
	texts := []string{
		`print("$ret")`,
		"print(`$ret`)",
		`print("a$")`,
		`print('$')`,
		"print(1) // $ret",
		"print(1) # $ret",
		`print(f"cost: $5 {1}")`,
		`print(f"$ret")`,
		"print(e`echo $HOME ${1}`)",
		"print(e`echo \"$x\" '$y'`)",
	}

	for _, text := range texts {
		t.Run(text, func(t *testing.T) {
			unit, diags, err := parseOrdinary(text)
			require.NoError(t, err)
			require.Empty(t, diags)
			require.NotNil(t, unit)

			unit, diags, err = parseEval(text, "$ret")
			require.NoError(t, err)
			require.Empty(t, diags)
			require.NotNil(t, unit)
		})
	}
}

// onlyExprStmt returns the expression of the one statement of unit.
func onlyExprStmt(t *testing.T, unit *ast.Unit) ast.Expr {
	t.Helper()
	require.Len(t, unit.Block, 1)
	stmt, ok := unit.Block[0].(*ast.ExprStmt)
	require.True(t, ok, "statement is a %T", unit.Block[0])
	return stmt.Expr
}

// simpleRefName requires e to be a reference to a variable, and returns its name.
func simpleRefName(t *testing.T, e ast.Expr) string {
	t.Helper()
	ref, ok := e.(*ast.SimpleRef)
	require.True(t, ok, "expression is a %T", e)
	return ref.ID.Str
}

func TestParseEvalUnitPseudoVariablesAreIdentifiers(t *testing.T) {
	vars := []string{"$ret", "$error"}

	t.Run("operand", func(t *testing.T) {
		unit, diags, err := parseEval("$ret + 1", vars...)
		require.NoError(t, err)
		require.Empty(t, diags)
		bin, ok := onlyExprStmt(t, unit).(*ast.BinaryExpr)
		require.True(t, ok)
		require.Equal(t, "$ret", simpleRefName(t, bin.Left))
	})

	t.Run("both", func(t *testing.T) {
		unit, _, err := parseEval("[$ret, $error]", vars...)
		require.NoError(t, err)
		lit, ok := onlyExprStmt(t, unit).(*ast.ArrayLiteral)
		require.True(t, ok)
		require.Len(t, lit.Block.Elements, 2)
		require.Equal(t, "$ret", simpleRefName(t, lit.Block.Elements[0].Val))
		require.Equal(t, "$error", simpleRefName(t, lit.Block.Elements[1].Val))
	})

	t.Run("member and index", func(t *testing.T) {
		unit, _, err := parseEval("$ret.name", vars...)
		require.NoError(t, err)
		access, ok := onlyExprStmt(t, unit).(*ast.MemberAccess)
		require.True(t, ok)
		require.Equal(t, "$ret", simpleRefName(t, access.Target))

		unit, _, err = parseEval("$ret[0]", vars...)
		require.NoError(t, err)
		index, ok := onlyExprStmt(t, unit).(*ast.IndexExpr)
		require.True(t, ok)
		require.Equal(t, "$ret", simpleRefName(t, index.Target))
	})

	t.Run("f-string", func(t *testing.T) {
		unit, diags, err := parseEval(`f"got {$ret} items, {$error}"`, vars...)
		require.NoError(t, err)
		require.Empty(t, diags)
		str, ok := onlyExprStmt(t, unit).(*ast.FormattedStringLiteral)
		require.True(t, ok)
		var names []string
		for _, part := range str.Parts {
			ref, ok := part.(*ast.SimpleRef)
			if ok {
				names = append(names, ref.ID.Str)
			}
		}
		require.Equal(t, []string{"$ret", "$error"}, names)
	})

	t.Run("exec expression", func(t *testing.T) {
		unit, diags, err := parseEval("e`echo {$ret}`", vars...)
		require.NoError(t, err)
		require.Empty(t, diags)
		exec, ok := onlyExprStmt(t, unit).(*ast.ExecExpr)
		require.True(t, ok)
		require.Equal(t, "$ret", simpleRefName(t, exec.Args[len(exec.Args)-1]))
	})

	t.Run("lambda", func(t *testing.T) {
		unit, diags, err := parseEval("(func() { return $ret * 2 })()", vars...)
		require.NoError(t, err)
		require.Empty(t, diags)
		_, ok := onlyExprStmt(t, unit).(*ast.FuncCallExpr)
		require.True(t, ok)

		unit, _, err = parseEval("&v -> v + $ret", vars...)
		require.NoError(t, err)
		_, ok = onlyExprStmt(t, unit).(*ast.AnonFuncExpr)
		require.True(t, ok)
	})

	t.Run("assignment target", func(t *testing.T) {
		// It parses. Refusing the assignment is for the compiler.
		unit, diags, err := parseEval("$ret = 1", vars...)
		require.NoError(t, err)
		require.Empty(t, diags)
		require.Len(t, unit.Block, 1)
		assign, ok := unit.Block[0].(*ast.AssignStmt)
		require.True(t, ok)
		lvalue, ok := assign.Lvalues[0].(*ast.SimpleRefLValue)
		require.True(t, ok)
		require.Equal(t, "$ret", lvalue.ID.Str)
	})

	t.Run("comment and string", func(t *testing.T) {
		unit, _, err := parseEval("x // $ret", vars...)
		require.NoError(t, err)
		require.Equal(t, "x", simpleRefName(t, onlyExprStmt(t, unit)))

		unit, _, err = parseEval(`"$ret"`, vars...)
		require.NoError(t, err)
		lit, ok := onlyExprStmt(t, unit).(*ast.LiteralExpr)
		require.True(t, ok)
		require.Equal(t, "$ret", lit.Val.Str)
	})

	t.Run("ends a statement like any identifier", func(t *testing.T) {
		unit, _, err := parseEval("$ret\n$error", vars...)
		require.NoError(t, err)
		require.Len(t, unit.Block, 2)
	})
}

func TestParseEvalUnitUnknownDebuggerVariables(t *testing.T) {
	tests := []struct {
		name string
		text string
		vars []string
		want string
	}{
		{"unknown", "$nope", []string{"$ret"}, "<eval>:1:1: unknown debugger variable $nope"},
		{"not allowed here", "$error + 1", []string{"$ret"}, "<eval>:1:1: unknown debugger variable $error"},
		{"lone dollar", "$", []string{"$ret"}, "<eval>:1:1: unknown debugger variable $"},
		{"digit", "$1", []string{"$ret"}, "<eval>:1:1: unknown debugger variable $1"},
		{"none allowed", "$ret", nil, "<eval>:1:1: unknown debugger variable $ret"},
		{"position", "x +\n  $nope", []string{"$ret"}, "<eval>:2:3: unknown debugger variable $nope"},
		{"after a good one", "$ret + $nope", []string{"$ret"}, "<eval>:1:8: unknown debugger variable $nope"},
		{"in an f-string", `f"{$nope}"`, []string{"$ret"}, "<eval>:1:4: unknown debugger variable $nope"},

		// The names the compiler uses for its own rewrites must stay out of reach.
		{"internal exec", "$exec", []string{"$ret"}, "<eval>:1:1: unknown debugger variable $exec"},
		{"internal global", "$global", []string{"$ret"}, "<eval>:1:1: unknown debugger variable $global"},
		{"internal format", "$format(1)", []string{"$ret"}, "<eval>:1:1: unknown debugger variable $format"},
		{"internal iter", "$iter", nil, "<eval>:1:1: unknown debugger variable $iter"},

		// The rest of the line is not looked at, as after any other lexical error.
		// If it were, the parser would report the token that follows the error
		// when the error is the first token of the text.
		{"rest of the line", "$nope + 1", []string{"$ret"}, "<eval>:1:1: unknown debugger variable $nope"},
		{"rest of the line, unterminated string", "$nope + \"abc", []string{"$ret"}, "<eval>:1:1: unknown debugger variable $nope"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			unit, diags, err := parseEval(test.text, test.vars...)
			require.Nil(t, unit)
			require.EqualError(t, err, test.want)
			require.Equal(t, []string{test.want}, diags)
		})
	}
}

// TestParseEvalUnitIsOtherwiseParseUnit checks that the debugger expression
// parser accepts and rejects what the ordinary one does, and says the same about
// it: only `$name` differs.
func TestParseEvalUnitIsOtherwiseParseUnit(t *testing.T) {
	texts := []string{
		"x + len(ys) + g",
		"x = 5",
		"x += 5",
		"x++",
		"a, b = 1, 2",
		"cfg.retries[0] = n + 1",
		"ys | map(&v -> v * 2)",
		"{a: 1}",
		"f\"hello {x}\"",
		".name",
		"x +",
		"x +\n  nosuch",
		"var z = 1",
		"1; 2",
		"(",
		"x = = 1",
	}

	for _, text := range texts {
		t.Run(text, func(t *testing.T) {
			_, ordinaryDiags, ordinaryErr := parseOrdinary(text)
			_, evalDiags, evalErr := parseEval(text, "$ret")

			require.Equal(t, ordinaryErr == nil, evalErr == nil)
			if ordinaryErr != nil {
				// Positions are in the text; only the file name differs.
				require.Len(t, evalDiags, len(ordinaryDiags))
				for i := range ordinaryDiags {
					require.Equal(t,
						ordinaryDiags[i][len("x.b3"):],
						evalDiags[i][len("<eval>"):])
				}
			}
		})
	}
}

// TestUnterminatedRawStringEndsTheInput checks that a raw string whose closing
// backquote is missing is not a way to hang the lexer: the input ends in it, and
// the lexer reports it at the opening backquote. (If this fails by never
// returning, that is the bug.)
func TestUnterminatedRawStringEndsTheInput(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string // The position of the error.
	}{
		{"call", "print(`abc", "1:7"},
		{"operand", "x + `", "1:5"},
		{"after a raw string", "`a` + `", "1:7"},
		{"several lines", "x + `abc\ndef\n", "1:5"},
		{"in an f-string", "f\"{`abc}\"", "1:4"},
		{"in a lambda", "(func() { return ` })()", "1:18"},
		{"alone", "`", "1:1"},
		{"with text", "`abc", "1:1"},
		{"after an expression", "x `", "1:3"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := parseOrdinary(test.text)
			_, _, evalErr := parseEval(test.text, "$ret")
			want := test.want + ": unexpected end of input"
			require.ErrorContains(t, err, want)
			require.ErrorContains(t, evalErr, want)
		})
	}
}

// TestEvalIntLiteralOutOfRange checks that a debugger expression reports an
// integer literal outside the range of an Int, like a program does.
func TestEvalIntLiteralOutOfRange(t *testing.T) {
	_, diags, err := parseEval("9223372036854775808")
	require.Error(t, err)
	require.Equal(t, []string{"<eval>:1:1: integer literal 9223372036854775808 is out of range"}, diags)

	_, diags, err = parseEval("-9223372036854775808")
	require.NoError(t, err)
	require.Empty(t, diags)
}
