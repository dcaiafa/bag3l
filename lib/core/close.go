package core

import "github.com/dcaiafa/bag3l/internal/vm"

// CloseIter closes iter and stores in *err the error that goes on:
// vm.CleanupError(*err, the error of the close). It is for a native that returns
// its error through a named result, and closes an iterator in a defer:
//
//	func first0(m *vm.VM, iter vm.Iterator) (_ []vm.Value, err error) {
//		defer core.CloseIter(m, iter, &err)
//		...
//	}
//
// The native returns the error of closing the iterator when nothing else failed.
// When another error is already leaving, that one wins and the error of the close
// is dropped, as Go does with deferred closes, unless the error of the close is a
// fault and the one leaving is not: a fault is never lost to an error that a try
// can catch. The iterator is closed in every case.
//
// err must point to the named result of the function that defers the call, not
// to a variable of an inner block that shadows it.
func CloseIter(m *vm.VM, iter vm.Iterator, err *error) {
	*err = vm.CleanupError(*err, m.IterClose(iter))
}
