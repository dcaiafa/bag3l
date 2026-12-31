package global_test

import (
	"runtime/debug"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestFlatten(t *testing.T) {
	btesting.RunSubO(t, "simple", "[[1,2,3],4,[5,6]]|flatten|List|print", "[1 2 3 4 5 6]")
	btesting.RunSubO(t, "empty", "[]|flatten|List|print", "[]")
	btesting.RunSubErr(t, "usage", "123|flatten|List|print", nil)

	// nil is an empty iterator, as it is for every function that iterates.
	btesting.RunSubO(t, "nil", "flatten(nil)|List|print", "[]")

	// The input can be an iterator, and so can its elements. Closing the result
	// closes the input and the element that is being flattened.
	btesting.RunSubO(t, "iterator_close", `
		var inner = range(1, 4)
		var outer = iterate([inner, [9]])
		flatten(outer) | take(1) | print_iter
		print(f"outer_closed={harness.is_iter_closed(outer)}")
		print(f"inner_closed={harness.is_iter_closed(inner)}")
`, `
1
outer_closed=true
inner_closed=true
`)
}

// Many values in a row that give nothing do not fill the stack of Go. Its limit
// is lowered so that a few hundred thousand are enough to show it, which is why
// this test cannot run in parallel with others.
func TestFlattenManyValuesThatGiveNothing(t *testing.T) {
	limit := debug.SetMaxStack(16 << 20)
	t.Cleanup(func() { debug.SetMaxStack(limit) })

	btesting.RunO(t, `
		func values() {
			for i in range(100000) {
				yield []
				yield nil
				yield {}
			}
			yield [1]
		}
		print(List(flatten(values())))
`, `[1]`)
}
