package str_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

// A line longer than max_line_size is an error.Parse, with the message of the
// scanner.
func TestStrLinesTooLong(t *testing.T) {
	btesting.RunSubO(t, "too_long", `
		try {
			for line in "aaaaaaaaaaaaaaaa" | str.lines({max_line_size: 4}) {
				print(line)
			}
		} catch e of error.Parse {
			print(e.message)
		}
	`, `bufio.Scanner: token too long`)
}
