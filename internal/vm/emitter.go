package vm

import (
	"github.com/dcaiafa/bag3l/internal/token"
)

type Label struct {
	fn   *Fn
	addr int
	refs []int
}

type Param struct {
	global int
}

type Emitter struct {
	fnStack   []*Fn
	stringMap map[string]int
	pkg       *CompiledPackage

	// curFile is the file name of the last instruction emitted into any
	// function and curFileID is its literal index. curFileID is -1 until the
	// first Emit, so that the empty file name of a synthesized instruction is
	// not mistaken for "already recorded" (literal 0 is not a file name).
	curFile   string
	curFileID int
}

func NewEmitter() *Emitter {
	return &Emitter{
		stringMap: make(map[string]int),
		pkg: &CompiledPackage{
			params: make(map[string]*Param),
		},
		curFileID: -1,
	}
}

func (e *Emitter) AddGlobalParam(
	name string,
	global int,
) bool {
	if e.pkg.params[name] != nil {
		return false
	}
	e.pkg.params[name] = &Param{
		global: global,
	}
	return true
}

func (e *Emitter) NewFn(name string) int {
	idxName := e.AddLiteral(NewString(name))
	return e.AddLiteral(
		&Fn{
			pkg:  e.pkg,
			name: idxName,
		})
}

func (e *Emitter) PushFn(fn int) {
	e.fnStack = append(e.fnStack, e.pkg.Literals[fn].(*Fn))
}

func (e *Emitter) PopFn() {
	fn := e.curFn()
	fn.maxStack = computeMaxStack(fn)
	e.fnStack = e.fnStack[:len(e.fnStack)-1]
}

func (e *Emitter) SetFuncMinArgs(n int) {
	e.curFn().minArgs = n
}

func (e *Emitter) NewLabel() *Label {
	return &Label{
		fn:   e.curFn(),
		addr: -1,
	}
}

func (e *Emitter) ResolveLabel(label *Label) {
	if label.addr != -1 {
		panic("label already attached")
	}
	// The label is placed *after* the last instruction.
	instrs := e.curFn().instrs
	label.addr = len(instrs)
	for _, ref := range label.refs {
		instr := &instrs[ref]
		instr.op1 = uint32(label.addr)
	}
}

func (e *Emitter) curFn() *Fn {
	return e.fnStack[len(e.fnStack)-1]
}

// MarkStmt records that the statement starting at pos is about to be emitted.
// The next instruction emitted into the current function becomes the first
// instruction of the statement: it is flagged as a statement start, and its
// position table entry takes its file, line and column from pos rather than
// from the instruction, whose own position may be missing or on another line.
//
// A mark that is still pending is replaced. A pos without a line (a synthesized
// statement) cancels the pending mark and records nothing, which keeps
// compiler-internal statements from being statement starts. The caller must
// also cancel at the end of every block, so that a statement that emits no
// instruction (such as `var x` with no initializer) does not leave its mark on
// whatever is emitted after it.
//
// MarkStmt must be called while a function is being emitted.
func (e *Emitter) MarkStmt(pos token.Pos) {
	fn := e.curFn()
	if pos.Line == 0 {
		fn.stmtPending = false
		return
	}
	fn.stmtPending = true
	fn.stmtPos = pos
}

func (e *Emitter) Emit(pos token.Pos, op OpCode, operand1 uint32, operand2 uint16) {
	curFn := e.curFn()
	curFn.instrs = append(curFn.instrs, Instr{opc: op, op1: operand1, op2: operand2})

	// The first instruction of a statement is attributed to the statement's own
	// position. A zero pos is deliberately not special-cased here: synthesized
	// instructions are recorded with an empty file and line 0.
	stmt := curFn.stmtPending
	if stmt {
		pos = curFn.stmtPos
		curFn.stmtPending = false
	}

	if e.curFileID < 0 || pos.Filename != e.curFile {
		e.curFile = pos.Filename
		e.curFileID = e.AddLiteral(NewString(pos.Filename))
	}

	var lastLoc *Location
	if len(curFn.locations) > 0 {
		lastLoc = &curFn.locations[len(curFn.locations)-1]
	}

	// Append an entry when the file or line changes. A statement start always
	// gets its own entry, even on the line of the previous one (two adjacent
	// statements on one line), and so does the instruction after a statement
	// start, so that a statement entry covers only its own instruction.
	if stmt ||
		lastLoc == nil ||
		lastLoc.stmt ||
		lastLoc.filename != e.curFileID ||
		lastLoc.lineNum != pos.Line {
		loc := Location{
			ip:       len(curFn.instrs) - 1,
			filename: e.curFileID,
			lineNum:  pos.Line,
			fn:       curFn.name,
			stmt:     stmt,
		}
		if stmt {
			loc.col = pos.Col
		}
		curFn.locations = append(curFn.locations, loc)
	}
}

func (e *Emitter) EmitJump(pos token.Pos, op OpCode, label *Label, operand2 uint16) {
	if label.addr == -1 {
		if e.curFn() != label.fn {
			panic("cannot jump across fns")
		}
		e.Emit(pos, op, 0, operand2)
		instrs := e.curFn().instrs
		lastEmittedInstr := len(instrs) - 1
		label.refs = append(label.refs, lastEmittedInstr)
	} else {
		e.Emit(pos, op, uint32(label.addr), 0)
	}
}

func (e *Emitter) AddLiteral(v Value) int {
	if s, ok := v.(String); ok {
		n, ok := e.stringMap[s.String()]
		if !ok {
			n = e.addLiteral(s)
			e.stringMap[s.String()] = n
		}
		return n
	}
	return e.addLiteral(v)
}

func (e *Emitter) addLiteral(v Value) int {
	e.pkg.Literals = append(e.pkg.Literals, v)
	return len(e.pkg.Literals) - 1
}

func (e *Emitter) SetGlobalCount(n int) {
	e.pkg.numGlobals = n
}

func (e *Emitter) ToCompiledPackage() *CompiledPackage {
	return e.pkg
}
