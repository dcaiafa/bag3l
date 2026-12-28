package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

// The map that hist returns keeps its counts in the order the values first
// appear, so the tests print it.
func TestHist(t *testing.T) {
	// One iterable argument: its values are counted.
	btesting.RunSubO(t, `iter`, `
		print(hist(["b", "a", "b", "c"]))
		print(hist(iterate([1, 1, 2])))
	`, `
{b: 2, a: 1, c: 1}
{[1]: 2, [2]: 1}
`)

	// A nil value is not counted.
	btesting.RunSubO(t, `iter_nil_value`, `print(hist([1, nil]))`, `{[1]: 1}`)

	// The reducer form: reduce sets hist up as an accumulator.
	btesting.RunSubO(t, `reduce`, `print(reduce([1, 1, 2], hist))`, `{[1]: 2, [2]: 1}`)
	btesting.RunSubO(t, `reduce_nil_value`, `
		print(reduce([nil, "a", nil, "a"], hist))
	`, `{a: 2}`)

	// With nothing added the result is an empty map: an empty list, nil as the
	// only argument, and a list of nils, in the iterator form and as a reducer.
	btesting.RunSubO(t, `nothing_added`, `
		print(hist([]), hist(nil), hist([nil, nil]))
		print(reduce([], hist), reduce(nil, hist), reduce([nil, nil], hist))
	`, `
{} {} {}
{} {} {}
`)

	// A call that matches no form is an argument error, which a try does not
	// catch.
	runSubArgErr(t, `err_no_args`, `hist()`, stub.ErrInsufficientArgs)
	runSubArgErr(t, `err_too_many_args`, `hist([1], 2, 3)`, stub.ErrTooManyArgs)
	runSubArgErr(t, `err_not_iterable`, `hist(1)`, stub.ErrInvalidArg)

	// A result is a snapshot: it does not change when more values are added,
	// and a change that the program makes to it is not seen by the
	// accumulator. Driven by hand, as a result can be asked for any number of
	// times (accum.result).
	btesting.RunSubO(t, `result_is_a_snapshot`, `
		var acc = accum.Accum()
		hist(acc)
		accum.add(acc, "x")
		accum.add(acc, "y")
		var first = accum.result(acc)
		accum.add(acc, "x")
		accum.add(acc, "z")
		var second = accum.result(acc)
		print(first, second)
		second["x"] = 99
		print(accum.result(acc))
	`, `
{x: 1, y: 1} {x: 2, y: 1, z: 1}
{x: 2, y: 1, z: 1}
`)
}
