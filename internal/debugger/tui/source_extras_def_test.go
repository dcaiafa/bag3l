package tui_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The program that "gd" is tried on: count calls a function of another package and one that does not exist, and main
// calls count and a helper that two functions of the package have.
const sourceExtrasCalls = `import "util"

func count(path) {
  return util.twice(len(path)) + missing(path)
}

func main(args) {
  var totals = args | map(count)
  helper()
  return totals
}
`

// "gd" goes to the place where the function that the cursor line names is declared, in this file and in another one,
// by the name of a function of the package of the file, and by a package and a name; a name that is no function of
// the program, a name that is more than one, a line that has no name, and a debuggee that is not there are said on
// the status bar.
func TestSourceExtrasGoToDefinition(t *testing.T) {
	d := sourceExtrasNewDebuggee(t)
	wc, util := &dap.Source{Name: "wc.b3", Path: sourcePath}, &dap.Source{Name: "util.b3", Path: "lib/util.b3"}
	d.setFunctions(
		dapwire.FunctionInfo{Name: "twice", Package: "main/util", Kind: "func", Source: util, Line: 1, EndLine: 3},
		dapwire.FunctionInfo{Name: "count", Package: "main", Kind: "func", Source: wc, Line: 3, EndLine: 5},
		dapwire.FunctionInfo{Name: "main", Package: "main", Kind: "func", Source: wc, Line: 7, EndLine: 11},
		dapwire.FunctionInfo{Name: "helper", Package: "main", Kind: "closure", Source: wc, Line: 20},
		dapwire.FunctionInfo{Name: "helper", Package: "main", Kind: "closure", Source: wc, Line: 30},
		dapwire.FunctionInfo{Name: "$anon", Package: "main", Kind: "closure", Source: wc, Line: 8},
		dapwire.FunctionInfo{Name: "$main", Package: "main", Kind: "pkgMain"},
	)
	h := sourceNew(t, 100, 24, sourceExtrasCalls, 4)
	h.Session.SetConn(d.conn)
	h.Session.SetSource("lib/util.b3", "func twice(x) {\n  return x * 2\n}\n")
	lines := strings.Split(sourceExtrasCalls, "\n")
	gd := func(line int, name string) { // Goes to the line, and presses gd with the column of the name in it as the count.
		t.Helper()
		h.Key(strings.Split(strconv.Itoa(line), "")...)
		h.Key("G")
		h.Key(strings.Split(strconv.Itoa(strings.Index(lines[line-1], name)+1), "")...)
		h.Key("g", "d")
	}

	// A package and a name: another file, at the line that the function is declared on.
	gd(4, "twice")
	require.Contains(t, h.Line(0), "Source  lib/util.b3")
	require.Equal(t, 1, sourceCursor(t, h))
	require.Equal(t, []string{dapwire.CmdFunctions}, d.requests(), "the functions were asked for")

	// A name of the package of the file, in the file that it is declared in: the cursor goes to its line.
	h.Key(".")
	gd(8, "count")
	require.Contains(t, h.Line(0), "Source  "+sourcePath)
	require.Equal(t, 3, sourceCursor(t, h))

	// A native function has no source, and a name that nothing declares is not found: the cursor stays.
	gd(8, "map")
	require.Contains(t, h.Status(), "no definition of map in the program")
	gd(4, "missing")
	require.Contains(t, h.Status(), "no definition of missing in the program")
	require.Equal(t, 4, sourceCursor(t, h))

	gd(9, "helper")
	require.Contains(t, h.Status(), "helper is ambiguous: "+sourcePath+":20, "+sourcePath+":30")

	h.Key("5", "G", "g", "d") // A line with only a brace.
	require.Contains(t, h.Status(), "no identifier on line 5")

	h.Session.SetConn(nil)
	gd(8, "count")
	require.Contains(t, h.Status(), "not connected to the debuggee")
}
