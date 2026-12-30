package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

func TestArgs(t *testing.T) {
	btesting.RunSubO(t, "more_and_fewer_than_the_parameters", `
		func f(a, b) {
			return args()
		}
		print(f(), f(1), f(1, nil, 3))
	`, `[] [1] [1 <nil> 3]`)

	btesting.RunSubO(t, "top_level", `print(args())`, `[]`)

	btesting.RunSubO(t, "new_list", `
		func f(a) {
			args()[0] = "changed"
			return a
		}
		print(f(1))
	`, `1`)

	// A parameter that a closure captures does not live in the frame.
	btesting.RunSubO(t, "captured_parameter", `
		func f(a, b) {
			var get = &-> [a, b]
			var before = args()
			a = "changed"
			print(before, args(), get())
			print(before[0] is Int, before[0] == 5, before[1] is Nil)
		}
		f(5, nil, "extra")
	`, `
[5 <nil> extra] [changed <nil> extra] [changed <nil>]
true true true`)

	btesting.RunSubErr(t, "argument", `args(1)`, stub.ErrTooManyArgs)
}
