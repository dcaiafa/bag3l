package tui_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The tests of the fixes that followed the review of the shell (docs/debugger_notes/T7.1-review.md):
// one for each defect that the review confirmed, and for the decisions that changed what a pane
// sees. The number of a test is that of the finding.

// 1. The Command state shows the console, and Esc leaves the slot of the console as it was: the
// pane that has the focus is the one that is in front.
func TestFocusedPaneIsInFrontAfterTheCommandState(t *testing.T) {
	h := newStopped(t, tui.Config{}, 120, 40)
	h.Key("ctrl+w", "8") // Output, the tab behind Console.
	require.Equal(t, tui.PaneOutput, h.App.Focus())
	require.Equal(t, tui.PaneOutput, h.App.Front(tui.PaneConsole))

	h.Key(":")
	require.Equal(t, tui.PaneConsole, h.App.Front(tui.PaneConsole), "the Command state shows the console")
	h.Key("esc")
	require.Equal(t, tui.PaneOutput, h.App.Focus())
	require.Equal(t, tui.PaneOutput, h.App.Front(tui.PaneConsole), "and the focused pane is shown again")
}

// 2. A resize that groups the panes in other slots keeps the focus on a pane that is in front, and
// ends a zoom whose slot has not the focus.
func TestFocusAndZoomFollowAResizeThatRegroupsTabs(t *testing.T) {
	t.Run("the focused pane is in front", func(t *testing.T) {
		// Watch is a slot of its own at full size, and a tab of the Stack slot when the layout is stacked.
		h := newStopped(t, tui.Config{}, 120, 40)
		h.Key("ctrl+w", "3")
		require.Equal(t, tui.PaneWatch, h.App.Focus())
		h.Resize(85, 40)
		require.Equal(t, tui.PaneWatch, h.App.Focus())
		require.Equal(t, tui.PaneWatch, h.App.Front(tui.PaneWatch), "the tab that has the focus is in front")
		require.Contains(t, h.Frame(), "Watch", "and drawn")
	})

	t.Run("the zoom ends", func(t *testing.T) {
		h := newStopped(t, tui.Config{}, 85, 40)
		h.Key("ctrl+w", "3") // Stack, at this size.
		require.Equal(t, tui.PaneStack, h.App.Focus())
		h.Key("ctrl+w", "z", "tab") // The focus moves to Watch, in the same slot, and the zoom stays.
		require.Equal(t, tui.PaneWatch, h.App.Focus())
		_, zoomed := h.App.Zoomed()
		require.True(t, zoomed)

		h.Resize(120, 40) // Watch is a slot of its own now: the zoom of the Stack slot is not on the focus.
		require.Equal(t, tui.PaneWatch, h.App.Focus())
		_, zoomed = h.App.Zoomed()
		require.False(t, zoomed, "the focus is not in the zoomed slot")
		require.Contains(t, h.Frame(), "Source", "the other panes are drawn")
	})

	t.Run("the zoom stays on the focus", func(t *testing.T) {
		h := newStopped(t, tui.Config{}, 120, 40)
		h.Key("ctrl+w", "2", "ctrl+w", "z") // Variables is a slot of its own at both sizes.
		h.Resize(85, 40)
		pane, zoomed := h.App.Zoomed()
		require.True(t, zoomed)
		require.Equal(t, tui.PaneVariables, pane)
		require.Equal(t, tui.PaneVariables, h.App.Focus())
	})
}

// 3. The left of the status bar is cut to make room for the right, which has what the user has
// just typed or been told: the message of an error, which the debuggee writes, does not hide it.
func TestStatusBarKeepsItsRightWhenTheLeftIsLong(t *testing.T) {
	h := newStopped(t, tui.Config{}, 100, 30)
	h.Session.Stop(client.StopInfo{
		Reason: "exception", Description: "runtime error", Text: strings.Repeat("divide by zero ", 20),
		Exception: &client.ExceptionInfo{Filter: "runtime", Message: strings.Repeat("divide by zero ", 20)},
	})
	h.Settle()
	require.Contains(t, h.Status(), "STOPPED runtime error: divide by zero")
	require.Contains(t, h.Status(), "…", "the left is cut")

	h.Key("ctrl+w") // The keys typed so far are at the right.
	require.True(t, strings.HasSuffix(h.Status(), "^W"), h.Status())
	require.Contains(t, h.Status(), "STOPPED runtime error", "and the left has room for the run state")
	h.Key("x") // Not bound after Ctrl-w: a message, at the right.
	require.True(t, strings.HasSuffix(h.Status(), "no binding for ctrl+w x"), h.Status())
	require.Contains(t, h.Status(), "STOPPED runtime error", "and the left has room for the run state")

	// A message that is longer than the row is cut as well, and the left keeps its first cells.
	h = newStopped(t, tui.Config{}, 100, 30)
	h.Session.Fail("Next", errors.New(strings.Repeat("the debuggee does not want to. ", 10)))
	h.Key("n")
	require.True(t, strings.HasPrefix(h.Status(), "STOPPED step"), h.Status())
	require.True(t, strings.HasSuffix(h.Status(), "…"), h.Status())
	require.Contains(t, h.Status(), "the debuggee does not want to.")
}

// 4. The notifications that the session made while the program was busy come in one message, in the
// order that they were made, and the panes get each of them: fewer turns of the message loop than
// notifications, and none lost while the buffer of the subscription holds them.
func TestABurstOfNotificationsComesInFewerMessagesAndInOrder(t *testing.T) {
	sess := tuitest.NewSession()
	makeOutput, output := record(tui.PaneOutput)
	app, err := tui.NewApp(tui.Config{
		Session: sess, Executor: tuitest.NewExecutor(), Subscribe: sess.Subscribe,
		Panes: withTitlePanes(map[tui.PaneID]tui.PaneFactory{tui.PaneOutput: makeOutput}),
	})
	require.NoError(t, err)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	listen := app.Init() // The command that waits for the notifications.

	const total = 5000 // Fewer than the buffer of the subscription holds.
	for i := range total {
		sess.Emit(client.Output{Category: "stdout", Text: strconv.Itoa(i) + "\n"})
	}
	messages, delivered := 0, 0
	for delivered < total {
		msg := listen()
		batch, ok := msg.(tui.NotificationMsg)
		require.True(t, ok, "%T", msg)
		messages++
		delivered += len(batch.Notifications)
		_, listen = app.Update(msg)
	}
	require.Equal(t, total, delivered)
	require.Less(t, messages, total, "fewer messages than notifications")

	var got []string
	for _, m := range output.msgs {
		out, ok := m.(client.Output)
		if ok {
			got = append(got, out.Text)
		}
	}
	require.Len(t, got, total, "the pane got each notification")
	for i, text := range got {
		if text != strconv.Itoa(i)+"\n" {
			t.Fatalf("notification %d is %q: they are not in order", i, text)
		}
	}
}

// 6. The end of the application (Close, which the quit command does) ends its subscription to the
// session, and cancels the context of the requests that panes have made, Env.Call's among them.
func TestCloseEndsTheSubscriptionAndTheRequests(t *testing.T) {
	t.Run("close", func(t *testing.T) {
		// The Variables pane makes a request of each kind at a stop, and keeps the contexts.
		var asyncCtx, callCtx context.Context
		makeVariables, variables := record(tui.PaneVariables)
		variables.update = func(msg tea.Msg) tea.Cmd {
			_, ok := msg.(client.Stopped)
			if !ok {
				return nil
			}
			return tea.Batch(
				variables.env.Async(tui.PaneVariables, "async", func(ctx context.Context) (any, error) {
					asyncCtx = ctx
					return nil, nil
				}),
				variables.env.Call(tui.PaneVariables, "call", func(ctx context.Context) (any, error) {
					callCtx = ctx
					return nil, nil
				}),
			)
		}
		h := newStopped(t, tui.Config{Panes: map[tui.PaneID]tui.PaneFactory{tui.PaneVariables: makeVariables}}, 120, 40)
		require.NotNil(t, asyncCtx)
		require.NotNil(t, callCtx)
		require.NoError(t, asyncCtx.Err())
		require.NoError(t, callCtx.Err())
		require.Equal(t, 1, h.Session.Subscribes())
		require.Zero(t, h.Session.Unsubscribes())

		h.App.Close()
		require.Equal(t, 1, h.Session.Unsubscribes(), "the subscription ended")
		require.ErrorIs(t, asyncCtx.Err(), context.Canceled)
		require.ErrorIs(t, callCtx.Err(), context.Canceled, "Call is under the life of the application")
		h.App.Close()
		require.Equal(t, 1, h.Session.Unsubscribes(), "and it ends once")
	})

	t.Run("quit", func(t *testing.T) {
		h := newStopped(t, tui.Config{}, 120, 40)
		h.Executor.On("quit", cmds.Quit{Killed: true}, nil)
		h.Key("q", "y")
		require.True(t, h.Quit)
		require.Equal(t, 1, h.Session.Unsubscribes(), "the program that quit does not listen to the session")
	})
}

// 7. A stop moves the epoch once, at the StateChanged that tells it, and what a pane asks for at the
// SelectionChanged that publishes its stack, which is before the Stopped that says that it is
// all fetched, is answered.
func TestAStopMovesTheEpochOnce(t *testing.T) {
	makeVariables, variables := record(tui.PaneVariables)
	variables.update = func(msg tea.Msg) tea.Cmd {
		_, ok := msg.(client.SelectionChanged)
		if !ok {
			return nil
		}
		return variables.env.Async(tui.PaneVariables, "text", func(ctx context.Context) (any, error) {
			return variables.env.Session().SourceText(ctx, dap.Source{Path: "examples/wc.b3"})
		})
	}
	h := tuitest.New(t, tui.Config{Panes: withTitlePanes(map[tui.PaneID]tui.PaneFactory{tui.PaneVariables: makeVariables})}, 120, 40)
	h.Session.SetSource("examples/wc.b3", "var n = 0\n")
	h.Session.SetStack(stack()...)
	gate := h.Session.Gate("SourceText")
	h.AllowInFlight = true
	before := variables.env.Epoch()

	h.Session.Stop(client.StopInfo{Reason: "breakpoint", Breakpoints: []int{1}})
	h.Settle()
	require.Equal(t, before+1, variables.env.Epoch(), "the stop moved it once")
	require.EqualValues(t, 1, h.App.Outstanding(), "the request that was made at the selection is in flight")

	h.Release(gate)
	require.Zero(t, h.App.Outstanding())
	require.Zero(t, h.App.StaleDropped(), "and Stopped did not make its answer stale")
	require.Equal(t, 1, variables.count(tui.ResponseMsg{}), "the pane has the answer")
}

// 8. Another coroutine or frame selected starts a new epoch: the answer to a request about the
// selection before is dropped, and the pane never sees it.
func TestASelectionChangeMovesTheEpoch(t *testing.T) {
	makeVariables, variables := record(tui.PaneVariables)
	h := newStopped(t, tui.Config{Panes: map[tui.PaneID]tui.PaneFactory{tui.PaneVariables: makeVariables}}, 120, 40)
	h.Session.SetSource("examples/wc.b3", "var n = 0\n")
	gate := h.Session.Gate("SourceText")
	h.AllowInFlight = true

	// The pane asks about the frame that is selected, and the answer is on its way.
	h.Run(variables.env.Async(tui.PaneVariables, "scopes", func(ctx context.Context) (any, error) {
		return variables.env.Session().SourceText(ctx, dap.Source{Path: "examples/wc.b3"})
	}))
	require.EqualValues(t, 1, h.App.Outstanding())
	before := variables.env.Epoch()

	h.Key("K") // The frame above: another one is selected.
	require.Equal(t, 1, h.Session.Selection().Frame)
	require.Equal(t, before+1, variables.env.Epoch(), "the selection moved the epoch")

	h.Release(gate)
	require.Zero(t, h.App.Outstanding())
	require.EqualValues(t, 1, h.App.StaleDropped())
	require.Zero(t, variables.count(tui.ResponseMsg{}), "the answer was about the frame before")
}

// 13. The root counts the answers of the requests that Env made, and ignores a ResponseMsg that
// something else made: the count of what is outstanding never goes below zero.
func TestOnlyEnvMakesAnAnswerThatCounts(t *testing.T) {
	makeVariables, variables := record(tui.PaneVariables)
	h := newStopped(t, tui.Config{Panes: map[tui.PaneID]tui.PaneFactory{tui.PaneVariables: makeVariables}}, 120, 40)

	h.Send(tui.ResponseMsg{Pane: tui.PaneVariables, Tag: "made by the test"})
	require.Zero(t, h.App.Outstanding())
	require.Zero(t, h.App.StaleDropped())
	require.Zero(t, variables.count(tui.ResponseMsg{}), "nothing was asked, so there is nothing to deliver")
}

// 15. A step that a key made is the command that an empty line at the prompt repeats, as one that was
// typed is. Continue is not a stepping command.
func TestAnEmptyLineRepeatsTheStepOfAKey(t *testing.T) {
	h := newStopped(t, tui.Config{}, 120, 40)
	for _, name := range []string{"next", "step", "finish", "nexti", "stepi"} {
		h.Executor.On(name, cmds.Stop{Reason: "step"}, nil)
	}
	// repeated presses the key, which runs the program, stops it again, and runs an empty line at the
	// prompt: it returns the command that the executor ran for it.
	repeated := func(key string) string {
		h.Key(key)
		h.Session.SetStack(stack()...)
		h.Session.Stop(client.StopInfo{Reason: "step"})
		h.Settle()
		before := len(h.Executor.Executed())
		h.Key(":", "enter", "esc")
		ran := h.Executor.Executed()
		require.Len(t, ran, before+1, "the empty line ran a command after %s", key)
		return ran[before].Name
	}
	require.Equal(t, "next", repeated("n"))
	require.Equal(t, "step", repeated("s"))
	require.Equal(t, "finish", repeated("o"))
	require.Equal(t, "next", repeated("f10"))
	require.Equal(t, "step", repeated("f11"))
	require.Equal(t, "finish", repeated("o"))
	require.Equal(t, "finish", repeated("c"), "continue is not repeated: the step before it is")

	h.Key("m") // In IL mode a key steps by instruction.
	require.Equal(t, "nexti", repeated("n"))
	require.Equal(t, "stepi", repeated("s"))
}

// 9. A one-shot prompt tells the pane that asked for it how it ended: Enter calls Submit, and Esc,
// Ctrl-C and a click outside the console call Cancel; Change is called with the text after each key
// that changed it. A request while a prompt is open is refused and cancelled. The function keys do
// nothing in a prompt (spec 16.3 gives them their meaning in the Command state).
func TestPromptCallbacks(t *testing.T) {
	makeSource, source := record(tui.PaneSource)
	var events []string
	note := func(format string, args ...any) { events = append(events, fmt.Sprintf(format, args...)) }
	prompt := func(name string) tea.Cmd {
		return source.env.PromptWith(tui.PromptMsg{
			Label: "/", Initial: "x",
			Submit: func(text string) tea.Cmd { note("%s submit %s", name, text); return nil },
			Cancel: func() tea.Cmd { note("%s cancel", name); return nil },
			Change: func(text string) tea.Cmd { note("%s change %s", name, text); return nil },
		})
	}
	twice := false
	source.handle = func(a tui.Action) (bool, tea.Cmd) {
		if a.ID != tui.ActSearch {
			return false, nil
		}
		if twice {
			return true, tea.Batch(prompt("first"), prompt("second"))
		}
		return true, prompt("p")
	}
	h := newStopped(t, tui.Config{Panes: map[tui.PaneID]tui.PaneFactory{tui.PaneSource: makeSource}}, 120, 40)
	scr, err := tui.Arrange(tui.LayoutDefault, 120, 40)
	require.NoError(t, err)
	i, ok := scr.SlotOf(tui.PaneVariables)
	require.True(t, ok)
	away := scr.Slots()[i].Content() // Outside the console.

	// Enter submits, after the changes that the keys made; the text that it starts with is not one.
	h.Key("/")
	h.Type("ab")
	h.Key("backspace", "enter")
	require.Equal(t, []string{"p change xa", "p change xab", "p change xa", "p submit xa"}, events)
	require.Equal(t, tui.InputNormal, h.App.Input())

	// Esc, Ctrl-C and a click away cancel, and nothing is submitted.
	events = nil
	h.Key("/")
	h.Type("c")
	h.Key("esc")
	h.Key("/", "ctrl+c")
	h.Key("/")
	h.Click(away.X+1, away.Y+1) // The focus is on Variables now.
	require.Equal(t, []string{"p change xc", "p cancel", "p cancel", "p cancel"}, events)
	require.Equal(t, tui.InputNormal, h.App.Input())
	h.Key("ctrl+w", "1")

	// A function key does nothing while the prompt is open.
	events = nil
	h.Key("/", "f10", "f5")
	require.Equal(t, tui.InputPrompt, h.App.Input())
	require.Empty(t, h.Session.Calls(), "no step, no continue")
	require.Empty(t, events)
	h.Key("esc")

	// A second prompt while one is open is refused, and its pane is told.
	events = nil
	twice = true
	h.Key("/")
	require.Equal(t, []string{"second cancel"}, events)
	require.Contains(t, h.Status(), "a prompt is open already")
	h.Key("enter")
	require.Equal(t, []string{"second cancel", "first submit x"}, events)
}

// lineConsole is a Console pane that takes the keys of the console line: it keeps what it was asked,
// and answers as the test says.
type lineConsole struct {
	*recorder
	got  []tui.Action
	line []tui.LineState
	do   func(a tui.Action, line tui.LineState) (*tui.LineEdit, tea.Cmd)
}

func (c *lineConsole) HandleLine(a tui.Action, line tui.LineState) (*tui.LineEdit, tea.Cmd) {
	c.got = append(c.got, a)
	c.line = append(c.line, line)
	return c.do(a, line)
}

// 9. The Console pane takes Up, Down, Ctrl-r and Tab of the console line, in the Command state, if it
// implements LineHandler: it is given the line, and answers with the line that it wants, at once or
// from a command; and none of them is offered in any other state.
func TestConsoleLineHooks(t *testing.T) {
	console := &lineConsole{recorder: &recorder{id: tui.PaneConsole}}
	makeConsole := func(env *tui.Env) tui.Pane { console.env = env; return console }
	console.do = func(a tui.Action, line tui.LineState) (*tui.LineEdit, tea.Cmd) {
		switch a.ID {
		case tui.ActLineHistoryPrev:
			return &tui.LineEdit{Text: "print n", Cursor: 5}, nil
		case tui.ActLineComplete:
			// A completion that took time: the line is edited when its command ends, if it is still
			// the line that the completion was for.
			return nil, console.env.EditLine(line.Text, line.Text+"é", len(line.Text+"é"))
		}
		return nil, nil
	}
	makeSource, source := record(tui.PaneSource)
	source.handle = func(a tui.Action) (bool, tea.Cmd) {
		if a.ID != tui.ActSearch {
			return false, nil
		}
		return true, source.env.Prompt("/", "", nil)
	}
	h := newStopped(t, tui.Config{Panes: map[tui.PaneID]tui.PaneFactory{tui.PaneConsole: makeConsole, tui.PaneSource: makeSource}}, 120, 40)

	// Not in the Normal state: Tab moves the focus, as it did.
	h.Key("tab", "up", "ctrl+r")
	require.Empty(t, console.got)
	h.Key("ctrl+w", "1")

	h.Key(":")
	h.Type("pr")
	h.Key("up")
	require.Equal(t, []tui.Action{{ID: tui.ActLineHistoryPrev, Keys: "up"}}, console.got)
	require.Equal(t, []tui.LineState{{Text: "pr", Cursor: 2}}, console.line)
	require.Contains(t, h.Frame(), "(b3db) print n")
	x, y, _ := h.Cursor()
	line := h.Line(y)
	require.Equal(t, utf8.RuneCountInString(line[:strings.Index(line, "print n")])+5, x, "the cursor is where the edit put it")

	h.Key("tab") // The line is "print n", and the edit comes from a command: "é" is added at the end.
	require.Contains(t, h.Frame(), "(b3db) print né")
	h.Key("down", "ctrl+r")
	require.Equal(t, []tui.ActionID{tui.ActLineHistoryPrev, tui.ActLineComplete, tui.ActLineHistoryNext, tui.ActLineHistorySearch},
		[]tui.ActionID{console.got[0].ID, console.got[1].ID, console.got[2].ID, console.got[3].ID})
	require.Equal(t, tui.LineState{Text: "print né", Cursor: len("print né")}, console.line[2], "the cursor counts bytes")

	// An edit made for a line that the user has typed on since is dropped.
	stale := console.env.EditLine("print", "dropped", 7)
	h.Run(stale)
	require.NotContains(t, h.Frame(), "dropped")

	// Nor in a one-shot prompt.
	h.Key("esc")
	count := len(console.got)
	h.Key("/")
	require.Equal(t, tui.InputPrompt, h.App.Input())
	h.Key("up", "down", "ctrl+r", "tab")
	require.Len(t, console.got, count)
}

// 10. A pane is told when it becomes visible and when it becomes hidden (AreaMsg), and is told its
// size, after SetSize, while it is visible: a tab that comes to the front, a layout that has the pane
// or leaves it out, the Command state that puts the console in front of Output, the zoom, a
// terminal that is too small. A pane that is hidden all along is not told anything.
func TestPanesAreToldWhenTheyAreVisible(t *testing.T) {
	ids := []tui.PaneID{tui.PaneStack, tui.PaneCoroutines, tui.PaneDisassembly, tui.PaneOutput, tui.PaneConsole}
	panes := make(map[tui.PaneID]tui.PaneFactory)
	recs := make(map[tui.PaneID]*recorder)
	for _, id := range ids {
		panes[id], recs[id] = record(id)
	}
	h := newStopped(t, tui.Config{Panes: panes}, 120, 40)

	// told returns the AreaMsgs that the pane got since the last time, and forgets them.
	told := func(id tui.PaneID) []tui.AreaMsg {
		var list []tui.AreaMsg
		for _, m := range recs[id].msgs {
			a, ok := m.(tui.AreaMsg)
			if ok {
				list = append(list, a)
			}
		}
		recs[id].msgs = nil
		return list
	}
	// shown is what a pane that is told it is visible has: the size that SetSize gave it last.
	shown := func(id tui.PaneID) []tui.AreaMsg {
		return []tui.AreaMsg{{Visible: true, W: recs[id].w, H: recs[id].h}}
	}
	hidden := func(id tui.PaneID) []tui.AreaMsg {
		return []tui.AreaMsg{{Visible: false, W: recs[id].w, H: recs[id].h}}
	}

	// At the start the panes in front of their slots are visible, and have their size. The tabs
	// behind, and the pane that the layout leaves out, were hidden all along: they are not told.
	require.Equal(t, shown(tui.PaneStack), told(tui.PaneStack))
	require.Equal(t, shown(tui.PaneConsole), told(tui.PaneConsole))
	require.Positive(t, recs[tui.PaneStack].w)
	require.Positive(t, recs[tui.PaneStack].h)
	require.Empty(t, told(tui.PaneCoroutines))
	require.Empty(t, told(tui.PaneOutput))
	require.Empty(t, told(tui.PaneDisassembly))

	// A tab that comes to the front: the one that was in front is hidden, and has the size still.
	h.Key("ctrl+w", "5")
	require.Equal(t, hidden(tui.PaneStack), told(tui.PaneStack))
	require.Equal(t, shown(tui.PaneCoroutines), told(tui.PaneCoroutines))

	// A layout that has the pane (IL mode), and one that leaves it out. The slot of the tabs changes
	// size with the layout, and the tab that is in front is told.
	h.Key("m")
	require.Equal(t, shown(tui.PaneDisassembly), told(tui.PaneDisassembly))
	require.Equal(t, shown(tui.PaneCoroutines), told(tui.PaneCoroutines))
	require.Empty(t, told(tui.PaneStack), "a tab that is behind is not told of a size")
	h.Key("m")
	require.Equal(t, hidden(tui.PaneDisassembly), told(tui.PaneDisassembly))
	told(tui.PaneCoroutines)

	// The Command state puts the console in front of Output, and Esc takes it away.
	h.Key("ctrl+w", "8")
	require.Equal(t, shown(tui.PaneOutput), told(tui.PaneOutput))
	require.Equal(t, hidden(tui.PaneConsole), told(tui.PaneConsole))
	h.Key(":")
	require.Equal(t, hidden(tui.PaneOutput), told(tui.PaneOutput))
	require.Equal(t, shown(tui.PaneConsole), told(tui.PaneConsole))
	h.Key("esc")
	require.Equal(t, shown(tui.PaneOutput), told(tui.PaneOutput))
	require.Equal(t, hidden(tui.PaneConsole), told(tui.PaneConsole))

	// The zoom shows one slot: Output has all of it, and the others are hidden.
	h.Key("ctrl+w", "z")
	require.Equal(t, shown(tui.PaneOutput), told(tui.PaneOutput))
	require.Equal(t, hidden(tui.PaneCoroutines), told(tui.PaneCoroutines))
	h.Key("ctrl+w", "z")
	require.Equal(t, shown(tui.PaneOutput), told(tui.PaneOutput))
	require.Equal(t, shown(tui.PaneCoroutines), told(tui.PaneCoroutines))

	// A terminal that is too small for the panes shows none of them.
	h.Resize(29, 7)
	require.Equal(t, hidden(tui.PaneOutput), told(tui.PaneOutput))
	require.Equal(t, hidden(tui.PaneCoroutines), told(tui.PaneCoroutines))
	h.Resize(120, 40)
	require.Equal(t, shown(tui.PaneOutput), told(tui.PaneOutput))
	require.Equal(t, shown(tui.PaneCoroutines), told(tui.PaneCoroutines))
}

// failRecorder is the testing.TB of a harness that is expected to fail the test: it keeps the message
// that the harness failed with, and ends the goroutine that it was on, as Fatalf does.
type failRecorder struct {
	testing.TB
	failure string
}

func (f *failRecorder) Fatalf(format string, args ...any) {
	f.failure = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// 5. The harness runs the commands of a tea.Sequence, in order, and does not drop them; and it fails
// the test, instead of handing the application, a message that only the runtime of Bubble Tea handles.
func TestHarnessRunsASequenceInOrder(t *testing.T) {
	type stepMsg int
	atStop := func(cmd tea.Cmd) (tui.PaneFactory, *recorder) {
		factory, rec := record(tui.PaneVariables)
		rec.update = func(msg tea.Msg) tea.Cmd {
			_, ok := msg.(client.Stopped)
			if !ok {
				return nil
			}
			return cmd
		}
		return factory, rec
	}
	step := func(n int) tea.Cmd { return func() tea.Msg { return stepMsg(n) } }

	t.Run("in order", func(t *testing.T) {
		makeVariables, variables := atStop(tea.Sequence(step(1), step(2), tea.Batch(step(3), step(4)), step(5)))
		h := newStopped(t, tui.Config{Panes: map[tui.PaneID]tui.PaneFactory{tui.PaneVariables: makeVariables}}, 120, 40)
		var got []stepMsg
		for _, m := range variables.msgs {
			s, ok := m.(stepMsg)
			if ok {
				got = append(got, s)
			}
		}
		require.Len(t, got, 5, "no command of the sequence was dropped")
		require.Equal(t, []stepMsg{1, 2}, got[:2])
		require.ElementsMatch(t, []stepMsg{3, 4}, got[2:4], "the batch ends before the command after it starts")
		require.Equal(t, stepMsg(5), got[4])
		require.Zero(t, h.App.Outstanding())
	})

	t.Run("the messages of the runtime that the harness knows", func(t *testing.T) {
		makeVariables, _ := atStop(tea.Sequence(tea.SetClipboard("one"), tea.ClearScreen, tea.SetClipboard("two")))
		h := newStopped(t, tui.Config{Panes: map[tui.PaneID]tui.PaneFactory{tui.PaneVariables: makeVariables}}, 120, 40)
		require.Equal(t, []string{"one", "two"}, h.Clipboard)
	})

	t.Run("a message that it does not know fails the test", func(t *testing.T) {
		makeVariables, _ := atStop(tea.RequestWindowSize)
		fail := &failRecorder{TB: t}
		done := make(chan struct{})
		go func() { // The failure ends the goroutine.
			defer close(done)
			h := tuitest.New(fail, tui.Config{Panes: withTitlePanes(map[tui.PaneID]tui.PaneFactory{tui.PaneVariables: makeVariables})}, 120, 40)
			h.Session.SetStack(stack()...)
			h.Session.Stop(client.StopInfo{Reason: "step"})
			h.Settle()
		}()
		<-done
		require.Contains(t, fail.failure, "message of Bubble Tea that the harness does not know")
	})
}
