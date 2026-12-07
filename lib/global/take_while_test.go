package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestTakeWhile(t *testing.T) {
	btesting.RunSubO(t, "exclusive", `
		[1, 2, 3, 4] |
			take_while(&v -> v != 2) |
			print_iter
`, `
1
`)
	btesting.RunSubO(t, "inclusive", `
		[1, 2, 3, 4] |
			take_while(&v -> v != 2, true) |
			print_iter
`, `
1
2
`)
	btesting.RunSubO(t, "close", `
		var it = [1, 2, 3, 4] | iterate
		it |
			take_while(&v -> v != 2) |
			take(1) |
			print_iter
		print(f"iter_closed={harness.is_iter_closed(it)}")
`, `
1
iter_closed=true
`)

	// Passing false is what leaving out the third argument means.
	btesting.RunSubO(t, "explicit_exclusive", `
		[1, 2, 3, 4] |
			take_while(&v -> v != 2, false) |
			print_iter
`, `
1
`)

	// nil is an empty iterator, as it is for every function that iterates.
	btesting.RunSubO(t, "nil", `
		print(nil | take_while(&v -> true) | list.into)
	`, `[]`)

	btesting.RunSubO(t, "empty", `
		print([] | take_while(&v -> true) | list.into)
	`, `[]`)
}
