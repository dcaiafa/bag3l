package debugger

import (
	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is $ret, the values a step out reports (specs/debugger.md, section 8,
// "Return values", and 10.1): the variable at the top of the Locals scope of the
// frame the step out stopped in, until the program runs again.
//
// $ret is a list of the values that the function returned, so $ret[0] is the first,
// also when there is only one. They are the values of the return statement, all of
// them, whether or not the caller keeps them: a call that is a statement keeps none,
// and a call of a function that returns two values in a place that wants one keeps
// the first, and the user who steps out of the function wants to see what it
// returned. It is there only when the function returned at least one value and the
// stop is the instruction after its call, also when the step out began before the
// instruction that returns; it is read-only; and it is a copy, which shares the values
// the function returned with the program, so a collection it holds is the program's own.
// An expression that names $ret is given a copy of the list for that evaluation, so what
// it assigns to $ret[0] is lost, and the list that this file makes is not written
// (evalTarget.bind).

// stepReport is what a stop of a step out reports as $ret.
type stepReport struct {
	// CoID is the coroutine the step out stopped.
	CoID uint32

	// List is $ret. It is made once, so that the handle the data view gives its
	// children is the same every time it is asked for in the stop.
	List *vm.List
}

func newStepReport(coID uint32, values []vm.Value) *stepReport {
	return &stepReport{CoID: coID, List: vm.NewListWithSlice(values)}
}

// returnedValues reads the values that the innermost frame of the coroutine returns
// when it executes the OpRet it is before: the temporaries of its region of the
// operand stack, which are the values of the return statement (spec 8: "read from the
// stack at OpRet"). It returns nil when there are none. The coroutine is the one whose
// hook is running, so the inspection API is valid.
func returnedValues(co vm.DebugCoroutine) []vm.Value {
	df, err := co.Frame(0)
	if err != nil {
		return nil
	}
	info, err := df.Info()
	if err != nil {
		return nil
	}
	n := info.SP - (info.BP + info.NLocals)
	if n <= 0 {
		return nil
	}
	values := make([]vm.Value, n)
	for i := range values {
		values[i], err = df.Slot(vm.SlotTemp, i)
		if err != nil {
			return nil
		}
	}
	return values
}

// pendingReturn reads the values that the coroutine's innermost frame returns, when
// the coroutine is stopped before the OpRet that returns them: a step out that begins
// there does not see that instruction again (the VM goes on to execute it, and does
// not ask the hook for it a second time), so the values are read when the step is
// armed. It returns nil in any other case: the innermost frame is a native function,
// or the instruction it is before is not a return, or there are no values. It runs in
// the stop. The instruction is the one the compiler emitted, also at a patched site.
func (e *Engine) pendingReturn(co vm.DebugCoroutine) []vm.Value {
	df, err := co.Frame(0)
	if err != nil {
		return nil
	}
	info, err := df.Info()
	if err != nil {
		return nil
	}
	if e.opAt(info.Fn, info.IP) != vm.OpRet {
		return nil
	}
	return returnedValues(co)
}

// stepPseudoVars returns $ret for the frame, if the program is stopped by a step out
// that reports it and the frame is the innermost of the coroutine that stopped. It
// is the step out's share of pseudoVars.
func (e *Engine) stepPseudoVars(ref frameRef) descList {
	list := e.stepReportFor(ref)
	if list == nil {
		return nil
	}
	return descList{{
		Name:     "$ret",
		Kind:     KindLocal,
		EvalName: "$ret",
		Get:      func() (vm.Value, error) { return list, nil },
	}}
}

// isStepReport reports whether l is the list of $ret that the current stop reports. It is
// the debugger's own list, made of the values that the function returned, and what the
// debugger says about the stop is read-only: so are its elements, `$ret[0]`, which are
// slots of that list. (A collection that an element holds is the program's own, and its
// elements can be assigned.) No handle of an earlier stop can reach the list.
func (e *Engine) isStepReport(l *vm.List) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.step.Reported != nil && e.step.Reported.List == l
}

// stepReportFor returns $ret if it belongs to the frame ref and to the stop that is
// current, and nil otherwise. A report is left in place when the program runs again,
// and is the stop's own only if the stop is a step's: a step starts by clearing it
// (armStep), so the only step stop it can be there in is the step out that set it. A
// stop of any other reason does not have it.
func (e *Engine) stepReportFor(ref frameRef) *vm.List {
	e.mu.Lock()
	defer e.mu.Unlock()

	r := e.step.Reported
	if r == nil || e.cur == nil || e.cur.info.Reason != StopStep {
		return nil
	}
	if ref.Index != 0 || ref.CoroutineID != r.CoID {
		return nil
	}
	return r.List
}
