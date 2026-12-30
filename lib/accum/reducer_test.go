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
	btesting.RunSubO(t, `pick`, `
		var r = accum.pick(.x, sum)
		var one = accum.Accum()
		var two = accum.Accum()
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

// The reducer that pick returns is written in Go and checks its arguments by
// hand: called with anything but one accumulator, it fails with the argument
// errors of a stub, which a try does not catch.
func TestReducerArgumentErrors(t *testing.T) {
	btesting.RunSubErr(t, `no_args`, `
		var r = accum.pick(.x, sum)
		r()
	`, stub.ErrInsufficientArgs)

	btesting.RunSubErr(t, `not_an_accumulator`, `
		var r = accum.pick(.x, sum)
		r(5)
	`, stub.ErrInvalidArg)

	btesting.RunSubErr(t, `too_many_args`, `
		var r = accum.pick(.x, sum)
		r(accum.Accum(), 1)
	`, stub.ErrTooManyArgs)

	btesting.RunSubErr(t, `not_catchable`, `
		var r = accum.pick(.x, sum)
		try {
			r(5)
		} catch e {
			print("caught")
		}
	`, stub.ErrInvalidArg)
}

// A reducer returns the accumulator that it sets up. The reducer that pick
// returns does too.
func TestReducerReturnsItsAccumulator(t *testing.T) {
	btesting.RunSubO(t, `pick`, `
		var p = accum.pick(.x, sum)
		var acc = accum.Accum()
		print(p(acc) == acc)
	`, `true`)
}
