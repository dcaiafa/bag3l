package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestRegex(t *testing.T) {
	btesting.RunSubO(t, "match", `
		print("xaabx" | str.match_first(regex("a+b")))
	`, `[aab]`)

	btesting.RunSubO(t, "empty_pattern", `
		print(type(regex("")))
	`, `Regex`)

	// A pattern that does not compile is an error of regex itself: it says
	// that the pattern is invalid and why. A pattern is written in the program,
	// so the error is a fault, which a try does not catch.
	btesting.RunSubFault(t, "invalid_pattern", `
		try {
			regex("(")
		} catch e {
			print(e.message)
		}
	`, "regex: invalid pattern: error parsing regexp: missing closing ): `(`")

	// The reason comes from the pattern, not from a fixed text.
	btesting.RunSubFault(t, "invalid_nested_repetition", `
		try {
			regex("a**")
		} catch e {
			print(e.message)
		}
	`, "regex: invalid pattern: error parsing regexp: invalid nested repetition operator: `**`")
}
