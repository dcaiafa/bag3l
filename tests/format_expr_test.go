package tests

import "testing"

func TestFormatExpr(t *testing.T) {
	RunSubO(t, "", `print(3.1415%.2f)`, "3.14")
	RunSubO(t, "int", `print(42%05d)`, "00042")
	RunSubO(t, "bool", `print(true%t)`, "true")
	RunSubO(t, "nil", `print(nil%v)`, "<nil>")
	RunSubO(t, "str", `print("abc"%s)`, "abc")
}

// TestFormatExprEndOfLine checks that a format token at the end of a line ends
// the statement, like the last token of any other expression does.
func TestFormatExprEndOfLine(t *testing.T) {
	RunSubO(t, "var", "var x = 7\nvar t = x % 5d\nvar u = 1\nprint(t, u)", "    7 1")
	RunSubO(t, "assignment", "var t = 0\nt = 7%03d\nprint(t)", "007")
}
