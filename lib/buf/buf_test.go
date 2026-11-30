package buf_test

import (
	"io"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestBuf(t *testing.T) {
	btesting.RunSubO(t, "write_call", `
		var b = buf.new()
		["hello", "world"] | stream | b()
		print(b)
	`, `
hello
world
	`)
}

func TestNew(t *testing.T) {
	btesting.RunSubO(t, "empty", `
		print(buf.len(buf.new()))
	`, `0`)

	btesting.RunSubO(t, "init", `
		var b = buf.new("hello")
		print(buf.len(b), b)
	`, `5 hello`)
}

func TestRead(t *testing.T) {
	btesting.RunSubO(t, "all", `
		var s = buf.read(buf.new("hello world"))
		print(f"[{s}]")
	`, `[hello world]`)

	btesting.RunSubO(t, "count", `
		var b = buf.new("hello world")
		var first = buf.read(b, 5)
		var rest = buf.read(b)
		print(f"[{first}][{rest}]")
	`, `[hello][ world]`)

	btesting.RunSubO(t, "nil_reader", `
		var s = buf.read(nil)
		print(f"[{s}]")
	`, `[]`)

	btesting.RunSubO(t, "empty_buffer", `
		var s = buf.read(buf.new())
		print(f"[{s}]")
	`, `[]`)

	// A count with the reader already at EOF is an error (core.ReadString).
	btesting.RunSubErr(t, "count_at_eof", `
		buf.read(buf.new(), 3)
	`, io.EOF)
}

func TestReadByte(t *testing.T) {
	btesting.RunSubO(t, "bytes", `
		var b = buf.new("AB")
		print(buf.read_byte(b))
		print(buf.read_byte(b))
		print(buf.read_byte(b))
	`, `
65
66
<nil>
	`)

	btesting.RunSubO(t, "empty_buffer", `
		print(buf.read_byte(buf.new()))
	`, `<nil>`)
}

func TestReadRune(t *testing.T) {
	btesting.RunSubO(t, "runes", `
		var b = buf.new("aé")
		var r1, n1 = buf.read_rune(b)
		var r2, n2 = buf.read_rune(b)
		print(r1, n1)
		print(r2, n2)
	`, `
97 1
233 2
	`)

	// Fix: at EOF the legacy function returned one nil, which the VM rejects
	// for a call that needs two values.
	btesting.RunSubO(t, "eof_two_nils", `
		var r, n = buf.read_rune(buf.new())
		print(r, n)
	`, `<nil> <nil>`)
}

func TestReadFrom(t *testing.T) {
	// Fix: the legacy function demanded exactly one argument and then read
	// the second, so every call failed.
	btesting.RunSubO(t, "reader", `
		var b = buf.new("a")
		buf.read_from(b, buf.new("bc"))
		print(b)
	`, `abc`)

	btesting.RunSubO(t, "nil_reader", `
		var b = buf.new("a")
		buf.read_from(b, nil)
		print(b)
	`, `a`)
}

func TestLen(t *testing.T) {
	btesting.RunSubO(t, "len", `
		var b = buf.new("hello")
		print(buf.len(b))
		buf.read_byte(b)
		print(buf.len(b))
		print(buf.len(buf.new()))
	`, `
5
4
0
	`)
}

func TestCap(t *testing.T) {
	// The capacity of a buffer with data is up to Go, so only its relation to
	// the length is checked.
	btesting.RunSubO(t, "cap", `
		var b = buf.new("hello")
		print(buf.cap(b) >= buf.len(b))
		print(buf.cap(buf.new()))
	`, `
true
0
	`)
}

func TestUnreadByte(t *testing.T) {
	btesting.RunSubO(t, "after_read", `
		var b = buf.new("AB")
		buf.read_byte(b)
		buf.unread_byte(b)
		print(buf.read_byte(b))
	`, `65`)

	btesting.RunSubErr(t, "without_read", `
		buf.unread_byte(buf.new())
	`, nil)
}
