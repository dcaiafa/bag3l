package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/stretchr/testify/require"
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

	// An escaped comma is part of the name of a member.
	btesting.RunSubO(t, "escaped_comma_key", `
		var data = [{ ["a,b"]: 1, v: "a" }, { ["a,b"]: 1, v: "b" }]
		print(unique(data, ".a\\,b"))
	`, `[{a,b: 1, v: "b"}]`)

	// Only sort has qualifiers, so a comma is an error, whatever follows it.
	for _, tc := range []struct{ name, key string }{
		{"key_two_paths", ".a,.b"},
		{"key_trailing_comma", ".a,"},
		{"key_qualifier", ".a,d"},
	} {
		btesting.RunSubFault(t, tc.name, `
			try {
				unique([], "`+tc.key+`")
			} catch e {
				print(e.message)
			}
		`, "path expression cannot have a ',': a qualifier is only valid in sort")
	}
}

// unique closes its iterator on every path, as the other aggregates do.
func TestUniqueClosesTheIteratorOnFailure(t *testing.T) {
	// The key function fails on the second value: a fault, so the output is what
	// the defers print as it leaves the program.
	t.Run("key_fails", func(t *testing.T) {
		out := btesting.RunFault(t, `
			func gen() {
				defer print("closed")
				yield {x: 1}
				yield 2
			}
			print(unique(gen(), .x))
		`, "type Int is not indexable")
		require.Equal(t, "closed", out)
	})

	// The key is checked before the first value is read, and the iterator is
	// closed all the same. A generator that has not started runs no defer when it
	// is closed, so the iterator is looked at by a defer of the program.
	t.Run("bad_key", func(t *testing.T) {
		out := btesting.RunFault(t, `
			var it = range(1, 5)
			defer print(f"iter_closed={harness.is_iter_closed(it)}")
			unique(it, 5)
		`, "path expression must be a string or a function")
		require.Equal(t, "iter_closed=true", out)
	})

	// An error of the iterator itself is reported as it is, and its defers run.
	btesting.RunSubO(t, "iterator_fails", `
		var MyError = error.new("my error")
		func gen() {
			defer print("closed")
			yield 1
			throw MyError("boom")
		}
		try {
			unique(gen())
		} catch e of MyError {
			print(e.message)
		}
	`, `
closed
my error: boom
`)

	btesting.RunSubO(t, "closed_after_success", `
		var it = range(1, 4)
		print(sort(unique(it)))
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `
[1 2 3]
iter_closed=true
`)
}
