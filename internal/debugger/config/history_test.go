package config_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/config"
	"github.com/stretchr/testify/require"
)

// The history is in a file that the next run reads, at the place that XDG_STATE_HOME says: what
// was typed is there, the lines that are blank, repeated or not fit to be kept are not, and the file
// does not grow without end.
func TestHistoryPersistsAcrossRuns(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	path := config.HistoryPath()
	require.Equal(t, filepath.Join(state, "bag3l", "debug_history"), path)

	run1, err := config.LoadHistory(path)
	require.NoError(t, err)
	require.Empty(t, run1.Lines())
	for _, line := range []string{"break main", "continue", "  ", "continue", "print \x1b[31mred", "next"} {
		run1.Add(line)
	}
	require.Equal(t, []string{"break main", "continue", "next"}, run1.Lines())

	run2, err := config.LoadHistory(config.HistoryPath())
	require.NoError(t, err)
	require.Equal(t, []string{"break main", "continue", "next"}, run2.Lines())
	run2.Add("bt")

	// More lines than the history keeps: the last of them are what the next run has, and the
	// file has been written again on the way, so that it is not longer than twice the history.
	for i := range 2*config.MaxHistory + 500 {
		run2.Add(fmt.Sprintf("print %d", i))
	}
	kept := run2.Lines()
	require.Len(t, kept, config.MaxHistory)
	require.Equal(t, fmt.Sprintf("print %d", 2*config.MaxHistory+499), kept[len(kept)-1])

	run3, err := config.LoadHistory(path)
	require.NoError(t, err)
	require.Equal(t, kept, run3.Lines())
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.LessOrEqual(t, bytes.Count(data, []byte("\n")), 2*config.MaxHistory)
}

// A history that cannot be read or written is a message, never a failure: it goes on in memory.
func TestHistoryFailureIsNotFatal(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a-file")
	require.NoError(t, os.WriteFile(file, []byte("not a directory\n"), 0o600))

	// A file under a file cannot be read: the history is not kept in it, and goes on in memory.
	unreadable, err := config.LoadHistory(filepath.Join(file, "debug_history"))
	require.Error(t, err)
	require.NotNil(t, unreadable)
	unreadable.Add("next")
	require.Equal(t, []string{"next"}, unreadable.Lines())
	require.NoError(t, unreadable.Err())

	// A file that cannot be written: the history loads, and the first line that is added says
	// why it was not kept, and is in memory all the same.
	unwritable, err := config.LoadHistory(filepath.Join(dir, "state", "debug_history"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "state"), nil, 0o600)) // The directory of the history is now a file.
	unwritable.Add("continue")
	require.Equal(t, []string{"continue"}, unwritable.Lines())
	require.Error(t, unwritable.Err())

	// No place to keep it: a history of the run alone.
	none, err := config.LoadHistory("")
	require.NoError(t, err)
	none.Add("step")
	require.Equal(t, []string{"step"}, none.Lines())
	require.NoError(t, none.Err())
}
