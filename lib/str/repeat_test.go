package str_test

import (
	"io"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// TestStrRepeatCount adds to TestStrRepeat, in str_test.go. strings.Repeat
// panics on a negative count and on a result that is longer than an int can
// count, which ended the process (issue #45). They are errors of str.repeat.
func TestStrRepeatCount(t *testing.T) {
	// 0 is the smallest count that is not an error.
	btesting.RunSubO(t, "zero", `print(str.repeat("ab", 0) == "")`, `true`)
	btesting.RunSubO(t, "normal", `print(str.repeat("ab", 3))`, `ababab`)

	// An empty string stays empty, however large the count.
	btesting.RunSubO(t, "empty_string", `
		print(str.repeat("", 9223372036854775807) == "")
	`, `true`)

	runErr := func(t *testing.T, src string) error {
		t.Helper()
		m := vm.NewVM(btesting.CompileSource(t, src))
		libio.SetStdout(m, io.Discard)
		return m.Run(nil)
	}

	// The errors have no sentinel: they are checked by their text. They are
	// runtime errors, so a try does not catch them: the program ends with them.
	t.Run("negative", func(t *testing.T) {
		err := runErr(t, `
			try {
				str.repeat("ab", -1)
			} catch e {
				print("caught")
			}
		`)
		require.ErrorContains(t, err, "str.repeat: count cannot be negative: -1")
	})

	t.Run("overflow", func(t *testing.T) {
		err := runErr(t, `
			try {
				str.repeat("ab", 9223372036854775807)
			} catch e {
				print("caught")
			}
		`)
		require.ErrorContains(t, err,
			"str.repeat: count 9223372036854775807 is too large for a string of 2 bytes")
	})
}
