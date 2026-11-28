package btesting_test

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/stretchr/testify/require"
)

// recordingTB is a testing.TB that records a Fatalf instead of failing the test,
// and ends the goroutine it was called on, as the real one does.
type recordingTB struct {
	testing.TB
	failed  bool
	message string
}

func (r *recordingTB) Helper() {}

func (r *recordingTB) Fatalf(format string, args ...any) {
	r.failed = true
	r.message = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// compileInGoroutine calls compile with a TB that records a failure, and returns
// the TB. The call runs in a goroutine of its own, since Fatalf ends it.
func compileInGoroutine(compile func(tb testing.TB)) *recordingTB {
	rec := &recordingTB{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		compile(rec)
	}()
	<-done
	return rec
}

func TestCompileSource(t *testing.T) {
	const src = "print(1)\n"
	prog := btesting.CompileSource(t, src)

	// The program is the single file MainFile, which is the name the positions of its
	// code have, and its text is not retained unless asked for.
	require.Equal(t, "main.b3", btesting.MainFile)
	info := prog.MainPackage().DebugInfo()
	require.Len(t, info.Sources, 1)
	require.Equal(t, btesting.MainFile, info.Sources[0].Path)
	require.Equal(t, sha256.Sum256([]byte(src)), info.Sources[0].SHA256)
	require.False(t, info.Sources[0].HasText)
	require.Empty(t, info.Sources[0].Text)

	// It compiled, and nothing ran: the VM was not even created.
	require.NotNil(t, prog.MainFn())
	require.Equal(t, "main", prog.MainPackage().Name)
}

func TestCompileSourceRetainSources(t *testing.T) {
	const src = "print(1)\n// héllo\n"
	prog := btesting.CompileSource(t, src, btesting.RetainSources)

	info := prog.MainPackage().DebugInfo()
	require.Len(t, info.Sources, 1)
	require.True(t, info.Sources[0].HasText)
	require.Equal(t, src, info.Sources[0].Text)
}

func TestCompileSourceHasTheSameLibraryAsRun(t *testing.T) {
	// The library and the harness package are registered, so a program that Run
	// runs compiles here too.
	const src = `func f() { return 7 }
print(harness.call(f), str.to_upper("x"))
`
	prog := btesting.CompileSource(t, src)
	require.NotNil(t, prog.MainFn())
	btesting.RunO(t, src, "7 X")

	names := map[string]bool{}
	for _, pkg := range prog.Packages {
		names[pkg.Name] = true
	}
	for _, want := range []string{"$global", "str", "harness", "main"} {
		require.True(t, names[want], want)
	}
	require.Equal(t, "main", prog.MainPackage().Name, "the main package is the last")
}

func TestCompileFiles(t *testing.T) {
	files := map[string]string{
		filepath.Join("app", "main.b3"): `import "//greet"

func main() {
	print(greet.hello("x"))
}
`,
		filepath.Join("app", "greet", "a.b3"): "func hello(n) { return \"hello \" + n }\n",
		filepath.Join("app", "greet", "b.b3"): "func bye(n) { return \"bye \" + n }\n",
	}

	for _, retain := range []bool{false, true} {
		var opts []btesting.CompileOption
		if retain {
			opts = append(opts, btesting.RetainSources)
		}
		prog := btesting.CompileFiles(t, files, filepath.Join("app", "main.b3"), opts...)

		// The program path is given to the compiler as it is, the module is the directory
		// of it, and the files of a package are joined to it.
		sources := map[string]string{}
		var names []string
		for _, pkg := range prog.Packages {
			if pkg.Builtin {
				continue
			}
			names = append(names, pkg.Name)
			for _, src := range pkg.DebugInfo().Sources {
				require.Equal(t, retain, src.HasText, src.Path)
				require.Equal(t, sha256.Sum256([]byte(files[src.Path])), src.SHA256, src.Path)
				if retain {
					require.Equal(t, files[src.Path], src.Text, src.Path)
				}
				sources[src.Path] = pkg.Name
			}
		}
		require.Equal(t, []string{"main/greet", "main"}, names)
		require.Equal(t, map[string]string{
			filepath.Join("app", "main.b3"):       "main",
			filepath.Join("app", "greet", "a.b3"): "main/greet",
			filepath.Join("app", "greet", "b.b3"): "main/greet",
		}, sources)
	}
}

func TestCompileFilesModuleName(t *testing.T) {
	prog := btesting.CompileFiles(t, map[string]string{
		"bagl.mod": "module: shop\n",
		"main.b3":  "func main() {}\n",
	}, "main.b3")
	require.Equal(t, "shop", prog.MainPackage().Name)
}

func TestCompileFailureFailsTheTest(t *testing.T) {
	// A program that does not compile fails the test that compiles it.
	rec := compileInGoroutine(func(tb testing.TB) {
		btesting.CompileSource(tb, "func (\n")
	})
	require.True(t, rec.failed)
	require.Contains(t, rec.message, "compile")
	require.Contains(t, rec.message, btesting.MainFile)

	// So does a main file that is not in the files.
	rec = compileInGoroutine(func(tb testing.TB) {
		btesting.CompileFiles(tb, map[string]string{"a.b3": ""}, "b.b3")
	})
	require.True(t, rec.failed)
	require.Contains(t, rec.message, "b.b3")

	// And an option that does not exist.
	rec = compileInGoroutine(func(tb testing.TB) {
		btesting.CompileSource(tb, "", btesting.CompileOption(0))
	})
	require.True(t, rec.failed)
	require.Contains(t, rec.message, "unknown compile option")
}

func TestCompileSourceCompilesEachProgramOnItsOwn(t *testing.T) {
	// Two programs share nothing: the second does not see the first, and the order of
	// their packages is the same.
	one := btesting.CompileSource(t, "func a() {}\nfunc main() {}\n")
	two := btesting.CompileSource(t, "func b() {}\nfunc main() {}\n")

	require.Len(t, two.Packages, len(one.Packages))
	require.NotSame(t, one.MainPackage(), two.MainPackage())
	require.Contains(t, one.MainPackage().Symbols, "a")
	require.NotContains(t, one.MainPackage().Symbols, "b")
	require.Contains(t, two.MainPackage().Symbols, "b")
	require.NotContains(t, two.MainPackage().Symbols, "a")
}
