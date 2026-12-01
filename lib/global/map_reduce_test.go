package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestMapReduce(t *testing.T) {
	runSubO(t, `basic`, `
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

		var res = map_reduce(data, ".group", [
			{ reduce: count }
			{ reduce: min, pick: .x }
			{ reduce: max, pick: .y? }
		])

		res |
			map(&group,res -> {
				GROUP: group
				COUNT: res[0]
				MINX: res[1]
				MAXY: res[2]
			}) |
			print_table
`, `
GROUP COUNT MINX  MAXY
foo   3     0.1   70
bar   4     0.4   40
<nil> 2     2.718 13
`)

	// The values can come from an iterator that is not a list, and the key
	// can be a function.
	btesting.RunSubO(t, "iterator_and_function_key", `
		var res = map_reduce(range(5), func(x) { return mod(x, 2) }, [
			{ reduce: sum }
			{ reduce: count }
		])
		print(res[0], res[1])
	`, `[6 3] [4 2]`)

	// pick can be a path expression string, like the key.
	btesting.RunSubO(t, "pick_path_expression", `
		var data = [{ a: 1, b: 5 }, { a: 2, b: 6 }, { a: 1, b: 7 }]
		var res = map_reduce(data, ".a", [{ reduce: sum, pick: ".b" }])
		print(res[1], res[2])
	`, `[12] [6]`)

	// nil is an empty iterator, like an empty list: there is no group.
	btesting.RunSubO(t, "nil", `
		print(map_reduce(nil, ".a", [{ reduce: count }]))
	`, `{}`)

	btesting.RunSubO(t, "empty", `
		print(map_reduce([], ".a", [{ reduce: count }]))
	`, `{}`)

	// The errors that map_reduce itself returns have no sentinel: they are
	// checked by their text, which a try catches as it did before.
	catch := func(t *testing.T, name string, call string, want string) {
		t.Helper()
		btesting.RunSubO(t, name, `
			try {
				`+call+`
			} catch e {
				print(e.message)
			}
		`, want)
	}

	catch(t, "key_not_a_path_expression", `map_reduce([], 5, [])`,
		"invalid argument 2: path expression must be a string or a function")

	catch(t, "spec_not_a_map", `map_reduce([], ".a", [5])`,
		"invalid reduce spec: reduce spec must be a map")

	catch(t, "spec_empty", `map_reduce([], ".a", [{}])`,
		"invalid reduce spec: invalid spec")

	catch(t, "spec_with_a_key_that_is_not_pick",
		`map_reduce([], ".a", [{ reduce: count, z: 1 }])`,
		"invalid reduce spec: invalid spec")

	catch(t, "spec_without_reduce", `map_reduce([], ".a", [{ pick: .x }])`,
		"invalid reduce spec: spec must specify a reduce function")

	catch(t, "reduce_not_a_function", `map_reduce([], ".a", [{ reduce: 5 }])`,
		"invalid reduce spec: spec field reduce must be a function")

	catch(t, "pick_not_a_path_expression",
		`map_reduce([], ".a", [{ reduce: count, pick: 5 }])`,
		"invalid reduce spec: spec field pick is invalid: "+
			"path expression must be a string or a function")

	// A pick that fails, and a reduce that fails in its final call, which
	// is made with a nil value, fail map_reduce with their own error.
	catch(t, "pick_fails", `
		map_reduce([1], ".a", [{
			reduce: count
			pick: func(x) { throw "pick failed" }
		}])`, "pick failed")

	catch(t, "final_reduce_fails", `
		map_reduce([1], ".a", [{
			reduce: func(accum, v) {
				if v == nil {
					throw "final reduce failed"
				}
				return v
			}
		}])`, "final reduce failed")
}
