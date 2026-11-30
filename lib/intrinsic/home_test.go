package intrinsic_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// $home takes no arguments. The compiler never passes one, so the test passes
// one through Exports.
func TestHomeRejectsArguments(t *testing.T) {
	_, err := call(t, "home", vm.NewString("~"))
	require.ErrorIs(t, err, stub.ErrTooManyArgs)
}
