package global

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/accum"
)

// setupAvg sets up acc to average the Ints and Floats that are added. The
// result is a Float, or nil with nothing added. A value of another type is a
// plain error, so a fault that a try does not catch, and leaves the accumulator
// as it was.
func setupAvg(acc *accum.Accum) error {
	var sum float64
	var count int64
	return acc.Setup(
		func(m *vm.VM, v vm.Value) error {
			switch v := v.(type) {
			case nil:
			case vm.Int:
				sum += float64(v.Int64())
				count++
			case vm.Float:
				sum += v.Float64()
				count++
			default:
				return fmt.Errorf(
					"avg: expected Int or Float, got %v", vm.TypeName(v))
			}
			return nil
		},
		func(m *vm.VM) (vm.Value, error) {
			if count == 0 {
				return nil, nil
			}
			return vm.NewFloat(sum / float64(count)), nil
		},
	)
}

// avg0 implements avg(acc).
func avg0(m *vm.VM, acc *accum.Accum) (*accum.Accum, error) {
	return statAccum(acc, setupAvg)
}

// avg1 implements avg(iter).
func avg1(m *vm.VM, iter vm.Iterator) (vm.Value, error) {
	return statIter(m, setupAvg, iter)
}

// avg2 implements avg(n, rest...) for an Int n.
func avg2(m *vm.VM, n int64, rest []vm.Value) (vm.Value, error) {
	return avgValues(m, vm.NewInt(n), rest)
}

// avg3 implements avg(n, rest...) for a Float n.
func avg3(m *vm.VM, n float64, rest []vm.Value) (vm.Value, error) {
	return avgValues(m, vm.NewFloat(n), rest)
}

// avgValues is the values form of avg. Stubgen has no type for "Int or Float",
// so it checks rest by hand: a value that is not an Int, a Float or nil is an
// invalid argument, numbered by its position in the call (rest[j] is argument
// j+1, as the first argument is not part of rest).
func avgValues(m *vm.VM, first vm.Value, rest []vm.Value) (vm.Value, error) {
	for j, v := range rest {
		switch v.(type) {
		case nil, vm.Int, vm.Float:
		default:
			return nil, stub.InvalidArg(nil, j+1)
		}
	}
	return statValues(m, setupAvg, first, rest)
}
