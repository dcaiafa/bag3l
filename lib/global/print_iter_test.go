package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestPrintIter(t *testing.T) {
	btesting.RunSubO(t, "iterator", `
		print_iter(range(3))
	`, `
0
1
2
`)

	// The values of an entry are printed on one line, separated by spaces.
	btesting.RunSubO(t, "iterator_multi_ret", `
		print_iter(enumerate(["a", "b", "c"]))
	`, `
0 a
1 b
2 c
`)

	btesting.RunSubO(t, "list", `
		[1, "two", 3.5, [4]] | print_iter
	`, `
1
two
3.5
[4]
`)

	btesting.RunSubO(t, "map", `
		print_iter({a: 1})
	`, `a 1`)

	// nil is an empty iterator, as it is for every function that iterates.
	btesting.RunSubO(t, "nil", `
		print_iter(nil)
		print("done")
	`, `done`)

	btesting.RunSubO(t, "empty", `
		print_iter([])
		print("done")
	`, `done`)

	btesting.RunSubErr(t, "not_iterable", `print_iter(42)`, nil)
	btesting.RunSubErr(t, "no_args", `print_iter()`, nil)

	// The source is closed when iterating it fails.
	btesting.RunSubO(t, "close_on_error", `
		var it = [1, 2, 3] | iterate
		try {
			it | map(func(v) {
				if v == 2 {
					throw "boom"
				}
				return v
			}) | print_iter
		} catch e {
			print("caught")
		}
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `
1
caught
iter_closed=true
`)
}
