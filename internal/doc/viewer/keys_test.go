package viewer

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/tuikit"
	"github.com/dcaiafa/bag3l/internal/tuikit/tuikittest"
	"github.com/stretchr/testify/require"
)

func TestKeysAreBoundOnce(t *testing.T) {
	bound := map[string]bool{}
	for _, b := range bindings {
		for _, key := range b.Keys {
			require.False(t, bound[key], "%q is bound twice", key)
			bound[key] = true
		}
	}
}

func TestEveryActionHasOneBinding(t *testing.T) {
	require.Len(t, bindings, int(actQuit-actDown)+1)
	// The help lists the bindings in the order of the actions.
	for i, b := range bindings {
		require.Equal(t, actDown+action(i), b.Action, "the action of binding %d", i)
		require.NotEmpty(t, b.Help, "the help of binding %d", i)
		require.NotEmpty(t, b.Keys, "the keys of binding %d", i)
	}
}

func TestBoundKeysAreSpelledAsKeyNameDoes(t *testing.T) {
	for _, b := range bindings {
		for _, key := range b.Keys {
			require.Equal(t, key, tuikit.KeyName(tea.Key(tuikittest.ParseKey(key))))
		}
	}
}

func TestKeysAndTheirLabels(t *testing.T) {
	tests := []struct {
		key    string
		action action
		label  string
	}{
		{"j", actDown, "j"},
		{"down", actDown, "↓"},
		{"k", actUp, "k"},
		{"up", actUp, "↑"},
		{"h", actLeft, "h"},
		{"left", actLeft, "←"},
		{"l", actRight, "l"},
		{"right", actRight, "→"},
		{"0", actLineStart, "0"},
		{"$", actLineEnd, "$"},
		{"ctrl+d", actHalfDown, "Ctrl-d"},
		{"ctrl+u", actHalfUp, "Ctrl-u"},
		{"space", actPageDown, "Space"},
		{"pgdown", actPageDown, "PgDn"},
		{"ctrl+f", actPageDown, "Ctrl-f"},
		{"pgup", actPageUp, "PgUp"},
		{"ctrl+b", actPageUp, "Ctrl-b"},
		{"g", actTop, "g"},
		{"home", actTop, "Home"},
		{"G", actBottom, "G"},
		{"end", actBottom, "End"},
		{"z", actCenter, "z"},
		{"tab", actNextLink, "Tab"},
		{"shift+tab", actPrevLink, "Shift-Tab"},
		{"enter", actFollow, "Enter"},
		{"backspace", actBack, "Backspace"},
		{"H", actBack, "H"},
		{"ctrl+o", actBack, "Ctrl-o"},
		{"alt+left", actBack, "Alt-←"},
		{"L", actForward, "L"},
		{"alt+right", actForward, "Alt-→"},
		{"u", actParent, "u"},
		{"i", actHome, "i"},
		{"o", actOutline, "o"},
		{"/", actFind, "/"},
		{"n", actNextMatch, "n"},
		{"N", actPrevMatch, "N"},
		{"esc", actEndFind, "Esc"},
		{"s", actSearch, "s"},
		{"y", actCopyExample, "y"},
		{"Y", actCopyKey, "Y"},
		{"?", actHelp, "?"},
		{"f1", actHelp, "F1"},
		{"ctrl+l", actRedraw, "Ctrl-l"},
		{"ctrl+z", actSuspend, "Ctrl-z"},
		{"q", actQuit, "q"},
		{"ctrl+c", actQuit, "Ctrl-c"},
	}

	for _, test := range tests {
		got, ok := actionOf(test.key)
		require.True(t, ok, "actionOf(%q)", test.key)
		require.Equal(t, test.action, got, "actionOf(%q)", test.key)
		require.Equal(t, test.label, keyLabel(test.key), "keyLabel(%q)", test.key)
	}

	// With every bound key in the table, every one of them has a label that was checked.
	bound := 0
	for _, b := range bindings {
		bound += len(b.Keys)
	}
	require.Len(t, tests, bound, "not every bound key is tested")
}

func TestKeyLabelOfPlus(t *testing.T) {
	require.Equal(t, "+", keyLabel("+"))
}

func TestKeyThatIsNotBound(t *testing.T) {
	for _, key := range []string{"", "x", "ctrl+i", "f2"} {
		got, ok := actionOf(key)
		require.False(t, ok, "actionOf(%q)", key)
		require.Zero(t, got, "actionOf(%q)", key)
	}
}
