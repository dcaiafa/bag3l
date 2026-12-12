package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestStream(t *testing.T) {
	// Each value of the list is a line, whatever its type.
	btesting.RunSubO(t, "list", `
		var s = read(stream(["a", 1, 2.5]))
		print(f"[{s}]")
	`, `
[a
1
2.5
]
`)

	// An iterator is read until its end, and is closed after that.
	btesting.RunSubO(t, "iterator", `
		var it = range(3)
		var s = read(stream(it))
		print(f"[{s}]")
		print(f"closed={harness.is_iter_closed(it)}")
	`, `
[0
1
2
]
closed=true
`)

	// nil is an empty iterator, so the reader is empty.
	btesting.RunSubO(t, "nil", `
		var s = read(stream(nil))
		print(f"[{s}]")
	`, `[]`)

	// A nil element is a line like print shows it.
	btesting.RunSubO(t, "nil element", `
		var s = read(stream([nil]))
		print(f"[{s}]")
	`, `
[<nil>
]
`)

	btesting.RunSubO(t, "nil among values", `
		var s = read(stream(["a", nil, 1]))
		print(f"[{s}]")
	`, `
[a
<nil>
1
]
`)

	btesting.RunSubO(t, "empty", `
		var s1 = read(stream([]))
		var s2 = read(stream(range(0)))
		print(f"[{s1}][{s2}]")
	`, `[][]`)
}
