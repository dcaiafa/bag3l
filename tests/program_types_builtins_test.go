package tests

import (
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// These tests give the builtins the values of types that a program created.

// boomDecls declares an error type, and fail, which throws an error of it. A
// program that has it imports "error" first.
const boomDecls = `
	var Boom = error.new("boom")

	func fail() {
		throw Boom("boom")
	}
`

// A builtin with overloads takes a value that has several traits as the first of
// these that it has one for: its own type, Callable, Writer, Iter, Reader, Any.
func TestProgramTypeOverloadsOfIterators(t *testing.T) {
	tests := []struct {
		stmt string
		res  string
	}{
		{`print(List(take(v, 2)))`, "[3 1]"},
		{`print(List(skip(v, 1)))`, "[1 2]"},
		{`print(max(v))`, "3"},
		{`print(min(v))`, "1"},
		{`print(sum(v))`, "6"},
		{`print(avg(v))`, "2"},
		{`print(count(v))`, "3"},
		{`print(hist(v))`, "{[3]: 1, [1]: 1, [2]: 1}"},
	}

	for _, tt := range tests {
		RunSubO(t, tt.stmt, `
			import "list"

			var calls = []
			var T = Type("T", {
				iterate: func(v) {
					list.append(calls, "iterate")
					return [3, 1, 2]
				},
				reader: func(v) {
					list.append(calls, "reader")
					return "data"
				},
				call: func(v) {
					list.append(calls, "call")
				},
			})
			var v = T(0)
			`+tt.stmt+`
			print(calls)
		`, tt.res+"\n[iterate]")
	}

	btesting.RunSubFault(t, "collect_has_no_iterator_form", `
		var T = Type("T", {iterate: func(v) { return [1] }})
		print(collect(T(0)))
	`, "invalid argument at index 0")
}

func TestProgramTypeOverloadsOfCallables(t *testing.T) {
	const prog = `
		import "maps"
		import "str"

		var T = Type("T", {
			call: func(v, x) {
				print("call", x)
				return unwrap(v)
			},
			iterate: func(v) {
				print("iterate")
				return {}
			},
			reader: func(v) {
				print("reader")
				return "data"
			},
		})
	`

	RunSubO(t, "maps_update", prog+`
		var m = {a: 1}
		maps.update(m, T({b: 2}))
		print(m)
	`, "call {a: 1}\n{a: 1, b: 2}")

	RunSubO(t, "maps_union", prog+`
		var m = {a: 1}
		print(maps.union(m, T({b: 2})), m)
	`, "call {a: 1}\n{a: 1, b: 2} {a: 1}")

	RunSubO(t, "str_replace", prog+`
		print(str.replace("aXbX", r`+"`X`"+`, T("y")))
	`, "call X\ncall X\nayby")
}

// The values form of the functions that compute a value from several takes a
// value that cannot be iterated over as one of them.
func TestProgramTypeAsOneOfTheValues(t *testing.T) {
	RunO(t, `
		var T
		T = Type("T", {
			cmp: func(a, b) {
				print("cmp", unwrap(a), unwrap(b))
				return unwrap(a) - unwrap(b)
			},
			add: func(a, b) {
				print("add", unwrap(a), unwrap(b))
				return T(unwrap(a) + unwrap(b))
			},
		})

		print(unwrap(max(T(1), T(2))))
		print(unwrap(min(T(3), T(4))))
		print(unwrap(sum(T(5), T(6))))
		print(unwrap(max(T(7))), unwrap(min(T(8))), unwrap(sum(T(9))))
	`, `
cmp 2 1
2
cmp 4 3
3
add 5 6
11
7 8 9
`)
}

func TestProgramTypeAsCallable(t *testing.T) {
	// The payload of a value of these types is the function that does the call,
	// which says how many arguments it takes.
	const prog = `
		import "accum"
		import "co"
		import "maps"
		import "time"

		var F0 = Type("F0", {
			call: func(v) {
				print("call0")
				return unwrap(v)()
			},
		})
		var F1 = Type("F1", {
			call: func(v, a) {
				print("call1", a is accum.Accum ?? "acc" : a)
				return unwrap(v)(a)
			},
		})
		var F2 = Type("F2", {
			call: func(v, a, b) {
				print("call2", a, b)
				return unwrap(v)(a, b)
			},
		})
		var summing = F1(func(acc) { return sum(acc) })
	`

	tests := []struct {
		name string
		stmt string
		res  string
	}{
		{"map", `print(List(map([1, 2], F1(&x -> x * 10))))`,
			"call1 1\ncall1 2\n[10 20]"},
		{"filter", `print(List(filter([1, 2], F1(&x -> x > 1))))`,
			"call1 1\ncall1 2\n[2]"},
		{"do", `do([1, 2], F1(func(x) {
				print("do", x)
				return nil
			}))`,
			"call1 1\ndo 1\ncall1 2\ndo 2"},
		{"sort", `print(sort([2, 1], F2(&a, b -> a < b)))`,
			"call2 1 2\n[1 2]"},
		{"reduce", `print(reduce([1, 2], summing))`,
			"call1 acc\n3"},
		{"mapreduce_key_and_reducer",
			`print(mapreduce([1, 2, 3], F1(&x -> mod(x, 2)), summing))`,
			"call1 1\ncall1 acc\ncall1 2\ncall1 acc\ncall1 3\n{[1]: 4, [0]: 2}"},
		{"mapreduce_value_and_map_of_reducers",
			`print(mapreduce([1], F1(&x -> x), F1(&x -> x * 5), {s: summing}))`,
			"call1 1\ncall1 acc\ncall1 1\n{[1]: {s: 5}}"},
		{"accum_pick",
			`print(reduce([{n: 1}, {n: 2}], accum.pick(F1(&x -> x.n), summing)))`,
			"call1 acc\ncall1 {n: 1}\ncall1 {n: 2}\n3"},
		{"accum_setup",
			`var seen = 0
			print(reduce([1, 2], func(acc) {
				accum.setup(acc, F1(func(x) {
					seen += x
					return nil
				}), F0(&-> seen * 100))
			}))`,
			"call1 1\ncall1 2\ncall0\n300"},
		{"maps_make", `print(maps.make([2, 3], F1(&x -> [x, x * x])))`,
			"call1 2\ncall1 3\n{[2]: 4, [3]: 9}"},
		{"run_with_timeout",
			`co.run_with_timeout(F0(func() {
				print("ran")
				return nil
			}), time.SECOND)`,
			"call0\nran"},
		{"skip_while", `print(List(skip_while([1, 2], F1(&x -> x < 2))))`,
			"call1 1\ncall1 2\n[2]"},
		{"skip_until", `print(List(skip_until([1, 2], F1(&x -> x > 0))))`,
			"call1 1\n[2]"},
		{"take_while", `print(List(take_while([1, 2], F1(&x -> x < 2))))`,
			"call1 1\ncall1 2\n[1]"},
		{"take_until", `print(List(take_until([1, 2], F1(&x -> x > 0))))`,
			"call1 1\n[1]"},
		{"pipe", `var f = F1(&x -> x + "!")
			print("a" | f)`,
			"call1 a\na!"},
		{"pipe_with_arguments", `var f = F2(&a, b -> a + b)
			print("a" | f("b"))`,
			"call2 a b\nab"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			RunO(t, prog+tt.stmt, tt.res)
		})
	}

	// A coroutine runs a function of the program, as neither a builtin nor a
	// value with call is.
	btesting.RunSubFault(t, "co_start", prog+`
		co.start(F0(func() {}))
	`, "cannot start coroutine with F0")
}

// The value has other traits too, which these leave alone: none of them has an
// overload for one that goes before reader.
func TestProgramTypeAsReader(t *testing.T) {
	const prog = `
		import "io"

		var T = Type("T", {
			reader: func(v) {
				print("reader")
				return "a\r\nb\n"
			},
			call: func(v) {
				print("call")
			},
			iterate: func(v) {
				print("iterate")
				return []
			},
		})
		var v = T(0)
	`

	RunSubO(t, "read", prog+`
		print(len(read(v)))
	`, "reader\n5")

	RunSubO(t, "from_crlf", prog+`
		var r = io.from_crlf(v)
		print(r is Reader, len(read(r)))
	`, "reader\ntrue 4")

	RunSubO(t, "to_crlf", prog+`
		print(len(read(io.to_crlf(T(0), true))))
	`, "reader\n6")
}

func TestProgramTypeText(t *testing.T) {
	const prog = `
		import "encoding/csv"
		import "encoding/json"
		import "str"

		var calls = 0
		var T = Type("T", {
			str: func(v) {
				calls += 1
				return "s" + unwrap(v)
			},
		})
		var v = T("1")
		var w = T("2")
	`

	tests := []struct {
		name  string
		stmt  string
		res   string
		calls string
	}{
		{"print", `print(v, w)`, "s1 s2", "2"},
		{"Str", `print(Str(v))`, "s1", "1"},
		{"f_string", `print(f"<{v}>")`, "<s1>", "1"},
		{"f_string_with_a_format", `print(f"<{v%4s}>")`, "<  s1>", "1"},
		{"format", `print(v%v)`, "s1", "1"},
		{"str_join", `print(str.join([v, w], ","))`, "s1,s2", "2"},
		{"stream", `print(read(stream([v, w])))`, "s1\ns2\n", "2"},
		{"print_iter", `print_iter([v, w])`, "s1\ns2", "2"},
		{"print_table", `print_table([{col: v}], {padchar: 46})`,
			"col.\ns1..", "1"},
		{"json", `print(json.encode(v))`, `"s1"`, "1"},
		{"json_inside", `print(json.encode([v, {k: w}]))`,
			`["s1",{"k":"s2"}]`, "2"},
		{"csv", `csv.encode([[v, w]])`, "s1,s2", "2"},
		{"list", `print([v, [w]])`, "[s1 [s2]]", "2"},
		{"map", `print({k: v, [w]: 1})`, "{k: s1, [s2]: 1}", "2"},
		{"Str_of_a_list", `print(Str([v]))`, "[s1]", "1"},
	}

	for _, tt := range tests {
		RunSubO(t, tt.name, prog+tt.stmt+`
			print(calls)
		`, tt.res+"\n"+tt.calls)
	}
}

// The text of every argument of a print is had before anything is written.
func TestProgramTypeTextThatFails(t *testing.T) {
	const prog = `
		import "encoding/csv"
		import "error"
	` + boomDecls + `
		var T = Type("T", {
			str: func(v) {
				if unwrap(v) == "bad" {
					fail()
				}
				return unwrap(v)
			},
		})
		var ok = T("ok")
		var bad = T("bad")
	`

	RunSubO(t, "print", prog+`
		try {
			print(ok, bad)
		} catch e is Boom {
			print("caught")
		}
	`, `caught`)

	// The rows before the one that fails have been written.
	RunSubO(t, "print_table", prog+`
		var rows = iterate([{a: ok}, {a: bad}, {a: ok}])
		try {
			print_table(rows, {padchar: 46})
		} catch e is Boom {
			print("caught", harness.is_iter_closed(rows))
		}
	`, "a..\nok.\ncaught true")

	RunSubO(t, "csv", prog+`
		var rows = iterate([[ok], [bad], [ok]])
		try {
			csv.encode(rows)
		} catch e is Boom {
			print("caught", harness.is_iter_closed(rows))
		}
	`, `caught true`)
}

// A str runs in the middle of the builtin that writes its value, and can do
// what any function does.
func TestProgramTypeStrThatDoesMore(t *testing.T) {
	RunSubO(t, "prints", `
		var T = Type("T", {
			str: func(v) {
				print("inside")
				return "outside"
			},
		})
		print(T(0), T(0))
		print([T(0)])
	`, "inside\ninside\noutside outside\ninside\n[outside]")

	RunSubErr(t, "prints_the_list_that_holds_it", `
		import "list"

		var T = Type("T", {
			str: func(v) {
				print(unwrap(v))
				return "s"
			},
		})
		var xs = []
		list.append(xs, T(xs))
		print(xs)
	`, vm.ErrStackOverflow)

	// A list is written to the length that it has, and a map with the entries
	// that it had.
	const changes = `
		import "encoding/json"
		import "list"
		import "maps"

		var xs = []
		var m = {}
		var T = Type("T", {
			str: func(v) {
				if len(xs) < 3 {
					xs[1] = "changed"
					list.append(xs, "added")
					maps.delete(m, "a")
					maps.delete(m, "b")
					m["c"] = 3
				}
				return "s"
			},
		})
		list.append(xs, T(0), "second")
		m["a"] = T(0)
		m["b"] = 2
	`

	RunSubO(t, "changes_the_list", changes+`
		print(xs)
	`, `[s changed added]`)

	RunSubO(t, "changes_the_map", changes+`
		print(m)
		print(m)
	`, "{a: s, b: 2}\n{c: 3}")

	RunSubO(t, "changes_the_list_of_json", changes+`
		print(json.encode(xs))
	`, `["s","changed","added"]`)

	RunSubO(t, "changes_the_map_of_json", changes+`
		print(json.encode(m))
		print(json.encode(m))
	`, "{\"a\":\"s\",\"b\":2}\n{\"c\":3}")
}

func TestProgramTypeDeepEqual(t *testing.T) {
	const prog = `
		import "error"
	` + boomDecls + `
		var T = Type("T", {
			eq: func(a, b) {
				print("eq", unwrap(a), unwrap(b))
				if unwrap(a) == "bad" {
					fail()
				}
				return unwrap(a) == unwrap(b)
			},
		})
	`

	RunSubO(t, "lists_and_maps", prog+`
		print(deep_equal([T(1), {k: T(2)}], [T(1), {k: T(2)}]))
		print(deep_equal([T(1)], [T(3)]))
	`, `
eq 1 1
eq 2 2
true
eq 1 3
false
`)

	for _, stmt := range []string{
		`deep_equal([T("bad")], [T("bad")])`,
		`deep_equal({k: T("bad")}, {k: T("bad")})`,
	} {
		RunSubO(t, "throws "+stmt, prog+`
			try {
				`+stmt+`
			} catch e is Boom {
				print("caught")
			}
		`, "eq bad bad\ncaught")
	}
}

func TestProgramTypeOrderAndSum(t *testing.T) {
	const prog = `
		var cmps = 0
		var adds = 0
		var T
		T = Type("T", {
			cmp: func(a, b) {
				cmps += 1
				return unwrap(a) - unwrap(b)
			},
			add: func(a, b) {
				adds += 1
				return T(unwrap(a) + unwrap(b))
			},
		})
		var xs = [T(2), T(3), T(1)]
	`

	RunSubO(t, "sort", prog+`
		print(List(map(sort(xs), unwrap)), cmps > 0, adds)
	`, `[1 2 3] true 0`)

	RunSubO(t, "min_max", prog+`
		print(unwrap(min(xs)), unwrap(max(xs)), cmps, adds)
	`, `1 3 4 0`)

	RunSubO(t, "sum", prog+`
		print(unwrap(sum(xs)), cmps, adds)
	`, `6 0 2`)
}

func TestProgramTypeIterateOfAnElement(t *testing.T) {
	const prog = `
		import "error"
	` + boomDecls + `
		var T = Type("T", {
			iterate: func(v) {
				print("iterate")
				if unwrap(v) == "bad" {
					fail()
				}
				return [unwrap(v)]
			},
		})
	`

	RunSubO(t, "flatten", prog+`
		print(List(flatten([T(1), 2, T(3)])))
	`, "iterate\niterate\n[1 2 3]")

	RunSubO(t, "discard", prog+`
		discard(T(1))
	`, "iterate")

	RunSubO(t, "flatten_throws", prog+`
		var xs = iterate([T(1), T("bad"), T(2)])
		try {
			List(flatten(xs))
		} catch e is Boom {
			print("caught", harness.is_iter_closed(xs))
		}
	`, "iterate\niterate\ncaught true")

	RunSubO(t, "discard_throws", prog+`
		try {
			discard(T("bad"))
		} catch e is Boom {
			print("caught")
		}
	`, "iterate\ncaught")
}

// These compare a value of a type by identity, or ask whether it is nil, and
// call nothing of the type.
func TestProgramTypeByIdentity(t *testing.T) {
	const prog = `
		import "error"
	` + boomDecls + `
		var T = Type("T", {
			str: fail, call: fail, index: fail, set_index: fail, slice: fail,
			len: fail, has: fail, iterate: fail, reader: fail, close: fail,
			eq: fail, cmp: fail, add: fail, sub: fail, mul: fail, div: fail,
			mod: fail, neg: fail,
		})
		var v = T(1)
		var w = T(1)
	`

	tests := []struct {
		name string
		stmt string
		res  string
	}{
		{"in", `print(in(v, w, v), in(w, v))`, "true false"},
		{"has_of_a_list", `print(has([1, v], v), has([v], w))`, "true false"},
		{"has_of_a_map", `var m = {[v]: 1}
			print(has(m, v), has(m, w), m[v], m[w]?)`, "true false 1 <nil>"},
		{"unique", `print(len(unique([v, w, v])))`, "2"},
		{"hist", `var h = hist([v, w, v])
			print(len(h), h[v], h[w])`, "2 2 1"},
		{"if", `if v {
				print("true")
			}
			while w {
				print("true")
				break
			}
			print(not v, v and 2, Bool(v or 2), v ?? 3 : 4, Bool(v))`,
			"true\ntrue\nfalse 2 true 3 true"},
	}

	for _, tt := range tests {
		RunSubO(t, tt.name, prog+tt.stmt, tt.res)
	}
}

// A for loop closes the iterator that iterate gave it, and not the value.
func TestProgramTypeIteratorOfALoopIsClosed(t *testing.T) {
	RunO(t, `
		var it
		func items() {
			defer print("iterator closed")
			yield 1
			yield 2
		}

		var T = Type("T", {
			iterate: func(v) {
				it = items()
				return it
			},
			close: func(v) {
				print("value closed")
			},
		})
		var v = T(0)

		for x in v {
			print(x)
			break
		}
		print(harness.is_iter_closed(it))

		for x in v {
			print(x)
		}
		print(harness.is_iter_closed(it))
	`, `
1
iterator closed
true
1
2
iterator closed
true
`)
}

// A builtin that reads an iterator closes it when a function of a type fails.
func TestProgramTypeThrowsWhileAnIteratorIsRead(t *testing.T) {
	const decls = `
		import "accum"
		import "encoding/csv"
		import "error"
		import "maps"
		import "str"
	` + boomDecls + `
		var T = Type("T", {
			str: fail, call: fail, index: fail, has: fail, iterate: fail,
			cmp: fail, add: fail,
		})
		var v = T(0)
	`

	// What a builtin writes before it fails: the header of the table.
	written := map[string]string{"print_table": "a \n"}

	// The iterator gives its row twice, so that it is not at its end when the
	// builtin fails.
	const value = `v`
	tests := []struct {
		name string
		row  string
		stmt string
	}{
		{"str_join", value, `str.join(it, ",")`},
		{"stream", value, `read(stream(it))`},
		{"print_iter", value, `print_iter(it)`},
		{"print_table", `{a: v}`, `print_table(it)`},
		{"csv_encode", `[v]`, `csv.encode(it)`},
		{"probe_iter", value, `List(probe_iter(it))`},
		{"min", value, `min(it)`},
		{"max", value, `max(it)`},
		{"sum", value, `sum(it)`},
		{"unique", value, `unique(it, ".a")`},
		{"mapreduce_key", value, `mapreduce(it, ".a", count)`},
		{"mapreduce_value", value, `mapreduce(it, &x -> 1, ".a", count)`},
		{"mapreduce_add", value, `mapreduce(it, &x -> 1, sum)`},
		{"accum_pick", value, `reduce(it, accum.pick(".a", count))`},
		{"reduce_add", value, `reduce(it, sum)`},
		{"reduce_call", value, `reduce(it, v)`},
		{"map", value, `List(map(it, v))`},
		{"filter", value, `List(filter(it, v))`},
		{"do", value, `do(it, v)`},
		{"maps_make", value, `maps.make(it, v)`},
		{"skip_while", value, `List(skip_while(it, v))`},
		{"skip_until", value, `List(skip_until(it, v))`},
		{"take_while", value, `List(take_while(it, v))`},
		{"take_until", value, `List(take_until(it, v))`},
		{"flatten", value, `List(flatten(it))`},
	}

	for _, tt := range tests {
		RunSubO(t, tt.name, decls+`
			func rows() {
				yield `+tt.row+`
				yield `+tt.row+`
			}

			var it = rows()
			try {
				`+tt.stmt+`
				print("not thrown")
			} catch e is Boom {
				print(harness.is_iter_closed(it))
			}
		`, written[tt.name]+"true")
	}
}

// A comparison runs in the middle of a sort, and the list can change while it
// does: the sort orders the values that the list had when it started.
func TestProgramTypeSortOfAListThatGrows(t *testing.T) {
	const prog = `
		import "co"
		import "list"
		import "time"

		var xs = []
		func payloads() {
			return List(map(xs, unwrap))
		}
	`

	RunSubO(t, "cmp_appends", prog+`
		var T
		T = Type("T", {
			cmp: func(a, b) {
				list.append(xs, T(0))
				return unwrap(a) - unwrap(b)
			},
		})
		list.append(xs, T(3), T(1), T(2))
		sort(xs)
		print(List(take(payloads(), 3)), len(xs) > 3)
	`, `[1 2 3] true`)

	t.Run("another_coroutine_appends_while_cmp_sleeps", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			RunO(t, prog+`
				var T = Type("T", {
					cmp: func(a, b) {
						sleep(1)
						return unwrap(a) - unwrap(b)
					},
				})
				list.append(xs, T(3), T(1), T(2))
				co.start(func() {
					sleep(500 * time.MILLISECOND)
					list.append(xs, T(0))
					print("appended")
				})
				sort(xs)
				print(payloads())
			`, "appended\n[1 2 3 0]")
		})
	})
}

// Two keys of which neither goes before the other are a tie, so the next path
// orders them, also when == does not say that they are equal.
func TestProgramTypeSortByPathsWithTies(t *testing.T) {
	const prog = `
		var K = Type("K", {cmp: func(a, b) { return unwrap(a) - unwrap(b) }})
		var xs = [
			{a: K(1), b: 2, c: 1},
			{a: K(0), b: 3, c: 1},
			{a: K(1), b: 1, c: 2},
			{a: K(1), b: 1, c: 1},
		]
		func show(ys) {
			for y in ys {
				print(unwrap(y.a), y.b, y.c)
			}
		}
	`

	tests := []struct {
		paths string
		res   string
	}{
		{`".a", ".b", ".c"`, "0 3 1\n1 1 1\n1 1 2\n1 2 1"},
		{`".a,d", ".b", ".c"`, "1 1 1\n1 1 2\n1 2 1\n0 3 1"},
		{`".a", ".b,d", ".c,d"`, "0 3 1\n1 2 1\n1 1 2\n1 1 1"},
	}

	for _, tt := range tests {
		RunSubO(t, tt.paths, prog+`show(sort(xs, `+tt.paths+`))`, tt.res)
	}
}

// pathDecls declares T, whose values are indexed as the map or the list that is
// their payload, and which counts what a path calls.
const pathDecls = `
	var indexes = 0
	var hases = 0
	var T = Type("T", {
		index: func(v, key) {
			indexes += 1
			return unwrap(v)[key]
		},
		has: func(v, key) {
			hases += 1
			return has(unwrap(v), key)
		},
	})
`

// A path asks the has of a type whether a key is missing, and leads to nil when
// it is.
func TestProgramTypePathExpressions(t *testing.T) {
	RunSubO(t, "sort", pathDecls+`
		var xs = [T({a: T({b: 2})}), {a: T({b: 1})}, T({a: {b: 0}}), T({}), {}]
		for y in sort(xs, ".a.b") {
			var a = y is T ?? unwrap(y) : y
			var b = a.a?
			print(b is T ?? unwrap(b) : b)
		}
		print(indexes > 0, hases >= indexes)
	`, `
<nil>
<nil>
{b: 0}
{b: 1}
{b: 2}
true true
`)

	RunSubO(t, "unique", pathDecls+`
		var xs = [T({a: 1}), {a: 1}, T({a: 2}), T({}), T({b: 1})]
		print(len(unique(xs, ".a")))
		print(indexes, hases)
	`, "3\n2 4")

	RunSubO(t, "mapreduce", pathDecls+`
		var xs = [T({k: "x", n: 1}), {k: "x", n: 2}, T({n: 4}), T({k: "x"})]
		print(mapreduce(xs, ".k", ".n", sum))
		print(indexes, hases)
	`, "{x: 3, [<nil>]: 4}\n4 6")

	// A value with no index has nothing at any path.
	RunSubO(t, "without_index", `
		var T = Type("T")
		print(len(unique([T(1), T(2), 3], ".a")))
	`, `1`)

	// The key that a type without has does not have is one that its index fails
	// for, which is not the same as a key that is missing.
	btesting.RunSubFault(t, "without_has", `
		var T = Type("T", {index: func(v, k) { return unwrap(v)[k] }})
		try {
			unique([T({})], ".a")
		} catch {
			print("caught")
		}
	`, `cannot index value with key "a"`)
}

// The error of a function of a type that a path runs is not a missing key.
func TestProgramTypePathExpressionsThatFail(t *testing.T) {
	stmts := []struct {
		name string
		stmt string
	}{
		{"sort", `sort([v, v], ".a")`},
		{"unique", `unique([v], ".a")`},
		{"mapreduce_key", `mapreduce([v], ".a", count)`},
		{"mapreduce_value", `mapreduce([v], &x -> 1, ".a", count)`},
		{"accum_pick", `reduce([v], accum.pick(".a", count))`},
		{"deeper", `unique([{b: [v]}], ".b[0].a")`},
	}

	for _, trait := range []string{"index", "has"} {
		for _, tt := range stmts {
			RunSubO(t, trait+"_"+tt.name, `
				import "accum"
				import "error"
			`+boomDecls+`
				var T = Type("T", {index: fail, `+trait+`: fail})
				var v = T(0)
				try {
					`+tt.stmt+`
					print("not thrown")
				} catch e is Boom {
					print("caught")
				}
			`, "caught")
		}
	}

	// An index that sorts by a path never returns, and the fault of the depth of
	// the calls leaves every sort.
	RunSubErr(t, "stack_overflow", `
		var T = Type("T", {
			index: func(v, k) {
				return sort([v, v], ".a")
			},
		})
		print(T(0).a)
	`, vm.ErrStackOverflow)
}

// probeReader is a reader of the Go program, which counts how often it is
// closed. It fails to read with readErr when that is not nil.
type probeReader struct {
	data    io.Reader
	readErr error
	closes  int
}

func (r *probeReader) String() string { return "<probe>" }
func (r *probeReader) Type() *vm.Type { return vm.ReaderType }

func (r *probeReader) Read(b []byte) (int, error) {
	if r.readErr != nil {
		return 0, r.readErr
	}
	return r.data.Read(b)
}

func (r *probeReader) Close() error {
	r.closes++
	return nil
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

var errProbe = errors.New("probe failed")

// runWithExports runs prog with the library and the package probe, which has
// exports. The standard output and error of the program are out.
func runWithExports(
	t *testing.T,
	prog string,
	exports export.Exports,
	out io.Writer,
) error {
	t.Helper()

	c := compiler.New()
	lib.RegisterAll(c)
	c.RegisterBuiltins("probe", exports)

	files := fs.NewMem()
	files.Put("main.b3", []byte(prog))
	c.SetFS(files)

	compiled, err := c.Compile("main.b3")
	require.NoError(t, err)

	m := vm.NewVM(compiled)
	libio.SetStdout(m, out)
	libio.SetStderr(m, out)
	return m.Run(nil)
}

// A reader that is made for a builtin of a value that is not a reader is closed
// by the builtin, also when it fails. A reader that the program passes itself
// is closed only by the builtins that close it in that case too.
func TestProgramTypeReaderIsClosed(t *testing.T) {
	// The closes of the reader of a value of a type (made), and of a reader that
	// the program passes itself (own), after the builtin succeeds or fails.
	type closes struct{ made, own int }
	var (
		both  = closes{1, 1}
		made  = closes{1, 0}
		never = closes{0, 0}
	)

	tests := []struct {
		name string
		data string
		stmt string
		ok   closes
		// readFails is the closes when reading fails, and writeFails when
		// writing does, for a statement that writes.
		readFails  closes
		writeFails *closes
	}{
		{"read_n", "data", `read(x, 2)`, made, made, nil},
		{"read", "data", `read(x)`, both, both, nil},
		{"buf_read_n", "data", `buf.read(x, 2)`, made, made, nil},
		{"buf_read", "data", `buf.read(x)`, both, both, nil},
		{"buf_read_from", "data", `buf.read_from(buf.Buffer(), x)`, both, both, nil},
		{"sha1", "data", `sha1(x)`, made, made, nil},
		{"base64_encode", "data", `base64.encode(x)`, made, made, nil},
		{"base64_decode", "aGk=", `base64.decode(x)`, made, made, nil},
		{"json_decode", `"hi"`, `json.decode(x)`, both, both, nil},
		{"file_write_to", "data", `file.write_to(x, path + "/to")`, both, both, nil},
		{"file_call", "data", `file.create(path + "/call")(x)`, made, made, nil},
		{"buffer_call", "data", `buf.Buffer()(x)`, both, made, nil},
		{"out_call", "data", `io.out()(x)`, both, made, &made},
		{"read_writer_call", "data", `io.from_crlf(buf.Buffer())(x)`,
			both, made, nil},
		{"out", "data", `io.out(x)`, both, made, &made},
		{"err", "data", `io.err(x)`, both, made, &made},
		{"discard", "data", `discard(x)`, both, made, nil},
		// skip returns the reader, which is closed when it has been read.
		{"skip", "data", `skip(x, 2)`, never, made, nil},
		{"skip_and_read", "data", `read(skip(x, 2))`, both, made, nil},
		{"take", "data", `read(take(x, 2))`, both, both, nil},
		{"from_crlf", "data", `read(io.from_crlf(x))`, both, both, nil},
		{"to_crlf", "data", `read(io.to_crlf(x, true))`, both, both, nil},
		{"str_lines", "data", `List(str.lines(x))`, both, both, nil},
		{"csv_decode", "data", `List(csv.decode(x))`, both, both, nil},
	}

	for _, tt := range tests {
		run := func(
			t *testing.T,
			made bool,
			readErr error,
			writeErr error,
			want int,
		) {
			t.Helper()

			reader := &probeReader{
				data:    strings.NewReader(tt.data),
				readErr: readErr,
			}
			exports := export.Exports{
				{N: "reader", T: export.Func, F: func(
					*vm.VM, []vm.Value, int,
				) ([]vm.Value, error) {
					return []vm.Value{reader}, nil
				}},
			}

			x := `probe.reader()`
			if made {
				x = `T(probe.reader())`
			}

			var out io.Writer = &strings.Builder{}
			if writeErr != nil {
				out = failingWriter{writeErr}
			}

			path := filepath.ToSlash(t.TempDir())
			err := runWithExports(t, `
				import "buf"
				import "encoding/base64"
				import "encoding/csv"
				import "encoding/json"
				import "file"
				import "io"
				import "probe"
				import "str"

				var T = Type("T", {reader: func(v) { return unwrap(v) }})
				var path = "`+path+`"
				var x = `+x+`
				`+tt.stmt+`
			`, exports, out)

			wantErr := errors.Join(readErr, writeErr)
			if wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, errProbe)
			}
			require.Equal(t, want, reader.closes)
		}

		t.Run(tt.name, func(t *testing.T) {
			t.Run("made", func(t *testing.T) {
				run(t, true, nil, nil, tt.ok.made)
			})
			t.Run("own", func(t *testing.T) {
				run(t, false, nil, nil, tt.ok.own)
			})
			t.Run("made_read_fails", func(t *testing.T) {
				run(t, true, errProbe, nil, tt.readFails.made)
			})
			t.Run("own_read_fails", func(t *testing.T) {
				run(t, false, errProbe, nil, tt.readFails.own)
			})
			if tt.writeFails != nil {
				t.Run("made_write_fails", func(t *testing.T) {
					run(t, true, nil, errProbe, tt.writeFails.made)
				})
				t.Run("own_write_fails", func(t *testing.T) {
					run(t, false, nil, errProbe, tt.writeFails.own)
				})
			}
		})
	}

	// The copy to a file that was closed, or to a writer of one, fails to write.
	for _, w := range []struct{ name, stmt string }{
		{"file_call_write_fails", `f(x)`},
		{"read_writer_call_write_fails", `io.from_crlf(f)(x)`},
	} {
		t.Run(w.name, func(t *testing.T) {
			path := filepath.ToSlash(filepath.Join(t.TempDir(), "f"))
			RunO(t, `
				import "file"
				import "io"

				var it
				func lines() {
					defer print("closed")
					yield "one"
					yield "two"
				}

				var T = Type("T", {
					reader: func(v) {
						it = lines()
						return stream(it)
					},
				})
				var x = T(0)
				var f = file.create("`+path+`")
				close(f)
				try {
					`+w.stmt+`
				} catch {
					print("caught", harness.is_iter_closed(it))
				}
			`, "closed\ncaught true")
		})
	}
}

// The reader of a value of a type can be a stream of a generator, whose defers
// run once the builtin that asked for the reader is done with it.
func TestProgramTypeReaderOfAGenerator(t *testing.T) {
	const prog = `
		import "buf"
		import "encoding/base64"
		import "encoding/csv"
		import "encoding/json"
		import "error"
		import "exec"
		import "file"
		import "io"
		import "str"
	` + boomDecls + `
		var it
		func lines(line, throws) {
			defer print("closed")
			yield line
			if throws {
				fail()
			}
		}

		var T = Type("T", {
			reader: func(v) {
				var p = unwrap(v)
				it = lines(p.line, p.throws)
				return stream(it)
			},
		})
	`

	tests := []struct {
		name string
		line string
		stmt string
		// written is what the statement writes to the standard output.
		written string
	}{
		{"read_n", "data", `read(x, 1)`, ""},
		{"read", "data", `read(x)`, ""},
		{"buf_read_n", "data", `buf.read(x, 1)`, ""},
		{"buf_read_from", "data", `buf.read_from(buf.Buffer(), x)`, ""},
		{"sha1", "data", `sha1(x)`, ""},
		{"base64_encode", "data", `base64.encode(x)`, ""},
		{"base64_decode", "aGk=", `base64.decode(x)`, ""},
		{"json_decode", `1`, `json.decode(x)`, ""},
		{"file_write_to", "data", `file.write_to(x, path + "/to")`, ""},
		{"file_call", "data", `file.create(path + "/call")(x)`, ""},
		{"buffer_call", "data", `buf.Buffer()(x)`, ""},
		{"out_call", "data", `io.out()(x)`, "data\n"},
		{"out", "data", `io.out(x)`, "data\n"},
		{"discard", "data", `discard(x)`, ""},
		{"skip", "data", `read(skip(x, 1))`, ""},
		{"take", "data", `read(take(x, 100))`, ""},
		{"from_crlf", "data", `read(io.from_crlf(x))`, ""},
		{"to_crlf", "data", `read(io.to_crlf(x, true))`, ""},
		{"str_lines", "data", `List(str.lines(x))`, ""},
		{"csv_decode", "data", `List(csv.decode(x))`, ""},
		{"exec", "data", `read(exec.exec(x, ["cat"]))`, ""},
	}

	for _, tt := range tests {
		for _, throws := range []bool{false, true} {
			name := tt.name
			flag, res := "false", "done true"
			if throws {
				name += "_throws"
				flag, res = "true", "caught true"
			}

			// A builtin that reads no further than the first line does not see
			// the error that comes after it.
			stmt := tt.stmt
			if throws {
				stmt = strings.ReplaceAll(stmt, "(x, 1)", "(x, 100)")
			}

			t.Run(name, func(t *testing.T) {
				if tt.name == "exec" {
					_, err := exec.LookPath("cat")
					if err != nil {
						t.Skip("cat is not available")
					}
				}

				path := filepath.ToSlash(t.TempDir())
				RunO(t, prog+`
					var path = "`+path+`"
					var x = T({line: `+"`"+tt.line+"`"+`, throws: `+flag+`})
					try {
						`+stmt+`
						print("done", harness.is_iter_closed(it))
					} catch e is Boom {
						print("caught", harness.is_iter_closed(it))
					}
				`, tt.written+"closed\n"+res)
			})
		}
	}
}

func TestProgramTypeReaderOfTheProgramStaysOpen(t *testing.T) {
	const prog = `
		import "file"

		func lines() {
			defer print("closed")
			yield "one"
			yield "two"
		}

		var it = lines()
		var r = stream(it)
	`

	RunSubO(t, "read_n", prog+`
		print(read(r, 2))
		print(harness.is_iter_closed(it))
		print(read(r, 2))
	`, "on\nfalse\ne")

	// The call of a file reads the reader to its end, which ends the generator,
	// and leaves the reader for the program to close.
	dir := filepath.ToSlash(t.TempDir())
	RunSubO(t, "file_call", `
		import "file"

		var src = file.create("`+dir+`/src")
		src("text")
		close(src)

		var r = file.open("`+dir+`/src")
		var dst = file.create("`+dir+`/dst")
		print(dst(r))
		print(read(r) == "")
	`, "4\ntrue")
}

// GetArg gives the arguments of the native function that is running, also after
// a call that replaced the operand stack by a larger one.
func TestGetArg(t *testing.T) {
	var before, after []vm.Value
	exports := export.Exports{
		{N: "args", T: export.Func, F: func(
			m *vm.VM, args []vm.Value, _ int,
		) ([]vm.Value, error) {
			before = []vm.Value{m.GetArg(0), m.GetArg(1), m.GetArg(2)}
			_, err := m.Call(args[0], []vm.Value{vm.NewInt(5000)}, 1)
			if err != nil {
				return nil, err
			}
			after = []vm.Value{m.GetArg(0), m.GetArg(1), m.GetArg(2)}
			return nil, nil
		}},
	}

	err := runWithExports(t, `
		import "probe"

		func deep(n) {
			var a = n
			var b = n
			if n == 0 {
				return a + b
			}
			return deep(n - 1)
		}

		probe.args(deep, "second")
	`, exports, io.Discard)
	require.NoError(t, err)

	require.Len(t, before, 3)
	require.True(t, vm.IsCallable(before[0]))
	require.Equal(t, vm.NewString("second"), before[1])
	require.Nil(t, before[2])
	require.Equal(t, before, after)
}
