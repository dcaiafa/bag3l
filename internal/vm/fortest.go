package vm

// This file holds accessors that exist only so that tests outside package vm
// can observe the compiler's output without reaching into unexported fields.
// They are not part of the API for other users of the package.

// NameForTest returns the function's display name.
func (f *Fn) NameForTest() string {
	return f.pkg.Literals[f.name].(String).String()
}

// InstrForTest is an exported view of an Instr.
type InstrForTest struct {
	Op  OpCode
	Op1 uint32
	Op2 uint16
}

// InstrsForTest returns a copy of the function's bytecode.
func (f *Fn) InstrsForTest() []InstrForTest {
	instrs := make([]InstrForTest, len(f.instrs))
	for i, instr := range f.instrs {
		instrs[i] = InstrForTest{Op: instr.opc, Op1: instr.op1, Op2: instr.op2}
	}
	return instrs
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
