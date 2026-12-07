package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

// runSubArgErr runs the call as a sub-test and checks that it fails with want,
// an argument error of the generated code. The call is inside a try, so that
// the test also checks that a try does not catch the error: a program whose try
// catches it ends without an error, and fails the test.
func runSubArgErr(t *testing.T, name string, call string, want error) {
	t.Helper()
	btesting.RunSubErr(t, name, `
		try {
			`+call+`
		} catch e {
			print("caught")
		}
	`, want)
}

// The iterator form of a stat function closes its iterator when adding a value
// fails. An iterator that is read to its end is closed already, so only the
// functions that can fail on a value are here: count and hist cannot.
func TestStatIterClosesIteratorOnFailure(t *testing.T) {
	for _, fn := range []string{"avg", "max", "min", "sum"} {
		btesting.RunSubO(t, fn, `
			var it = [1, {}, 3] | map(&v -> v)
			try {
				`+fn+`(it)
			} catch e {
				print("caught")
			}
			print(f"iter_closed={harness.is_iter_closed(it)}")
		`, `
caught
iter_closed=true
`)
	}
}
