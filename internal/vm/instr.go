package vm

type Instr struct {
	opc OpCode
	op2 uint16
	op1 uint32
}

// Op returns the instruction's opcode.
func (i Instr) Op() OpCode { return i.opc }

// Op1 returns the instruction's first operand. Which opcodes use it, and how, is
// described in "Instruction format" in specs/vm.md.
func (i Instr) Op1() uint32 { return i.op1 }

// Op2 returns the instruction's second operand. Which opcodes use it, and how, is
// described in "Instruction format" in specs/vm.md.
func (i Instr) Op2() uint16 { return i.op2 }

type OpCode byte

const (
	OpNop OpCode = iota
	OpJump
	OpJumpIfTrue
	OpJumpIfFalse
	OpDup
	OpPop
	OpCall
	OpNil
	OpNewClosure
	OpNewInt
	OpNewBool
	OpNewMap
	OpNewArray
	OpLoadGlobal
	OpLoadPkgGlobal
	OpLoadLocal
	OpLoadLocalDeref
	OpLoadArg
	OpLoadArgDeref
	OpLoadCapture
	OpLoadCaptureBox
	OpLoadLiteral
	OpEvalBinOp
	OpNot
	OpUnaryMinus
	OpMapPutNoPop
	OpLoadIndex
	OpArrayAppendNoPop
	OpArrayExpandElemNoPop
	OpRet
	OpStoreLocal
	OpStoreLocalDeref
	OpStoreArg
	OpStoreArgDeref
	OpStoreGlobal
	OpStoreCapture
	OpStoreIndex
	OpInitCallFrame
	OpMakeIter
	OpBeginTry
	OpEndTry
	OpSwap
	OpThrow
	OpDefer
	OpSlice
	OpIterYield
	OpIterRet
	OpNewIter
	OpLiftArg
	OpInitLocal
	OpInitLiftedLocal
	OpInitGlobal

	// OpBeginTryIs is OpBeginTry for a typed catch clause: it pops the type of
	// the errors the clause catches, which must be an error type. It comes after
	// the opcodes that were there before it so that no other opcode's number
	// changes.
	OpBeginTryIs

	// OpMatchList, OpMatchMap and OpMatchKey are the tests that the patterns of
	// a match statement make (specs/match.md, section 6.3). They come right
	// before OpBreak, which has to stay last, so that no other opcode's number
	// changes.
	OpMatchList
	OpMatchMap
	OpMatchKey

	// OpBreak is never emitted by the compiler, and it is the last opcode so
	// that no other opcode's number depends on it. The debugger patches it over
	// an instruction (Fn.PatchBreak) to get control before that instruction
	// runs; see Debugger.OnBreak. computeMaxStack panics on it: a patch is made
	// after the stack bound is computed.
	OpBreak
)

const (
	CallArgCountMask uint32 = 0x7FFFFFFF
	CallExpandFlag   uint32 = 0x80000000

	OptionalIndexFlag uint16 = 0x0001
)
