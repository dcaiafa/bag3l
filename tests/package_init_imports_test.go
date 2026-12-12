package tests

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// runFiles compiles and runs the program main.b3 of a memory file system
// holding files, and returns what it printed.
func runFiles(t *testing.T, files map[string]string) (string, error) {
	t.Helper()

	c := compiler.New()
	lib.RegisterAll(c)

	memFS := fs.NewMem()
	for file, text := range files {
		memFS.Put(file, []byte(text))
	}
	c.SetFS(memFS)

	prog, err := c.Compile("main.b3")
	if err != nil {
		return "", err
	}

	out := &strings.Builder{}
	m := vm.NewVM(prog)
	libio.SetStdout(m, out)
	err = m.Run(nil)
	return strings.TrimSpace(out.String()), err
}

func TestPackageInitializerSeesFileImports(t *testing.T) {
	t.Run("OneFile", func(t *testing.T) {
		out, err := runFiles(t, map[string]string{
			"main.b3": `
import "//greet"

func main() {
	print(greet.shout("x"))
}
`,
			"greet/greet.b3": `
import "str"

var banner = str.to_upper("hi")

func shout(s) {
	return banner + str.to_upper(s)
}
`,
		})
		require.NoError(t, err)
		require.Equal(t, "HIX", out)
	})

	t.Run("AliasAndClosure", func(t *testing.T) {
		out, err := runFiles(t, map[string]string{
			"main.b3": `
import "//greet"

func main() {
	print(greet.get())
}
`,
			"greet/greet.b3": `
import up "str"

var banner = func() { return up.to_upper("hi") }

func get() {
	return banner()
}
`,
		})
		require.NoError(t, err)
		require.Equal(t, "HI", out)
	})

	t.Run("EachFileUsesItsOwnImports", func(t *testing.T) {
		// Both files bind the name x, to different packages.
		out, err := runFiles(t, map[string]string{
			"main.b3": `
import "//greet"

func main() {
	print(greet.get_a(), greet.get_b())
}
`,
			"greet/a.b3": `
import x "str"

var a = x.to_upper("a")

func get_a() {
	return a
}
`,
			"greet/b.b3": `
import x "encoding/hex"

var b = x.encode("b")

func get_b() {
	return b
}
`,
		})
		require.NoError(t, err)
		require.Equal(t, "A 62", out)
	})

	t.Run("MainPackageInitializer", func(t *testing.T) {
		out, err := runFiles(t, map[string]string{
			"main.b3": `
import "//greet"

var banner = greet.shout("x")

func main() {
	print(banner)
}
`,
			"greet/greet.b3": `
func shout(s) {
	return s + "!"
}
`,
		})
		require.NoError(t, err)
		require.Equal(t, "x!", out)
	})
}

func TestPackageInitializerDoesNotSeeOtherFileImports(t *testing.T) {
	_, err := runFiles(t, map[string]string{
		"main.b3": `
import "//greet"

func main() {
	print(greet.get_a())
}
`,
		"greet/a.b3": `
import "str"

var a = "a"

func get_a() {
	return a
}
`,
		"greet/b.b3": `
var b = str.to_upper("b")
`,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), `Symbol "str" not found`)
}
