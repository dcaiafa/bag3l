package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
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
		print(sum([1, 2, 3]), sum(range(1, 5)), sum(["a", "b"]))
	`, `6 10 ab`)
	btesting.RunSubO(t, `iter_nil`, `print(sum([nil, 2, nil, 3]))`, `5`)
	btesting.RunSubO(t, `iter_empty`, `print(sum([]))`, `<nil>`)

	// The reducer form: reduce sets sum up as an accumulator, which skips nil.
	btesting.RunSubO(t, `reduce`, `print(reduce([1, 2, 3], sum))`, `6`)
	btesting.RunSubO(t, `reduce_nil_value`, `print(reduce([1, nil, 3, nil], sum))`, `4`)

	// With nothing added the result is nil: an empty list, nil as the only
	// argument, and a list of nils, in each form.
	btesting.RunSubO(t, `nothing_added`, `
		print(sum([]), sum(nil), sum([nil, nil]))
		print(reduce([], sum), reduce(nil, sum), reduce([nil, nil], sum))
	`, `
<nil> <nil> <nil>
<nil> <nil> <nil>
`)

	// An Int stays an Int.
	btesting.RunSubO(t, `int_stays_int`, `
		print(type_of(sum(1, 2)), type_of(sum([1, 2])), type_of(reduce([1, 2], sum)))
	`, `Int Int Int`)

	// A call that matches no form is an argument error, which a try does not
	// catch: no arguments, and an iterator followed by more arguments, which
	// used to be ignored.
	runSubArgErr(t, `err_no_args`, `sum()`, stub.ErrInsufficientArgs)
	runSubArgErr(t, `err_iter_and_more`, `sum([1, 2, 3], 10)`, stub.ErrTooManyArgs)

	// The addition errors are returned as they are.
	btesting.RunSubErr(t, `err_args_not_addable`, `sum(1, "a")`, vm.ErrOperationNotSupported)
	btesting.RunSubErr(t, `err_iter_not_addable`, `sum([1, "a"])`, vm.ErrOperationNotSupported)
}
