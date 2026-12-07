package tests

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAssignmentOp(t *testing.T) {
	RunSubO(t, "plus", `var a = 1; a += 2; print(a)`, `3`)
	RunSubO(t, "minus", `var a = 1; a -= 2; print(a)`, `-1`)
	RunSubO(t, "mul", `var a = 2; a *= 3; print(a)`, `6`)
	RunSubO(t, "div", `var a = 5; a /= 2.0; print(a)`, `2.5`)
	RunSubO(t, "index", `var a = [8]; a[0] += 2; a[0] -= 4; a[0] *= 3; a[0] /= 2; print(a)`, `[9]`)
	RunSubO(t, "member", `var o = {k: 8}; o.k += 2; o.k -= 4; o.k *= 3; o.k /= 2; print(o)`, `{k: 9}`)
}

// A compound assignment evaluates the expressions that name its target (the target
// of an index or of a member access, and the index) once, in the order they are
// written, and before the right-hand side.
func TestAssignmentOpEvaluatesTargetOnce(t *testing.T) {
	RunSubO(t, "index_call", `
		var n = 0
		func idx() { n = n + 1; return 0 }
		var a = [10]
		a[idx()] += 1
		print(a, "idx called", n, "times")
	`, `[11] idx called 1 times`)

	RunSubO(t, "index_function_literal", `
		var m = {k: 1}
		m[(func(a){ return a })("k")] += 1
		print(m)
	`, `{k: 2}`)

	RunSubO(t, "index_target_call", `
		var n = 0
		var a = [10]
		func get() { n = n + 1; return a }
		get()[0] += 1
		print(a, "get called", n, "times")
	`, `[11] get called 1 times`)

	RunSubO(t, "member_target_call", `
		var n = 0
		var o = {x: 1}
		func get() { n = n + 1; return o }
		get().x += 5
		print(o, "get called", n, "times")
	`, `{x: 6} get called 1 times`)

	RunSubO(t, "target_function_literal", `
		var o = {x: 1}
		(func(v) { return v })(o).x += 1
		print(o)
	`, `{x: 2}`)

	RunSubO(t, "order", `
		var a = [10]
		var o = {x: 1}
		func target(v) { print("target"); return v }
		func index() { print("index"); return 0 }
		func rhs() { print("rhs"); return 1 }
		target(a)[index()] += rhs()
		target(o).x += rhs()
		print(a, o)
	`, `
target
index
rhs
target
rhs
[11] {x: 2}`)

	// The right-hand side runs after the target and the index are evaluated, so
	// what it does to the variables they were read from does not move the store.
	RunSubO(t, "rhs_does_not_change_the_index", `
		var i = 0
		var a = [1, 2]
		func rhs() { i = 1; return 10 }
		a[i] += rhs()
		print(a, i)
	`, `[11 2] 1`)

	RunSubO(t, "rhs_does_not_change_the_target", `
		var a = [1]
		var b = [100]
		var t = a
		func rhs() { t = b; return 10 }
		t[0] += rhs()
		print(a, b)
	`, `[11] [100]`)

	// A compound assignment in the index is a statement of its own function.
	RunSubO(t, "nested", `
		var m = {k: 1}
		var log = [0]
		m[(func() { log[0] += 1; return "k" })()] += 1
		print(m, log)
	`, `{k: 2} [1]`)

	RunSubO(t, "loop", `
		var idxs = [0, 1, 2, 0, 1, 2]
		var n = 0
		func idx() { var i = idxs[n]; n++; return i }
		var a = [0, 0, 0]
		for i in range(0, 6) { a[idx()] += i }
		print(a, "idx called", n, "times")
	`, `[3 5 7] idx called 6 times`)

	RunSubO(t, "captured_target", `
		var a = [1]
		var o = {n: 1}
		func bump() { a[0] += 1; a[0]++; o.n += 1; o.n-- }
		bump(); bump()
		print(a, o)
	`, `[5] {n: 1}`)

	RunSubO(t, "global_target", `
		var a = [1]
		var o = {k: 1}
		func main() {
			a[0] += 1
			a[0]++
			o.k += 1
			o.k--
			print(a, o)
		}
	`, `[3] {k: 1}`)

	RunSubO(t, "generator", `
		func gen(a) {
			var i = 0
			while i < len(a) {
				a[i] += 10
				yield a[i]
				i++
			}
		}
		var a = [1, 2]
		for v in gen(a) { print(v) }
		print(a)
	`, `
11
12
[11 12]`)
}

// There is no `%=`: the language has no `%` operator (`%` starts a format token, and
// mod() is a function), so `%=` is a lexical error. It must not be a token of its own
// that no rule of the grammar accepts, which is reported by the name of the token
// ("unexpected ASSIGN_MOD").
func TestAssignmentOpHasNoMod(t *testing.T) {
	_, err := compile("var x = 5\nx %= 2\nprint(x)\n")
	require.EqualError(t, err, "main.b3:2:3: unexpected character '='")
}

// The optional modifier is not allowed in the target of an assignment, whatever the
// form of the assignment.
func TestAssignmentOpOptionalTarget(t *testing.T) {
	for _, stmt := range []string{
		`a.b?.c += 1`,
		`a.b?[0] -= 1`,
		`a.b?.c++`,
		`a.b?[0]--`,
	} {
		t.Run(stmt, func(t *testing.T) {
			_, err := compile("var a = {b: {c: 1}}\n" + stmt)
			require.ErrorContains(t, err,
				"optional modifier can only be used at the end of member-access/index expressions")
		})
	}
}
