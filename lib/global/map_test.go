package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestMap(t *testing.T) {
	btesting.RunSubO(t, "list", `
		print(map([1, 2, 3], &v -> v * 2) | List)
	`, `[2 4 6]`)

	// The iterator that map returns pulls from its input as it is consumed, and
	// closing it closes the input.
	btesting.RunSubO(t, "iterator_close", `
		var it = iterate([1, 2, 3, 4])
		it |
			map(&v -> v * 10) |
			take(2) |
			print_iter
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `
10
20
iter_closed=true
`)

	// nil is an empty iterator, as it is for every function that iterates.
	btesting.RunSubO(t, "nil", `
		print(map(nil, &v -> v) | List)
	`, `[]`)

	btesting.RunSubO(t, "empty", `
		print(map([], &v -> v) | List)
	`, `[]`)

	// The function receives every value that the iterator produces.
	btesting.RunSubO(t, "multiple_values", `
		print(enumerate(["a", "b"]) | map(&i, v -> f"{i}{v}") | List)
	`, `[0a 1b]`)
}
