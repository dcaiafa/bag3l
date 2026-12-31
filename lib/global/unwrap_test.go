package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestUnwrap(t *testing.T) {
	// A type with no new holds the very argument of the call.
	btesting.RunSubO(t, "argument", `
		var T = Type("T")
		var l = [1]
		print(unwrap(T(l)) == l, unwrap(T("s")), unwrap(T(nil)))
	`, `true s <nil>`)

	btesting.RunSubO(t, "result_of_new", `
		var T = Type("T", {new: func(a, b) { return a + b }})
		print(unwrap(T(1, 2)))
	`, `3`)

	btesting.RunSubO(t, "content_can_change", `
		var T = Type("T", {new: func() { return {} }})
		var v = T()
		unwrap(v).x = 1
		print(unwrap(v))
	`, `{x: 1}`)

	btesting.RunSubO(t, "payload_of_a_type", `
		var A = Type("A")
		var B = Type("B")
		var v = B(A(1))
		print(type_of(unwrap(v)), unwrap(unwrap(v)))
	`, `A 1`)

	for _, tt := range []struct{ name, val, typ string }{
		{"int", `1`, "Int"},
		{"str", `"s"`, "Str"},
		{"map", `{}`, "Map"},
		{"func", `print`, "Func"},
		{"type_of_a_program", `Type("T")`, "Type"},
		{"error", `error.NotFound()`, "error.NotFound"},
	} {
		btesting.RunSubFault(t, tt.name, `
			import "error"
			try {
				unwrap(`+tt.val+`)
			} catch {
				print("caught")
			}
		`, "unwrap: "+tt.typ+" was not created by a program")
	}

	btesting.RunSubFault(t, "nil", `
		unwrap(nil)
	`, "invalid argument at index 0")

	btesting.RunSubFault(t, "no_argument", `
		unwrap()
	`, "not enough arguments")

	btesting.RunSubFault(t, "two_arguments", `
		unwrap(1, 2)
	`, "too many arguments")
}
