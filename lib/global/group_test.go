package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestGroup(t *testing.T) {
	// group is a reducer that collects the values: reduce calls it with a nil
	// accumulator and the first value, then with the list and each value, and
	// at the end with the list alone.
	btesting.RunSubO(t, "reduce", `
		print(reduce([1, "a", 2.5], group))
	`, `[1 a 2.5]`)

	// A nil value is not collected.
	btesting.RunSubO(t, "reduce_nil_value", `
		print(reduce([1, nil, 2], group))
	`, `[1 2]`)

	// Nothing to reduce: only the last call is made, with a nil accumulator.
	btesting.RunSubO(t, "reduce_empty", `
		print(reduce([], group))
	`, `[]`)

	// A nil accumulator starts a new list.
	btesting.RunSubO(t, "nil_accumulator", `
		print(group(nil), group(nil, nil), group(nil, 1))
	`, `[] [] [1]`)

	// The value is optional, and a nil one is the same as none: the list is
	// returned as it is.
	btesting.RunSubO(t, "no_value", `
		var l = [1]
		print(group(l), group(l, nil), l)
	`, `[1] [1] [1]`)

	// The value is added to the list that was given, which is returned.
	btesting.RunSubO(t, "adds_to_list", `
		var l = [1]
		var r = group(l, 2)
		print(r, l)
	`, `[1 2] [1 2]`)
}
