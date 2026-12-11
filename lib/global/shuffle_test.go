package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

func TestShuffle(t *testing.T) {
	// The order is random, so all that is checked is that the result has the
	// same values: sorted, they are the ones that were given.
	btesting.RunSubO(t, "list", `
		print(sort(shuffle([3, 1, 2, 5, 4])))
	`, `[1 2 3 4 5]`)

	btesting.RunSubO(t, "iterator", `
		print(sort(shuffle(range(1, 6))))
	`, `[1 2 3 4 5]`)

	// nil is an empty iterator, like an empty list.
	btesting.RunSubO(t, "nil", `
		print(shuffle(nil))
	`, `[]`)

	btesting.RunSubO(t, "empty", `
		print(shuffle([]))
	`, `[]`)

	// A value that cannot be iterated is an error of shuffle itself: it has
	// no sentinel, so it is checked by its text. It is a fault, which a try does
	// not catch.
	btesting.RunSubFault(t, "not_iterable", `
		try {
			shuffle(5)
		} catch e {
			print(e.message)
		}
	`, `value of type "Int" is not iterable`)

	// shuffle takes the values alone. It used to ignore what came after.
	btesting.RunSubErr(t, "extra_argument", `shuffle([1], 2)`, stub.ErrTooManyArgs)
}
