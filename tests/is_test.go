package tests

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// isTypes declares the error types that the programs below use: B and Sibling
// descend from A, and C from B.
const isTypes = `
var A = error.new("a")
var B = error.new("b", A)
var C = error.new("c", B)
var Sibling = error.new("sibling", A)
`

func TestIs(t *testing.T) {
	RunSubO(t, "its_type_and_parents", isTypes+`
		print(C() is C, C() is B, C() is A, C() is error.Error)
		print(C() is not C, C() is not B, C() is not A, C() is not error.Error)
	`, `
true true true true
false false false false
`)

	RunSubO(t, "sibling_and_descendant", isTypes+`
		print(B() is Sibling, A() is B, error.Error() is A)
		print(B() is not Sibling, A() is not B, error.Error() is not A)
	`, `
false false false
true true true
`)

	RunSubO(t, "values_that_are_not_errors", isTypes+`
		print("a" is A, 1 is A, nil is A, A is A)
		print("a" is not A, 1 is not A, nil is not A, A is not A)
		print("a" is error.Error, 1 is error.Error, nil is error.Error)
	`, `
false false false false
true true true true
false false false
`)

	RunSubO(t, "caught_error", isTypes+`
		try {
			throw "plain"
		} catch e {
			print(e is error.Error, e is A, e is not A)
		}
	`, `true false true`)
}

// The right side of `is` must be a type, whatever the left side is. Anything else
// is a fault, which no clause catches.
func TestIsWithARightSideThatIsNotAType(t *testing.T) {
	test := func(name, expr, rightType string) {
		t.Run(name, func(t *testing.T) {
			out, err := run(`
				try {
					print(`+expr+`)
				} catch e is error.Error {
					print("caught")
				} catch {
					print("caught")
				}
			`, nil)
			require.ErrorContains(t, err,
				`the right side of "is" must be a type, not `+rightType)
			require.True(t, vm.IsFault(err))
			require.Empty(t, out)
		})
	}

	test("left_nil", `nil is "Str"`, "Str")
	test("left_bool", `true is "Str"`, "Str")
	test("left_int", `1 is "Str"`, "Str")
	test("left_float", `1.5 is "Str"`, "Str")
	test("left_str", `"s" is "Str"`, "Str")
	test("left_list", `[1] is "Str"`, "Str")
	test("left_map", `{a: 1} is "Str"`, "Str")
	test("left_regex", "r`a` is \"Str\"", "Str")
	test("left_func", `func() {} is "Str"`, "Str")
	test("left_iter", `range(1) is "Str"`, "Str")
	test("left_error", `error.IO() is "Str"`, "Str")
	test("left_type", `error.IO is "Str"`, "Str")

	test("right_nil", `1 is nil`, "Nil")
	test("right_nil_and_left_nil", `nil is nil`, "Nil")
	test("right_bool", `1 is true`, "Bool")
	test("right_int", `1 is 1`, "Int")
	test("right_list", `[1] is [1]`, "List")
	test("negated", `"s" is not "s"`, "Str")
}

func TestIsPrecedence(t *testing.T) {
	// `(2 is A)` is a Bool, which cannot be added to 1.
	RunSubO(t, "below_arithmetic", isTypes+`
		print(1 + 2 is A, 2 * 3 is not A)
	`, `false true`)

	RunSubO(t, "with_the_comparisons_to_the_left", isTypes+`
		print(B() is A == true, B() is A != true)
		print(1 == 2 is A)
	`, `
true false
false
`)

	RunSubO(t, "above_and_or", isTypes+`
		var x = B()
		var y = Sibling()
		print(x is A and y is not B, x is Sibling or y is A, false or x is not A)
	`, `true true false`)

	RunSubO(t, "ternary", isTypes+`
		print(B() is A ?? "yes" : "no", B() is not A ?? "yes" : "no")
	`, `yes no`)

	RunSubO(t, "format_string", isTypes+`
		print(f"{B() is A} {B() is not A}")
	`, `true false`)

	RunSubO(t, "guard", isTypes+`
		match B() {
			var v when v is Sibling {
				print("wrong")
			}
			var v when v is not A {
				print("wrong")
			}
			var v when v is A {
				print("matched")
			}
		}
	`, `matched`)

	RunSubO(t, "lambda", isTypes+`
		var f = &v -> v is A
		var g = &v -> v is not A
		print(f(B()), g(B()))
	`, `true false`)

	RunSubO(t, "right_of_a_pipe_in_parentheses", isTypes+`
		print(B() | (&v -> v is A))
	`, `true`)
}

func TestIsRightSide(t *testing.T) {
	const values = `
		var types = {a: A}
		var list = [Sibling, A]
		func pick() {
			return A
		}
		func all() {
			return types
		}
		var x = B()
	`

	RunSubO(t, "member", isTypes+values+`
		print(x is types.a, x is not types.a)
	`, `true false`)

	RunSubO(t, "index", isTypes+values+`
		print(x is list[1], x is list[0], x is types["a"])
	`, `true false true`)

	RunSubO(t, "call", isTypes+values+`
		print(x is pick(), x is all().a, x is not pick())
	`, `true true false`)

	RunSubO(t, "parentheses", isTypes+values+`
		print(x is (false ?? Sibling : A), x is not (true ?? Sibling : A))
	`, `true true`)
}

func TestIsLineBreaks(t *testing.T) {
	RunSubO(t, "after_is_and_is_not", isTypes+`
		var yes = B() is
			A
		var no = B() is not
			A
		print(yes, no)
	`, `true false`)

	// As for the binary operators, the line before ends its statement.
	t.Run("before_is", func(t *testing.T) {
		_, err := compile(`var x = 1
			is x`)
		require.ErrorContains(t, err, "main.b3:2:4: unexpected IS")
	})
}

func TestIsEvaluationOrder(t *testing.T) {
	RunO(t, isTypes+`
		func left() {
			print("left")
			return B()
		}
		func right() {
			print("right")
			return A
		}
		print(left() is right())
		print(left() is not right())
	`, `
left
right
true
left
right
false
`)
}

// `not` binds tighter than `is`, so `not v is T` would not be the negation of the
// test, which is written `v is not T`.
func TestNotBeforeIs(t *testing.T) {
	// The program gets the type of a Bool from its host.
	params := map[string]vm.Value{"bool_type": vm.BoolType}

	RunSubPO(t, "parentheses_around_not", `
		!param bool_type
		var v = 1
		print((not v) is bool_type, ((not v)) is bool_type, (not v) is not bool_type)
	`, params, `true true false`)

	RunSubPO(t, "parentheses_around_is", `
		!param bool_type
		var v = 1
		print(not (v is bool_type), not (v is not bool_type))
	`, params, `true false`)

	// The result of `is not` is a negation that the program does not write with a
	// `not` before an operand.
	RunSubPO(t, "is_of_the_result_of_is_not", `
		!param bool_type
		print(1 is not bool_type is bool_type)
	`, params, `true`)

	const (
		negatedIs    = `write "v is not T" instead of "not v is T"`
		negatedIsNot = `write "v is T" instead of "not v is not T"`
	)
	for _, tc := range []struct{ name, expr, want string }{
		{"is", `not v is T`, negatedIs},
		{"is_not", `not v is not T`, negatedIsNot},
		{"operand_in_parentheses", `not (v) is T`, negatedIs},
		{"negation_in_parentheses", `not (not v) is T`, negatedIs},
		{"after_and", `v and not v is T`, negatedIs},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compile("var v = 1\nvar T = 2\nprint(" + tc.expr + ")")
			require.ErrorContains(t, err, tc.want)
		})
	}

	t.Run("position", func(t *testing.T) {
		_, err := compile("var v = 1\nvar T = 2\nprint(v, not v is T)")
		require.ErrorContains(t, err,
			`main.b3:3:10: write "v is not T" instead of "not v is T"`)
	})
}

func TestIsIsReserved(t *testing.T) {
	RunSubO(t, "key_of_a_map", `
		print({is: 1}["is"])
	`, `1`)

	for _, tc := range []struct{ name, src, pos string }{
		{"variable", `var is = 1`, "1:5"},
		{"member", "var m = {}\nprint(m.is)", "2:9"},
		{"field_called_error", "var m = {}\nprint(m.error.is)", "2:15"},
		{"function", `func is(v) { }`, "1:6"},
		{"parameter", `func f(is) { }`, "1:8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compile(tc.src)
			require.EqualError(t, err, "main.b3:"+tc.pos+": unexpected IS")
		})
	}
}

// A program that calls error.is, as the test of an error is written elsewhere, is
// told of the operator.
func TestErrorIsNamesTheOperator(t *testing.T) {
	for _, tc := range []struct{ name, src, pos string }{
		{"call", "import \"error\"\nprint(error.is(1, error.IO))\nprint(2)", "2:13"},
		{"condition", "import \"error\"\nif error.is(1, error.IO) {\n}", "2:10"},
		{"f_string", "import \"error\"\nprint(f\"{error.is(1, error.IO)}\")", "2:16"},
		{"twice", "import \"error\"\nerror.is(1, error.IO)\nerror.is(2, error.IO)", "2:7"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compile(tc.src)
			require.EqualError(t, err,
				"main.b3:"+tc.pos+`: write "e is T" instead of "error.is(e, T)"`)
		})
	}
}
