package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

func TestHas(t *testing.T) {
	btesting.RunSubO(t, "map", `
		var m = {a: 1}
		print(has(m, "a"), has(m, "b"))
	`, `true false`)

	btesting.RunSubO(t, "list", `
		print(has([1, "a"], "a"), has([1, "a"], 2))
	`, `true false`)

	// An iterator is searched until the value is found, and closed after.
	btesting.RunSubO(t, "iterator", `
		var it = range(5)
		print(has(it, 3))
		print(f"closed={harness.is_iter_closed(it)}")
		print(has(range(5), 9))
	`, `
true
closed=true
false
`)

	btesting.RunSubO(t, "nil_container", `
		print(has(nil, 1), has(nil, nil))
	`, `false false`)

	btesting.RunSubO(t, "nil_value", `
		print(has({[nil]: 1}, nil), has([1, nil], nil), has([1], nil))
	`, `true true false`)

	btesting.RunSubO(t, "empty", `
		print(has({}, 1), has([], 1), has(range(0), 1))
	`, `false false false`)

	btesting.RunSubErr(t, "not_iterable", `has(1, 2)`, stub.ErrInvalidArg)

	// The third argument used to be ignored.
	btesting.RunSubErr(t, "too_many_args", `has([1], 1, 2)`, stub.ErrTooManyArgs)
}
