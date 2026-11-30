package tui_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/stretchr/testify/require"
)

// The default map is sound: no sequence that is the start of another, no key that hides another,
// no digit that stops counts.
func TestDefaultKeyMapIsValid(t *testing.T) {
	km := tui.DefaultKeyMap()
	require.Empty(t, km.Validate())
}

// Validate finds the bindings that cannot all work, and not the ones that can.
func TestKeyMapValidate(t *testing.T) {
	tests := []struct {
		name     string
		bindings []tui.Binding
		want     []tui.ConflictKind
		keys     string // The key sequence of the first conflict.
	}{
		{
			name: "a prefix",
			bindings: []tui.Binding{
				{Group: tui.GroupGlobal, Keys: []string{"z"}, Action: tui.ActZoom},
				{Group: tui.GroupNav, Keys: []string{"z z"}, Action: tui.ActNavCenter},
			},
			want: []tui.ConflictKind{tui.ConflictPrefix},
			keys: "z",
		},
		{
			name: "a shadow",
			bindings: []tui.Binding{
				{Group: tui.GroupGlobal, Keys: []string{"f1", "?"}, Action: tui.ActHelp},
				{Group: tui.GroupNav, Keys: []string{"?"}, Action: tui.ActSearch},
			},
			want: []tui.ConflictKind{tui.ConflictShadow},
			keys: "?",
		},
		{
			name: "a count",
			bindings: []tui.Binding{
				{Group: tui.GroupGlobal, Keys: []string{"1"}, Action: tui.ActFocusNumber, Arg: "1"},
			},
			want: []tui.ConflictKind{tui.ConflictCount},
			keys: "1",
		},
		{
			name: "a binding that may decline does not hide the next one",
			bindings: []tui.Binding{
				{Group: tui.GroupGlobal, Keys: []string{"n"}, Action: tui.ActStepOver},
				{Group: tui.GroupNav, Keys: []string{"n"}, Action: tui.ActSearchNext, MayDecline: true},
			},
		},
		{
			name: "the same key in other panes is not a clash",
			bindings: []tui.Binding{
				{Group: tui.GroupPane, Panes: []tui.PaneID{tui.PaneWatch}, Keys: []string{"enter"}, Action: tui.ActTreeToggle},
				{Group: tui.GroupPane, Panes: []tui.PaneID{tui.PaneStack}, Keys: []string{"enter"}, Action: tui.ActSelect},
				{Group: tui.GroupPane, Panes: []tui.PaneID{tui.PaneStack}, Keys: []string{"g"}, Action: tui.ActGoto},
				{Group: tui.GroupPane, Panes: []tui.PaneID{tui.PaneWatch}, Keys: []string{"g g"}, Action: tui.ActNavTop},
			},
		},
		{
			name: "a prefix in the same pane is",
			bindings: []tui.Binding{
				{Group: tui.GroupPane, Panes: []tui.PaneID{tui.PaneWatch, tui.PaneStack}, Keys: []string{"g"}, Action: tui.ActGoto},
				{Group: tui.GroupPane, Panes: []tui.PaneID{tui.PaneWatch}, Keys: []string{"g g"}, Action: tui.ActNavTop},
			},
			want: []tui.ConflictKind{tui.ConflictPrefix},
			keys: "g",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			km, err := tui.NewKeyMap(tt.bindings)
			require.NoError(t, err)
			var kinds []tui.ConflictKind
			conflicts := km.Validate()
			for _, c := range conflicts {
				kinds = append(kinds, c.Kind)
			}
			require.Equal(t, tt.want, kinds, "%v", conflicts)
			if len(conflicts) > 0 {
				require.Equal(t, tt.keys, conflicts[0].Keys)
			}
		})
	}
}
