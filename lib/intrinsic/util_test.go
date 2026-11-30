package intrinsic_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/intrinsic"
)

// call calls the generated wrapper that Exports has as name, the way the VM
// calls a native function. The tests pass arguments that the wrappers reject
// before they use the VM, so none is given.
func call(t *testing.T, name string, args ...vm.Value) ([]vm.Value, error) {
	t.Helper()
	for _, e := range intrinsic.Exports {
		if e.N == name {
			return e.F(nil, args, 0)
		}
	}
	t.Fatalf("%q is not exported by intrinsic", name)
	return nil, nil
}
