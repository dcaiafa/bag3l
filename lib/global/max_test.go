package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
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
		print(max([1, 5, 3]), max(range(1, 5)), max(["b", "c", "a"]))
	`, `5 4 c`)
	btesting.RunSubO(t, `iter_nil`, `print(max([nil, 2, nil, 7]))`, `7`)
	btesting.RunSubO(t, `iter_empty`, `print(max([]))`, `<nil>`)

	// The reducer form: reduce sets max up as an accumulator, which skips nil.
	btesting.RunSubO(t, `reduce`, `
		print(reduce([4, 9, 2], max), reduce(["b", "c", "a"], max))
	`, `9 c`)
	btesting.RunSubO(t, `reduce_nil_value`, `print(reduce([4, nil, 9, nil], max))`, `9`)

	// With nothing added the result is nil: an empty list, nil as the only
	// argument, and a list of nils, in each form.
	btesting.RunSubO(t, `nothing_added`, `
		print(max([]), max(nil), max([nil, nil]))
		print(reduce([], max), reduce(nil, max), reduce([nil, nil], max))
	`, `
<nil> <nil> <nil>
<nil> <nil> <nil>
`)

	// An Int stays an Int.
	btesting.RunSubO(t, `int_stays_int`, `
		print(type_of(max(1, 2)), type_of(max([1, 2])), type_of(reduce([1, 2], max)))
	`, `Int Int Int`)

	// A call that matches no form is an argument error, which a try does not
	// catch.
	runSubArgErr(t, `err_no_args`, `max()`, stub.ErrInsufficientArgs)

	// The comparison errors are returned as they are.
	btesting.RunSubErr(t, `err_args_not_comparable`, `max(1, "a")`, vm.ErrOperationNotSupported)
	btesting.RunSubErr(t, `err_iter_not_comparable`, `max([1, "a"])`, vm.ErrOperationNotSupported)
}
