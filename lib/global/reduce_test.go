package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/lib/accum"
)

func TestReduce(t *testing.T) {
	// A reducer written in bag3l: reduce calls it with a blank accumulator, and
	// adds every value to the accumulator that it sets up.
	btesting.RunSubO(t, "reducer", `
		func product(acc) {
			var p = 1
			return accum.setup(acc, func(v) { p = p * v }, & -> p)
		}
		print(reduce([2, 3, 4], product))
	`, `24`)

	// accum.fold turns a fold function into a reducer.
	btesting.RunSubO(t, "fold", `
		print(reduce([1, 2, 3], accum.fold(&a, v -> a + v)))
		print(reduce([1, 2, 3], accum.fold(&a, v -> a + v, 10)))
	`, `
6
16
`)

	// reduce closes the iterator that it consumes.
	btesting.RunSubO(t, "iterator_close", `
		var it = range(1, 5)
		print(reduce(it, group))
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `
[1 2 3 4]
iter_closed=true
`)

	// nil is an empty iterator, as it is for every function that iterates. The
	// reducer is still called: the result of nothing added is its own.
	btesting.RunSubO(t, "nil", `
		print(reduce(nil, accum.fold(&a, v -> a + v, 7)), reduce(nil, count))
	`, `7 0`)

	// A function that returns without setting up its accumulator is an error,
	// also when there is nothing to add.
	btesting.RunSubErr(t, "err_not_set_up", `
		reduce([1, 2], func(acc) { })
	`, accum.ErrNotSetUp)
	btesting.RunSubErr(t, "err_not_set_up_empty", `
		reduce([], func(acc) { })
	`, accum.ErrNotSetUp)

	// The reducer is not callable: an argument error, which a try does not
	// catch.
	runSubArgErr(t, "err_not_callable", `reduce([1], 5)`, stub.ErrInvalidArg)

	// The iterator is closed when the reducer fails, and its error reaches the
	// caller.
	btesting.RunSubO(t, "iterator_close_on_failure", `
		var it = range(1, 5)
		try {
			reduce(it, func(acc) { throw "reducer failed" })
		} catch e {
			print(e.message)
		}
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `
reducer failed
iter_closed=true
`)
}
