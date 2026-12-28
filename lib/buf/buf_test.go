package buf_test

import (
	"io"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestBuf(t *testing.T) {
	btesting.RunSubO(t, "write_call", `
		var b = buf.Buffer()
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
		var s = buf.read(buf.Buffer("hello world"))
		print(f"[{s}]")
	`, `[hello world]`)

	btesting.RunSubO(t, "count", `
		var b = buf.Buffer("hello world")
		var first = buf.read(b, 5)
		var rest = buf.read(b)
		print(f"[{first}][{rest}]")
	`, `[hello][ world]`)

	btesting.RunSubO(t, "nil_reader", `
		var s = buf.read(nil)
		print(f"[{s}]")
	`, `[]`)

	btesting.RunSubO(t, "empty_buffer", `
		var s = buf.read(buf.Buffer())
		print(f"[{s}]")
	`, `[]`)

	// A count with the reader already at EOF is an error (core.ReadString).
	btesting.RunSubErr(t, "count_at_eof", `
		buf.read(buf.Buffer(), 3)
	`, io.EOF)
}

func TestReadByte(t *testing.T) {
	btesting.RunSubO(t, "bytes", `
		var b = buf.Buffer("AB")
		print(buf.read_byte(b))
		print(buf.read_byte(b))
		print(buf.read_byte(b))
	`, `
65
66
<nil>
	`)

	btesting.RunSubO(t, "empty_buffer", `
		print(buf.read_byte(buf.Buffer()))
	`, `<nil>`)
}

func TestReadRune(t *testing.T) {
	btesting.RunSubO(t, "runes", `
		var b = buf.Buffer("aé")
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
		var r, n = buf.read_rune(buf.Buffer())
		print(r, n)
	`, `<nil> <nil>`)
}

func TestReadFrom(t *testing.T) {
	// Fix: the legacy function demanded exactly one argument and then read
	// the second, so every call failed.
	btesting.RunSubO(t, "reader", `
		var b = buf.Buffer("a")
		buf.read_from(b, buf.Buffer("bc"))
		print(b)
	`, `abc`)

	btesting.RunSubO(t, "nil_reader", `
		var b = buf.Buffer("a")
		buf.read_from(b, nil)
		print(b)
	`, `a`)

	// Fix: read_from left the reader open. read and calling a buffer as a writer
	// close it. Here take ends the reader after one byte, before its source, a
	// generator, does: the generator is closed only if the reader is.
	btesting.RunSubO(t, "closes_reader", `
		func gen() {
			defer print("source closed")
			yield "a"
			yield "b"
		}

		var b = buf.Buffer()
		buf.read_from(b, take(stream(gen()), 1))
		print("after read_from:", b)
	`, `
source closed
after read_from: a
	`)

	// The reader is closed also when reading it fails: reading a file that was
	// opened for writing only does.
	btesting.RunSubO(t, "closes_reader_on_error", `
		var tmp = file.create_temp()
		defer file.remove(tmp)

		var f = file.open(file.name(tmp), {write: true})
		try {
			buf.read_from(buf.Buffer(), f)
			print("read ok")
		} catch e {
			print("read failed")
		}
		try {
			file.stat(f)
			print("file open")
		} catch e {
			print("file closed")
		}
	`, `
read failed
file closed
	`)
}

func TestLen(t *testing.T) {
	btesting.RunSubO(t, "len", `
		var b = buf.Buffer("hello")
		print(buf.len(b))
		buf.read_byte(b)
		print(buf.len(b))
		print(buf.len(buf.Buffer()))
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
		var b = buf.Buffer("hello")
		print(buf.cap(b) >= buf.len(b))
		print(buf.cap(buf.Buffer()))
	`, `
true
0
	`)
}

func TestUnreadByte(t *testing.T) {
	btesting.RunSubO(t, "after_read", `
		var b = buf.Buffer("AB")
		buf.read_byte(b)
		buf.unread_byte(b)
		print(buf.read_byte(b))
	`, `65`)

	btesting.RunSubErr(t, "without_read", `
		buf.unread_byte(buf.Buffer())
	`, nil)
}

func TestBuffer(t *testing.T) {
	btesting.RunSubO(t, "empty", `
		var b = buf.Buffer()
		print(type(b) == buf.Buffer, len(b))
	`, `true 0`)

	btesting.RunSubO(t, "init", `
		var b = buf.Buffer("hello")
		b(" world")
		print(len(b), b)
	`, `11 hello world`)

	btesting.RunSubFault(t, "fault_int", `
		try {
			buf.Buffer(1)
		} catch {
			print("caught")
		}
	`, "invalid argument at index 0")

	btesting.RunSubFault(t, "fault_nil", `
		buf.Buffer(nil)
	`, "invalid argument at index 0")

	btesting.RunSubFault(t, "fault_two_args", `
		buf.Buffer("a", "b")
	`, "too many arguments")
}
