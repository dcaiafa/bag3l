package tests

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestUnterminatedLiteralAtEndOfInput checks that a literal that the end of the
// input finds open is a lexical error, where it used to be dropped silently.
func TestUnterminatedLiteralAtEndOfInput(t *testing.T) {
	tests := []struct {
		name string
		prog string
		want string
	}{
		{"string", `print(1) "abc`, "main.b3:1:10: unterminated string literal"},
		{"raw string", "print(1) `abc", "main.b3:1:10: unterminated raw string literal"},
		{"format string", `var x = f"abc`, "main.b3:1:9: unterminated format string literal"},
		{"format string hole", `var x = f"a{1`, "main.b3:1:9: unterminated format string literal"},
		{"exec", "var x = e`ls", "main.b3:1:9: unterminated exec literal"},
		{"exec hole", "var x = e`ls {1", "main.b3:1:9: unterminated exec literal"},
		{"exec quote", "var x = e`ls \"a", "main.b3:1:14: unterminated string literal"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.EqualError(t, err, test.want)
		})
	}
}

// TestLiteralAtEndOfInputWithoutNewline checks that a literal that is closed is
// all right at the end of the input, with no line break after it.
func TestLiteralAtEndOfInputWithoutNewline(t *testing.T) {
	RunO(t, `print("abc")`, "abc")
	RunO(t, "print(`abc`)", "abc")
	RunO(t, `print(f"a{1}")`, "a1")
	RunO(t, "print(\"a\")\nprint(\"b\")", "a\nb")
}
