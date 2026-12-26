package tests

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The word match is reserved (specs/match.md, section 7), which still leaves it
// valid as a key of a map literal. The word when stays a name (D3).
func TestMatchIsReserved(t *testing.T) {
	RunSubO(t, "key of a map literal", `print({match: 1}["match"])`, `1`)
	RunSubO(t, "when is not reserved", `var when = 2; print(when)`, `2`)

	errorTests := []struct {
		name string
		prog string
		err  string
	}{
		{"variable", `var match = 1`, "main.b3:1:5: unexpected MATCH"},
		{"after a dot", `var m = {}; print(m.match)`, "main.b3:1:21: unexpected MATCH"},
		{"parameter", `func f(match) { }`, "main.b3:1:8: unexpected MATCH"},
	}
	for _, test := range errorTests {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.ErrorContains(t, err, test.err)
		})
	}
}
