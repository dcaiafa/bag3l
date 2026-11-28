package vm

// This file holds accessors that exist only so that tests outside package vm
// can observe the compiler's output without reaching into unexported fields.
// They are not part of the API for other users of the package.

// NameForTest returns the function's display name.
func (f *Fn) NameForTest() string {
	return f.pkg.Literals[f.name].(String).String()
}

// ComputeMaxStackForTest exposes computeMaxStack: it computes the peak operand
// depth of the function's current bytecode, and it panics where computeMaxStack
// does (an OpBreak patched into the function, for one).
func (f *Fn) ComputeMaxStackForTest() int {
	return computeMaxStack(f)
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
