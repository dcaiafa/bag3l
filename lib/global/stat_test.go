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
