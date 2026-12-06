package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// TestRange adds to TestRange in tests/std_test.go, which has the three call
// forms: the errors, the empty ranges, and the step that is automatic only
// when it is omitted.
func TestRange(t *testing.T) {
	// The step is picked when it is omitted: 1 up to the end, -1 down to it.
	btesting.RunSubO(t, "automatic_step", `
		print(list.into(range(2, 5)), list.into(range(5, 2)))
	`, `[2 3 4] [5 4 3]`)

	btesting.RunSubO(t, "empty", `
		print(list.into(range(0)), list.into(range(3, 3)))
	`, `[] []`)

	// When start == end, neither direction is wrong for the step: an explicit step
	// of either sign still gives an empty range, not an error.
	btesting.RunSubO(t, "empty_explicit_step", `
		print(list.into(range(3, 3, 1)), list.into(range(3, 3, -1)))
	`, `[] []`)

	// The errors that range itself returns have no sentinel: they are checked
	// by their text.
	runErr := func(t *testing.T, src string) error {
		t.Helper()
		m := vm.NewVM(btesting.CompileSource(t, src))
		return m.Run(nil)
	}

	// An explicit step of 0 is an error, unlike an omitted one.
	t.Run("step_zero", func(t *testing.T) {
		err := runErr(t, `range(1, 5, 0)`)
		require.ErrorContains(t, err, "step argument cannot be zero")
	})

	t.Run("step_zero_descending", func(t *testing.T) {
		err := runErr(t, `range(5, 1, 0)`)
		require.ErrorContains(t, err, "step argument cannot be zero")
	})

	t.Run("negative_step_up", func(t *testing.T) {
		err := runErr(t, `range(1, 5, -1)`)
		require.ErrorContains(t, err, "when start < end, step must be positive")
	})

	t.Run("positive_step_down", func(t *testing.T) {
		err := runErr(t, `range(5, 1, 1)`)
		require.ErrorContains(t, err, "when start > end, step must be negative")
	})
}
