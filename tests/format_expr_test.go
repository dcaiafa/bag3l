package tests

import "testing"

func TestFormatExpr(t *testing.T) {
	RunSubO(t, "", `print(3.1415%.2f)`, "3.14")
	RunSubO(t, "int", `print(42%05d)`, "00042")
	RunSubO(t, "bool", `print(true%t)`, "true")
	RunSubO(t, "nil", `print(nil%v)`, "<nil>")
	RunSubO(t, "str", `print("abc"%s)`, "abc")
}
