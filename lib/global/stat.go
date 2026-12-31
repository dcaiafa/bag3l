package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/accum"
	"github.com/dcaiafa/bag3l/lib/core"
)

// Each stat function (avg, count, collect, hist, max, min and sum) has one
// implementation of its arithmetic: a setup function (setupAvg, setupCount,
// ...) that gives an accumulator its two functions. The accumulator form of a
// stat function sets up the accumulator it is given. Its iterator and values
// forms set up a new accumulator, add every value to it and return its result.
// Every accumulator skips nil, and gives the result of nothing added when only
// nil was added.

// statAccum implements the accumulator form of a stat function: it sets up acc
// with setup and returns it.
func statAccum(
	acc *accum.Accum,
	setup func(acc *accum.Accum) error,
) (*accum.Accum, error) {
	err := setup(acc)
	if err != nil {
		return nil, err
	}
	return acc, nil
}

// statIter implements the iterator form of a stat function: it returns the
// result of adding every value of iter to a new accumulator set up by setup. A
// nil iter is empty. It closes iter on every path, also when adding a value
// fails.
func statIter(
	m *vm.VM,
	setup func(acc *accum.Accum) error,
	iter vm.Iterator,
) (_ vm.Value, err error) {
	acc, err := statAccum(accum.New(), setup)
	if err != nil {
		return nil, err
	}
	iter = stub.IterOrEmpty(m, iter)
	defer core.CloseIter(m, iter, &err)
	err = addAll(m, acc, iter)
	if err != nil {
		return nil, err
	}
	return acc.Result(m)
}

// statValues implements the values form of a stat function: it returns the
// result of adding first, and then every value of rest, to a new accumulator
// set up by setup.
func statValues(
	m *vm.VM,
	setup func(acc *accum.Accum) error,
	first vm.Value,
	rest []vm.Value,
) (vm.Value, error) {
	acc, err := statAccum(accum.New(), setup)
	if err != nil {
		return nil, err
	}
	err = acc.Add(m, first)
	if err != nil {
		return nil, err
	}
	for _, v := range rest {
		err = acc.Add(m, v)
		if err != nil {
			return nil, err
		}
	}
	return acc.Result(m)
}

// addAll adds every value of iter, which must not be nil, to acc. It leaves
// iter open.
func addAll(m *vm.VM, acc *accum.Accum, iter vm.Iterator) error {
	for {
		v, err := m.IterNext(iter, 1)
		if err != nil {
			return err
		}
		if v == nil {
			return nil
		}
		err = acc.Add(m, v[0])
		if err != nil {
			return err
		}
	}
}

// setupExtreme sets up acc to keep the greatest or the smallest value that was
// added, which is its result: nil with nothing added. A value v replaces the
// kept value best when `v op best` is true, so OpGT keeps the greatest value
// and OpLT the smallest. The error of a comparison that fails is returned as it
// is, and leaves the kept value as it was.
func setupExtreme(acc *accum.Accum, op vm.Op) error {
	var best vm.Value
	return acc.Setup(
		func(m *vm.VM, v vm.Value) error {
			if v == nil {
				return nil
			}
			if best == nil {
				best = v
				return nil
			}
			replaces, err := core.EvalCmpOp(m, op, v, best)
			if err != nil {
				return err
			}
			if replaces {
				best = v
			}
			return nil
		},
		func(m *vm.VM) (vm.Value, error) {
			return best, nil
		},
	)
}
