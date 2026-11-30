package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

type histogramAccum struct {
	hist map[vm.Value]int
}

func newHistAccum() *histogramAccum {
	return &histogramAccum{
		hist: make(map[vm.Value]int),
	}
}

func (a *histogramAccum) String() string    { return "<histogram>" }
func (a *histogramAccum) Type() string      { return "histogram" }
func (a *histogramAccum) Traits() vm.Traits { return vm.TraitNone }

func (a *histogramAccum) Process(v vm.Value) {
	a.hist[v]++
}

func (a *histogramAccum) ToResult() *vm.Map {
	r := vm.NewMap()
	for k, v := range a.hist {
		r.Put(k, vm.NewInt(int64(v)))
	}
	return r
}

// REVISIT: stubgen cannot express hist's two forms, hist(iter) and
// hist(accum, v), as overloads: both take nil as their first argument, and at
// most one overload may accept nil at a position; arguments are dispatched by
// hand.
func hist0(m *vm.VM, args []vm.Value) (vm.Value, error) {
	if len(args) > 2 {
		return nil, stub.ErrTooManyArgs
	} else if len(args) < 1 {
		return nil, stub.ErrInsufficientArgs
	}

	if len(args) == 2 {
		var accum *histogramAccum
		if args[0] == nil {
			accum = newHistAccum()
		} else {
			var ok bool
			accum, ok = args[0].(*histogramAccum)
			if !ok {
				return nil, stub.InvalidArg(args, 0)
			}
		}

		if args[1] == nil {
			return accum.ToResult(), nil
		}

		accum.Process(args[1])
		return accum, nil
	}

	iter, err := vm.MakeIterator(m, args[0])
	if err != nil {
		return nil, stub.InvalidArg(args, 0)
	}

	accum := newHistAccum()

	for {
		v, err := m.IterNext(iter, 1)
		if err != nil {
			return nil, err
		}
		if v == nil {
			break
		}
		accum.Process(v[0])
	}

	return accum.ToResult(), nil
}
