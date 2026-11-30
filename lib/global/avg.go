package global

import (
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

type avgAccum struct {
	sum   float64
	count int
}

func (a *avgAccum) String() string    { return "<avg>" }
func (a *avgAccum) Type() string      { return "avg" }
func (a *avgAccum) Traits() vm.Traits { return vm.TraitNone }

var ErrAvgUsage = errors.New(
	"invalid usage. Expected: avg(iter) or avg(accum, int|float?)")

// REVISIT: stubgen cannot express avg's three forms (an accumulator, numbers
// and an iterator) as overloads: they are told apart by the value of the first
// argument, which may be nil; arguments are dispatched by hand.
func avg0(m *vm.VM, args []vm.Value) (vm.Value, error) {
	if len(args) == 0 {
		return nil, ErrAvgUsage
	}

	if len(args) == 1 && args[0] == nil {
		// Special case: avg(nil) == nil
		// so that reduce([], avg) == nil.
		return nil, nil
	}

	// Form 1: avg(accum|nil, float|int|nil?)
	accum, ok := args[0].(*avgAccum)
	if ok || args[0] == nil {
		if len(args) != 1 && len(args) != 2 {
			return nil, ErrAvgUsage
		}
		if accum == nil {
			accum = new(avgAccum)
		}
		if len(args) == 1 || args[1] == nil {
			if accum.count <= 0 {
				return nil, ErrAvgUsage
			}
			return vm.NewFloat(accum.sum / float64(accum.count)), nil
		}
		accum.count++
		switch v := args[1].(type) {
		case vm.Int:
			accum.sum += float64(v.Int64())
		case vm.Float:
			accum.sum += v.Float64()
		default:
			return nil, fmt.Errorf(
				"%w. Argument 2 was %v",
				ErrAvgUsage, vm.TypeName(v))
		}
		return accum, nil
	}

	// Form 2: avg(float|int...)
	switch args[0].(type) {
	case vm.Int, vm.Float:
		var sum float64
		for i, arg := range args {
			switch v := arg.(type) {
			case vm.Int:
				sum += float64(v.Int64())
			case vm.Float:
				sum += v.Float64()
			default:
				return nil, fmt.Errorf(
					"%w. Argument %d was %v",
					ErrAvgUsage, i, vm.TypeName(v))
			}
		}
		return vm.NewFloat(sum / float64(len(args))), nil
	}

	// Form 3: avg(iter[float|int])
	iter, err := vm.MakeIterator(m, args[0])
	if err != nil {
		return nil, ErrAvgUsage
	}

	count := 0
	var sum float64
	for {
		v, err := m.IterNext(iter, 1)
		if err != nil {
			return nil, err
		}
		if v == nil {
			break
		}
		count++
		switch v := v[0].(type) {
		case vm.Int:
			sum += float64(v.Int64())
		case vm.Float:
			sum += v.Float64()
		default:
			return nil, fmt.Errorf(
				"%w. iterator returned %v",
				ErrAvgUsage, vm.TypeName(v))
		}
	}

	if count == 0 {
		return nil, nil
	}

	return vm.NewFloat(sum / float64(count)), nil
}
