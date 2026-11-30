package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

// TestNArg in tests/std_test.go also tests the count of the caller.
func TestNarg(t *testing.T) {
	// narg() is the number of arguments that the function calling it got,
	// whatever it declares, and not the number of its own arguments.
	btesting.RunSubO(t, "caller_count", `
		func f(a, b) {
			return narg()
		}
		print(f(), f(1, 2, 3))
	`, `0 3`)

	// Any argument used to be ignored.
	btesting.RunSubErr(t, "argument", `narg(1)`, stub.ErrTooManyArgs)
}
