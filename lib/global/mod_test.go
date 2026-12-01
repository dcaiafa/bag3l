package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// mod of durations is tested by TestTimeDuration in lib/time.
func TestMod(t *testing.T) {
	btesting.RunSubO(t, "int", `
		print(mod(7, 3), mod(-7, 3), mod(3, 7))
	`, `1 -1 3`)

	// The errors of the operation are returned as they are.
	btesting.RunSubErr(t, "divide_by_zero", `mod(7, 0)`, vm.ErrDivideByZero)
	btesting.RunSubErr(t, "nil_right", `mod(1, nil)`, vm.ErrOperationNotSupported)

	// The error of mod itself keeps its text, and a try catches it.
	btesting.RunSubO(t, "not_operable", `
		try {
			mod(nil, 1)
		} catch e {
			print(e.message)
		}
		try {
			mod([1], 2)
		} catch e {
			print(e.message)
		}
	`, `
argument does not support operation
argument does not support operation
`)
}
