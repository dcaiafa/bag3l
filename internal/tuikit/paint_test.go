package tuikit_test

import (
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/dcaiafa/bag3l/internal/tuikit"
	"github.com/stretchr/testify/require"
)

func TestPaintEmpty(t *testing.T) {
	paints := map[string]tuikit.Paint{
		"zero":           {},
		"an empty style": tuikit.NewPaint(lipgloss.NewStyle()),
	}
	for name, p := range paints {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, "text", p.Apply("text"))
			require.Empty(t, p.Open())
			require.Empty(t, p.Close())
		})
	}
}

func TestPaintBold(t *testing.T) {
	p := tuikit.NewPaint(lipgloss.NewStyle().Bold(true))

	require.Equal(t, "\x1b[1m", p.Open())
	require.Equal(t, "\x1b[m", p.Close())
	require.Equal(t, "\x1b[1mtext\x1b[m", p.Apply("text"))
	// An empty text must not leave sequences behind.
	require.Empty(t, p.Apply(""))
}
