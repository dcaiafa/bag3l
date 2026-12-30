package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestDiscard(t *testing.T) {
	btesting.RunSubO(t, "discard_iter", `
    range(10) | discard
    print("done")
  `, `done`)

	btesting.RunSubO(t, "discard_reader", `
    range(10) | map(Str) | stream | discard
    print("done")
  `, `done`)

	btesting.RunSubO(t, "discard_str", `
    discard("abc")
    print("done")
  `, `done`)

	btesting.RunSubFault(t, "discard_invalid_arg", `discard(123)`,
		"arg #1 Int is not Reader or Iter")
}
