package accum

import (
	"github.com/dcaiafa/bag3l/internal/vm"
)

// fold0 implements accum.fold(fn): the first value added becomes the
// accumulated value, and fn is first called for the second one.
func fold0(m *vm.VM, fn vm.Callable) (vm.Callable, error) {
	return newFold(fn, nil, false), nil
}

// fold1 implements accum.fold(fn, init): the accumulated value starts as init,
// which may be nil, and fn is called for the first value.
func fold1(m *vm.VM, fn vm.Callable, init vm.Value) (vm.Callable, error) {
	return newFold(fn, init, true), nil
}

// newFold returns the reducer of accum.fold. For each value v that is added,
// the accumulated value becomes fn(value, v); the result is the accumulated
// value, and fn is never called for it. With hasInit the accumulated value
// starts as init, and without it the first value added seeds it and the result
// of nothing added is nil. A nil value is added like any other.
func newFold(fn vm.Callable, init vm.Value, hasInit bool) vm.Callable {
	return newReducer(func(m *vm.VM, acc *Accum) error {
		value := init
		seeded := hasInit
		return acc.Setup(
			func(m *vm.VM, v vm.Value) error {
				if !seeded {
					value = v
					seeded = true
					return nil
				}
				res, err := m.Call(fn, []vm.Value{value, v}, 1)
				if err != nil {
					return err
				}
				value = res[0]
				return nil
			},
			func(m *vm.VM) (vm.Value, error) {
				return value, nil
			},
		)
	})
}
