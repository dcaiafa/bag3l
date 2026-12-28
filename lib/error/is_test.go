package error_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestIs(t *testing.T) {
	// A three-level hierarchy, C under B under A, and a type that is in none.
	const types = `
		var A = error.new("a")
		var B = error.new("b", A)
		var C = error.new("c", B)
		var Other = error.new("other")
	`

	btesting.RunSubO(t, "same_type_and_ancestors", types+`
		print(C() is C, C() is B, C() is A, C() is error.Error)
	`, `true true true true`)

	btesting.RunSubO(t, "descendants_are_not_ancestors", types+`
		print(A() is B, B() is C, error.Error() is A)
	`, `false false false`)

	btesting.RunSubO(t, "unrelated_type", types+`
		print(C() is Other, Other() is A)
	`, `false false`)

	// A value that is not an error is not an error of any type, and that is not
	// a failure. A type is not an error either.
	btesting.RunSubO(t, "not_an_error", `
		print("text" is error.Error, nil is error.Error, 1 is error.Error)
		print([1] is error.Error, error.Error is error.Error)
	`, `
false false false
false false
`)

	btesting.RunSubO(t, "caught_error", types+`
		try {
			throw C("detail")
		} catch e {
			print(e is A, e is Other)
		}
	`, `true false`)
}
