package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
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
		print(min([3, 1, 5]), min(range(2, 5)), min(["b", "a", "c"]))
	`, `1 2 a`)
	btesting.RunSubO(t, `iter_nil`, `print(min([nil, 7, nil, 2]))`, `2`)
	btesting.RunSubO(t, `iter_empty`, `print(min([]))`, `<nil>`)

	// The reducer form: reduce sets min up as an accumulator, which skips nil.
	btesting.RunSubO(t, `reduce`, `
		print(reduce([4, 9, 2], min), reduce(["b", "c", "a"], min))
	`, `2 a`)
	btesting.RunSubO(t, `reduce_nil_value`, `print(reduce([4, nil, 2, nil], min))`, `2`)

	// With nothing added the result is nil: an empty list, nil as the only
	// argument, and a list of nils, in each form.
	btesting.RunSubO(t, `nothing_added`, `
		print(min([]), min(nil), min([nil, nil]))
		print(reduce([], min), reduce(nil, min), reduce([nil, nil], min))
	`, `
<nil> <nil> <nil>
<nil> <nil> <nil>
`)

	// An Int stays an Int.
	btesting.RunSubO(t, `int_stays_int`, `
		print(type_of(min(1, 2)), type_of(min([1, 2])), type_of(reduce([1, 2], min)))
	`, `Int Int Int`)

	// A call that matches no form is an argument error, which a try does not
	// catch.
	runSubArgErr(t, `err_no_args`, `min()`, stub.ErrInsufficientArgs)

	// The comparison errors are returned as they are.
	btesting.RunSubErr(t, `err_args_not_comparable`, `min(1, "a")`, vm.ErrOperationNotSupported)
	btesting.RunSubErr(t, `err_iter_not_comparable`, `min([1, "a"])`, vm.ErrOperationNotSupported)
}
