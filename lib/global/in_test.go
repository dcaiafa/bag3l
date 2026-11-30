package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

func TestIn(t *testing.T) {
	btesting.RunSubO(t, "found", `
		print(in(2, 1, 2, 3), in("a", "b", "a"), in(1, 1))
	`, `true true true`)

	btesting.RunSubO(t, "not_found", `
		print(in(5, 1, 2, 3), in("a", "b"), in(1, 2))
	`, `false false false`)

	btesting.RunSubO(t, "nil", `
		print(in(nil, 1, nil), in(nil, 1), in(1, nil))
	`, `true false false`)

	// The declaration requires one argument, and in0 a second one.
	btesting.RunSubErr(t, "no_args", `in()`, stub.ErrInsufficientArgs)
	btesting.RunSubErr(t, "one_arg", `in(1)`, stub.ErrInsufficientArgs)
}
