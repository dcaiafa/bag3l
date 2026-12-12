package tests

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// TestIntLiteralRange checks that an integer literal outside the range of an Int
// is a compile error instead of being clamped. A minus or a plus in front of a
// literal is folded into it before the range is checked, so the minimum Int is
// valid although its magnitude alone is not.
func TestIntLiteralRange(t *testing.T) {
	RunSubO(t, "max", `print(9223372036854775807)`, "9223372036854775807")
	RunSubO(t, "negated max", `print(-9223372036854775807)`, "-9223372036854775807")
	RunSubO(t, "min", `print(-9223372036854775808)`, "-9223372036854775808")
	RunSubO(t, "min with space", `print(- 9223372036854775808)`, "-9223372036854775808")
	RunSubO(t, "min parenthesized", `print(-(9223372036854775808))`, "-9223372036854775808")
	RunSubO(t, "min in expression", `print(-9223372036854775808 + 1)`, "-9223372036854775807")
	RunSubO(t, "min assigned", "var x = -9223372036854775808\nprint(x)", "-9223372036854775808")

	for _, test := range []struct {
		name string
		prog string
		want string
	}{
		{"above max", `print(9223372036854775808)`, "main.b3:1:7: integer literal 9223372036854775808 is out of range"},
		{"far above max", `print(99999999999999999999)`, "main.b3:1:7: integer literal 99999999999999999999 is out of range"},
		{"negated far above max", `print(-9223372036854775809)`, "main.b3:1:7: integer literal -9223372036854775809 is out of range"},
		{"min magnitude without minus", `var x = 9223372036854775808`, "main.b3:1:9: integer literal 9223372036854775808 is out of range"},
		{"min magnitude with plus", `print(+9223372036854775808)`, "main.b3:1:8: integer literal 9223372036854775808 is out of range"},
		{"min magnitude subtracted", `print(1 - 9223372036854775808)`, "main.b3:1:11: integer literal 9223372036854775808 is out of range"},
		{"min negated twice", `print(-(-9223372036854775808))`, "main.b3:1:7: integer literal 9223372036854775808 is out of range"},
		{"first of two", "print(1)\nprint(9223372036854775808)\nprint(9223372036854775808)", "main.b3:2:7: integer literal 9223372036854775808 is out of range"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.EqualError(t, err, test.want)
		})
	}
}

// TestIntLiteralMinPositions checks that the minimum Int is valid in every
// position of the tree. A node that moves its children during the Rewrite pass
// must still run Rewrite on them, or the minus would not be folded before the
// range check.
func TestIntLiteralMinPositions(t *testing.T) {
	const minInt = "-9223372036854775808"

	RunSubO(t, "global var", "var x = "+minInt+"\nprint(x)", minInt)
	RunSubO(t, "local var", "func f() {\n\tvar x = "+minInt+"\n\treturn x\n}\nprint(f())", minInt)
	RunSubO(t, "param default", "!param n = "+minInt+";\nprint(n)", minInt)
	RunSubPO(t, "param default overridden", "!param n = "+minInt+";\nprint(n)",
		map[string]vm.Value{"n": vm.NewInt(3)}, "3")
	RunSubO(t, "compound assignment", "var x = 0\nx += "+minInt+"\nprint(x)", minInt)
	RunSubO(t, "for iterable", "for x in ["+minInt+"] {\n\tprint(x)\n}", minInt)
	RunSubO(t, "lambda body", "var f = &-> "+minInt+"\nprint(f())", minInt)
	RunSubO(t, "func lambda body", "var f = func() { return "+minInt+" }\nprint(f())", minInt)
	RunSubO(t, "return", "func f() {\n\treturn "+minInt+"\n}\nprint(f())", minInt)
	RunSubO(t, "call argument", "print("+minInt+")", minInt)
}

// TestUnaryFold checks the operators that are folded into a literal, and the
// ones that are rejected, or left for run time.
func TestUnaryFold(t *testing.T) {
	RunSubO(t, "minus minus int", `print(-(-5))`, "5")
	RunSubO(t, "minus minus minus int", `print(-(-(-5)))`, "-5")
	RunSubO(t, "minus minus float", `print(-(-2.5))`, "2.5")
	RunSubO(t, "plus minus", `print(+(-5))`, "-5")
	RunSubO(t, "minus plus", `print(-(+5))`, "-5")
	RunSubO(t, "minus char", `print(-'a')`, "-97")
	RunSubO(t, "plus string", `print(+"a")`, "a")
	RunSubO(t, "minus not a literal", "var x = 5\nprint(-x)", "-5")
	RunSubO(t, "minus of a sum", `print(-(1 + 2))`, "-3")

	for _, test := range []struct {
		name string
		prog string
		want string
	}{
		{"minus string", `print(-"a")`, "main.b3:1:7: cannot negate a Str"},
		{"minus bool", `print(-true)`, "main.b3:1:7: cannot negate a Bool"},
		{"minus nil", `print(-nil)`, "main.b3:1:7: cannot negate nil"},
		{"minus min", `print(-(-9223372036854775808))`, "main.b3:1:7: integer literal 9223372036854775808 is out of range"},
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

// TestMetaIntLiteralRange checks that a meta attribute, which is never folded,
// checks the range of its integer literal itself.
func TestMetaIntLiteralRange(t *testing.T) {
	_, err := compile("!param n {min: 9223372036854775808}\nprint(1)")
	require.ErrorContains(t, err, "integer literal 9223372036854775808 is out of range")
}
