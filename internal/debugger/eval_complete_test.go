package debugger_test

import (
	"context"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// The tests of completion stop a program the way those of evaluation do, and ask what a
// text can be completed with in the frame of the stop. A cursor in a text is written |.

// completeAt completes text, which has the cursor in it as a |, in the frame, and fails
// the test if the call fails.
func completeAt(t *testing.T, env *varsEnv, frame debugger.Frame, text string) debugger.Completions {
	t.Helper()
	got, err := completeAtErr(env, frame, text)
	require.NoError(t, err, text)
	return got
}

func completeAtErr(env *varsEnv, frame debugger.Frame, text string) (debugger.Completions, error) {
	cursor := strings.IndexByte(text, '|')
	text = strings.Replace(text, "|", "", 1)
	return env.e.Complete(context.Background(), frame.ID, text, cursor)
}

// completionNames returns the names of the completions.
func completionNames(c debugger.Completions) []string {
	names := make([]string, len(c.Items))
	for i, item := range c.Items {
		names[i] = item.Name
	}
	return names
}

// Which names are offered at a position, and what each replaces: the word that ends at the
// cursor, whatever is after it, and the frame's own names before the rest.
func TestCompleteNames(t *testing.T) {
	src := `
import "dbg"
import up "str"

var g = 1

func helper(a) {
	var inner = a
	if a > 0 {
		var deep = 2
		print(deep)
	}
	dbg.pause()
	dbg.tick()
}

func main() {
	helper(1)
}
`
	env := varsStart(t, src)
	top := env.top()

	// Every name, the innermost first: the local that is in scope (not the one of the block
	// that has ended) and the parameter, what the file imports, the globals and the
	// functions of the package, the imports of the package scope and the builtins.
	all := completeAt(t, env, top, "|")
	require.Equal(t, 0, all.Start)
	require.Equal(t, 0, all.Length)
	names := completionNames(all)
	require.Equal(t, []string{"inner", "a", "dbg", "up", "g", "helper", "main"}, names[:7])
	require.NotContains(t, names, "deep")
	require.Contains(t, names[7:], "str")
	require.Contains(t, names[7:], "print")
	for _, n := range names {
		require.False(t, strings.HasPrefix(n, "$"), n)
		require.NotContains(t, []string{"true", "nil", "and", "func"}, n, "a keyword is not a name")
	}
	kinds := make(map[string]debugger.CompletionKind)
	for _, item := range all.Items {
		kinds[item.Name] = item.Kind
	}
	require.Equal(t, debugger.CompletionParam, kinds["a"])
	require.Equal(t, debugger.CompletionLocal, kinds["inner"])
	require.Equal(t, debugger.CompletionPackage, kinds["dbg"])
	require.Equal(t, debugger.CompletionPackage, kinds["str"])
	require.Equal(t, debugger.CompletionGlobal, kinds["g"])
	require.Equal(t, debugger.CompletionFunction, kinds["helper"])
	require.Equal(t, debugger.CompletionFunction, kinds["print"])

	// The word before the cursor is the prefix, and what a completion replaces.
	for _, c := range []struct {
		text          string
		names         []string
		start, length int
	}{
		{"inn|", []string{"inner"}, 0, 3},
		{"inn|er", []string{"inner"}, 0, 3},
		{"1 + inn|", []string{"inner"}, 4, 3},
		{"hel|(1)", []string{"helper"}, 0, 3},
		{"up.to_up|", []string{"to_upper"}, 3, 5},
		{"deep|", []string{"deep_equal"}, 0, 4}, // The local of the block that has ended is not one.
		{"nosuch|", nil, 0, 6},
		{"12|", nil, 0, 2},
		{"x1|", nil, 0, 2},
		{"$|", nil, 0, 1},
	} {
		got := completeAt(t, env, top, c.text)
		require.Equal(t, c.start, got.Start, c.text)
		require.Equal(t, c.length, got.Length, c.text)
		if c.names == nil {
			require.Empty(t, got.Items, c.text)
		} else {
			require.Equal(t, c.names, completionNames(got), c.text)
		}
	}

	// A cursor that is not after a word is where the names are inserted.
	got := completeAt(t, env, top, "a + |")
	require.Equal(t, 4, got.Start)
	require.Equal(t, 0, got.Length)
	require.Equal(t, names, completionNames(got))

	// The frame is only the scope: a text that names a variable of another frame offers
	// nothing for it, and without a frame the names are those of the program.
	noFrame, err := env.e.Complete(context.Background(), 0, "inn", 3)
	require.NoError(t, err)
	require.Empty(t, noFrame.Items)
	noFrame, err = env.e.Complete(context.Background(), 0, "hel", 3)
	require.NoError(t, err)
	require.Equal(t, []string{"helper"}, completionNames(noFrame))
	env.finish()
}

// What follows a dot: the symbols of a package that a name is an import of, the keys of a
// map that a path names and that can be written after a dot, the fields of an error. A text
// that is not a path of names, and one that cannot be evaluated, has nothing.
func TestCompleteMembers(t *testing.T) {
	src := `
import "dbg"
import up "str"

func main() {
	var cfg = {name: "x", net: {host: "h", port: 80}}
	cfg["not ident"] = 2
	cfg["if"] = 2
	cfg[3] = 3
	var xs = [1, 2]
	var err = nil
	var loop = {}
	loop["a"] = loop
	try {
		throw "boom"
	} catch e {
		err = e
	}
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	top := env.top()
	members := func(text string) []string { return completionNames(completeAt(t, env, top, text)) }

	// A package: every name that it exports, and not the ones that the compiler makes up.
	dbgMembers := members("dbg.|")
	require.Subset(t, dbgMembers, []string{"block", "nap", "tick"})
	require.NotContains(t, dbgMembers, "$init")
	require.Equal(t, []string{"to_upper"}, members("up.to_up|"), "an import by its alias")
	require.Equal(t, []string{"to_upper"}, members("str.to_up|"), "and the package under its own name")

	// A symbol that is not a function is a value, with its type.
	got := completeAt(t, env, top, "time.HO|")
	require.Equal(t, []string{"HOUR"}, completionNames(got))
	require.Equal(t, debugger.CompletionValue, got.Items[0].Kind)
	require.Equal(t, "time.Duration", got.Items[0].Detail)
	require.Equal(t, debugger.CompletionFunction, completeAt(t, env, top, "time.no|").Items[0].Kind)

	// A map: the keys that are names, by name, with the type of the value.
	got = completeAt(t, env, top, "cfg.|")
	require.Equal(t, []string{"name", "net"}, completionNames(got), "not a keyword, not a key that is not a name")
	require.Equal(t, 4, got.Start)
	require.Equal(t, 0, got.Length)
	require.Equal(t, debugger.CompletionMember, got.Items[0].Kind)
	require.Equal(t, "Str", got.Items[0].Detail)
	require.Equal(t, "Map", got.Items[1].Detail)
	require.Equal(t, []string{"host", "port"}, members("cfg.net.|"))
	require.Equal(t, []string{"port"}, members("cfg.net.p|"))
	require.Equal(t, []string{"net"}, members("cfg. ne|"))
	require.Equal(t, []string{"name", "net"}, members("1 + cfg.n|"))

	// A path that is longer than any that is typed is not evaluated.
	require.Equal(t, []string{"a"}, members("loop"+strings.Repeat(".a", 300)+".|"))
	require.Empty(t, members("loop"+strings.Repeat(".a", 600)+".|"))

	// An error has the fields message and data.
	require.Equal(t, []string{"data", "message"}, members("err.|"))
	require.Equal(t, []string{"message"}, members("err.m|"))
	require.Empty(t, members("err.x|"))

	// What has no members, and what is not a path, offers nothing, and is not an error.
	for _, text := range []string{
		"xs.|", "xs[0].|", "cfg.name.|", "cfg.net.port.|", "cfg.nosuch.|", "nosuch.|", "nil.|", "f(cfg).|",
		`"s".|`, "1.|", "1.5|", ".|", "cfg..|", "cfg.net.1.|", "$ret.|", "?.|",
	} {
		require.Empty(t, members(text), text)
	}

	// Completing evaluates a path, and a path is only read: the variables are as they were.
	require.Equal(t, `map(2) {host: "h", port: 80}`, evalShow(t, env, top, "cfg.net"))
	env.finish()
}

// A pseudo-variable is offered while there is one, by its name with the $, and the text
// that names it is a path like any other.
func TestCompletePseudoVariables(t *testing.T) {
	src := `
import "dbg"

func add(a, b) {
	dbg.pause()
	return a + b
}

func main() {
	var n = add(1, 2)
	dbg.tick()
}
`
	env := varsStart(t, src)
	co := env.co
	require.Empty(t, completionNames(completeAt(t, env, env.top(), "$|")), "none yet")

	require.NoError(t, env.e.StepOut(co, debugger.GranularityStatement))
	env.waitStopped()
	top := env.top()
	require.Equal(t, "main", top.Name)

	got := completeAt(t, env, top, "$r|")
	require.Equal(t, []string{"$ret"}, completionNames(got))
	require.Equal(t, debugger.CompletionPseudo, got.Items[0].Kind)
	require.Equal(t, 0, got.Start)
	require.Equal(t, 2, got.Length)
	require.Equal(t, "$ret", completionNames(completeAt(t, env, top, "|"))[0], "the first of the names")
	require.Empty(t, completionNames(completeAt(t, env, top, "$ret.|")), "a list has no members")
	env.finish()
}

// A map that has more keys than MaxCompletions has the first of them, and the limit is
// on what matches.
func TestCompleteIsBounded(t *testing.T) {
	src := `
import "dbg"

func main() {
	var big = {}
	for i in range(1500) {
		big[f"k{i}"] = i
	}
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	top := env.top()

	all := completeAt(t, env, top, "big.|")
	require.Len(t, all.Items, debugger.MaxCompletions)
	names := completionNames(all)
	require.Equal(t, []string{"k0", "k1", "k10", "k100"}, names[:4])
	require.NotContains(t, names, "k1000", "the first thousand keys")
	require.Len(t, completeAt(t, env, top, "big.k14|").Items, 111)
	env.finish()
}

// The failures of the call are those of the evaluations: a program that is not stopped, a
// frame that is not one, a context that is done, and a cursor that is not in the text.
func TestCompleteFailures(t *testing.T) {
	src := `
import "dbg"

func main() {
	var x = 1
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	top := env.top()

	_, err := env.e.Complete(context.Background(), top.ID, "x", 2)
	require.Error(t, err)
	_, err = env.e.Complete(context.Background(), top.ID, "x", -1)
	require.Error(t, err)
	_, err = env.e.Complete(context.Background(), debugger.FrameID(99999), "x", 1)
	require.ErrorIs(t, err, debugger.ErrInvalidHandle)

	// The evaluation of a path ends with the context of the call.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = env.e.Complete(ctx, top.ID, "x.", 2)
	require.ErrorIs(t, err, context.Canceled)

	env.finish()
	_, err = env.e.Complete(context.Background(), 0, "x", 1)
	require.ErrorIs(t, err, debugger.ErrNotStopped, "the program has exited")
}

// The variables of an imported package are offered with its functions, by name.
func TestCompletePackageVariables(t *testing.T) {
	env := varsStartFiles(t, map[string]string{
		dbgtest.MainFile: `
import "dbg"
import "//conf"

func main() {
	dbg.pause()
	print(conf.limit)
}
`,
		"conf/conf.b3": `
var limit = 10
var _ = 1

func lift() {
	limit += 1
}
`,
	})
	got := completeAt(t, env, env.top(), "conf.|")
	require.Equal(t, []string{"lift", "limit"}, completionNames(got))
	require.Equal(t, debugger.CompletionFunction, got.Items[0].Kind)
	require.Equal(t, debugger.CompletionGlobal, got.Items[1].Kind)
	require.Equal(t, "global variable", got.Items[1].Detail)
}
