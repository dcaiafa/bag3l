package tui_test

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/stretchr/testify/require"
)

// describe returns the actions as "id", "id(arg)" and "id*count", to compare them in a table.
func describe(actions []tui.Action) []string {
	var out []string
	for _, a := range actions {
		s := string(a.ID)
		if a.Arg != "" {
			s += "(" + a.Arg + ")"
		}
		if a.Count != 0 {
			s += "*" + strconv.Itoa(a.Count)
		}
		out = append(out, s)
	}
	return out
}

// The parser turns keys into actions: counts, chords, the bindings of the pane that has the
// focus, and the order in which the actions of one key sequence are offered.
func TestKeyParser(t *testing.T) {
	digitKeyMap, err := tui.NewKeyMap([]tui.Binding{
		{Group: tui.GroupGlobal, Keys: []string{"1"}, Action: tui.ActFocusNumber, Arg: "1"},
		{Group: tui.GroupNav, Keys: []string{"G"}, Action: tui.ActNavBottom},
	})
	require.NoError(t, err)

	tests := []struct {
		name string
		km   *tui.KeyMap // The default key map if nil.
		pane tui.PaneID  // The Source pane if empty.
		keys string      // The keys typed, as KeyName spells them.

		// What the last key returned.
		kind    tui.MatchKind
		actions []string
		pending string
	}{
		{name: "count and G", keys: "1 2 G", kind: tui.MatchFound, actions: []string{"nav.bottom*12"}},
		{name: "count and j", keys: "5 j", kind: tui.MatchFound, actions: []string{"nav.down*5"}},
		{name: "count and gg", keys: "3 g g", kind: tui.MatchFound, actions: []string{"nav.top*3"}},
		{name: "zero extends a count", keys: "1 0 j", kind: tui.MatchFound, actions: []string{"nav.down*10"}},
		{name: "a zero alone is not a count", keys: "0", kind: tui.MatchNone},
		{name: "the count is capped", keys: "1 2 3 4 5 6 7 j", kind: tui.MatchFound, actions: []string{"nav.down*99999"}},
		{name: "no count", keys: "j", kind: tui.MatchFound, actions: []string{"nav.down"}},
		{name: "bottom", keys: "G", kind: tui.MatchFound, actions: []string{"nav.bottom"}},
		{name: "chord gg", keys: "g g", kind: tui.MatchFound, actions: []string{"nav.top"}},
		{name: "chord zz", keys: "z z", kind: tui.MatchFound, actions: []string{"nav.center"}},
		{name: "next coroutine", keys: "] c", kind: tui.MatchFound, actions: []string{"coroutine.next"}},
		{name: "previous coroutine", keys: "[ c", kind: tui.MatchFound, actions: []string{"coroutine.prev"}},
		{name: "focus left", keys: "ctrl+w h", kind: tui.MatchFound, actions: []string{"focus.dir(left)"}},
		{name: "focus down", keys: "ctrl+w j", kind: tui.MatchFound, actions: []string{"focus.dir(down)"}},
		{name: "focus by number", keys: "ctrl+w 3", kind: tui.MatchFound, actions: []string{"focus.number(3)"}},
		{name: "zoom", keys: "ctrl+w z", kind: tui.MatchFound, actions: []string{"view.zoom"}},
		{name: "count before a chord", keys: "5 ctrl+w h", kind: tui.MatchFound, actions: []string{"focus.dir(left)*5"}},
		{name: "function key", keys: "f10", kind: tui.MatchFound, actions: []string{"run.step_over"}},
		{name: "shift function key", keys: "shift+f11", kind: tui.MatchFound, actions: []string{"run.step_out"}},
		{name: "n is the next match, then step over", keys: "n", kind: tui.MatchFound, actions: []string{"search.next", "run.step_over"}},
		{name: "N is the previous match only", keys: "N", kind: tui.MatchFound, actions: []string{"search.prev"}},
		{name: "escape", keys: "esc", kind: tui.MatchFound, actions: []string{"cancel"}},
		{name: "the same key in another pane", pane: tui.PaneWatch, keys: "enter", kind: tui.MatchFound, actions: []string{"tree.toggle"}},
		{name: "the same key in a third pane", pane: tui.PaneStack, keys: "enter", kind: tui.MatchFound, actions: []string{"item.select"}},
		{name: "a key of one pane", pane: tui.PaneWatch, keys: "a", kind: tui.MatchFound, actions: []string{"watch.add"}},
		{name: "a key of one pane in another", pane: tui.PaneSource, keys: "a", kind: tui.MatchNone},
		{name: "a chord of one pane", keys: "g f", kind: tui.MatchFound, actions: []string{"source.open_file"}},
		{name: "a chord of one pane in another", pane: tui.PaneVariables, keys: "g f", kind: tui.MatchNone},
		{name: "an unbound chord", keys: "g x", kind: tui.MatchNone},
		{name: "a count and an unbound key", keys: "4 x", kind: tui.MatchNone},
		{name: "the start of a chord", keys: "g", kind: tui.MatchPending, pending: "g"},
		{name: "a count is pending", keys: "1 2", kind: tui.MatchPending, pending: "12"},
		{name: "a count and the start of a chord", keys: "1 2 g", kind: tui.MatchPending, pending: "12g"},
		{name: "a control key is shown as ^", keys: "ctrl+w", kind: tui.MatchPending, pending: "^W"},
		{name: "escape abandons a chord", keys: "g esc", kind: tui.MatchNone},
		{name: "a bound digit is not a count", km: digitKeyMap, keys: "1", kind: tui.MatchFound, actions: []string{"focus.number(1)"}},
		{name: "other digits are", km: digitKeyMap, keys: "2 G", kind: tui.MatchFound, actions: []string{"nav.bottom*2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			km := tt.km
			if km == nil {
				km = tui.DefaultKeyMap()
			}
			pane := tt.pane
			if pane == "" {
				pane = tui.PaneSource
			}
			p := tui.NewKeyParser(km)
			keys := strings.Fields(tt.keys)
			for _, key := range keys[:len(keys)-1] {
				require.Equal(t, tui.MatchPending, p.Feed(key, pane).Kind, "key %q", key)
			}
			m := p.Feed(keys[len(keys)-1], pane)
			require.Equal(t, tt.kind, m.Kind)
			require.Equal(t, tt.actions, describe(m.Actions))
			require.Equal(t, tt.pending, m.Pending)
			require.Equal(t, tt.kind != tui.MatchPending, p.Idle())
		})
	}
}

// An invalid chord is forgotten whole, and so is everything that Reset is asked to.
func TestKeyParserForgets(t *testing.T) {
	p := tui.NewKeyParser(tui.DefaultKeyMap())
	require.Equal(t, tui.MatchPending, p.Feed("3", tui.PaneSource).Kind)
	require.Equal(t, tui.MatchPending, p.Feed("g", tui.PaneSource).Kind)
	m := p.Feed("x", tui.PaneSource)
	require.Equal(t, tui.MatchNone, m.Kind)
	require.Equal(t, "g x", m.Keys)
	require.Equal(t, 3, m.Count)

	m = p.Feed("g", tui.PaneSource)
	require.Equal(t, tui.MatchPending, m.Kind, "the count and the g of before are gone")
	require.Equal(t, "g", m.Pending)
	m = p.Feed("g", tui.PaneSource)
	require.Equal(t, []string{"nav.top"}, describe(m.Actions))

	p.Feed("2", tui.PaneSource)
	p.Feed("ctrl+w", tui.PaneSource)
	require.False(t, p.Idle())
	require.Equal(t, "2^W", p.Pending())
	p.Reset()
	require.True(t, p.Idle())
	require.Equal(t, "", p.Pending())
}

// KeyName gives the same name to a key whether the terminal reports shift or not.
func TestKeyName(t *testing.T) {
	tests := []struct {
		name string
		key  tea.Key
		want string
	}{
		{"a letter", tea.Key{Code: 'g', Text: "g"}, "g"},
		{"an upper case letter", tea.Key{Code: 'G', Text: "G"}, "G"},
		{"an upper case letter, with shift reported", tea.Key{Code: 'g', Mod: tea.ModShift, Text: "G"}, "G"},
		{"an upper case letter, with no text", tea.Key{Code: 'g', Mod: tea.ModShift}, "G"},
		{"a shifted symbol", tea.Key{Code: ';', Mod: tea.ModShift, ShiftedCode: ':'}, ":"},
		{"caps lock", tea.Key{Code: 'g', Text: "G", Mod: tea.ModCapsLock}, "G"},
		{"control", tea.Key{Code: 'w', Mod: tea.ModCtrl}, "ctrl+w"},
		{"alt", tea.Key{Code: 'x', Mod: tea.ModAlt}, "alt+x"},
		{"function key", tea.Key{Code: tea.KeyF5}, "f5"},
		{"shift function key", tea.Key{Code: tea.KeyF11, Mod: tea.ModShift}, "shift+f11"},
		{"shift tab", tea.Key{Code: tea.KeyTab, Mod: tea.ModShift}, "shift+tab"},
		{"space", tea.Key{Code: ' ', Text: " "}, "space"},
		{"escape", tea.Key{Code: tea.KeyEscape}, "esc"},
		{"page up", tea.Key{Code: tea.KeyPgUp}, "pgup"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tui.KeyName(tt.key))
		})
	}
}
