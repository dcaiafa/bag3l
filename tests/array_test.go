package tests

import "testing"

func TestArrayLiteral(t *testing.T) {
	RunSubO(t, "literal", `
		var a = [1, "hello", nil, true]
		print(a)
	`, `[1 hello <nil> true]`)

	RunSubO(t, "empty_literal", `
		var a = []
		print(a)
	`, `[]`)

	RunSubO(t, "literal_with_exprs", `
		func f(x) {
			return [x, x+1, x+2]
		}
		print(f(10))
	`, `[10 11 12]`)

	RunSubO(t, "expand", `
    var a = [ 3, 4, 5 ]
    var b = [ 1, 2, a..., 6, 7 ]
    print(b)
  `, `[1 2 3 4 5 6 7]`)

	RunSubO(t, "add", `
		var a = ["foo"]
		a | list.append("bar")
		print(a)
	`, `[foo bar]`)

	RunSubO(t, "additer_list", `
		var a = ["foo"]
		a | list.append_iter(["bar", "baz"])
		print(a)
	`, `[foo bar baz]`)

	RunSubO(t, "iter", `
		for e in ["a", "b", "c"] {
			print(e)
		}
	`, `
a
b
c
`)

}

// A list that contains itself can be printed: the string has <cycle> where it
// comes back to a list or a map that it is writing. It used to overflow the Go
// stack.
func TestArrayCycle(t *testing.T) {
	RunSubO(t, "contains_itself", `
		var xs = [1]
		xs[0] = xs
		print(xs)
	`, `[<cycle>]`)

	RunSubO(t, "list_and_map", `
		var xs = [nil]
		var m = { xs: xs }
		xs[0] = m
		print(xs)
		print(m)
	`, `
[{xs: <cycle>}]
{xs: [<cycle>]}
`)

	// A list that appears twice and does not contain itself is not a cycle.
	RunSubO(t, "shared", `
		var xs = [1, "a"]
		print([xs, xs])
		print({ x: xs, y: xs })
	`, `
[[1 a] [1 a]]
{x: [1 a], y: [1 a]}
`)
}

func TestArraySlice(t *testing.T) {
	RunSubO(t, "omitted_bounds", `
		var a = [1, 2, 3]
		print(a[1:])
		print(a[:2])
		print(a[:])
	`, `
[2 3]
[1 2]
[1 2 3]
`)

	RunSubO(t, "nil_end", `
		var a = [1, 2, 3]
		var n
		print(a[1:nil])
		print(a[1:n])
	`, `
[2 3]
[2 3]
`)

	RunSubErrO(t, "nil_begin_is_a_fault", `
		try {
			print([1, 2, 3][nil:2])
		} catch e {
			print("caught")
		}
	`, "", nil)
}
