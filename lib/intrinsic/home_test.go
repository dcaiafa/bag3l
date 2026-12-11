package intrinsic_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	"github.com/stretchr/testify/require"
)

// $home takes no arguments. The compiler never passes one, so the test passes
// one through Exports.
func TestHomeRejectsArguments(t *testing.T) {
	_, err := call(t, "home", vm.NewString("~"))
	require.ErrorIs(t, err, stub.ErrTooManyArgs)
}

// $home fails with an error.IO when the home directory is not known, and the message is
// the one of the Go error.
func TestHomeFailsWithAnIOError(t *testing.T) {
	t.Setenv("HOME", "")
	_, err := call(t, "home")

	var rerr *vm.RuntimeError
	require.ErrorAs(t, err, &rerr)
	require.Same(t, core.IOErrorType, rerr.ErrType())
	require.Equal(t, "$HOME is not defined", rerr.Message())
}
