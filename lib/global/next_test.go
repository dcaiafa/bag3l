package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

// next returns the values of the iterator followed by a Bool that says whether
// there was a value, and it returns as many values as the caller asks for.
func TestNext(t *testing.T) {
	btesting.RunSubO(t, "values", `
		var it = iterate([1, 2])
		var v, ok = next(it)
		print(v, ok)
		v, ok = next(it)
		print(v, ok)
	`, `
1 true
2 true
`)

	// Only the Bool.
	btesting.RunSubO(t, "ok_only", `
		var it = iterate([1])
		var ok = next(it)
		print(ok)
		ok = next(it)
		print(ok)
	`, `
true
false
`)

	// A call whose result is discarded still takes a value from the iterator.
	btesting.RunSubO(t, "statement", `
		var it = range(1, 4)
		next(it)
		var v, ok = next(it)
		print(v, ok)
	`, `2 true`)

	// An iterator that produces several values. At the end every value is nil.
	btesting.RunSubO(t, "multiple_values", `
		var it = enumerate(["a"])
		var i, v, ok = next(it)
		print(i, v, ok)
		i, v, ok = next(it)
		print(i, v, ok)
	`, `
0 a true
<nil> <nil> false
`)

	// An iterator with nothing to produce is closed.
	btesting.RunSubO(t, "empty", `
		var it = iterate([])
		var v, ok = next(it)
		print(v, ok)
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `
<nil> false
iter_closed=true
`)

	// A list is iterable, but next takes an iterator: it does not make a new
	// iterator from the list, which would give its first value on every call.
	btesting.RunSubErr(t, "list", `
		var v, ok = next([1, 2])
	`, stub.ErrInvalidArg)
}
