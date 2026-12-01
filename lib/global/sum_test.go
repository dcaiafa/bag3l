package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func TestSum(t *testing.T) {
	// Values as arguments. A nil one is skipped.
	btesting.RunSubO(t, `args`, `
		print(sum(1, 2, 3.5), sum("a", "b"))
	`, `6.5 ab`)
	btesting.RunSubO(t, `args_nil`, `
		print(sum(nil, 2, nil, 1), sum(nil), sum(nil, nil))
	`, `3 <nil> <nil>`)

	// One iterable argument: its values are added, and a nil one is skipped.
	btesting.RunSubO(t, `iter`, `
		print(sum([1, 2, 3]), sum(range(1, 5)))
	`, `6 10`)
	btesting.RunSubO(t, `iter_nil`, `print(sum([nil, 2, nil, 3]))`, `5`)
	btesting.RunSubO(t, `iter_empty`, `print(sum([]))`, `<nil>`)

	// reduce calls sum(nil, v), sum(accum, v) and, at the end, sum(accum).
	btesting.RunSubO(t, `reduce`, `print(reduce([1, 2, 3], sum))`, `6`)
	btesting.RunSubO(t, `reduce_empty`, `print(reduce([], sum))`, `<nil>`)

	// The usage error is sum's own: it keeps its text, and a try catches it.
	// Legacy quirk, kept: the text is min's usage.
	btesting.RunSubO(t, `err_usage`, `
		try {
			sum()
		} catch e {
			print(e.message)
		}
	`, `invalid usage. Expected: min(int|float...) or min(iter)`)

	// The addition errors are returned as they are.
	btesting.RunSubErr(t, `err_args_not_addable`, `sum(1, "a")`, vm.ErrOperationNotSupported)
	btesting.RunSubErr(t, `err_iter_not_addable`, `sum([1, "a"])`, vm.ErrOperationNotSupported)
}
