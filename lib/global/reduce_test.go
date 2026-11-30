package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestReduce(t *testing.T) {
	// reduce calls the function with a nil accumulator and the first value, then
	// with the result of the last call and each value, and at the end with the
	// result alone. The result of that last call is the result of reduce.
	btesting.RunSubO(t, "list", `
		var r = reduce([10, 20], func(a, v) {
			print(a, v)
			if v == nil {
				return a
			}
			if a == nil {
				return v
			}
			return a + v
		})
		print(r)
	`, `
<nil> 10
10 20
30 <nil>
30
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

	// nil is an empty iterator, as it is for every function that iterates.
	btesting.RunSubO(t, "nil", `
		print(reduce(nil, func(a, v) {
			print(a, v)
			return "final"
		}))
	`, `
<nil> <nil>
final
`)

	// Nothing to reduce: only the last call is made.
	btesting.RunSubO(t, "empty", `
		print(reduce([], func(a, v) { return "final" }))
	`, `final`)

	btesting.RunSubErr(t, "usage", `
		reduce([1], 5)
	`, nil)
}
