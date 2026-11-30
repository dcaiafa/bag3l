package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestFirst(t *testing.T) {
	btesting.RunSubO(t, "list", `
		print(first([10, 20, 30]))
	`, `10`)

	// first closes the iterator that it takes the value from.
	btesting.RunSubO(t, "iterator", `
		var it = range(1, 4)
		print(first(it))
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `
1
iter_closed=true
`)

	// A call whose result is discarded asks for no values.
	btesting.RunSubO(t, "statement", `
		var it = range(1, 4)
		first(it)
		first([])
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `iter_closed=true`)

	// nil is an empty iterator, as it is for every function that iterates.
	btesting.RunSubO(t, "nil", `
		print(first(nil))
	`, `<nil>`)

	btesting.RunSubO(t, "empty", `
		print(first([]))
	`, `<nil>`)

	// An empty iterator gives nil for every value that the caller asks for.
	btesting.RunSubO(t, "empty_every_value", `
		var a, b, c = first([])
		print(a, b, c)
	`, `<nil> <nil> <nil>`)

	// An iterator that produces several values gives all of them.
	btesting.RunSubO(t, "multiple_values", `
		var i, v = first(enumerate(["a", "b"]))
		print(i, v)
	`, `0 a`)
}
