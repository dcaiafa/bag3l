package tui_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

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
