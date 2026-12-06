package accum_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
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
