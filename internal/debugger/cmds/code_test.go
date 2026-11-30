package cmds_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/stretchr/testify/require"
)

// numbers lists the numbers of the lines of a listing.
func numbers(l cmds.SourceListing) []int {
	out := []int{}
	for _, line := range l.Lines {
		out = append(out, line.Number)
	}
	return out
}

// span is the numbers from first to last.
func span(first, last int) []int {
	out := []int{}
	for n := first; n <= last; n++ {
		out = append(out, n)
	}
	return out
}

// list shows ten lines around a location, with the text of the debuggee, the line that
// the selected frame is at, and the breakpoints. Without a location it continues after
// the last listing, and the first after a stop is about the current line. What is shown
// is what the user looks at, so that relative locations follow it: list +10 and list -10
// are the next and the previous page.
func TestListContinuesWhereItLeftOff(t *testing.T) {
	d := startDebuggee(t, program)
	ex, _ := d.stoppedAtEntry(t.Context())
	current := lineOf(t, program, "var base = 10")
	twoStatements := lineOf(t, program, "var p = 1; var q = 2")
	run[cmds.BreakpointAdded](t, ex, fmt.Sprintf("break %d", twoStatements))

	// The first list is about the current line, which it marks, and has the breakpoint.
	first := run[cmds.SourceListing](t, ex, "list")
	require.Equal(t, "main.b3", first.File)
	require.Equal(t, span(current-5, current+4), numbers(first))
	require.Equal(t, 24, first.Total)
	require.Equal(t, "\tvar base = 10", first.Lines[5].Text)
	for _, line := range first.Lines {
		require.Equal(t, line.Number == current, line.Current, "line %d", line.Number)
		if line.Number == twoStatements {
			require.Equal(t, []int{1}, line.Breakpoints)
		} else {
			require.Empty(t, line.Breakpoints, "line %d", line.Number)
		}
	}

	// A location is what the page is about, the sixth of its lines, and is the view. The
	// next list continues after the page, and the view moves with it. When the file ends
	// there is nothing to list.
	require.Equal(t, span(5, 14), numbers(run[cmds.SourceListing](t, ex, "list 10")))
	view, err := ex.Current()
	require.NoError(t, err)
	require.Equal(t, cmds.View{File: "main.b3", Line: 10}, view)
	require.Equal(t, span(15, 24), numbers(run[cmds.SourceListing](t, ex, "l")))
	require.ErrorContains(t, fail(t, ex, "list"), "24 lines")

	// The relative locations follow the view: -10 and +10 are the pages before and after.
	require.Equal(t, span(5, 14), numbers(run[cmds.SourceListing](t, ex, "list -10")))
	require.Equal(t, span(15, 24), numbers(run[cmds.SourceListing](t, ex, "list +10")))
	require.Equal(t, 20, run[cmds.BreakpointAdded](t, ex, "break").Breakpoint.Target.Line, "break is at the line of the view")

	// A page can be short, a function is about its declaration, and a file is found by a
	// name that stands for it.
	require.Equal(t, span(17, 24), numbers(run[cmds.SourceListing](t, ex, "list 22")))
	declared := lineOf(t, program, "func twice")
	require.Equal(t, span(declared-5, declared+4), numbers(run[cmds.SourceListing](t, ex, "list twice")))
	require.Equal(t, span(1, 10), numbers(run[cmds.SourceListing](t, ex, "list ./main.b3:3")))
	require.ErrorContains(t, fail(t, ex, "list nothere.b3:3"), "not a file of the program")
	require.ErrorContains(t, fail(t, ex, "list 500"), "24 lines")

	// What the program does puts the view back on the current line: this list does not
	// continue the one before.
	run[cmds.SourceListing](t, ex, "list 10")
	run[cmds.Stop](t, ex, "next 2")
	require.Equal(t, span(16, 24), numbers(run[cmds.SourceListing](t, ex, "list")))
}

// disassemble lists the instructions of the function of the selected frame, or of the one
// that a location names or is in. It marks the instruction that the selected frame is at,
// and the instructions that have a breakpoint, which are not the same when the program
// has moved on.
func TestDisassemble(t *testing.T) {
	_, ex := stoppedInAdd(t)
	marked := func(d cmds.Disassembly) (current, breakpoints []int) {
		for i, in := range d.Instructions {
			if in.Current {
				current = append(current, i)
			}
			if len(in.Breakpoints) > 0 {
				breakpoints = append(breakpoints, i)
			}
		}
		return current, breakpoints
	}

	// The program stopped at the function breakpoint on the first statement of add.
	add := run[cmds.Disassembly](t, ex, "disassemble")
	require.Equal(t, "main.add", add.Function)
	require.Equal(t, "main.b3", add.File)
	require.Equal(t, lineOf(t, program, "func add"), add.Line)
	require.Len(t, add.Instructions, add.Total)
	current, breakpoints := marked(add)
	require.Len(t, current, 1)
	require.Equal(t, breakpoints, current)
	at := add.Instructions[current[0]]
	require.Equal(t, []int{1}, at.Breakpoints)
	require.Equal(t, lineOf(t, program, "var sum = a + b"), at.Line)
	require.Equal(t, run[cmds.SelectedFrame](t, ex, "frame").Frame.Address, at.Address)
	require.Equal(t, add.Address, add.Instructions[0].Address)

	// A step moves the current instruction on, and the breakpoint stays.
	run[cmds.Stop](t, ex, "next")
	after := run[cmds.Disassembly](t, ex, "dis")
	moved, still := marked(after)
	require.Len(t, moved, 1)
	require.Greater(t, moved[0], current[0])
	require.Equal(t, breakpoints, still)

	// Any other function, by name, by a line that it has and by an address that it has,
	// whether or not the program is in it, and the breakpoints that it has marked.
	run[cmds.BreakpointAdded](t, ex, "break *twice+2")
	twice := run[cmds.Disassembly](t, ex, "disassemble twice")
	require.Equal(t, "main.twice", twice.Function)
	moved, still = marked(twice)
	require.Empty(t, moved)
	require.Equal(t, []int{2}, still)
	require.Equal(t, []int{2}, twice.Instructions[2].Breakpoints)
	require.Equal(t, twice, run[cmds.Disassembly](t, ex, fmt.Sprintf("dis %d", lineOf(t, program, "var y = add(x, x)"))))
	require.Equal(t, twice, run[cmds.Disassembly](t, ex, "dis *"+twice.Instructions[4].Address))
	require.ErrorContains(t, fail(t, ex, "disassemble nothere"), "no function")

	// list takes an address as well: it is about the line of the statement that has the
	// instruction.
	line := 0
	for _, in := range twice.Instructions[:3] {
		if in.Line > 0 {
			line = in.Line
		}
	}
	require.Positive(t, line)
	require.Equal(t, span(line-5, line+4), numbers(run[cmds.SourceListing](t, ex, "list *twice+2")))
}

// info sources lists the files, info functions the functions whose qualified name
// matches the regular expression, and info packages the packages with their imports and
// globals, with where they are declared.
func TestInfo(t *testing.T) {
	d := startDebuggee(t, dataProgram)
	ex, _ := d.stoppedAtEntry(t.Context())

	sources := run[cmds.SourceList](t, ex, "info sources").Sources
	require.Len(t, sources, 1)
	require.Equal(t, "main.b3", sources[0].Path)
	require.Len(t, sources[0].Checksum, 64)

	functions := func(line string) []string {
		var out []string
		for _, f := range run[cmds.FunctionList](t, ex, line).Functions {
			out = append(out, f.Name)
		}
		return out
	}
	require.Equal(t, []string{"main.worker", "main.adder", "main.$anon", "main.main", "main.$init", "main.$main"}, functions("info functions"))
	require.Equal(t, []string{"main.adder", "main.main"}, functions(`info func \.(adder|main)$`))
	require.Empty(t, functions("info functions ^str"))
	require.ErrorContains(t, fail(t, ex, "info functions ("), "invalid regular expression")

	adder := run[cmds.FunctionList](t, ex, "info functions adder").Functions[0]
	require.Equal(t, "func", adder.Kind)
	require.Equal(t, "main.b3", adder.File)
	require.Equal(t, lineOf(t, dataProgram, "func adder"), adder.Line)
	require.NotEmpty(t, adder.Address)
	require.Positive(t, adder.Instructions)

	packages := run[cmds.PackageList](t, ex, "info packages").Packages
	byName := make(map[string]cmds.PackageInfo)
	for _, p := range packages {
		byName[p.Name] = p
	}
	require.True(t, byName["co"].Builtin)
	require.Equal(t, "main", packages[len(packages)-1].Name, "the main package is the last")
	main := byName["main"]
	require.False(t, main.Builtin)
	require.Contains(t, main.Imports, cmds.ImportInfo{Name: "co", Package: "co"})
	require.Equal(t, []cmds.GlobalInfo{
		{Name: "counter", Position: cmds.Position{File: "main.b3", Line: lineOf(t, dataProgram, "var counter"), Column: 5}},
		{Name: "names", Position: cmds.Position{File: "main.b3", Line: lineOf(t, dataProgram, "var names"), Column: 5}},
	}, main.Globals)
}

// status describes the session in every state of the program: the run state and the
// reason of the stop, the selected coroutine and frame, the mode, and what the debuggee
// says of itself.
func TestStatus(t *testing.T) {
	t.Run("not started", func(t *testing.T) {
		d := startDebuggee(t, blocking)
		ex, _ := d.executor(t.Context(), nil)

		got := run[cmds.Status](t, ex, "status")
		require.Equal(t, "not started", got.State)
		require.Equal(t, "source", got.Mode)
		require.Nil(t, got.Stop)
		require.Nil(t, got.Selected)
		require.NotNil(t, got.Debuggee)
		require.Equal(t, "waiting", got.Debuggee.State)
		require.Equal(t, "main.b3", got.Debuggee.Program)
		require.Equal(t, 1, got.Debuggee.ProtocolVersion)
	})

	t.Run("stopped", func(t *testing.T) {
		d := startDebuggee(t, blocking)
		ex, _ := d.stoppedAtEntry(t.Context())

		got := run[cmds.Status](t, ex, "status")
		require.Equal(t, "stopped", got.State)
		require.Equal(t, "entry", got.Stop.Reason)
		require.Equal(t, 1, got.Stop.Coroutine)
		require.Equal(t, 1, got.Selected.Coroutine.ID)
		require.Equal(t, "main", got.Selected.Frame.Function)
		require.Equal(t, lineOf(t, blocking, "dbg.block()"), got.Selected.Frame.Line)
		require.Equal(t, "stopped", got.Debuggee.State)
		require.Equal(t, "entry", got.Debuggee.StopReason)
	})

	t.Run("running", func(t *testing.T) {
		d := startDebuggee(t, blocking)
		ex, _ := d.running(t.Context())

		got := run[cmds.Status](t, ex, "status")
		require.Equal(t, "running", got.State)
		require.Nil(t, got.Stop)
		require.Equal(t, "running", got.Debuggee.State)
	})

	t.Run("exited", func(t *testing.T) {
		d := startDebuggee(t, blocking)
		ex, _ := d.running(t.Context())
		run[cmds.Exited](t, ex, "kill")

		got := run[cmds.Status](t, ex, "status")
		require.Equal(t, "exited", got.State)
		require.Equal(t, &cmds.Exited{ExitCode: 1}, got.Exited)
	})

	// With no connection the debuggee cannot be asked, and the command still answers.
	t.Run("disconnected", func(t *testing.T) {
		d := startDebuggee(t, blocking)
		ex, s := d.running(t.Context())
		run[cmds.Detached](t, ex, "detach")
		require.Eventually(t, func() bool { return s.State().Kind == client.StateDisconnected }, waitTimeout, time.Millisecond)

		got := run[cmds.Status](t, ex, "status")
		require.Equal(t, "disconnected", got.State)
		require.NotEmpty(t, got.Error)
		require.Nil(t, got.Debuggee)
		require.NotEmpty(t, got.DebuggeeError)
	})
}

// The commands that read the stopped program fail while it runs, with the reason, and
// the ones that read what the program is made of do not: they work in any state.
func TestCodeAndDataCommandsWhileTheProgramRuns(t *testing.T) {
	d := startDebuggee(t, blocking)
	ex, _ := d.running(t.Context())

	for _, line := range []string{"locals", "args", "captures", "globals", "stack", "regs", "list", "list +1", "disassemble"} {
		err := fail(t, ex, line)
		require.ErrorIs(t, err, client.ErrNotStopped, line)
		require.ErrorContains(t, err, "running", line)
	}

	require.Equal(t, span(1, 6), numbers(run[cmds.SourceListing](t, ex, "list main.b3:3")))
	require.Equal(t, "main.main", run[cmds.Disassembly](t, ex, "disassemble main").Function)
	require.Len(t, run[cmds.SourceList](t, ex, "info sources").Sources, 1)
	require.NotEmpty(t, run[cmds.FunctionList](t, ex, "info functions").Functions)
	require.NotEmpty(t, run[cmds.PackageList](t, ex, "info packages").Packages)
	require.Equal(t, "running", run[cmds.Status](t, ex, "status").State)
}
