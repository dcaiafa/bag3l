package cmds_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/stretchr/testify/require"
)

// stoppedInAdd runs the program to its first call of add, which has the stack add,
// twice, main and the program's own frame, and a second coroutine that is blocked.
func stoppedInAdd(t *testing.T) (*debuggee, *cmds.Executor) {
	t.Helper()
	d := startDebuggee(t, program)
	ex, _ := d.stoppedAtEntry(t.Context())
	run[cmds.BreakpointAdded](t, ex, "break add")
	require.Equal(t, "function breakpoint", run[cmds.Stop](t, ex, "continue").Reason)
	return d, ex
}

// functions lists the names of the functions of the frames.
func functions(frames []cmds.Frame) []string {
	var names []string
	for _, f := range frames {
		names = append(names, f.Function)
	}
	return names
}

// backtrace shows the stack of the selected coroutine, innermost frame first, with the
// selected frame marked, and the innermost frames only if it has a count. With -a it
// shows the stacks of all the coroutines: the other has the native function it is
// blocked in on top.
func TestBacktrace(t *testing.T) {
	_, ex := stoppedInAdd(t)

	bt := run[cmds.Backtrace](t, ex, "bt")
	require.False(t, bt.All)
	require.Len(t, bt.Stacks, 1)
	stack := bt.Stacks[0]
	require.Equal(t, 1, stack.Coroutine)
	require.Equal(t, "main", stack.Name)
	require.Equal(t, []string{"add", "twice", "main", "<program>"}, functions(stack.Frames))
	require.Equal(t, 4, stack.Total)
	require.Equal(t, []int{lineOf(t, program, "var sum = a + b"), lineOf(t, program, "var y = add(x, x)"),
		lineOf(t, program, "var n = twice(base)"), 0},
		[]int{stack.Frames[0].Line, stack.Frames[1].Line, stack.Frames[2].Line, stack.Frames[3].Line})
	require.Equal(t, []bool{true, false, false, false},
		[]bool{stack.Frames[0].Selected, stack.Frames[1].Selected, stack.Frames[2].Selected, stack.Frames[3].Selected})

	limited := run[cmds.Backtrace](t, ex, "backtrace 2").Stacks[0]
	require.Equal(t, []string{"add", "twice"}, functions(limited.Frames))
	require.Equal(t, 4, limited.Total, "the stack has more")

	all := run[cmds.Backtrace](t, ex, "bt -a")
	require.True(t, all.All)
	require.Len(t, all.Stacks, 2)
	require.Equal(t, stack, all.Stacks[0])
	worker := all.Stacks[1]
	require.Equal(t, 2, worker.Coroutine)
	require.Equal(t, "co 2: worker", worker.Name)
	require.Equal(t, []string{"dbg.block", "worker"}, functions(worker.Frames))
	require.True(t, worker.Frames[0].Native)
	require.Equal(t, lineOf(t, program, "dbg.block()"), worker.Frames[1].Line)
	for _, f := range worker.Frames {
		require.False(t, f.Selected, "it is another coroutine's stack")
	}
	require.Len(t, run[cmds.Backtrace](t, ex, "bt -a 1").Stacks[1].Frames, 1)
}

// frame shows the selected frame, or selects one; up and down move towards the caller
// and the callee, and stop at the last frame there is, which is an error when the
// selection is there already. The selected frame is the current line of the commands
// that take a line, until a view is set, and until the selection changes again.
func TestFrameUpAndDown(t *testing.T) {
	_, ex := stoppedInAdd(t)
	selected := func(command string) cmds.Frame {
		t.Helper()
		got := run[cmds.SelectedFrame](t, ex, command)
		require.Equal(t, 4, got.Total, command)
		require.True(t, got.Frame.Selected, command)
		return got.Frame
	}

	require.Equal(t, "add", selected("frame").Function)
	require.Equal(t, "main", selected("f 2").Function)
	require.Equal(t, 2, selected("frame").Index, "it stays selected")
	require.Equal(t, "<program>", selected("up").Function)
	require.ErrorContains(t, fail(t, ex, "up"), "outermost")
	require.Equal(t, 0, selected("down 10").Index, "down goes as far as there is")
	require.ErrorContains(t, fail(t, ex, "down"), "innermost")
	require.ErrorIs(t, fail(t, ex, "frame 9"), client.ErrNoSuchFrame)
	require.Equal(t, 0, selected("frame").Index, "a refusal changes nothing")

	// Lines are those of the selected frame...
	selected("frame 1")
	require.Equal(t, 10, run[cmds.BreakpointAdded](t, ex, "break").Breakpoint.Target.Line)
	require.Equal(t, 11, run[cmds.BreakpointAdded](t, ex, "break +1").Breakpoint.Target.Line)

	// ...unless the list command has set what is looked at, which a new selection ends.
	ex.SetView(cmds.View{File: "main.b3", Line: 5})
	require.Equal(t, 6, run[cmds.BreakpointAdded](t, ex, "break +1").Breakpoint.Target.Line)
	require.Equal(t, 7, run[cmds.BreakpointAdded](t, ex, "break 7").Breakpoint.Target.Line)
	selected("down")
	require.Equal(t, 5, run[cmds.BreakpointAdded](t, ex, "break").Breakpoint.Target.Line)
}

// coroutines lists them with their state, where they are and which one is selected;
// coroutine shows the selected one, or selects another, whose stack the commands that
// need a frame then show.
func TestCoroutines(t *testing.T) {
	_, ex := stoppedInAdd(t)
	blockLine := lineOf(t, program, "dbg.block()")

	list := run[cmds.CoroutineList](t, ex, "coroutines").Coroutines
	require.Len(t, list, 2)
	require.Equal(t, "main", list[0].Name)
	require.Equal(t, "running", list[0].State)
	require.Equal(t, "add", list[0].Function)
	require.Equal(t, lineOf(t, program, "var sum = a + b"), list[0].Line)
	require.True(t, list[0].Selected)
	require.Equal(t, "co 2: worker", list[1].Name)
	require.Equal(t, "blocked", list[1].State)
	require.Equal(t, "dbg.block", list[1].BlockedIn)
	require.Equal(t, "worker", list[1].Entry)
	require.Equal(t, "worker", list[1].Function, "where it called the native function from")
	require.Equal(t, blockLine, list[1].Line)
	require.False(t, list[1].Selected)

	shown := run[cmds.SelectedCoroutine](t, ex, "co")
	require.Equal(t, list[0], shown.Coroutine)
	require.Equal(t, "add", shown.Frame.Function)

	shown = run[cmds.SelectedCoroutine](t, ex, "coroutine 2")
	require.True(t, shown.Coroutine.Selected)
	require.Equal(t, 2, shown.Coroutine.ID)
	require.Equal(t, "worker", shown.Frame.Function, "the native frame on top is skipped")
	stack := run[cmds.Backtrace](t, ex, "bt").Stacks[0]
	require.Equal(t, 2, stack.Coroutine)
	require.Equal(t, []string{"dbg.block", "worker"}, functions(stack.Frames))
	require.True(t, stack.Frames[1].Selected)
	require.Equal(t, 1, run[cmds.Stop](t, ex, "pause").Coroutine, "the stop is for the coroutine that stopped")

	require.ErrorIs(t, fail(t, ex, "coroutine 9"), client.ErrNoSuchCoroutine)
	require.Equal(t, 2, run[cmds.SelectedCoroutine](t, ex, "coroutine").Coroutine.ID, "a refusal changes nothing")
	require.Equal(t, "add", run[cmds.SelectedCoroutine](t, ex, "coroutine 1").Frame.Function)
}
