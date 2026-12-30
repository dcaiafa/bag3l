package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func TestClose(t *testing.T) {
	btesting.RunSubO(t, "close_iterator", `
		var it = range(4)
		var v, ok = next(it)
		print(v)
		close(it)
		print(f"iter_closed={harness.is_iter_closed(it)}")
`, `
0
iter_closed=true
`)

	btesting.RunSubErr(t, "use_closed_iterator", `
		var it = range(4)
		close(it)
		next(it)
`, vm.ErrIteratorClosed)

	btesting.RunSubO(t, "close_file", `
		var f = file.create_temp()
		defer file.remove(f)
		close(f)
`, `
`)

	// The standard output of a test has nothing to close.
	btesting.RunSubO(t, "close_writer_with_nothing_to_close", `
		var w = io.out()
		close(w)
		close(w)
		print("done")
`, `done`)

	btesting.RunSubFault(t, "not_closeable", `close(1)`,
		"arg #1 Int is not closeable")

	btesting.RunSubO(t, "close_already_closed", `
		var f = file.create_temp()
		defer file.remove(f)
		close(f)
		close(f)
`, `
`)
}
