package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func TestIterate(t *testing.T) {
	// An iterator comes back as it is, not as a copy: what is taken from one is
	// gone from the other.
	btesting.RunSubO(t, "iterator", `
		var it = range(1, 4)
		var same = iterate(it)
		next(it)
		var v, ok = next(same)
		print(v)
	`, `2`)

	// A list is iterated from its start by a new iterator on each call.
	btesting.RunSubO(t, "list", `
		var l = [1, 2, 3]
		print(list.into(iterate(l)), list.into(iterate(l)))
	`, `[1 2 3] [1 2 3]`)

	// nil is an empty iterator.
	btesting.RunSubO(t, "nil", `
		print(list.into(iterate(nil)))
	`, `[]`)

	btesting.RunSubO(t, "empty", `
		print(list.into(iterate([])))
	`, `[]`)

	// An iterator that was closed cannot be iterated again. The error is a fault,
	// which a try does not catch, so the program ends with it.
	btesting.RunSubErr(t, "closed", `
		var it = range(3)
		close(it)
		try {
			iterate(it)
		} catch e {
			print("caught")
		}
	`, vm.ErrIteratorClosed)
}
