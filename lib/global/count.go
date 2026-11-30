package global

import (
	"errors"

	"github.com/dcaiafa/bag3l/internal/vm"
)

type countAccum struct {
	count int
}

func (a *countAccum) String() string    { return "<count>" }
func (a *countAccum) Type() string      { return "count" }
func (a *countAccum) Traits() vm.Traits { return vm.TraitNone }

var errCountUsage = errors.New(
	`invalid usage. Expected count(accum, any) or count(iter) or count(any...)`)

// REVISIT: stubgen cannot express count's three forms (an accumulator, an
// iterator and values) as overloads: they are told apart by the value of the
// first argument, which may be nil, and a variadic cannot share its position
// with another overload; arguments are dispatched by hand.
func count0(m *vm.VM, args []vm.Value) (vm.Value, error) {
	if len(args) == 0 {
		// Legacy quirk, kept: count() reports the usage of sum.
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
			return vm.NewInt(int64(accum.count)), nil
		}
		accum.count++
		return accum, nil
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
			return vm.NewInt(int64(c)), nil
		}
	}

	c := 0
	for _, arg := range args {
		if arg == nil {
			continue
		}
		c++
	}
	return vm.NewInt(int64(c)), nil
}
