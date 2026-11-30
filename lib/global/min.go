package global

import (
	"errors"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

var errMinUsage = errors.New(
	"invalid usage. Expected: min(int|float...) or min(iter)")

// REVISIT: stubgen cannot express min's two forms (an iterator and values) as
// overloads: a first argument that can be iterated makes the iterator form,
// and a variadic cannot share its position with another overload; arguments
// are dispatched by hand.
func min0(m *vm.VM, args []vm.Value) (vm.Value, error) {
	if len(args) == 0 {
		return nil, errMinUsage
	}

	if args[0] != nil {
		iter, err := vm.MakeIterator(m, args[0])
		if err == nil {
			var minV vm.Value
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
				if minV == nil {
					minV = v[0]
					continue
				}
				isGT, err := core.EvalCmpOp(vm.OpLT, v[0], minV)
				if err != nil {
					return nil, err
				}
				if isGT {
					minV = v[0]
				}
			}
			return minV, nil
		}
	}

	var minV vm.Value
	for _, arg := range args {
		if arg == nil {
			continue
		}
		if minV == nil {
			minV = arg
			continue
		}
		isGT, err := core.EvalCmpOp(vm.OpLT, arg, minV)
		if err != nil {
			return nil, err
		}
		if isGT {
			minV = arg
		}
	}
	return minV, nil
}
