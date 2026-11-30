package tui_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// searching makes the application at the size, with the Source pane stopped in count and searching for
// "count": three matches, and the cursor on the last.
func searching(t *testing.T, w, h int, launched bool) *tuitest.Harness {
	t.Helper()
	cfg := sourceConfig()
	cfg.Launched = launched
	hn := tuitest.New(t, cfg, w, h)
	hn.Session.SetSource(sourcePath, sourceText)
	hn.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	sourceStop(hn, 8)
	hn.Key("/")
	hn.Type("count")
	hn.Key("enter")
	require.Contains(t, hn.Status(), "/count [3/3]")
	return hn
}

// The status bar shows the search that is active (spec 16.3), and a message or the hint of the key that
// starts the session again do not take its place: it stays beside them, and where the row is too narrow
// for both it is the hint that goes.
func TestStatusBarKeepsTheSearch(t *testing.T) {
	t.Run("beside_a_message", func(t *testing.T) {
		h := searching(t, 120, 40, false)
		h.Key("n") // Past the last match: the search wraps.
		require.Contains(t, h.Status(), "search hit the bottom, continuing at the top  /count [1/3]")
	})

	t.Run("beside_how_to_start_again", func(t *testing.T) {
		h := searching(t, 120, 40, true)
		h.Session.Exit(1)
		h.Settle()
		require.Contains(t, h.Status(), "R restart  /count [3/3]")

		h.Key("esc") // With no search the position is kept.
		require.Regexp(t, `R restart  Ln 15/\d+$`, h.Status())
	})

	t.Run("narrow_row", func(t *testing.T) {
		h := searching(t, 40, 20, true)
		h.Session.Exit(1)
		h.Settle()
		require.Contains(t, h.Status(), " /count [3/3]")
		require.NotContains(t, h.Status(), "R restart", "the search wins over the hint")
	})
}
