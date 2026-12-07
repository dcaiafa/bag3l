package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestFlatten(t *testing.T) {
	btesting.RunSubO(t, "simple", "[[1,2,3],4,[5,6]]|flatten|list.into|print", "[1 2 3 4 5 6]")
	btesting.RunSubO(t, "empty", "[]|flatten|list.into|print", "[]")
	btesting.RunSubErr(t, "usage", "123|flatten|list.into|print", nil)

	// nil is an empty iterator, as it is for every function that iterates.
	btesting.RunSubO(t, "nil", "flatten(nil)|list.into|print", "[]")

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
