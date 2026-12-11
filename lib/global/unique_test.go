package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestUnique(t *testing.T) {
	// unique returns its values in no particular order: they are sorted
	// here to compare them.
	btesting.RunSubO(t, "no_key", `
		print(sort(unique([3, 1, 3, 2, 1])))
	`, `[1 2 3]`)

	btesting.RunSubO(t, "iterator", `
		print(sort(unique(iterate([2, 1, 2]))))
	`, `[1 2]`)

	// With a key, the values that have the same key are one, and it is the
	// last of them that is returned.
	btesting.RunSubO(t, "path_expression_key", `
		var data = [{ k: 1, v: "a" }, { k: 1, v: "b" }, { k: 2, v: "c" }]
		print(sort(unique(data, ".k"), ".k"))
	`, `[{k: 1, v: "b"} {k: 2, v: "c"}]`)

	btesting.RunSubO(t, "function_key", `
		var data = [{ k: 1, v: "a" }, { k: 1, v: "b" }, { k: 2, v: "c" }]
		print(sort(unique(data, .k), ".k"))
	`, `[{k: 1, v: "b"} {k: 2, v: "c"}]`)

	// nil is an empty iterator, like an empty list.
	btesting.RunSubO(t, "nil", `
		print(unique(nil))
	`, `[]`)

	btesting.RunSubO(t, "empty", `
		print(unique([]))
	`, `[]`)

	// A nil key is no key, which is what an omitted one is. It was an error
	// before unique was converted.
	btesting.RunSubO(t, "nil_key", `
		print(sort(unique([2, 1, 2], nil)))
	`, `[1 2]`)

	// A key that is not a path expression is an error of unique itself: it
	// has no sentinel, so it is checked by its text. It is a fault, which a try
	// does not catch.
	btesting.RunSubFault(t, "key_not_a_path_expression", `
		try {
			unique([1], 5)
		} catch e {
			print(e.message)
		}
	`, `path expression must be a string or a function`)
}
