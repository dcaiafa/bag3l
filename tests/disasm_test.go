package tests

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	"github.com/stretchr/testify/require"
)

// The tests in this file disassemble the code that the compiler makes
// (vm.Disassemble), and check the instruction addresses of the programs it makes
// them for (vm.Program.AddrOf and FnAt). The tests of the disassembler on code that
// is built by hand, and of the address functions on their own, are in
// internal/vm/disasm_test.go and address_test.go.

// updateDisasmGolden rewrites the golden files under testdata instead of comparing
// with them. After a deliberate change to the disassembler, or to the program in
// testdata/disasm:
//
//	go test ./tests -run 'TestDisassembleGolden' -update
//
// and review the diff of testdata/ before committing it.
var updateDisasmGolden = flag.Bool("update", false,
	"rewrite the golden files in testdata instead of comparing")

func checkDisasmGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *updateDisasmGolden {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "no golden file: run the test with -update to create it")
	require.Equal(t, string(want), got,
		"%s differs from the disassembly; if the change is intended, run the test with -update", path)
}

// disasmGoldenBuiltins are the builtin packages that the golden program is
// compiled with, and the exports of each that are kept: what the program names,
// and what the compiler's rewrite of a `for` statement does. The instructions
// carry literal indices and package indices that depend on how many exports and
// packages there are, so with the whole library the golden would change whenever
// anything was added to it; with these it changes only when one of them goes.
var disasmGoldenBuiltins = map[string][]string{
	"$global": {"$close_iter", "iterate", "len", "next", "print", "range"},
	"str":     {"fields"},
}

// disasmRegistry registers the builtin packages of disasmGoldenBuiltins, with
// the exports of the library that it names, and no others.
type disasmRegistry struct {
	compiler   *compiler.Compiler
	registered map[string][]string
}

func (r *disasmRegistry) RegisterBuiltins(pkgName string, exports export.Exports) {
	names, ok := disasmGoldenBuiltins[pkgName]
	if !ok {
		return
	}
	var kept export.Exports
	for _, e := range exports {
		if slices.Contains(names, e.N) {
			kept = append(kept, e)
			r.registered[pkgName] = append(r.registered[pkgName], e.N)
		}
	}
	r.compiler.RegisterBuiltins(pkgName, kept)
}

// compileDisasmGolden compiles the program in testdata/disasm: main.b3, which
// imports the package greet, greet/greet.b3, and uses the builtin packages of
// disasmGoldenBuiltins only.
func compileDisasmGolden(t *testing.T) *vm.Program {
	t.Helper()

	c := compiler.New()
	registry := &disasmRegistry{compiler: c, registered: map[string][]string{}}
	lib.RegisterAll(registry)
	for pkg, names := range disasmGoldenBuiltins {
		got := slices.Clone(registry.registered[pkg])
		want := slices.Clone(names)
		slices.Sort(got)
		slices.Sort(want)
		require.Equal(t, want, got, "the library no longer exports what the golden program uses of %s", pkg)
	}

	memFS := fs.NewMem()
	for file, source := range map[string]string{
		"main.b3":        "main.b3",
		"greet/greet.b3": "greet.b3",
	} {
		text, err := os.ReadFile(filepath.Join("testdata", "disasm", source))
		require.NoError(t, err)
		memFS.Put(file, text)
	}
	c.SetFS(memFS)

	prog, err := c.Compile("main.b3")
	require.NoError(t, err)
	return prog
}

// disasmLocText is the line the golden has for the source location of an
// instruction.
func disasmLocText(l vm.DisasmLine) string {
	switch {
	case l.File == "" && l.Line == 0:
		return "      -- <synthesized>"
	case l.Stmt:
		return fmt.Sprintf("      -- %s:%d:%d stmt", l.File, l.Line, l.Col)
	default:
		return fmt.Sprintf("      -- %s:%d", l.File, l.Line)
	}
}

// renderDisasm is the text of the golden file: every function of every package
// that has any, with the literal index of the function in its package, the kind
// the debug table says, the source location where the position table has an
// entry, and then the instruction in the format of DisasmLine.String.
func renderDisasm(prog *vm.Program) string {
	var sb strings.Builder
	for _, pkg := range prog.Packages {
		fns := pkg.Fns()
		if len(fns) == 0 {
			continue
		}
		fmt.Fprintf(&sb, "package %s\n", pkg.Name)
		for _, lit := range fns {
			info := lit.Fn.DebugInfo()
			fmt.Fprintf(&sb, "\nfunc %d %s (%s)\n", lit.Index, info.Name, info.Kind)
			for _, l := range disasmAll(lit.Fn) {
				if l.HasLoc {
					sb.WriteString(disasmLocText(l) + "\n")
				}
				sb.WriteString(l.String() + "\n")
			}
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

// disasmAll disassembles every instruction of fn.
func disasmAll(fn *vm.Fn) []vm.DisasmLine {
	return vm.Disassemble(fn, 0, len(fn.Instrs()), vm.DisasmOptions{})
}

// disasmFnsOf returns the functions of every package of prog, the builtin ones
// having none.
func disasmFnsOf(prog *vm.Program) []*vm.Fn {
	var fns []*vm.Fn
	for _, pkg := range prog.Packages {
		for _, lit := range pkg.Fns() {
			fns = append(fns, lit.Fn)
		}
	}
	return fns
}

// The golden disassembly of a program whose functions have every shape of
// operand of the instruction set that the compiler makes. The program is
// testdata/disasm/main.b3 and greet/greet.b3, a function of which it refers to.
func TestDisassembleGolden(t *testing.T) {
	prog := compileDisasmGolden(t)
	checkDisasmGolden(t, "disasm.golden", renderDisasm(prog))
}

// The instructions that the compiler never emits. The golden program is made to
// have all the others, and this test checks it does, so that an opcode or an
// operator that the compiler starts to emit cannot be left out of it.
var (
	// notEmittedOpCodes are the opcodes that no program compiles to, and why.
	notEmittedOpCodes = map[vm.OpCode]string{
		vm.OpNop: "no node of the syntax tree emits it",
		vm.OpSwap: "no node of the syntax tree emits it; assignments evaluate the right " +
			"side first and store right to left, which needs no swap",
		vm.OpMakeIter: "the `for` statement is rewritten to calls of iterate and next " +
			"(internal/ast/for_stmt.go), which replaced it",
		vm.OpInitGlobal: "emitVariableInit emits it for a global declared in a repeatable " +
			"scope, a loop body, and globals are only declared at package level",
		vm.OpBreak:     "a debugger patches it in (Fn.PatchBreak)",
		vm.OpMatchList: "the compiler does not have the match statement yet",
		vm.OpMatchMap:  "the compiler does not have the match statement yet",
		vm.OpMatchKey:  "the compiler does not have the match statement yet",
	}

	// notEmittedOperators are the operators that no EvalBinOp carries, and why.
	notEmittedOperators = map[vm.Op]string{
		vm.OpUMinus: "a negation is compiled to OpUnaryMinus, which the interpreter " +
			"evaluates with this operator itself",
		vm.OpMod: "the grammar has no operator for it: `%` is the format token; " +
			"mod() is a function",
		vm.OpMatch: "the compiler does not have the match statement yet",
	}
)

// disasmCodeOf returns the opcodes of the instructions of the functions of the
// programs, and the operators that their EvalBinOp instructions carry.
func disasmCodeOf(progs ...*vm.Program) (ops map[vm.OpCode]bool, operators map[vm.Op]bool) {
	ops = map[vm.OpCode]bool{}
	operators = map[vm.Op]bool{}
	for _, prog := range progs {
		for _, fn := range disasmFnsOf(prog) {
			for _, in := range fn.Instrs() {
				ops[in.Op()] = true
				if in.Op() == vm.OpEvalBinOp {
					operators[vm.Op(in.Op1())] = true
				}
			}
		}
	}
	return ops, operators
}

func TestDisassembleGoldenCoversTheInstructionSet(t *testing.T) {
	golden := compileDisasmGolden(t)
	ops, operators := disasmCodeOf(golden)

	for op := vm.OpNop; op <= vm.OpBreak; op++ {
		if _, absent := notEmittedOpCodes[op]; absent {
			continue
		}
		require.True(t, ops[op],
			"no function of the golden program has a %s: add a statement that compiles to one "+
				"to testdata/disasm/main.b3", op)
	}
	for op := vm.OpUMinus; op <= vm.OpMatch; op++ {
		if _, absent := notEmittedOperators[op]; absent {
			continue
		}
		require.True(t, operators[op],
			"no EvalBinOp of the golden program carries %s: add an expression that compiles to one "+
				"to testdata/disasm/main.b3", op)
	}

	// What the compiler cannot emit is in no program of the tests: the reasons are
	// the reading of the compiler, and this is the check that the programs do not
	// disagree with it.
	progs := []*vm.Program{golden}
	for _, tc := range breakEveryInstructionPrograms {
		progs = append(progs, compileOrFail(t, tc.code))
	}
	for _, code := range []string{loopProgram, generatorProgram, tryProgram} {
		progs = append(progs, compileOrFail(t, code))
	}
	progs = append(progs, compileFiles(t, twoPackageFiles(), "main.b3", false))
	ops, operators = disasmCodeOf(progs...)
	for op, why := range notEmittedOpCodes {
		require.False(t, ops[op], "a program has a %s, which %s: update notEmittedOpCodes", op, why)
	}
	for op, why := range notEmittedOperators {
		require.False(t, operators[op], "a program has an EvalBinOp %s, which %s: update notEmittedOperators", op, why)
	}
}

// disasmLineOf returns the number of the line of src that has needle, counting
// from 1 for the first line of src.
func disasmLineOf(t *testing.T, src, needle string) int {
	t.Helper()
	i := strings.Index(src, needle)
	require.GreaterOrEqual(t, i, 0, "%q is not in the source", needle)
	return strings.Count(src[:i], "\n") + 1
}

// disasmStmtIPs maps a source line to the ip of the first statement that starts
// on it, for the lines that have one.
func disasmStmtIPs(lines []vm.DisasmLine) map[int]int {
	ips := map[int]int{}
	for _, l := range lines {
		if !l.HasLoc || !l.Stmt {
			continue
		}
		if _, ok := ips[l.Line]; !ok {
			ips[l.Line] = l.IP
		}
	}
	return ips
}

// disasmOps returns the lines of the instructions that have the opcode.
func disasmOps(lines []vm.DisasmLine, op vm.OpCode) []vm.DisasmLine {
	var found []vm.DisasmLine
	for _, l := range lines {
		if l.Instr.Op() == op {
			found = append(found, l)
		}
	}
	return found
}

// disasmOnly returns the one line that has the opcode.
func disasmOnly(t *testing.T, lines []vm.DisasmLine, op vm.OpCode) vm.DisasmLine {
	t.Helper()
	found := disasmOps(lines, op)
	require.Len(t, found, 1, "instructions that are a %s", op)
	return found[0]
}

// disasmTarget is the ip an instruction that jumps goes to.
func disasmTarget(l vm.DisasmLine) int { return int(l.Instr.Op1()) }

// The line that loads or stores a variable has its name. The program has the
// variables of a function in every way the compiler can reach them.
func TestDisassembleNamesVariables(t *testing.T) {
	const src = `
var g
var other = 7

func f(x, y) {
	var z = x + 1
	var name = "notes.txt"
	g = y
	var cl = func() { return z + x }
	z = other + z
	return name
}

func main() {
	f(1, 2)
}
`
	_, fns := compileFns(t, src)
	f := fnNamed(t, fns, "f")
	lines := disasmAll(f)

	// Which parameters and locals the compiler lifted, from the debug table. The
	// disassembly has to use the same names whether or not a variable is boxed.
	info := f.DebugInfo()
	require.Equal(t, "x", info.Params[0].Name)
	require.True(t, info.Params[0].Lifted)
	require.Equal(t, "y", info.Params[1].Name)
	require.False(t, info.Params[1].Lifted)

	byOp := func(op vm.OpCode) map[uint32][]string {
		names := map[uint32][]string{}
		for _, l := range disasmOps(lines, op) {
			names[l.Instr.Op1()] = append(names[l.Instr.Op1()], l.Comment)
		}
		return names
	}

	// The parameter x is lifted, as the closure captures it: it is boxed in the
	// prologue, and read through the box.
	require.Equal(t, map[uint32][]string{0: {"x"}}, byOp(vm.OpLiftArg))
	require.Equal(t, map[uint32][]string{0: {"x"}}, byOp(vm.OpLoadArgDeref))
	// y is not, and the box of x is pushed for the closure by a plain LoadArg.
	require.Equal(t, map[uint32][]string{0: {"x"}, 1: {"y"}}, byOp(vm.OpLoadArg))

	// z is lifted too, and so are its declaration, its stores and its read. The
	// box is pushed for the closure by a plain LoadLocal, with the one of name.
	var zSlot, nameSlot uint32
	for _, l := range info.Locals {
		switch l.Name {
		case "z":
			zSlot = uint32(l.Slot)
		case "name":
			nameSlot = uint32(l.Slot)
		}
	}
	require.Equal(t, map[uint32][]string{zSlot: {"z"}}, byOp(vm.OpInitLiftedLocal))
	require.Equal(t, map[uint32][]string{zSlot: {"z", "z"}}, byOp(vm.OpStoreLocalDeref))
	require.Equal(t, map[uint32][]string{zSlot: {"z"}}, byOp(vm.OpLoadLocalDeref))
	require.Equal(t, map[uint32][]string{zSlot: {"z"}, nameSlot: {"name"}}, byOp(vm.OpLoadLocal))

	// The globals are named by the package table.
	require.Equal(t, map[uint32][]string{0: {"g"}}, byOp(vm.OpStoreGlobal))
	require.Equal(t, map[uint32][]string{1: {"other"}}, byOp(vm.OpLoadGlobal))

	// Locals that are not lifted: the declaration and the use of name, and the
	// closure that the variable cl holds.
	stores := byOp(vm.OpStoreLocal)
	var named []string
	for _, comments := range stores {
		named = append(named, comments...)
	}
	slices.Sort(named)
	require.Equal(t, []string{"cl", "name"}, named)

	// The string literal is shown by its value.
	var literals []string
	for _, l := range disasmOps(lines, vm.OpLoadLiteral) {
		literals = append(literals, l.Comment)
	}
	require.Contains(t, literals, `"notes.txt"`)

	// The closure reads x and z through its captures, and says so.
	closure := fnOfKind(t, fns, vm.FnKindClosure)
	captures := closure.DebugInfo().Captures
	require.Len(t, captures, 2)
	var read []string
	for _, l := range disasmOps(disasmAll(closure), vm.OpLoadCapture) {
		require.Equal(t, captures[l.Instr.Op1()].Name, l.Comment)
		read = append(read, l.Comment)
	}
	slices.Sort(read)
	require.Equal(t, []string{"x", "z"}, read)
}

// The variables and literals of every function of programs that have most of the
// language are named as their tables say: the disassembler agrees with the debug
// tables of the function and the package, and nothing the compiler refers to is
// left unresolved.
func TestDisassembleAgreesWithTheDebugTables(t *testing.T) {
	for name, prog := range disasmCorpus(t) {
		t.Run(name, func(t *testing.T) {
			for _, fn := range disasmFnsOf(prog) {
				requireDisasmAgreesWithTables(t, fn)
			}
		})
	}
}

// disasmCorpus returns the programs that the robustness tests run on: the golden
// program, the ones of the other debugger tests, which have most of the language
// between them, and the program of two packages.
func disasmCorpus(t *testing.T) map[string]*vm.Program {
	t.Helper()
	corpus := map[string]*vm.Program{
		"golden":    compileDisasmGolden(t),
		"loop":      compileOrFail(t, loopProgram),
		"generator": compileOrFail(t, generatorProgram),
		"try":       compileOrFail(t, tryProgram),
		"two":       compileFiles(t, twoPackageFiles(), "main.b3", false),
	}
	for _, tc := range breakEveryInstructionPrograms {
		corpus["break/"+tc.name] = compileOrFail(t, tc.code)
	}
	return corpus
}

// requireDisasmAgreesWithTables disassembles fn, and checks the comment of each
// instruction that names a variable against the tables, which the test reads on
// its own.
func requireDisasmAgreesWithTables(t *testing.T, fn *vm.Fn) {
	t.Helper()

	info := fn.DebugInfo()
	pkgInfo := fn.Pkg().DebugInfo()
	name := fn.NameForTest()

	locals := map[int]string{}
	for _, l := range info.Locals {
		locals[l.Slot] = l.Name
	}
	params := map[int]string{}
	for _, p := range info.Params {
		params[p.Index] = p.Name
	}
	captures := map[int]string{}
	for _, c := range info.Captures {
		captures[c.Index] = c.Name
	}
	globals := map[int]string{}
	for _, g := range pkgInfo.Globals {
		globals[g.Index] = g.Name
	}

	for _, l := range disasmAll(fn) {
		desc := fmt.Sprintf("%s: %s", name, l)
		op1 := int(l.Instr.Op1())
		switch l.Instr.Op() {
		case vm.OpLoadLocal, vm.OpLoadLocalDeref, vm.OpStoreLocal, vm.OpStoreLocalDeref,
			vm.OpInitLocal, vm.OpInitLiftedLocal:
			want, named := locals[op1]
			if !named {
				require.Less(t, op1, info.NumLocals, desc)
				want = "$local" + strconv.Itoa(op1)
			}
			require.Equal(t, want, l.Comment, desc)

		case vm.OpLoadArg, vm.OpLoadArgDeref, vm.OpStoreArg, vm.OpStoreArgDeref, vm.OpLiftArg:
			want, named := params[op1]
			require.True(t, named, "the compiler loads a parameter that the table does not have: %s", desc)
			require.Equal(t, want, l.Comment, desc)

		case vm.OpLoadCapture, vm.OpLoadCaptureBox, vm.OpStoreCapture:
			want, named := captures[op1]
			require.True(t, named, "the compiler loads a capture that the table does not have: %s", desc)
			require.Equal(t, want, l.Comment, desc)

		case vm.OpLoadGlobal, vm.OpStoreGlobal, vm.OpInitGlobal:
			want, named := globals[op1]
			require.True(t, named, "the compiler loads a global that the table does not have: %s", desc)
			require.Equal(t, want, l.Comment, desc)

		case vm.OpLoadLiteral:
			require.NotEmpty(t, l.Comment, desc)
			require.NotEqual(t, "?", l.Comment, "a literal that the compiler loads is not found: %s", desc)

			// The operands are the literal and the package, in the Deps of the
			// function's own package.
			dep := fn.Pkg().Deps[l.Instr.Op2()]
			switch v := dep.Literals[op1].(type) {
			case vm.String:
				require.True(t, strings.HasPrefix(l.Comment, `"`), desc)
			case vm.Int, vm.Float:
				require.Equal(t, v.String(), l.Comment, desc)
			case *vm.Fn:
				require.True(t, strings.HasSuffix(l.Comment, v.NameForTest()), desc)
			case *vm.NativeFn:
				require.NotContains(t, l.Comment, " ", desc)
			}

		case vm.OpNewClosure, vm.OpNewIter:
			require.NotEqual(t, "?", l.Comment, desc)
			require.NotEmpty(t, l.Comment, desc)
		}

		require.NotEqual(t, "unknown opcode", l.Comment, desc)
		require.Equal(t, strings.TrimRight(l.String(), " "), l.String(), desc)
	}
}

// A jump goes to an ip of the function, the one that the control flow of the
// statement says.
func TestDisassembleJumpTargets(t *testing.T) {
	t.Run("while", func(t *testing.T) {
		const src = `
func f() {
	var i = 0
	while i < 3 {
		i = i + 1
	}
	return i
}
`
		_, fns := compileFns(t, src)
		lines := disasmAll(fnNamed(t, fns, "f"))
		stmts := disasmStmtIPs(lines)

		exit := disasmOnly(t, lines, vm.OpJumpIfFalse)
		back := disasmOnly(t, lines, vm.OpJump)

		// The loop goes back to the predicate, which is where the statement starts,
		// and leaves for the statement after it.
		require.Equal(t, stmts[disasmLineOf(t, src, "while i < 3")], disasmTarget(back))
		require.Equal(t, stmts[disasmLineOf(t, src, "return i")], disasmTarget(exit))
		require.Equal(t, back.IP+1, disasmTarget(exit))
		require.Less(t, disasmTarget(back), back.IP, "the jump goes back")
		require.Equal(t, fmt.Sprintf("-> %04x", disasmTarget(back)), back.Operands)
		require.Equal(t, fmt.Sprintf("-> %04x", disasmTarget(exit)), exit.Operands)
	})

	t.Run("if else", func(t *testing.T) {
		const src = `
func f(x) {
	if x {
		print("then")
	} else {
		print("else")
	}
	print("after")
}
`
		_, fns := compileFns(t, src)
		lines := disasmAll(fnNamed(t, fns, "f"))
		stmts := disasmStmtIPs(lines)

		toElse := disasmOnly(t, lines, vm.OpJumpIfFalse)
		require.Equal(t, stmts[disasmLineOf(t, src, `print("else")`)], disasmTarget(toElse))

		// Each section ends with a jump to the end of the statement, the last one
		// too, which jumps to the instruction that follows it.
		ends := disasmOps(lines, vm.OpJump)
		require.Len(t, ends, 2)
		after := stmts[disasmLineOf(t, src, `print("after")`)]
		require.Equal(t, after, disasmTarget(ends[0]))
		require.Equal(t, after, disasmTarget(ends[1]))
		require.Equal(t, ends[1].IP+1, disasmTarget(ends[1]))
		require.Equal(t, ends[0].IP+1, disasmTarget(toElse), "the else block comes right after the jump over it")
	})

	t.Run("short circuit", func(t *testing.T) {
		const src = `
func f(a, b) {
	var either = a or b
	return either
}
`
		_, fns := compileFns(t, src)
		lines := disasmAll(fnNamed(t, fns, "f"))

		// a or b: keep a if it is true, else drop it and evaluate b. The jump skips
		// the drop and the evaluation, to the store.
		skip := disasmOnly(t, lines, vm.OpJumpIfTrue)
		store := disasmOnly(t, lines, vm.OpStoreLocal)
		require.Equal(t, store.IP, disasmTarget(skip))
		require.Equal(t, "either", store.Comment)
	})

	t.Run("try catch", func(t *testing.T) {
		const src = `
func f() {
	try {
		throw "x"
	} catch e {
		print(e)
	}
	print("after")
}
`
		_, fns := compileFns(t, src)
		lines := disasmAll(fnNamed(t, fns, "f"))
		stmts := disasmStmtIPs(lines)

		begin := disasmOnly(t, lines, vm.OpBeginTry)
		end := disasmOnly(t, lines, vm.OpEndTry)

		// The catch block starts after the instruction that leaves the try block,
		// with the store of the error into e, and the try block leaves for the
		// statement after the catch block.
		require.Equal(t, end.IP+1, disasmTarget(begin))
		require.Equal(t, stmts[disasmLineOf(t, src, `print("after")`)], disasmTarget(end))
		catch := lines[disasmTarget(begin)]
		require.Equal(t, "StoreLocal", catch.Mnemonic)
		require.Equal(t, "e", catch.Comment, "the store that declares the catch variable is named")
	})

	t.Run("every jump", func(t *testing.T) {
		for name, prog := range disasmCorpus(t) {
			for _, fn := range disasmFnsOf(prog) {
				lines := disasmAll(fn)
				for _, l := range lines {
					op := l.Instr.Op()
					switch op {
					case vm.OpJump, vm.OpJumpIfTrue, vm.OpJumpIfFalse, vm.OpBeginTry, vm.OpBeginTryOf, vm.OpEndTry:
					default:
						continue
					}
					desc := fmt.Sprintf("%s: %s: %s", name, fn.NameForTest(), l)
					require.GreaterOrEqual(t, disasmTarget(l), 0, desc)
					require.Less(t, disasmTarget(l), len(lines), desc)
					want := fmt.Sprintf("-> %04x", disasmTarget(l))
					if op == vm.OpBeginTry || op == vm.OpBeginTryOf {
						// The entry of a catch clause also says how many entries its try
						// statement pushed before it.
						want += fmt.Sprintf(", %d", l.Instr.Op2())
					}
					require.Equal(t, want, l.Operands, desc)
					require.Empty(t, l.Comment, desc)
				}
			}
		}
	})
}

// A call is narg and nret, and the flag that expands the last argument.
func TestDisassembleCallOperands(t *testing.T) {
	const src = `
func f(g, list) {
	g()
	g(1, 2)
	var a, b = g(3)
	g(list...)
	g(1, list...)
	return g(g(1))
}
`
	_, fns := compileFns(t, src)
	var calls []string
	for _, l := range disasmOps(disasmAll(fnNamed(t, fns, "f")), vm.OpCall) {
		require.Empty(t, l.Comment)
		calls = append(calls, l.Operands)
	}
	// The inner call of the last statement comes first: its result is the argument.
	require.Equal(t, []string{
		"0, 0",
		"2, 0",
		"1, 2",
		"1, 0, expand",
		"2, 0, expand",
		"1, 1",
		"1, 1",
	}, calls)
}

// A closure or an iterator is made of the function that the first operand is the
// literal of, with as many captures as the second says, and an iterator yields the
// number of values that the high byte of the first says.
func TestDisassembleClosureAndIteratorOperands(t *testing.T) {
	const src = `
func gen(a, b) {
	yield a, b
}

func counter() {
	var n = 0
	var m = 1
	return func() {
		n = n + m
		return n
	}
}

func main() {
	gen(1, 2)
	counter()
}
`
	_, fns := compileFns(t, src)

	// The functions are told apart by what the debug table says they are.
	gen := fnNamed(t, fns, "gen")
	iter := disasmOnly(t, disasmAll(gen), vm.OpNewIter)
	body := fnOfKind(t, fns, vm.FnKindIterBody)
	require.Equal(t, fmt.Sprintf("%d, 2, 2", disasmLiteralIndex(t, gen, body)), iter.Operands)
	require.Equal(t, "$anon", iter.Comment)

	counter := fnNamed(t, fns, "counter")
	closure := disasmOnly(t, disasmAll(counter), vm.OpNewClosure)
	inner := fnOfKind(t, fns, vm.FnKindClosure)
	require.Equal(t, fmt.Sprintf("%d, 2", disasmLiteralIndex(t, counter, inner)), closure.Operands)
	require.Equal(t, "$anon", closure.Comment)

	// The iterator body yields two values, with a number for each.
	yields := disasmOps(disasmAll(body), vm.OpIterYield)
	require.Len(t, yields, 1)
	require.Equal(t, "2", yields[0].Operands)
	require.Equal(t, "0", disasmOnly(t, disasmAll(body), vm.OpIterRet).Operands)
}

// disasmLiteralIndex returns the index of target in the literals of the package
// of fn.
func disasmLiteralIndex(t *testing.T, fn, target *vm.Fn) int {
	t.Helper()
	for i, lit := range fn.Pkg().Literals {
		if lit == vm.Value(target) {
			return i
		}
	}
	require.FailNow(t, "the function is not a literal of the package")
	return -1
}

// A literal is the first operand, in the package that the second names in the
// Deps of the package of the function, and a reference to a function of another
// package says whose it is. The Deps of a package that is not the main one come out
// in any order, so the program is compiled many times, and the names do not
// change.
func TestDisassembleResolvesLiteralsThroughDeps(t *testing.T) {
	for run := 0; run < 30; run++ {
		prog := compileFiles(t, twoPackageFiles(), "main.b3", false)
		main := prog.MainPackage()
		greet := pkgNamed(t, prog, "main/greet")

		comments := func(pkg *vm.CompiledPackage, name string) []string {
			fn := pkg.Literals[pkg.DebugInfo().Functions[name]].(*vm.Fn)
			var found []string
			for _, l := range disasmOps(disasmAll(fn), vm.OpLoadLiteral) {
				// Whatever the order of the Deps, the operands name the literal.
				dep := pkg.Deps[l.Instr.Op2()]
				require.NotNil(t, dep)
				require.Less(t, int(l.Instr.Op1()), len(dep.Literals))
				found = append(found, l.Comment)
			}
			return found
		}

		// shout calls str.to_upper, through the alias `up`, and greet.hello: the
		// functions of other packages are qualified.
		require.Equal(t, []string{"str.to_upper", "greet.hello"}, comments(main, "shout"), "run %d", run)

		// hello is in greet and calls str.to_upper through the alias `up`; bye calls
		// the same package as `str` and the package hex. The strings are literals
		// of greet's own, and its $init has the initializers of its globals.
		require.Equal(t, []string{"str.to_upper"}, comments(greet, "hello"), "run %d", run)
		require.Equal(t, []string{"str.to_lower", "hex.encode", `"a"`}, comments(greet, "bye"), "run %d", run)
		require.Equal(t, []string{`"hello "`, `"!"`}, comments(greet, "$init"), "run %d", run)
	}
}

// The line has a source location where the position table has an entry that starts
// at its ip, and only there; and it is the entry's.
func TestDisassembleSourceLocations(t *testing.T) {
	for name, prog := range disasmCorpus(t) {
		t.Run(name, func(t *testing.T) {
			for _, fn := range disasmFnsOf(prog) {
				entries := map[int]vm.LocationInfo{}
				for _, loc := range fn.Locations() {
					entries[loc.IP] = loc
				}

				var withLoc int
				for _, l := range disasmAll(fn) {
					desc := fmt.Sprintf("%s: %s", fn.NameForTest(), l)
					loc, ok := entries[l.IP]
					require.Equal(t, ok, l.HasLoc, desc)
					if !ok {
						require.Zero(t, l.File, desc)
						require.Zero(t, l.Line, desc)
						require.Zero(t, l.Col, desc)
						require.False(t, l.Stmt, desc)
						continue
					}
					withLoc++
					require.Equal(t, loc.File, l.File, desc)
					require.Equal(t, loc.Line, l.Line, desc)
					require.Equal(t, loc.Col, l.Col, desc)
					require.Equal(t, loc.Stmt, l.Stmt, desc)
				}
				require.Len(t, entries, withLoc, "%s: every entry is at an instruction", fn.NameForTest())
			}
		})
	}

	t.Run("statements", func(t *testing.T) {
		const src = `
func f(a) {
	var x = a + 1
	return x
}
`
		_, fns := compileFns(t, src)
		lines := disasmAll(fnNamed(t, fns, "f"))
		stmts := disasmStmtIPs(lines)
		require.Contains(t, stmts, disasmLineOf(t, src, "var x"))
		require.Contains(t, stmts, disasmLineOf(t, src, "return x"))

		decl := lines[stmts[disasmLineOf(t, src, "var x")]]
		require.True(t, decl.Stmt)
		require.Equal(t, "main.b3", decl.File)
		require.Equal(t, 2, decl.Col, "a statement in a body, after a tab, starts at column 2")
		require.Equal(t, "LoadArg", decl.Mnemonic)

		// The prologue is not a statement. Its entry has the position of the
		// function.
		require.True(t, lines[0].HasLoc)
		require.False(t, lines[0].Stmt)
		require.Equal(t, disasmLineOf(t, src, "func f"), lines[0].Line)
	})
}

// disasmPatchTable keeps the instructions that were patched out of functions, as
// the engine's table of breakpoints will: it is what Original asks.
type disasmPatchTable struct {
	*recordingDebugger
	asked []int
}

func (p *disasmPatchTable) original(fn *vm.Fn, ip int) (vm.Instr, bool) {
	p.asked = append(p.asked, ip)
	p.mu.Lock()
	defer p.mu.Unlock()
	orig, ok := p.saved[site{fn, ip}]
	return orig, ok
}

// A patched instruction is shown as the original.
func TestDisassemblePatchedSites(t *testing.T) {
	prog := compileOrFail(t, tryProgram)
	for _, fn := range disasmFnsOf(prog) {
		t.Run(fn.NameForTest(), func(t *testing.T) {
			want := disasmAll(fn)
			n := len(want)
			require.GreaterOrEqual(t, n, 2)

			patches := &disasmPatchTable{recordingDebugger: &recordingDebugger{}}
			opts := vm.DisasmOptions{Original: patches.original}

			// One site at a time, in the middle of a window.
			for ip := 0; ip < n; ip++ {
				patches.patch(fn, ip)

				// With the table of the originals: the same line, marked patched, and
				// the same source location. The sites around it are what they were.
				patches.asked = nil
				got := vm.Disassemble(fn, 0, n, opts)
				require.Equal(t, []int{ip}, patches.asked, "Original is asked for the site, and only for it")
				for i := range got {
					wantLine := want[i]
					wantLine.Patched = i == ip
					require.Equal(t, wantLine, got[i], "site %d, patched at %d", i, ip)
				}
				require.Equal(t, want[ip].Instr, got[ip].Instr)
				require.Equal(t, want[ip].String(), got[ip].String())

				// Asked about a window that is the site alone, it is asked once.
				patches.asked = nil
				one := vm.Disassemble(fn, ip, 1, opts)
				require.Equal(t, []int{ip}, patches.asked)
				require.Equal(t, got[ip], one[0])

				// Without the table, or when it does not know the site: a Break, which
				// has no operands and nothing to say, at the same place.
				for name, noOpts := range map[string]vm.DisasmOptions{
					"no lookup": {},
					"unknown": {Original: func(*vm.Fn, int) (vm.Instr, bool) {
						return vm.Instr{}, false
					}},
				} {
					raw := vm.Disassemble(fn, ip, 1, noOpts)[0]
					require.Equal(t, "Break", raw.Mnemonic, name)
					require.Equal(t, vm.OpBreak, raw.Instr.Op(), name)
					require.True(t, raw.Patched, name)
					require.True(t, raw.Valid, name)
					require.Empty(t, raw.Operands, name)
					require.Empty(t, raw.Comment, name)
					require.Equal(t, want[ip].HasLoc, raw.HasLoc, name)
					require.Equal(t, want[ip].Line, raw.Line, name)
				}

				// With the patch taken back, the disassembly is what it was, and the
				// table is not asked.
				patches.unpatch(fn, ip)
				patches.asked = nil
				require.Equal(t, want, vm.Disassemble(fn, 0, n, opts))
				require.Empty(t, patches.asked)
			}

			// Every site patched at once.
			for ip := 0; ip < n; ip++ {
				patches.patch(fn, ip)
			}
			got := vm.Disassemble(fn, -2, n+4, opts)
			require.Len(t, got, n+4)
			for i, line := range got {
				ip := i - 2
				if ip < 0 || ip >= n {
					require.False(t, line.Valid)
					continue
				}
				wantLine := want[ip]
				wantLine.Patched = true
				require.Equal(t, wantLine, line, "ip %d", ip)
			}
			for ip := 0; ip < n; ip++ {
				patches.unpatch(fn, ip)
			}
			require.Equal(t, want, disasmAll(fn))
		})
	}
}

// What the VM executes, with a table of originals that is the debugger's own: the
// disassembly of the function from inside the hook that its patch calls, which is
// where the engine will disassemble, is that of the unpatched function.
func TestDisassembleFromTheBreakHook(t *testing.T) {
	prog := compileOrFail(t, loopProgram)
	f := namedFn(t, prog, "f")
	want := disasmAll(f)

	d := &recordingDebugger{}
	patches := &disasmPatchTable{recordingDebugger: d}
	opts := vm.DisasmOptions{Original: patches.original}

	// Break at the addition in f.
	var add int
	for ip, l := range want {
		if l.Instr.Op() == vm.OpEvalBinOp {
			add = ip
		}
	}
	d.patch(f, add)

	// The hook runs on a fiber, where a failed assertion would not stop the test:
	// it records what it sees.
	var (
		seen   []vm.DisasmLine
		hookFn *vm.Fn
		hookIP int
	)
	d.onBreak = func(m *vm.VM, fn *vm.Fn, ip int) {
		hookFn, hookIP = fn, ip
		seen = vm.Disassemble(fn, 0, len(want), opts)
	}
	res := execute(prog, d, false)
	require.NoError(t, res.err)
	require.Equal(t, "6", res.out)
	require.Empty(t, d.problemList())
	require.Same(t, f, hookFn)
	require.Equal(t, add, hookIP)

	require.Len(t, seen, len(want))
	for ip, line := range seen {
		wantLine := want[ip]
		wantLine.Patched = ip == add
		require.Equal(t, wantLine, line, "ip %d", ip)
	}
	require.Equal(t, "Add", seen[add].Operands)
}

// Disassembling every function of larger programs, with windows that stick out of
// the function at either end, never panics and has valid lines only inside it.
func TestDisassembleRobustness(t *testing.T) {
	for name, prog := range disasmCorpus(t) {
		t.Run(name, func(t *testing.T) {
			var total int
			for _, fn := range disasmFnsOf(prog) {
				instrs := fn.Instrs()
				n := len(instrs)
				total += n

				lines := vm.Disassemble(fn, -3, n+6, vm.DisasmOptions{})
				require.Len(t, lines, n+6)
				for i, l := range lines {
					ip := i - 3
					desc := fmt.Sprintf("%s: ip %d", fn.NameForTest(), ip)
					require.Equal(t, ip, l.IP, desc)
					if ip < 0 || ip >= n {
						require.Equal(t, vm.DisasmLine{IP: ip}, l, desc)
						continue
					}
					require.True(t, l.Valid, desc)
					require.Equal(t, instrs[ip], l.Instr, desc)
					require.False(t, l.Patched, desc)
					require.Equal(t, instrs[ip].Op().String(), l.Mnemonic, desc)
					require.NotContains(t, l.Mnemonic, "(", "a mnemonic, not an unknown opcode: %s", desc)
					require.NotEmpty(t, l.String(), desc)
					require.NotContains(t, l.String(), "\n", desc)
				}

				// Disassembling in pieces is disassembling at once.
				var pieces []vm.DisasmLine
				for from := 0; from < n; from += 7 {
					pieces = append(pieces, vm.Disassemble(fn, from, min(7, n-from), vm.DisasmOptions{})...)
				}
				require.Equal(t, disasmAll(fn), pieces, fn.NameForTest())
			}
			require.Greater(t, total, 0)
		})
	}
}

// The address of every instruction of every function of a program of two source
// packages and the builtin packages the compiler adds to every program is the
// position of the package in the program, the literal index of the function and
// the ip; and the function and the ip are what the address says.
func TestAddrOfAndFnAtRoundTrip(t *testing.T) {
	prog := compileFiles(t, twoPackageFiles(), "main.b3", false)

	var functions int
	for pos, pkg := range prog.Packages {
		for _, lit := range pkg.Fns() {
			functions++
			n := len(lit.Fn.Instrs())
			for ip := 0; ip < n; ip++ {
				addr, err := prog.AddrOf(lit.Fn, ip)
				require.NoError(t, err)

				gotPkg, gotFn, gotIP := vm.DecodeAddr(addr)
				require.Equal(t, [3]int{pos, lit.Index, ip}, [3]int{gotPkg, gotFn, gotIP})

				fn, gotIP, err := prog.FnAt(addr)
				require.NoError(t, err)
				require.Same(t, lit.Fn, fn)
				require.Equal(t, ip, gotIP)

				parsed, err := vm.ParseAddr(vm.FormatAddr(addr))
				require.NoError(t, err)
				require.Equal(t, addr, parsed)
			}

			// Past the end there is no instruction, and no address.
			_, err := prog.AddrOf(lit.Fn, n)
			require.Error(t, err)
			_, err = prog.AddrOf(lit.Fn, -1)
			require.Error(t, err)
			past, err := vm.EncodeAddr(pos, lit.Index, n)
			require.NoError(t, err)
			_, _, err = prog.FnAt(past)
			require.Error(t, err)
		}
	}
	require.Greater(t, functions, 5)

	// Another compilation of the program is another program: its functions are not
	// part of this one.
	other := compileFiles(t, twoPackageFiles(), "main.b3", false)
	_, err := prog.AddrOf(other.MainFn(), 0)
	require.Error(t, err)
}

// The package index of an address is the position of the package in the program.
// The Index field of a CompiledPackage is 0 for every builtin package, and the
// packages that have functions are after them. The compiler sets it for the
// others, so the quirk cannot show in the address of a function; the test pins that
// the addresses are the positions, with a program that imports builtin packages,
// and that a builtin package, which has no function, has none to address.
func TestAddrPackageIsThePositionNotTheIndexField(t *testing.T) {
	prog := compileFiles(t, twoPackageFiles(), "main.b3", false)

	var builtins int
	for pos, pkg := range prog.Packages {
		if !pkg.Builtin {
			continue
		}
		builtins++
		require.Zero(t, pkg.Index, "%s: the quirk the address does not depend on", pkg.Name)
		if pos > 0 {
			require.NotEqual(t, pos, pkg.Index)
		}

		// A literal of a builtin package is not a function.
		for lit := range pkg.Literals {
			addr, err := vm.EncodeAddr(pos, lit, 0)
			require.NoError(t, err)
			fn, _, err := prog.FnAt(addr)
			require.Error(t, err, "%s: literal %d", pkg.Name, lit)
			require.Nil(t, fn)
		}
	}
	require.Greater(t, builtins, 3, "the program imports builtin packages")

	// The first package that has a function is after every builtin one. Its
	// address says where it is in the program.
	mainPos := prog.MainPackageIndex()
	require.Greater(t, mainPos, builtins-1)
	mainFn := prog.MainFn()
	addr, err := prog.AddrOf(mainFn, 0)
	require.NoError(t, err)
	gotPkg, _, _ := vm.DecodeAddr(addr)
	require.Equal(t, mainPos, gotPkg)
	require.Same(t, prog.Packages[gotPkg], mainFn.Pkg())
}
