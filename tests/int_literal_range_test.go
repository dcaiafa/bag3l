package tests

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestIntLiteralRange checks that an integer literal outside the range of an Int
// is a compile error instead of being clamped, except for the magnitude of the
// minimum Int as the operand of a minus.
func TestIntLiteralRange(t *testing.T) {
	RunSubO(t, "max", `print(9223372036854775807)`, "9223372036854775807")
	RunSubO(t, "negated max", `print(-9223372036854775807)`, "-9223372036854775807")
	RunSubO(t, "min", `print(-9223372036854775808)`, "-9223372036854775808")
	RunSubO(t, "min with space", `print(- 9223372036854775808)`, "-9223372036854775808")
	RunSubO(t, "min in expression", `print(-9223372036854775808 + 1)`, "-9223372036854775807")
	RunSubO(t, "min assigned", "var x = -9223372036854775808\nprint(x)", "-9223372036854775808")

	for _, test := range []struct {
		name string
		prog string
		want string
	}{
		{"above max", `print(9223372036854775808)`, "main.b3:1:7: integer literal 9223372036854775808 is out of range"},
		{"far above max", `print(99999999999999999999)`, "main.b3:1:7: integer literal 99999999999999999999 is out of range"},
		{"negated far above max", `print(-9223372036854775809)`, "main.b3:1:8: integer literal 9223372036854775809 is out of range"},
		{"min magnitude without minus", `var x = 9223372036854775808`, "main.b3:1:9: integer literal 9223372036854775808 is out of range"},
		{"min magnitude parenthesized", `print(-(9223372036854775808))`, "main.b3:1:9: integer literal 9223372036854775808 is out of range"},
		{"min magnitude with plus", `print(+9223372036854775808)`, "main.b3:1:8: integer literal 9223372036854775808 is out of range"},
		{"min magnitude subtracted", `print(1 - 9223372036854775808)`, "main.b3:1:11: integer literal 9223372036854775808 is out of range"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.EqualError(t, err, test.want)
		})
	}
}

// TestIntLiteralRangeReportsInSourceOrder checks that the invalid literals are
// reported in source order, whichever way each of them is invalid, so that the
// error the compiler returns does not change from run to run.
func TestIntLiteralRangeReportsInSourceOrder(t *testing.T) {
	for _, test := range []struct {
		name string
		prog string
		want string
	}{
		{"same line", `print(9223372036854775808, 9223372036854775808)`, "main.b3:1:7: integer literal 9223372036854775808 is out of range"},
		{"two lines", "print(1)\nprint(9223372036854775808)\nprint(9223372036854775808)", "main.b3:2:7: integer literal 9223372036854775808 is out of range"},
		{"parenthesized after unclaimed", "print(9223372036854775808)\nprint(-(9223372036854775808))", "main.b3:1:7: integer literal 9223372036854775808 is out of range"},
		{"unclaimed after parenthesized", "print(-(9223372036854775808))\nprint(9223372036854775808)", "main.b3:1:9: integer literal 9223372036854775808 is out of range"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.EqualError(t, err, test.want)
		})
	}
}

// TestFloatLiteralRange checks that a float literal that overflows is a compile
// error. The lexer has no exponent, so only a very long literal can overflow.
func TestFloatLiteralRange(t *testing.T) {
	lit := "1" + strings.Repeat("0", 400) + ".0"
	_, err := compile("print(" + lit + ")")
	require.EqualError(t, err, "main.b3:1:7: float literal "+lit+" is out of range")
}
