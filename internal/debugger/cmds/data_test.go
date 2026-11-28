package cmds_test

import (
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/stretchr/testify/require"
)

// dataProgram has two globals, a closure that has two parameters, a local and a capture,
// and a second coroutine that is blocked in a native function that was given two
// arguments.
const dataProgram = `import "co"
import "dbg"

var counter = 5
var names = ["x", "y"]

func worker() {
	dbg.block("tag", 7)
}

func adder(n) {
	return func(x, y) {
		var total = x + y + n
		return total
	}
}

func main() {
	co.start(worker)
	var add3 = adder(3)
	var r = add3(1, 2)
	print(r)
}
`

// stoppedInClosure runs dataProgram to the return of the closure that adder makes: the
// stack is the closure, main and the program's own frame.
func stoppedInClosure(t *testing.T) (*debuggee, *cmds.Executor) {
	t.Helper()
	d := startDebuggee(t, dataProgram)
	ex, _ := d.stoppedAtEntry(t.Context())
	run[cmds.BreakpointAdded](t, ex, fmt.Sprintf("break %d", lineOf(t, dataProgram, "return total")))
	require.Equal(t, "breakpoint", run[cmds.Stop](t, ex, "continue").Reason)
	return d, ex
}

// names lists the names of variables.
func names(vars []cmds.Variable) []string {
	out := []string{}
	for _, v := range vars {
		out = append(out, v.Name)
	}
	return out
}

// Each of the commands that read a scope answers the variables of that scope of the
// selected frame, with the value and the type as the debuggee renders them. args are
// the parameters, which are in Locals with the locals.
func TestScopeCommands(t *testing.T) {
	_, ex := stoppedInClosure(t)
	x, y := cmds.Variable{Name: "x", Value: "1", Type: "Int"}, cmds.Variable{Name: "y", Value: "2", Type: "Int"}
	globals := []cmds.Variable{
		{Name: "counter", Value: "5", Type: "Int"},
		{Name: "names", Value: `list(2) ["x", "y"]`, Type: "list", HasChildren: true},
	}

	tests := []struct {
		command string
		scope   string
		want    []cmds.Variable
	}{
		{"locals", "Locals", []cmds.Variable{x, y, {Name: "total", Value: "6", Type: "Int"}}},
		{"args", "Arguments", []cmds.Variable{x, y}},
		{"captures", "Captures", []cmds.Variable{{Name: "n", Value: "3", Type: "Int"}}},
		{"globals", "Globals", globals},
		{"globals main", "Globals", globals},
		{"stack", "IL Stack", []cmds.Variable{
			{Name: "2 local total", Value: "6", Type: "local Int"},
			{Name: "1 arg y", Value: "2", Type: "arg Int"},
			{Name: "0 arg x", Value: "1", Type: "arg Int"},
		}},
	}
	for _, tt := range tests {
		got := run[cmds.VariableList](t, ex, tt.command)
		require.Equal(t, tt.scope, got.Scope, tt.command)
		require.Equal(t, tt.want, got.Variables, tt.command)
		require.Equal(t, len(tt.want), got.Total, tt.command)
		require.Equal(t, "<lambda>", got.Frame.Function, tt.command)
		require.True(t, got.Frame.Selected, tt.command)
	}

	regs := run[cmds.VariableList](t, ex, "regs")
	require.Equal(t, "Registers", regs.Scope)
	require.Equal(t, []string{"ip", "sp", "bp", "nArg", "argSlots", "nLocals", "tryDepth", "pendingDefers", "callDepth"}, names(regs.Variables))
	require.Equal(t, "2", regs.Variables[3].Value, "nArg: the closure was called with two arguments")
}

// The commands read the selected frame: the caller of the closure has no arguments and
// no captures, and does not show r yet, whose declaration is running. A native function
// that a coroutine is blocked in has its arguments only, and the commands that need a
// scope it does not have say so. The globals of another package are not available.
func TestScopeCommandsOfOtherFrames(t *testing.T) {
	_, ex := stoppedInClosure(t)

	run[cmds.SelectedFrame](t, ex, "up")
	locals := run[cmds.VariableList](t, ex, "locals")
	require.Equal(t, "main", locals.Frame.Function)
	require.Equal(t, []string{"add3"}, names(locals.Variables))
	require.Empty(t, run[cmds.VariableList](t, ex, "args").Variables)
	require.Empty(t, run[cmds.VariableList](t, ex, "captures").Variables)

	run[cmds.SelectedCoroutine](t, ex, "coroutine 2")
	run[cmds.SelectedFrame](t, ex, "frame 0")
	args := run[cmds.VariableList](t, ex, "args")
	require.Equal(t, "Arguments", args.Scope)
	require.True(t, args.Frame.Native)
	require.Equal(t, []cmds.Variable{
		{Name: "arg0", Value: `"tag"`, Type: "str"},
		{Name: "arg1", Value: "7", Type: "Int"},
	}, args.Variables)
	for _, line := range []string{"locals", "captures", "globals", "globals main", "stack", "regs"} {
		require.ErrorContains(t, fail(t, ex, line), "native function", line)
	}

	run[cmds.SelectedCoroutine](t, ex, "coroutine 1")
	err := fail(t, ex, "globals co")
	require.ErrorIs(t, err, cmds.ErrNotAvailableYet)
	require.ErrorContains(t, err, "main")
}

// argsProgram calls a function that has two parameters with four arguments, and has a
// local that hides the first parameter, and iterates a generator, which has a parameter.
const argsProgram = `func f(p, q) {
	var p = "shadow"
	var z = 1
	return z
}

func gen(a) {
	yield a
	yield a + 1
}

func main() {
	f(1, 2, 3, 4)
	for v in gen(7) {
		print(v)
	}
}
`

// args lists what the debuggee marks as a parameter or an extra argument in Locals: not
// the locals, and not a parameter that a local hides, which Locals does not list either.
// The body of a generator has its parameter as a capture, and it is one.
func TestArgsAreWhatTheDebuggeeMarks(t *testing.T) {
	d := startDebuggee(t, argsProgram)
	ex, _ := d.stoppedAtEntry(t.Context())
	run[cmds.BreakpointAdded](t, ex, "break *f+0")
	for _, text := range []string{"return z", "yield a + 1"} {
		run[cmds.BreakpointAdded](t, ex, fmt.Sprintf("break %d", lineOf(t, argsProgram, text)))
	}

	// At its first instruction a function has not set its frame up, and has no variables.
	// Then it has all its arguments, until the local that hides p is in scope.
	require.Equal(t, "instruction breakpoint", run[cmds.Stop](t, ex, "continue").Reason)
	require.Empty(t, run[cmds.VariableList](t, ex, "args").Variables)
	run[cmds.Stop](t, ex, "stepi")
	require.Equal(t, []string{"p", "q", "args[2]", "args[3]"}, names(run[cmds.VariableList](t, ex, "args").Variables))

	require.Equal(t, "breakpoint", run[cmds.Stop](t, ex, "continue").Reason)
	require.Equal(t, []string{"q", "args[2]", "args[3]", "p", "z"}, names(run[cmds.VariableList](t, ex, "locals").Variables))
	args := run[cmds.VariableList](t, ex, "args")
	require.Equal(t, "Arguments", args.Scope)
	require.Equal(t, []cmds.Variable{
		{Name: "q", Value: "2", Type: "Int"},
		{Name: "args[2]", Value: "3", Type: "Int"},
		{Name: "args[3]", Value: "4", Type: "Int"},
	}, args.Variables)
	require.Equal(t, 3, args.Total)

	require.Equal(t, "breakpoint", run[cmds.Stop](t, ex, "continue").Reason)
	gen := run[cmds.VariableList](t, ex, "args")
	require.Equal(t, "gen (iterator)", gen.Frame.Function)
	require.Equal(t, []cmds.Variable{{Name: "a", Value: "7", Type: "Int"}}, gen.Variables)
}
