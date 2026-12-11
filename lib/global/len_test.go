package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

// The calls with nil, a map, a list and a string, empty or not, are tested by
// TestLen in tests/std_test.go.
func TestLen(t *testing.T) {
	// The error of len itself keeps its text. It is a plain error, so a fault,
	// which a try does not catch.
	btesting.RunSubFault(t, "no_length", `
		try {
			len(1)
		} catch e {
			print(e.message)
		}
	`, `argument Int does not have length`)

	// The second argument used to be ignored.
	btesting.RunSubErr(t, "too_many_args", `len([1], 2)`, stub.ErrTooManyArgs)
}
