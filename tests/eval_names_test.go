package tests

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/stretchr/testify/require"
)

// evalNamesProg has a name of every step of the resolution of CompileEval: pseudo
// variables come with the scope, and the program has a local that hides a global, a
// block local that is out of scope at the end of main, a parameter, a function, a file
// import and a global.
const evalNamesProg = `import up "str"

var g = 100
var shadowed = 1

func helper(a) { return a * 2 }

func main() {
	var x = 1
	var f = func() { return x }
	if x > 0 {
		var inner = 2
		print(inner)
	}
	var shadowed = 3
	print(x, f, g, helper, shadowed, up.to_upper("a"))
}
`

// evalNameKinds returns the kind of each name that EvalNames lists.
func evalNameKinds(t *testing.T, sc compiler.EvalScope) map[string]compiler.EvalNameKind {
	t.Helper()
	names, err := compiler.EvalNames(sc)
	require.NoError(t, err)
	kinds := make(map[string]compiler.EvalNameKind, len(names))
	for _, n := range names {
		_, dup := kinds[n.Name]
		require.False(t, dup, "%s is listed twice", n.Name)
		kinds[n.Name] = n.Kind
	}
	return kinds
}

// EvalNames lists the names in the order of the resolution, each once, as the step that
// has it: a local hides a global of its name, the imports of the file are those of the
// frame's file, and a local that is not in scope at the ip is not there.
func TestEvalNamesFollowTheResolution(t *testing.T) {
	f := newEvalFixture(t, evalNamesProg)
	sc := f.atEpilogue("main")
	sc.Pseudo = []string{"$ret"}

	names, err := compiler.EvalNames(sc)
	require.NoError(t, err)

	// The order is that of the kinds, and by name within one.
	for i := 1; i < len(names); i++ {
		prev, cur := names[i-1], names[i]
		require.True(t, prev.Kind < cur.Kind || (prev.Kind == cur.Kind && prev.Name < cur.Name),
			"%s (%v) before %s (%v)", prev.Name, prev.Kind, cur.Name, cur.Kind)
	}
	var head []string
	for _, n := range names[:5] {
		head = append(head, n.Kind.String()+" "+n.Name)
	}
	require.Equal(t, []string{"pseudo $ret", "local f", "local shadowed", "local x", "fileImport up"}, head)

	kinds := evalNameKinds(t, sc)
	require.Equal(t, compiler.EvalNameLocal, kinds["shadowed"], "the local hides the global")
	require.Equal(t, compiler.EvalNameGlobal, kinds["g"])
	require.Equal(t, compiler.EvalNameFunction, kinds["helper"])
	require.Equal(t, compiler.EvalNameFunction, kinds["main"])
	require.Equal(t, compiler.EvalNamePackageImport, kinds["str"])
	require.Equal(t, compiler.EvalNameBuiltin, kinds["print"])
	require.Equal(t, compiler.EvalNameBuiltin, kinds["len"])
	require.NotContains(t, kinds, "inner", "its block has ended")
	require.NotContains(t, kinds, "a", "a parameter of another function")

	// The imports say which package they stand for, and nothing else does.
	for _, n := range names {
		isImport := n.Kind == compiler.EvalNameFileImport || n.Kind == compiler.EvalNamePackageImport
		require.Equal(t, isImport, n.Pkg != nil, n.Name)
		if n.Name == "up" || n.Name == "str" {
			require.Equal(t, "str", n.Pkg.Name)
		}
	}

	// What the compiler makes up for the program is not a name that anyone can say.
	for name := range kinds {
		require.False(t, strings.HasPrefix(name, "$") && name != "$ret", name)
	}
	require.NotContains(t, kinds, "_")
}

// Every name that EvalNames lists is one that CompileEval resolves, and the ones it does
// not list are not: the listing and the compiler are one resolution.
func TestEvalNamesAreWhatCompileEvalResolves(t *testing.T) {
	f := newEvalFixture(t, evalNamesProg)

	mainFn := f.fn("main")
	scopes := map[string]compiler.EvalScope{
		"at the end of main":    f.atEpilogue("main"),
		"in main before x":      {Pkg: f.main, Fn: mainFn, IP: mainFn.DebugInfo().PrologueEnd},
		"in the prologue":       {Pkg: f.main, Fn: mainFn, IP: 0},
		"in a function, helper": {Pkg: f.main, Fn: f.fn("helper"), IP: f.fn("helper").DebugInfo().PrologueEnd},
		"without a frame":       {Pkg: f.main},
	}
	for where, sc := range scopes {
		sc.Pseudo = []string{"$ret", "$error"}
		names, err := compiler.EvalNames(sc)
		require.NoError(t, err, where)
		require.NotEmpty(t, names, where)

		listed := make(map[string]bool, len(names))
		for _, n := range names {
			listed[n.Name] = true
			_, err := compiler.CompileEval(sc, n.Name)
			switch n.Kind {
			case compiler.EvalNameFileImport, compiler.EvalNamePackageImport:
				// An import is not a value, but the compiler knows the name.
				require.ErrorContains(t, err, "is an import", "%s: %s", where, n.Name)
			default:
				require.NoError(t, err, "%s: %s (%v)", where, n.Name, n.Kind)
			}
		}

		// The names that the program has, and that EvalNames does not list, do not resolve.
		for _, name := range []string{"x", "f", "inner", "shadowed", "g", "helper", "a", "up", "str", "print", "nosuch"} {
			if listed[name] {
				continue
			}
			_, err := compiler.CompileEval(sc, name)
			require.ErrorContains(t, err, "not found", "%s: %s", where, name)
		}
	}

	// The scope has to be one that CompileEval would take.
	_, err := compiler.EvalNames(compiler.EvalScope{})
	require.Error(t, err)
	_, err = compiler.EvalNames(compiler.EvalScope{Pkg: f.main, Pseudo: []string{"ret"}})
	require.Error(t, err)
}

// Without a frame there are no variables and no imports of a file: only the package's
// own names, its imports of the package scope and the builtins.
func TestEvalNamesWithoutAFrame(t *testing.T) {
	f := newEvalFixture(t, evalNamesProg)

	kinds := evalNameKinds(t, compiler.EvalScope{Pkg: f.main})
	require.Equal(t, compiler.EvalNameGlobal, kinds["shadowed"])
	require.Equal(t, compiler.EvalNameGlobal, kinds["g"])
	require.Equal(t, compiler.EvalNameFunction, kinds["helper"])
	require.NotContains(t, kinds, "x")
	require.NotContains(t, kinds, "up")
	require.Equal(t, compiler.EvalNamePackageImport, kinds["str"])
	require.Equal(t, compiler.EvalNameBuiltin, kinds["print"])

	// The prologue of a function has not made its parameters yet.
	helper := f.fn("helper")
	require.NotContains(t, evalNameKinds(t, compiler.EvalScope{Pkg: f.main, Fn: helper, IP: 0}), "a")
	require.Equal(t, compiler.EvalNameParam,
		evalNameKinds(t, compiler.EvalScope{Pkg: f.main, Fn: helper, IP: helper.DebugInfo().PrologueEnd})["a"])
}
