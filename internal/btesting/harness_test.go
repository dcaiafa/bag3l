package btesting_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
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
