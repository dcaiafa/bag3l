package tuikit_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/tuikit"
	"github.com/dcaiafa/bag3l/internal/tuikit/tuikittest"
	"github.com/stretchr/testify/require"
)

func TestKeyName(t *testing.T) {
	names := []string{"g", "G", "ctrl+d", "shift+tab", "alt+left", "space"}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			key := tuikittest.ParseKey(name)

			require.Equal(t, name, tuikit.KeyName(tea.Key(key)))
		})
	}
}
