package global_test

import (
	"io"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// mod of durations is tested by TestTimeDuration in lib/time.
func TestMod(t *testing.T) {
	btesting.RunSubO(t, "int", `
		print(mod(7, 3), mod(-7, 3), mod(3, 7))
	`, `1 -1 3`)

	// The errors of the operation keep their identity: errors.Is finds them.
	btesting.RunSubErr(t, "divide_by_zero", `mod(7, 0)`, vm.ErrDivideByZero)
	btesting.RunSubErr(t, "nil_right", `mod(1, nil)`, vm.ErrOperationNotSupported)

	// They are runtime errors, like the ones of the / operator: a try does not
	// catch them, and the program ends with the same error.
	btesting.RunSubErr(t, "divide_by_zero_not_catchable", `
		try {
			mod(1, 0)
		} catch e {
			print("caught")
		}
	`, vm.ErrDivideByZero)
	btesting.RunSubErr(t, "nil_right_not_catchable", `
		try {
			mod(1, nil)
		} catch e {
			print("caught")
		}
	`, vm.ErrOperationNotSupported)

	// The error of mod itself, for an argument that does not support the
	// operation, has no sentinel: it is checked by its text. It keeps its text,
	// and a try does not catch it either.
	runErr := func(t *testing.T, src string) error {
		t.Helper()
		m := vm.NewVM(btesting.CompileSource(t, src))
		libio.SetStdout(m, io.Discard)
		return m.Run(nil)
	}

	t.Run("not_operable_nil", func(t *testing.T) {
		err := runErr(t, `
			try {
				mod(nil, 1)
			} catch e {
				print("caught")
			}
		`)
		require.ErrorContains(t, err, "argument does not support operation")
	})

	t.Run("not_operable_list", func(t *testing.T) {
		err := runErr(t, `
			try {
				mod([1], 2)
			} catch e {
				print("caught")
			}
		`)
		require.ErrorContains(t, err, "argument does not support operation")
	})
}
