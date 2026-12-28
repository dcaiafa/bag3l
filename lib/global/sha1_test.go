package global_test

import (
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestSha1(t *testing.T) {
	btesting.RunSubO(t, "string", `
		print(hex.encode(sha1("abc")))
	`, `a9993e364706816aba3e25717850c26c9cd0d89d`)

	btesting.RunSubO(t, "reader", `
		print(hex.encode(sha1(buf.Buffer("abc"))))
	`, `a9993e364706816aba3e25717850c26c9cd0d89d`)

	// nil is an empty reader, as it is for every function that reads.
	btesting.RunSubO(t, "nil", `
		print(hex.encode(sha1(nil)))
	`, `da39a3ee5e6b4b0d3255bfef95601890afd80709`)

	btesting.RunSubO(t, "empty_string", `
		print(hex.encode(sha1("")))
	`, `da39a3ee5e6b4b0d3255bfef95601890afd80709`)

	// The error of the reader is returned as it is, and a try catches it:
	// reading a directory fails.
	btesting.RunSubO(t, "read_error", fmt.Sprintf(`
		var f = file.open(%q)
		try {
			sha1(f)
		} catch {
			print("caught")
		}
		close(f)
	`, t.TempDir()), `caught`)
}
