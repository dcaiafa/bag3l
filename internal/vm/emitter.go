package vm

import (
	"cmp"
	"crypto/sha256"
	"slices"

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
	f := e.pkg.Literals[fn].(*Fn)

	// A function that starts while another is being emitted is declared in it.
	var parent *Fn
	if len(e.fnStack) > 0 {
		parent = e.curFn()
	}
	f.debug.parent = parent

	e.fnStack = append(e.fnStack, f)
}

func (e *Emitter) PopFn() {
	fn := e.curFn()
	fn.maxStack = computeMaxStack(fn)

	// The outermost block of a function is its body. It ends with the function,
	// after the return the compiler adds to the end of the body (see EndBlock).
	fn.debug.closeScopes(0, len(fn.instrs))
	fn.debug.blockStarts = nil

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

// FnDesc is what the compiler knows about a function when it starts emitting
// it. See Emitter.DescribeFn.
type FnDesc struct {
	Kind FnKind

	// DeclPos and EndPos are the extent of the function in the source. They are
	// zero when the function has no position, or no closing token.
	DeclPos, EndPos token.Pos

	// NumLocals is the number of local slots of the function, including those of
	// compiler temporaries.
	NumLocals int
}

// The methods below record the debug table of the current function (see
// FnDebugInfo). They only record: none of them emits an instruction, and the
// interpreter reads only what DeclareImplicitCatch stores. They must be called
// while the function is being emitted, in the order its code is emitted, because
// the instruction count at the time of the call is part of what they record.

// DescribeFn records the kind, extent and number of locals of the current
// function. The compiler calls it once per function, right after PushFn.
func (e *Emitter) DescribeFn(desc FnDesc) {
	d := &e.curFn().debug
	d.kind = desc.Kind
	d.declPos = desc.DeclPos
	d.endPos = desc.EndPos
	d.numLocals = desc.NumLocals
}

// DeclareParam records a parameter of the current function.
func (e *Emitter) DeclareParam(
	name string,
	index int,
	lifted bool,
	declPos token.Pos,
) {
	d := &e.curFn().debug
	d.params = append(d.params, ParamInfo{
		Name:    name,
		Index:   index,
		Lifted:  lifted,
		DeclPos: newSourcePos(declPos),
	})
}

// DeclareCapture records a variable the current function captures. origin is
// relative to the function that contains the current one.
func (e *Emitter) DeclareCapture(name string, index int, origin VarOrigin) {
	d := &e.curFn().debug
	d.captures = append(d.captures, CaptureInfo{
		Name:   name,
		Index:  index,
		Origin: origin,
	})
}

// EndPrologue records that the prologue of the current function, OpInitCallFrame
// and the OpLiftArg of its lifted parameters, ends before the next instruction.
func (e *Emitter) EndPrologue() {
	fn := e.curFn()
	fn.debug.prologueEnd = len(fn.instrs)
}

// BeginBlock opens a block of the current function: the scope the locals
// declared from here on, up to the matching EndBlock, belong to. Blocks nest.
// The first block opened in a function is its body.
func (e *Emitter) BeginBlock() {
	d := &e.curFn().debug
	d.blockStarts = append(d.blockStarts, len(d.locals))
}

// EndBlock closes the innermost open block of the current function. The locals
// declared in it go out of scope before the next instruction.
//
// The exception is the outermost block, the body of the function: its locals
// stay in scope until the function ends, in PopFn, so that the return the
// compiler adds after the body is still inside their scope.
func (e *Emitter) EndBlock() {
	fn := e.curFn()
	d := &fn.debug

	n := len(d.blockStarts)
	if n == 0 {
		panic("EndBlock without BeginBlock")
	}
	start := d.blockStarts[n-1]
	d.blockStarts = d.blockStarts[:n-1]

	if n == 1 {
		return
	}
	d.closeScopes(start, len(fn.instrs))
}

// DeclareLocal records a local variable of the current function that comes into
// scope before the next instruction: call it after the instruction that stores
// the variable's initial value, so that the initializer does not see it. The
// variable goes out of scope when the innermost open block ends.
func (e *Emitter) DeclareLocal(
	name string,
	slot int,
	lifted bool,
	declPos token.Pos,
) {
	fn := e.curFn()
	d := &fn.debug
	d.locals = append(d.locals, LocalInfo{
		Name:       name,
		Slot:       slot,
		Lifted:     lifted,
		DeclPos:    newSourcePos(declPos),
		ScopeStart: len(fn.instrs),
		ScopeEnd:   scopeOpen,
	})
}

// DeclareImplicitCatch records that the catch handler that starts at the next
// instruction belongs to a try block the compiler synthesized around code of its
// own, as opposed to one the user wrote. The only such block is the one around
// the body of a `for` loop, whose handler closes the iterator and rethrows the
// error it caught. The catch handler is not user code, and the try block does not
// handle errors for the program, so a debugger does not count it as one that
// will catch an error (see VM.DebugWillCatch). It is also how the unwinder finds
// the blocks that a fault is offered to: no other try block sees a fault (see
// findImplicitCatch). Call it right after the label of the catch handler is
// resolved, before the handler's first instruction is emitted.
func (e *Emitter) DeclareImplicitCatch() {
	fn := e.curFn()
	fn.debug.implicitCatches = append(fn.debug.implicitCatches, len(fn.instrs))
}

// The methods below record the debug table of the package (see PkgDebugInfo).
// Like those of the function table, DeclareImplicitCatch apart, they only record:
// none of them emits an instruction, and the interpreter never reads what they
// store. They are not tied to a function being emitted, and can be called in any
// order, once the compiler knows what to record.

// DeclareGlobal records a named global variable of the package. The table is kept
// sorted by index, whatever the order of the calls.
func (e *Emitter) DeclareGlobal(name string, index int, declPos token.Pos) {
	d := &e.pkg.debug
	g := GlobalInfo{
		Name:    name,
		Index:   index,
		DeclPos: newSourcePos(declPos),
	}
	i, _ := slices.BinarySearchFunc(d.globals, g, func(a, b GlobalInfo) int {
		return cmp.Compare(a.Index, b.Index)
	})
	d.globals = slices.Insert(d.globals, i, g)
}

// DeclareFileImport records an import that is in scope in the source file only:
// name is what the package is called in the file, and depIndex is its index in the
// dependencies of the package being compiled. file is the file name as it is
// recorded in positions.
func (e *Emitter) DeclareFileImport(file, name string, depIndex int) {
	d := &e.pkg.debug
	if d.fileImports == nil {
		d.fileImports = make(map[string]map[string]int)
	}
	imports := d.fileImports[file]
	if imports == nil {
		imports = make(map[string]int)
		d.fileImports[file] = imports
	}
	imports[name] = depIndex
}

// DeclarePackageImport records an import that is in scope in every file of the
// package: name is what the package is called, and depIndex is its index in the
// dependencies of the package being compiled.
func (e *Emitter) DeclarePackageImport(name string, depIndex int) {
	d := &e.pkg.debug
	if d.pkgImports == nil {
		d.pkgImports = make(map[string]int)
	}
	d.pkgImports[name] = depIndex
}

// AddSource records a source file compiled into the package. path is the file name
// as it is recorded in positions and data is the content the compiler read. The
// hash of data is always recorded; data itself is kept only if retainText is true.
func (e *Emitter) AddSource(path string, data []byte, retainText bool) {
	src := SourceInfo{
		Path:   path,
		SHA256: sha256.Sum256(data),
	}
	if retainText {
		src.Text = string(data)
		src.HasText = true
	}
	d := &e.pkg.debug
	d.sources = append(d.sources, src)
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
