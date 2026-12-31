package tests

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// An arithmetic operator asks the type of the left operand, and then that of the
// right one, and its function gets the operands as they are written.
func TestProgramTypeArithmeticOperands(t *testing.T) {
	RunSubO(t, "order", `
		var T
		T = Type("T", {
			mul: func(a, b) {
				if a is T {
					return f"T * {b}"
				}
				return f"{a} * T"
			},
		})
		print(2 * T(1))
		print(T(1) * 2)
		print("s" * T(1))
	`, `
2 * T
T * 2
s * T
`)

	RunSubO(t, "two_types", `
		var A = Type("A", {add: func(a, b) { return "A" }})
		var B = Type("B", {add: func(a, b) { return "B" }})
		print(A(1) + B(2), B(2) + A(1))
	`, `A B`)

	RunSubO(t, "left_without_the_operator", `
		var A = Type("A", {sub: func(a, b) { return "A" }})
		var B = Type("B", {add: func(a, b) { return "B" }})
		print(A(1) + B(2))
	`, `B`)
}

// An add that fails because of an operator of its own body is not one that
// refuses its operands: the other one is not asked.
func TestProgramTypeArithmeticThatFails(t *testing.T) {
	const prog = `
		var A = Type("A", {add: func(a, b) { return 1 + "x" }})
		var B = Type("B", {
			add: func(a, b) {
				print("asked B")
				return 1
			},
		})
		print(A(1) + B(2))
	`

	out := btesting.RunFault(t, prog, "operation not supported between Int and Str")
	require.Empty(t, out)

	RunErr(t, prog, vm.ErrOperationNotSupported)
}

// == of a value of the type and one of another type is false, and calls nothing.
func TestProgramTypeEqualOfAnotherType(t *testing.T) {
	RunO(t, `
		var T = Type("T", {
			eq: func(a, b) {
				print("eq")
				return true
			},
			cmp: func(a, b) {
				print("cmp")
				return 0
			},
		})
		var Other = Type("Other")
		var v = T(1)

		print(v == 1, 1 == v, v == nil, nil == v)
		print(v != 1, 1 != v, v != nil)
		print(v == Other(1), Other(1) == v, v == T)
		print(deep_equal(v, 1), deep_equal([v], [1]))

		match v {
			1, "a", nil, true, 1.5 {
				print("a value")
			}
			Int, Str {
				print("a type")
			}
			r`+"`.*`"+` {
				print("a regex")
			}
			[...] {
				print("a list")
			}
			{...} {
				print("a map")
			}
			_ {
				print("other")
			}
		}

		print(v == v, v != v)
		match v {
			v {
				print("itself")
			}
		}
	`, `
false false false false
true true true
false false false
false false
other
true false
itself
`)
}

func TestProgramTypeEqual(t *testing.T) {
	RunSubO(t, "eq_without_cmp", `
		var T = Type("T", {eq: func(a, b) { return unwrap(a) == unwrap(b) }})
		var v = T(1)
		print(v == T(1), v == T(2), v != T(1))
		print(deep_equal([v], [T(1)]), deep_equal({k: v}, {k: T(2)}))
		match T(1) {
			v {
				print("matched")
			}
		}
	`, `
true false false
true false
matched
`)

	// cmp does not give ==, which is then identity.
	RunSubO(t, "cmp_without_eq", `
		var T = Type("T", {cmp: func(a, b) { return 0 }})
		var v = T(1)
		var w = T(1)
		print(v == w, v != w, v == v, v <= w, v >= w, v < w, v > w)
	`, `false true true true true false false`)

	RunSubO(t, "cmp_of_itself", `
		var T = Type("T", {
			cmp: func(a, b) {
				print("cmp")
				return 0
			},
		})
		var v = T(1)
		print(v <= v)
	`, `
cmp
true
`)

	for _, tt := range []struct{ name, expr, msg string }{
		{"int_right", `v < 1`, "operation not supported between T and Int"},
		{"int_left", `1 > v`, "operation not supported between Int and T"},
		{"nil", `v <= nil`, "operation not supported between T and Nil"},
		{"other_type", `v >= w`, "operation not supported between T and U"},
	} {
		btesting.RunSubFault(t, tt.name, `
			func cmp(a, b) {
				print("asked")
				return 0
			}
			var T = Type("T", {cmp: cmp})
			var U = Type("U", {cmp: cmp})
			var v = T(1)
			var w = U(1)
			print(`+tt.expr+`)
		`, tt.msg)
	}
}

func TestProgramTypeOptionalIndex(t *testing.T) {
	RunO(t, `
		var With = Type("With", {
			index: func(v, k) { return unwrap(v)[k] },
			has: func(v, k) { return has(unwrap(v), k) },
		})
		var Without = Type("Without", {
			index: func(v, k) {
				print("index", k)
				return unwrap(v)[k]?
			},
		})

		var w = With({a: 1})
		print(w["a"]?, w["b"]?)

		var o = Without({a: 1})
		print(o["a"]?, o["b"]?)
		print(o["b"])
	`, `
1 <nil>
index a
index b
1 <nil>
index b
<nil>
`)

	// Without has, v[k]? is the same call as v[k], so it fails when index does.
	btesting.RunSubFault(t, "index_that_fails", `
		var T = Type("T", {index: func(v, k) { return unwrap(v)[k] }})
		print(T({})["b"]?)
	`, `cannot index value with key "b"`)
}

func TestProgramTypeExpand(t *testing.T) {
	RunSubO(t, "list_literal", `
		var T = Type("T", {iterate: func(v) { return unwrap(v) }})
		print([0, T([1, 2])..., 3])
	`, `[0 1 2 3]`)

	// Only a List can be expanded into the arguments of a call.
	btesting.RunSubFault(t, "call", `
		func f(a, b) {}
		var T = Type("T", {iterate: func(v) { return unwrap(v) }})
		f(T([1, 2])...)
	`, "cannot expand T argument")
}

func TestProgramTypeMapOfTraitsIsReadOnce(t *testing.T) {
	btesting.RunSubFault(t, "added", `
		var traits = {str: func(v) { return "one" }}
		var T = Type("T", traits)
		traits.str = func(v) { return "two" }
		traits.len = func(v) { return 1 }
		var v = T(1)
		print(v)
		len(v)
	`, "argument T does not have length")

	RunSubO(t, "changed", `
		var traits = {str: func(v) { return "one" }}
		var T = Type("T", traits)
		traits.str = func(v) { return "two" }
		traits.ad = 1
		print(T(1))
	`, `one`)
}

func TestProgramTypesWithOneName(t *testing.T) {
	RunO(t, `
		func eq(a, b) {
			return true
		}
		var A = Type("T", {eq: eq})
		var B = Type("T", {eq: eq})
		var a = A(1)
		var b = B(1)

		print(A, B, A == B)
		print(type_of(a) == type_of(b), a is A, a is B)
		print(a == b, a == A(2))
	`, `
T T false
false true false
false true
`)
}

// A map, in, has and unique compare a value of a type by identity, whatever its
// eq says.
func TestProgramTypeIdentity(t *testing.T) {
	RunO(t, `
		var T = Type("T", {eq: func(a, b) { return true }})
		var v = T(1)
		var w = T(1)

		var names = {[v]: "v"}
		print(v == w)
		print(names[v]?, names[w]?)
		print(has(names, v), has(names, w))
		print(has([v], v), has([v], w))
		print(len(unique([v, w, v])))
	`, `
true
v <nil>
true false
true false
2
`)
}

// A pattern of a list or of a map does not look inside a value of a type.
func TestProgramTypePatternsOfCollections(t *testing.T) {
	RunO(t, `
		var T
		T = Type("T", {
			len: func(v) { return 1 },
			index: func(v, k) { return 1 },
			has: func(v, k) { return true },
			iterate: func(v) { return [1] },
		})

		match T(1) {
			[var a] {
				print("list")
			}
			{x: var x} {
				print("map")
			}
			var v is T when v.x > 0 {
				print("T")
			}
		}
	`, `T`)
}

func TestProgramTypeUse(t *testing.T) {
	RunO(t, `
		var T = Type("T", {
			index: func(v, k) { return unwrap(v)[k] },
			set_index: func(v, k, x) { unwrap(v)[k] = x },
		})

		func twice(v, k) {
			return v[k] * 2
		}

		var v = T({x: 1})
		v.x = 2
		v.x += 1
		v["y"] = 5
		print(v.x, v["y"])
		print(v | twice("x"))
	`, `
3 5
6
`)
}

// The functions of a type can need a stack that is larger than the one that
// holds the operands, which is then replaced.
func TestProgramTypeOperatorsInExpressions(t *testing.T) {
	RunO(t, `
		func deep(n) {
			if n == 0 {
				return 0
			}
			return deep(n - 1) + 1
		}

		var T
		T = Type("T", {
			str: func(v) { return f"T{unwrap(v) + deep(400) - 400}" },
			add: func(a, b) {
				return T(unwrap(a) + unwrap(b) + deep(500) - 500)
			},
			neg: func(v) { return T(deep(600) - 600 - unwrap(v)) },
			index: func(v, k) { return deep(700) + k },
			eq: func(a, b) { return deep(800) == 800 },
			cmp: func(a, b) { return deep(900) - 901 },
		})

		func f(x, y) {
			return [x, y]
		}

		var a = T(1)
		var b = T(2)

		print([1, 2, a + b, f(3, a + b)])
		print([1, -a, a[2], a == b, f(a < b, a + b), 4])

		func gen() {
			var x = 10
			yield [x, a + b, -a, a[1], a == b, a < b, x]
			yield f(x, f(a + b, x))
		}
		for r in gen() {
			print(r)
		}
	`, `
[1 2 T3 [3 T3]]
[1 T-1 702 true [true T3] 4]
[10 T3 T-1 701 true true 10]
[10 [T3 10]]
`)
}
