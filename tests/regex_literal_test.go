package tests

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRegexLiteral(t *testing.T) {
	RunSubO(t, "valid", "print(r`a+b`)", "a+b")
}

// An invalid regular expression is a compile error like any other, and must not
// leave the compiler to finish a function whose code is missing the literal.
func TestRegexLiteralInvalid(t *testing.T) {
	for name, prog := range map[string]string{
		"call argument": "print(r`(`)",
		"statement":     "var a = r`(`",
		"nested":        "func f() { return [r`a`, r`[`] }",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := compile(prog)
			require.ErrorContains(t, err, "Invalid regular expression")
		})
	}
}
