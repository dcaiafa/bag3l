package tui_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// These tests are of the keys that a terminal sends in one write (a script, a paste without brackets, a
// person who types fast), which the program reads together and has the application handle one behind the
// other, before it has the message of a command that one of the first returned. The harness handles a
// message and runs its commands before the next: burst is how a test gives the keys the way the program
// does.

// burst gives the application the text as a terminal sends it in one read, a key press for each character
// and Enter for "\r", one behind the other, and runs the commands that they returned once the last has
// been handled.
func burst(h *tuitest.Harness, text string) {
	h.TB.Helper()
	var cmds []tea.Cmd
	for _, r := range text {
		key := tuitest.TypedKeys(string(r))[0]
		if r == '\r' {
			key = tuitest.ParseKey("enter")
		}
		_, cmd := h.App.Update(key)
		cmds = append(cmds, cmd)
	}
	h.Run(tea.Batch(cmds...))
}

// What is typed behind a key that opens a prompt is the prompt's, and not a key of the Normal state: the c
// of "count" would continue the program, and the n of "n + 1" step it. A key that moves the focus is
// carried out before the next key too.
func TestKeysTypedBehindARequestAreHandledAfterIt(t *testing.T) {
	t.Run("search", func(t *testing.T) {
		h := sourceNew(t, 100, 32, sourceText, 8)
		burst(h, "/count\r")
		require.Equal(t, tui.InputNormal, h.App.Input())
		require.Contains(t, h.Status(), "/count [3/3]", "the search is for count")
		require.Empty(t, h.Session.CallsOf("Continue"), "the c was typed")
	})

	t.Run("add_watch", func(t *testing.T) {
		h, d := watchNewApp(t)
		d.setResult("n + 1", dap.EvaluateResponseBody{Result: "1", Type: "Int"})
		watchStop(h)
		burst(h, "an + 1\r")
		require.Equal(t, [][]any{{"n + 1"}}, watchArgs(h.Session.CallsOf("AddWatch")))
		require.Equal(t, []string{"   n + 1  1"}, watchShown(t, h))
		require.Empty(t, h.Session.CallsOf("Next"), "the n was typed")
	})

	t.Run("focus", func(t *testing.T) {
		makeBreakpoints, breakpoints := record(tui.PaneBreakpoints)
		makeSource, source := record(tui.PaneSource)
		breakpoints.handle = func(a tui.Action) (bool, tea.Cmd) {
			if a.ID != tui.ActGoto {
				return false, nil
			}
			return true, breakpoints.env.Focus(tui.PaneSource)
		}
		panes := map[tui.PaneID]tui.PaneFactory{tui.PaneBreakpoints: makeBreakpoints, tui.PaneSource: makeSource}
		h := newStopped(t, tui.Config{Panes: panes}, 120, 40)
		h.Key("ctrl+w", "6")
		require.Equal(t, tui.PaneBreakpoints, h.App.Focus())

		burst(h, "\rj")
		require.Equal(t, tui.PaneSource, h.App.Focus())
		require.Len(t, breakpoints.actions, 1, "Enter was the pane's")
		require.Len(t, source.actions, 1, "and the j that came behind it was the Source pane's")
		require.Equal(t, tui.ActNavDown, source.actions[0].ID)
	})
}

// Nothing is held back for a prompt: a pane that handles the key and asks for none leaves what is typed
// behind it to the Normal state, and a prompt that a pane asked for and did not return the command of is
// open all the same, and Esc leaves it.
func TestKeysTypedBehindARequestThatIsNotMade(t *testing.T) {
	makeSource, source := record(tui.PaneSource)
	asks := false
	source.handle = func(a tui.Action) (bool, tea.Cmd) {
		if a.ID != tui.ActSearch {
			return false, nil
		}
		if asks {
			source.env.Prompt("/", "", nil) // The command that it returns is dropped.
		}
		return true, nil
	}
	h := newStopped(t, tui.Config{Panes: map[tui.PaneID]tui.PaneFactory{tui.PaneSource: makeSource}}, 120, 40)
	stop := func() { // A step runs the program, so that it has to stop again for the next one.
		h.Session.Stop(client.StopInfo{Reason: "step"})
		h.Settle()
	}

	burst(h, "/n")
	require.Equal(t, tui.InputNormal, h.App.Input())
	require.Len(t, h.Session.CallsOf("Next"), 1, "no prompt was asked for: the n is a key")
	stop()

	asks = true
	burst(h, "/abc")
	require.Equal(t, tui.InputPrompt, h.App.Input())
	require.Contains(t, h.Frame(), "│ /abc")
	h.Key("esc")
	require.Equal(t, tui.InputNormal, h.App.Input())
	h.Key("n")
	require.Len(t, h.Session.CallsOf("Next"), 2, "and the keys are the Normal state's again")
}
