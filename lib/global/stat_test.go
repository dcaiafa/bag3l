package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/stretchr/testify/require"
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
// functions that can fail on a value are here: count and hist cannot. The failure
// is a fault, which a try does not catch, so the iterator is looked at by a defer
// that runs as the fault leaves the program.
func TestStatIterClosesIteratorOnFailure(t *testing.T) {
	for _, tc := range []struct {
		fn  string
		msg string
	}{
		{"avg", "avg: expected Int or Float, got Map"},
		{"max", "operation not supported between Map and Int"},
		{"min", "operation not supported between Map and Int"},
		{"sum", "operation not supported between Int and Map"},
	} {
		t.Run(tc.fn, func(t *testing.T) {
			out := btesting.RunFault(t, `
				var it = [1, {}, 3] | map(&v -> v)
				defer print(f"iter_closed={harness.is_iter_closed(it)}")
				try {
					`+tc.fn+`(it)
				} catch e {
					print("caught")
				}
			`, tc.msg)
			require.Equal(t, "iter_closed=true", out)
		})
	}
}
