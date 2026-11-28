package vm

// This file holds accessors that exist only so that tests outside package vm
// can observe the compiler's output without reaching into unexported fields.
// They are not part of the API for other users of the package.

// NameForTest returns the function's display name.
func (f *Fn) NameForTest() string {
	return f.pkg.Literals[f.name].(String).String()
}

// CurrentCoroutineIDForTest returns the id of the running coroutine: the id
// that Debugger.OnCoroutineStart and OnCoroutineExit report for it. Call it
// from a Debugger hook or from a native function.
func (m *VM) CurrentCoroutineIDForTest() uint32 {
	return m.co.fiber.ID()
}

// ComputeMaxStackForTest exposes computeMaxStack: it computes the peak operand
// depth of the function's current bytecode, and it panics where computeMaxStack
// does (an OpBreak patched into the function, for one).
func (f *Fn) ComputeMaxStackForTest() int {
	return computeMaxStack(f)
}

// FrameDepthForTest returns the number of frames on the running coroutine's call
// stack: the frames of Bag3l functions and of the native functions that are
// running. Call it from a Debugger hook. It stands in for the inspection API of
// the engine, which replaces it.
func (m *VM) FrameDepthForTest() int {
	return len(m.co.callStack)
}

// LocalForTest returns what local slot slot of a frame of the running coroutine
// holds. n counts the frames from the top of the call stack, as GetFrameCrumb
// does: 0 is the top frame. It panics if that is not the frame of a Bag3l
// function. The slot is read from the operand stack the coroutine is running on,
// so it is the slot of the variable only for a frame that is on that stack: not
// for a frame below the body of a running generator, which is on the stack of
// whoever resumed it. A lifted variable is a ValueRef box. Call it from a
// Debugger hook. It stands in for the inspection API of the engine, which
// replaces it.
func (m *VM) LocalForTest(n, slot int) Value {
	f := m.co.callStack[len(m.co.callStack)-1-n]
	if f.fn == nil {
		panic("assert: LocalForTest of a native function's frame")
	}
	return m.co.stack[f.bp+slot]
}

// TopFrameArgsForTest returns a copy of the arguments of the top frame of the
// running coroutine's call stack: the ones the caller passed. In OnNativeCall the
// top frame is the native function's, so this is what the function is called
// with. Call it from a Debugger hook. It stands in for the inspection API of the
// engine, which replaces it.
func (m *VM) TopFrameArgsForTest() []Value {
	f := m.co.frame
	base := f.bp - f.argSlots
	return append([]Value(nil), m.co.stack[base:base+f.nArg]...)
}

// GetLocationForTest exposes getLocation. ok is false when getLocation finds no
// entry for ip.
func (m *VM) GetLocationForTest(fn *Fn, ip int) (loc LocationInfo, ok bool) {
	l := m.getLocation(fn, ip)
	if l == nil {
		return LocationInfo{}, false
	}
	return l.info(fn.pkg), true
}
