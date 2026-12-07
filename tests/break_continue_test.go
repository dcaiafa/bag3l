package tests

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestBreakContinueOutsideLoop checks that a break or a continue with no loop to
// leave is an error that names the statement that is misplaced.
func TestBreakContinueOutsideLoop(t *testing.T) {
	for _, test := range []struct {
		name string
		prog string
		want string
	}{
		{
			"break",
			"break",
			"main.b3:1:1: 'break' can only be used from inside a 'while' or 'for' loop",
		},
		{
			"continue",
			"continue",
			"main.b3:1:1: 'continue' can only be used from inside a 'while' or 'for' loop",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.EqualError(t, err, test.want)
		})
	}
}
