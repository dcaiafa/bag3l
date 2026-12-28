package debugger_test

import (
	"errors"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// indexLibFiles is a program whose packages have names that end alike: two
// packages called lib in different directories, both with an f, and one called hex
// like the builtin package encoding/hex.
func indexLibFiles() map[string]string {
	return map[string]string{
		"main.b3": `import al "//a/lib"
import bl "//b/lib"
import "//hex"

func main() {
	al.f()
	bl.f()
	bl.g()
	hex.decode()
}
`,
		filepath.Join("a", "lib", "lib.b3"): "func f() {}\n",
		filepath.Join("b", "lib", "lib.b3"): "func f() {}\nfunc g() {}\n",
		filepath.Join("hex", "hex.b3"):      "func decode() {}\n",
	}
}

// indexRequireRef checks what every FuncRef promises: the package, the literal
// and the function it names agree with the program.
func indexRequireRef(t *testing.T, prog *vm.Program, ref debugger.FuncRef) {
	t.Helper()

	require.Less(t, ref.PackageIndex, len(prog.Packages))
	pkg := prog.Packages[ref.PackageIndex]
	require.Same(t, pkg, ref.Package)
	require.Less(t, ref.Literal, len(pkg.Literals))
	lit := pkg.Literals[ref.Literal]

	if ref.IsNative() {
		require.Nil(t, ref.Fn)
		require.NotNil(t, ref.Native)
		require.True(t, vm.Value(ref.Native) == lit, "the native function is the literal")
		require.Zero(t, ref.DeclPos)
	} else {
		require.NotNil(t, ref.Fn)
		require.Nil(t, ref.Native)
		require.Same(t, lit, ref.Fn)
		require.Same(t, pkg, ref.Fn.Pkg())
		require.Equal(t, ref.Fn.DebugInfo().DeclPos, ref.DeclPos)
	}
	require.Equal(t, pkg.Name+"."+ref.Name, ref.QualifiedName())
}

func TestIndexLookupFunc(t *testing.T) {
	prog, ix := indexBuild(t, indexTwoPackageFiles(), "main.b3")

	tests := []struct {
		name   string
		pkg    string // the package of the function
		fn     string // its name in the package
		native bool
		kind   vm.FnKind
	}{
		// f: a function of the main package, then of $global.
		{"main", "main", "main", false, vm.FnKindFunc},
		{"$init", "main", "$init", false, vm.FnKindPkgMain},
		{"$main", "main", "$main", false, vm.FnKindPkgMain},
		{"print", "$global", "print", true, 0},
		{"len", "$global", "len", true, 0},
		{"map", "$global", "map", true, 0},
		{"$concat", "$global", "$concat", true, 0},

		// pkg.f with the name of the package.
		{"main.main", "main", "main", false, vm.FnKindFunc},
		{"main/greet.hello", "main/greet", "hello", false, vm.FnKindFunc},
		{"main/greet.bye", "main/greet", "bye", false, vm.FnKindFunc},
		{"main/greet.$init", "main/greet", "$init", false, vm.FnKindPkgMain},
		{"str.to_upper", "str", "to_upper", true, 0},
		{"str.split", "str", "split", true, 0},
		{"path/filepath.join", "path/filepath", "join", true, 0},
		{"encoding/hex.encode", "encoding/hex", "encode", true, 0},
		{"$global.print", "$global", "print", true, 0},
		{"$global.len", "$global", "len", true, 0},
		{"buf.len", "buf", "len", true, 0},

		// pkg.f with a suffix of the name of the package, on components.
		{"greet.hello", "main/greet", "hello", false, vm.FnKindFunc},
		{"greet.bye", "main/greet", "bye", false, vm.FnKindFunc},
		{"hex.encode", "encoding/hex", "encode", true, 0},
		{"filepath.join", "path/filepath", "join", true, 0},
		{"json.encode", "encoding/json", "encode", true, 0},
		{"csv.decode", "encoding/csv", "decode", true, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ref, err := ix.LookupFunc(tc.name)
			require.NoError(t, err)
			indexRequireRef(t, prog, ref)

			require.Equal(t, tc.pkg, ref.Package.Name)
			require.Equal(t, tc.fn, ref.Name)
			require.Equal(t, tc.native, ref.IsNative())
			require.Equal(t, tc.pkg+"."+tc.fn, ref.QualifiedName())
			if !tc.native {
				require.Equal(t, tc.kind, ref.Fn.DebugInfo().Kind)
				require.Equal(t, tc.fn, ref.Fn.DebugInfo().Name)
			} else {
				_, isNative := ref.Native.(*vm.NativeFn)
				require.True(t, isNative)
			}
		})
	}
}

func TestIndexLookupFuncOfAType(t *testing.T) {
	prog, ix := indexBuild(t, indexTwoPackageFiles(), "main.b3")

	ref, err := ix.LookupFunc("Int")
	require.NoError(t, err)
	indexRequireRef(t, prog, ref)
	require.True(t, ref.IsNative())
	require.Same(t, vm.IntType, ref.Native)
}

func TestIndexLookupFuncNotFound(t *testing.T) {
	_, ix := indexBuild(t, indexTwoPackageFiles(), "main.b3")

	tests := []struct {
		name   string
		reason string // part of the reason
	}{
		{"", "empty"},
		{"nothing", "no such function"},
		{"hello", "no such function"}, // a function of greet, which is not a package of main
		{"to_upper", "no such function"},
		{".", "empty"},
		{"..", "empty"},
		{".hello", "empty"},
		{"greet.", "empty"},
		{"nothing.f", `no package is called "nothing"`},
		{"str.nothing", `package "str" has no function "nothing"`},
		{"greet.nothing", `package "greet" has no function "nothing"`},
		{"main/greet.nothing", `package "main/greet" has no function`},
		{"coding/hex.encode", `no package is called "coding/hex"`},
		{"ex.encode", `no package is called "ex"`},
		{"main/greet/hello", "no such function"},
		{"greet/hello", "no such function"},
		{"str.to_upper.x", `no package is called "str.to_upper"`},
		{"str..to_upper", `no package is called "str."`},
		{"/.f", `no package is called "/"`},

		// What a package exports that is not a function. A type is one only if it can
		// be called.
		{"time.HOUR", "is not a function"},
		{"time.Time", "is not a function"},
		{"Iter", "is not a function"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ref, err := ix.LookupFunc(tc.name)
			require.Error(t, err)
			require.Zero(t, ref)
			require.ErrorIs(t, err, debugger.ErrFuncNotFound)
			require.NotErrorIs(t, err, debugger.ErrAmbiguousFunc)

			var notFound *debugger.FuncNotFoundError
			require.ErrorAs(t, err, &notFound)
			require.Equal(t, tc.name, notFound.Name)
			require.Contains(t, notFound.Reason, tc.reason)
			require.Contains(t, err.Error(), notFound.Reason)
		})
	}
}

func TestIndexLookupFuncAmbiguousPackage(t *testing.T) {
	prog, ix := indexBuild(t, indexLibFiles(), "main.b3")

	// Two packages end with lib and both have an f.
	ref, err := ix.LookupFunc("lib.f")
	require.Error(t, err)
	require.Zero(t, ref)
	require.ErrorIs(t, err, debugger.ErrAmbiguousFunc)
	require.NotErrorIs(t, err, debugger.ErrFuncNotFound)

	var ambiguous *debugger.AmbiguousFuncError
	require.ErrorAs(t, err, &ambiguous)
	require.Equal(t, "lib.f", ambiguous.Name)
	require.Len(t, ambiguous.Candidates, 2)
	require.Equal(t, "main/a/lib", ambiguous.Candidates[0].Package.Name)
	require.Equal(t, "main/b/lib", ambiguous.Candidates[1].Package.Name)
	require.Less(t, ambiguous.Candidates[0].PackageIndex, ambiguous.Candidates[1].PackageIndex)
	for _, c := range ambiguous.Candidates {
		indexRequireRef(t, prog, c)
		require.Equal(t, "f", c.Name)
		require.Contains(t, err.Error(), c.QualifiedName())
	}

	// Only one of them has g, so lib.g is not ambiguous.
	ref, err = ix.LookupFunc("lib.g")
	require.NoError(t, err)
	require.Equal(t, "main/b/lib", ref.Package.Name)
	require.Equal(t, "g", ref.Name)

	// A longer suffix tells them apart, and so does the name.
	for name, pkg := range map[string]string{
		"a/lib.f":      "main/a/lib",
		"b/lib.f":      "main/b/lib",
		"main/a/lib.f": "main/a/lib",
		"main/b/lib.f": "main/b/lib",
		"b/lib.g":      "main/b/lib",
	} {
		ref, err := ix.LookupFunc(name)
		require.NoError(t, err, name)
		require.Equal(t, pkg, ref.Package.Name, name)
	}
	_, err = ix.LookupFunc("a/lib.g")
	require.ErrorIs(t, err, debugger.ErrFuncNotFound)

	// hex is a suffix of encoding/hex and of main/hex. The function tells them
	// apart: only the builtin package has encode and only the other has decode.
	ref, err = ix.LookupFunc("hex.encode")
	require.NoError(t, err)
	require.Equal(t, "encoding/hex", ref.Package.Name)
	require.True(t, ref.IsNative())

	ref, err = ix.LookupFunc("hex.decode")
	require.NoError(t, err)
	require.Equal(t, "main/hex", ref.Package.Name)
	require.False(t, ref.IsNative())

	// A package with exactly that name wins over the packages that end with it.
	ref, err = ix.LookupFunc("main/hex.decode")
	require.NoError(t, err)
	require.Equal(t, "main/hex", ref.Package.Name)
	_, err = ix.LookupFunc("main/hex.encode")
	require.ErrorIs(t, err, debugger.ErrFuncNotFound)
}

func TestIndexLookupFuncAmbiguousFunctionsOfTheMainPackage(t *testing.T) {
	prog, ix := indexBuildSource(t, indexSrcScript)

	// In a script the functions are closures of the main the compiler synthesizes,
	// and are not exported. They are found by the name they were declared with.
	other, err := ix.LookupFunc("other")
	require.NoError(t, err)
	indexRequireRef(t, prog, other)
	require.False(t, other.IsNative())
	info := other.Fn.DebugInfo()
	require.Equal(t, vm.FnKindClosure, info.Kind)
	require.Equal(t, "main", info.Parent.DebugInfo().Name)
	require.Equal(t, "other", other.Name)

	// So is the qualified form.
	again, err := ix.LookupFunc("main.other")
	require.NoError(t, err)
	require.Equal(t, other, again)

	// And main itself, which the package exports.
	main, err := ix.LookupFunc("main")
	require.NoError(t, err)
	require.Equal(t, vm.FnKindFunc, main.Fn.DebugInfo().Kind)
	require.Same(t, main.Fn, info.Parent)

	// Two functions are called helper, one in the other function. Both are
	// candidates, in the order of the program, with their positions.
	for _, name := range []string{"helper", "main.helper"} {
		_, err = ix.LookupFunc(name)
		require.ErrorIs(t, err, debugger.ErrAmbiguousFunc, name)

		var ambiguous *debugger.AmbiguousFuncError
		require.ErrorAs(t, err, &ambiguous)
		require.Equal(t, name, ambiguous.Name)
		require.Len(t, ambiguous.Candidates, 2)
		first, second := ambiguous.Candidates[0], ambiguous.Candidates[1]
		indexRequireRef(t, prog, first)
		indexRequireRef(t, prog, second)
		require.Less(t, first.Literal, second.Literal)
		require.Equal(t, indexLineOf(t, indexSrcScript, "func helper(n) {\n"), first.DeclPos.Line)
		require.Equal(t, indexLineOf(t, indexSrcScript, "func helper(n) { return n }"), second.DeclPos.Line)
		require.Equal(t, btesting.MainFile, first.DeclPos.File)
		require.Equal(t, "helper", first.Name)
		require.Contains(t, err.Error(), "main.helper (main.b3:3:1)")
		require.Contains(t, err.Error(), "main.helper (main.b3:7:2)")
	}

	// The names the compiler gives to the functions it makes are not names.
	for _, name := range []string{"$anon", "$defer", "main.$anon"} {
		_, err = ix.LookupFunc(name)
		require.ErrorIs(t, err, debugger.ErrFuncNotFound, name)
	}
}

func TestIndexLookupFuncExportedBeforeNested(t *testing.T) {
	// A function declared at package level is the one the name refers to, even if
	// a function nested in another has the same name.
	prog, ix := indexBuildSource(t, `func helper() {}

func main() {
	func helper() {}
	helper()
}
`)

	ref, err := ix.LookupFunc("helper")
	require.NoError(t, err)
	indexRequireRef(t, prog, ref)
	require.Equal(t, vm.FnKindFunc, ref.Fn.DebugInfo().Kind)
	require.Nil(t, ref.Fn.DebugInfo().Parent)
}

func TestIndexLookupFuncNestedBeforeBuiltin(t *testing.T) {
	// A function of the program declared under the name of a builtin hides it, as
	// it does in the program, and one that is not declared leaves the builtin.
	prog, ix := indexBuildSource(t, `func len(x) { return 0 }
print(len([]))
`)

	ref, err := ix.LookupFunc("len")
	require.NoError(t, err)
	indexRequireRef(t, prog, ref)
	require.False(t, ref.IsNative())
	require.Equal(t, "main", ref.Package.Name)

	ref, err = ix.LookupFunc("print")
	require.NoError(t, err)
	require.True(t, ref.IsNative())
	require.Equal(t, "$global", ref.Package.Name)

	ref, err = ix.LookupFunc("$global.len")
	require.NoError(t, err)
	require.True(t, ref.IsNative())
}

func TestIndexLookupFuncMainPackageName(t *testing.T) {
	// The module name is the name of the main package, which bagl.mod can change.
	files := map[string]string{
		"bagl.mod":                    "module: shop\n",
		"main.b3":                     "import \"//util\"\nfunc main() { util.f() }\n",
		filepath.Join("util", "u.b3"): "func f() {}\n",
	}
	prog, ix := indexBuild(t, files, "main.b3")

	require.Equal(t, "shop", prog.MainPackage().Name)
	for name, pkg := range map[string]string{
		"main":        "shop",
		"shop.main":   "shop",
		"util.f":      "shop/util",
		"shop/util.f": "shop/util",
	} {
		ref, err := ix.LookupFunc(name)
		require.NoError(t, err, name)
		require.Equal(t, pkg, ref.Package.Name, name)
	}
	_, err := ix.LookupFunc("main.main")
	require.ErrorIs(t, err, debugger.ErrFuncNotFound)
}

func TestIndexFuncErrorsMatchTheirSentinels(t *testing.T) {
	var notFound error = &debugger.FuncNotFoundError{Name: "x", Reason: "y"}
	require.True(t, errors.Is(notFound, debugger.ErrFuncNotFound))
	require.False(t, errors.Is(notFound, debugger.ErrAmbiguousFunc))
	require.Equal(t, `function "x" not found: y`, notFound.Error())
	require.Equal(t, `function "x" not found`, (&debugger.FuncNotFoundError{Name: "x"}).Error())

	var ambiguous error = &debugger.AmbiguousFuncError{Name: "x"}
	require.True(t, errors.Is(ambiguous, debugger.ErrAmbiguousFunc))
	require.False(t, errors.Is(ambiguous, debugger.ErrFuncNotFound))

	var noStmt error = &debugger.NoStatementError{File: "f.b3", Line: 3}
	require.True(t, errors.Is(noStmt, debugger.ErrNoStatement))
	require.Equal(t, "no statement at or after f.b3:3", noStmt.Error())
	require.Equal(t, "no statement at or after f.b3:3:4",
		(&debugger.NoStatementError{File: "f.b3", Line: 3, Col: 4}).Error())
}

// ---------------------------------------------------------------------------
// EntryIP

func TestIndexEntryIP(t *testing.T) {
	prog, ix := indexBuildSource(t, indexSrcSingle)

	entry := func(t *testing.T, fn *vm.Fn) (int, bool) {
		t.Helper()
		ip, stmt, err := ix.EntryIP(fn)
		require.NoError(t, err)
		require.GreaterOrEqual(t, ip, fn.DebugInfo().PrologueEnd, "the entry is after the prologue")
		require.Less(t, ip, len(fn.Instrs()))

		// The answer agrees with the position table.
		loc, ok := ix.LocationOf(fn, ip)
		if stmt {
			require.True(t, ok)
			require.True(t, loc.Stmt)
		} else if ok {
			require.False(t, loc.Stmt)
		}
		return ip, stmt
	}

	t.Run("a function binds to its first statement", func(t *testing.T) {
		fn := indexFnNamed(t, prog, "add", vm.FnKindFunc)
		ip, stmt := entry(t, fn)
		require.True(t, stmt)
		require.Equal(t, 1, ip)
		require.Equal(t, 1, fn.DebugInfo().PrologueEnd)

		// It is the statement that ResolveLine binds the line of the statement to.
		line := indexLineOf(t, indexSrcSingle, "return a + b")
		pos, err := ix.ResolveLine(btesting.MainFile, line, 0)
		require.NoError(t, err)
		require.Equal(t, []debugger.StmtSite{{Fn: fn, IP: ip}}, pos.Sites)
	})

	t.Run("main", func(t *testing.T) {
		fn := indexFnNamed(t, prog, "main", vm.FnKindFunc)
		ip, stmt := entry(t, fn)
		require.True(t, stmt)

		line := indexLineOf(t, indexSrcSingle, "var xs = [1, 2, 3, 4]")
		pos, err := ix.ResolveLine(btesting.MainFile, line, 0)
		require.NoError(t, err)
		require.Equal(t, []debugger.StmtSite{{Fn: fn, IP: ip}}, pos.Sites)
	})

	t.Run("an empty function binds to the first instruction after the prologue", func(t *testing.T) {
		fn := indexFnNamed(t, prog, "empty", vm.FnKindFunc)
		ip, stmt := entry(t, fn)
		require.False(t, stmt)
		require.Equal(t, 1, ip)
		require.Equal(t, vm.OpRet, fn.Instrs()[ip].Op())
	})

	t.Run("declarations that emit nothing are not statements", func(t *testing.T) {
		fn := indexFnNamed(t, prog, "decls", vm.FnKindFunc)
		ip, stmt := entry(t, fn)
		require.False(t, stmt)
		require.Equal(t, fn.DebugInfo().PrologueEnd, ip)
	})

	t.Run("the outer function of a generator has no statement", func(t *testing.T) {
		fn := indexFnNamed(t, prog, "gen", vm.FnKindFunc)
		ip, stmt := entry(t, fn)
		require.False(t, stmt)
		require.Equal(t, fn.DebugInfo().PrologueEnd, ip)
		require.Equal(t, 2, ip, "after the prologue, which has the lift of the parameter n")
	})

	t.Run("the body of a generator has statements", func(t *testing.T) {
		fn := indexFnNamed(t, prog, "$anon", vm.FnKindIterBody)
		require.Equal(t, "gen", fn.DebugInfo().Parent.DebugInfo().Name)
		ip, stmt := entry(t, fn)
		require.True(t, stmt)
		require.Equal(t, 1, ip)
	})

	t.Run("a lifted parameter is boxed when the function breakpoint stops", func(t *testing.T) {
		fn := indexFnNamed(t, prog, "lifted", vm.FnKindFunc)
		info := fn.DebugInfo()
		require.True(t, info.Params[0].Lifted)

		// OpInitCallFrame and OpLiftArg are the prologue, and the entry is the
		// statement after them, which is not the instruction at ip 1.
		instrs := fn.Instrs()
		require.Equal(t, vm.OpInitCallFrame, instrs[0].Op())
		require.Equal(t, vm.OpLiftArg, instrs[1].Op())
		require.Equal(t, 2, info.PrologueEnd)

		ip, stmt := entry(t, fn)
		require.True(t, stmt)
		require.Equal(t, 2, ip)
	})

	t.Run("a package's initializers", func(t *testing.T) {
		ref, err := ix.LookupFunc("$init")
		require.NoError(t, err)
		ip, stmt := entry(t, ref.Fn)
		require.True(t, stmt, "the initializer of g is a statement")
		require.Equal(t, 1, ip)
	})

	t.Run("main of the program has no statement", func(t *testing.T) {
		ip, stmt := entry(t, prog.MainFn())
		require.False(t, stmt)
		require.Equal(t, 1, ip)
	})

	t.Run("every function has an entry", func(t *testing.T) {
		for _, f := range indexAllFns(prog) {
			entry(t, f.Fn)
		}
	})
}

func TestIndexEntryIPScriptAndPackages(t *testing.T) {
	prog, ix := indexBuildSource(t, indexSrcScript)

	// The main function of a script binds to the first statement of the script, and
	// a function declared in it to its own.
	for _, name := range []string{"main", "other"} {
		ref, err := ix.LookupFunc(name)
		require.NoError(t, err)
		ip, stmt, err := ix.EntryIP(ref.Fn)
		require.NoError(t, err)
		require.True(t, stmt, name)
		require.Equal(t, 1, ip, name)
	}
	_ = prog

	// A function of another package, in another file than the program's.
	prog, ix = indexBuild(t, indexTwoPackageFiles(), "main.b3")
	ref, err := ix.LookupFunc("greet.hello")
	require.NoError(t, err)
	ip, stmt, err := ix.EntryIP(ref.Fn)
	require.NoError(t, err)
	require.True(t, stmt)
	pos, err := ix.ResolveLine("a.b3", indexLineOf(t, indexSrcGreetA, "return prefix + name"), 0)
	require.NoError(t, err)
	require.Equal(t, []debugger.StmtSite{{Fn: ref.Fn, IP: ip}}, pos.Sites)
	_ = prog
}

func TestIndexEntryIPNotInProgram(t *testing.T) {
	prog, ix := indexBuildSource(t, indexSrcSingle)
	other := btesting.CompileSource(t, indexSrcSingle)

	for name, fn := range map[string]*vm.Fn{
		"nil":      nil,
		"zero":     new(vm.Fn),
		"foreign":  indexFnNamed(t, other, "add", vm.FnKindFunc),
		"foreign2": other.MainFn(),
	} {
		ip, stmt, err := ix.EntryIP(fn)
		require.Error(t, err, name)
		require.ErrorIs(t, err, debugger.ErrNotInProgram, name)
		require.Zero(t, ip, name)
		require.False(t, stmt, name)
	}

	_, _, err := ix.EntryIP(indexFnNamed(t, prog, "add", vm.FnKindFunc))
	require.NoError(t, err)
}

// ---------------------------------------------------------------------------
// Funcs

func TestIndexFuncs(t *testing.T) {
	prog, ix := indexBuildSource(t, indexSrcSingle)
	mainIndex := prog.MainPackageIndex()

	all := ix.Funcs("")

	// Every function of Bag3l of the program, nested ones included, and the ones
	// the compiler synthesizes: the natives of the builtin packages are not there.
	want := 0
	for _, pkg := range prog.Packages {
		want += len(pkg.Fns())
	}
	require.Equal(t, 13, want, "the program has 8 package-level functions and 5 nested ones")
	require.Len(t, all, want)

	// In the order of the package and then of the literal, which is stable.
	for i := 1; i < len(all); i++ {
		a, b := all[i-1], all[i]
		require.True(t, a.PackageIndex < b.PackageIndex ||
			(a.PackageIndex == b.PackageIndex && a.Literal < b.Literal),
			"%s then %s", a.QualifiedName(), b.QualifiedName())
	}
	require.Equal(t, all, ix.Funcs(""))

	// Each describes its function.
	for _, info := range all {
		require.Equal(t, mainIndex, info.PackageIndex, "only the main package has Bag3l functions")
		require.Equal(t, "main", info.Package)
		require.Same(t, prog.Packages[info.PackageIndex].Literals[info.Literal], info.Fn)
		require.Equal(t, info.Fn.DebugInfo().Name, info.Name)
		require.Equal(t, "main."+info.Name, info.QualifiedName())
		require.Equal(t, info.Fn.DebugInfo().Kind, info.Kind)
		require.Equal(t, info.Fn.DebugInfo().DeclPos, info.DeclPos)
		require.Equal(t, info.Fn.DebugInfo().EndPos, info.EndPos)
		require.Equal(t, info.Fn.DebugInfo().Parent, info.Parent)
		require.Equal(t, len(info.Fn.Instrs()), info.NumInstrs)

		addr, err := prog.AddrOf(info.Fn, 0)
		require.NoError(t, err)
		require.Equal(t, addr, info.Addr)
		pkgIndex, fnIndex, ip := vm.DecodeAddr(info.Addr)
		require.Equal(t, [3]int{info.PackageIndex, info.Literal, 0}, [3]int{pkgIndex, fnIndex, ip})
	}

	byName := func(name string, kind vm.FnKind) debugger.FuncInfo {
		t.Helper()
		var found []debugger.FuncInfo
		for _, info := range all {
			if info.Name == name && info.Kind == kind {
				found = append(found, info)
			}
		}
		require.Len(t, found, 1, "%s %v", name, kind)
		return found[0]
	}

	add := byName("add", vm.FnKindFunc)
	require.Equal(t, vm.SourcePos{File: btesting.MainFile, Line: 6, Col: 1}, add.DeclPos)
	require.Equal(t, vm.SourcePos{File: btesting.MainFile, Line: 8, Col: 1}, add.EndPos)
	require.Nil(t, add.Parent)
	require.Equal(t, 5, add.NumInstrs)

	mainInfo := byName("main", vm.FnKindFunc)
	for _, info := range all {
		if info.Kind == vm.FnKindClosure || info.Kind == vm.FnKindDeferThunk {
			if info.Parent == mainInfo.Fn {
				require.Greater(t, info.Literal, mainInfo.Literal, "a nested function comes after its parent")
			}
		}
	}

	body := byName("$anon", vm.FnKindIterBody)
	require.Equal(t, "gen", body.Parent.DebugInfo().Name)
	require.Equal(t, byName("gen", vm.FnKindFunc).DeclPos, body.DeclPos)

	thunk := byName("$defer", vm.FnKindDeferThunk)
	require.Same(t, mainInfo.Fn, thunk.Parent)
	require.Zero(t, thunk.EndPos)

	initInfo := byName("$init", vm.FnKindPkgMain)
	require.Zero(t, initInfo.DeclPos)
	require.Nil(t, initInfo.Parent)
}

func TestIndexFuncsFilter(t *testing.T) {
	_, ix := indexBuild(t, indexTwoPackageFiles(), "main.b3")

	all := ix.Funcs("")
	names := func(filter string) []string {
		var out []string
		for _, f := range ix.Funcs(filter) {
			out = append(out, f.QualifiedName())
		}
		return out
	}

	// The program has the functions of main, which are main and the two the compiler
	// synthesizes, and the ones of greet. The natives of the library are not there.
	require.ElementsMatch(t, []string{
		"main.main", "main.$init", "main.$main",
		"main/greet.hello", "main/greet.bye", "main/greet.$init",
	}, names(""))

	// The filter is a case-sensitive substring of the qualified name, which has the
	// name of the package, and the functions come in the order of the listing.
	for _, filter := range []string{
		"hello", "greet.hello", "main/greet.hello", "greet", "main/greet", "main.", "main",
		"$init", "$", ".", "/", "b", "t.", "reet.", "main/greet.", "n.m",
	} {
		var want []string
		for _, f := range all {
			if strings.Contains(f.QualifiedName(), filter) {
				want = append(want, f.QualifiedName())
			}
		}
		require.NotEmpty(t, want, filter)
		require.Equal(t, want, names(filter), filter)
	}
	require.Equal(t, []string{"main/greet.hello"}, names("hello"))
	require.ElementsMatch(t, []string{"main/greet.hello", "main/greet.bye", "main/greet.$init"}, names("main/greet"))
	require.ElementsMatch(t, []string{"main.main", "main.$init", "main.$main"}, names("main."))
	require.ElementsMatch(t, []string{"main/greet.$init", "main.$init"}, names("$init"))

	// Not a regular expression, and not case-insensitive.
	require.Empty(t, names("HELLO"))
	require.Empty(t, names("hel+o"))
	require.Empty(t, names("hel.o"))
	require.Empty(t, names("^main"))
	require.Empty(t, names("main$"))
	require.Empty(t, names("nothing"))
	require.Nil(t, ix.Funcs("nothing"))

	// A native function is not a function of Bag3l.
	require.Empty(t, names("str.to_upper"))
	require.Empty(t, names("print"))
}

func TestIndexFuncsAreACopy(t *testing.T) {
	_, ix := indexBuildSource(t, indexSrcSingle)

	first := ix.Funcs("")
	first[0].Name = "changed"
	first[0].NumInstrs = -1
	first = first[:1]
	require.Len(t, first, 1)

	again := ix.Funcs("")
	require.NotEqual(t, "changed", again[0].Name)
	require.Greater(t, again[0].NumInstrs, 0)
	require.Len(t, again, 13)
}

func TestIndexFuncsOfTheLibraryPackagesAreNotListed(t *testing.T) {
	prog, ix := indexBuild(t, indexLibFiles(), "main.b3")

	for _, info := range ix.Funcs("") {
		require.False(t, prog.Packages[info.PackageIndex].Builtin, info.QualifiedName())
	}
	require.NotEmpty(t, ix.Funcs("main/a/lib"))
	require.Empty(t, ix.Funcs("encoding/hex"))
}

// ---------------------------------------------------------------------------
// FuncAtAddr, Addr and FnAt

func TestIndexAddrAgreesWithTheProgram(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"single": {btesting.MainFile: indexSrcSingle},
		"script": {btesting.MainFile: indexSrcScript},
		"two":    indexTwoPackageFiles(),
		"libs":   indexLibFiles(),
	} {
		t.Run(name, func(t *testing.T) {
			prog, ix := indexBuild(t, files, "main.b3")

			checked := 0
			for _, f := range indexAllFns(prog) {
				n := len(f.Fn.Instrs())
				for ip := 0; ip < n; ip++ {
					want, err := prog.AddrOf(f.Fn, ip)
					require.NoError(t, err)

					got, err := ix.Addr(f.Fn, ip)
					require.NoError(t, err)
					require.Equal(t, want, got, "%s ip %d", indexFnName(f.Fn), ip)

					// The package index is the position in Packages, whatever
					// CompiledPackage.Index says, and the function index the literal.
					pkgIndex, fnIndex, gotIP := vm.DecodeAddr(got)
					require.Equal(t, [3]int{f.PkgIndex, f.Literal, ip}, [3]int{pkgIndex, fnIndex, gotIP})

					wantFn, wantIP, err := prog.FnAt(got)
					require.NoError(t, err)
					fn, gotIP, err := ix.FnAt(got)
					require.NoError(t, err)
					require.Same(t, wantFn, fn)
					require.Equal(t, wantIP, gotIP)
					require.Same(t, f.Fn, fn)
					require.Equal(t, ip, gotIP)

					info, err := ix.FuncAtAddr(got)
					require.NoError(t, err)
					require.Same(t, f.Fn, info.Fn)
					checked++
				}

				// The ips that are not instructions fail for both, the same way.
				for _, ip := range []int{-1, n, n + 1, 1 << 24, math.MaxInt, math.MinInt} {
					_, wantErr := prog.AddrOf(f.Fn, ip)
					_, err := ix.Addr(f.Fn, ip)
					require.Error(t, wantErr)
					require.Error(t, err, "%s ip %d", indexFnName(f.Fn), ip)
					require.ErrorIs(t, err, debugger.ErrInvalidAddress)
				}
			}
			require.Greater(t, checked, 30)
		})
	}
}

func TestIndexAddrInvalid(t *testing.T) {
	prog, ix := indexBuildSource(t, indexSrcSingle)
	other := btesting.CompileSource(t, indexSrcSingle)

	// A function that is not part of the program fails for both.
	foreign := indexFnNamed(t, other, "add", vm.FnKindFunc)
	for name, fn := range map[string]*vm.Fn{"nil": nil, "foreign": foreign, "zero": new(vm.Fn)} {
		_, wantErr := prog.AddrOf(fn, 0)
		addr, err := ix.Addr(fn, 0)
		require.Error(t, wantErr, name)
		require.Error(t, err, name)
		require.ErrorIs(t, err, debugger.ErrNotInProgram, name)
		require.Zero(t, addr, name)
	}

	// FnAt fails where Program.FnAt does: no such package, no such literal, a
	// literal that is not a function, an ip past the end.
	mainIndex := prog.MainPackageIndex()
	add := indexFnNamed(t, prog, "add", vm.FnKindFunc)
	addAddr, err := ix.Addr(add, 0)
	require.NoError(t, err)
	_, addLiteral, _ := vm.DecodeAddr(addAddr)

	str := -1
	for i, pkg := range prog.Packages {
		if pkg.Name == "str" {
			str = i
		}
	}
	require.GreaterOrEqual(t, str, 0)

	encode := func(pkg, fn, ip int) uint64 {
		addr, err := vm.EncodeAddr(pkg, fn, ip)
		require.NoError(t, err)
		return addr
	}
	tests := []struct {
		name string
		addr uint64
	}{
		{"a package that does not exist", encode(len(prog.Packages), 0, 0)},
		{"a huge package", encode(math.MaxUint16, 0, 0)},
		{"no such literal", encode(mainIndex, len(prog.MainPackage().Literals), 0)},
		{"a huge literal", encode(mainIndex, 1<<24-1, 0)},
		{"a literal that is a string", encode(mainIndex, 0, 0)},
		{"a literal of a builtin package", encode(str, 0, 0)},
		{"past the end of the function", encode(mainIndex, addLiteral, len(add.Instrs()))},
		{"far past the end of the function", encode(mainIndex, addLiteral, 1<<24-1)},
		{"everything", math.MaxUint64},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, wantErr := prog.FnAt(tc.addr)
			require.Error(t, wantErr)

			fn, ip, err := ix.FnAt(tc.addr)
			require.Error(t, err)
			require.ErrorIs(t, err, debugger.ErrInvalidAddress)
			require.Nil(t, fn)
			require.Zero(t, ip)

			_, err = ix.FuncAtAddr(tc.addr)
			require.ErrorIs(t, err, debugger.ErrInvalidAddress)
		})
	}

	// The last instruction is addressable.
	_, _, err = ix.FnAt(encode(mainIndex, addLiteral, len(add.Instrs())-1))
	require.NoError(t, err)
}

func TestIndexAddrPackageIndexIsThePositionInTheProgram(t *testing.T) {
	// CompiledPackage.Index is 0 for every builtin package, and is not what an
	// address holds.
	prog, ix := indexBuild(t, indexTwoPackageFiles(), "main.b3")

	for i, pkg := range prog.Packages {
		if pkg.Builtin {
			require.Zero(t, pkg.Index)
		} else {
			require.Equal(t, i, pkg.Index)
		}
	}
	ref, err := ix.LookupFunc("greet.hello")
	require.NoError(t, err)
	addr, err := ix.Addr(ref.Fn, 0)
	require.NoError(t, err)
	pkgIndex, _, _ := vm.DecodeAddr(addr)
	require.Equal(t, ref.PackageIndex, pkgIndex)
	require.Equal(t, "main/greet", prog.Packages[pkgIndex].Name)

	// The address says the same through the function listing.
	info, err := ix.FuncAtAddr(addr + 1)
	require.NoError(t, err)
	require.Same(t, ref.Fn, info.Fn)
	require.Equal(t, addr, info.Addr)
	require.Equal(t, len(ref.Fn.Instrs()), info.NumInstrs)
}

func TestIndexFuncAtAddr(t *testing.T) {
	prog, ix := indexBuildSource(t, indexSrcSingle)

	// Any address in the function gives the function, with its bounds, so that a
	// client can disassemble all of it.
	for _, info := range ix.Funcs("") {
		for _, off := range []int{0, info.NumInstrs / 2, info.NumInstrs - 1} {
			got, err := ix.FuncAtAddr(info.Addr + uint64(off))
			require.NoError(t, err, "%s+%d", info.QualifiedName(), off)
			require.Equal(t, info, got)
		}

		// One past the last instruction is the next function's business: it is not an
		// address of this one.
		_, err := ix.FuncAtAddr(info.Addr + uint64(info.NumInstrs))
		if err == nil {
			got, _ := ix.FuncAtAddr(info.Addr + uint64(info.NumInstrs))
			require.NotEqual(t, info.Fn, got.Fn)
		}
	}
	_ = prog
}

// ---------------------------------------------------------------------------
// FuncAtPos

func TestIndexFuncAtPos(t *testing.T) {
	src := indexSrcSingle
	_, ix := indexBuildSource(t, src)
	const file = btesting.MainFile

	// at checks the function at a position by name and kind.
	at := func(t *testing.T, line, col int, name string, kind vm.FnKind) debugger.FuncInfo {
		t.Helper()
		info, err := ix.FuncAtPos(file, line, col)
		require.NoError(t, err, "%d:%d", line, col)
		require.Equal(t, name, info.Name, "%d:%d", line, col)
		require.Equal(t, kind, info.Kind, "%d:%d", line, col)
		return info
	}
	notAt := func(t *testing.T, line, col int) {
		t.Helper()
		info, err := ix.FuncAtPos(file, line, col)
		require.Error(t, err, "%d:%d is in %s", line, col, info.QualifiedName())
		require.ErrorIs(t, err, debugger.ErrFuncNotFound)
		require.Zero(t, info)

		var notFound *debugger.FuncNotFoundError
		require.ErrorAs(t, err, &notFound)
		require.Equal(t, file+":"+strconv.Itoa(line)+":"+strconv.Itoa(col), notFound.Name)
	}

	lineAdd := indexLineOf(t, src, "return a + b")
	lineEmpty, colEmptyEnd := indexPosOf(t, src, "func empty() {}")
	lineDecls := indexLineOf(t, src, "var x\n")
	lineYield, colYield := indexPosOf(t, src, "yield i")
	lineGen := indexLineOf(t, src, "func gen(n) {")
	lineLifted, colLifted := indexPosOf(t, src, "var f = func() { return p }")
	_, colLiftedFunc := indexPosOf(t, src, "func() { return p }")
	_, colLiftedRet := indexPosOf(t, src, "return p")
	_, colLiftedEnd := indexPosOf(t, src, "}\n\treturn f()")
	lineMain := indexLineOf(t, src, "func main() {")
	lineInline, colPipe := indexPosOf(t, src, "xs | filter(func(x) { return x > 2 })")
	_, colInlineFunc := indexPosOf(t, src, "func(x) { return x > 2 }")
	_, colInlineBody := indexPosOf(t, src, "return x > 2")
	_, colInlineEnd := indexPosOf(t, src, "}) | print\n\txs | filter(func(x) {\n")
	lineMulti, colMultiPipe := indexPosOf(t, src, "xs | filter(func(x) {\n")
	_, colMultiFunc := indexPosOf(t, src, "func(x) {\n")
	lineMultiVar, colMultiVar := indexPosOf(t, src, "var y = x")
	lineMultiEnd := indexLineOf(t, src, "\t}) | print\n")
	lineDefer, colDefer := indexPosOf(t, src, `defer print("bye")`)
	_, colDeferCall := indexPosOf(t, src, `print("bye")`)
	lineLast := indexLineOf(t, src, "print(add(a, b), g, h)")

	t.Run("a package-level function", func(t *testing.T) {
		info := at(t, lineAdd, 5, "add", vm.FnKindFunc)
		require.Equal(t, 6, info.DeclPos.Line)

		// Both ends belong to it: the func keyword and the closing brace.
		at(t, lineAdd-1, 1, "add", vm.FnKindFunc)
		at(t, lineAdd-1, 7, "add", vm.FnKindFunc)
		at(t, lineAdd+1, 1, "add", vm.FnKindFunc)

		// Without a column, the line.
		at(t, lineAdd, 0, "add", vm.FnKindFunc)
		at(t, lineAdd-1, 0, "add", vm.FnKindFunc)
		at(t, lineAdd+1, 0, "add", vm.FnKindFunc)

		// Past the closing brace is outside, and the lines between functions are
		// nobody's.
		notAt(t, lineAdd+1, 2)
		notAt(t, lineAdd+2, 0)
		notAt(t, lineAdd+2, 1)
	})

	t.Run("an empty function and one with declarations", func(t *testing.T) {
		at(t, lineEmpty, 1, "empty", vm.FnKindFunc)
		at(t, lineEmpty, colEmptyEnd+5, "empty", vm.FnKindFunc)
		at(t, lineEmpty, 0, "empty", vm.FnKindFunc)
		at(t, lineDecls, 3, "decls", vm.FnKindFunc)
		at(t, lineDecls, 0, "decls", vm.FnKindFunc)
		at(t, lineDecls+1, 0, "decls", vm.FnKindFunc)
	})

	t.Run("a generator is its body", func(t *testing.T) {
		// The outer function and the body have the same extent. The body is nested in
		// the outer function, so it is the innermost.
		body := at(t, lineYield, colYield, "$anon", vm.FnKindIterBody)
		require.Equal(t, "gen", body.Parent.DebugInfo().Name)
		at(t, lineYield, 0, "$anon", vm.FnKindIterBody)
		at(t, lineGen, 1, "$anon", vm.FnKindIterBody)
		at(t, lineGen+1, 0, "$anon", vm.FnKindIterBody)
	})

	t.Run("a lambda in a function", func(t *testing.T) {
		at(t, lineLifted-1, 5, "lifted", vm.FnKindFunc)
		at(t, lineLifted, 0, "lifted", vm.FnKindFunc)
		at(t, lineLifted, colLifted, "lifted", vm.FnKindFunc)
		at(t, lineLifted, colLiftedFunc-1, "lifted", vm.FnKindFunc)
		at(t, lineLifted, colLiftedFunc, "$anon", vm.FnKindClosure)
		at(t, lineLifted, colLiftedRet, "$anon", vm.FnKindClosure)
		at(t, lineLifted, colLiftedEnd, "$anon", vm.FnKindClosure)
		at(t, lineLifted, colLiftedEnd+1, "lifted", vm.FnKindFunc)
		at(t, lineLifted+1, 0, "lifted", vm.FnKindFunc)
	})

	t.Run("a lambda in a line", func(t *testing.T) {
		// With no column the position is the first statement of the line, so the
		// function of the line is main, not the lambda that is later in it.
		at(t, lineInline, 0, "main", vm.FnKindFunc)
		at(t, lineInline, colPipe, "main", vm.FnKindFunc)
		at(t, lineInline, colInlineFunc-1, "main", vm.FnKindFunc)
		at(t, lineInline, colInlineFunc, "$anon", vm.FnKindClosure)
		at(t, lineInline, colInlineBody, "$anon", vm.FnKindClosure)
		at(t, lineInline, colInlineEnd, "$anon", vm.FnKindClosure)
		at(t, lineInline, colInlineEnd+1, "main", vm.FnKindFunc)
	})

	t.Run("a lambda of several lines", func(t *testing.T) {
		at(t, lineMulti, 0, "main", vm.FnKindFunc)
		at(t, lineMulti, colMultiPipe, "main", vm.FnKindFunc)
		at(t, lineMulti, colMultiFunc-1, "main", vm.FnKindFunc)
		at(t, lineMulti, colMultiFunc, "$anon", vm.FnKindClosure)
		at(t, lineMultiVar, colMultiVar, "$anon", vm.FnKindClosure)
		at(t, lineMultiVar, 0, "$anon", vm.FnKindClosure)
		at(t, lineMultiEnd, 1, "$anon", vm.FnKindClosure)

		// The closing line has no statement: any function that includes the line
		// does, and the lambda is the innermost.
		at(t, lineMultiEnd, 0, "$anon", vm.FnKindClosure)
		at(t, lineMultiEnd, 3, "main", vm.FnKindFunc)
	})

	t.Run("the body of main", func(t *testing.T) {
		at(t, lineMain, 1, "main", vm.FnKindFunc)
		at(t, lineMain, 0, "main", vm.FnKindFunc)
		at(t, lineLast, 0, "main", vm.FnKindFunc)
		at(t, lineLast, 1, "main", vm.FnKindFunc)
		at(t, lineLast+1, 1, "main", vm.FnKindFunc)

		// The thunk of a defer has no end, so it is not found by its extent: the
		// function of the position is the one the defer is in.
		at(t, lineDefer, colDefer, "main", vm.FnKindFunc)
		at(t, lineDefer, colDeferCall, "main", vm.FnKindFunc)

		notAt(t, lineLast+1, 2)
		notAt(t, lineLast+2, 0)
		notAt(t, lineLast+1000, 0)
	})

	t.Run("the initializers of the package have no extent", func(t *testing.T) {
		// $init has neither a declaration nor an end. The position of a statement of
		// it, and the lines after it up to the next function, are found from the
		// statement.
		lineG := indexLineOf(t, src, "var g = 5")
		at(t, lineG, 0, "$init", vm.FnKindPkgMain)
		at(t, lineG, 1, "$init", vm.FnKindPkgMain)
		at(t, lineG, 20, "$init", vm.FnKindPkgMain)
		at(t, lineG+1, 0, "$init", vm.FnKindPkgMain) // var h, which emits nothing
		at(t, lineG+2, 0, "$init", vm.FnKindPkgMain) // the blank line after it

		// Before the first statement there is nothing.
		notAt(t, 1, 0)
		notAt(t, 2, 0)
		notAt(t, 1, 5)
	})
}

func TestIndexFuncAtPosScript(t *testing.T) {
	src := indexSrcScript
	_, ix := indexBuildSource(t, src)
	const file = btesting.MainFile

	at := func(t *testing.T, line, col int, name string, kind vm.FnKind) debugger.FuncInfo {
		t.Helper()
		info, err := ix.FuncAtPos(file, line, col)
		require.NoError(t, err, "%d:%d", line, col)
		require.Equal(t, name, info.Name, "%d:%d", line, col)
		require.Equal(t, kind, info.Kind, "%d:%d", line, col)
		return info
	}

	lineVar := indexLineOf(t, src, "var xs")
	lineHelper := indexLineOf(t, src, "return n + 1")
	lineOtherFn := indexLineOf(t, src, "func other() {")
	lineInner := indexLineOf(t, src, "func helper(n) { return n }")
	lineInnerRet := indexLineOf(t, src, "return helper(1)")
	lineTotal := indexLineOf(t, src, "var total = 0")
	lineFor := indexLineOf(t, src, "for x in xs")
	lineLambda, colLambda := indexPosOf(t, src, "xs | map(.name) | print")
	_, colShort := indexPosOf(t, src, ".name")
	lineLast := indexLineOf(t, src, "print(other(), total)")

	// The script's own statements belong to the main that wraps them. It has no end
	// position, so they are found from the statement before.
	mainInfo := at(t, lineVar, 0, "main", vm.FnKindFunc)
	require.Zero(t, mainInfo.EndPos)
	at(t, lineVar, 3, "main", vm.FnKindFunc)
	at(t, lineTotal, 0, "main", vm.FnKindFunc)
	at(t, lineFor, 0, "main", vm.FnKindFunc)
	at(t, lineFor, 5, "main", vm.FnKindFunc)
	at(t, lineLast, 0, "main", vm.FnKindFunc)

	// A function of the script is found by its extent.
	at(t, lineHelper, 0, "helper", vm.FnKindClosure)
	at(t, lineHelper, 3, "helper", vm.FnKindClosure)
	at(t, lineInnerRet, 0, "other", vm.FnKindClosure)
	at(t, lineOtherFn, 0, "other", vm.FnKindClosure)

	// The function declared inside another is the innermost, by its extent. A line
	// whose first statement is its declaration is in it.
	inner := at(t, lineInner, 0, "helper", vm.FnKindClosure)
	require.Equal(t, "other", inner.Parent.DebugInfo().Name)
	outer := at(t, lineHelper, 3, "helper", vm.FnKindClosure)
	require.Equal(t, "main", outer.Parent.DebugInfo().Name)
	at(t, lineInner, 1, "other", vm.FnKindClosure)
	at(t, lineInner, 3, "helper", vm.FnKindClosure)

	// The lines after a function ended, and the last lines of the script, which have
	// no statement, are the main's: the statement before them is in a function that
	// ended, and the function it is declared in has no end.
	at(t, lineOtherFn+3, 0, "other", vm.FnKindClosure) // its closing brace
	at(t, lineOtherFn+4, 0, "main", vm.FnKindFunc)     // the blank line after other
	at(t, lineLast+1, 0, "main", vm.FnKindFunc)        // the blank line at the end
	at(t, lineLast+2, 0, "main", vm.FnKindFunc)        // the last comment

	// A lambda of the `.field` shorthand has no end either, and is as small as its
	// statement: the position in it is the main's.
	at(t, lineLambda, 0, "main", vm.FnKindFunc)
	at(t, lineLambda, colLambda, "main", vm.FnKindFunc)
	at(t, lineLambda, colShort, "main", vm.FnKindFunc)

	// Before the first statement, nothing.
	_, err := ix.FuncAtPos(file, 1, 0)
	require.ErrorIs(t, err, debugger.ErrFuncNotFound)
}

func TestIndexFuncAtPosPackages(t *testing.T) {
	prog, ix := indexBuild(t, indexTwoPackageFiles(), "main.b3")

	// The file is any suffix, and the function is of its package.
	lineHello := indexLineOf(t, indexSrcGreetA, "return prefix + name")
	for _, name := range []string{"a.b3", "greet/a.b3", "/work/greet/a.b3"} {
		info, err := ix.FuncAtPos(name, lineHello, 0)
		require.NoError(t, err, name)
		require.Equal(t, "hello", info.Name)
		require.Equal(t, "main/greet", info.Package)
		require.Equal(t, "main/greet.hello", info.QualifiedName())
		require.Equal(t, vm.SourcePos{File: indexGreetA, Line: lineHello - 1, Col: 1}, info.DeclPos)
	}

	lineBye := indexLineOf(t, indexSrcGreetB, "return name + suffix")
	info, err := ix.FuncAtPos("b.b3", lineBye, 5)
	require.NoError(t, err)
	require.Equal(t, "bye", info.Name)

	// The variable initializers of each file belong to $init of the package.
	lineSuffix := indexLineOf(t, indexSrcGreetB, "var suffix")
	info, err = ix.FuncAtPos("b.b3", lineSuffix, 0)
	require.NoError(t, err)
	require.Equal(t, "$init", info.Name)
	require.Equal(t, "main/greet", info.Package)

	// An empty file has no function.
	_, err = ix.FuncAtPos("empty.b3", 1, 0)
	require.ErrorIs(t, err, debugger.ErrFuncNotFound)

	// main.b3 is the main package's.
	info, err = ix.FuncAtPos("main.b3", indexLineOf(t, indexSrcTwoMain, "print(greet"), 3)
	require.NoError(t, err)
	require.Equal(t, "main", info.Name)
	require.Equal(t, prog.MainPackageIndex(), info.PackageIndex)

	// The function is the one of the listing.
	var listed []debugger.FuncInfo
	for _, f := range ix.Funcs("main/greet.hello") {
		listed = append(listed, f)
	}
	require.Len(t, listed, 1)
	info, err = ix.FuncAtPos("a.b3", lineHello, 0)
	require.NoError(t, err)
	require.Equal(t, listed[0], info)
}

func TestIndexFuncAtPosInvalid(t *testing.T) {
	_, ix := indexBuildSource(t, indexSrcSingle)

	for _, tc := range []struct {
		name      string
		line, col int
	}{
		{"line 0", 0, 0},
		{"a negative line", -3, 1},
		{"a negative column", 5, -1},
		{"the smallest", math.MinInt, math.MinInt},
	} {
		info, err := ix.FuncAtPos(btesting.MainFile, tc.line, tc.col)
		require.ErrorIs(t, err, debugger.ErrInvalidPosition, tc.name)
		require.Zero(t, info, tc.name)
	}

	// Large numbers are positions, outside the file.
	_, err := ix.FuncAtPos(btesting.MainFile, math.MaxInt, math.MaxInt)
	require.ErrorIs(t, err, debugger.ErrFuncNotFound)
	_, err = ix.FuncAtPos(btesting.MainFile, 8, math.MaxInt)
	require.ErrorIs(t, err, debugger.ErrFuncNotFound)

	_, err = ix.FuncAtPos("nothing.b3", 1, 1)
	require.ErrorIs(t, err, debugger.ErrFileNotFound)
}

func TestIndexFuncAtPosMultiFileInit(t *testing.T) {
	// A position is in a function of the file it names: the same line number in the
	// other file of the package is another function.
	files := map[string]string{
		"main.b3":                    "import \"//p\"\nfunc main() { p.a(); p.b() }\n",
		filepath.Join("p", "one.b3"): "func a() {\n\treturn 1\n}\n",
		filepath.Join("p", "two.b3"): "func b() {\n\treturn 2\n}\n",
	}
	_, ix := indexBuild(t, files, "main.b3")

	one, err := ix.FuncAtPos("one.b3", 2, 0)
	require.NoError(t, err)
	two, err := ix.FuncAtPos("two.b3", 2, 0)
	require.NoError(t, err)
	require.Equal(t, "a", one.Name)
	require.Equal(t, "b", two.Name)
	require.NotSame(t, one.Fn, two.Fn)
}

func TestIndexFuncAtPosFunctionsOnOneLine(t *testing.T) {
	// Functions declared on one line, inside one another: the innermost is the one
	// that starts last.
	src := `func main() {
	func a() { func b() { return func() { return 1 } } }
	a()
}
`
	_, ix := indexBuildSource(t, src)

	line := indexLineOf(t, src, "func a()")
	_, colA := indexPosOf(t, src, "func a()")
	_, colB := indexPosOf(t, src, "func b()")
	_, colLambda := indexPosOf(t, src, "func() { return 1 }")
	_, colOne := indexPosOf(t, src, "1 } } }")

	for _, tc := range []struct {
		col  int
		name string
	}{
		{colA - 1, "main"},
		{colA, "a"},
		{colB - 1, "a"},
		{colB, "b"},
		{colLambda - 1, "b"},
		{colLambda, "$anon"},
		{colOne, "$anon"},
		{colOne + 4, "b"},
		{colOne + 6, "a"},
		{colOne + 8, "main"},
	} {
		info, err := ix.FuncAtPos(btesting.MainFile, line, tc.col)
		require.NoError(t, err, "col %d", tc.col)
		require.Equal(t, tc.name, info.Name, "col %d", tc.col)
	}
}
