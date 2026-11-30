package global

import (
	"errors"

	"github.com/dcaiafa/bag3l/internal/vm"
)

var errSumUsage = errors.New(
	"invalid usage. Expected: sum(int|float...) or sum(iter)")

// REVISIT: stubgen cannot express sum's two forms (an iterator and values) as
// overloads: a first argument that can be iterated makes the iterator form,
// and a variadic cannot share its position with another overload; arguments
// are dispatched by hand.
func sum0(m *vm.VM, args []vm.Value) (vm.Value, error) {
	var err error

	if len(args) == 0 {
		// Legacy quirk, kept: sum() reports the usage of min.
		return nil, errMinUsage
	}

	if args[0] != nil {
		iter, err := vm.MakeIterator(m, args[0])
		if err == nil {
			var sumV vm.Value
			for {
				v, err := m.IterNext(iter, 1)
				if err != nil {
					return nil, err
				}
				if v == nil {
					break
				}
				if v[0] == nil {
					continue
				}
				if sumV == nil {
					sumV = v[0]
					continue
				}
				sumV, err = vm.EvalOp(vm.OpAdd, sumV, v[0])
				if err != nil {
					return nil, err
				}
			}
			return sumV, nil
		}
	}

	var sumV vm.Value
	for _, arg := range args {
		if arg == nil {
			continue
		}
		if sumV == nil {
			sumV = arg
			continue
		}
		sumV, err = vm.EvalOp(vm.OpAdd, sumV, arg)
		if err != nil {
			return nil, err
		}
	}
	return sumV, nil
}
