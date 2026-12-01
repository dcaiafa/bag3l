package error_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestNew(t *testing.T) {
	// The package can be imported. The other tests use the import that every
	// builtin package gets.
	btesting.RunSubO(t, "import", `
		import "error"
		var T = error.new("failed")
		print(T.description)
	`, `failed`)

	btesting.RunSubO(t, "description", `
		var T = error.new("failed to parse")
		print(T.description == "failed to parse", error.Error.description == "")
	`, `true true`)

	// The parent is the root type unless there is one: omitted or nil.
	btesting.RunSubO(t, "default_parent", `
		print(error.new("t").parent == error.Error)
	`, `true`)

	btesting.RunSubO(t, "nil_parent", `
		print(error.new("t", nil).parent == error.Error)
	`, `true`)

	btesting.RunSubO(t, "parent", `
		var P = error.new("p")
		var C = error.new("c", P)
		print(C.parent == P, C.parent == error.Error)
	`, `true false`)

	// The root type has no parent. The field is the nil of the language: it
	// compares equal to nil.
	btesting.RunSubO(t, "root_has_no_parent", `
		print(error.Error.parent == nil)
	`, `true`)

	// Two types are the same type only if they are the same value.
	btesting.RunSubO(t, "identity", `
		var a = error.new("same")
		var b = error.new("same")
		print(a == a, a == b)
	`, `true false`)

	btesting.RunSubO(t, "string", `
		print(error.Error, error.new("failed to parse"))
	`, `error_type("") error_type("failed to parse")`)
}
