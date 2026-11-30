package intrinsic_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// $close_iter closes the iterator of a for loop, and nothing else: a list is
// iterable, but it must not be turned into a new iterator, whose closing would
// silently do nothing. A program cannot call $close_iter, so its arguments are
// passed through Exports.
func TestCloseIterArguments(t *testing.T) {
	iter := vm.NewIterator(
		func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			return nil, nil
		},
		nil,
		1,
	)
	list := vm.NewListWithSlice([]vm.Value{vm.NewInt(1)})
	yes := vm.NewBool(true)

	tests := []struct {
		name string
		args []vm.Value
		err  error
	}{
		{"list", []vm.Value{list, yes}, stub.ErrInvalidArg},
		{"nil", []vm.Value{nil, yes}, stub.ErrInvalidArg},
		{"throw_on_error_not_a_bool", []vm.Value{iter, vm.NewInt(1)}, stub.ErrInvalidArg},
		{"no_args", nil, stub.ErrInsufficientArgs},
		{"one_arg", []vm.Value{iter}, stub.ErrInsufficientArgs},
		{"three_args", []vm.Value{iter, yes, yes}, stub.ErrTooManyArgs},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := call(t, "close_iter", tc.args...)
			require.ErrorIs(t, err, tc.err)
		})
	}
}
