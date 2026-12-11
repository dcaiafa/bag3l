package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

func TestAvg(t *testing.T) {
	// Values as arguments: an Int or a Float first, then any number of them. A
	// nil one is skipped.
	btesting.RunSubO(t, `args`, `print(avg(1, 2, 3, 4.5), avg(1.5, 2))`, `2.625 1.75`)
	btesting.RunSubO(t, `args_nil`, `print(avg(1, nil, 3), avg(2.5, nil))`, `2 2.5`)

	// One iterable argument: its values are averaged, and a nil one is skipped.
	btesting.RunSubO(t, `iter`, `print(avg([1, 2, 3, 4.5]))`, `2.625`)
	btesting.RunSubO(t, `iter_iterator`, `print(range(1, 5) | avg)`, `2.5`)
	btesting.RunSubO(t, `iter_nil_value`, `print(avg([1, nil, 3]))`, `2`)

	// The reducer form: reduce sets avg up as an accumulator, which skips nil.
	btesting.RunSubO(t, `reduce`, `reduce([1, 2, 3, 4.5], avg) | print()`, `2.625`)
	btesting.RunSubO(t, `reduce_nil_value`, `print(reduce([1, nil, 3], avg))`, `2`)

	// With nothing added the result is nil: an empty list, nil as the only
	// argument, and a list of nils, in the iterator form and as a reducer.
	btesting.RunSubO(t, `nothing_added`, `
		print(avg([]), avg(nil), avg([nil, nil]))
		print(reduce([], avg), reduce(nil, avg), reduce([nil, nil], avg))
	`, `
<nil> <nil> <nil>
<nil> <nil> <nil>
`)

	// A value that is not an Int or a Float, from an iterator or added to an
	// accumulator, is a plain error that names the function and the type it
	// got: a fault, which a try does not catch.
	btesting.RunSubFault(t, `err_iter_not_num`, `
		try {
			avg([1, 2, "foo", 4.5])
		} catch e {
			print(e.message)
		}
	`, `avg: expected Int or Float, got str`)
	btesting.RunSubFault(t, `err_reduce_not_num`, `
		try {
			reduce(["a"], avg)
		} catch e {
			print(e.message)
		}
	`, `avg: expected Int or Float, got str`)

	// A call that matches no form is an argument error, which a try does not
	// catch.
	runSubArgErr(t, `err_not_iterable`, `avg("foo")`, stub.ErrInvalidArg)
	runSubArgErr(t, `err_no_args`, `avg()`, stub.ErrInsufficientArgs)

	// In the values form the check of the arguments after the first is made by
	// avg, and gives the same error. Its index is the position of the argument
	// in the call.
	t.Run(`err_args_not_num`, func(t *testing.T) {
		m := vm.NewVM(btesting.CompileSource(t, `
			try {
				avg(1, "a")
			} catch e {
				print("caught")
			}
		`))
		err := m.Run(nil)
		require.ErrorIs(t, err, stub.ErrInvalidArg)
		require.ErrorContains(t, err, "at index 1")
	})
}
