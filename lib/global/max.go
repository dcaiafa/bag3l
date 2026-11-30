package global

import (
	"errors"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

var errMaxUsage = errors.New(
	"invalid usage. Expected: max(int|float...) or max(iter)")

// REVISIT: stubgen cannot express max's two forms (an iterator and values) as
// overloads: a first argument that can be iterated makes the iterator form,
// and a variadic cannot share its position with another overload; arguments
// are dispatched by hand.
func max0(m *vm.VM, args []vm.Value) (vm.Value, error) {
	if len(args) == 0 {
		return nil, errMaxUsage
	}

	if args[0] != nil {
		iter, err := vm.MakeIterator(m, args[0])
		if err == nil {
			var maxV vm.Value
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
				if maxV == nil {
					maxV = v[0]
					continue
				}
				isGT, err := core.EvalCmpOp(vm.OpGT, v[0], maxV)
				if err != nil {
					return nil, err
				}
				if isGT {
					maxV = v[0]
				}
			}
			return maxV, nil
		}
	}

	var maxV vm.Value
	for _, arg := range args {
		if arg == nil {
			continue
		}
		if maxV == nil {
			maxV = arg
			continue
		}
		isGT, err := core.EvalCmpOp(vm.OpGT, arg, maxV)
		if err != nil {
			return nil, err
		}
		if isGT {
			maxV = arg
		}
	}
	return maxV, nil
}
