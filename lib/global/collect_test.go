package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

func TestCollect(t *testing.T) {
	// collect is a reducer: it gathers the values in a list, in order.
	btesting.RunSubO(t, "reduce", `
		print(reduce([1, "a", 2.5], collect))
	`, `[1 a 2.5]`)

	// A nil value is not collected.
	btesting.RunSubO(t, "reduce_nil_value", `
		print(reduce([1, nil, 2], collect))
	`, `[1 2]`)

	// With nothing added the result is an empty list: an empty list, nil as
	// the iterator, and a list of nils.
	btesting.RunSubO(t, "nothing_added", `
		print(reduce([], collect), reduce(nil, collect), reduce([nil, nil], collect))
	`, `[] [] []`)

	// collect takes an accumulator only: any other call is an argument error.
	runSubArgErr(t, "err_not_accumulator", `collect([1])`, stub.ErrInvalidArg)
	runSubArgErr(t, "err_no_args", `collect()`, stub.ErrInsufficientArgs)

	// A result is a snapshot: it does not change when more values are added,
	// and a change that the program makes to it is not seen by the
	// accumulator. Driven by hand, as a result can be asked for any number of
	// times (accum.result).
	btesting.RunSubO(t, "result_is_a_snapshot", `
		var acc = accum.Accum()
		collect(acc)
		accum.add(acc, 1)
		accum.add(acc, 2)
		var first = accum.result(acc)
		accum.add(acc, 3)
		var second = accum.result(acc)
		print(first, second)
		second[0] = 99
		print(accum.result(acc))
	`, `
[1 2] [1 2 3]
[1 2 3]
`)
}
