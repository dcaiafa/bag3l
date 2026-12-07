package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

func TestSkipUntil(t *testing.T) {
	btesting.RunSubO(t, "basic", `
		[1, 2, 3, 4, 5] |
			skip_until(&v -> v == 3) |
			print_iter
`, `
4
5
`)
	btesting.RunSubO(t, "close", `
  	var it = [1, 2, 3, 4, 5] | iterate
		it |
			skip_until(&v -> v == 3) |
			take(1) |
			print_iter
		print(f"iter_closed={harness.is_iter_closed(it)}")
`, `
4
iter_closed=true
`)

	// nil is an empty iterator, as it is for every function that iterates.
	btesting.RunSubO(t, "nil", `
		print(nil | skip_until(&v -> true) | list.into)
	`, `[]`)

	btesting.RunSubO(t, "empty", `
		print([] | skip_until(&v -> true) | list.into)
	`, `[]`)

	// The third argument used to be ignored.
	btesting.RunSubErr(t, "too_many_args", `
		skip_until([1], &v -> true, 1)
	`, stub.ErrTooManyArgs)
}
