package co_test

import (
	"testing"
	"testing/synctest"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// runErr runs the program src and returns the error it ends with.
func runErr(t *testing.T, src string) error {
	t.Helper()
	m := vm.NewVM(btesting.CompileSource(t, src))
	return m.Run(nil)
}

func TestStart(t *testing.T) {
	// The new coroutine runs at once, and the starter goes on when it ends.
	btesting.RunSubO(t, "runs_function", `
		import "co"
		co.start(func() { print("child") })
		print("main")
	`, `
child
main
`)

	// A coroutine that blocks leaves the starter to go on, and the program ends
	// when the coroutine has ended. The bubble makes sleep take no real time.
	t.Run("blocked_coroutine", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			btesting.RunO(t, `
				import "co"
				func child() {
					print("child begins")
					sleep(1)
					print("child ends")
				}
				co.start(child)
				print("main")
			`, `
child begins
main
child ends
`)
		})
	})

	// Only a function can be started: nil and a value that is not callable are
	// rejected as invalid arguments.
	btesting.RunSubErr(t, "nil", `
		import "co"
		co.start(nil)
	`, stub.ErrInvalidArg)

	btesting.RunSubErr(t, "not_callable", `
		import "co"
		co.start(1)
	`, stub.ErrInvalidArg)

	// A native function is callable, so it is not rejected as an argument. It is
	// VM.StartCoroutine that refuses it.
	t.Run("native_function", func(t *testing.T) {
		err := runErr(t, `
			import "co"
			co.start(print)
		`)
		require.ErrorContains(t, err, "cannot start coroutine with Func")
		require.NotErrorIs(t, err, stub.ErrInvalidArg)
	})
}
