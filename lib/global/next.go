package global

import (
	"github.com/dcaiafa/bag3l/internal/vm"
)

// Next is the implementation of the `$next` global function, which backs the for
// statement.
var Next = _next

// next0 is declared with an Iterator parameter, not Iter: a value that is
// iterable but not an iterator (a list) is rejected, and not turned into a new
// iterator, which would give the first value of the list on every call.
func next0(m *vm.VM, nret int, iter vm.Iterator) ([]vm.Value, error) {
	// 'next' returns all the values from the iterator plus a boolean reporting
	// success. Example:
	//   a, b, ok = next(it)
	// In this case, nret will be 3, but we are going to request only 2 values
	// from the actual iterator. We need to protect from the case where nret is
	// zero. Example:
	//   next(it)
	// As we can't request negative values from the iterator.
	// N.B. nret is the minimum number of values expected by the VM. It is OK to
	// return more values than requested. They will be discarded by the VM.
	if nret == 0 {
		nret = 1
	}

	res, err := m.IterNext(iter, nret-1)
	if err != nil {
		return nil, err
	}

	if res == nil {
		err = m.IterClose(iter)
		if err != nil {
			return nil, err
		}
		res = make([]vm.Value, nret)
		res[len(res)-1] = vm.False
	} else {
		res = append(res, vm.True)
	}

	return res, nil
}
