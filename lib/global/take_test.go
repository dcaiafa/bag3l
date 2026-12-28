package global_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestTake(t *testing.T) {
	btesting.RunSubO(t, "list", `
		[1, 2, 3, 4] | take(2) | print_iter
	`, `
1
2
`)

	btesting.RunSubO(t, "iterator", `
		var it = [1, 2, 3, 4] | iterate
		it | take(2) | print_iter
	`, `
1
2
`)

	btesting.RunSubO(t, "reader", `
		buf.new("abcdef") | take(2) | read | print
	`, `ab`)

	// What take makes of a reader is a plain reader, whatever the type of the one
	// that it takes from.
	btesting.RunSubO(t, "reader_type", fmt.Sprintf(`
		import "file"

		var f = file.create(%q)
		print(type(f), type(take(f, 10)))
		close(f)
	`, filepath.Join(t.TempDir(), "f.txt")), `file.File Reader`)

	// A string is not iterable: take takes it as a reader.
	btesting.RunSubO(t, "string", `
		"abcdef" | take(2) | read | print
	`, `ab`)

	// nil is an empty iterator, as it is for every function that iterates.
	btesting.RunSubO(t, "nil", `
		print(nil | take(2) | list.into)
	`, `[]`)

	btesting.RunSubO(t, "empty", `
		print([] | take(2) | list.into)
		print(len(buf.new("") | take(2) | read))
		print(len("" | take(2) | read))
	`, `
[]
0
0
`)

	// A count of 0 or less takes nothing, in both forms, as skip(x, -1) skips
	// nothing in both (issue #53: a negative count used to take everything
	// from an iterator).
	btesting.RunSubO(t, "zero", `
		print([1, 2, 3] | take(0) | list.into)
		print(len(buf.new("abc") | take(0) | read))
	`, `
[]
0
`)

	btesting.RunSubO(t, "negative", `
		print([1, 2, 3] | take(-1) | list.into)
		print(len(buf.new("abc") | take(-1) | read))
	`, `
[]
0
`)

	// The source is closed once take has given what it was asked for.
	btesting.RunSubO(t, "close", `
		var it = [1, 2, 3, 4] | iterate
		it | take(2) | print_iter
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `
1
2
iter_closed=true
`)

	// The source is closed also when take was asked for nothing.
	btesting.RunSubO(t, "close_negative", `
		var it = [1, 2, 3, 4] | iterate
		it | take(-1) | print_iter
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `iter_closed=true`)
}
