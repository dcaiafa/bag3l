package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestEnumerate(t *testing.T) {
	btesting.RunSubO(t, "basic", `
		var a = ["a", "b", "c"]
		for i, e in enumerate(a) {
    	print(i, e)
		}
`, `0 a
1 b
2 c`)

	btesting.RunSubO(t, "just_index", `
		var a = ["a", "b", "c"]
		for i in enumerate(a) {
    	print(i, a[i])
		}
`, `0 a
1 b
2 c`)

	// Only the Bool of next: no value is asked of the iterator.
	btesting.RunSubO(t, "next_ok_only", `
		var it = enumerate(["a"])
		var ok = next(it)
		print(ok)
		ok = next(it)
		print(ok)
	`, `
true
false
`)

	// A value that is skipped still counts for the index.
	btesting.RunSubO(t, "next_statement", `
		var it = enumerate(["a", "b"])
		next(it)
		var i, v, ok = next(it)
		print(i, v, ok)
	`, `1 b true`)
}
