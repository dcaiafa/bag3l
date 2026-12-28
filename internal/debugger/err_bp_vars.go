package debugger

import (
	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is $error (specs/debugger.md, 9.4 and 10.1): the pseudo-variable that gives the
// error of an error stop to the Locals scope and to expressions, until the program runs
// again.
//
// $error is the error as the program's own catch block would get it: a *vm.RuntimeError,
// which the data view shows as any error. Its summary is the message, its type is
// its error type, or "fault" when it has none, and it has read-only children:
// message, type when the error has one (an error that is not recoverable has none),
// data when it carries any, which are also $error.message, $error.type and
// $error.data in an expression, and stack, the raise-site stack. The recoverable
// flag that spec 9.4 lists with them is not a field of an error in the language,
// and so not of $error: it is ErrorInfo.Recoverable.
//
// It is read-only, and only the frames of the failing call have it: those of the
// coroutine that stopped, from the innermost down to the first that is a frame of Bag3l
// code. For a throw or an instruction that fails that is the innermost frame alone. For
// an error that a native function returned it is the native frame or frames that are the
// innermost (a native function can call another), and the frame of Bag3l code that called
// them. Only the last has a Locals scope, which lists $error at the top, but every one of
// them has it for an expression (see evalTargetInStop), so that `print $error` works in
// the frame that the stop selects, whatever it is.

// errorPseudoVars returns $error for the frame, if the program is stopped at an error and
// the frame is one that has it, and nothing otherwise. It is the error stop's share of
// pseudoVars, and runs in the stop.
func (e *Engine) errorPseudoVars(ref frameRef) descList {
	e.mu.Lock()
	var info *ErrorInfo
	var coID uint32
	if e.cur != nil {
		info = e.cur.info.Error
		coID = e.cur.info.CoroutineID
	}
	e.mu.Unlock()

	if info == nil || ref.CoroutineID != coID || !e.belongsToFailingCall(ref) {
		return nil
	}
	return descList{{
		Name:     "$error",
		Kind:     KindLocal,
		EvalName: "$error",
		Get:      func() (vm.Value, error) { return info.err, nil },
	}}
}

// belongsToFailingCall reports whether the frame is the innermost of its coroutine, or
// below native frames only that are: the frames of the call that raised the error, up to
// and including the first frame of Bag3l code. It runs in the stop.
func (e *Engine) belongsToFailingCall(ref frameRef) bool {
	for i := 0; i < ref.Index; i++ {
		_, info, err := e.frameInStop(frameRef{CoroutineID: ref.CoroutineID, Index: i})
		if err != nil || info.Fn != nil {
			return false
		}
	}
	return true
}
