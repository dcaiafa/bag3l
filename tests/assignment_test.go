package tests

import "testing"

func TestAssignment(t *testing.T) {
	RunSubO(t, "single", `
		var a
		a = 1
		print(a)`,
		`1`)

	RunSubO(t, "multi", `
		func f(x) {
			return x - 2
		}
		var a, b, c
		a, b, c = 1, 1+1, f(5)
		print(a, b, c)`,
		`1 2 3`)

	RunSubO(t, "func_single", `
  	func foo(x) {
			return x + 1
		}
		var a
		a = foo(1)
		print(a)
	`, `2`)

	RunSubO(t, "func_multi", `
  	func foo(x) {
			return x, x+1, x+2
		}
		var a, b, c
		a, b, c = foo(1)
		print(a, b, c)
	`, `1 2 3`)

	RunSubO(t, "func_multi_discard", `
  	func foo(x) {
			return x, x+1, x+2
		}
		var a, b, c
		a = foo(1)
		print(a)
	`, `1`)

	RunSubO(t, "nil", `
		var a
		a = 1
		print(a)
		a = nil
		print(a)
		`,
		`
1
<nil>
`)

	RunSubO(t, "pipe_multi", `
		func f(x) {
			return x, x+1
		}
		var a, b
		a, b = 1 | f
		print(a, b)
	`, `1 2`)

	RunSubO(t, "pipe_multi_var", `
		func f(x) {
			return x, x+1
		}
		var a, b = 1 | f
		print(a, b)
	`, `1 2`)

	RunSubO(t, "pipe_multi_index", `
		func f(x) {
			return x, x+1
		}
		var m = {}
		var l = [0]
		m.k, l[0] = 1 | f
		print(m.k, l[0])
	`, `1 2`)

	RunSubO(t, "pipe_chain_multi", `
		func f(x) {
			return x, x+1
		}
		func g(x) {
			return x
		}
		var a, b
		a, b = 1 | g | f
		print(a, b)
	`, `1 2`)
}
