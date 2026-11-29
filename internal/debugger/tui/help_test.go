package tui_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// A key is written as a person reads it: the names of the keys in full, the modifiers in capitals,
// and the letters as they are.
func TestKeyLabel(t *testing.T) {
	tests := []struct{ keys, want string }{
		{"c", "c"},
		{"G", "G"},
		{"?", "?"},
		{":", ":"},
		{"ctrl+c", "Ctrl-c"},
		{"ctrl+w h", "Ctrl-w h"},
		{"ctrl+w 1", "Ctrl-w 1"},
		{"g g", "g g"},
		{"] c", "] c"},
		{"alt+x", "Alt-x"},
		{"ctrl+alt+delete", "Ctrl-Alt-Delete"},
		{"f1", "F1"},
		{"f10", "F10"},
		{"shift+f11", "Shift-F11"},
		{"tab", "Tab"},
		{"shift+tab", "Shift-Tab"},
		{"enter", "Enter"},
		{"esc", "Esc"},
		{"space", "Space"},
		{"backspace", "Backspace"},
		{"pgup", "PgUp"},
		{"pgdown", "PgDn"},
		{"home", "Home"},
		{"end", "End"},
		{"insert", "Insert"},
		{"up", "↑"},
		{"down", "↓"},
		{"left", "←"},
		{"right", "→"},
		{"ctrl+up", "Ctrl-↑"},
		{"+", "+"},
		{"ctrl++", "Ctrl-+"},
		{"nothing like a key", "nothing like a key"},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			require.Equal(t, tt.want, tui.KeyLabel(tt.keys))
		})
	}
}

// F1 and ? open the help overlay, which is generated from the key map for the pane that has the
// focus, and Esc, q, F1 and ? close it; it scrolls when it is taller than the screen; and nothing
// that is typed while it is open reaches a pane.
func TestHelpOverlay(t *testing.T) {
	t.Run("source_120x40", func(t *testing.T) {
		h := newStopped(t, tui.Config{}, 120, 40)
		h.Key("f1")
		tuitest.RequireGolden(t, h.Frame())
	})

	t.Run("keys", func(t *testing.T) {
		makeSource, source := record(tui.PaneSource)
		h := newStopped(t, tui.Config{Panes: map[tui.PaneID]tui.PaneFactory{tui.PaneSource: makeSource}}, 120, 40)
		const heading = "Help  keys of the Source pane"
		require.Contains(t, h.Line(38), "F1 help", "the status bar says how to get help")

		for _, closer := range []string{"f1", "?", "esc", "q"} {
			h.Key("?")
			require.Contains(t, h.Frame(), heading)
			h.Key(closer)
			require.NotContains(t, h.Frame(), heading, "%s closes it", closer)
		}
		require.NotContains(t, h.Status(), "Quit", "q closed the overlay and did not ask to quit")
		h.Key("f1")
		h.Key("f1")
		require.NotContains(t, h.Frame(), heading, "F1 toggles it")

		// It scrolls, with the navigation keys, a count and a chord, as the key parser has them.
		h.Key("?")
		require.Contains(t, h.Frame(), "Keys of the Source pane")
		require.NotContains(t, h.Frame(), "Quit (with confirmation)", "the overlay is taller than the screen")
		h.Key("G")
		require.Contains(t, h.Frame(), "Quit (with confirmation)")
		require.NotContains(t, h.Frame(), "Keys of the Source pane")
		h.Key("g", "g")
		require.Contains(t, h.Frame(), "Keys of the Source pane")
		h.Key("5", "j")
		require.NotContains(t, h.Frame(), "Keys of the Source pane")
		h.Key("up", "up", "up", "up", "up")
		require.Contains(t, h.Frame(), "Keys of the Source pane")
		for _, keys := range [][2]string{{"ctrl+f", "ctrl+b"}, {"pgdown", "pgup"}, {"ctrl+d", "ctrl+u"}, {"down", "up"}} {
			h.Key(keys[0])
			require.NotContains(t, h.Frame(), "Keys of the Source pane", keys[0])
			h.Key(keys[1])
			require.Contains(t, h.Frame(), "Keys of the Source pane", keys[1])
		}

		// Nothing reaches a pane, the console line or the program: not an action of the pane, nor a
		// global one, nor the keys that edit the line.
		h.Key("j", "n", "c", "f10", "p", "ctrl+w", "2", "tab", ":")
		require.Empty(t, source.actions)
		require.Empty(t, h.Session.Calls())
		require.Equal(t, tui.PaneSource, h.App.Focus())
		require.Equal(t, tui.InputNormal, h.App.Input())
		require.Contains(t, h.Frame(), heading, "and it is still open")

		// F1 works in the Command state, where it is the keys that edit the line, and the line does
		// not get what is typed while the overlay is open.
		h.Key("esc")
		h.Key(":")
		h.Key("f1")
		h.Type("abc")
		require.Contains(t, h.Frame(), heading)
		h.Key("esc")
		require.Equal(t, tui.InputCommand, h.App.Input())
		require.NotContains(t, h.Frame(), "abc")
	})

	// The overlay is made from the key map that the application has, so a key that was remapped is
	// the one that it shows, and the one that opens it.
	t.Run("remapped", func(t *testing.T) {
		bindings := tui.DefaultBindings()
		for i, b := range bindings {
			switch b.Action {
			case tui.ActContinue:
				bindings[i].Keys = []string{"f5", "x"}
			case tui.ActHelp:
				bindings[i].Keys = []string{"H"}
			}
		}
		km, err := tui.NewKeyMap(bindings)
		require.NoError(t, err)
		h := newStopped(t, tui.Config{KeyMap: km}, 120, 40)
		require.Contains(t, h.Line(38), "H help")
		h.Key("f1")
		require.NotContains(t, h.Frame(), "Help  keys", "F1 is no longer bound")
		h.Key("H")
		require.Contains(t, h.Frame(), "x, F5 ", "the letter key comes first, whatever the order of the binding")
		require.Contains(t, h.Frame(), "Esc, q, H close")
		h.Key("H")
		require.NotContains(t, h.Frame(), "Help  keys")
	})

	// The help is the keys in force in the pane that has the focus: its own, then the navigation
	// and the global ones.
	t.Run("focus", func(t *testing.T) {
		h := newStopped(t, tui.Config{}, 120, 40)
		h.Key("ctrl+w", "2") // Variables.
		h.Key("?")
		frame := h.Frame()
		require.Contains(t, frame, "Help  keys of the Variables pane")
		require.Contains(t, frame, "Expand / collapse")
		require.NotContains(t, frame, "Open a file from the program", "that is a key of the Source pane")
		h.Key("esc")

		h.Key("ctrl+w", "7") // Console: it has no keys of its own.
		h.Key("?")
		frame = h.Frame()
		require.Contains(t, frame, "Help  keys of the Console pane")
		require.NotContains(t, frame, "Keys of the Console pane")
		require.Contains(t, frame, "Navigation, in any pane")
	})
}
