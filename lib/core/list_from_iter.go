package core

import "github.com/dcaiafa/bag3l/internal/vm"

// ListFromIter returns v itself, not a copy, if it is a list. Otherwise it
// makes an iterator from v (nil is an empty iterator) and returns a new list
// with the values that the iterator produces. It closes that iterator, and
// returns the error of the close when nothing else failed, or when it is a fault
// and the error that is leaving is not (see CloseIter).
func ListFromIter(m *vm.VM, v vm.Value) (_ *vm.List, err error) {
	list, ok := v.(*vm.List)
	if ok {
		return list, nil
	}

	e, err := vm.MakeIterator(m, v)
	if err != nil {
		return nil, err
	}
	defer CloseIter(m, e, &err)

	arr := vm.NewList()
	for {
		v, err := m.IterNext(e, 1)
		if err != nil {
			return nil, err
		}
		if v == nil {
			break
		}
		arr.Add(v[0])
	}

	return arr, nil
}
