package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

func TestBoolType(t *testing.T) {
	btesting.RunSubO(t, "false_values", `
		print(Bool(nil), Bool(false))
	`, `false false`)

	btesting.RunSubO(t, "true_values", `
		print(Bool(true), Bool(0), Bool(0.0), Bool(""), Bool([]), Bool({}), Bool(Nil))
		print(Bool(1), Bool("hello"), Bool([1, 2]))
	`, `
true true true true true true true
true true true
`)

	btesting.RunSubO(t, "result_is_a_bool", `
		print(type_of(Bool(1)) == Bool)
	`, `true`)
}

func TestIntType(t *testing.T) {
	btesting.RunSubO(t, "int", `
		print(Int(42), Int(-7))
	`, `42 -7`)

	btesting.RunSubO(t, "float_loses_its_fraction", `
		print(Int(3.9), Int(-3.9), Int(2.0))
		print(type_of(Int(2.5)) == Int)
	`, `
3 -3 2
true
`)

	// A string is read as int.parse reads it, so a prefix gives the base.
	btesting.RunSubO(t, "string", `
		import "int"
		for s in ["42", "-7", "0x1f", "010", "0b101", "1_000"] {
			print(Int(s), int.parse(s))
		}
	`, `
42 42
-7 -7
31 31
8 8
5 5
1000 1000
`)

	btesting.RunSubO(t, "parse_error_is_caught", `
		for s in ["x", "", " 1", "3.5", "9223372036854775808"] {
			try {
				Int(s)
				print("no error")
			} catch e is error.Parse {
				print("parse error")
			}
		}
	`, `
parse error
parse error
parse error
parse error
parse error
`)

	// The error says what strconv found wrong with the string.
	btesting.RunSubO(t, "parse_error_message", `
		try {
			Int("x")
		} catch e is error.Parse {
			print(e.message)
		}
	`, `strconv.ParseInt: parsing "x": invalid syntax`)

	for _, tc := range []struct{ name, value, typ string }{
		{"bool", `true`, "Bool"},
		{"list", `[1]`, "List"},
		{"map", `{}`, "Map"},
		{"type", `Int`, "Type"},
	} {
		btesting.RunSubFault(t, "fault_"+tc.name, `
			try {
				Int(`+tc.value+`)
			} catch {
				print("caught")
			}
		`, tc.typ+" is not convertible to Int")
	}

	// The Floats next to the ends of the range: -2^63 is the minimum Int, and 2^63 is
	// one more than the maximum.
	btesting.RunSubO(t, "float_at_the_ends_of_the_range", `
		print(Int(-9223372036854775808.0))
		print(Int(9223372036854774784.0))
	`, `
-9223372036854775808
9223372036854774784
`)

	for _, tc := range []struct{ name, value, text string }{
		{"nan", `Float("NaN")`, "NaN"},
		{"inf", `Float("inf")`, "+Inf"},
		{"negative_inf", `Float("-inf")`, "-Inf"},
		{"above_the_range", `9223372036854775808.0`, "9.223372036854776e+18"},
		{"below_the_range", `-9223372036854777856.0`, "-9.223372036854778e+18"},
	} {
		btesting.RunSubFault(t, "fault_"+tc.name, `
			try {
				Int(`+tc.value+`)
			} catch {
				print("caught")
			}
		`, "the Float "+tc.text+" is not in the range of an Int")
	}

	btesting.RunSubErr(t, "fault_nil", `Int(nil)`, stub.ErrInvalidArg)
	btesting.RunSubErr(t, "no_args", `Int()`, stub.ErrInsufficientArgs)
	btesting.RunSubErr(t, "two_args", `Int(1, 2)`, stub.ErrTooManyArgs)
}

func TestFloatType(t *testing.T) {
	btesting.RunSubO(t, "numbers", `
		print(Float(2.5), Float(7) / 2, type_of(Float(3)) == Float)
	`, `2.5 3.5 true`)

	// A string is read as float.parse reads it.
	btesting.RunSubO(t, "string", `
		import "float"
		for s in ["1.5", "-2", "1.5e2", "inf", "NaN"] {
			print(Float(s), float.parse(s))
		}
	`, `
1.5 1.5
-2 -2
150 150
+Inf +Inf
NaN NaN
`)

	btesting.RunSubO(t, "parse_error_is_caught", `
		for s in ["x", "", " 1", "1e999"] {
			try {
				Float(s)
				print("no error")
			} catch e is error.Parse {
				print("parse error")
			}
		}
	`, `
parse error
parse error
parse error
parse error
`)

	for _, tc := range []struct{ name, value, typ string }{
		{"bool", `false`, "Bool"},
		{"list", `[1]`, "List"},
	} {
		btesting.RunSubFault(t, "fault_"+tc.name, `
			try {
				Float(`+tc.value+`)
			} catch {
				print("caught")
			}
		`, tc.typ+" is not convertible to Float")
	}

	btesting.RunSubErr(t, "fault_nil", `Float(nil)`, stub.ErrInvalidArg)
}

func TestStrType(t *testing.T) {
	// Str gives the text that print writes, for every value.
	btesting.RunSubO(t, "same_text_as_print", `
		var values = [
			nil, true, 42, 1.5, "s", [1, "a", nil], {a: "b"}, print, range(1),
			Int, error.IO, error.new("oops"), r`+"`a+`"+`
		]
		for v in values {
			var s = Str(v)
			print(type_of(s) == Str, s)
			print(true, v)
		}
	`, `
true <nil>
true <nil>
true true
true true
true 42
true 42
true 1.5
true 1.5
true s
true s
true [1 a <nil>]
true [1 a <nil>]
true {a: "b"}
true {a: "b"}
true <func>
true <func>
true <Iterator>
true <Iterator>
true Int
true Int
true error.IO
true error.IO
true error.new("oops")
true error.new("oops")
true a+
true a+
`)
}

func TestListType(t *testing.T) {
	btesting.RunSubO(t, "values", `
		print(List([1, 2]), List(range(3)), List(range(0)), List({}))
	`, `[1 2] [0 1 2] [] []`)

	// Of an entry that has several values it takes the first.
	btesting.RunSubO(t, "first_value_of_each_entry", `
		print(List({a: 1, b: 2}))
		print(List(enumerate(["x", "y"])))
	`, `
[a b]
[0 1]
`)

	btesting.RunSubO(t, "copy_of_a_list", `
		import "list"
		var nested = [1]
		var a = [nested, 2]
		var b = List(a)
		print(a == b)
		b[1] = 3
		list.append(nested, 4)
		print(a)
		print(b)
	`, `
false
[[1 4] 2]
[[1 4] 3]
`)

	btesting.RunSubO(t, "closes_the_iterator", `
		func gen() {
			defer print("closed")
			yield 1
			yield 2
		}
		var it = gen()
		print(List(it))
		print(harness.is_iter_closed(it))
	`, `
closed
[1 2]
true
`)

	btesting.RunSubO(t, "closes_the_iterator_when_it_fails", `
		func gen() {
			defer print("closed")
			yield 1
			throw "stop"
		}
		var it = gen()
		try {
			List(it)
		} catch e {
			print(e.message)
		}
		print(harness.is_iter_closed(it))
	`, `
closed
stop
true
`)

	btesting.RunSubErr(t, "fault_nil", `List(nil)`, stub.ErrInvalidArg)
	btesting.RunSubErr(t, "fault_string", `List("abc")`, stub.ErrInvalidArg)
	btesting.RunSubErr(t, "fault_int", `List(3)`, stub.ErrInvalidArg)
}

func TestMapType(t *testing.T) {
	btesting.RunSubO(t, "entries", `
		print(Map(filter({a: 1, b: 2, c: 3}, &k, v -> v > 1)))
		print(Map(enumerate(["x", "y"])))
		print(Map({}), Map(filter({}, &k, v -> true)))
	`, `
{b: 2, c: 3}
{[0]: "x", [1]: "y"}
{} {}
`)

	// The last value of a repeated key wins, and the key keeps its place.
	btesting.RunSubO(t, "repeated_key", `
		func gen() {
			yield "a", 1
			yield "b", 2
			yield "a", 3
		}
		print(Map(gen()))
	`, `{a: 3, b: 2}`)

	btesting.RunSubO(t, "entry_with_more_values", `
		func gen() {
			yield "a", 1, true
			yield "b", 2, true
		}
		print(Map(gen()))
	`, `{a: 1, b: 2}`)

	btesting.RunSubO(t, "copy_of_a_map", `
		import "list"
		var nested = [1]
		var a = {x: nested}
		var b = Map(a)
		print(a == b)
		b.y = 2
		list.append(nested, 4)
		print(a)
		print(b)
	`, `
false
{x: [1 4]}
{x: [1 4], y: 2}
`)

	btesting.RunSubO(t, "closes_the_iterator", `
		func gen() {
			defer print("closed")
			yield "a", 1
		}
		var it = gen()
		print(Map(it))
		print(harness.is_iter_closed(it))
	`, `
closed
{a: 1}
true
`)

	btesting.RunSubO(t, "closes_the_iterator_when_it_fails", `
		func gen() {
			defer print("closed")
			yield "a", 1
			throw "stop"
		}
		var it = gen()
		try {
			Map(it)
		} catch e {
			print(e.message)
		}
		print(harness.is_iter_closed(it))
	`, `
closed
stop
true
`)

	const oneValue = "Map: the iterator gives one value for each entry, " +
		"and a key and a value are needed"

	for _, tc := range []struct{ name, value string }{
		{"list", `[1, 2]`},
		{"empty_list", `[]`},
		{"range", `range(3)`},
	} {
		btesting.RunSubFault(t, "fault_"+tc.name, `
			try {
				Map(`+tc.value+`)
			} catch {
				print("caught")
			}
		`, oneValue)
	}

	// An iterator that gives one value is closed, and nothing is read from it:
	// its generator stays at the first yield, and only its defer runs.
	t.Run("fault_closes_without_reading", func(t *testing.T) {
		out := btesting.RunFault(t, `
			func gen() {
				defer print("closed")
				yield 1
				print("read")
				yield 2
			}
			var it = gen()
			next(it)
			Map(it)
		`, oneValue)
		require.Equal(t, "closed", out)
	})

	btesting.RunSubErr(t, "fault_nil", `Map(nil)`, stub.ErrInvalidArg)
	btesting.RunSubErr(t, "fault_int", `Map(3)`, stub.ErrInvalidArg)
}

func TestRegexType(t *testing.T) {
	btesting.RunSubO(t, "match", `
		print("xaabx" | str.match_first(Regex("a+b")))
		print(type_of(Regex("")) == Regex)
	`, `
[aab]
true
`)

	btesting.RunSubFault(t, "invalid_pattern", `
		try {
			Regex("(")
		} catch e {
			print(e.message)
		}
	`, "Regex: invalid pattern: error parsing regexp: missing closing ): `(`")

	// The reason comes from the pattern, not from a fixed text.
	btesting.RunSubFault(t, "invalid_nested_repetition", `
		try {
			Regex("a**")
		} catch e {
			print(e.message)
		}
	`, "Regex: invalid pattern: error parsing regexp: invalid nested repetition operator: `**`")

	btesting.RunSubErr(t, "fault_nil", `Regex(nil)`, stub.ErrInvalidArg)
	btesting.RunSubErr(t, "fault_regex", `Regex(Regex("a"))`, stub.ErrInvalidArg)
}

// A type goes where a function does.
func TestTypeAsCallable(t *testing.T) {
	btesting.RunSubO(t, "map", `
		print(List(map(["1", "2"], Int)))
	`, `[1 2]`)

	btesting.RunSubO(t, "pipeline", `
		print(range(3) | map(Str) | List())
		print(range(3) | List)
	`, `
[0 1 2]
[0 1 2]
`)
}

// The stack trace names the frame of the call of a type with its text.
func TestStackNamesTheConstructor(t *testing.T) {
	prog := btesting.CompileSource(t, `Int("x")`)
	err := vm.NewVM(prog).Run(nil)
	require.ErrorContains(t, err, "<builtin>  Int\n")
}
