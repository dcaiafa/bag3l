package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

func TestCount(t *testing.T) {
	// One iterable argument: its values are counted, but a nil one.
	btesting.RunSubO(t, `iter`, `
		print(count([1, nil, 3, 4]), count(range(5)), count(iterate(["a", "b"])))
	`, `3 5 2`)

	// The reducer form: reduce sets count up as an accumulator, which does not
	// count nil and is not ended by it.
	btesting.RunSubO(t, `reduce`, `print(reduce([1, "x", 2.5], count))`, `3`)
	btesting.RunSubO(t, `reduce_nil_value`, `print(reduce([1, nil, 3], count))`, `2`)

	// With nothing added the count is 0: an empty list, nil as the only
	// argument, and a list of nils, in the iterator form and as a reducer.
	btesting.RunSubO(t, `nothing_added`, `
		print(count([]), count(nil), count([nil, nil]))
		print(reduce([], count), reduce(nil, count), reduce([nil, nil], count))
	`, `
0 0 0
0 0 0
`)

	// count(any...) is gone: it takes an iterator or an accumulator, and any
	// other call is an argument error, which a try does not catch.
	runSubArgErr(t, `err_values`, `count(1, 2, 3)`, stub.ErrInvalidArg)
	runSubArgErr(t, `err_no_args`, `count()`, stub.ErrInsufficientArgs)
}
