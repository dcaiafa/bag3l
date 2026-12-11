package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

func TestSort(t *testing.T) {
	// Without a key the values are in ascending order.
	btesting.RunSubO(t, "no_key", `
		print(sort([3, 1, 2]), sort(["b", "c", "a"]))
	`, `[1 2 3] [a b c]`)

	// A function that returns whether a goes before b.
	btesting.RunSubO(t, "function", `
		print(sort([3, 1, 2], func(a, b) { return a > b }))
	`, `[3 2 1]`)

	// A path expression gives the key. It is ascending unless it ends with
	// ,d, and ,a says so explicitly.
	btesting.RunSubO(t, "path_expression", `
		var data = [{ n: "x", a: 2 }, { n: "y", a: 3 }, { n: "z", a: 1 }]
		print(sort(data, ".a"))
		print(sort(data, ".a,a"))
		print(sort(data, ".a,d"))
	`, `
[{n: "z", a: 1} {n: "x", a: 2} {n: "y", a: 3}]
[{n: "z", a: 1} {n: "x", a: 2} {n: "y", a: 3}]
[{n: "y", a: 3} {n: "x", a: 2} {n: "z", a: 1}]
`)

	// With several path expressions, the next one breaks the ties of the
	// ones before it, and each has its own direction.
	btesting.RunSubO(t, "two_path_expressions", `
		var people = [
			{ name: "ann", age: 30 }
			{ name: "bob", age: 25 }
			{ name: "cid", age: 30 }
			{ name: "dan", age: 25 }
		]
		print(sort(people, ".age", ".name,d"))
		print(sort(people, ".age,d", ".name"))
	`, `
[{name: "dan", age: 25} {name: "bob", age: 25} {name: "cid", age: 30} {name: "ann", age: 30}]
[{name: "ann", age: 30} {name: "cid", age: 30} {name: "bob", age: 25} {name: "dan", age: 25}]
`)

	// A list is sorted in place and returned.
	btesting.RunSubO(t, "list_in_place", `
		var l = [3, 1, 2]
		var r = sort(l)
		print(l, r)
	`, `[1 2 3] [1 2 3]`)

	// Anything else that can be iterated makes a new list.
	btesting.RunSubO(t, "iterator", `
		print(sort(range(3, 0)))
	`, `[1 2 3]`)

	// nil is an empty iterator, like an empty list.
	btesting.RunSubO(t, "nil", `
		print(sort(nil))
	`, `[]`)

	btesting.RunSubO(t, "empty", `
		print(sort([]))
	`, `[]`)

	// The errors that sort itself returns have no sentinel, except for too
	// many arguments: they are checked by their text. They are faults, which a
	// try does not catch.
	fault := func(t *testing.T, name string, call string, want string) {
		t.Helper()
		btesting.RunSubFault(t, name, `
			try {
				`+call+`
			} catch e {
				print(e.message)
			}
		`, want)
	}

	fault(t, "invalid_qualifier", `sort([{ a: 1 }], ".a,x")`,
		`invalid sort qualifier "x"`)

	fault(t, "not_a_path_expression", `sort([1], "a")`,
		"expression must start with '.'")

	fault(t, "values_not_comparable", `sort([1, "a"])`,
		"operation not supported")

	fault(t, "not_iterable", `sort(5)`,
		`value of type "Int" is not iterable`)

	// A comparison function must return a bool: any other result is an error of
	// sort, and not a crash.
	fault(t, "function_returns_int", `sort([2, 1], func(a, b) { return 1 })`,
		"sort: the comparison function must return a bool, but returned Int")

	fault(t, "function_returns_nil", `sort([2, 1], func(a, b) { return nil })`,
		"sort: the comparison function must return a bool, but returned nil")

	// A path expression that is not quoted is a function of one value: sort
	// calls it with two, and it returns a field of the first.
	fault(t, "path_expression_as_function", `sort([{ a: 2 }, { a: 1 }], .a)`,
		"sort: the comparison function must return a bool, but returned Int")

	// A function that returns nothing never gives sort a result to check: the VM
	// rejects it first.
	btesting.RunSubErr(t, "function_returns_nothing", `
		sort([2, 1], func(a, b) { })
	`, nil)

	// A function is the only argument after the values.
	btesting.RunSubErr(t, "function_and_more", `
		sort([2, 1], func(a, b) { return a < b }, 1)
	`, stub.ErrTooManyArgs)
}
