package math_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestTrunc(t *testing.T) {
	// A Float is cut toward zero: not rounded, and not floored for a negative.
	btesting.RunSubO(t, "float", `
		import "math"
		print(math.trunc(2.7), math.trunc(-2.7))
	`, `2 -2`)

	// An Int is accepted, and the result is a Float all the same.
	btesting.RunSubO(t, "int", `
		import "math"
		print(math.trunc(3), type_of(math.trunc(3)))
	`, `3 Float`)
}
