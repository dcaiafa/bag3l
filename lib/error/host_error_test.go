package error_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	"github.com/dcaiafa/bag3l/lib/core"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// runWithHost compiles and runs src with the package "host" registered, which
// exports host. It returns what the program printed, and the error that Run
// returned.
func runWithHost(t *testing.T, src string, host export.Exports) (string, error) {
	t.Helper()

	c := compiler.New()
	lib.RegisterAll(c)
	c.RegisterBuiltins("host", host)
	files := fs.NewMem()
	files.Put("main.b3", []byte(src))
	c.SetFS(files)

	prog, err := c.Compile("main.b3")
	require.NoError(t, err)

	out := &strings.Builder{}
	m := vm.NewVM(prog)
	libio.SetStdout(m, out)
	err = m.Run(nil)
	return strings.TrimSpace(out.String()), err
}

// A builtin returns an error of a type of its own by returning vm.NewError: the VM
// raises that error as it is, found with errors.As, and not another around it.
func TestBuiltinReturnsTypedError(t *testing.T) {
	hostType := vm.NewErrorType("", "host failure", nil)

	// raised is the error that the last call of host.raise returned.
	var raised *vm.RuntimeError
	host := export.Exports{
		{N: "T", T: export.Value, V: hostType},
		{N: "raise", T: export.Func, F: func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			raised = vm.NewError(hostType, "disk full", vm.NewInt(7))
			return nil, raised
		}},
	}

	// The program catches it, and sees its type, message and data.
	out, err := runWithHost(t, `
		try {
			host.raise()
		} catch e {
			print(type_of(e) == host.T, e.message, e.data)
		}
	`, host)
	require.NoError(t, err)
	require.Equal(t, "true host failure: disk full 7", out)

	// Nobody catches it: Run returns the very error that the builtin built, which
	// now has the stack of where it was raised.
	_, err = runWithHost(t, `host.raise()`, host)
	require.Error(t, err)
	var rerr *vm.RuntimeError
	require.ErrorAs(t, err, &rerr)
	require.Same(t, raised, rerr)
	require.Same(t, hostType, rerr.ErrType())
	require.Equal(t, vm.NewInt(7), rerr.Data())
	require.True(t, rerr.Recoverable())
	require.NotEmpty(t, rerr.Stack)
}

// A builtin returns an error of a library type around a Go error with
// vm.WrapError: the program catches it by that type, and its message is the text of
// the Go error, without the description of the type. When nobody catches it, Go
// sees through it: errors.Is finds the Go error that it wraps in what Run returns.
func TestBuiltinReturnsWrappedError(t *testing.T) {
	errDisk := errors.New("disk full")
	host := export.Exports{
		{N: "fail", T: export.Func, F: func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			return nil, vm.WrapError(core.IOErrorType, errDisk, nil)
		}},
	}

	out, err := runWithHost(t, `
		try {
			host.fail()
		} catch e is error.IO {
			print(type_of(e) == error.IO, e.message)
		}
	`, host)
	require.NoError(t, err)
	require.Equal(t, "true disk full", out)

	_, err = runWithHost(t, `host.fail()`, host)
	require.ErrorIs(t, err, errDisk)
	var rerr *vm.RuntimeError
	require.ErrorAs(t, err, &rerr)
	require.Same(t, core.IOErrorType, rerr.ErrType())
}

// A builtin that returns a plain error raises a fault, whatever the error is: no
// clause catches it, catch-all and the root type included. Run returns it with its
// text, and errors.Is still finds the Go error. A builtin that wants its error
// caught returns one with a type (vm.NewError, vm.WrapError).
func TestBuiltinReturnsPlainError(t *testing.T) {
	errDisk := errors.New("disk full")
	host := export.Exports{
		{N: "fail", T: export.Func, F: func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			return nil, errDisk
		}},
	}

	for _, clause := range []string{"catch e", "catch e is error.Error", "catch e is error.IO"} {
		t.Run(clause, func(t *testing.T) {
			out, err := runWithHost(t, `
				try {
					host.fail()
				} `+clause+` {
					print("caught")
				}
			`, host)
			require.Empty(t, out, "the program does not catch it")
			require.ErrorIs(t, err, errDisk)
			var rerr *vm.RuntimeError
			require.ErrorAs(t, err, &rerr)
			require.False(t, rerr.Recoverable())
			require.Nil(t, rerr.ErrType())
			require.Equal(t, "disk full", rerr.Message())
			require.NotEmpty(t, rerr.Stack)
		})
	}
}
