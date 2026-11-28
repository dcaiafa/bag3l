package debugger_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The tests of the program index (index.go and the files that go with it). They
// compile programs with internal/btesting and look things up in the index of
// each: the files, the statement starts and how a source breakpoint binds to
// them, the functions, and the addresses.
//
// Positions in the expectations are found in the text of the program with
// indexPosOf, by a marker, so that a program can be edited without recounting
// columns. Columns are 1-based byte offsets and a tab is one column.

// indexSrcSingle is the single-file program of most of the tests. It has a
// function with `func main`, so it is not a script: the functions are at package
// level. It has a comment and blank lines, a package-level variable with an
// initializer and one without, an empty function, one with declarations that emit
// nothing, a generator, a function with a lifted parameter, and a main with each
// kind of statement the binding rules care about. The text ends with a blank line.
const indexSrcSingle = `// A comment on line one.

var g = 5
var h

func add(a, b) {
	return a + b
}

func empty() {}

func decls() {
	var x
	var y
}

func gen(n) {
	for i in range(n) {
		yield i
	}
}

func lifted(p) {
	var f = func() { return p }
	return f()
}

func main() {
	var xs = [1, 2, 3, 4]
	var a = 0; var b = 0
	a = 1; b = 2
	xs | filter(func(x) { return x > 2 }) | print
	xs | filter(func(x) {
		var y = x
		return y > 2
	}) | print
	for x in xs { print(x) }
	var n = 0
	while n < 2 { n++ }
	if a == 1 {
		print("one")
	} else if a == 2 {
		print("two")
	} else {
		print("other")
	}
	defer print("bye")
	print(add(a, b), g, h)
}

`

// indexSrcScript is a script: it has no `func main`, so the compiler wraps its
// statements in a synthesized main, and its functions are closures of that main.
// Two functions are called helper, one nested in the other function.
const indexSrcScript = `// A script.
var xs = [1, 2, 3]
func helper(n) {
	return n + 1
}
func other() {
	func helper(n) { return n }
	return helper(1)
}

var total = 0
for x in xs { total += helper(x) }
xs | map(.name) | print
print(other(), total)

// A last comment.
`

// The program of two packages, main and greet, where greet has three files, one
// of them empty.
const (
	indexSrcTwoMain = `import "//greet"
import "str"

func main() {
	print(greet.hello("x"), str.to_upper("y"))
}
`

	indexSrcGreetA = `var prefix = "hello "

func hello(name) {
	return prefix + name
}
`

	indexSrcGreetB = `import "encoding/hex"

var suffix = "!"

func bye(name) {
	return name + suffix + hex.encode("a")
}
`

	indexSrcGreetEmpty = ``
)

var (
	indexGreetA     = filepath.Join("greet", "a.b3")
	indexGreetB     = filepath.Join("greet", "b.b3")
	indexGreetEmpty = filepath.Join("greet", "empty.b3")
)

func indexTwoPackageFiles() map[string]string {
	return map[string]string{
		"main.b3":       indexSrcTwoMain,
		indexGreetA:     indexSrcGreetA,
		indexGreetB:     indexSrcGreetB,
		indexGreetEmpty: indexSrcGreetEmpty,
	}
}

// indexPathsMain is the file the program of indexPathsFiles starts from. It is in a
// directory, so that the path of every file of the program has a directory in it.
var indexPathsMain = filepath.Join("app", "main.b3")

// indexPathsFiles is a program whose files are in directories: two packages have a
// file called util.b3 and one has abc.b3.
func indexPathsFiles() map[string]string {
	return map[string]string{
		indexPathsMain: `import "//x"
import "//y"

func main() {
	x.f()
	y.g()
}
`,
		filepath.Join("app", "x", "util.b3"): "func f() {}\n",
		filepath.Join("app", "x", "abc.b3"):  "func h() {}\n",
		filepath.Join("app", "y", "util.b3"): "func g() {}\n",
	}
}

// indexPosOf returns the line and the column, both 1-based and the column a byte
// offset, of the only occurrence of marker in src.
func indexPosOf(t *testing.T, src, marker string) (line, col int) {
	t.Helper()
	require.Equal(t, 1, strings.Count(src, marker), "the marker %q must occur once", marker)
	at := strings.Index(src, marker)
	line = 1 + strings.Count(src[:at], "\n")
	col = at - strings.LastIndex(src[:at], "\n")
	return line, col
}

// indexLineOf returns the line of the only occurrence of marker in src.
func indexLineOf(t *testing.T, src, marker string) int {
	t.Helper()
	line, _ := indexPosOf(t, src, marker)
	return line
}

// indexBuild compiles the files and indexes the program.
func indexBuild(
	t *testing.T,
	files map[string]string,
	mainFile string,
	opts ...btesting.CompileOption,
) (*vm.Program, *debugger.ProgramIndex) {
	t.Helper()
	prog := btesting.CompileFiles(t, files, mainFile, opts...)
	return prog, debugger.NewProgramIndex(prog)
}

// indexBuildSource compiles a program of one file and indexes it.
func indexBuildSource(
	t *testing.T,
	src string,
	opts ...btesting.CompileOption,
) (*vm.Program, *debugger.ProgramIndex) {
	t.Helper()
	prog := btesting.CompileSource(t, src, opts...)
	return prog, debugger.NewProgramIndex(prog)
}

// indexFnName is the display name of fn.
func indexFnName(fn *vm.Fn) string {
	return fn.DebugInfo().Name
}

// indexAllFns returns every Bag3l function of the program, with the index of its
// package, in order.
func indexAllFns(prog *vm.Program) []struct {
	PkgIndex int
	Literal  int
	Fn       *vm.Fn
} {
	var fns []struct {
		PkgIndex int
		Literal  int
		Fn       *vm.Fn
	}
	for i, pkg := range prog.Packages {
		for _, lit := range pkg.Fns() {
			fns = append(fns, struct {
				PkgIndex int
				Literal  int
				Fn       *vm.Fn
			}{i, lit.Index, lit.Fn})
		}
	}
	return fns
}

// indexFnNamed returns the one function of the program of the given display name
// and kind. kind is ignored when it is FnKindUnknown.
func indexFnNamed(t *testing.T, prog *vm.Program, name string, kind vm.FnKind) *vm.Fn {
	t.Helper()
	var found *vm.Fn
	for _, f := range indexAllFns(prog) {
		info := f.Fn.DebugInfo()
		if info.Name != name || (kind != vm.FnKindUnknown && info.Kind != kind) {
			continue
		}
		require.Nil(t, found, "more than one function %s (%v)", name, kind)
		found = f.Fn
	}
	require.NotNil(t, found, "no function %s (%v)", name, kind)
	return found
}

// ---------------------------------------------------------------------------
// Files

func TestIndexFiles(t *testing.T) {
	for _, retain := range []bool{false, true} {
		name := "text not retained"
		var opts []btesting.CompileOption
		if retain {
			name = "text retained"
			opts = append(opts, btesting.RetainSources)
		}
		t.Run(name, func(t *testing.T) {
			files := indexTwoPackageFiles()
			prog, ix := indexBuild(t, files, "main.b3", opts...)

			greetPos := -1
			for i, pkg := range prog.Packages {
				if pkg.Name == "main/greet" {
					greetPos = i
				}
			}
			require.GreaterOrEqual(t, greetPos, 0)
			mainPos := prog.MainPackageIndex()
			require.Greater(t, mainPos, greetPos)

			// Ordered by package, then in the order the compiler read the files, which
			// sorts them by name. The main package is the last one and has one file.
			want := []debugger.FileInfo{
				{Path: indexGreetA, Package: "main/greet", PackageIndex: greetPos},
				{Path: indexGreetB, Package: "main/greet", PackageIndex: greetPos},
				{Path: indexGreetEmpty, Package: "main/greet", PackageIndex: greetPos},
				{Path: "main.b3", Package: "main", PackageIndex: mainPos},
			}
			for i := range want {
				want[i].SHA256 = sha256.Sum256([]byte(files[want[i].Path]))
				want[i].HasText = retain
			}
			require.Equal(t, want, ix.Files())

			// Stable: the same again, and the slice is the caller's.
			got := ix.Files()
			got[0].Path = "changed"
			require.Equal(t, want, ix.Files())
		})
	}
}

func TestIndexFilesInline(t *testing.T) {
	// cmd/bag3l compiles the code of -c as the file <inline>.
	src := "print(1)\n"
	prog := btesting.CompileFiles(t, map[string]string{"<inline>": src}, "<inline>")
	ix := debugger.NewProgramIndex(prog)

	files := ix.Files()
	require.Len(t, files, 1)
	require.Equal(t, "<inline>", files[0].Path)
	require.Equal(t, sha256.Sum256([]byte(src)), files[0].SHA256)

	resolved, err := ix.ResolveFile("<inline>")
	require.NoError(t, err)
	require.Equal(t, "<inline>", resolved)

	// The suffix is on components, and <inline> is one.
	_, err = ix.ResolveFile("inline")
	require.ErrorIs(t, err, debugger.ErrFileNotFound)

	pos, err := ix.ResolveLine("<inline>", 1, 0)
	require.NoError(t, err)
	require.Equal(t, "<inline>", pos.File)
	require.Equal(t, 1, pos.Line)
}

// ---------------------------------------------------------------------------
// ResolveFile

func TestIndexResolveFile(t *testing.T) {
	_, ix := indexBuild(t, indexPathsFiles(), indexPathsMain)

	// The recorded paths: the program as it was given, and the files of the
	// packages joined to the directory of the program.
	var recorded []string
	for _, f := range ix.Files() {
		recorded = append(recorded, f.Path)
	}
	slices.Sort(recorded)
	require.Equal(t, []string{
		filepath.Join("app", "main.b3"),
		filepath.Join("app", "x", "abc.b3"),
		filepath.Join("app", "x", "util.b3"),
		filepath.Join("app", "y", "util.b3"),
	}, recorded)

	tests := []struct {
		name string
		in   string
		want string // the recorded path; empty for no match
	}{
		// Step 1: exactly.
		{"exact", "app/main.b3", "app/main.b3"},
		{"exact in a directory", "app/x/util.b3", "app/x/util.b3"},

		// Step 2: the same path, written differently.
		{"dot slash", "./app/main.b3", "app/main.b3"},
		{"repeated slash", "app//main.b3", "app/main.b3"},
		{"dot component", "app/./x/util.b3", "app/x/util.b3"},
		{"dot dot component", "app/x/../main.b3", "app/main.b3"},
		{"backslashes", `app\x\util.b3`, "app/x/util.b3"},
		{"backslashes and dot slash", `.\app\main.b3`, "app/main.b3"},
		{"trailing slash is nothing", "app/main.b3/", "app/main.b3"},

		// Step 3: by suffix, a recorded path ends with the name.
		{"base name", "main.b3", "app/main.b3"},
		{"directory and base name", "x/util.b3", "app/x/util.b3"},
		{"base name of one", "abc.b3", "app/x/abc.b3"},
		{"suffix with dot slash", "./x/util.b3", "app/x/util.b3"},
		{"suffix with backslash", `y\util.b3`, "app/y/util.b3"},

		// Step 3: by suffix, the name ends with a recorded path, which is the case of
		// an absolute path of the client.
		{"absolute path", "/home/me/src/app/main.b3", "app/main.b3"},
		{"absolute path of another file", "/home/me/src/app/x/abc.b3", "app/x/abc.b3"},
		{"windows absolute path", `C:\Users\me\app\y\util.b3`, "app/y/util.b3"},
		{"relative path above", "../src/app/main.b3", "app/main.b3"},
		{"leading dot dot is ignored", "../app/main.b3", "app/main.b3"},

		// Not a match: the suffix is on whole components.
		{"characters are not components", "c.b3", ""},
		{"characters are not components, again", "bc.b3", ""},
		{"a directory is not a file", "app", ""},
		{"a prefix is not a suffix", "app/main", ""},
		{"another directory", "/home/me/src/other/x/util.b3", ""},
		{"no such file", "nothing.b3", ""},
		{"no such file in a directory", "x/nothing.b3", ""},

		// Names with nothing to compare.
		{"empty", "", ""},
		{"dot", ".", ""},
		{"slash", "/", ""},
		{"dot dot", "..", ""},
		{"dot slash dot", "./.", ""},
		{"blanks", "  ", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ix.ResolveFile(tc.in)
			if tc.want == "" {
				require.Error(t, err)
				require.Empty(t, got)
				require.ErrorIs(t, err, debugger.ErrFileNotFound)
				require.NotErrorIs(t, err, debugger.ErrAmbiguousFile)

				var notFound *debugger.FileNotFoundError
				require.ErrorAs(t, err, &notFound)
				require.Equal(t, tc.in, notFound.Name)
				require.Equal(t, fmt.Sprintf("file %q is not part of the program", tc.in), err.Error())
				return
			}
			require.NoError(t, err)
			require.Equal(t, filepath.FromSlash(tc.want), got)
		})
	}
}

func TestIndexResolveFileAmbiguous(t *testing.T) {
	_, ix := indexBuild(t, indexPathsFiles(), indexPathsMain)

	// Two packages have a util.b3. The candidates are listed in sorted order.
	_, err := ix.ResolveFile("util.b3")
	require.Error(t, err)
	require.ErrorIs(t, err, debugger.ErrAmbiguousFile)
	require.NotErrorIs(t, err, debugger.ErrFileNotFound)

	var ambiguous *debugger.AmbiguousFileError
	require.ErrorAs(t, err, &ambiguous)
	require.Equal(t, "util.b3", ambiguous.Name)
	require.Equal(t, []string{
		filepath.Join("app", "x", "util.b3"),
		filepath.Join("app", "y", "util.b3"),
	}, ambiguous.Candidates)
	require.Contains(t, err.Error(), filepath.Join("app", "x", "util.b3"))
	require.Contains(t, err.Error(), filepath.Join("app", "y", "util.b3"))

	// The methods that take a file report it as well.
	_, err = ix.ResolveLine("util.b3", 1, 0)
	require.ErrorIs(t, err, debugger.ErrAmbiguousFile)
	_, err = ix.LineCandidates("util.b3", 1, 10)
	require.ErrorIs(t, err, debugger.ErrAmbiguousFile)
	_, err = ix.FuncAtPos("util.b3", 1, 0)
	require.ErrorIs(t, err, debugger.ErrAmbiguousFile)

	// A longer suffix tells them apart, and so does the exact path.
	got, err := ix.ResolveFile("x/util.b3")
	require.NoError(t, err)
	require.Equal(t, filepath.Join("app", "x", "util.b3"), got)
	got, err = ix.ResolveFile(filepath.Join("app", "y", "util.b3"))
	require.NoError(t, err)
	require.Equal(t, filepath.Join("app", "y", "util.b3"), got)
}

func TestIndexResolveFileNotFoundIsReportedByEveryMethod(t *testing.T) {
	_, ix := indexBuildSource(t, "print(1)\n")

	_, err := ix.ResolveLine("nothing.b3", 1, 0)
	require.ErrorIs(t, err, debugger.ErrFileNotFound)
	_, err = ix.LineCandidates("nothing.b3", 1, 10)
	require.ErrorIs(t, err, debugger.ErrFileNotFound)
	_, err = ix.FuncAtPos("nothing.b3", 1, 0)
	require.ErrorIs(t, err, debugger.ErrFileNotFound)
}

func TestIndexResolveFileExactBeatsSuffix(t *testing.T) {
	// main.b3 is the program, and the package p has a file of the same name. The
	// name main.b3 is exactly the first, though it is also the suffix of the
	// second, and "./main.b3" is the same path as the first once cleaned.
	files := map[string]string{
		"main.b3":                     "import \"//p\"\nfunc main() { p.f() }\n",
		filepath.Join("p", "main.b3"): "func f() {}\n",
	}
	_, ix := indexBuild(t, files, "main.b3")

	for _, name := range []string{"main.b3", "./main.b3", "sub/../main.b3"} {
		got, err := ix.ResolveFile(name)
		require.NoError(t, err, name)
		require.Equal(t, "main.b3", got, name)
	}

	// Only a suffix, and only one recorded path is one.
	got, err := ix.ResolveFile("/work/main.b3")
	require.NoError(t, err)
	require.Equal(t, "main.b3", got)

	got, err = ix.ResolveFile("p/main.b3")
	require.NoError(t, err)
	require.Equal(t, filepath.Join("p", "main.b3"), got)

	// An absolute path of the file in p: both recorded paths are a suffix of it, and
	// the index cannot tell which of the two the client means, since the paths were
	// recorded relative to a directory it does not know. It is ambiguous, not the
	// longer match.
	_, err = ix.ResolveFile("/work/p/main.b3")
	require.ErrorIs(t, err, debugger.ErrAmbiguousFile)
	var ambiguous *debugger.AmbiguousFileError
	require.ErrorAs(t, err, &ambiguous)
	require.Equal(t, []string{"main.b3", filepath.Join("p", "main.b3")}, ambiguous.Candidates)
}

func TestIndexResolveFileRecordedAboveTheWorkingDirectory(t *testing.T) {
	// A program started as `bag3l ../app/main.b3` has the paths ../app/main.b3
	// and ../app/x/util.b3. The ".." says nothing about where the file is for a
	// client that writes absolute paths.
	main := filepath.Join("..", "app", "main.b3")
	files := map[string]string{
		main: "import \"//x\"\nfunc main() { x.f() }\n",
		filepath.Join("..", "app", "x", "util.b3"): "func f() {}\n",
	}
	_, ix := indexBuild(t, files, main)

	var recorded []string
	for _, f := range ix.Files() {
		recorded = append(recorded, f.Path)
	}
	require.ElementsMatch(t, []string{main, filepath.Join("..", "app", "x", "util.b3")}, recorded)

	tests := []struct {
		in   string
		want string
	}{
		{filepath.Join("..", "app", "main.b3"), main},
		{"../app/./main.b3", main},
		{"app/main.b3", main},
		{"main.b3", main},
		{"/home/me/app/main.b3", main},
		{"/home/me/app/x/util.b3", filepath.Join("..", "app", "x", "util.b3")},
		{"x/util.b3", filepath.Join("..", "app", "x", "util.b3")},
		{"../../elsewhere/app/main.b3", main},
	}
	for _, tc := range tests {
		got, err := ix.ResolveFile(tc.in)
		require.NoError(t, err, tc.in)
		require.Equal(t, tc.want, got, tc.in)
	}

	_, err := ix.ResolveFile("/home/me/other/main.b3")
	require.ErrorIs(t, err, debugger.ErrFileNotFound)
}

func TestIndexResolveFileDoesNotMatchWithinAComponent(t *testing.T) {
	// A directory called xabc is not abc, and the file xabc.b3 is not abc.b3.
	files := map[string]string{
		"main.b3":                       "import \"//pkg\"\nfunc main() { pkg.f() }\n",
		filepath.Join("pkg", "xabc.b3"): "func f() {}\n",
		filepath.Join("pkg", "abc.b3"):  "func g() {}\n",
		filepath.Join("pkg", "b3.b3"):   "func h() {}\n",
		filepath.Join("pkg", "x.b3.b3"): "func i() {}\n",
		filepath.Join("pkg", "a b.b3"):  "func j() {}\n",
	}
	_, ix := indexBuild(t, files, "main.b3")

	got, err := ix.ResolveFile("abc.b3")
	require.NoError(t, err)
	require.Equal(t, filepath.Join("pkg", "abc.b3"), got)

	for _, name := range []string{"bc.b3", "c.b3", "pkg/bc.b3", "kg/abc.b3", "b3", ".b3", "x"} {
		_, err := ix.ResolveFile(name)
		require.ErrorIs(t, err, debugger.ErrFileNotFound, name)
	}

	// A name with a blank in it is a name.
	got, err = ix.ResolveFile("a b.b3")
	require.NoError(t, err)
	require.Equal(t, filepath.Join("pkg", "a b.b3"), got)
}

func TestIndexFileErrorsMatchTheirSentinels(t *testing.T) {
	var notFound error = &debugger.FileNotFoundError{Name: "x"}
	require.True(t, errors.Is(notFound, debugger.ErrFileNotFound))
	require.False(t, errors.Is(notFound, debugger.ErrAmbiguousFile))

	var ambiguous error = &debugger.AmbiguousFileError{Name: "x", Candidates: []string{"a/x", "b/x"}}
	require.True(t, errors.Is(ambiguous, debugger.ErrAmbiguousFile))
	require.False(t, errors.Is(ambiguous, debugger.ErrFileNotFound))
	require.Contains(t, ambiguous.Error(), "a/x, b/x")
}

func TestIndexResolveFileAbsoluteRecordedPaths(t *testing.T) {
	// A program started as `bag3l /work/app/main.b3` has absolute paths. A client
	// can write them in full, or any suffix of them, and a relative path that
	// ends the same way is a suffix too.
	main := filepath.FromSlash("/work/app/main.b3")
	util := filepath.FromSlash("/work/app/x/util.b3")
	files := map[string]string{
		main: "import \"//x\"\nfunc main() { x.f() }\n",
		util: "func f() {}\n",
	}
	_, ix := indexBuild(t, files, main)

	var recorded []string
	for _, f := range ix.Files() {
		recorded = append(recorded, f.Path)
	}
	require.ElementsMatch(t, []string{main, util}, recorded)

	for in, want := range map[string]string{
		"/work/app/main.b3":           main,
		"//work//app/./main.b3":       main,
		"/work/app/y/../main.b3":      main,
		"work/app/main.b3":            main,
		"app/main.b3":                 main,
		"main.b3":                     main,
		"./main.b3":                   main,
		`\work\app\x\util.b3`:         util,
		"x/util.b3":                   util,
		"util.b3":                     util,
		"/home/me/work/app/x/util.b3": util,
	} {
		got, err := ix.ResolveFile(in)
		require.NoError(t, err, in)
		require.Equal(t, want, got, in)
	}

	for _, in := range []string{"/other/app/main.b3", "/work/main.b3", "/work/app/x/main.b3", "/app/main.b3x"} {
		_, err := ix.ResolveFile(in)
		require.ErrorIs(t, err, debugger.ErrFileNotFound, in)
	}
}
