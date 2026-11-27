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

// CurrentFnForTest returns the function the running coroutine is executing and
// the ip of its next instruction. Called from OnTrap, that is the instruction
// about to execute. fn is nil if the coroutine has no Bag3l frame, which is the
// case in OnCoroutineExit.
func (m *VM) CurrentFnForTest() (fn *Fn, ip int) {
	if m.co.frame == nil {
		return nil, m.co.ip
	}
	return m.co.frame.fn, m.co.ip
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
