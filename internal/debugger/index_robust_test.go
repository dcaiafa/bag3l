package debugger_test

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// This file has the tests of what the index does with the unusual: programs that
// are empty, hand-built or huge, calls that run at the same time, and inputs that
// no one would write.

// ---------------------------------------------------------------------------
// Hand-built programs

// indexHandFn describes a function to build by hand.
type indexHandFn struct {
	Name string

	// Ops are the instructions of the function. The position of the instruction at
	// ip is line ip+1, column 1, of hand.b3.
	Ops []vm.OpCode

	// Stmts are the ips that start a statement.
	Stmts []int

	// PrologueEnd is the number of instructions after which the prologue ends, which
	// is called after emitting them. -1 never says it, as for a function that has
	// no debug table.
	PrologueEnd int
}

// indexHandPackage builds a package called name with the functions, which are the
// symbols of the package, and a source file hand.b3. A builtin... is not built here.
func indexHandPackage(name string, fns ...indexHandFn) (*vm.CompiledPackage, map[string]*vm.Fn) {
	e := vm.NewEmitter()
	symbols := make(map[string]int)
	for _, f := range fns {
		idx := e.NewFn(f.Name)
		symbols[f.Name] = idx
		e.PushFn(idx)
		e.DescribeFn(vm.FnDesc{Kind: vm.FnKindFunc})
		for ip, op := range f.Ops {
			pos := token.Pos{Filename: "hand.b3", Line: ip + 1, Col: 1}
			if f.PrologueEnd == ip {
				e.EndPrologue()
			}
			if slices.Contains(f.Stmts, ip) {
				e.MarkStmt(pos)
			}
			e.Emit(pos, op, 0, 0)
		}
		if f.PrologueEnd == len(f.Ops) {
			e.EndPrologue()
		}
		e.PopFn()
	}
	e.AddSource("hand.b3", []byte("// hand-built\n"), false)

	pkg := e.ToCompiledPackage()
	pkg.Name = name
	pkg.Symbols = symbols

	byName := make(map[string]*vm.Fn)
	for _, lit := range pkg.Fns() {
		byName[lit.Fn.DebugInfo().Name] = lit.Fn
	}
	return pkg, byName
}

func indexHandProgram(pkgs ...*vm.CompiledPackage) *vm.Program {
	return &vm.Program{Packages: pkgs}
}

func TestIndexEntryIPHandBuilt(t *testing.T) {
	pkg, fns := indexHandPackage("main",
		// The prologue is all the function has: nothing follows it.
		indexHandFn{Name: "onlyPrologue", Ops: []vm.OpCode{vm.OpInitCallFrame}, PrologueEnd: 1},

		// Nothing at all.
		indexHandFn{Name: "nothing", PrologueEnd: -1},

		// One instruction after the prologue, not a statement.
		indexHandFn{
			Name: "plain", Ops: []vm.OpCode{vm.OpInitCallFrame, vm.OpNop, vm.OpRet},
			PrologueEnd: 1,
		},

		// The only statement start is in the prologue, before PrologueEnd: it is not
		// where the function breakpoint binds.
		indexHandFn{
			Name: "stmtInPrologue", Ops: []vm.OpCode{vm.OpNop, vm.OpNop, vm.OpNop, vm.OpRet},
			Stmts: []int{0}, PrologueEnd: 2,
		},

		// The first statement start at or after the prologue's end, and not a later one.
		indexHandFn{
			Name: "twoStmts", Ops: []vm.OpCode{vm.OpInitCallFrame, vm.OpNop, vm.OpNop, vm.OpNop, vm.OpRet},
			Stmts: []int{2, 3}, PrologueEnd: 1,
		},

		// A statement start at the very end of the prologue.
		indexHandFn{
			Name: "stmtAtEnd", Ops: []vm.OpCode{vm.OpInitCallFrame, vm.OpNop, vm.OpRet},
			Stmts: []int{1}, PrologueEnd: 1,
		},

		// No debug table: the prologue was never ended, so it is the whole function.
		indexHandFn{Name: "noTable", Ops: []vm.OpCode{vm.OpNop, vm.OpRet}, PrologueEnd: -1},
		indexHandFn{
			Name: "noTableStmt", Ops: []vm.OpCode{vm.OpNop, vm.OpRet},
			Stmts: []int{0}, PrologueEnd: -1,
		},
	)
	prog := indexHandProgram(pkg)
	ix := debugger.NewProgramIndex(prog)

	tests := []struct {
		fn      string
		ip      int
		stmt    bool
		wantErr bool
	}{
		{"onlyPrologue", 0, false, true},
		{"nothing", 0, false, true},
		{"plain", 1, false, false},
		{"stmtInPrologue", 2, false, false},
		{"twoStmts", 2, true, false},
		{"stmtAtEnd", 1, true, false},
		{"noTable", 0, false, false},
		{"noTableStmt", 0, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.fn, func(t *testing.T) {
			fn := fns[tc.fn]
			require.NotNil(t, fn)
			ip, stmt, err := ix.EntryIP(fn)
			if tc.wantErr {
				require.Error(t, err)
				require.ErrorIs(t, err, debugger.ErrNoEntry)
				require.NotErrorIs(t, err, debugger.ErrNotInProgram)
				require.Zero(t, ip)
				require.False(t, stmt)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.ip, ip)
			require.Equal(t, tc.stmt, stmt)
		})
	}

	// The functions with no instructions have no address either.
	_, err := ix.Addr(fns["nothing"], 0)
	require.ErrorIs(t, err, debugger.ErrInvalidAddress)
	_, err = ix.FuncAtAddr(indexMustEncode(t, 0, indexLiteralOf(t, pkg, fns["nothing"]), 0))
	require.ErrorIs(t, err, debugger.ErrInvalidAddress)

	// Still a function of the program, with its extent.
	var listed []string
	for _, f := range ix.Funcs("") {
		listed = append(listed, f.Name)
	}
	require.Contains(t, listed, "nothing")
	for _, f := range ix.Funcs("nothing") {
		require.Zero(t, f.NumInstrs)
	}
}

func indexLiteralOf(t *testing.T, pkg *vm.CompiledPackage, fn *vm.Fn) int {
	t.Helper()
	for _, lit := range pkg.Fns() {
		if lit.Fn == fn {
			return lit.Index
		}
	}
	require.FailNow(t, "the function is not a literal of the package")
	return -1
}

func indexMustEncode(t *testing.T, pkg, fn, ip int) uint64 {
	t.Helper()
	addr, err := vm.EncodeAddr(pkg, fn, ip)
	require.NoError(t, err)
	return addr
}

func TestIndexHandBuiltFunctionWithPositions(t *testing.T) {
	// The statement starts of a hand-built function are found in its file, which the
	// package lists as a source.
	pkg, fns := indexHandPackage("main",
		indexHandFn{
			Name: "f", Ops: []vm.OpCode{vm.OpInitCallFrame, vm.OpNop, vm.OpNop, vm.OpRet},
			Stmts: []int{1, 2}, PrologueEnd: 1,
		},
	)
	ix := debugger.NewProgramIndex(indexHandProgram(pkg))

	pos, err := ix.ResolveLine("hand.b3", 2, 0)
	require.NoError(t, err)
	require.Equal(t, []debugger.StmtSite{{Fn: fns["f"], IP: 1}}, pos.Sites)

	// Line 1 has the prologue, which is not a statement.
	pos, err = ix.ResolveLine("hand.b3", 1, 0)
	require.NoError(t, err)
	require.Equal(t, 2, pos.Line)

	pos, err = ix.ResolveLine("hand.b3", 3, 1)
	require.NoError(t, err)
	require.Equal(t, 3, pos.Line)
	_, err = ix.ResolveLine("hand.b3", 3, 2)
	require.ErrorIs(t, err, debugger.ErrNoStatement)
	_, err = ix.ResolveLine("hand.b3", 4, 0)
	require.ErrorIs(t, err, debugger.ErrNoStatement)
}

func TestIndexPositionsOfAFileThatIsNotASource(t *testing.T) {
	// A statement that names a file the package does not list as a source is not in
	// the index of any file: the files of the index are the sources.
	e := vm.NewEmitter()
	idx := e.NewFn("f")
	e.PushFn(idx)
	e.DescribeFn(vm.FnDesc{Kind: vm.FnKindFunc, DeclPos: token.Pos{Filename: "ghost.b3", Line: 1, Col: 1},
		EndPos: token.Pos{Filename: "ghost.b3", Line: 5, Col: 1}})
	e.Emit(token.Pos{Filename: "ghost.b3", Line: 1, Col: 1}, vm.OpInitCallFrame, 0, 0)
	e.EndPrologue()
	e.MarkStmt(token.Pos{Filename: "ghost.b3", Line: 2, Col: 1})
	e.Emit(token.Pos{Filename: "ghost.b3", Line: 2, Col: 1}, vm.OpNop, 0, 0)
	e.Emit(token.Pos{Filename: "ghost.b3", Line: 5, Col: 1}, vm.OpRet, 0, 0)
	e.PopFn()
	pkg := e.ToCompiledPackage()
	pkg.Name = "main"
	pkg.Symbols = map[string]int{"f": idx}
	ix := debugger.NewProgramIndex(indexHandProgram(pkg))

	require.Empty(t, ix.Files())
	_, err := ix.ResolveFile("ghost.b3")
	require.ErrorIs(t, err, debugger.ErrFileNotFound)
	_, err = ix.ResolveLine("ghost.b3", 2, 0)
	require.ErrorIs(t, err, debugger.ErrFileNotFound)
	_, err = ix.FuncAtPos("ghost.b3", 2, 0)
	require.ErrorIs(t, err, debugger.ErrFileNotFound)

	// The function itself is known, and so is its position table.
	ref, err := ix.LookupFunc("f")
	require.NoError(t, err)
	loc, ok := ix.LocationOf(ref.Fn, 1)
	require.True(t, ok)
	require.True(t, loc.Stmt)
	require.Equal(t, "ghost.b3", loc.File)
	ip, stmt, err := ix.EntryIP(ref.Fn)
	require.NoError(t, err)
	require.Equal(t, 1, ip)
	require.True(t, stmt)
}

func TestIndexOfAProgramWithOddPackages(t *testing.T) {
	good, goodFns := indexHandPackage("main", indexHandFn{
		Name: "f", Ops: []vm.OpCode{vm.OpInitCallFrame, vm.OpNop, vm.OpRet}, Stmts: []int{1}, PrologueEnd: 1,
	})
	other, otherFns := indexHandPackage("other", indexHandFn{
		Name: "g", Ops: []vm.OpCode{vm.OpInitCallFrame, vm.OpRet}, PrologueEnd: 1,
	})

	// A literal that is a function of another package, one that is a nil function,
	// the same function twice, and symbols that point nowhere. The package keeps
	// what is its own, once.
	good.Literals = append(good.Literals,
		vm.Value(otherFns["g"]),
		vm.Value((*vm.Fn)(nil)),
		vm.Value(goodFns["f"]),
		vm.NewString("text"),
	)
	good.Symbols["foreign"] = len(good.Literals) - 4
	good.Symbols["nil"] = len(good.Literals) - 3
	good.Symbols["again"] = len(good.Literals) - 2
	good.Symbols["text"] = len(good.Literals) - 1
	good.Symbols["negative"] = -1
	good.Symbols["huge"] = 1 << 40

	// A nil package, the same package twice, and one with nothing in it.
	prog := &vm.Program{Packages: []*vm.CompiledPackage{nil, other, nil, other, {Name: "empty"}, good}}
	ix := debugger.NewProgramIndex(prog)

	// What is indexed is each function once, at its own package and first literal.
	var names []string
	for _, f := range ix.Funcs("") {
		names = append(names, f.QualifiedName())
	}
	require.Equal(t, []string{"other.g", "main.f"}, names)

	for _, f := range ix.Funcs("") {
		want, err := prog.AddrOf(f.Fn, 0)
		require.NoError(t, err)
		require.Equal(t, want, f.Addr, f.QualifiedName())
		got, err := ix.Addr(f.Fn, 0)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}

	// The names the package exports.
	ref, err := ix.LookupFunc("f")
	require.NoError(t, err)
	require.Same(t, goodFns["f"], ref.Fn)
	for _, name := range []string{"foreign", "nil", "text", "negative", "huge", "again"} {
		_, err := ix.LookupFunc(name)
		require.Error(t, err, name)
		require.ErrorIs(t, err, debugger.ErrFuncNotFound, name)
	}
	_, err = ix.LookupFunc("main.again")
	require.ErrorIs(t, err, debugger.ErrFuncNotFound)

	// An address of the package that holds nothing.
	_, _, err = ix.FnAt(indexMustEncode(t, 1, indexLiteralOf(t, other, otherFns["g"]), 0))
	require.NoError(t, err, "other is at position 1")
	_, _, err = ix.FnAt(indexMustEncode(t, 1, 0, 0))
	require.ErrorIs(t, err, debugger.ErrInvalidAddress, "literal 0 is the name of g")
	_, _, err = ix.FnAt(indexMustEncode(t, 0, 0, 0))
	require.ErrorIs(t, err, debugger.ErrInvalidAddress, "nil package")
	_, _, err = ix.FnAt(indexMustEncode(t, 2, 0, 0))
	require.ErrorIs(t, err, debugger.ErrInvalidAddress, "nil package")
	_, _, err = ix.FnAt(indexMustEncode(t, 3, 0, 0))
	require.ErrorIs(t, err, debugger.ErrInvalidAddress, "the package is listed twice")
	_, _, err = ix.FnAt(indexMustEncode(t, 4, 0, 0))
	require.ErrorIs(t, err, debugger.ErrInvalidAddress, "the empty package")

	indexExercise(t, ix)
}

func TestIndexOfAProgramWithTooManyPackages(t *testing.T) {
	// An address holds 16 bits of package: the functions of a package at a position
	// that does not fit have no address, which Program.AddrOf says too.
	pkg, fns := indexHandPackage("late", indexHandFn{
		Name: "f", Ops: []vm.OpCode{vm.OpInitCallFrame, vm.OpRet}, PrologueEnd: 1,
	})
	const position = 1<<16 + 5
	packages := make([]*vm.CompiledPackage, position+1)
	packages[position] = pkg
	prog := &vm.Program{Packages: packages}
	ix := debugger.NewProgramIndex(prog)

	_, wantErr := prog.AddrOf(fns["f"], 0)
	require.Error(t, wantErr)
	_, err := ix.Addr(fns["f"], 0)
	require.Error(t, err)
	require.ErrorIs(t, err, debugger.ErrInvalidAddress)

	// The function is still listed and found, with the address it cannot have.
	funcs := ix.Funcs("")
	require.Len(t, funcs, 1)
	require.Equal(t, position, funcs[0].PackageIndex)
	require.Zero(t, funcs[0].Addr)
	ref, err := ix.LookupFunc("late.f")
	require.NoError(t, err)
	require.Equal(t, position, ref.PackageIndex)

	indexExercise(t, ix)
}

func TestIndexOfNothing(t *testing.T) {
	builtin := &vm.CompiledPackage{
		Name:    "$global",
		Builtin: true,
		Literals: []vm.Value{
			vm.NewNativeFn(func(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) { return nil, nil }),
			vm.NewString("a value"),
		},
		Symbols: map[string]int{"print": 0, "version": 1},
	}

	for name, prog := range map[string]*vm.Program{
		"nil":            nil,
		"no packages":    {},
		"nil package":    {Packages: []*vm.CompiledPackage{nil}},
		"empty package":  {Packages: []*vm.CompiledPackage{{}}},
		"builtins only":  {Packages: []*vm.CompiledPackage{builtin}},
		"empty main":     {Packages: []*vm.CompiledPackage{builtin, {Name: "main"}}},
		"nil main":       {Packages: []*vm.CompiledPackage{builtin, nil}},
		"main is global": {Packages: []*vm.CompiledPackage{builtin, builtin}},
	} {
		t.Run(name, func(t *testing.T) {
			ix := debugger.NewProgramIndex(prog)
			require.Empty(t, ix.Files())
			require.Empty(t, ix.Funcs(""))
			indexExercise(t, ix)
		})
	}

	// The natives of a builtin-only program are found, through the main package that
	// is also $global, and what is not a function is not.
	ix := debugger.NewProgramIndex(&vm.Program{Packages: []*vm.CompiledPackage{builtin}})
	for _, name := range []string{"print", "$global.print", "global.print"} {
		ref, err := ix.LookupFunc(name)
		if name == "global.print" {
			require.Error(t, err)
			continue
		}
		require.NoError(t, err, name)
		require.True(t, ref.IsNative())
		require.Equal(t, "print", ref.Name)
		require.Equal(t, 0, ref.Literal)
		require.True(t, vm.Value(ref.Native) == builtin.Literals[0])
		require.Equal(t, "$global.print", ref.QualifiedName())
		require.Equal(t, "$global.print", ref.String(), "no position for a native function")
	}
	_, err := ix.LookupFunc("version")
	require.ErrorIs(t, err, debugger.ErrFuncNotFound)
	require.Contains(t, err.Error(), "is not a function")

	// A program of nothing is not a program with an entry.
	_, _, err = ix.FnAt(0)
	require.ErrorIs(t, err, debugger.ErrInvalidAddress)
}

// indexExercise calls every method of the index with inputs of every kind: it only
// has to not panic, and to return the errors that are documented.
func indexExercise(t *testing.T, ix *debugger.ProgramIndex) {
	t.Helper()

	known := []error{
		debugger.ErrFileNotFound, debugger.ErrAmbiguousFile, debugger.ErrInvalidPosition,
		debugger.ErrNoStatement, debugger.ErrFuncNotFound, debugger.ErrAmbiguousFunc,
		debugger.ErrNotInProgram, debugger.ErrInvalidAddress, debugger.ErrNoEntry,
	}
	requireKnown := func(err error) {
		t.Helper()
		if err == nil {
			return
		}
		for _, k := range known {
			if errors.Is(err, k) {
				return
			}
		}
		require.Fail(t, "an error that is none of the index's", "%v", err)
	}

	names := []string{
		"", " ", ".", "..", "/", "\\", "a", "main", "main.b3", "main.main", "print", "str.split",
		".f", "f.", "a.b.c", "$", "$init", "<inline>", "x/../y", strings.Repeat("a/", 500),
		"\x00", "é", "\xff\xfe", "main.\x00", "日本語.b3",
	}
	ints := []int{0, 1, -1, 2, 100, math.MaxInt, math.MinInt, math.MaxInt32, math.MinInt32}

	_ = ix.Files()
	_ = ix.Funcs("")
	_ = ix.Funcs("main")
	for _, name := range names {
		_, err := ix.ResolveFile(name)
		requireKnown(err)
		_ = ix.Funcs(name)

		_, err = ix.LookupFunc(name)
		requireKnown(err)

		for _, line := range ints {
			for _, col := range ints {
				_, err = ix.ResolveLine(name, line, col)
				requireKnown(err)
				_, err = ix.LineCandidates(name, line, col)
				requireKnown(err)
				_, err = ix.FuncAtPos(name, line, col)
				requireKnown(err)
			}
		}
	}

	_, ok := ix.LocationOf(nil, 0)
	require.False(t, ok)
	_, ok = ix.LocationOf(new(vm.Fn), -1)
	require.False(t, ok)
	_, _, err := ix.EntryIP(nil)
	require.ErrorIs(t, err, debugger.ErrNotInProgram)
	_, err = ix.Addr(nil, 0)
	require.ErrorIs(t, err, debugger.ErrNotInProgram)

	for _, addr := range []uint64{0, 1, math.MaxUint64, 1 << 63, 1 << 48, 1 << 24} {
		_, _, err = ix.FnAt(addr)
		requireKnown(err)
		_, err = ix.FuncAtAddr(addr)
		requireKnown(err)
	}
}

func TestIndexExerciseCompiledPrograms(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"single": {btesting.MainFile: indexSrcSingle},
		"script": {btesting.MainFile: indexSrcScript},
		"two":    indexTwoPackageFiles(),
		"paths":  indexPathsFiles(),
		"libs":   indexLibFiles(),
		"empty":  {btesting.MainFile: ""},
		"blank":  {btesting.MainFile: "\n\n\n"},
	} {
		t.Run(name, func(t *testing.T) {
			mainFile := btesting.MainFile
			if name == "paths" {
				mainFile = indexPathsMain
			}
			_, ix := indexBuild(t, files, mainFile)
			indexExercise(t, ix)
		})
	}
}

func TestIndexOfAnEmptyProgram(t *testing.T) {
	// An empty script is a main with nothing in it: it has no statement.
	prog, ix := indexBuildSource(t, "")

	require.Len(t, ix.Files(), 1)
	_, err := ix.ResolveLine(btesting.MainFile, 1, 0)
	require.ErrorIs(t, err, debugger.ErrNoStatement)

	ref, err := ix.LookupFunc("main")
	require.NoError(t, err)
	ip, stmt, err := ix.EntryIP(ref.Fn)
	require.NoError(t, err)
	require.False(t, stmt)
	require.Equal(t, ref.Fn.DebugInfo().PrologueEnd, ip)

	_, err = ix.FuncAtPos(btesting.MainFile, 1, 0)
	require.ErrorIs(t, err, debugger.ErrFuncNotFound)

	// The functions of the program are there all the same.
	require.Len(t, ix.Funcs(""), 3)
	_ = prog
}

// ---------------------------------------------------------------------------
// Immutability and concurrency

// indexSnapshot describes everything about the program that the index reads, and
// that nothing may change: the code, the position tables and the debug tables.
func indexSnapshot(prog *vm.Program) string {
	var sb strings.Builder
	for i, pkg := range prog.Packages {
		fmt.Fprintf(&sb, "package %d %s builtin=%v index=%d deps=%d\n",
			i, pkg.Name, pkg.Builtin, pkg.Index, len(pkg.Deps))
		fmt.Fprintf(&sb, "%+v\n", pkg.DebugInfo())
		fmt.Fprintf(&sb, "symbols %v\n", pkg.Symbols)
		for j, lit := range pkg.Literals {
			fmt.Fprintf(&sb, "literal %d %T %v\n", j, lit, lit)
		}
		for _, lit := range pkg.Fns() {
			fmt.Fprintf(&sb, "fn %d\n%+v\n%+v\n%+v\n", lit.Index,
				lit.Fn.DebugInfo(), lit.Fn.Instrs(), lit.Fn.Locations())
		}
	}
	return sb.String()
}

// indexQueryEverything asks the index what it can be asked about every function,
// file and name of the program, and returns the answers as one string.
func indexQueryEverything(ix *debugger.ProgramIndex) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%+v\n", ix.Files())
	for _, f := range ix.Funcs("") {
		fmt.Fprintf(&sb, "%+v\n", f)
		n := f.NumInstrs
		for ip := -1; ip <= n; ip++ {
			addr, err := ix.Addr(f.Fn, ip)
			fmt.Fprintf(&sb, "%d %v %v\n", ip, addr, err)
			loc, ok := ix.LocationOf(f.Fn, ip)
			fmt.Fprintf(&sb, "%+v %v\n", loc, ok)
			fn, gotIP, err := ix.FnAt(addr)
			fmt.Fprintf(&sb, "%p %d %v\n", fn, gotIP, err)
		}
		ip, stmt, err := ix.EntryIP(f.Fn)
		fmt.Fprintf(&sb, "entry %d %v %v\n", ip, stmt, err)
	}
	for _, file := range ix.Files() {
		for line := 1; line <= 60; line++ {
			for _, col := range []int{0, 1, 5, 30} {
				pos, err := ix.ResolveLine(file.Path, line, col)
				fmt.Fprintf(&sb, "%s:%d:%d %+v %v\n", file.Path, line, col, pos, err)
				info, err := ix.FuncAtPos(file.Path, line, col)
				fmt.Fprintf(&sb, "%+v %v\n", info, err)
			}
		}
		cands, err := ix.LineCandidates(file.Path, 1, 100)
		fmt.Fprintf(&sb, "%+v %v\n", cands, err)
	}
	for _, name := range []string{"main", "print", "str.split", "greet.hello", "hex.encode", "nothing", "helper"} {
		ref, err := ix.LookupFunc(name)
		fmt.Fprintf(&sb, "%s %+v %v\n", name, ref, err)
	}
	return sb.String()
}

func TestIndexDoesNotChangeTheProgram(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"single": {btesting.MainFile: indexSrcSingle},
		"script": {btesting.MainFile: indexSrcScript},
		"two":    indexTwoPackageFiles(),
		"libs":   indexLibFiles(),
	} {
		t.Run(name, func(t *testing.T) {
			prog := btesting.CompileFiles(t, files, "main.b3", btesting.RetainSources)
			before := indexSnapshot(prog)
			require.Contains(t, before, "fn ")

			// Building the index changes nothing, and neither does asking it
			// everything.
			ix := debugger.NewProgramIndex(prog)
			require.Equal(t, before, indexSnapshot(prog), "NewProgramIndex changed the program")

			answers := indexQueryEverything(ix)
			require.Equal(t, before, indexSnapshot(prog), "a query changed the program")

			// A second index of the same program gives the same answers.
			again := debugger.NewProgramIndex(prog)
			require.Equal(t, answers, indexQueryEverything(again))
			require.Equal(t, before, indexSnapshot(prog))
		})
	}
}

func TestIndexDoesNotReadTheCode(t *testing.T) {
	// The engine patches an OpBreak in place of an instruction, and takes it out
	// again. The index never reads instructions: only how many there are, which a
	// patch does not change. It answers the same with breakpoints in.
	prog, ix := indexBuildSource(t, indexSrcSingle)
	before := indexQueryEverything(ix)

	var patched []struct {
		fn   *vm.Fn
		ip   int
		orig vm.Instr
	}
	for _, f := range indexAllFns(prog) {
		for ip := 1; ip < len(f.Fn.Instrs()); ip += 3 {
			orig := f.Fn.PatchBreak(ip)
			patched = append(patched, struct {
				fn   *vm.Fn
				ip   int
				orig vm.Instr
			}{f.Fn, ip, orig})
		}
	}
	require.NotEmpty(t, patched)

	// The queries that do not read the code are the same with the patches in. The
	// snapshot is not compared, since the code is what has changed.
	require.Equal(t, before, indexQueryEverything(ix))

	for _, p := range patched {
		p.fn.RestoreInstr(p.ip, p.orig)
	}
	require.Equal(t, before, indexQueryEverything(ix))
}

func TestIndexConcurrentReaders(t *testing.T) {
	prog, ix := indexBuild(t, indexTwoPackageFiles(), "main.b3")
	_ = prog

	expect := indexQueryEverything(ix)

	const readers = 8
	answers := make([]string, readers)
	var wg sync.WaitGroup
	for i := 0; i < readers; i++ {
		wg.Go(func() {
			// The same questions as the expectation, and some more in between.
			for round := 0; round < 3; round++ {
				answers[i] = indexQueryEverything(ix)
				for _, f := range ix.Funcs("") {
					_, _ = ix.Addr(f.Fn, 0)
				}
				_, _ = ix.ResolveFile("a.b3")
				_, _ = ix.LookupFunc("greet.hello")
			}
		})
	}
	wg.Wait()
	for i, answer := range answers {
		require.Equal(t, expect, answer, "reader %d", i)
	}
}

func TestIndexConcurrentWithPatching(t *testing.T) {
	// The readers run while the code is patched and restored, as the engine does it
	// while the world is stopped, at the same time that another goroutine asks the
	// index something (the DAP server). The index does not touch the instructions,
	// so there is no race, which -race would report.
	prog, ix := indexBuildSource(t, indexSrcSingle)

	fns := indexAllFns(prog)
	addrs := make([]uint64, 0, 64)
	for _, f := range fns {
		addr, err := ix.Addr(f.Fn, 1)
		if err == nil {
			addrs = append(addrs, addr)
		}
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				for _, addr := range addrs {
					_, _, _ = ix.FnAt(addr)
					_, _ = ix.FuncAtAddr(addr)
				}
				for _, f := range fns {
					_, _ = ix.LocationOf(f.Fn, 1)
					_, _, _ = ix.EntryIP(f.Fn)
				}
				_, _ = ix.ResolveLine(btesting.MainFile, 30, 0)
			}
		})
	}

	for round := 0; round < 200; round++ {
		for _, f := range fns {
			orig := f.Fn.PatchBreak(1)
			f.Fn.RestoreInstr(1, orig)
		}
	}
	close(stop)
	wg.Wait()
}

// ---------------------------------------------------------------------------
// Fuzzing

// indexFuzzFiles is the program the fuzz tests run on: files in directories, two
// with one name, a package of several files, and a main with loops and lambdas.
func indexFuzzFiles() (files map[string]string, mainFile string) {
	mainFile = filepath.Join("app", "main.b3")
	return map[string]string{
		mainFile: `import "//greet"
import "//x"
import "//y"

var g = 1

func main() {
	var a = 0; var b = 0
	for i in [1, 2] { print(i, a, b) }
	[1, 2] | filter(func(v) {
		return v > 1
	}) | print
	print(greet.hello("w"), x.f(), y.g(), g)
}
`,
		filepath.Join("app", "greet", "a.b3"): indexSrcGreetA,
		filepath.Join("app", "greet", "b.b3"): indexSrcGreetB,
		filepath.Join("app", "x", "util.b3"):  "func f() {}\n",
		filepath.Join("app", "x", "abc.b3"):   "func h() {}\n",
		filepath.Join("app", "y", "util.b3"):  "func g() {}\n",
	}, mainFile
}

// indexCheckKnown fails the test unless err is nil or matches one of the errors.
func indexCheckKnown(t *testing.T, err error, known ...error) {
	t.Helper()
	if err == nil {
		return
	}
	for _, k := range known {
		if errors.Is(err, k) {
			return
		}
	}
	t.Fatalf("unexpected error: %v", err)
}

// indexCheckResolution checks that what the index answers about file name and
// position line:col is consistent, against what the other methods say.
func indexCheckResolution(
	t *testing.T,
	prog *vm.Program,
	ix *debugger.ProgramIndex,
	name string,
	line, col int,
) {
	t.Helper()

	paths := map[string]bool{}
	for _, f := range ix.Files() {
		paths[f.Path] = true
	}

	path, err := ix.ResolveFile(name)
	indexCheckKnown(t, err, debugger.ErrFileNotFound, debugger.ErrAmbiguousFile)
	if err == nil {
		require.True(t, paths[path], "%q resolves to %q, which is not a file", name, path)
		again, err := ix.ResolveFile(path)
		require.NoError(t, err)
		require.Equal(t, path, again, "the recorded path resolves to itself")
	} else {
		require.Empty(t, path)
		var notFound *debugger.FileNotFoundError
		var ambiguous *debugger.AmbiguousFileError
		require.True(t, errors.As(err, &notFound) != errors.As(err, &ambiguous))
		if ambiguous != nil {
			require.GreaterOrEqual(t, len(ambiguous.Candidates), 2)
			require.True(t, slices.IsSorted(ambiguous.Candidates))
			for _, c := range ambiguous.Candidates {
				require.True(t, paths[c])
			}
		}
	}

	pos, err := ix.ResolveLine(name, line, col)
	indexCheckKnown(t, err, debugger.ErrFileNotFound, debugger.ErrAmbiguousFile,
		debugger.ErrInvalidPosition, debugger.ErrNoStatement)
	if err == nil {
		require.NoError(t, indexResolvedAs(ix, name, path))
		require.Equal(t, path, pos.File)
		require.GreaterOrEqual(t, line, 1)
		require.GreaterOrEqual(t, col, 0)
		require.True(t, pos.Line > line || (pos.Line == line && pos.Col >= col),
			"%s:%d:%d bound to the earlier %d:%d", name, line, col, pos.Line, pos.Col)
		require.NotEmpty(t, pos.Sites)

		for _, site := range pos.Sites {
			loc, ok := ix.LocationOf(site.Fn, site.IP)
			require.True(t, ok)
			require.True(t, loc.Stmt)
			require.Equal(t, [3]any{pos.File, pos.Line, pos.Col}, [3]any{loc.File, loc.Line, loc.Col})
			_, err := ix.Addr(site.Fn, site.IP)
			require.NoError(t, err)
		}

		// The first candidate at or after the position, which is a linear search.
		all, err := ix.LineCandidates(path, 1, math.MaxInt)
		require.NoError(t, err)
		var want *debugger.StmtPos
		for i := range all {
			c := &all[i]
			if c.Line > line || (c.Line == line && c.Col >= col) {
				want = c
				break
			}
		}
		require.NotNil(t, want)
		require.Equal(t, *want, pos)
	} else if errors.Is(err, debugger.ErrNoStatement) {
		all, cerr := ix.LineCandidates(path, 1, math.MaxInt)
		require.NoError(t, cerr)
		for _, c := range all {
			require.False(t, c.Line > line || (c.Line == line && c.Col >= col), "%+v is at or after %d:%d", c, line, col)
		}
	}

	cands, err := ix.LineCandidates(name, line, col)
	indexCheckKnown(t, err, debugger.ErrFileNotFound, debugger.ErrAmbiguousFile)
	for i, c := range cands {
		require.GreaterOrEqual(t, c.Line, max(line, 1))
		require.LessOrEqual(t, c.Line, col)
		require.NotEmpty(t, c.Sites)
		if i > 0 {
			p := cands[i-1]
			require.True(t, p.Line < c.Line || (p.Line == c.Line && p.Col < c.Col))
		}
	}

	info, err := ix.FuncAtPos(name, line, col)
	indexCheckKnown(t, err, debugger.ErrFileNotFound, debugger.ErrAmbiguousFile,
		debugger.ErrInvalidPosition, debugger.ErrFuncNotFound)
	if err == nil {
		require.True(t, slices.ContainsFunc(ix.Funcs(""), func(f debugger.FuncInfo) bool { return f == info }))
		at, err := ix.FuncAtAddr(info.Addr)
		if info.NumInstrs > 0 {
			require.NoError(t, err)
			require.Equal(t, info, at)
		}
	}

	ref, err := ix.LookupFunc(name)
	indexCheckKnown(t, err, debugger.ErrFuncNotFound, debugger.ErrAmbiguousFunc)
	if err == nil {
		require.Same(t, prog.Packages[ref.PackageIndex], ref.Package)
		lit := ref.Package.Literals[ref.Literal]
		if ref.IsNative() {
			require.True(t, vm.Value(ref.Native) == lit)
		} else {
			require.Same(t, lit, ref.Fn)
			ip, _, err := ix.EntryIP(ref.Fn)
			indexCheckKnown(t, err, debugger.ErrNoEntry)
			if err == nil {
				require.Less(t, ip, len(ref.Fn.Instrs()))
			}
		}
		require.Equal(t, ref.Package.Name+"."+ref.Name, ref.QualifiedName())
	} else {
		require.Zero(t, ref)
		var notFound *debugger.FuncNotFoundError
		var ambiguous *debugger.AmbiguousFuncError
		require.True(t, errors.As(err, &notFound) != errors.As(err, &ambiguous))
		if ambiguous != nil {
			require.GreaterOrEqual(t, len(ambiguous.Candidates), 2)
		}
	}
}

// indexResolvedAs checks that ResolveFile gives path for name.
func indexResolvedAs(ix *debugger.ProgramIndex, name, path string) error {
	got, err := ix.ResolveFile(name)
	if err != nil {
		return err
	}
	if got != path {
		return fmt.Errorf("ResolveFile(%q) is %q, but the position is in %q", name, got, path)
	}
	return nil
}

func FuzzIndexResolve(f *testing.F) {
	files, mainFile := indexFuzzFiles()
	prog := btesting.CompileFiles(f, files, mainFile)
	ix := debugger.NewProgramIndex(prog)

	for _, seed := range []struct {
		name      string
		line, col int
	}{
		{"main.b3", 7, 0},
		{"app/main.b3", 9, 2},
		{"./app/main.b3", 10, 3},
		{"/home/me/app/main.b3", 12, 100},
		{"util.b3", 1, 1},
		{"x/util.b3", 1, 0},
		{"c.b3", 1, 1},
		{"abc.b3", 1, 1},
		{"a.b3", 3, 1},
		{`greet\b.b3`, 5, 0},
		{"greet.hello", 1, 1},
		{"main/greet.hello", 0, 0},
		{"hex.encode", -1, -1},
		{"print", math.MaxInt, math.MaxInt},
		{"path/filepath.join", 3, 3},
		{"main", 7, 0},
		{"", 0, 0},
		{".", 1, 1},
		{"..", 1, 1},
		{"a..b", 2, 2},
		{"$init", 6, 1},
		{"x.f", 4, 4},
	} {
		f.Add(seed.name, seed.line, seed.col)
	}

	f.Fuzz(func(t *testing.T, name string, line, col int) {
		indexCheckResolution(t, prog, ix, name, line, col)
	})
}

func FuzzIndexAddr(f *testing.F) {
	files, mainFile := indexFuzzFiles()
	prog := btesting.CompileFiles(f, files, mainFile)
	ix := debugger.NewProgramIndex(prog)

	mainIndex := prog.MainPackageIndex()
	for _, seed := range []uint64{
		0, 1, math.MaxUint64,
		uint64(mainIndex) << 48,
		uint64(mainIndex)<<48 | 1<<24,
		uint64(mainIndex)<<48 | 1<<24 | 3,
		uint64(mainIndex)<<48 | 2<<24 | 1,
		uint64(mainIndex+1) << 48,
	} {
		f.Add(seed, int(seed&0xff))
	}

	f.Fuzz(func(t *testing.T, addr uint64, ip int) {
		// The same answer as the program's: both fail, or both give the function.
		wantFn, wantIP, wantErr := prog.FnAt(addr)
		fn, gotIP, err := ix.FnAt(addr)
		require.Equal(t, wantErr == nil, err == nil, "%s: %v / %v", vm.FormatAddr(addr), wantErr, err)
		if err == nil {
			require.Same(t, wantFn, fn)
			require.Equal(t, wantIP, gotIP)

			// And it is the inverse of Addr.
			back, err := ix.Addr(fn, gotIP)
			require.NoError(t, err)
			require.Equal(t, addr, back)

			info, err := ix.FuncAtAddr(addr)
			require.NoError(t, err)
			require.Same(t, fn, info.Fn)
			require.LessOrEqual(t, info.Addr, addr)
			require.Less(t, addr-info.Addr, uint64(info.NumInstrs))
		} else {
			require.ErrorIs(t, err, debugger.ErrInvalidAddress)
			require.Nil(t, fn)
		}

		// An ip of a function: both give an address or both fail.
		for _, f := range ix.Funcs("") {
			want, wantErr := prog.AddrOf(f.Fn, ip)
			got, err := ix.Addr(f.Fn, ip)
			require.Equal(t, wantErr == nil, err == nil, "ip %d: %v / %v", ip, wantErr, err)
			if err == nil {
				require.Equal(t, want, got)
			}
			loc, ok := ix.LocationOf(f.Fn, ip)
			if ip < 0 || ip >= f.NumInstrs {
				require.False(t, ok)
			} else if ok {
				require.LessOrEqual(t, loc.IP, ip)
			}
		}
	})
}
