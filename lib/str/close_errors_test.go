package str_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

// closeErrorsPrelude declares CloseErr and gen(a, b), a generator that yields a
// and b and throws CloseErr from a defer when it is closed: early, when a
// native stops reading, or at its end.
const closeErrorsPrelude = `
	var CloseErr = error.new("close failed")

	func gen(a, b) {
		defer func() {
			throw CloseErr("from defer")
		}()
		yield a
		yield b
	}
`

// A native that closes an iterator or a reader returns the error of the close
// when nothing else failed, and the program catches it by its type.
func TestCloseErrors(t *testing.T) {
	tests := []struct {
		name string
		call string // Reads from gen and fails with CloseErr.
	}{
		// The generator is read to its end.
		{name: "join", call: `str.join(gen(1, 2), ",")`},

		// The iterator closes its input when it is closed early, and the stream
		// closes the generator.
		{name: "lines", call: `first(str.lines(stream(gen("a", "b"))))`},
	}

	for _, tt := range tests {
		btesting.RunSubO(t, tt.name, closeErrorsPrelude+`
			try {
				`+tt.call+`
				print("no error")
			} catch e of CloseErr {
				print(e.message)
			}
		`, "close failed: from defer")
	}
}

// lines closes a file that it reads to its end once. The VM closes the iterator
// when it ends, and a second close of a file fails.
func TestLinesFileToEnd(t *testing.T) {
	btesting.RunSubO(t, "file", `
		var f = file.create_temp()
		defer file.remove(f)
		"a\nb\n" | f
		close(f)
		var n = 0
		for line in str.lines(file.open(file.name(f))) {
			n += 1
		}
		print(n)
	`, `2`)
}
