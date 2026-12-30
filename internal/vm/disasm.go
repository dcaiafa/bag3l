package vm

import (
	"cmp"
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
)

// This file holds the disassembler: the names of the opcodes and of the
// operators, and Disassemble, which turns the bytecode of a function into lines
// of text for the debugger (specs/debugger.md, "Instruction addresses" and the IL
// mockup of section 16.1).
//
// What each operand means was taken from the interpreter loop
// (resumeWithoutRecovery in vm.go), which is the ground truth, and is described
// in specs/vm.md, "Instruction format". A new opcode needs an entry in opInfos
// here, as well as the three places listed in CLAUDE.md: a test fails until it
// has one.

// operandShape says how the operands of an opcode are decoded and symbolized.
// The zero value, shapeUnknown, is "no rule": an opcode whose entry in opInfos
// does not set a shape is disassembled as an unknown opcode.
type operandShape uint8

const (
	// shapeUnknown is the zero value: the opcode has no disassembly rule.
	shapeUnknown operandShape = iota

	// shapeNone: the instruction uses no operand.
	shapeNone

	// shapeNumber: op1 is a plain number, a count (Pop, Ret, IterRet, IterYield,
	// InitCallFrame), a distance (Swap) or a value (NewInt).
	shapeNumber

	// shapeBool: op1 is 0 or 1 (NewBool).
	shapeBool

	// shapeJump: op1 is the absolute ip the instruction goes to: the target of a
	// jump, the ip after the catch block for EndTry.
	shapeJump

	// shapeTry: op1 is the absolute ip of the catch handler of the clause, as for
	// shapeJump, and op2 is the number of entries that the try statement has pushed
	// before this one (BeginTry, BeginTryIs).
	shapeTry

	// shapeCall: op1 is narg, with CallExpandFlag set when the last argument is
	// expanded, and op2 is nret.
	shapeCall

	// shapeNewClosure: op1 is the literal index, in the package of the function
	// that runs the instruction, of the function to close over, and op2 is the
	// number of captures.
	shapeNewClosure

	// shapeNewIter is shapeNewClosure with the number of values per yield packed in
	// the top 8 bits of op1; the literal index is the low 24 bits.
	shapeNewIter

	// shapeLoadLiteral: op1 is a literal index and op2 an index into the Deps of
	// the package of the function that runs the instruction; the literal is
	// Deps[op2].Literals[op1].
	shapeLoadLiteral

	// shapeBinOp: op1 is an Op, the operator.
	shapeBinOp

	// shapeMatch: op1 is the number of elements that a list or a map is asked to
	// have, and op2, when not 0, says that it may have more (MatchList,
	// MatchMap).
	shapeMatch

	// shapeLoadIndex: op2 holds OptionalIndexFlag; op1 is not used.
	shapeLoadIndex

	// shapeLocal: op1 is a local slot.
	shapeLocal

	// shapeArg: op1 is an argument index.
	shapeArg

	// shapeCapture: op1 is a capture index.
	shapeCapture

	// shapeGlobal: op1 is a global index of the package of the function.
	shapeGlobal

	// shapePkgGlobal: op1 is a global index of the package that op2 names, an index
	// into the Deps of the package of the function that runs the instruction.
	shapePkgGlobal
)

// opInfo is what the disassembler knows about an opcode.
type opInfo struct {
	// name is the mnemonic: the name of the constant without the Op prefix.
	name  string
	shape operandShape
}

// opInfos is indexed by opcode. An opcode is known to the disassembler, and to
// OpCode.String, only if its entry has a name and a shape; a test iterates over
// the enum to make sure that every opcode is.
var opInfos = [...]opInfo{
	OpNop:                  {"Nop", shapeNone},
	OpJump:                 {"Jump", shapeJump},
	OpJumpIfTrue:           {"JumpIfTrue", shapeJump},
	OpJumpIfFalse:          {"JumpIfFalse", shapeJump},
	OpDup:                  {"Dup", shapeNone},
	OpPop:                  {"Pop", shapeNumber},
	OpCall:                 {"Call", shapeCall},
	OpNil:                  {"Nil", shapeNone},
	OpNewClosure:           {"NewClosure", shapeNewClosure},
	OpNewInt:               {"NewInt", shapeNumber},
	OpNewBool:              {"NewBool", shapeBool},
	OpNewMap:               {"NewMap", shapeNone},
	OpNewArray:             {"NewArray", shapeNone},
	OpLoadGlobal:           {"LoadGlobal", shapeGlobal},
	OpLoadPkgGlobal:        {"LoadPkgGlobal", shapePkgGlobal},
	OpLoadLocal:            {"LoadLocal", shapeLocal},
	OpLoadLocalDeref:       {"LoadLocalDeref", shapeLocal},
	OpLoadArg:              {"LoadArg", shapeArg},
	OpLoadArgDeref:         {"LoadArgDeref", shapeArg},
	OpLoadCapture:          {"LoadCapture", shapeCapture},
	OpLoadCaptureBox:       {"LoadCaptureBox", shapeCapture},
	OpLoadLiteral:          {"LoadLiteral", shapeLoadLiteral},
	OpEvalBinOp:            {"EvalBinOp", shapeBinOp},
	OpNot:                  {"Not", shapeNone},
	OpUnaryMinus:           {"UnaryMinus", shapeNone},
	OpMapPutNoPop:          {"MapPutNoPop", shapeNone},
	OpLoadIndex:            {"LoadIndex", shapeLoadIndex},
	OpArrayAppendNoPop:     {"ArrayAppendNoPop", shapeNone},
	OpArrayExpandElemNoPop: {"ArrayExpandElemNoPop", shapeNone},
	OpRet:                  {"Ret", shapeNumber},
	OpStoreLocal:           {"StoreLocal", shapeLocal},
	OpStoreLocalDeref:      {"StoreLocalDeref", shapeLocal},
	OpStoreArg:             {"StoreArg", shapeArg},
	OpStoreArgDeref:        {"StoreArgDeref", shapeArg},
	OpStoreGlobal:          {"StoreGlobal", shapeGlobal},
	OpStoreCapture:         {"StoreCapture", shapeCapture},
	OpStoreIndex:           {"StoreIndex", shapeNone},
	OpInitCallFrame:        {"InitCallFrame", shapeNumber},
	OpMakeIter:             {"MakeIter", shapeNone},
	OpBeginTry:             {"BeginTry", shapeTry},
	OpEndTry:               {"EndTry", shapeJump},
	OpSwap:                 {"Swap", shapeNumber},
	OpThrow:                {"Throw", shapeNone},
	OpDefer:                {"Defer", shapeNone},
	OpSlice:                {"Slice", shapeNone},
	OpIterYield:            {"IterYield", shapeNumber},
	OpIterRet:              {"IterRet", shapeNumber},
	OpNewIter:              {"NewIter", shapeNewIter},
	OpLiftArg:              {"LiftArg", shapeArg},
	OpInitLocal:            {"InitLocal", shapeLocal},
	OpInitLiftedLocal:      {"InitLiftedLocal", shapeLocal},
	OpInitGlobal:           {"InitGlobal", shapeGlobal},
	OpBeginTryIs:           {"BeginTryIs", shapeTry},
	OpMatchList:            {"MatchList", shapeMatch},
	OpMatchMap:             {"MatchMap", shapeMatch},
	OpMatchKey:             {"MatchKey", shapeNone},
	OpBreak:                {"Break", shapeNone},
}

// opInfoOf returns the entry of op in opInfos. ok is false when op has no
// complete entry, which is the case of a value that is not in the enum and of
// an opcode that was added without one.
func opInfoOf(op OpCode) (info opInfo, ok bool) {
	if int(op) >= len(opInfos) {
		return opInfo{}, false
	}
	info = opInfos[op]
	return info, info.name != "" && info.shape != shapeUnknown
}

// String returns the mnemonic of the opcode: the name of its constant without
// the Op prefix, "LoadLocal" for OpLoadLocal. A value that is not an opcode is
// "OpCode(n)".
func (op OpCode) String() string {
	info, ok := opInfoOf(op)
	if !ok {
		return fmt.Sprintf("OpCode(%d)", byte(op))
	}
	return info.name
}

// binOpNames is indexed by Op, the operator that OpEvalBinOp carries (and the
// one the interpreter uses for OpUnaryMinus).
var binOpNames = [...]string{
	OpUMinus: "UMinus",
	OpAdd:    "Add",
	OpSub:    "Sub",
	OpMult:   "Mult",
	OpDiv:    "Div",
	OpMod:    "Mod",
	OpLT:     "LT",
	OpLE:     "LE",
	OpGT:     "GT",
	OpGE:     "GE",
	OpEq:     "Eq",
	OpNE:     "NE",
	OpMatch:  "Match",
	OpIs:     "Is",
}

// binOpName returns the name of the operator: the name of its constant without
// the Op prefix, "Add" for OpAdd. ok is false for a value that is not an
// operator.
func binOpName(op Op) (name string, ok bool) {
	if int(op) >= len(binOpNames) {
		return "", false
	}
	name = binOpNames[op]
	return name, name != ""
}

// String returns the name of the operator, "Add" for OpAdd. A value that is not
// an operator is "Op(n)".
func (op Op) String() string {
	name, ok := binOpName(op)
	if !ok {
		return fmt.Sprintf("Op(%d)", byte(op))
	}
	return name
}

// MaxDisasmCount is the most lines that Disassemble returns. A window that is
// larger is cut to it, which keeps a request for an absurd number of
// instructions from allocating without bound. A caller that wants more pages
// through the function with from.
const MaxDisasmCount = 1 << 16

// maxDisasmStringChars is the number of characters of a string literal that the
// comment of a LoadLiteral shows; a longer string is cut and ends with an
// ellipsis.
const maxDisasmStringChars = 40

// disasmGlobalPackage is the name of the builtin package whose names every
// package sees without a qualifier.
const disasmGlobalPackage = "$global"

// DisasmOptions configures Disassemble. The zero value is valid.
type DisasmOptions struct {
	// Original, when not nil, is asked for the instruction that a breakpoint
	// replaced at ip of fn: the one PatchBreak returned. It returns ok false when
	// ip is not patched. It is consulted only for the ips that hold an OpBreak,
	// never for any other.
	Original func(fn *Fn, ip int) (Instr, bool)
}

// DisasmLine is one disassembled instruction, or a filler for an ip outside the
// function.
type DisasmLine struct {
	// IP is the index of the instruction in the function.
	IP int

	// Valid is false for an ip outside the function, which has no instruction.
	// Every other field but IP is then zero.
	Valid bool

	// Instr is the instruction the line shows: at a patched site, the original
	// when DisasmOptions.Original knows it.
	Instr Instr

	// Patched is true when the function's bytecode holds an OpBreak at IP. The
	// line shows the original instruction all the same, if it is known.
	Patched bool

	// Mnemonic is the name of the opcode, "LoadLocal".
	Mnemonic string

	// Operands is the operands decoded, as text: "0", "3, 2", "Add", "-> 0042",
	// "1, 1, expand". It is empty for an instruction that uses none.
	Operands string

	// Comment is the symbolic reading of the operands, without the "; " that
	// introduces it in text: the name of a variable, the value of a literal, the
	// name of a function. It is empty when there is nothing to add, and "?" when
	// an operand does not refer to anything.
	Comment string

	// HasLoc is true when the function's position table has an entry that starts
	// at IP; File, Line, Col and Stmt are then the entry's. Most instructions have
	// none: an entry covers the instructions up to the next one. The entries of
	// code the compiler synthesized have an empty File and Line 0.
	HasLoc bool
	File   string
	Line   int
	Col    int

	// Stmt is true when IP is the first instruction of a statement. Col is set
	// then.
	Stmt bool
}

// String formats the line as the Disassembly pane shows it: the ip as at least
// four lowercase hex digits, the mnemonic, the operands, and the comment after a
// semicolon when there is one. The columns are padded to the widths of the IL
// mockup in specs/debugger.md, and the line has no trailing spaces:
//
//	0014  LoadLocal     0        ; n
//	0018  Call          1, 1
//
// The source location is not part of the text. A line with Valid false is the
// ip and "<invalid>".
func (l DisasmLine) String() string {
	if !l.Valid {
		return fmt.Sprintf("%04x  <invalid>", l.IP)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%04x  %-13s %-8s", l.IP, l.Mnemonic, l.Operands)
	if l.Comment != "" {
		sb.WriteString(" ; ")
		sb.WriteString(l.Comment)
	}
	return strings.TrimRight(sb.String(), " ")
}

// Disassemble decodes the instructions of fn at the ips from to from+count-1 and
// returns exactly one line for each of them. An ip below 0, or past the last
// instruction, has a line with Valid false: the filler a client of the
// debugger shows for an offset that is outside the function. A count of zero or
// less returns an empty slice. A count above MaxDisasmCount is cut to it. It
// never panics because of its arguments: not for any from or count, for a nil
// fn, for a function that has no debug table, nor for an operand that does not
// index anything, which is printed as the raw number with a "?" comment.
//
// The operands are decoded as the interpreter reads them, and symbolized with
// the tables the compiler recorded:
//
//   - A local, argument or capture instruction is commented with the variable's
//     name from the function's debug table. A local slot is named by the
//     variable of that slot (the compiler never reuses a slot; if a table had
//     two, the one in scope at the ip wins, then the one that comes into scope
//     next, which is how the store that declares a variable is named). A slot
//     with no named variable is a compiler temporary, "$local<N>". An argument
//     index past the declared parameters is "args[N]".
//   - A global is named by the package's debug table.
//   - A literal reference shows the value: a string quoted and cut at 40
//     characters, a number or a boolean as written, "nil", a Bag3l function or a
//     native function by name, qualified with its package (the last element of
//     the path) when it is not in the package of fn or in $global, and any other
//     value as "<Type>". The literal is looked up in the Deps of fn's package,
//     by object.
//   - A jump target is the absolute ip in the format of the ip column, "-> 0042".
//     The handler of a BeginTry or BeginTryIs is shown the same way, followed by
//     the number of entries that its try statement pushed before it: "-> 0042, 1".
//   - A call is "narg, nret", followed by "expand" when the last argument is
//     expanded.
//   - A MatchList or MatchMap is the number of elements, followed by "open" when
//     more of them are allowed: "2, open".
//
// Source locations are only those of the entries of the position table that start
// at the ip.
//
// opts.Original supplies the instruction a breakpoint replaced, so that a patched
// site is shown as the original (Patched is set on the line). Without it, or when
// it does not know the site, the line is a "Break".
//
// Disassemble reads the current bytecode of fn (Fn.Instrs), which a debugger
// patches in place, and tables that never change once the function is compiled.
// Call it while the world is stopped, from a Debugger hook, or before Run, when
// breakpoints can be patched at the same time.
func Disassemble(fn *Fn, from, count int, opts DisasmOptions) []DisasmLine {
	if count <= 0 {
		return []DisasmLine{}
	}
	count = min(count, MaxDisasmCount)

	d := newDisassembler(fn, opts)
	lines := make([]DisasmLine, count)
	for i := range lines {
		ip := from + i
		if i > 0 && ip < from {
			// from + i overflowed. Nothing past the largest int exists.
			ip = math.MaxInt
		}
		lines[i] = d.Line(ip)
	}
	return lines
}

// disassembler decodes the instructions of one function. It reads the function's
// debug tables the first time a line needs them, and remembers what it worked
// out, so Disassemble does it once per call and not once per line.
type disassembler struct {
	fn       *Fn
	pkg      *CompiledPackage
	instrs   []Instr
	original func(fn *Fn, ip int) (Instr, bool)

	info         *FnDebugInfo
	localsBySlot map[int][]LocalInfo
	locs         []LocationInfo
	locsRead     bool
	globals      map[*CompiledPackage][]GlobalInfo
	fnNames      map[*Fn]string
	symbols      map[*CompiledPackage]map[int]string
}

func newDisassembler(fn *Fn, opts DisasmOptions) *disassembler {
	d := &disassembler{
		fn:       fn,
		original: opts.Original,
		fnNames:  make(map[*Fn]string),
		symbols:  make(map[*CompiledPackage]map[int]string),
		globals:  make(map[*CompiledPackage][]GlobalInfo),
	}
	if fn != nil {
		d.pkg = fn.Pkg()
		d.instrs = fn.Instrs()
	}
	return d
}

// Line decodes the instruction at ip, or returns the filler line if there is
// none.
func (d *disassembler) Line(ip int) DisasmLine {
	line := DisasmLine{IP: ip}
	if ip < 0 || ip >= len(d.instrs) {
		return line
	}
	line.Valid = true

	in := d.instrs[ip]
	if in.Op() == OpBreak {
		line.Patched = true
		if d.original != nil {
			orig, ok := d.original(d.fn, ip)
			if ok {
				in = orig
			}
		}
	}
	line.Instr = in
	line.Mnemonic, line.Operands, line.Comment = d.decode(in, ip)
	d.locate(&line)
	return line
}

// decode applies the rule of the instruction's opcode to its operands. ip is
// where the instruction is, which a rule that looks at the function's tables
// needs.
func (d *disassembler) decode(in Instr, ip int) (mnemonic, operands, comment string) {
	info, ok := opInfoOf(in.Op())
	if !ok {
		return in.Op().String(), fmt.Sprintf("%d, %d", in.Op1(), in.Op2()), "unknown opcode"
	}
	mnemonic = info.name
	op1, op2 := in.Op1(), in.Op2()

	switch info.shape {
	case shapeNone:

	case shapeNumber:
		operands = strconv.FormatUint(uint64(op1), 10)

	case shapeBool:
		operands = strconv.FormatUint(uint64(op1), 10)
		comment = strconv.FormatBool(op1 != 0)

	case shapeJump:
		operands = fmt.Sprintf("-> %04x", op1)
		if uint64(op1) >= uint64(len(d.instrs)) {
			comment = "?"
		}

	case shapeTry:
		operands = fmt.Sprintf("-> %04x, %d", op1, op2)
		if uint64(op1) >= uint64(len(d.instrs)) {
			comment = "?"
		}

	case shapeCall:
		operands = fmt.Sprintf("%d, %d", op1&CallArgCountMask, op2)
		if op1&CallExpandFlag != 0 {
			operands += ", expand"
		}

	case shapeNewClosure:
		operands = fmt.Sprintf("%d, %d", op1, op2)
		comment = d.fnLiteralComment(op1)

	case shapeNewIter:
		lit := op1 & 0x00ffffff
		operands = fmt.Sprintf("%d, %d, %d", lit, op2, op1>>24)
		comment = d.fnLiteralComment(lit)

	case shapeLoadLiteral:
		operands = fmt.Sprintf("%d, %d", op1, op2)
		comment = d.literalComment(op1, op2)

	case shapeBinOp:
		// The interpreter converts op1 to an Op, which keeps its low 8 bits only.
		// An operand that does not fit is shown as it is.
		name, ok := "", false
		if op1 <= math.MaxUint8 {
			name, ok = binOpName(Op(op1))
		}
		if ok {
			operands = name
		} else {
			operands = strconv.FormatUint(uint64(op1), 10)
			comment = "?"
		}

	case shapeMatch:
		operands = strconv.FormatUint(uint64(op1), 10)
		if op2 != 0 {
			operands += ", open"
		}

	case shapeLoadIndex:
		var flags []string
		if op2&OptionalIndexFlag != 0 {
			flags = append(flags, "optional")
		}
		rest := op2 &^ OptionalIndexFlag
		if rest != 0 {
			flags = append(flags, fmt.Sprintf("0x%x", rest))
		}
		operands = strings.Join(flags, ", ")

	case shapeLocal:
		operands = strconv.FormatUint(uint64(op1), 10)
		comment = d.localName(op1, ip)

	case shapeArg:
		operands = strconv.FormatUint(uint64(op1), 10)
		comment = d.argName(op1)

	case shapeCapture:
		operands = strconv.FormatUint(uint64(op1), 10)
		comment = d.captureName(op1)

	case shapeGlobal:
		operands = strconv.FormatUint(uint64(op1), 10)
		comment = d.globalName(d.pkg, op1)

	case shapePkgGlobal:
		operands = fmt.Sprintf("%d, %d", op1, op2)
		comment = d.pkgGlobalComment(op1, op2)
	}
	return mnemonic, operands, comment
}

// locate sets the source location of line, if the position table has an entry
// that starts at its ip.
func (d *disassembler) locate(line *DisasmLine) {
	if !d.locsRead {
		d.locs = d.fn.Locations()
		d.locsRead = true
	}
	i, found := slices.BinarySearchFunc(d.locs, line.IP, func(l LocationInfo, ip int) int {
		return cmp.Compare(l.IP, ip)
	})
	if !found {
		return
	}
	loc := d.locs[i]
	line.HasLoc = true
	line.File = loc.File
	line.Line = loc.Line
	line.Col = loc.Col
	line.Stmt = loc.Stmt
}

func (d *disassembler) debugInfo() *FnDebugInfo {
	if d.info == nil {
		info := d.fn.DebugInfo()
		d.info = &info
	}
	return d.info
}

// localName names the local variable in slot, for the instruction at ip. Slots
// are never reused within a function, so a slot has at most one variable in the
// debug table and its name is the answer. If the table did hold several for the
// slot, the one in scope at ip would be, and failing that the one that comes into
// scope right after ip, which is how the store that declares a variable is
// named: its scope starts at the next instruction. A slot that holds no named
// variable is a temporary the compiler made, and gets "$local<slot>". A slot
// that the function does not have is "?".
func (d *disassembler) localName(slot uint32, ip int) string {
	info := d.debugInfo()
	if uint64(slot) >= uint64(info.NumLocals) {
		return "?"
	}
	if d.localsBySlot == nil {
		d.localsBySlot = make(map[int][]LocalInfo)
		for _, l := range info.Locals {
			d.localsBySlot[l.Slot] = append(d.localsBySlot[l.Slot], l)
		}
	}
	vars := d.localsBySlot[int(slot)]
	if len(vars) == 0 {
		return fmt.Sprintf("$local%d", slot)
	}

	var next *LocalInfo
	for i := range vars {
		v := &vars[i]
		if v.ScopeStart <= ip && ip < v.ScopeEnd {
			return v.Name
		}
		if v.ScopeStart >= ip && (next == nil || v.ScopeStart < next.ScopeStart) {
			next = v
		}
	}
	if next != nil {
		return next.Name
	}
	return vars[0].Name
}

// argName names the parameter at index idx. An index past the declared
// parameters, which only the extra arguments of a call have, is "args[idx]".
func (d *disassembler) argName(idx uint32) string {
	for _, p := range d.debugInfo().Params {
		if uint64(idx) == uint64(p.Index) {
			return p.Name
		}
	}
	return fmt.Sprintf("args[%d]", idx)
}

// captureName names the variable the function captured at index idx.
func (d *disassembler) captureName(idx uint32) string {
	for _, c := range d.debugInfo().Captures {
		if uint64(idx) == uint64(c.Index) {
			return c.Name
		}
	}
	return "?"
}

// globalName names the global variable of pkg at index idx.
func (d *disassembler) globalName(pkg *CompiledPackage, idx uint32) string {
	if pkg == nil {
		return "?"
	}
	globals, ok := d.globals[pkg]
	if !ok {
		globals = pkg.DebugInfo().Globals
		d.globals[pkg] = globals
	}
	i, found := slices.BinarySearchFunc(globals, int(idx), func(g GlobalInfo, idx int) int {
		return cmp.Compare(g.Index, idx)
	})
	if !found {
		return "?"
	}
	return globals[i].Name
}

// pkgGlobalComment names the variable that a LoadPkgGlobal pushes. The package is
// the one the instruction's second operand names in the function's own Deps.
func (d *disassembler) pkgGlobalComment(idx uint32, dep uint16) string {
	if d.pkg == nil || int(dep) >= len(d.pkg.Deps) {
		return "?"
	}
	target := d.pkg.Deps[dep]
	name := d.globalName(target, idx)
	if name == "?" {
		return name
	}
	return d.qualify(target, name)
}

// fnName returns the display name of f, as stack traces show it.
func (d *disassembler) fnName(f *Fn) string {
	name, ok := d.fnNames[f]
	if !ok {
		name = f.DebugInfo().Name
		d.fnNames[f] = name
	}
	if name == "" {
		return "?"
	}
	return name
}

// fnLiteralComment names the function that a NewClosure or NewIter makes a value
// of: literal lit of the package of the function that runs the instruction.
func (d *disassembler) fnLiteralComment(lit uint32) string {
	if d.pkg == nil || uint64(lit) >= uint64(len(d.pkg.Literals)) {
		return "?"
	}
	f, ok := d.pkg.Literals[lit].(*Fn)
	if !ok || f == nil {
		return "?"
	}
	return d.fnName(f)
}

// literalComment describes the value a LoadLiteral pushes. The package is the one
// the instruction's second operand names in the function's own Deps.
func (d *disassembler) literalComment(lit uint32, dep uint16) string {
	if d.pkg == nil || int(dep) >= len(d.pkg.Deps) {
		return "?"
	}
	target := d.pkg.Deps[dep]
	if target == nil || uint64(lit) >= uint64(len(target.Literals)) {
		return "?"
	}
	return d.describeLiteral(target, int(lit))
}

// describeLiteral describes literal lit of pkg for a comment.
func (d *disassembler) describeLiteral(pkg *CompiledPackage, lit int) string {
	switch v := pkg.Literals[lit].(type) {
	case nil:
		return "nil"

	case String:
		return disasmQuote(v.String())

	case Int, Float, Bool:
		return v.String()

	case *Fn:
		if v == nil {
			return "nil"
		}
		return d.qualify(pkg, d.fnName(v))

	case *NativeFn:
		if v == nil {
			return "nil"
		}
		// The name a program uses for it, which is what the package exports it as:
		// the Go name of the function (NativeFn.Name) is what a stack trace shows,
		// and is not what the program says. It is the fallback for a function that
		// the package does not export.
		name, ok := d.symbolOf(pkg, lit)
		if !ok {
			return v.Name()
		}
		return d.qualify(pkg, name)

	default:
		return "<" + v.Type().String() + ">"
	}
}

// symbolOf returns the name that pkg exports its literal lit under (an entry of
// pkg.Symbols). ok is false if it is not exported. A literal exported under more
// than one name is reported under the first in alphabetical order.
func (d *disassembler) symbolOf(pkg *CompiledPackage, lit int) (name string, ok bool) {
	names, ok := d.symbols[pkg]
	if !ok {
		names = make(map[int]string, len(pkg.Symbols))
		for symbol, index := range pkg.Symbols {
			prev, taken := names[index]
			if !taken || symbol < prev {
				names[index] = symbol
			}
		}
		d.symbols[pkg] = names
	}
	name, ok = names[lit]
	return name, ok
}

// qualify prefixes name with the package it is in, the last element of the
// package's path as the program writes it (`hex.encode`, `greet.hello`). The
// functions of the function's own package and of $global, which every package
// sees without a qualifier, are not prefixed.
func (d *disassembler) qualify(pkg *CompiledPackage, name string) string {
	if pkg == d.pkg || pkg.Name == "" || pkg.Name == disasmGlobalPackage {
		return name
	}
	return path.Base(pkg.Name) + "." + name
}

// disasmQuote returns s as a Go-style quoted string, which is one line whatever s
// holds. A string of more than maxDisasmStringChars characters is cut to that
// many, and an ellipsis follows the closing quote.
func disasmQuote(s string) string {
	cut := false
	chars := 0
	for i := range s {
		if chars == maxDisasmStringChars {
			s = s[:i]
			cut = true
			break
		}
		chars++
	}
	q := strconv.Quote(s)
	if cut {
		q += "…"
	}
	return q
}
