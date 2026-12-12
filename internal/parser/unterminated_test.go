package parser_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The tests in this file are about a literal that the end of the input finds open.

// TestUnterminatedLiteralAtEndOfInput pins the lexical error for each kind of
// literal. The input has no line break after the literal, since a line break
// ends a string literal by itself (as an error of its own). The position is the
// start of the literal, except for the end of the input for a '{' that is still
// open in a format string or an exec literal.
func TestUnterminatedLiteralAtEndOfInput(t *testing.T) {
	const (
		str  = "unterminated string literal"
		raw  = "unterminated raw string literal"
		fstr = "unterminated format string literal"
		exec = "unterminated exec literal"
	)

	tests := []struct {
		name string
		text string
		want string
	}{
		{"string", `print(1) "abc`, "x.b3:1:10: " + str},
		{"empty string", `print(1) "`, "x.b3:1:10: " + str},
		{"string escape", `x = "a\n`, "x.b3:1:5: " + str},
		{"raw string", "print(1) `abc", "x.b3:1:10: " + raw},
		{"empty raw string", "print(1) `", "x.b3:1:10: " + raw},
		{"raw string lines", "x = `a\nb\n", "x.b3:1:5: " + raw},
		{"format string", `x = f"abc`, "x.b3:1:5: " + fstr},
		{"empty format string", `x = f"`, "x.b3:1:5: " + fstr},
		{"format string hole", `x = f"x{1`, "x.b3:1:5: " + fstr},
		{"format string after hole", `x = f"x{1}y`, "x.b3:1:5: " + fstr},
		{"string in format string hole", `x = f"x{"a`, "x.b3:1:9: " + str},
		{"format string in format string hole", `x = f"x{f"a`, "x.b3:1:9: " + fstr},
		{"exec", "x = e`ls", "x.b3:1:5: " + exec},
		{"exec hole", "x = e`ls {1", "x.b3:1:5: " + exec},
		{"exec double quote", "x = e`ls \"a", "x.b3:1:10: " + str},
		{"exec single quote", "x = e`ls 'a", "x.b3:1:10: " + str},
		{"format string in exec hole", "x = e`ls {f\"a", "x.b3:1:11: " + fstr},
		{"second line", "print(1)\nprint(2) \"abc", "x.b3:2:10: " + str},
		{"after a comment", "# note\n\"abc", "x.b3:2:1: " + str},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unit, diags, err := parseOrdinary(tt.text)
			require.Error(t, err)
			require.Nil(t, unit)
			require.Equal(t, []string{tt.want}, diags)
		})
	}
}

// TestUnterminatedLiteralInDebuggerExpression checks that a debugger expression
// is lexed the same way.
func TestUnterminatedLiteralInDebuggerExpression(t *testing.T) {
	_, diags, err := parseEval(`$ret + "abc`, "$ret")
	require.Error(t, err)
	require.Equal(t, []string{"<eval>:1:8: unterminated string literal"}, diags)
}

// TestLiteralAtEndOfInput checks that a literal that is closed at the end of the
// input, with no line break after it, is not an error.
func TestLiteralAtEndOfInput(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{"string", `print("abc")`},
		{"bare string", `"abc"`},
		{"raw string", "print(`abc`)"},
		{"regex", "r`abc`"},
		{"format string", `print(f"a{1}b")`},
		{"format string hole at end", `f"{1}"`},
		{"exec", "e`ls {1} \"a\" 'b'`"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unit, diags, err := parseOrdinary(tt.text)
			require.NoError(t, err)
			require.Empty(t, diags)
			require.NotNil(t, unit)
		})
	}
}

// A literal that is open at the end of the input does not hide the error before
// it: only the first error is reported.
func TestUnterminatedLiteralAfterAnotherError(t *testing.T) {
	_, diags, err := parseOrdinary("x = $y\n\"abc")
	require.Error(t, err)
	require.Equal(t, []string{"x.b3:1:5: unexpected character '$'"}, diags)
}
