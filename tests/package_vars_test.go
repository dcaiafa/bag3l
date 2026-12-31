package tests

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// A program reads the variables of the packages that it imports, as they are when it
// reads them.
func TestPackageVariables(t *testing.T) {
	const conf = `
var limit = 10
var names = ["a"]
var table = {x: {y: 1}}
var empty
var twice = func(n) { return n * 2 }

func raise() {
	limit += 1
}
`
	tests := []struct {
		name string
		main string
		want string
	}{
		{"script_form", `
			import "//conf"
			print(conf.limit, conf.names, conf.empty)
		`, `10 [a] <nil>`},
		{"package_form", `
			import "//conf"
			var copy = conf.limit
			func main() { print(copy, conf.limit) }
		`, `10 10`},
		{"alias", `
			import c "//conf"
			print(c.limit)
		`, `10`},
		{"member_index_and_call", `
			import "//conf"
			print(conf.table.x.y, conf.names[0], conf.twice(4), conf.table.z?)
		`, `1 a 8 <nil>`},
		{"value_after_the_package_changes_it", `
			import "//conf"
			var before = conf.limit
			conf.raise()
			print(before, conf.limit)
		`, `10 11`},
		{"content_can_change", `
			import "//conf"
			conf.names[0] = "b"
			conf.table.x.y += 1
			print(conf.names, conf.table.x.y)
		`, `[b] 2`},
		{"closure_and_generator", `
			import "//conf"
			var get = &-> conf.limit
			func gen() { yield conf.limit }
			conf.raise()
			print(get(), List(gen()))
		`, `11 [11]`},
		{"pattern", `
			import "//conf"
			match 10 {
				conf.limit { print("limit") }
				_ { print("other") }
			}
		`, `limit`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runFiles(t, map[string]string{
				"main.b3":      tt.main,
				"conf/conf.b3": conf,
			})
			require.NoError(t, err)
			require.Equal(t, tt.want, out)
		})
	}
}

// The initializers of a package run before those of the packages that import it, and
// a variable with the same name in two packages is two variables.
func TestPackageVariablesBetweenPackages(t *testing.T) {
	out, err := runFiles(t, map[string]string{
		"main.b3": `
import "//a"
import "//b"

var v = "main"

func main() {
	print(v, a.v, b.v, a.from_b)
}
`,
		"a/a.b3": `
import "//b"

var v = "a"
var from_b = b.v + "!"
`,
		"b/b.b3": `
var other = 0
var v = "b"
`,
	})
	require.NoError(t, err)
	require.Equal(t, "main a b b!", out)
}

func TestPackageVariableErrors(t *testing.T) {
	tests := []struct {
		name string
		stmt string
		want string
	}{
		{"unknown", `print(conf.nosuch)`, "nosuch not declared by package conf"},
		{"assign", `conf.limit = 1`, "cannot assign to module"},
		{"assign_unknown", `conf.nosuch = 1`, "nosuch not declared by package conf"},
		{"compound", `conf.limit += 1`, "conf is an import, and cannot be used as a value"},
		{"increment", `conf.limit++`, "conf is an import, and cannot be used as a value"},
		{"blank", `print(conf._)`, "_ not declared by package conf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := runFiles(t, map[string]string{
				"main.b3":      "import \"//conf\"\n" + tt.stmt + "\n",
				"conf/conf.b3": "var limit = 10\nvar _ = 1\n",
			})
			require.ErrorContains(t, err, tt.want)
		})
	}
}

// An expression of the debugger reads the variables of an imported package, and
// cannot assign to them.
func TestEvalPackageVariables(t *testing.T) {
	h := newEvalHarness(t)
	out := h.RunFiles(map[string]string{
		"main.b3": `import "//conf"

func main() {
	conf.raise()
	print(dbg.eval("conf.limit + 1"), dbg.eval("(&-> conf.limit)()"))
	print(dbg.err("conf.limit = 1"))
}
`,
		"conf/conf.b3": `var limit = 10

func raise() {
	limit = 20
}
`,
	})
	require.Equal(t, "21 20\n1:1: cannot assign to module", out)
}
