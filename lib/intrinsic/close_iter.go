package intrinsic

import (
	"github.com/dcaiafa/bag3l/internal/vm"
)

// close_iter0 is $close_iter, which the for statement calls to close its
// iterator: with throw_on_error true when the loop ends or breaks, so that an
// error from closing the iterator leaves the loop, and with false when an error
// is leaving the loop already, so that the error from closing the iterator is
// dropped and does not replace the one that left the loop.
//
// The parameter is declared Iterator, not Iter: a value that is iterable but
// not an iterator (a list) is rejected, and not turned into a new iterator,
// whose closing would silently do nothing.
func close_iter0(m *vm.VM, iter vm.Iterator, throwOnError bool) error {
	err := m.IterClose(iter)
	if err != nil && throwOnError {
		return err
	}
	return nil
}
