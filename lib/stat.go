package lib

import (
	"errors"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

var errMaxUsage = errors.New(
	"invalid usage. Expected: max(int|float...) or max(iter)")

func max(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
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
			return []vm.Value{maxV}, nil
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
	return []vm.Value{maxV}, nil
}

var errMinUsage = errors.New(
	"invalid usage. Expected: min(int|float...) or min(iter)")

func min(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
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
			return []vm.Value{minV}, nil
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
	return []vm.Value{minV}, nil
}

var errSumUsage = errors.New(
	"invalid usage. Expected: sum(int|float...) or sum(iter)")

func sum(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	var err error

	if len(args) == 0 {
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
			return []vm.Value{sumV}, nil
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
	return []vm.Value{sumV}, nil
}

type countAccum struct {
	count int
}

func (a *countAccum) String() string    { return "<count>" }
func (a *countAccum) Type() string      { return "count" }
func (a *countAccum) Traits() vm.Traits { return vm.TraitNone }

var errCountUsage = errors.New(
	`invalid usage. Expected count(accum, any) or count(iter) or count(any...)`)

func count(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	if len(args) == 0 {
		return nil, errSumUsage
	}

	// Form 1: avg(accum|nil, float|int|nil?)
	accum, ok := args[0].(*countAccum)
	if ok || args[0] == nil {
		if len(args) != 1 && len(args) != 2 {
			return nil, errCountUsage
		}
		if accum == nil {
			accum = new(countAccum)
		}
		if len(args) == 1 || args[1] == nil {
			return []vm.Value{vm.NewInt(int64(accum.count))}, nil
		}
		accum.count++
		return []vm.Value{accum}, nil
	}

	if args[0] != nil {
		iter, err := vm.MakeIterator(m, args[0])
		if err == nil {
			c := 0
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
				c++
			}
			return []vm.Value{vm.NewInt(int64(c))}, nil
		}
	}

	c := 0
	for _, arg := range args {
		if arg == nil {
			continue
		}
		c++
	}
	return []vm.Value{vm.NewInt(int64(c))}, nil
}
