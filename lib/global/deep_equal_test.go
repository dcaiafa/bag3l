package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestDeepEqual(t *testing.T) {
	btesting.RunSubO(t, "basic_positive", `
var x = { foo: "bar" }
var a = {
	a: 1
	b: [1, { c: "hi" }]
	d: x
}
var b = {
	a: 1
	b: [1, { c: "hi" }]
	d: x
}
print(deep_equal(a, b))
`, "true")
	btesting.RunSubO(t, "basic_negative", `
var x = { foo: "bar" }
var a = {
	a: 1
	b: [1, { c: "hi" }]
	d: x
}
var b = {
	a: 1
	b: [1, { c: "bye" }]
	d: x
}
print(deep_equal(a, b))
`, "false")

}

// Two distinct lists or maps that contain themselves are not equal: the comparison
// ends, as not equal, where it comes back to a list or a map that it is already
// comparing. Two lists like that used to overflow the Go stack.
func TestDeepEqualCycles(t *testing.T) {
	btesting.RunSubO(t, "lists_contain_themselves", `
		var a = [1]
		a[0] = a
		var b = [1]
		b[0] = b
		print(deep_equal(a, b))
	`, `false`)

	// The cycle goes through a list and a map, and it is found whichever of them
	// the comparison starts from.
	btesting.RunSubO(t, "list_and_map_contain_each_other", `
		var a = [1]
		var m = {}
		m.x = a
		a[0] = m
		var b = [1]
		var n = {}
		n.x = b
		b[0] = n
		print(deep_equal(a, b))
		print(deep_equal(m, n))
	`, `
false
false
`)

	// A list that is in a list twice is not a cycle: the list is not being
	// compared any more when the second one is.
	btesting.RunSubO(t, "shared_list", `
		var s = [1, 2]
		print(deep_equal([s, s], [[1, 2], [1, 2]]))
	`, `true`)
}
