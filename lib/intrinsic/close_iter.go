package intrinsic

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// close_iter0 is $close_iter, which the for statement calls to close its
// iterator. leaving is the error that is leaving the loop, which the handler of
// the for statement passes, and nil when the loop ended or broke.
//
// With nil it returns the error from closing the iterator, so that the error
// leaves the loop. Otherwise the error that is leaving the loop goes on, and the
// error from closing the iterator is returned only when it goes on instead of it:
// when it is a fault and leaving has a type (vm.CleanupError). It is dropped
// otherwise, and the handler throws leaving again.
//
// The parameter is declared Iterator, not Iter: a value that is iterable but
// not an iterator (a list) is rejected, and not turned into a new iterator,
// whose closing would silently do nothing. leaving is rejected too when it is not
// an error: only the handler of the for statement calls $close_iter, with the
// error that it caught.
func close_iter0(m *vm.VM, iter vm.Iterator, leaving vm.Value) error {
	var leavingErr error
	if leaving != nil {
		rerr, ok := leaving.(*vm.RuntimeError)
		if !ok {
			return fmt.Errorf("%w: %q is not an error", stub.ErrInvalidArg, vm.TypeName(leaving))
		}
		leavingErr = rerr
	}

	err := vm.CleanupError(leavingErr, m.IterClose(iter))
	if err == leavingErr {
		return nil
	}
	return err
}
