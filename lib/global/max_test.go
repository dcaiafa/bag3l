package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func TestMax(t *testing.T) {
	// Values as arguments. A nil one is skipped.
	btesting.RunSubO(t, `args`, `
		print(max(1, 5, 3), max(1.5, 2), max("a", "c", "b"))
	`, `5 2 c`)
	btesting.RunSubO(t, `args_nil`, `
		print(max(nil, 2, nil, 1), max(nil), max(nil, nil))
	`, `2 <nil> <nil>`)

	// One iterable argument: its values are compared, and a nil one is skipped.
	btesting.RunSubO(t, `iter`, `
		print(max([1, 5, 3]), max(range(1, 5)))
	`, `5 4`)
	btesting.RunSubO(t, `iter_nil`, `print(max([nil, 2, nil, 7]))`, `7`)
	btesting.RunSubO(t, `iter_empty`, `print(max([]))`, `<nil>`)

	// reduce calls max(nil, v), max(accum, v) and, at the end, max(accum).
	btesting.RunSubO(t, `reduce`, `print(reduce([4, 9, 2], max))`, `9`)
	btesting.RunSubO(t, `reduce_empty`, `print(reduce([], max))`, `<nil>`)

	// The usage error is max's own: it keeps its text, and a try catches it.
	btesting.RunSubO(t, `err_usage`, `
		try {
			max()
		} catch e {
			print(e.message)
		}
	`, `invalid usage. Expected: max(int|float...) or max(iter)`)

	// The comparison errors are returned as they are.
	btesting.RunSubErr(t, `err_args_not_comparable`, `max(1, "a")`, vm.ErrOperationNotSupported)
	btesting.RunSubErr(t, `err_iter_not_comparable`, `max([1, "a"])`, vm.ErrOperationNotSupported)
}
