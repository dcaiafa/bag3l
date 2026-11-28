package vm

import "slices"

// This file has the read-only accessors that the debugger needs to show values
// that the rest of the package keeps private. They belong to the inspection API
// (inspect.go): they are valid only while the world is stopped (see
// VM.DebugCoroutines), and they return copies, so that the debugger never holds
// the program's own slices.

// DebugFn returns the function the closure runs. It is the *Fn that
// OpNewClosure was given, so its debug table (Fn.DebugInfo) describes the
// closure's parameters and captures. It is valid only while the world is
// stopped (see VM.DebugCoroutines).
func (c *Closure) DebugFn() *Fn {
	return c.fn
}

// DebugCaptures returns the boxes of the closure's captures, in the order of the
// function's debug table (FnDebugInfo.Captures): element i is the capture whose
// CaptureInfo.Index is i, and it is what OpLoadCapture i reads when the closure
// runs. The slice is a copy of the list; the boxes are not, they are the cells
// the closure and the frames that share the variable use, so a read or a write
// through one (ValueRef.DebugGet, ValueRef.DebugSet) is what the program sees. It
// is nil for a closure with no captures. It is valid only while the world is
// stopped (see VM.DebugCoroutines).
func (c *Closure) DebugCaptures() []ValueRef {
	return slices.Clone(c.caps)
}
