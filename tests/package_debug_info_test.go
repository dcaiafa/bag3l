package tests

import (
	"crypto/sha256"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	"github.com/stretchr/testify/require"
)

// The tests in this file compile programs and look at the debug table of their
// packages, (*vm.CompiledPackage).DebugInfo, and at the accessors that walk a
// program.
//
// Most of them use the program of twoPackageFiles: the main package, one file,
// and the package greet, three files, which the main package imports. They
// compile it from a memory file system, the way internal/btesting and cmd/bag3l
// (for `-c`) do.

const (
	// twoPackageMain is main.b3. Line and column numbers in the expectations are
	// those of this text. The script parameters come first in the file, and the
	// blank identifier takes no global.
	twoPackageMain = `!param verbose = false
!flag level {type: "int"}

import "//greet"
import up "str"

var total = 0
var first, _, third = 1, 2, 3

func shout(s) {
	return up.to_upper(greet.hello(s))
}

func main() {
	print(shout("x"), total, first, third, verbose, level)
}
`

	// greetA, greetB and greetEmpty are the files of the package greet. Both a.b3
	// and b.b3 import the package str, under different names. a.b3 has non-ASCII
	// text and no newline at the end, so a retained text is only equal to it if it
	// is its exact bytes, and empty.b3 is empty.
	greetA = `// héllo, wörld
import up "str"

var prefix = "hello "

func hello(name) {
	return up.to_upper(prefix) + name
}`

	greetB = `import "str"
import hx "encoding/hex"

var suffix = "!"

func bye(name) {
	return str.to_lower(name) + suffix + hx.encode("a")
}
`

	greetEmpty = ``
)

var (
	greetAPath     = filepath.Join("greet", "a.b3")
	greetBPath     = filepath.Join("greet", "b.b3")
	greetEmptyPath = filepath.Join("greet", "empty.b3")
)

// twoPackageFiles returns the files of the program, by path.
func twoPackageFiles() map[string]string {
	return map[string]string{
		"main.b3":      twoPackageMain,
		greetAPath:     greetA,
		greetBPath:     greetB,
		greetEmptyPath: greetEmpty,
	}
}

// compileFiles compiles the program in the file mainFile of a memory file system
// holding files, the way cmd/bag3l compiles one: with the builtin packages
// registered, and the path of the program as the compiler is given it.
func compileFiles(
	t *testing.T,
	files map[string]string,
	mainFile string,
	retain bool,
) *vm.Program {
	t.Helper()

	c := compiler.New()
	lib.RegisterAll(c)

	memFS := fs.NewMem()
	for file, text := range files {
		memFS.Put(file, []byte(text))
	}
	c.SetFS(memFS)
	c.SetRetainSources(retain)

	prog, err := c.Compile(mainFile)
	require.NoError(t, err)
	return prog
}

// pkgNamed returns the one package of prog called name.
func pkgNamed(t *testing.T, prog *vm.Program, name string) *vm.CompiledPackage {
	t.Helper()

	var found *vm.CompiledPackage
	for _, pkg := range prog.Packages {
		if pkg.Name != name {
			continue
		}
		require.Nil(t, found, "more than one package named %s", name)
		found = pkg
	}
	require.NotNil(t, found, "no package named %s", name)
	return found
}

// importedNames resolves a table of imports, local name to index into pkg.Deps,
// to local name to the name of the package imported. The order of the Deps of a
// package that is not the main one is not specified, so the tests compare
// package names, never indices.
func importedNames(
	t *testing.T,
	pkg *vm.CompiledPackage,
	imports map[string]int,
) map[string]string {
	t.Helper()

	names := make(map[string]string, len(imports))
	for name, index := range imports {
		require.Less(t, index, len(pkg.Deps), "import %s of %s", name, pkg.Name)
		names[name] = pkg.Deps[index].Name
	}
	return names
}

// requireFunctions checks that the function table of pkg lists exactly the
// functions called names, each at the literal index of a *vm.Fn of that name, and
// is the Symbols table of the package.
func requireFunctions(t *testing.T, pkg *vm.CompiledPackage, names ...string) {
	t.Helper()

	functions := pkg.DebugInfo().Functions
	require.Len(t, functions, len(names), "%s", pkg.Name)
	for _, name := range names {
		index, ok := functions[name]
		require.True(t, ok, "%s: no function %s", pkg.Name, name)
		fn, ok := pkg.Literals[index].(*vm.Fn)
		require.True(t, ok, "%s: literal %d of %s is not a function", pkg.Name, index, name)
		require.Equal(t, name, fn.NameForTest())
	}
	require.Equal(t, pkg.Symbols, functions, "%s", pkg.Name)
}

// requirePositionFilesAreSources checks that every file name in the position
// tables of the functions of pkg is the path of a source of the package, and that
// the table of imports has an entry for each of the sources and for nothing else.
func requirePositionFilesAreSources(t *testing.T, pkg *vm.CompiledPackage) {
	t.Helper()

	info := pkg.DebugInfo()

	paths := make(map[string]bool)
	for _, src := range info.Sources {
		paths[src.Path] = true
		require.Contains(t, info.FileImports, src.Path, "%s", pkg.Name)
	}
	require.Len(t, info.FileImports, len(info.Sources), "%s", pkg.Name)

	for _, lit := range pkg.Fns() {
		for _, loc := range lit.Fn.Locations() {
			if loc.File == "" {
				// Code the compiler synthesized.
				continue
			}
			require.True(t, paths[loc.File],
				"%s: %s: position in %q, which is not a source", pkg.Name,
				lit.Fn.NameForTest(), loc.File)
		}
	}
}

// expectedSource is the SourceInfo of a file with the given path and text.
func expectedSource(file, text string, retain bool) vm.SourceInfo {
	src := vm.SourceInfo{
		Path:   file,
		SHA256: sha256.Sum256([]byte(text)),
	}
	if retain {
		src.Text = text
		src.HasText = true
	}
	return src
}

// opOperands returns the first operand of each instruction of fn that has the
// given opcode, in order.
func opOperands(fn *vm.Fn, op vm.OpCode) []int {
	var operands []int
	for _, instr := range fn.Instrs() {
		if instr.Op() == op {
			operands = append(operands, int(instr.Op1()))
		}
	}
	return operands
}

func TestPkgDebugInfoMainPackage(t *testing.T) {
	prog := compileFiles(t, twoPackageFiles(), "main.b3", false)
	main := prog.MainPackage()
	require.Equal(t, "main", main.Name)
	info := main.DebugInfo()

	// The script parameters are globals, numbered before the variables of the
	// file. The blank identifier has no slot and no entry.
	require.Equal(t, []vm.GlobalInfo{
		{Name: "verbose", Index: 0, DeclPos: srcPos(1, 1)}, // the !param token
		{Name: "level", Index: 1, DeclPos: srcPos(2, 1)},   // the !flag token
		{Name: "total", Index: 2, DeclPos: srcPos(7, 5)},
		{Name: "first", Index: 3, DeclPos: srcPos(8, 5)},
		{Name: "third", Index: 4, DeclPos: srcPos(8, 15)},
	}, info.Globals)

	// The index of a global is the operand of the instructions that access it.
	// main reads the globals in the order its print call names them.
	mainFn := main.Literals[info.Functions["main"]].(*vm.Fn)
	require.Equal(t, []int{2, 3, 4, 0, 1}, opOperands(mainFn, vm.OpLoadGlobal))
	initFn := main.Literals[info.Functions["$init"]].(*vm.Fn)
	stores := opOperands(initFn, vm.OpStoreGlobal)
	slices.Sort(stores)
	require.Equal(t, []int{0, 2, 3, 4}, stores)

	// $init and $main are functions of the package, like the ones the user wrote.
	requireFunctions(t, main, "shout", "main", "$init", "$main")

	// The main package imports every builtin package automatically, under the last
	// element of its path, and `$global` among them. The imports of the file are
	// the ones its `import` statements declare.
	autoImports := make(map[string]string)
	for _, dep := range main.Deps[1:] {
		if dep.Builtin {
			autoImports[path.Base(dep.Name)] = dep.Name
		}
	}
	require.Equal(t, autoImports, importedNames(t, main, info.PkgImports))
	require.Equal(t, "str", autoImports["str"])
	require.Equal(t, "encoding/hex", autoImports["hex"])
	require.Equal(t, "path/filepath", autoImports["filepath"])
	require.Equal(t, "$global", autoImports["$global"])
	require.NotContains(t, info.PkgImports, "greet")
	require.NotContains(t, info.PkgImports, "up")

	require.Equal(t, map[string]string{"greet": "main/greet", "up": "str"},
		importedNames(t, main, info.FileImports["main.b3"]))
	require.Len(t, info.FileImports, 1)

	require.Equal(t, []vm.SourceInfo{
		expectedSource("main.b3", twoPackageMain, false),
	}, info.Sources)
	requirePositionFilesAreSources(t, main)
}

func TestPkgDebugInfoImportedPackage(t *testing.T) {
	prog := compileFiles(t, twoPackageFiles(), "main.b3", false)
	greet := pkgNamed(t, prog, "main/greet")
	require.False(t, greet.Builtin)
	info := greet.DebugInfo()

	// The globals are numbered in the order of the files, which the compiler reads
	// sorted by name.
	require.Equal(t, []vm.GlobalInfo{
		{Name: "prefix", Index: 0, DeclPos: vm.SourcePos{File: greetAPath, Line: 4, Col: 5}},
		{Name: "suffix", Index: 1, DeclPos: vm.SourcePos{File: greetBPath, Line: 4, Col: 5}},
	}, info.Globals)
	initFn := greet.Literals[info.Functions["$init"]].(*vm.Fn)
	stores := opOperands(initFn, vm.OpStoreGlobal)
	slices.Sort(stores)
	require.Equal(t, []int{0, 1}, stores)

	// $init is there, $main and the imports of the main package are not.
	requireFunctions(t, greet, "hello", "bye", "$init")
	require.Empty(t, info.PkgImports)

	// The files import the same package under different names. A file sees its
	// own imports only, and a file with none has an empty table.
	require.Equal(t, map[string]string{"up": "str"},
		importedNames(t, greet, info.FileImports[greetAPath]))
	require.Equal(t, map[string]string{"str": "str", "hx": "encoding/hex"},
		importedNames(t, greet, info.FileImports[greetBPath]))
	require.Empty(t, info.FileImports[greetEmptyPath])
	require.Contains(t, info.FileImports, greetEmptyPath)
	require.Len(t, info.FileImports, 3)

	// The key is the file name of the positions of the code. hello, in a.b3, uses
	// up; bye, in b.b3, uses str and hx.
	hello := greet.Literals[info.Functions["hello"]].(*vm.Fn)
	bye := greet.Literals[info.Functions["bye"]].(*vm.Fn)
	for _, loc := range hello.Locations() {
		if loc.Stmt {
			require.Equal(t, greetAPath, loc.File)
			require.Contains(t, info.FileImports[greetAPath], "up")
		}
	}
	for _, loc := range bye.Locations() {
		if loc.Stmt {
			require.Equal(t, greetBPath, loc.File)
			require.Contains(t, info.FileImports[greetBPath], "str")
			require.Contains(t, info.FileImports[greetBPath], "hx")
		}
	}

	// The sources are in the order the files were compiled in.
	require.Equal(t, []vm.SourceInfo{
		expectedSource(greetAPath, greetA, false),
		expectedSource(greetBPath, greetB, false),
		expectedSource(greetEmptyPath, greetEmpty, false),
	}, info.Sources)
	requirePositionFilesAreSources(t, greet)
}

func TestPkgDebugInfoSources(t *testing.T) {
	for _, retain := range []bool{false, true} {
		t.Run(fmt.Sprintf("retain=%v", retain), func(t *testing.T) {
			files := twoPackageFiles()
			prog := compileFiles(t, files, "main.b3", retain)

			expected := map[string][]string{
				"main":       {"main.b3"},
				"main/greet": {greetAPath, greetBPath, greetEmptyPath},
			}
			for pkgName, paths := range expected {
				info := pkgNamed(t, prog, pkgName).DebugInfo()
				require.Len(t, info.Sources, len(paths), pkgName)
				for i, file := range paths {
					src := info.Sources[i]
					require.Equal(t, file, src.Path, pkgName)

					// The hash is of the bytes of the file, whether or not they were
					// retained.
					require.Equal(t, sha256.Sum256([]byte(files[file])), src.SHA256, file)

					// The text is there when the compiler was asked to retain it, and
					// then it is exactly the file, even when that is nothing at all.
					require.Equal(t, retain, src.HasText, file)
					if retain {
						require.Equal(t, files[file], src.Text, file)
					} else {
						require.Empty(t, src.Text, file)
					}
				}
			}

			// The builtin packages have no source, in either mode.
			require.Empty(t, pkgNamed(t, prog, "str").DebugInfo().Sources)
		})
	}
}

func TestPkgDebugInfoInline(t *testing.T) {
	// cmd/bag3l compiles the argument of -c as the only file of a memory file
	// system, which it names <inline>.
	const inline = "<inline>"

	// A script, as `-c` programs usually are: its statements are the statements of
	// the main function the compiler synthesizes. It imports a package, and has a
	// variable and a function, none of which is a global.
	const script = `import "str"
var greeting = "hi"
func shout(s) { return str.to_upper(s) + greeting }
print(shout("x"))`

	// A program with a main function has globals.
	const program = `import "str"
var counter = 0
func main() { counter++; print(str.to_upper("x")) }`

	for _, retain := range []bool{false, true} {
		t.Run(fmt.Sprintf("retain=%v", retain), func(t *testing.T) {
			t.Run("script", func(t *testing.T) {
				prog := compileFiles(t, map[string]string{inline: script}, inline, retain)
				main := prog.MainPackage()
				info := main.DebugInfo()

				require.Equal(t, []vm.SourceInfo{
					expectedSource(inline, script, retain),
				}, info.Sources)
				require.Equal(t, map[string]string{"str": "str"},
					importedNames(t, main, info.FileImports[inline]))
				require.Len(t, info.FileImports, 1)
				require.Empty(t, info.Globals)
				requireFunctions(t, main, "main", "$init", "$main")
				requirePositionFilesAreSources(t, main)
			})

			t.Run("program", func(t *testing.T) {
				prog := compileFiles(t, map[string]string{inline: program}, inline, retain)
				main := prog.MainPackage()
				info := main.DebugInfo()

				require.Equal(t, []vm.SourceInfo{
					expectedSource(inline, program, retain),
				}, info.Sources)
				require.Equal(t, []vm.GlobalInfo{
					{Name: "counter", Index: 0, DeclPos: vm.SourcePos{File: inline, Line: 2, Col: 5}},
				}, info.Globals)
				requireFunctions(t, main, "main", "$init", "$main")
				requirePositionFilesAreSources(t, main)
			})
		})
	}
}

func TestPkgDebugInfoSimpleScript(t *testing.T) {
	// A script without `func main` is wrapped in a synthesized main function, so
	// its variables are locals of main, and its functions are closures of main.
	// The package has no named globals and no functions but the synthesized ones.
	files := map[string]string{"main.b3": `var x = 1
var y = 2

func f() {
	return x + y
}

print(f())
`}
	prog := compileFiles(t, files, "main.b3", false)
	main := prog.MainPackage()
	info := main.DebugInfo()

	require.Empty(t, info.Globals)
	requireFunctions(t, main, "main", "$init", "$main")

	mainFn := main.Literals[info.Functions["main"]].(*vm.Fn)
	mainInfo := mainFn.DebugInfo()
	require.Equal(t, vm.FnKindFunc, mainInfo.Kind)
	var locals []string
	for _, l := range mainInfo.Locals {
		locals = append(locals, l.Name)
	}
	require.Equal(t, []string{"x", "y", "f"}, locals)

	var fFn *vm.Fn
	for _, lit := range main.Fns() {
		if lit.Fn.NameForTest() == "f" {
			fFn = lit.Fn
		}
	}
	require.NotNil(t, fFn)
	require.Equal(t, vm.FnKindClosure, fFn.DebugInfo().Kind)
	require.Same(t, mainFn, fFn.DebugInfo().Parent)
	require.NotContains(t, info.Functions, "f")
}

func TestPkgDebugInfoParamGlobals(t *testing.T) {
	// The script parameters are globals even in a script without `func main`,
	// where the variables are not. A parameter is named by the variable it is in
	// the program, not by the name it has on the command line.
	files := map[string]string{"main.b3": `!param count = 1 {name: "n"}
!flag dry_run
!param zero {desc: "no default"}

var x = 1
print(count, dry_run, zero, x)
`}
	prog := compileFiles(t, files, "main.b3", false)
	info := prog.MainPackage().DebugInfo()

	require.Equal(t, []vm.GlobalInfo{
		{Name: "count", Index: 0, DeclPos: srcPos(1, 1)},
		{Name: "dry_run", Index: 1, DeclPos: srcPos(2, 1)},
		{Name: "zero", Index: 2, DeclPos: srcPos(3, 1)},
	}, info.Globals)

	// The same program with a main function: the variable is a global too, after
	// the parameters.
	files["main.b3"] = `!param count = 1 {name: "n"}
!flag dry_run
!param zero {desc: "no default"}

var x = 1
func main() {
	print(count, dry_run, zero, x)
}
`
	prog = compileFiles(t, files, "main.b3", false)
	info = prog.MainPackage().DebugInfo()
	require.Equal(t, []vm.GlobalInfo{
		{Name: "count", Index: 0, DeclPos: srcPos(1, 1)},
		{Name: "dry_run", Index: 1, DeclPos: srcPos(2, 1)},
		{Name: "zero", Index: 2, DeclPos: srcPos(3, 1)},
		{Name: "x", Index: 3, DeclPos: srcPos(5, 5)},
	}, info.Globals)
}

func TestPkgDebugInfoIsACopy(t *testing.T) {
	prog := compileFiles(t, twoPackageFiles(), "main.b3", true)

	for _, name := range []string{"main", "main/greet", "str"} {
		pkg := pkgNamed(t, prog, name)

		// Compare the text of the table: it cannot share anything with the copy the
		// test breaks.
		before := fmt.Sprintf("%+v", pkg.DebugInfo())
		symbols := fmt.Sprintf("%v", pkg.Symbols)

		changed := pkg.DebugInfo()
		if len(changed.Globals) > 0 {
			changed.Globals[0].Name = "changed"
			changed.Globals[0].DeclPos.Line = -1
		}
		for k := range changed.Functions {
			changed.Functions[k] = -1
		}
		changed.Functions["added"] = -1
		for k := range changed.PkgImports {
			changed.PkgImports[k] = -1
		}
		changed.PkgImports["added"] = -1
		for _, imports := range changed.FileImports {
			for k := range imports {
				imports[k] = -1
			}
			imports["added"] = -1
		}
		changed.FileImports["added"] = map[string]int{"added": -1}
		if len(changed.Sources) > 0 {
			changed.Sources[0].Path = "changed"
			changed.Sources[0].Text = "changed"
			changed.Sources[0].HasText = !changed.Sources[0].HasText
			changed.Sources[0].SHA256[0]++
		}

		require.Equal(t, before, fmt.Sprintf("%+v", pkg.DebugInfo()), name)
		require.Equal(t, symbols, fmt.Sprintf("%v", pkg.Symbols), name)
	}

	// The check above is not vacuous: the tables it breaks have content.
	info := pkgNamed(t, prog, "main").DebugInfo()
	require.NotEmpty(t, info.Globals)
	require.NotEmpty(t, info.Functions)
	require.NotEmpty(t, info.PkgImports)
	require.NotEmpty(t, info.FileImports["main.b3"])
	require.NotEmpty(t, info.Sources)
}

func TestPkgDebugInfoBuiltinPackage(t *testing.T) {
	prog := compileFiles(t, twoPackageFiles(), "main.b3", true)

	for _, name := range []string{"str", "encoding/hex", "$global"} {
		pkg := pkgNamed(t, prog, name)
		require.True(t, pkg.Builtin, name)
		info := pkg.DebugInfo()

		// There is no source, so there is nothing a source declares.
		require.Empty(t, info.Globals, name)
		require.Empty(t, info.PkgImports, name)
		require.Empty(t, info.FileImports, name)
		require.Empty(t, info.Sources, name)

		// The functions are the exports of the package, which Symbols holds, each
		// at the index of its literal. An export is a function or another value,
		// such as a type.
		require.NotEmpty(t, info.Functions, name)
		require.Equal(t, pkg.Symbols, info.Functions, name)
		for export, index := range info.Functions {
			require.Less(t, index, len(pkg.Literals), "%s.%s", name, export)
		}

		// The tables are never nil, so they can be read without checking them first.
		require.NotNil(t, info.Functions, name)
		require.NotNil(t, info.PkgImports, name)
		require.NotNil(t, info.FileImports, name)
		require.Empty(t, pkg.Fns(), name)
	}
	// A function of a builtin package is a native one.
	str := pkgNamed(t, prog, "str")
	index, ok := str.DebugInfo().Functions["to_upper"]
	require.True(t, ok)
	require.IsType(t, new(vm.NativeFn), str.Literals[index])
}

func TestPkgDebugInfoZeroPackage(t *testing.T) {
	// A package nothing was recorded for has an empty table.
	info := new(vm.CompiledPackage).DebugInfo()
	require.Empty(t, info.Globals)
	require.Empty(t, info.Sources)
	require.NotNil(t, info.Functions)
	require.Empty(t, info.Functions)
	require.NotNil(t, info.PkgImports)
	require.Empty(t, info.PkgImports)
	require.NotNil(t, info.FileImports)
	require.Empty(t, info.FileImports)
}

func TestProgramNavigation(t *testing.T) {
	// A program with each kind of nested function: a generator (the function and
	// the body of its iterator), a lambda, a nested function and a defer.
	files := map[string]string{"main.b3": `func gen() {
	yield 1
}

func main() {
	var f = func() { return 1 }
	func inner() {
		return f()
	}
	defer print(inner())
}
`}
	prog := compileFiles(t, files, "main.b3", false)

	// The main package is the last one, and its function is $main, which runs the
	// initializers and then main.
	require.Equal(t, len(prog.Packages)-1, prog.MainPackageIndex())
	require.Same(t, prog.MainPackage(), prog.Packages[prog.MainPackageIndex()])
	main := prog.MainPackage()
	mainFn := prog.MainFn()
	require.Equal(t, "$main", mainFn.NameForTest())
	require.Same(t, main, mainFn.Pkg())
	require.Equal(t, vm.FnKindPkgMain, mainFn.DebugInfo().Kind)
	require.Same(t, main.Literals[main.MainFnNdx], mainFn)

	// The Deps of the main package are the packages of the program: Deps[0] is
	// the main package itself, and Deps[k] is Packages[k-1].
	require.Len(t, main.Deps, len(prog.Packages))
	require.Same(t, main, main.Deps[0])
	for k := 1; k < len(main.Deps); k++ {
		require.Same(t, prog.Packages[k-1], main.Deps[k], "Deps[%d]", k)
	}

	// The functions of the main package are the literals that are functions,
	// nested functions included, in the order of the literals.
	fns := main.Fns()
	var indices []int
	kinds := make(map[vm.FnKind][]string)
	for _, lit := range fns {
		require.Same(t, main.Literals[lit.Index], lit.Fn)
		require.Same(t, main, lit.Fn.Pkg())
		indices = append(indices, lit.Index)
		kind := lit.Fn.DebugInfo().Kind
		kinds[kind] = append(kinds[kind], lit.Fn.NameForTest())
	}
	for i := 1; i < len(indices); i++ {
		require.Greater(t, indices[i], indices[i-1], "%v", indices)
	}

	var count int
	for _, lit := range main.Literals {
		_, ok := lit.(*vm.Fn)
		if ok {
			count++
		}
	}
	require.Len(t, fns, count)

	require.Equal(t, map[vm.FnKind][]string{
		vm.FnKindFunc:       {"gen", "main"},
		vm.FnKindIterBody:   {"$anon"},
		vm.FnKindClosure:    {"$anon", "inner"},
		vm.FnKindDeferThunk: {"$defer"},
		vm.FnKindPkgMain:    {"$init", "$main"},
	}, sortedNames(kinds))

	// The package-level functions are among them, at the index the table says.
	for name, index := range main.DebugInfo().Functions {
		found := slices.ContainsFunc(fns, func(lit vm.FnLiteral) bool {
			return lit.Index == index && lit.Fn.NameForTest() == name
		})
		require.True(t, found, name)
	}

	// A builtin package has no functions of its own.
	require.Empty(t, pkgNamed(t, prog, "str").Fns())
}

func sortedNames(kinds map[vm.FnKind][]string) map[vm.FnKind][]string {
	sorted := make(map[vm.FnKind][]string, len(kinds))
	for kind, names := range kinds {
		sorted[kind] = slices.Sorted(slices.Values(names))
	}
	return sorted
}

// canonicalInstrs describes the instructions of fn so that two compilations of
// the same code compare equal. The dependency operand of OpLoadLiteral is
// replaced by the name of the package it designates: the order of the Deps of a
// package that is not the main one changes from one compilation to the next.
func canonicalInstrs(pkg *vm.CompiledPackage, fn *vm.Fn) []string {
	var instrs []string
	for _, instr := range fn.Instrs() {
		if instr.Op() == vm.OpLoadLiteral {
			instrs = append(instrs, fmt.Sprintf("%d %d %s",
				instr.Op(), instr.Op1(), pkg.Deps[instr.Op2()].Name))
			continue
		}
		instrs = append(instrs, fmt.Sprintf("%d %d %d", instr.Op(), instr.Op1(), instr.Op2()))
	}
	return instrs
}

func TestRetainSourcesDoesNotChangeTheCode(t *testing.T) {
	// The debug table only records: retaining the sources changes the table and
	// nothing else. The code, the literals and the position tables of every
	// package are the same.
	files := twoPackageFiles()
	without := compileFiles(t, files, "main.b3", false)
	with := compileFiles(t, files, "main.b3", true)

	require.Len(t, with.Packages, len(without.Packages))
	for i, a := range without.Packages {
		b := with.Packages[i]
		require.Equal(t, a.Name, b.Name)
		require.Len(t, b.Literals, len(a.Literals), a.Name)
		require.Equal(t, a.Symbols, b.Symbols, a.Name)

		fnsA, fnsB := a.Fns(), b.Fns()
		require.Len(t, fnsB, len(fnsA), a.Name)
		for j := range fnsA {
			require.Equal(t, fnsA[j].Index, fnsB[j].Index, a.Name)
			name := fmt.Sprintf("%s.%s", a.Name, fnsA[j].Fn.NameForTest())
			require.Equal(t,
				canonicalInstrs(a, fnsA[j].Fn), canonicalInstrs(b, fnsB[j].Fn), name)
			require.Equal(t, fnsA[j].Fn.Locations(), fnsB[j].Fn.Locations(), name)
		}
	}
}
