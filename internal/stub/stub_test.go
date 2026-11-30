package stub_test

import (
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
)

// runNative runs fn as a native function called by a program, because only a
// running VM can drive an iterator. fn runs on the goroutine of the VM, so it
// must not fail the test: it records what it saw for the test to check.
func runNative(t *testing.T, fn func(m *vm.VM)) {
	t.Helper()

	c := compiler.New()
	lib.RegisterAll(c)
	c.RegisterBuiltins("nativetest", export.Exports{{
		N: "run",
		T: export.Func,
		F: func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			fn(m)
			return nil, nil
		},
	}})
	files := fs.NewMem()
	files.Put("main.b3", []byte("import \"nativetest\"\nnativetest.run()\n"))
	c.SetFS(files)

	prog, err := c.Compile("main.b3")
	require.NoError(t, err)
	err = vm.NewVM(prog).Run(nil)
	require.NoError(t, err)
}

func TestIterOrEmpty(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		var (
			it      vm.Iterator
			vals    []vm.Value
			nextErr error
		)
		runNative(t, func(m *vm.VM) {
			it = stub.IterOrEmpty(m, nil)
			if it != nil {
				vals, nextErr = m.IterNext(it, 1)
			}
		})
		require.NotNil(t, it)
		require.NoError(t, nextErr)
		require.Empty(t, vals, "the iterator must be empty")
	})

	t.Run("not_nil", func(t *testing.T) {
		given := vm.NewIterator(func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			return nil, nil
		}, nil, 1)
		var got vm.Iterator
		runNative(t, func(m *vm.VM) {
			got = stub.IterOrEmpty(m, given)
		})
		require.Same(t, given, got)
	})
}

func TestReaderOrEmpty(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		var (
			r       vm.Reader
			n       int
			readErr error
		)
		runNative(t, func(m *vm.VM) {
			r = stub.ReaderOrEmpty(m, nil)
			if r != nil {
				n, readErr = r.Read(make([]byte, 8))
			}
		})
		require.NotNil(t, r)
		require.Equal(t, 0, n)
		require.ErrorIs(t, readErr, io.EOF, "the reader must be empty")
	})

	t.Run("not_nil", func(t *testing.T) {
		given := vm.NewString("abc").MakeReader()
		var got vm.Reader
		runNative(t, func(m *vm.VM) {
			got = stub.ReaderOrEmpty(m, given)
		})
		require.Same(t, given, got)
	})
}
