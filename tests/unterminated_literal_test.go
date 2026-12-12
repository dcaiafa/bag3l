package tests

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestUnterminatedLiteralAtEndOfInput checks that a literal the end of the input
// finds open is an error, where a string used to be dropped and the program
// before it ran. A string or a raw string is reported by the lexer at its opening
// quote; a format string or an exec literal is several tokens, and the parser
// reports the end of the input it did not expect.
func TestUnterminatedLiteralAtEndOfInput(t *testing.T) {
	for _, test := range []struct {
		name string
		prog string
		want string
	}{
		{"string", `print(1) "abc`, "main.b3:1:10: unexpected end of input"},
		{"empty string", `print(1) "`, "main.b3:1:10: unexpected end of input"},
		{"string on second line", "print(1)\nprint(2) \"abc", "main.b3:2:10: unexpected end of input"},
		{"raw string", "print(1) `abc", "main.b3:1:10: unexpected end of input"},
		{"regex", "print(1) r`abc", "main.b3:1:10: unexpected end of input"},
		{"string in format string", `x = f"x{"a`, "main.b3:1:9: unexpected end of input"},
		{"string in exec", "x = e`ls \"a", "main.b3:1:10: unexpected end of input"},
		{"format string", `x = f"abc`, "main.b3:1:10: unexpected EOF"},
		{"exec", "x = e`ls", "main.b3:1:9: unexpected EOF"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.EqualError(t, err, test.want)
		})
	}
}
