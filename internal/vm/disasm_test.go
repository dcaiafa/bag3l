package vm_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"math"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The tests in this file are of the disassembler on code that is built by hand
// with the Emitter, which can say what the compiler never does: an opcode it does
// not emit, an operand that indexes nothing, a function with no debug table. The
// tests of the code the compiler makes are in tests/disasm_test.go.

// noPos is the position of the instructions emitted here. The position table is
// not what these tests are about.
var noPos token.Pos

// instrSpec is an instruction to emit.
type instrSpec struct {
	op  vm.OpCode
	op1 uint32
	op2 uint16
}

func ins(op vm.OpCode, op1 uint32, op2 uint16) instrSpec {
	return instrSpec{op: op, op1: op1, op2: op2}
}

// bareFn returns a function that holds the instructions and has no debug table:
// no kind, no parameters, no locals, no captures. The instructions are not
// checked, which is the point: the compiler does not emit most of what is made
// here, so the function is not completed (PopFn would compute its stack bound,
// and panic on a sequence that underflows).
func bareFn(specs ...instrSpec) *vm.Fn {
	e := vm.NewEmitter()
	idx := e.NewFn("bare")
	e.PushFn(idx)
	for _, s := range specs {
		e.Emit(noPos, s.op, s.op1, s.op2)
	}
	return e.ToCompiledPackage().Literals[idx].(*vm.Fn)
}

// enumNames returns the names of the constants of the enum of type typeName that
// the Go file declares, in order: the const block whose first constant is
// declared `Name typeName = iota`. The constant at index i has the value i.
func enumNames(t *testing.T, file, typeName string) []string {
	t.Helper()

	parsed, err := parser.ParseFile(gotoken.NewFileSet(), file, nil, 0)
	require.NoError(t, err)

	for _, decl := range parsed.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != gotoken.CONST || len(gen.Specs) == 0 {
			continue
		}
		first := gen.Specs[0].(*ast.ValueSpec)
		ident, ok := first.Type.(*ast.Ident)
		if !ok || ident.Name != typeName {
			continue
		}

		var names []string
		for i, spec := range gen.Specs {
			value := spec.(*ast.ValueSpec)
			require.Len(t, value.Names, 1, "%s: a constant of the enum", file)
			if i > 0 {
				require.Nil(t, value.Type, "%s: %s does not repeat the iota", file, value.Names[0].Name)
				require.Empty(t, value.Values, "%s: %s does not repeat the iota", file, value.Names[0].Name)
			}
			names = append(names, value.Names[0].Name)
		}
		return names
	}
	require.FailNow(t, "no enum", "%s declares no constants of type %s", file, typeName)
	return nil
}

// Every opcode has a name, which is the name of its constant without the Op
// prefix. The names are checked against the source of the enum, so that an opcode
// added to it without an entry in the disassembler's table is found wherever in
// the enum it was added. This is the fourth place that a new opcode touches (see
// CLAUDE.md).
func TestOpCodeNamesCoverTheEnum(t *testing.T) {
	names := enumNames(t, "instr.go", "OpCode")
	require.Equal(t, "OpNop", names[0])
	require.Equal(t, "OpBreak", names[vm.OpBreak], "the source and the enum agree")

	seen := map[string]bool{}
	for i, name := range names {
		require.True(t, strings.HasPrefix(name, "Op"), "%s", name)
		want := strings.TrimPrefix(name, "Op")

		got := vm.OpCode(i).String()
		require.Equal(t, want, got,
			"opcode %d, %s, has no name: add it to opInfos in disasm.go", i, name)
		require.False(t, seen[got], "two opcodes are called %s", got)
		seen[got] = true
	}

	// A value past the enum has no name.
	past := len(names)
	require.Equal(t, fmt.Sprintf("OpCode(%d)", past), vm.OpCode(past).String())
	require.Equal(t, "OpCode(255)", vm.OpCode(255).String())
}

// The operators have names too, EvalBinOp's operand.
func TestOperatorNamesCoverTheEnum(t *testing.T) {
	names := enumNames(t, "vm.go", "Op")
	require.Equal(t, "OpUMinus", names[0])
	require.Equal(t, "OpNE", names[vm.OpNE], "the source and the enum agree")

	seen := map[string]bool{}
	for i, name := range names {
		require.True(t, strings.HasPrefix(name, "Op"), "%s", name)
		want := strings.TrimPrefix(name, "Op")

		got := vm.Op(i).String()
		require.Equal(t, want, got,
			"operator %d, %s, has no name: add it to binOpNames in disasm.go", i, name)
		require.False(t, seen[got], "two operators are called %s", got)
		seen[got] = true

		// The disassembly of an EvalBinOp names it, with nothing to add.
		line := vm.Disassemble(bareFn(ins(vm.OpEvalBinOp, uint32(i), 0)), 0, 1, vm.DisasmOptions{})[0]
		require.Equal(t, want, line.Operands, "operator %s", name)
		require.Empty(t, line.Comment, "operator %s", name)
	}

	past := len(names)
	require.Equal(t, fmt.Sprintf("Op(%d)", past), vm.Op(past).String())
}

// Every opcode has a rule that disassembles it, and the rule is that of its own
// name: the disassembly of an instruction with that opcode has its mnemonic and is
// not the one of an opcode the disassembler does not know.
func TestEveryOpcodeHasADisassemblyRule(t *testing.T) {
	for i, name := range enumNames(t, "instr.go", "OpCode") {
		line := vm.Disassemble(bareFn(ins(vm.OpCode(i), 0, 0)), 0, 1, vm.DisasmOptions{})[0]
		require.True(t, line.Valid, "%s", name)
		require.Equal(t, strings.TrimPrefix(name, "Op"), line.Mnemonic, "%s", name)
		require.NotEqual(t, "unknown opcode", line.Comment,
			"%s has no disassembly rule: give it a shape in opInfos in disasm.go", name)
	}
}

// A value that is not an opcode is disassembled, and shown for what it is.
func TestDisassembleUnknownOpcode(t *testing.T) {
	line := vm.Disassemble(bareFn(ins(vm.OpCode(250), 7, 9)), 0, 1, vm.DisasmOptions{})[0]
	require.True(t, line.Valid)
	require.Equal(t, "OpCode(250)", line.Mnemonic)
	require.Equal(t, "7, 9", line.Operands)
	require.Equal(t, "unknown opcode", line.Comment)
	require.False(t, line.Patched)
}

// ruleCase is an instruction and what its disassembly says.
type ruleCase struct {
	ins      instrSpec
	mnemonic string
	operands string
	comment  string
}

func syntheticNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	return nil, nil
}

func syntheticExported(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	return nil, nil
}

func syntheticUnexported(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	return nil, nil
}

// Each opcode is decoded as the interpreter reads its operands, and symbolized
// with the tables of the function and of its package. The cases are the
// instructions of one function, built with its tables, in the order below. Every
// shape of operand of the instruction set has a case, and so has every way an
// operand can fail to index anything.
func TestDisassembleRules(t *testing.T) {
	// The package util, which the function's package depends on: a function, a
	// native function that it exports, and one that it does not.
	eu := vm.NewEmitter()
	helper := eu.NewFn("helper")
	eu.PushFn(helper)
	eu.Emit(noPos, vm.OpInitCallFrame, 0, 0)
	eu.Emit(noPos, vm.OpRet, 0, 0)
	eu.PopFn()
	exported := eu.AddLiteral(vm.NewNativeFn(syntheticExported))
	hidden := eu.AddLiteral(vm.NewNativeFn(syntheticUnexported))
	util := eu.ToCompiledPackage()
	util.Name = "example.com/m/util"
	util.Symbols = map[string]int{"helper": helper, "exported": exported}
	eu.DeclareGlobal("version", 2, noPos)

	// The package $global, whose names are not qualified.
	eg := vm.NewEmitter()
	length := eg.AddLiteral(vm.NewNativeFn(syntheticNative))
	global := eg.ToCompiledPackage()
	global.Name = "$global"
	global.Builtin = true
	global.Symbols = map[string]int{"len": length}

	// The package of the function.
	e := vm.NewEmitter()
	inner := e.NewFn("inner")
	e.PushFn(inner)
	e.Emit(noPos, vm.OpInitCallFrame, 0, 0)
	e.Emit(noPos, vm.OpRet, 0, 0)
	e.PopFn()
	own := e.AddLiteral(vm.NewNativeFn(syntheticNative))

	text := e.AddLiteral(vm.NewString("notes.txt"))
	escaped := e.AddLiteral(vm.NewString("tab\t, newline\n, quote\" and \\"))
	empty := e.AddLiteral(vm.NewString(""))
	forty := e.AddLiteral(vm.NewString(strings.Repeat("a", 40)))
	fortyOne := e.AddLiteral(vm.NewString(strings.Repeat("a", 40) + "b"))
	// 41 characters of 2 bytes each: the cut is on a character, not on a byte.
	accented := e.AddLiteral(vm.NewString(strings.Repeat("é", 41)))
	// Invalid UTF-8 is escaped, and counts a byte for a character.
	invalid := e.AddLiteral(vm.NewString("a\xffb"))
	integer := e.AddLiteral(vm.NewInt(70000))
	negative := e.AddLiteral(vm.NewInt(-5))
	float := e.AddLiteral(vm.NewFloat(1.5))
	yes := e.AddLiteral(vm.True)
	no := e.AddLiteral(vm.False)
	nothing := e.AddLiteral(nil)
	list := e.AddLiteral(vm.NewList())

	pkg := e.ToCompiledPackage()
	pkg.Name = "main/synthetic"
	pkg.Deps = []*vm.CompiledPackage{pkg, util, global}
	e.DeclareGlobal("counter", 0, noPos)
	e.DeclareGlobal("label", 3, noPos)

	// The function: two parameters, one of them lifted; two named locals and a
	// temporary; one capture. Its table says so, and the code is the cases.
	main := e.NewFn("main")
	e.PushFn(main)
	e.DescribeFn(vm.FnDesc{Kind: vm.FnKindFunc, NumLocals: 4})
	e.DeclareParam("a", 0, false, noPos)
	e.DeclareParam("b", 1, true, noPos)
	e.DeclareCapture("up", 0, vm.VarOrigin{Kind: vm.OriginLocal, Index: 0})
	e.BeginBlock()
	e.BeginBlock()
	e.DeclareLocal("first", 0, false, noPos)
	e.DeclareLocal("third", 2, true, noPos)
	// Slot 1 is a temporary, and has no entry. Slot 3 has none either, as slots
	// past the declared ones do, but it is within NumLocals.

	cases := []ruleCase{
		// No operands. The ones that the instruction does not use are not shown.
		{ins(vm.OpNop, 0, 0), "Nop", "", ""},
		{ins(vm.OpDup, 5, 6), "Dup", "", ""},
		{ins(vm.OpNil, 0, 0), "Nil", "", ""},
		{ins(vm.OpNewMap, 0, 0), "NewMap", "", ""},
		{ins(vm.OpNewArray, 0, 0), "NewArray", "", ""},
		{ins(vm.OpNot, 0, 0), "Not", "", ""},
		{ins(vm.OpUnaryMinus, 0, 0), "UnaryMinus", "", ""},
		{ins(vm.OpMapPutNoPop, 0, 0), "MapPutNoPop", "", ""},
		{ins(vm.OpArrayAppendNoPop, 0, 0), "ArrayAppendNoPop", "", ""},
		{ins(vm.OpArrayExpandElemNoPop, 0, 0), "ArrayExpandElemNoPop", "", ""},
		{ins(vm.OpStoreIndex, 0, 0), "StoreIndex", "", ""},
		{ins(vm.OpMakeIter, 0, 0), "MakeIter", "", ""},
		{ins(vm.OpThrow, 0, 0), "Throw", "", ""},
		{ins(vm.OpDefer, 0, 0), "Defer", "", ""},
		{ins(vm.OpSlice, 0, 0), "Slice", "", ""},

		// A plain number: a count, a distance or a value.
		{ins(vm.OpPop, 3, 0), "Pop", "3", ""},
		{ins(vm.OpSwap, 1, 0), "Swap", "1", ""},
		{ins(vm.OpNewInt, 0, 0), "NewInt", "0", ""},
		{ins(vm.OpNewInt, 0xFFFFFFFF, 0), "NewInt", "4294967295", ""},
		{ins(vm.OpInitCallFrame, 12, 0), "InitCallFrame", "12", ""},
		{ins(vm.OpRet, 2, 0), "Ret", "2", ""},
		{ins(vm.OpRet, 0, 0), "Ret", "0", ""},
		{ins(vm.OpIterRet, 0, 0), "IterRet", "0", ""},
		{ins(vm.OpIterYield, 2, 0), "IterYield", "2", ""},

		// A boolean is shown as the number and as the value.
		{ins(vm.OpNewBool, 1, 0), "NewBool", "1", "true"},
		{ins(vm.OpNewBool, 0, 0), "NewBool", "0", "false"},
		{ins(vm.OpNewBool, 7, 0), "NewBool", "7", "true"},

		// Jump targets are absolute ips, in the format of the ip column. One that is
		// not an instruction of the function is flagged.
		{ins(vm.OpJump, 0, 0), "Jump", "-> 0000", ""},
		{ins(vm.OpJumpIfTrue, 3, 0), "JumpIfTrue", "-> 0003", ""},
		{ins(vm.OpJumpIfFalse, 10, 0), "JumpIfFalse", "-> 000a", ""},
		{ins(vm.OpEndTry, 7, 0), "EndTry", "-> 0007", ""},
		{ins(vm.OpJump, 100000, 0), "Jump", "-> 186a0", "?"},
		{ins(vm.OpEndTry, 0xFFFFFFFF, 0), "EndTry", "-> ffffffff", "?"},

		// The entry of a catch clause: the ip of its handler, then the number of
		// entries that its try statement has pushed before it.
		{ins(vm.OpBeginTry, 5, 0), "BeginTry", "-> 0005, 0", ""},
		{ins(vm.OpBeginTryIs, 6, 2), "BeginTryIs", "-> 0006, 2", ""},
		{ins(vm.OpBeginTryIs, 0xFFFFFFFF, 1), "BeginTryIs", "-> ffffffff, 1", "?"},

		// Calls: narg and nret, and the flag that expands the last argument.
		{ins(vm.OpCall, 0, 0), "Call", "0, 0", ""},
		{ins(vm.OpCall, 2, 1), "Call", "2, 1", ""},
		{ins(vm.OpCall, vm.CallExpandFlag|3, 2), "Call", "3, 2, expand", ""},
		{ins(vm.OpCall, vm.CallArgCountMask, 65535), "Call", "2147483647, 65535", ""},

		// A closure and an iterator are made of a function of the package. The
		// iterator also packs the number of values it yields in the top byte.
		{ins(vm.OpNewClosure, uint32(inner), 2), "NewClosure", fmt.Sprintf("%d, 2", inner), "inner"},
		{ins(vm.OpNewClosure, uint32(inner), 0), "NewClosure", fmt.Sprintf("%d, 0", inner), "inner"},
		{ins(vm.OpNewIter, uint32(inner)|3<<24, 2), "NewIter", fmt.Sprintf("%d, 2, 3", inner), "inner"},
		{ins(vm.OpNewIter, uint32(inner)|255<<24, 0), "NewIter", fmt.Sprintf("%d, 0, 255", inner), "inner"},
		{ins(vm.OpNewClosure, 9999, 0), "NewClosure", "9999, 0", "?"},
		{ins(vm.OpNewClosure, uint32(text), 0), "NewClosure", fmt.Sprintf("%d, 0", text), "?"},
		{ins(vm.OpNewIter, 9999|1<<24, 1), "NewIter", "9999, 1, 1", "?"},

		// A literal is the first operand of the package that the second names in the
		// Deps of the function's package, and it is shown as its value. A string is
		// quoted and escaped, and cut at 40 characters.
		{ins(vm.OpLoadLiteral, uint32(text), 0), "LoadLiteral", fmt.Sprintf("%d, 0", text), `"notes.txt"`},
		{ins(vm.OpLoadLiteral, uint32(escaped), 0), "LoadLiteral", fmt.Sprintf("%d, 0", escaped), `"tab\t, newline\n, quote\" and \\"`},
		{ins(vm.OpLoadLiteral, uint32(empty), 0), "LoadLiteral", fmt.Sprintf("%d, 0", empty), `""`},
		{ins(vm.OpLoadLiteral, uint32(forty), 0), "LoadLiteral", fmt.Sprintf("%d, 0", forty), `"` + strings.Repeat("a", 40) + `"`},
		{ins(vm.OpLoadLiteral, uint32(fortyOne), 0), "LoadLiteral", fmt.Sprintf("%d, 0", fortyOne), `"` + strings.Repeat("a", 40) + `"…`},
		{ins(vm.OpLoadLiteral, uint32(accented), 0), "LoadLiteral", fmt.Sprintf("%d, 0", accented), `"` + strings.Repeat("é", 40) + `"…`},
		{ins(vm.OpLoadLiteral, uint32(invalid), 0), "LoadLiteral", fmt.Sprintf("%d, 0", invalid), `"a\xffb"`},
		{ins(vm.OpLoadLiteral, uint32(integer), 0), "LoadLiteral", fmt.Sprintf("%d, 0", integer), "70000"},
		{ins(vm.OpLoadLiteral, uint32(negative), 0), "LoadLiteral", fmt.Sprintf("%d, 0", negative), "-5"},
		{ins(vm.OpLoadLiteral, uint32(float), 0), "LoadLiteral", fmt.Sprintf("%d, 0", float), "1.5"},
		{ins(vm.OpLoadLiteral, uint32(yes), 0), "LoadLiteral", fmt.Sprintf("%d, 0", yes), "true"},
		{ins(vm.OpLoadLiteral, uint32(no), 0), "LoadLiteral", fmt.Sprintf("%d, 0", no), "false"},
		{ins(vm.OpLoadLiteral, uint32(nothing), 0), "LoadLiteral", fmt.Sprintf("%d, 0", nothing), "nil"},
		{ins(vm.OpLoadLiteral, uint32(list), 0), "LoadLiteral", fmt.Sprintf("%d, 0", list), "<List>"},
		// A function is shown by name, with its package when it is another one's. A
		// native function is shown by the name its package exports it under, which is
		// what a program calls it, and the name of its Go function (the one a stack
		// trace has) when it is not exported. The functions of $global are not
		// qualified.
		{ins(vm.OpLoadLiteral, uint32(inner), 0), "LoadLiteral", fmt.Sprintf("%d, 0", inner), "inner"},
		{ins(vm.OpLoadLiteral, uint32(own), 0), "LoadLiteral", fmt.Sprintf("%d, 0", own), "vm_test.syntheticNative"},
		{ins(vm.OpLoadLiteral, uint32(helper), 1), "LoadLiteral", fmt.Sprintf("%d, 1", helper), "util.helper"},
		{ins(vm.OpLoadLiteral, uint32(exported), 1), "LoadLiteral", fmt.Sprintf("%d, 1", exported), "util.exported"},
		{ins(vm.OpLoadLiteral, uint32(hidden), 1), "LoadLiteral", fmt.Sprintf("%d, 1", hidden), "vm_test.syntheticUnexported"},
		{ins(vm.OpLoadLiteral, uint32(length), 2), "LoadLiteral", fmt.Sprintf("%d, 2", length), "len"},
		// The same literal index means another literal in another package.
		{ins(vm.OpLoadLiteral, 0, 0), "LoadLiteral", "0, 0", `"inner"`},
		{ins(vm.OpLoadLiteral, 0, 1), "LoadLiteral", "0, 1", `"helper"`},
		// Neither the literal nor the package is there.
		{ins(vm.OpLoadLiteral, 99999, 0), "LoadLiteral", "99999, 0", "?"},
		{ins(vm.OpLoadLiteral, 0, 3), "LoadLiteral", "0, 3", "?"},
		{ins(vm.OpLoadLiteral, 0, 65535), "LoadLiteral", "0, 65535", "?"},

		// Operators are named. An operand that is not an operator is shown as it is.
		{ins(vm.OpEvalBinOp, uint32(vm.OpUMinus), 0), "EvalBinOp", "UMinus", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpAdd), 0), "EvalBinOp", "Add", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpSub), 0), "EvalBinOp", "Sub", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpMult), 0), "EvalBinOp", "Mult", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpDiv), 0), "EvalBinOp", "Div", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpMod), 0), "EvalBinOp", "Mod", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpLT), 0), "EvalBinOp", "LT", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpLE), 0), "EvalBinOp", "LE", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpGT), 0), "EvalBinOp", "GT", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpGE), 0), "EvalBinOp", "GE", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpEq), 0), "EvalBinOp", "Eq", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpNE), 0), "EvalBinOp", "NE", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpMatch), 0), "EvalBinOp", "Match", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpIs), 0), "EvalBinOp", "Is", ""},
		{ins(vm.OpEvalBinOp, uint32(vm.OpIs)+1, 0), "EvalBinOp", "14", "?"},
		{ins(vm.OpEvalBinOp, 255, 0), "EvalBinOp", "255", "?"},
		// The interpreter would take the low 8 bits of this one, so it is not shown
		// as the operator they make.
		{ins(vm.OpEvalBinOp, 256+uint32(vm.OpAdd), 0), "EvalBinOp", "257", "?"},

		// The test of a length is the number of elements, and says when more of them
		// are allowed.
		{ins(vm.OpMatchList, 2, 0), "MatchList", "2", ""},
		{ins(vm.OpMatchList, 2, 1), "MatchList", "2, open", ""},
		{ins(vm.OpMatchMap, 0, 0), "MatchMap", "0", ""},
		{ins(vm.OpMatchMap, 3, 1), "MatchMap", "3, open", ""},
		{ins(vm.OpMatchKey, 0, 0), "MatchKey", "", ""},

		// An index is optional when op2 says so. Flags that are not known are shown.
		{ins(vm.OpLoadIndex, 0, 0), "LoadIndex", "", ""},
		{ins(vm.OpLoadIndex, 0, vm.OptionalIndexFlag), "LoadIndex", "optional", ""},
		{ins(vm.OpLoadIndex, 0, vm.OptionalIndexFlag|0x2), "LoadIndex", "optional, 0x2", ""},
		{ins(vm.OpLoadIndex, 0, 0x2), "LoadIndex", "0x2", ""},

		// A local is its slot, and is named by the variable of the slot. A slot that
		// has no variable is a temporary of the compiler, and one that the function
		// does not have is not named.
		{ins(vm.OpLoadLocal, 0, 0), "LoadLocal", "0", "first"},
		{ins(vm.OpStoreLocal, 0, 0), "StoreLocal", "0", "first"},
		{ins(vm.OpInitLocal, 0, 0), "InitLocal", "0", "first"},
		{ins(vm.OpLoadLocalDeref, 2, 0), "LoadLocalDeref", "2", "third"},
		{ins(vm.OpStoreLocalDeref, 2, 0), "StoreLocalDeref", "2", "third"},
		{ins(vm.OpInitLiftedLocal, 2, 0), "InitLiftedLocal", "2", "third"},
		{ins(vm.OpLoadLocal, 1, 0), "LoadLocal", "1", "$local1"},
		{ins(vm.OpStoreLocal, 3, 0), "StoreLocal", "3", "$local3"},
		{ins(vm.OpLoadLocal, 4, 0), "LoadLocal", "4", "?"},
		{ins(vm.OpStoreLocalDeref, 99, 0), "StoreLocalDeref", "99", "?"},
		{ins(vm.OpLoadLocal, 0xFFFFFFFF, 0), "LoadLocal", "4294967295", "?"},

		// An argument is named by the parameter at its index. One past the declared
		// parameters is one of the extra arguments of a call.
		{ins(vm.OpLoadArg, 0, 0), "LoadArg", "0", "a"},
		{ins(vm.OpStoreArg, 0, 0), "StoreArg", "0", "a"},
		{ins(vm.OpLoadArgDeref, 1, 0), "LoadArgDeref", "1", "b"},
		{ins(vm.OpStoreArgDeref, 1, 0), "StoreArgDeref", "1", "b"},
		{ins(vm.OpLiftArg, 1, 0), "LiftArg", "1", "b"},
		{ins(vm.OpLoadArg, 2, 0), "LoadArg", "2", "args[2]"},
		{ins(vm.OpStoreArg, 40, 0), "StoreArg", "40", "args[40]"},

		// A capture is named by its index.
		{ins(vm.OpLoadCapture, 0, 0), "LoadCapture", "0", "up"},
		{ins(vm.OpLoadCaptureBox, 0, 0), "LoadCaptureBox", "0", "up"},
		{ins(vm.OpStoreCapture, 0, 0), "StoreCapture", "0", "up"},
		{ins(vm.OpLoadCapture, 1, 0), "LoadCapture", "1", "?"},
		{ins(vm.OpStoreCapture, 0xFFFFFFFF, 0), "StoreCapture", "4294967295", "?"},

		// A global is named by the debug table of the package. A global that the
		// table does not name, the index of which is not necessarily one of the
		// package's, is not.
		{ins(vm.OpLoadGlobal, 0, 0), "LoadGlobal", "0", "counter"},
		{ins(vm.OpStoreGlobal, 0, 0), "StoreGlobal", "0", "counter"},
		{ins(vm.OpInitGlobal, 3, 0), "InitGlobal", "3", "label"},
		{ins(vm.OpLoadGlobal, 1, 0), "LoadGlobal", "1", "?"},
		{ins(vm.OpStoreGlobal, 9999, 0), "StoreGlobal", "9999", "?"},

		// A global of another package is qualified, and named by the table of that
		// package, which is found in the Deps.
		{ins(vm.OpLoadPkgGlobal, 2, 1), "LoadPkgGlobal", "2, 1", "util.version"},
		{ins(vm.OpLoadPkgGlobal, 0, 0), "LoadPkgGlobal", "0, 0", "counter"},
		{ins(vm.OpLoadPkgGlobal, 0, 1), "LoadPkgGlobal", "0, 1", "?"},
		{ins(vm.OpLoadPkgGlobal, 2, 99), "LoadPkgGlobal", "2, 99", "?"},

		// A breakpoint that nothing is asked to replace.
		{ins(vm.OpBreak, 0, 0), "Break", "", ""},

		// An opcode the disassembler does not know.
		{ins(vm.OpCode(200), 1, 2), "OpCode(200)", "1, 2", "unknown opcode"},
	}

	for _, c := range cases {
		e.Emit(noPos, c.ins.op, c.ins.op1, c.ins.op2)
	}
	e.EndBlock()
	e.EndBlock()
	fn := pkg.Literals[main].(*vm.Fn)
	require.Len(t, fn.Instrs(), len(cases))

	lines := vm.Disassemble(fn, 0, len(cases), vm.DisasmOptions{})
	require.Len(t, lines, len(cases))
	for ip, c := range cases {
		line := lines[ip]
		desc := fmt.Sprintf("ip %d: %s %d, %d", ip, c.ins.op, c.ins.op1, c.ins.op2)
		require.True(t, line.Valid, desc)
		require.Equal(t, ip, line.IP, desc)
		require.Equal(t, c.mnemonic, line.Mnemonic, desc)
		require.Equal(t, c.operands, line.Operands, desc)
		require.Equal(t, c.comment, line.Comment, desc)
		require.Equal(t, c.ins.op, line.Instr.Op(), desc)
		require.Equal(t, c.ins.op1, line.Instr.Op1(), desc)
		require.Equal(t, c.ins.op2, line.Instr.Op2(), desc)
		require.Equal(t, c.ins.op == vm.OpBreak, line.Patched, desc)
	}
}

// A slot is one variable, and the name is the variable's. If a debug table did
// hold two for a slot, which the compiler never makes, the one in scope at the
// instruction wins, and failing that the one that comes into scope next, which is
// how the store that declares a variable is named: its scope starts after it.
func TestDisassembleLocalOfASharedSlot(t *testing.T) {
	e := vm.NewEmitter()
	idx := e.NewFn("shared")
	e.PushFn(idx)
	e.DescribeFn(vm.FnDesc{Kind: vm.FnKindFunc, NumLocals: 1})
	e.BeginBlock() // The body.

	e.Emit(noPos, vm.OpLoadLocal, 0, 0) // 0: before either variable.

	e.BeginBlock()
	e.Emit(noPos, vm.OpStoreLocal, 0, 0) // 1: declares x.
	e.DeclareLocal("x", 0, false, noPos) // x is in scope from 2 to 4.
	e.Emit(noPos, vm.OpLoadLocal, 0, 0)  // 2.
	e.Emit(noPos, vm.OpLoadLocal, 0, 0)  // 3.
	e.EndBlock()

	e.BeginBlock()
	e.Emit(noPos, vm.OpStoreLocal, 0, 0) // 4: declares y.
	e.DeclareLocal("y", 0, false, noPos) // y is in scope from 5 to 7.
	e.Emit(noPos, vm.OpLoadLocal, 0, 0)  // 5.
	e.Emit(noPos, vm.OpLoadLocal, 0, 0)  // 6.
	e.EndBlock()

	e.Emit(noPos, vm.OpLoadLocal, 0, 0) // 7: after both.
	e.EndBlock()

	fn := e.ToCompiledPackage().Literals[idx].(*vm.Fn)
	lines := vm.Disassemble(fn, 0, 8, vm.DisasmOptions{})

	var comments []string
	for _, l := range lines {
		comments = append(comments, l.Comment)
	}
	require.Equal(t, []string{
		"x", // Before both: the one that comes into scope next.
		"x", // The store that declares x.
		"x",
		"x",
		"y", // The store that declares y: its scope starts after it.
		"y",
		"y",
		"x", // After both: the first one.
	}, comments)
}

// An ip outside the function is a filler line, whatever the window.
func TestDisassembleFiller(t *testing.T) {
	fn := bareFn(ins(vm.OpDup, 0, 0), ins(vm.OpPop, 1, 0), ins(vm.OpNil, 0, 0))

	check := func(t *testing.T, from, count int, valid ...bool) {
		t.Helper()
		lines := vm.Disassemble(fn, from, count, vm.DisasmOptions{})
		require.Len(t, lines, count)
		require.Len(t, valid, count)
		for i, line := range lines {
			require.Equal(t, from+i, line.IP, "line %d", i)
			require.Equal(t, valid[i], line.Valid, "ip %d", line.IP)
			if line.Valid {
				continue
			}
			// A filler has nothing but its ip.
			require.Equal(t, vm.DisasmLine{IP: from + i}, line, "ip %d", line.IP)
		}
	}

	t.Run("inside", func(t *testing.T) {
		check(t, 0, 3, true, true, true)
		check(t, 1, 1, true)
		check(t, 2, 1, true)
	})
	t.Run("before the start", func(t *testing.T) {
		check(t, -1, 1, false)
		check(t, -3, 3, false, false, false)
		check(t, -2, 4, false, false, true, true)
	})
	t.Run("past the end", func(t *testing.T) {
		check(t, 3, 1, false)
		check(t, 3, 2, false, false)
		check(t, 2, 3, true, false, false)
		check(t, 100, 2, false, false)
	})
	t.Run("both ends", func(t *testing.T) {
		check(t, -2, 7, false, false, true, true, true, false, false)
	})

	t.Run("count of zero or less", func(t *testing.T) {
		for _, count := range []int{0, -1, math.MinInt} {
			lines := vm.Disassemble(fn, 0, count, vm.DisasmOptions{})
			require.NotNil(t, lines)
			require.Empty(t, lines)
		}
	})

	t.Run("extreme arguments", func(t *testing.T) {
		lines := vm.Disassemble(fn, math.MinInt, 3, vm.DisasmOptions{})
		require.Len(t, lines, 3)
		for _, l := range lines {
			require.False(t, l.Valid)
		}
		require.Equal(t, math.MinInt, lines[0].IP)

		// The ips past the largest int do not exist: the window stops growing.
		lines = vm.Disassemble(fn, math.MaxInt, 3, vm.DisasmOptions{})
		require.Len(t, lines, 3)
		for _, l := range lines {
			require.False(t, l.Valid)
			require.Equal(t, math.MaxInt, l.IP)
		}
		lines = vm.Disassemble(fn, math.MaxInt-1, 3, vm.DisasmOptions{})
		require.Equal(t, []int{math.MaxInt - 1, math.MaxInt, math.MaxInt},
			[]int{lines[0].IP, lines[1].IP, lines[2].IP})

		// A count that no caller means is cut.
		lines = vm.Disassemble(fn, 0, math.MaxInt, vm.DisasmOptions{})
		require.Len(t, lines, vm.MaxDisasmCount)
		require.True(t, lines[2].Valid)
		require.False(t, lines[3].Valid)
		require.Len(t, vm.Disassemble(fn, 0, vm.MaxDisasmCount, vm.DisasmOptions{}), vm.MaxDisasmCount)
	})
}

// Disassembling nothing, or a function that has no code, is not an error.
func TestDisassembleWithoutAFunction(t *testing.T) {
	for _, fn := range []*vm.Fn{nil, new(vm.Fn), bareFn()} {
		lines := vm.Disassemble(fn, -1, 4, vm.DisasmOptions{})
		require.Len(t, lines, 4)
		for i, l := range lines {
			require.Equal(t, vm.DisasmLine{IP: i - 1}, l)
		}
	}
}

// A function that has no debug table is disassembled all the same. It can name
// nothing: its operands are shown as numbers, with the comment of an operand that
// indexes nothing, and the arguments, which are past the parameters it does not
// know, are the extra ones of the call.
func TestDisassembleWithoutADebugTable(t *testing.T) {
	fn := bareFn(
		ins(vm.OpLoadLocal, 0, 0),
		ins(vm.OpLoadArg, 0, 0),
		ins(vm.OpLoadCapture, 0, 0),
		ins(vm.OpLoadGlobal, 0, 0),
		ins(vm.OpLoadLiteral, 0, 0),
		ins(vm.OpNewClosure, 0, 0),
		ins(vm.OpNewInt, 3, 0),
	)
	info := fn.DebugInfo()
	require.Equal(t, vm.FnKindUnknown, info.Kind)
	require.Empty(t, info.Params)
	require.Empty(t, info.Locals)

	var got []string
	for _, l := range vm.Disassemble(fn, 0, 7, vm.DisasmOptions{}) {
		got = append(got, l.String())
	}
	require.Equal(t, []string{
		"0000  LoadLocal     0        ; ?",
		"0001  LoadArg       0        ; args[0]",
		"0002  LoadCapture   0        ; ?",
		"0003  LoadGlobal    0        ; ?",
		// The package has no Deps, so the literal cannot be found even if it is
		// there.
		"0004  LoadLiteral   0, 0     ; ?",
		"0005  NewClosure    0, 0     ; ?",
		"0006  NewInt        3",
	}, got)
}

// DisasmLine.String is the layout of the Disassembly pane of specs/debugger.md,
// section 16.1.
func TestDisasmLineString(t *testing.T) {
	line := func(ip int, mnemonic, operands, comment string) vm.DisasmLine {
		return vm.DisasmLine{
			IP:       ip,
			Valid:    true,
			Mnemonic: mnemonic,
			Operands: operands,
			Comment:  comment,
		}
	}

	// The lines of the mockup.
	require.Equal(t, "0014  LoadLocal     0        ; n", line(0x14, "LoadLocal", "0", "n").String())
	require.Equal(t, "0015  LoadLiteral   3, 2     ; len", line(0x15, "LoadLiteral", "3, 2", "len").String())
	require.Equal(t, "0016  LoadLiteral   7, 4     ; str.fields", line(0x16, "LoadLiteral", "7, 4", "str.fields").String())
	require.Equal(t, "0017  LoadLocal     2        ; line", line(0x17, "LoadLocal", "2", "line").String())
	require.Equal(t, "0018  Call          1, 1", line(0x18, "Call", "1, 1", "").String())
	require.Equal(t, "0019  Call          1, 1", line(0x19, "Call", "1, 1", "").String())
	require.Equal(t, "001a  EvalBinOp     Add", line(0x1a, "EvalBinOp", "Add", "").String())

	// Nothing to show after the mnemonic: no trailing spaces.
	require.Equal(t, "0000  Dup", line(0, "Dup", "", "").String())
	// A comment with no operands keeps its column.
	require.Equal(t, "0002  Weird"+strings.Repeat(" ", 18)+"; note", line(2, "Weird", "", "note").String())
	// The ip has four digits at least, in lowercase, and more when it needs them.
	require.Equal(t, "ffff  Dup", line(0xffff, "Dup", "", "").String())
	require.Equal(t, "10000  Dup", line(0x10000, "Dup", "", "").String())
	require.Equal(t, "abcdef  Dup", line(0xabcdef, "Dup", "", "").String())
	// A mnemonic or operands that overflow their column push what follows.
	require.Equal(t, "0003  ArrayExpandElemNoPop 1        ; c",
		line(3, "ArrayExpandElemNoPop", "1", "c").String())
	require.Equal(t, "0004  Call          2, 1, expand ; c", line(4, "Call", "2, 1, expand", "c").String())
	// A filler.
	require.Equal(t, "0007  <invalid>", vm.DisasmLine{IP: 7}.String())
}

// What Disassemble produces is what String formats, with no trailing spaces, for
// every instruction of a function with the shapes of the instruction set.
func TestDisasmLineStringHasNoTrailingSpace(t *testing.T) {
	var specs []instrSpec
	for op := vm.OpNop; op <= vm.OpBreak; op++ {
		specs = append(specs, ins(op, 1, 0), ins(op, 0, 0))
	}
	fn := bareFn(specs...)
	for _, l := range vm.Disassemble(fn, -1, len(specs)+2, vm.DisasmOptions{}) {
		text := l.String()
		require.NotEmpty(t, text)
		require.Equal(t, strings.TrimRight(text, " "), text)
		require.NotContains(t, text, "\n")
	}
}

// With no function to patch, Original is not asked.
func TestDisassembleDoesNotAskForTheOriginalOfAnUnpatchedSite(t *testing.T) {
	fn := bareFn(ins(vm.OpDup, 0, 0), ins(vm.OpBreak, 0, 0), ins(vm.OpNil, 0, 0))

	var asked []int
	opts := vm.DisasmOptions{Original: func(f *vm.Fn, ip int) (vm.Instr, bool) {
		require.Same(t, fn, f)
		asked = append(asked, ip)
		return vm.Instr{}, false
	}}
	lines := vm.Disassemble(fn, -1, 6, opts)
	require.Equal(t, []int{1}, asked)

	// The site that no original is known for is a Break, and says it is patched.
	require.Equal(t, "Break", lines[2].Mnemonic)
	require.True(t, lines[2].Patched)
	require.False(t, lines[1].Patched)
	require.False(t, lines[3].Patched)
}

// Disassemble never panics, whatever the window. The seeds are the cases that
// matter; go test -fuzz tries others.
func FuzzDisassembleWindow(f *testing.F) {
	fn := bareFn(
		ins(vm.OpInitCallFrame, 1, 0),
		ins(vm.OpLoadLocal, 0, 0),
		ins(vm.OpLoadLiteral, 1, 1),
		ins(vm.OpJump, 0, 0),
		ins(vm.OpBreak, 0, 0),
		ins(vm.OpRet, 0, 0),
	)
	for _, seed := range [][2]int{
		{0, 6}, {-1, 1}, {5, 1}, {6, 1}, {-100, 3}, {3, 0}, {3, -3},
		{math.MaxInt, 4}, {math.MinInt, 4}, {0, math.MaxInt}, {math.MaxInt - 2, math.MaxInt},
		{0, vm.MaxDisasmCount}, {1, vm.MaxDisasmCount + 1},
	} {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, from, count int) {
		lines := vm.Disassemble(fn, from, count, vm.DisasmOptions{})
		if count <= 0 {
			require.Empty(t, lines)
			return
		}
		require.Len(t, lines, min(count, vm.MaxDisasmCount))
		for i, line := range lines {
			require.Equal(t, line.IP >= 0 && line.IP < 6, line.Valid, "line %d", i)
			_ = line.String()
		}
	})
}
