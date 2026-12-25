package tuikittest_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/tuikit/tuikittest"
	"github.com/stretchr/testify/require"
)

func TestParseKey(t *testing.T) {
	tests := []struct {
		name string
		want tea.KeyPressMsg
	}{
		{"j", tea.KeyPressMsg{Code: 'j', Text: "j"}},
		{"G", tea.KeyPressMsg{Code: 'G', Text: "G"}},
		{"+", tea.KeyPressMsg{Code: '+', Text: "+"}},
		{"ctrl+w", tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl}},
		{"ctrl+alt+x", tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl | tea.ModAlt}},
		{"f10", tea.KeyPressMsg{Code: tea.KeyF10}},
		{"shift+f11", tea.KeyPressMsg{Code: tea.KeyF11, Mod: tea.ModShift}},
		{"enter", tea.KeyPressMsg{Code: tea.KeyEnter}},
		{"esc", tea.KeyPressMsg{Code: tea.KeyEscape}},
		{"space", tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}},
		{"ctrl+space", tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tuikittest.ParseKey(tt.name))
		})
	}
}

func TestParseKeyUnknown(t *testing.T) {
	require.PanicsWithValue(t, `tuikittest: no such key: "nope"`, func() {
		tuikittest.ParseKey("nope")
	})
}

func TestTypedKeys(t *testing.T) {
	require.Equal(t, []tea.KeyPressMsg{
		{Code: 'a', Text: "a"},
		{Code: tea.KeySpace, Text: " "},
		{Code: 'B', Text: "B"},
	}, tuikittest.TypedKeys("a B"))
	require.Empty(t, tuikittest.TypedKeys(""))
}
