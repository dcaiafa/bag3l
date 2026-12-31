package tests

import (
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// geomPackage is a package that exports a type with operators, and a function
// that takes its values.
const geomPackage = `
var Vec = Type("geom.Vec", {
	new: func(x, y) { return {x: x, y: y} },
	str: func(v) { return f"({v.x}, {v.y})" },
	index: func(v, key) { return unwrap(v)[key] },
	eq: func(a, b) { return a.x == b.x and a.y == b.y },
	add: func(a, b) { return Vec(a.x + b.x, a.y + b.y) },
	neg: func(v) { return Vec(-v.x, -v.y) },
	mul: func(a, b) {
		if a is Vec {
			return Vec(a.x * b, a.y * b)
		}
		return Vec(a * b.x, a * b.y)
	},
})

func dot(a, b) {
	return a.x * b.x + a.y * b.y
}
`

func TestProgramTypeOfAPackage(t *testing.T) {
	out, err := runFiles(t, map[string]string{
		"geom/vec.b3": geomPackage,
		"main.b3": `
import "//geom"

var v = geom.Vec(1, 2)

print(v + geom.Vec(3, 4))             // (4, 6)
print(2 * v, -v)                      // (2, 4) (-1, -2)
print(v == geom.Vec(1, 2))            // true
print(type_of(v), v is geom.Vec)      // geom.Vec true
print(v | geom.dot(v))                // 5
v.x = 5                               // a fault: Vec has no set_index
`,
	})
	require.ErrorContains(t, err, "geom.Vec is read-only")
	require.True(t, vm.IsFault(err))
	require.Equal(t, `(4, 6)
(2, 4) (-1, -2)
true
geom.Vec true
5`, out)
}

func TestProgramTypeOfACollection(t *testing.T) {
	RunO(t, `
		import "list"

		var Stack = Type("Stack", {
			new: func() { return [] },
			len: func(s) { return len(unwrap(s)) },
			iterate: func(s) {
				var items = unwrap(s)
				var i = len(items) - 1
				while i >= 0 {
					yield items[i]
					i -= 1
				}
			},
		})

		var s = Stack()
		list.append(unwrap(s), 1, 2, 3)

		print(type_of(s), s is Stack, s is Iterable, s)
		print(len(s))
		for x in s {
			print(x)
		}
		print([s...], List(s))
	`, `
Stack true true <Stack>
3
3
2
1
[3 2 1] [3 2 1]
`)
}

// showArguments declares show, which prints the name of a function and the
// arguments that it got, a value of T as its payload in T(...).
const showArguments = `
var T

func show(name, got) {
	var line = name
	for a in got {
		if a is T {
			line += f" T({unwrap(a)})"
		} else {
			line += f" {a}"
		}
	}
	print(line)
}
`

func TestProgramTypeArguments(t *testing.T) {
	RunO(t, showArguments+`
		T = Type("T", {
			new: func(a, b) { show("new", args()); return a },
			str: func(v) { show("str", args()); return "text" },
			call: func(v) { show("call", args()); return 1, 2 },
			index: func(v, key) { show("index", args()); return 10 },
			set_index: func(v, key, value) { show("set_index", args()) },
			slice: func(v, begin, end) { show("slice", args()); return "part" },
			len: func(v) { show("len", args()); return 3 },
			has: func(v, key) { show("has", args()); return key == "yes" },
			iterate: func(v) { show("iterate", args()); return [1, 2] },
			reader: func(v) { show("reader", args()); return "data" },
			close: func(v) { show("close", args()); return "ignored" },
		})

		var v = T("p", "extra")

		print(Str(v))

		var a, b = v("x", "y")
		print(a, b)
		v()

		print(v["k"])
		print(v.f)
		v["k"] = 5
		v.f = 6

		print(v[1:2])
		print(v[1:])
		print(v[:2])
		print(v[:])

		print(len(v))
		print(has(v, "yes"), has(v, "no"))
		print(v["yes"]?, v["no"]?)

		for x in v {
			print(x)
		}
		print([v...])

		print(read(v))

		close(v)
		close(v)
	`, `
new p extra
str T(p)
text
call T(p) x y
1 2
call T(p)
index T(p) k
10
index T(p) f
10
set_index T(p) k 5
set_index T(p) f 6
slice T(p) 1 2
part
slice T(p) 1 <nil>
part
slice T(p) 0 2
part
slice T(p) 0 <nil>
part
len T(p)
3
has T(p) yes
has T(p) no
true false
has T(p) yes
index T(p) yes
has T(p) no
10 <nil>
iterate T(p)
1
2
iterate T(p)
[1 2]
reader T(p)
data
close T(p)
close T(p)
`)
}

func TestProgramTypeArgumentsOfOperators(t *testing.T) {
	RunO(t, showArguments+`
		T = Type("T", {
			eq: func(a, b) { show("eq", args()); return false },
			cmp: func(a, b) { show("cmp", args()); return -5 },
			add: func(a, b) { show("add", args()); return "sum" },
			sub: func(a, b) { show("sub", args()); return "difference" },
			mul: func(a, b) { show("mul", args()); return "product" },
			div: func(a, b) { show("div", args()); return "quotient" },
			mod: func(a, b) { show("mod", args()); return nil },
			neg: func(v) { show("neg", args()); return "negated" },
		})

		var v = T("p")
		var w = T("q")

		print(v == w)
		print(v != w)
		print(v < w)
		print(v <= w)
		print(v > w)
		print(v >= w)
		print(v + w, v - w)
		print(v * w, v / w)
		print(mod(v, w))
		print(v + 1, 1 + v)
		print(-v)
	`, `
eq T(p) T(q)
false
eq T(p) T(q)
true
cmp T(p) T(q)
true
cmp T(p) T(q)
true
cmp T(p) T(q)
false
cmp T(p) T(q)
false
add T(p) T(q)
sub T(p) T(q)
sum difference
mul T(p) T(q)
div T(p) T(q)
product quotient
mod T(p) T(q)
<nil>
add T(p) 1
add 1 T(p)
sum sum
neg T(p)
negated
`)
}

func TestProgramTypeWithoutFunctions(t *testing.T) {
	RunO(t, `
		var T = Type("T")
		var v = T(1)
		var w = T(1)

		print(unwrap(v))
		print(v, Str(v), [v], {k: v})
		print(v == v, v == w, v != v, v != w)
		print(v is Callable, v is Iterable, v is Iter, v is Reader, v is Writer)
	`, `
1
<T> <T> [<T>] {k: <T>}
true false false true
false false false false false
`)

	const notBetween = "operation not supported between T and T"

	tests := []struct {
		name string
		stmt string
		msg  string
	}{
		{"new_none", `T()`, "T takes one argument, its payload, and got 0"},
		{"new_two", `T(1, 2)`, "T takes one argument, its payload, and got 2"},
		{"call", `v()`, `cannot call "T"`},
		{"index", `print(v[1])`, "type T is not indexable"},
		{"optional_index", `print(v[1]?)`, "type T is not indexable"},
		{"field", `print(v.x)`, "type T is not indexable"},
		{"set_index", `v[1] = 2`, "type T is not indexable"},
		{"slice", `print(v[1:])`, `cannot slice "T"`},
		{"len", `len(v)`, "argument T does not have length"},
		{"has", `has(v, 1)`,
			`invalid argument at index 0: value of type "T" is not iterable`},
		{"for", `for x in v {}`, "invalid argument at index 0"},
		{"expand", `print([v...])`, `value of type "T" is not iterable`},
		{"reader", `read(v)`, "invalid argument at index 0"},
		{"close", `close(v)`, "arg #1 T is not closeable"},
		{"cmp", `print(v < w)`, notBetween},
		{"add", `print(v + w)`, notBetween},
		{"sub", `print(v - w)`, notBetween},
		{"mul", `print(v * w)`, notBetween},
		{"div", `print(v / w)`, notBetween},
		{"mod", `print(mod(v, w))`, notBetween},
		{"neg", `print(-v)`, "operation not supported for T"},
	}

	for _, tt := range tests {
		btesting.RunSubFault(t, tt.name, `
			var T = Type("T")
			var v = T(1)
			var w = T(2)
			try {
				`+tt.stmt+`
			} catch {
				print("caught")
			}
		`, tt.msg)
	}
}

// A function that a type does not have is not one that another function stands
// in for.
func TestProgramTypeWithOtherFunctions(t *testing.T) {
	tests := []struct {
		name  string
		trait string
		stmt  string
		msg   string
	}{
		{"read_only", "index", `v.x = 1`, "T is read-only"},
		{"read_only_compound", "index", `v.x += 1`, "T is read-only"},
		{"compound_without_index", "set_index", `v.x += 1`,
			"type T is not indexable"},
		{"add_without_cmp", "add", `print(v < v)`,
			"operation not supported between T and T"},
		{"cmp_without_add", "cmp", `print(v + v)`,
			"operation not supported between T and T"},
		{"neg_with_add", "add", `print(-v)`, "operation not supported for T"},
	}

	for _, tt := range tests {
		btesting.RunSubFault(t, tt.name, `
			var T = Type("T", {`+tt.trait+`: func(a, b, c) { return 1 }})
			var v = T(1)
			`+tt.stmt+`
		`, tt.msg)
	}
}

func TestProgramTypeResults(t *testing.T) {
	RunSubO(t, "iterate", `
		var T = Type("T", {iterate: func(v) { return unwrap(v) }})
		for x in T([1, 2]) {
			print(x)
		}
		print([T({a: 1, b: 2})...])
		print([T(range(3))...])
		print([T([])...])
	`, `
1
2
[a b]
[0 1 2]
[]
`)

	RunSubO(t, "reader", `
		import "buf"
		var T = Type("T", {reader: func(v) { return unwrap(v) }})
		print(read(T("str")))
		print(read(T(buf.Buffer("buffer"))))
		print(read(T(take("taken!", 5))))
		print(T("x") is Reader)
	`, `
str
buffer
taken
false
`)

	RunSubO(t, "len_zero", `
		var T = Type("T", {len: func(v) { return 0 }})
		print(len(T(1)))
	`, `0`)

	RunSubO(t, "cmp_sign", `
		var T
		T = Type("T", {cmp: func(a, b) { return (unwrap(a) - unwrap(b)) * 100 }})
		for n in [1, 2, 3] {
			print(T(n) < T(2), T(n) <= T(2), T(n) > T(2), T(n) >= T(2))
		}
	`, `
true true false false
false true false true
false false true true
`)

	// A value that has several of these is taken by an overload as an iterator
	// before it is taken as a reader.
	RunSubO(t, "iterate_and_reader", `
		var T = Type("T", {
			iterate: func(v) { return ["item"] },
			reader: func(v) { return "data" },
		})
		var taken = take(T(1), 3)
		print(taken is Iter, List(taken))
	`, `true [item]`)
}

func TestProgramTypeWrongResults(t *testing.T) {
	const noIterator = `geom.Vec: "iterate" must return an Iter, a List or a Map, not `
	const noReader = `geom.Vec: "reader" must return a Reader or a Str, not `

	tests := []struct {
		name  string
		trait string
		stmt  string
		msg   string
	}{
		{"str", `str: func(v) { return 1 }`, `print(v)`,
			`geom.Vec: "str" must return a Str, not Int`},
		{"str_nil", `str: func(v) { return nil }`, `print([v])`,
			`geom.Vec: "str" must return a Str, not Nil`},
		{"len", `len: func(v) { return "3" }`, `len(v)`,
			`geom.Vec: "len" must return an Int, not Str`},
		{"len_negative", `len: func(v) { return -1 }`, `len(v)`,
			`geom.Vec: "len" must not be negative, and it is -1`},
		{"has", `has: func(v, k) { return 1 }`, `has(v, 1)`,
			`geom.Vec: "has" must return a Bool, not Int`},
		{"has_of_an_optional_index",
			`has: func(v, k) { return nil }, index: func(v, k) { return 1 }`,
			`print(v[1]?)`,
			`geom.Vec: "has" must return a Bool, not Nil`},
		{"iterate_itself", `iterate: func(v) { return v }`, `for x in v {}`,
			noIterator + "geom.Vec"},
		{"iterate_int", `iterate: func(v) { return 1 }`, `print([v...])`,
			noIterator + "Int"},
		{"iterate_str", `iterate: func(v) { return "abc" }`, `List(v)`,
			noIterator + "Str"},
		{"iterate_nil", `iterate: func(v) { return nil }`, `for x in v {}`,
			noIterator + "Nil"},
		{"reader_itself", `reader: func(v) { return v }`, `read(v)`,
			noReader + "geom.Vec"},
		{"reader_list", `reader: func(v) { return [] }`, `read(v)`,
			noReader + "List"},
		{"reader_nil", `reader: func(v) { return nil }`, `read(v)`,
			noReader + "Nil"},
		{"eq", `eq: func(a, b) { return 1 }`, `print(v == w)`,
			`geom.Vec: "eq" must return a Bool, not Int`},
		{"eq_of_not_equal", `eq: func(a, b) { return nil }`, `print(v != w)`,
			`geom.Vec: "eq" must return a Bool, not Nil`},
		{"cmp", `cmp: func(a, b) { return true }`, `print(v < w)`,
			`geom.Vec: "cmp" must return an Int, not Bool`},
		{"new_returns_nothing", `new: func() {}`, `print(v)`,
			"function was expected to return at least 1 values, but returned only 0"},
	}

	for _, tt := range tests {
		btesting.RunSubFault(t, tt.name, `
			var T = Type("geom.Vec", {`+tt.trait+`})
			var v = T(1)
			var w = T(2)
			try {
				`+tt.stmt+`
			} catch {
				print("caught")
			}
		`, tt.msg)
	}
}

// An error that a function of a type throws leaves the operation as it is.
func TestProgramTypeThrows(t *testing.T) {
	tests := []struct {
		trait string
		stmt  string
	}{
		{"new", `T(1)`},
		{"str", `print(T(1))`},
		{"str", `print([T(1)])`},
		{"call", `T(1)()`},
		{"index", `print(T(1)[1])`},
		{"set_index", `T(1)[1] = 2`},
		{"slice", `print(T(1)[1:])`},
		{"len", `len(T(1))`},
		{"has", `has(T(1), 1)`},
		{"has", `print(T(1)[1]?)`},
		{"iterate", `for x in T(1) {}`},
		{"iterate", `print([T(1)...])`},
		{"reader", `read(T(1))`},
		{"close", `close(T(1))`},
		{"eq", `print(T(1) == T(2))`},
		{"eq", `print(T(1) != T(2))`},
		{"eq", `match T(1) {
			other {}
			_ {}
		}`},
		{"cmp", `print(T(1) < T(2))`},
		{"add", `print(T(1) + 1)`},
		{"sub", `print(T(1) - 1)`},
		{"mul", `print(1 * T(1))`},
		{"div", `print(T(1) / 1)`},
		{"mod", `print(mod(T(1), 1))`},
		{"neg", `print(-T(1))`},
	}

	for i, tt := range tests {
		// index is there for has, without which v[k]? calls no has.
		traits := tt.trait + `: fail`
		if tt.trait == "has" {
			traits += `, index: fail`
		}

		// A value of T cannot be made when new fails.
		other := `var other = T(2)`
		if tt.trait == "new" {
			other = ``
		}

		RunSubO(t, fmt.Sprintf("%v_%v", tt.trait, i), `
			import "error"

			var Boom = error.new("boom")

			func fail() {
				throw Boom("x", 42)
			}

			var T = Type("T", {`+traits+`})
			`+other+`

			try {
				`+tt.stmt+`
				print("not thrown")
			} catch e is Boom {
				print(e.data, type_of(e) == Boom)
			}
		`, "42 true")
	}
}

// A function of a type can sleep: another coroutine runs meanwhile, on a stack
// of its own, and the operation gives its result afterwards.
func TestProgramTypeSleeps(t *testing.T) {
	tests := []struct {
		name  string
		trait string
		stmt  string
		res   string
	}{
		{"new", `new: func(x) { sleep(2); return [x] }`,
			`res = unwrap(T(5))`, "[5]"},
		{"str", `str: func(v) { sleep(2); return "s" }`, `res = Str(v)`, "s"},
		{"call", `call: func(v, x) { sleep(2); return x * 10 }`,
			`res = v(4)`, "40"},
		{"index", `index: func(v, k) { sleep(2); return k + 1 }`,
			`res = v[1]`, "2"},
		{"set_index",
			`set_index: func(v, k, x) { sleep(2); unwrap(v)[k] = x }`,
			`v["k"] = 3
			res = unwrap(v)["k"]`, "3"},
		{"slice", `slice: func(v, b, e) { sleep(2); return b + e }`,
			`res = v[1:2]`, "3"},
		{"len", `len: func(v) { sleep(2); return 7 }`, `res = len(v)`, "7"},
		{"has", `has: func(v, k) { sleep(2); return true }`,
			`res = has(v, 1)`, "true"},
		{"iterate", `iterate: func(v) { sleep(2); return [1, 2] }`,
			`res = [v...]`, "[1 2]"},
		{"reader", `reader: func(v) { sleep(2); return "data" }`,
			`res = read(v)`, "data"},
		{"close",
			`close: func(v) { sleep(2); unwrap(v)["closed"] = true }`,
			`close(v)
			res = unwrap(v)["closed"]`, "true"},
		{"eq", `eq: func(a, b) { sleep(2); return true }`,
			`res = v == w`, "true"},
		{"cmp", `cmp: func(a, b) { sleep(2); return -1 }`,
			`res = v < w`, "true"},
		{"add", `add: func(a, b) { sleep(2); return "add" }`,
			`res = v + w`, "add"},
		{"sub", `sub: func(a, b) { sleep(2); return "sub" }`,
			`res = v - w`, "sub"},
		{"mul", `mul: func(a, b) { sleep(2); return "mul" }`,
			`res = v * w`, "mul"},
		{"div", `div: func(a, b) { sleep(2); return "div" }`,
			`res = v / w`, "div"},
		{"mod", `mod: func(a, b) { sleep(2); return "mod" }`,
			`res = mod(v, w)`, "mod"},
		{"neg", `neg: func(v) { sleep(2); return "neg" }`, `res = -v`, "neg"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				RunO(t, `
					import "co"

					func depth(n) {
						if n == 0 {
							return 0
						}
						return depth(n - 1) + 1
					}

					func other() {
						sleep(1)
						print("other", depth(300))
					}

					var T = Type("T", {`+tt.trait+`})
					var v = T({})
					var w = T({})

					func gen() {
						var res
						`+tt.stmt+`
						yield res
					}

					co.start(other)
					var res
					`+tt.stmt+`
					print(res)

					co.start(other)
					for r in gen() {
						print(r)
					}
				`, "other 300\n"+tt.res+"\nother 300\n"+tt.res)
			})
		})
	}
}

// Recursion that never ends is a stack overflow, also when no function of Bag3l
// takes part in it: a function of a type can be a builtin.
func TestProgramTypeStackOverflow(t *testing.T) {
	tests := []struct {
		name  string
		trait string
		stmt  string
	}{
		{"str", `str: func(v) { return Str(v) }`, `print(v)`},
		{"eq", `eq: func(a, b) { return a == b }`, `print(v == w)`},
		{"index", `index: func(v, k) { return v[k] }`, `print(v[1])`},
		{"add", `add: func(a, b) { return a + b }`, `print(v + w)`},
		{"builtin_str", `str: Str`, `print(v)`},
		{"builtin_len", `len: len`, `len(v)`},
		{"builtin_has", `has: has`, `has(v, 1)`},
		{"builtin_close", `close: close`, `close(v)`},
		{"builtin_iterate", `iterate: iterate`, `for x in v {}`},
		{"builtin_reader", `reader: read`, `read(v)`},
		{"builtin_eq", `eq: deep_equal`, `print(v == w)`},
		{"builtin_mod", `mod: mod`, `print(mod(v, w))`},
	}

	for _, tt := range tests {
		RunSubErr(t, tt.name, `
			var T
			T = Type("T", {`+tt.trait+`})
			var v = T(1)
			var w = T(2)
			try {
				`+tt.stmt+`
			} catch {
				print("caught")
			}
		`, vm.ErrStackOverflow)
	}
}

func TestProgramTypeFaultsOfCreation(t *testing.T) {
	tests := []struct {
		name string
		call string
		msg  string
	}{
		{"empty_name", `Type("")`, "Type: the name cannot be empty"},
		{"key", `Type("T", {[1]: print})`,
			"Type: the name of a trait must be a Str, not Int"},
		{"nil_key", `Type("T", {[nil]: print})`,
			"Type: the name of a trait must be a Str, not Nil"},
		{"unknown", `Type("T", {ad: print})`, `Type: there is no trait "ad"`},
		{"writer", `Type("T", {writer: print})`,
			`Type: there is no trait "writer"`},
		{"value", `Type("T", {add: 1})`,
			`Type: the trait "add" must be a Callable, not Int`},
		{"nil_value", `Type("T", {new: nil})`,
			`Type: the trait "new" must be a Callable, not Nil`},
		{"first_of_the_map", `Type("T", {str: 1, ad: print})`,
			`Type: the trait "str" must be a Callable, not Int`},
		{"first_of_the_map_reversed", `Type("T", {ad: print, str: 1})`,
			`Type: there is no trait "ad"`},
	}

	for _, tt := range tests {
		btesting.RunSubFault(t, tt.name, `
			try {
				`+tt.call+`
			} catch {
				print("caught")
			}
		`, tt.msg)
	}
}

// A builtin, a type and a value with the trait call are callables too.
func TestProgramTypeCallables(t *testing.T) {
	RunO(t, `
		var Echo = Type("Echo", {call: func(v, x) { return f"echo {type_of(x)}" }})

		var T = Type("T", {new: List, str: Echo(nil), add: deep_equal})

		var v = T([1, 2])
		print(unwrap(v))
		print(v)
		print(v + v, v + 1)
	`, `
[1 2]
echo T
true false
`)
}
