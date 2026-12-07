package parser_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestStatementOfExprThatFailedToParse checks the statements that look at the
// shape of their expression: `defer` wants a call, and `++` and `--` want
// something that can be assigned to. The expression may have failed to parse,
// as an exec expression does when it expands an argument next to another part
// of it. The parser has then reported why, and that is the only error to
// report: the statement must not crash on the expression, which is nil, nor
// complain that it is not a call or not assignable.
func TestStatementOfExprThatFailedToParse(t *testing.T) {
	const expandErr = "cannot expand complex argument"

	tests := []struct {
		name string
		text string
		want []string // The diagnostics, the first of which is also the error.
	}{
		{"defer", "defer e`ls {x...}y`", []string{"x.b3:1:18: " + expandErr}},
		{"increment", "e`ls {x...}y`++", []string{"x.b3:1:12: " + expandErr}},
		{"decrement", "e`ls {x...}y`--", []string{"x.b3:1:12: " + expandErr}},
		{
			// Only the failed expression is spared a second error: the statements
			// after it are checked as usual.
			"later errors are reported",
			"defer e`ls {x...}y`;\ndefer 1",
			[]string{
				"x.b3:1:18: " + expandErr,
				"x.b3:2:7: Deferred expression must be a function call",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			unit, diags, err := parseOrdinary(test.text)
			require.Nil(t, unit)
			require.EqualError(t, err, test.want[0])
			require.Equal(t, test.want, diags)
		})
	}
}
