package tui_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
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
