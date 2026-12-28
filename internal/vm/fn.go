package vm

import (
	"github.com/dcaiafa/bag3l/internal/token"
)

type Fn struct {
	pkg       *CompiledPackage
	name      int
	locations []Location
	instrs    []Instr
	minArgs   int
	// maxStack is the peak operand-stack depth above the frame's locals.
	maxStack int

	// debug is the function's debug table. The emitter writes it while the
	// function is emitted. The interpreter reads only the catch handlers of the
	// compiler's own try blocks (fnDebug.implicitCatches, through isImplicitCatch),
	// with which resume finds the entries that a fault is offered.
	debug fnDebug

	// stmtPending and stmtPos are emitter state, meaningful only while the
	// function is being emitted: the statement start recorded by
	// Emitter.MarkStmt that the next instruction emitted into this function
	// will carry. They are per function, not per emitter, because a statement
	// can contain a function literal that is emitted before the statement's own
	// first instruction.
	stmtPending bool
	stmtPos     token.Pos
}

func (f *Fn) Type() *Type    { return FuncType }
func (f *Fn) String() string { return "<func>" }
func (f *Fn) Traits() Traits { return TraitNone }

func (f *Fn) Call(m *VM, args []Value, nRet int) ([]Value, error) {
	// Function calls are handled directly by the VM.
	panic("not called")
}
