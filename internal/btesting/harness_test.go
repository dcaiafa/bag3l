package btesting_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/stretchr/testify/require"
)

func TestHarnessIsIterClosed(t *testing.T) {
	// harness.is_iter_closed(it) is false while the iterator is open and true once
	// it was closed. The call is made in an f-string, as the tests of lib do.
	btesting.RunO(t, `
		var it = [1, 2, 3] | iterate
		print(f"iter_closed={harness.is_iter_closed(it)}")
		close(it)
		print(f"iter_closed={harness.is_iter_closed(it)}")
`, `
iter_closed=false
iter_closed=true
`)
}

func TestRunFault(t *testing.T) {
	// A fault with the message passes the test. The defer shows that the frames
	// the fault leaves still run, and that their output is returned.
	out := btesting.RunFault(t, `
		defer print("deferred")
		try {
			var x = 1 / 0
		} catch e {
			print("caught")
		}
	`, "divide by zero")
	require.Equal(t, "deferred", out)

	// Anything else fails it: no error, an error that has a type (a try catches
	// it), a program that does not compile, and another message.
	for _, tc := range []struct{ name, prog, msg, want string }{
		{"no_error", `print(1)`, "divide by zero", "Fault expected but operation succeeded"},
		{"typed_error", `throw "boom"`, "boom", "an error with a type"},
		{"compile_error", `func (`, "divide by zero", "Fault expected, but received"},
		{"other_message", `var x = 1 / 0`, "boom", "Expected message"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := compileInGoroutine(func(tb testing.TB) {
				btesting.RunFault(tb, tc.prog, tc.msg)
			})
			require.True(t, rec.failed)
			require.Contains(t, rec.message, tc.want)
		})
	}
}
