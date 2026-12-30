package global_test

import (
	"io"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestRead(t *testing.T) {
	btesting.RunSubO(t, "all", `
		var s = read(buf.Buffer("hello world"))
		print(f"[{s}]")
	`, `[hello world]`)

	// A count reads that many bytes and leaves the rest.
	btesting.RunSubO(t, "count", `
		var b = buf.Buffer("hello world")
		var first = read(b, 5)
		var rest = read(b)
		print(f"[{first}][{rest}]")
	`, `[hello][ world]`)

	// A string is readable, as it is for every function that reads.
	btesting.RunSubO(t, "string", `
		var s = read("abc")
		print(f"[{s}]")
	`, `[abc]`)

	// nil is an empty reader.
	btesting.RunSubO(t, "nil", `
		var s = read(nil)
		print(f"[{s}]")
	`, `[]`)

	btesting.RunSubO(t, "empty", `
		var s1 = read("")
		var s2 = read(buf.Buffer())
		print(f"[{s1}][{s2}]")
	`, `[][]`)

	// A count with the reader already at EOF is an error (core.ReadString).
	btesting.RunSubErr(t, "count_at_eof", `
		read(buf.Buffer(), 3)
	`, io.EOF)
}
