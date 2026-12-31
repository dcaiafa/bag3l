package accum_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/accum"
	"github.com/stretchr/testify/require"
)

// productReducer is the reducer of section 1 of specs/accum.md.
const productReducer = `
	func product(acc) {
		var p = 1
		return accum.setup(acc, func(v) { p = p * v }, & -> p)
	}
`

func TestAccum(t *testing.T) {
	// A reducer written in bag3l, driven by hand.
	btesting.RunSubO(t, `product`, productReducer+`
		var acc = accum.Accum()
		product(acc)
		accum.add(acc, 2)
		accum.add(acc, 3)
		accum.add(acc, 4)
		print(accum.result(acc))
	`, `24`)

	// setup returns the accumulator it was given, and a result does not end
	// the accumulation: more values can be added and the result asked again.
	btesting.RunSubO(t, `result_then_add`, productReducer+`
		var acc = accum.Accum()
		print(product(acc) == acc)
		accum.add(acc, 2)
		accum.add(acc, 3)
		print(accum.result(acc))
		accum.add(acc, 4)
		print(accum.result(acc))
		print(accum.result(acc))
	`, `
true
6
24
24
`)

	// add passes nil to on_add, like any other value.
	btesting.RunSubO(t, `add_nil`, `
		var calls = 0
		var last = "none"
		var acc = accum.setup(accum.Accum(), func(v) {
			calls = calls + 1
			last = v
		}, & -> nil)
		accum.add(acc, nil)
		print(calls, last)
	`, `1 <nil>`)
}

func TestNotSetUp(t *testing.T) {
	// add and result on a blank accumulator, and a second setup, are mistakes
	// of the caller: faults, which a try does not catch.
	btesting.RunSubFault(t, `add`, `
		try {
			accum.add(accum.Accum(), 1)
		} catch e {
			print(e.message)
		}
	`, accum.ErrNotSetUp.Error())

	btesting.RunSubFault(t, `result`, `
		try {
			accum.result(accum.Accum())
		} catch e {
			print(e.message)
		}
	`, accum.ErrNotSetUp.Error())

	// The failed setup leaves the accumulator as the first one made it: the
	// defer, which runs as the fault leaves the program, reads its result.
	t.Run(`setup_twice`, func(t *testing.T) {
		out := btesting.RunFault(t, `
			var acc = accum.setup(accum.Accum(), func(v) { }, & -> "first")
			defer print(accum.result(acc))
			try {
				accum.setup(acc, func(v) { }, & -> "second")
			} catch e {
				print(e.message)
			}
		`, accum.ErrAlreadySetUp.Error())
		require.Equal(t, "first", out)
	})
}

func TestCallbackErrors(t *testing.T) {
	// An error that on_add or on_result throws reaches the caller of add or
	// result as it is: the clause that selects it by its type catches it, and
	// it still has its message and its data.
	btesting.RunSubO(t, `on_add`, `
		var Failed = error.new("failed")
		var acc = accum.setup(accum.Accum(), func(v) {
			throw Failed("on_add", v)
		}, & -> nil)
		try {
			accum.add(acc, 1)
		} catch e is Failed {
			print(e.message, e.data)
		}
	`, `failed: on_add 1`)

	btesting.RunSubO(t, `on_result`, `
		var Failed = error.new("failed")
		var acc = accum.setup(accum.Accum(), func(v) { }, func() {
			throw Failed("on_result", 7)
		})
		try {
			accum.result(acc)
		} catch e is Failed {
			print(e.message, e.data)
		}
	`, `failed: on_result 7`)
}

// Setup with a nil function is a bug of the Go caller. It panics, instead of
// leaving an accumulator that looks blank or that panics when it is first used.
func TestSetupNilFunction(t *testing.T) {
	add := func(m *vm.VM, v vm.Value) error { return nil }
	result := func(m *vm.VM) (vm.Value, error) { return nil, nil }

	require.Panics(t, func() { accum.New().Setup(nil, result) })
	require.Panics(t, func() { accum.New().Setup(add, nil) })
}

func TestAccumConstructor(t *testing.T) {
	// The accumulator is blank, so a reducer sets it up.
	btesting.RunSubO(t, "set_up_by_a_reducer", `
		var acc = accum.Accum()
		print(type_of(acc) == accum.Accum)
		sum(acc)
		accum.add(acc, 2)
		accum.add(acc, 3)
		print(accum.result(acc))
	`, `
true
5
`)

	btesting.RunSubFault(t, "not_set_up", `
		try {
			accum.add(accum.Accum(), 1)
		} catch {
			print("caught")
		}
	`, accum.ErrNotSetUp.Error())

	btesting.RunSubFault(t, "fault_arg", `
		accum.Accum(1)
	`, "too many arguments")
}
