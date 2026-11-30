package global

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

func range0(m *vm.VM, end int64) (vm.Iterator, error) {
	return newRange(0, end, 0)
}

func range1(m *vm.VM, start int64, end int64) (vm.Iterator, error) {
	return newRange(start, end, 0)
}

func range2(m *vm.VM, start int64, end int64, step int64) (vm.Iterator, error) {
	if step == 0 {
		return nil, fmt.Errorf("step argument cannot be zero")
	}

	return newRange(start, end, step)
}

// newRange returns the iterator of range(start, end, step). A step of 0 stands
// for the one that is omitted: 1 if start < end, -1 if start > end.
func newRange(start, end, step int64) (vm.Iterator, error) {
	if step == 0 {
		if start < end {
			step = 1
		} else if start > end {
			step = -1
		}
	}

	if start < end {
		if step < 0 {
			return nil, fmt.Errorf("when start < end, step must be positive")
		}
	} else if start > end && step > 0 {
		if step < 0 {
			return nil, fmt.Errorf("when start > end, step must be negative")
		}
	}

	i := &rangeIter{
		cur:  start,
		end:  end,
		step: step,
	}

	return vm.NewIterator(i.Next, nil, 1), nil
}

type rangeIter struct {
	cur  int64
	end  int64
	step int64
}

func (i *rangeIter) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	if (i.step > 0 && i.cur >= i.end) ||
		(i.step < 0 && i.cur <= i.end) ||
		(i.step == 0) {
		return nil, nil
	}

	cur := i.cur
	i.cur = i.cur + i.step

	return []vm.Value{vm.NewInt(cur)}, nil
}
