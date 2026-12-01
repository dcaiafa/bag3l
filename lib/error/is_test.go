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
		print(error.is(C(), C), error.is(C(), B), error.is(C(), A), error.is(C(), error.Error))
	`, `true true true true`)

	btesting.RunSubO(t, "descendants_are_not_ancestors", types+`
		print(error.is(A(), B), error.is(B(), C), error.is(error.Error(), A))
	`, `false false false`)

	btesting.RunSubO(t, "unrelated_type", types+`
		print(error.is(C(), Other), error.is(Other(), A))
	`, `false false`)

	// A value that is not an error is not an error of any type, and that is not
	// a failure. A type is not an error either.
	btesting.RunSubO(t, "not_an_error", `
		print(error.is("text", error.Error), error.is(nil, error.Error), error.is(1, error.Error))
		print(error.is([1], error.Error), error.is(error.Error, error.Error))
	`, `
false false false
false false
`)

	btesting.RunSubO(t, "caught_error", types+`
		try {
			throw C("detail")
		} catch e {
			print(error.is(e, A), error.is(e, Other))
		}
	`, `true false`)
}
