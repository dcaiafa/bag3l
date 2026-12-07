package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

func TestSkipWhile(t *testing.T) {
	btesting.RunSubO(t, "basic", `
		[1, 2, 3, 4] |
			skip_while(&v -> v != 2) |
			print_iter
`, `
2
3
4
`)
	btesting.RunSubO(t, "close", `
  	var it = [1, 2, 3, 4] | iterate
		it |
			skip_while(&v -> v != 2) |
			take(1) |
			print_iter
		print(f"iter_closed={harness.is_iter_closed(it)}")
`, `
2
iter_closed=true
`)

	// nil is an empty iterator, as it is for every function that iterates.
	btesting.RunSubO(t, "nil", `
		print(nil | skip_while(&v -> true) | list.into)
	`, `[]`)

	btesting.RunSubO(t, "empty", `
		print([] | skip_while(&v -> true) | list.into)
	`, `[]`)

	// The third argument used to be ignored.
	btesting.RunSubErr(t, "too_many_args", `
		skip_while([1], &v -> true, 1)
	`, stub.ErrTooManyArgs)
}
