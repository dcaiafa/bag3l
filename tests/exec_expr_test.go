package tests

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestExecExprExpandError checks the error of an exec expression that expands
// an argument next to another part of it. The Rewrite pass reports it, wherever
// the expression is: the statements that look at the shape of their
// expression get an ExecExpr, never a nil expression in its place.
func TestExecExprExpandError(t *testing.T) {
	const expandErr = "cannot expand complex argument"

	tests := []struct {
		name string
		prog string
		want string
	}{
		{"statement", "e`ls {x...}y`", "main.b3:4:12: " + expandErr},
		{"defer", "defer e`ls {x...}y`", "main.b3:4:18: " + expandErr},
		{"pipe", "nil | e`ls {x...}y` | read", "main.b3:4:18: " + expandErr},
		{"short lambda", "var f = &x -> e`ls {x...}y`", "main.b3:4:26: " + expandErr},
		{"after the expanded part", "e`ls y{x...}`", "main.b3:4:7: " + expandErr},
		{
			// The first error in an expression is the one reported.
			"first error",
			"e`ls {x...}y {z}{w...}`",
			"main.b3:4:12: " + expandErr,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile("var x = [1]\nvar z = 1\nvar w = [2]\n" + test.prog)
			require.EqualError(t, err, test.want)
		})
	}
}

// TestExecExprIsNotAnLvalue checks that `++` and `--` of an exec expression,
// valid or not, report that it cannot be assigned to.
func TestExecExprIsNotAnLvalue(t *testing.T) {
	for _, prog := range []string{
		"e`ls`++",
		"e`ls`--",
		"e`ls {x...}y`++",
	} {
		t.Run(prog, func(t *testing.T) {
			_, err := compile(prog)
			require.EqualError(t, err, "main.b3:1:1: Expression is not lvalue")
		})
	}
}

// TestExecExprIsACall checks that an exec expression is accepted where a call
// is required: deferred, and as a statement of its own.
func TestExecExprIsACall(t *testing.T) {
	for _, prog := range []string{
		"defer e`ls {x...}`",
		"e`ls {x...}`",
		"func f() { defer e`ls` }",
	} {
		t.Run(prog, func(t *testing.T) {
			_, err := compile("var x = [1]\n" + prog)
			require.NoError(t, err)
		})
	}
}
