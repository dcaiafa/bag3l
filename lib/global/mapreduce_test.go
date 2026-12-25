package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/lib/accum"
	"github.com/stretchr/testify/require"
)

// The map that mapreduce returns has its groups in the order their keys first
// appeared, so the tests print it.
func TestMapReduce(t *testing.T) {
	// The three examples of the design: one reducer for every group, a map of
	// reducers, and accum.pick to give each reducer its own value.
	btesting.RunSubO(t, "example_reducer", `
		var data = [
			{ group: "X", value: 10 }
			{ group: "Y", value: 20 }
			{ group: "X", value: 30 }
		]
		print(mapreduce(data, .group, .value, min))
	`, `{X: 10, Y: 20}`)

	btesting.RunSubO(t, "example_reducers", `
		var data = [
			{ group: "X", value: 10 }
			{ group: "Y", value: 20 }
			{ group: "X", value: 30 }
		]
		print(mapreduce(data, .group, .value, { min: min, max: max, cnt: count }))
	`, `{X: {min: 10, max: 30, cnt: 2}, Y: {min: 20, max: 20, cnt: 1}}`)

	btesting.RunSubO(t, "example_pick", `
		var rows = [
			{ group: "X", x: 3, y: 10 }
			{ group: "Y", x: 5, y: 20 }
			{ group: "X", x: 1, y: 40 }
			{ group: "X", x: 2, y: 30 }
		]
		print(mapreduce(rows, .group, {
			cnt:  count
			minx: accum.pick(.x, min)
			maxy: accum.pick(.y, max)
		}))
	`, `{X: {cnt: 3, minx: 1, maxy: 40}, Y: {cnt: 1, minx: 5, maxy: 20}}`)

	// Rows without a group form the nil group, and rows without the picked
	// field add nil to its reducer, which skips it.
	runSubO(t, "basic", `
		var data = [
			{ group: "foo", x: 0.1, y: 70 }
			{ group: "foo", x: 0.2, y: 60 }
			{ group: "foo", x: 0.3, y: 50 }
			{ group: "bar", x: 0.4, y: 40 }
			{ group: "bar", x: 0.5, y: 30 }
			{ group: "bar", x: 0.6, y: 20 }
			{ group: "bar", x: 0.7, y: 10 }
			{ x: 3.14 }
			{ x: 2.718, y: 13 }
		]

		var res = mapreduce(data, ".group", {
			cnt: count
			minx: accum.pick(.x, min)
			maxy: accum.pick(.y?, max)
		})

		res |
			map(&group, r -> {
				GROUP: group
				COUNT: r.cnt
				MINX: r.minx
				MAXY: r.maxy
			}) |
			print_table
`, `
GROUP COUNT MINX  MAXY
foo   3     0.1   70
bar   4     0.4   40
<nil> 2     2.718 13
`)

	// The values can come from an iterator that is not a list, and the key can
	// be a function.
	btesting.RunSubO(t, "iterator_and_function_key", `
		print(mapreduce(range(5), func(x) { return mod(x, 2) }, { sum: sum, cnt: count }))
	`, `{[0]: {sum: 6, cnt: 3}, [1]: {sum: 4, cnt: 2}}`)

	// The key and the value can be path strings, like the key of unique.
	btesting.RunSubO(t, "path_strings", `
		var data = [{ a: 1, b: 5 }, { a: 2, b: 6 }, { a: 1, b: 7 }]
		print(mapreduce(data, ".a", ".b", sum))
	`, `{[1]: 12, [2]: 6}`)

	// An escaped comma is part of the name of a member, in the key and in the
	// value.
	btesting.RunSubO(t, "escaped_comma", `
		var data = [{ ["a,b"]: 1, ["c,d"]: 5 }, { ["a,b"]: 1, ["c,d"]: 7 }]
		print(mapreduce(data, ".a\\,b", ".c\\,d", sum))
	`, `{[1]: 12}`)

	// With a value expression, count counts the rows where it is not nil. Without
	// one, it counts the rows.
	btesting.RunSubO(t, "count_with_value", `
		var data = [{ g: "a", x: 1 }, { g: "a" }, { g: "a", x: 3 }, { g: "b" }]
		print(mapreduce(data, ".g", ".x", count))
		print(mapreduce(data, ".g", count))
	`, `
{a: 2, b: 0}
{a: 3, b: 1}
`)

	// Groups come in the order their keys first appear, and the names of the
	// result of a group in the order of the reducers.
	btesting.RunSubO(t, "order", `
		var data = [{ k: "c", v: 1 }, { k: "a", v: 2 }, { k: "b", v: 3 }, { k: "a", v: 4 }]
		print(mapreduce(data, ".k", ".v", { total: sum, n: count, top: max }))
	`, `{c: {total: 1, n: 1, top: 1}, a: {total: 6, n: 2, top: 4}, b: {total: 3, n: 1, top: 3}}`)

	// nil is an empty iterator, like an empty list: there is no group.
	btesting.RunSubO(t, "nil_and_empty", `
		print(mapreduce(nil, ".a", count))
		print(mapreduce([], ".a", ".b", { n: count }))
	`, `
{}
{}
`)

	// Keys compare as the keys of a map do: a list is a key by reference, so a
	// composite key gives every row a group of its own.
	btesting.RunSubO(t, "list_key", `
		var res = mapreduce([1, 2, 3, 4], func(x) { return [mod(x, 2)] }, count)
		print(len(res))
	`, `4`)

	// The errors that mapreduce itself returns have no sentinel: they are checked
	// by their text. They are plain errors, so faults, which a try does not catch,
	// and they are raised before the first value is read, so these calls have
	// nothing to iterate.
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

	fault(t, "err_key", `mapreduce([], 5, count)`,
		"mapreduce: invalid key: path expression must be a string or a function")

	fault(t, "err_value", `mapreduce([], ".a", 5, count)`,
		"mapreduce: invalid value: path expression must be a string or a function")

	// Only sort has qualifiers, so a comma is an error, whatever follows it.
	const commaErr = "path expression cannot have a ',': " +
		"a qualifier is only valid in sort"

	fault(t, "err_key_two_paths", `mapreduce([], ".a,.b", count)`,
		"mapreduce: invalid key: "+commaErr)

	fault(t, "err_key_trailing_comma", `mapreduce([], ".a,", count)`,
		"mapreduce: invalid key: "+commaErr)

	fault(t, "err_key_qualifier", `mapreduce([], ".a,d", count)`,
		"mapreduce: invalid key: "+commaErr)

	fault(t, "err_value_two_paths", `mapreduce([], ".a", ".a,.b", count)`,
		"mapreduce: invalid value: "+commaErr)

	fault(t, "err_value_trailing_comma", `mapreduce([], ".a", ".a,", count)`,
		"mapreduce: invalid value: "+commaErr)

	fault(t, "err_value_qualifier", `mapreduce([], ".a", ".a,d", count)`,
		"mapreduce: invalid value: "+commaErr)

	// The terms that the error offers do not include the comma.
	fault(t, "err_key_term", `mapreduce([], ".a[0]b", count)`,
		"mapreduce: invalid key: path expression term must start with '.' or '['")

	fault(t, "err_reducers_type", `mapreduce([], ".a", [count])`,
		"mapreduce: reducers must be a function or a map of functions, got list")

	fault(t, "err_reducers_entry", `mapreduce([], ".a", { cnt: count, bad: 5 })`,
		"mapreduce: reducers entry bad is not a function, got Int")

	// A reducer that returns without setting up its accumulator fails when
	// mapreduce calls it, for the first row of a group.
	btesting.RunSubErr(t, "err_not_set_up", `
		mapreduce([1], ".a", func(acc) { })
	`, accum.ErrNotSetUp)

	// An error that a reducer's on_add throws reaches the caller unchanged, and a
	// try catches it: it has a type.
	btesting.RunSubO(t, "err_on_add", `
		try {
			mapreduce([1], ".a", func(acc) {
				accum.setup(acc, func(v) { throw "on_add failed" }, & -> nil)
			})
		} catch e {
			print(e.message)
		}
	`, "on_add failed")
}

// mapreduce closes its iterator on every path: the risk is a return that comes
// before the close, as the one for the arguments that are checked first.
func TestMapReduceClosesTheIteratorOnFailure(t *testing.T) {
	// An argument that is wrong: a fault, which a try does not catch, so the
	// iterator is looked at by a defer that runs as the fault leaves the program.
	t.Run("err_key", func(t *testing.T) {
		out := btesting.RunFault(t, `
			var it = range(1, 5)
			defer print(f"iter_closed={harness.is_iter_closed(it)}")
			try {
				mapreduce(it, 5, count)
			} catch e {
				print(e.message)
			}
		`, "mapreduce: invalid key: path expression must be a string or a function")
		require.Equal(t, "iter_closed=true", out)
	})

	// A reducer whose on_add throws.
	btesting.RunSubO(t, "err_on_add", `
		var it = range(1, 5)
		try {
			mapreduce(it, ".a", func(acc) {
				accum.setup(acc, func(v) { throw "on_add failed" }, & -> nil)
			})
		} catch e {
			print(e.message)
		}
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `
on_add failed
iter_closed=true
`)
}
