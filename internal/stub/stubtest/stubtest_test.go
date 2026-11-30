package stubtest_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/stub/stubtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// call calls the generated wrapper exported as name, the way the VM calls a
// native function. The implementations in stubtest never use the VM, so none
// is given. To cover another generator feature: declare a function in
// stubtest.stubgen, implement it trivially in stubtest.go, and call it here.
func call(t *testing.T, name string, nret int, args []vm.Value) ([]vm.Value, error) {
	t.Helper()
	for _, e := range stubtest.Exports {
		if e.N == name {
			return e.F(nil, args, nret)
		}
	}
	t.Fatalf("%q is not exported by stubtest", name)
	return nil, nil
}

// type is a keyword of the stubgen language, and still names a function.
func TestKeywordFuncName(t *testing.T) {
	t.Run("value", func(t *testing.T) {
		res, err := call(t, "type", 1, []vm.Value{vm.NewInt(1)})
		require.NoError(t, err)
		require.Equal(t, []vm.Value{vm.NewString("Int")}, res)
	})

	t.Run("nil", func(t *testing.T) {
		res, err := call(t, "type", 1, []vm.Value{nil})
		require.NoError(t, err)
		require.Equal(t, []vm.Value{vm.NewString("nil")}, res)
	})

	t.Run("too_few_args", func(t *testing.T) {
		_, err := call(t, "type", 1, []vm.Value{})
		require.ErrorIs(t, err, stub.ErrInsufficientArgs)
	})

	t.Run("too_many_args", func(t *testing.T) {
		_, err := call(t, "type", 1, []vm.Value{vm.NewInt(1), vm.NewInt(2)})
		require.ErrorIs(t, err, stub.ErrTooManyArgs)
	})
}

// A declaration after a keyword-named function in the same file still parses.
func TestFuncAfterKeywordFuncName(t *testing.T) {
	res, err := call(t, "upper", 1, []vm.Value{vm.NewString("abc")})
	require.NoError(t, err)
	require.Equal(t, []vm.Value{vm.NewString("ABC")}, res)
}
