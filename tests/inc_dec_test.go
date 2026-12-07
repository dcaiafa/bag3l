package tests

import "testing"

func TestIncDec(t *testing.T) {
	RunSubO(t, "inc", `var a = 2; a++; print(a)`, `3`)
	RunSubO(t, "inc_float", `var a = 2.5; a++; print(a)`, `3.5`)
	RunSubO(t, "sub", `var a = 2; a--; print(a)`, `1`)
	RunSubO(t, "sub_float", `var a = 2.5; a--; print(a)`, `1.5`)
	RunSubO(t, "index", `var a = [1, 5]; a[0]++; a[1]--; print(a)`, `[2 4]`)
	RunSubO(t, "member", `var o = {k: 1}; o.k++; o.k++; o.k--; print(o)`, `{k: 2}`)
}

// Like a compound assignment, `++` and `--` evaluate the target of an index or of a
// member access, and the index, once.
func TestIncDecEvaluatesTargetOnce(t *testing.T) {
	RunSubO(t, "index_inc", `
		var n = 0
		func idx() { n = n + 1; return 0 }
		var a = [10]
		a[idx()]++
		print(a, "idx called", n, "times")
	`, `[11] idx called 1 times`)

	RunSubO(t, "index_dec", `
		var n = 0
		func idx() { n = n + 1; return 0 }
		var a = [10]
		a[idx()]--
		print(a, "idx called", n, "times")
	`, `[9] idx called 1 times`)

	RunSubO(t, "member_inc", `
		var n = 0
		var o = {x: 1}
		func get() { n = n + 1; return o }
		get().x++
		print(o, "get called", n, "times")
	`, `{x: 2} get called 1 times`)

	RunSubO(t, "member_dec", `
		var n = 0
		var o = {x: 1}
		func get() { n = n + 1; return o }
		get().x--
		print(o, "get called", n, "times")
	`, `{x: 0} get called 1 times`)

	RunSubO(t, "index_function_literal", `
		var m = {k: 1}
		m[(func(a){ return a })("k")]++
		print(m)
	`, `{k: 2}`)
}
