package accum_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

// TestReducerSetsUpManyAccumulators checks that the accumulators that one
// reducer value sets up share nothing: mapreduce calls one reducer once for
// each group. The values are added alternately, so that state shared between
// the accumulators shows in the results.
func TestReducerSetsUpManyAccumulators(t *testing.T) {
	btesting.RunSubO(t, `fold`, `
		var r = accum.fold(&a, v -> a + v)
		var one = accum.new()
		var two = accum.new()
		r(one)
		r(two)
		accum.add(one, 1)
		accum.add(two, 10)
		accum.add(one, 2)
		accum.add(two, 20)
		accum.add(one, 3)
		print(accum.result(one), accum.result(two))
	`, `6 30`)

	btesting.RunSubO(t, `pick`, `
		var r = accum.pick(.x, accum.fold(&a, v -> a + v))
		var one = accum.new()
		var two = accum.new()
		r(one)
		r(two)
		accum.add(one, { x: 1 })
		accum.add(two, { x: 10 })
		accum.add(one, { x: 2 })
		accum.add(two, { x: 20 })
		accum.add(one, { x: 3 })
		print(accum.result(one), accum.result(two))
	`, `6 30`)
}

// The reducers that fold and pick return are written in Go and check their
// arguments by hand: called with anything but one accumulator, they fail with
// the argument errors of a stub, which a try does not catch.
func TestReducerArgumentErrors(t *testing.T) {
	btesting.RunSubErr(t, `no_args`, `
		var r = accum.fold(&a, v -> a + v)
		r()
	`, stub.ErrInsufficientArgs)

	btesting.RunSubErr(t, `not_an_accumulator`, `
		var r = accum.fold(&a, v -> a + v)
		r(5)
	`, stub.ErrInvalidArg)

	btesting.RunSubErr(t, `too_many_args`, `
		var r = accum.pick(.x, accum.fold(&a, v -> a + v))
		r(accum.new(), 1)
	`, stub.ErrTooManyArgs)

	btesting.RunSubErr(t, `not_catchable`, `
		var r = accum.fold(&a, v -> a + v)
		try {
			r(5)
		} catch e {
			print("caught")
		}
	`, stub.ErrInvalidArg)
}

// A reducer returns the accumulator that it sets up. The reducers that fold
// and pick return do too.
func TestReducerReturnsItsAccumulator(t *testing.T) {
	btesting.RunSubO(t, `fold_and_pick`, `
		var f = accum.fold(&a, v -> a + v)
		var p = accum.pick(.x, f)
		var one = accum.new()
		var two = accum.new()
		print(f(one) == one, p(two) == two)
	`, `true true`)
}
