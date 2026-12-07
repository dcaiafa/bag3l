package global_test

import (
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestSkip(t *testing.T) {
	btesting.RunSubO(t, "list", `
		[1, 2, 3, 4] | skip(2) | print_iter
	`, `
3
4
`)

	btesting.RunSubO(t, "iterator", `
		var it = [1, 2, 3, 4] | iterate
		it | skip(2) | print_iter
	`, `
3
4
`)

	btesting.RunSubO(t, "reader", `
		buf.new("abcdef") | skip(2) | read | print
	`, `cdef`)

	// A string is not iterable: skip takes it as a reader.
	btesting.RunSubO(t, "string", `
		"abcdef" | skip(2) | read | print
	`, `cdef`)

	// nil is an empty iterator, as it is for every function that iterates.
	btesting.RunSubO(t, "nil", `
		print(nil | skip(2) | list.into)
	`, `[]`)

	btesting.RunSubO(t, "empty", `
		print([] | skip(2) | list.into)
		print(len(buf.new("") | skip(2) | read))
		print(len("" | skip(2) | read))
	`, `
[]
0
0
`)

	// Closing the result closes the source.
	btesting.RunSubO(t, "close", `
		var it = [1, 2, 3, 4] | iterate
		it | skip(1) | take(1) | print_iter
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `
2
iter_closed=true
`)

	// The error of the reader is returned as it is, and a try catches it:
	// reading a directory fails.
	btesting.RunSubO(t, "read_error", fmt.Sprintf(`
		var f = file.open(%q)
		try {
			skip(f, 1)
		} catch {
			print("caught")
		}
		close(f)
	`, t.TempDir()), `caught`)
}
