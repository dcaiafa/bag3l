package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

// The map that hist returns has no order, so the tests read it by key.
func TestHist(t *testing.T) {
	// One iterable argument: its values are counted. A nil value is counted
	// like any other.
	btesting.RunSubO(t, `iter`, `
		var h = hist(["a", "b", "a"])
		var h2 = hist(iterate([1, 1, 2]))
		print(h.a, h.b, len(h), h2[1], h2[2], len(h2))
	`, `2 1 2 2 1 2`)
	btesting.RunSubO(t, `iter_nil_value`, `
		var h = hist([nil, nil, 1])
		print(h[nil], h[1], len(h))
	`, `2 1 2`)
	btesting.RunSubO(t, `iter_empty`, `print(hist([]))`, `{}`)

	// nil is an empty iterator, and also a new accumulator that ends at once.
	btesting.RunSubO(t, `nil`, `print(hist(nil), hist(nil, nil))`, `{} {}`)

	// Accumulator form: hist(nil, v) starts one, hist(accum, v) counts a value,
	// and hist(accum, nil) ends it with the map of the counts.
	btesting.RunSubO(t, `accum`, `
		var a = hist(nil, "x")
		a = hist(a, "y")
		a = hist(a, "x")
		var h = hist(a, nil)
		print(type(a), h.x, h.y, len(h))
	`, `histogram 2 1 2`)

	// map_reduce ends the accumulation with hist(accum, nil).
	btesting.RunSubO(t, `map_reduce`, `
		var res = map_reduce([{g: "a", x: 1}, {g: "a", x: 2}, {g: "a", x: 2}, {g: "b", x: 1}],
			".g", [{ reduce: hist, pick: .x }])
		print(res.a[0][1], res.a[0][2], len(res.a[0]), res.b[0][1], len(res.b[0]))
	`, `1 2 2 1 1`)

	// reduce ends with hist(accum), which is the iterator form and rejects the
	// accumulator: only an empty input works through reduce.
	btesting.RunSubO(t, `reduce_empty`, `print(reduce([], hist))`, `{}`)
	btesting.RunSubErr(t, `err_reduce`, `reduce([1, 1, 2], hist)`, stub.ErrInvalidArg)

	btesting.RunSubErr(t, `err_no_args`, `hist()`, stub.ErrInsufficientArgs)
	btesting.RunSubErr(t, `err_too_many_args`, `hist([1], 2, 3)`, stub.ErrTooManyArgs)
	btesting.RunSubErr(t, `err_accum_type`, `hist(1, 2)`, stub.ErrInvalidArg)
	btesting.RunSubErr(t, `err_not_iterable`, `hist(1)`, stub.ErrInvalidArg)

	// The argument errors are not recoverable: a try does not catch them.
	btesting.RunSubErr(t, `err_not_catchable`, `
		try {
			hist()
		} catch e {
			print("caught")
		}
	`, stub.ErrInsufficientArgs)
}
