package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestRegex(t *testing.T) {
	btesting.RunSubO(t, "match", `
		print("xaabx" | str.match(regex("a+b")))
	`, `[aab]`)

	btesting.RunSubO(t, "empty_pattern", `
		print(type(regex("")))
	`, `Regex`)

	// A pattern that does not compile is an error of regex itself: it keeps
	// its text, and a try catches it.
	btesting.RunSubO(t, "invalid_pattern", `
		try {
			regex("(")
		} catch e {
			print(e.message)
		}
	`, `invalid usage. Expected regex(string)`)
}
