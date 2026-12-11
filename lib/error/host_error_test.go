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
	hostType := vm.NewErrorType("host failure", nil)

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
			print(e.type == host.T, e.message, e.data)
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
	require.True(t, rerr.Recoverable)
	require.NotEmpty(t, rerr.Stack)
}

// A builtin returns an error of a library type around a Go error with
// vm.WrapError: the program catches it by that type, and its message is the text of
// the Go error, without the description of the type.
func TestBuiltinReturnsWrappedError(t *testing.T) {
	host := export.Exports{
		{N: "fail", T: export.Func, F: func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			return nil, vm.WrapError(core.IOErrorType, errors.New("disk full"), nil)
		}},
	}

	out, err := runWithHost(t, `
		try {
			host.fail()
		} catch e of error.IO {
			print(e.type == error.IO, e.message)
		}
	`, host)
	require.NoError(t, err)
	require.Equal(t, "true disk full", out)
}
