package csv_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

// decode closes a file that it reads to its end once. The VM closes the
// iterator when it ends, and a second close of a file fails.
func TestCsvDecodeFileToEnd(t *testing.T) {
	btesting.RunSubO(t, "file", `
		var f = file.create_temp()
		defer file.remove(f)
		"a,b\n1,2\n" | f
		close(f)
		for row in csv.decode(file.open(file.name(f))) {
			print(row)
		}
	`, `
[a b]
[1 2]
`)
}
