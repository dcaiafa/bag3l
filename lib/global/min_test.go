package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func TestMin(t *testing.T) {
	// Values as arguments. A nil one is skipped.
	btesting.RunSubO(t, `args`, `
		print(min(3, 1, 5), min(1.5, 2), min("b", "a", "c"))
	`, `1 1.5 a`)
	btesting.RunSubO(t, `args_nil`, `
		print(min(nil, 2, nil, 3), min(nil), min(nil, nil))
	`, `2 <nil> <nil>`)

	// One iterable argument: its values are compared, and a nil one is skipped.
	btesting.RunSubO(t, `iter`, `
		print(min([3, 1, 5]), min(range(2, 5)))
	`, `1 2`)
	btesting.RunSubO(t, `iter_nil`, `print(min([nil, 7, nil, 2]))`, `2`)
	btesting.RunSubO(t, `iter_empty`, `print(min([]))`, `<nil>`)

	// reduce calls min(nil, v), min(accum, v) and, at the end, min(accum).
	btesting.RunSubO(t, `reduce`, `print(reduce([4, 9, 2], min))`, `2`)
	btesting.RunSubO(t, `reduce_empty`, `print(reduce([], min))`, `<nil>`)

	// The usage error is min's own: it keeps its text, and a try catches it.
	btesting.RunSubO(t, `err_usage`, `
		try {
			min()
		} catch e {
			print(e.message)
		}
	`, `invalid usage. Expected: min(int|float...) or min(iter)`)

	// The comparison errors are returned as they are.
	btesting.RunSubErr(t, `err_args_not_comparable`, `min(1, "a")`, vm.ErrOperationNotSupported)
	btesting.RunSubErr(t, `err_iter_not_comparable`, `min([1, "a"])`, vm.ErrOperationNotSupported)
}
