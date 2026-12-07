package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

func TestTakeUntil(t *testing.T) {
	btesting.RunSubO(t, "basic", `
		var it = [1, 2, 3, 4] |
			take_until(&v -> v == 2)
		it | print_iter
		print(f"iter_closed={harness.is_iter_closed(it)}")
`, `
1
2
iter_closed=true
`)
	btesting.RunSubO(t, "close", `
		var it = [1, 2, 3, 4] | iterate
		it |
			take_until(&v -> v == 3) |
			take(1) |
			print_iter
		print(f"iter_closed={harness.is_iter_closed(it)}")
`, `
1
iter_closed=true
`)

	// nil is an empty iterator, as it is for every function that iterates.
	btesting.RunSubO(t, "nil", `
		print(nil | take_until(&v -> true) | list.into)
	`, `[]`)

	btesting.RunSubO(t, "empty", `
		print([] | take_until(&v -> true) | list.into)
	`, `[]`)

	// The third argument used to be ignored.
	btesting.RunSubErr(t, "too_many_args", `
		take_until([1], &v -> true, 1)
	`, stub.ErrTooManyArgs)
}
