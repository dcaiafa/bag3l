package cmds_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/stretchr/testify/require"
)

// mode sets the mode of the session, and status says it. source answers the file that the
// front end is to run, which the executor does not read. layout and focus are the TUI's.
// help is the text of cmdlang, for all the commands or for one.
func TestClientCommands(t *testing.T) {
	d := startDebuggee(t, program)
	ex, s := d.stoppedAtEntry(t.Context())

	require.Equal(t, cmds.ModeSet{Mode: "il"}, run[cmds.ModeSet](t, ex, "mode il"))
	require.Equal(t, client.ModeIL, s.Mode())
	require.Equal(t, "il", run[cmds.Status](t, ex, "status").Mode)
	require.Equal(t, cmds.ModeSet{Mode: "source"}, run[cmds.ModeSet](t, ex, "mode so"))
	require.Equal(t, client.ModeSource, s.Mode())

	require.Equal(t, cmds.RunScript{File: "scripts/my setup.cmds"}, run[cmds.RunScript](t, ex, "source scripts/my setup.cmds"))

	for _, line := range []string{"layout il", "focus IL Stack"} {
		require.ErrorIs(t, fail(t, ex, line), cmds.ErrTUIOnly, line)
	}

	all := run[cmds.Help](t, ex, "help")
	require.Empty(t, all.Command)
	require.Equal(t, cmdlang.HelpText(), all.Text)
	one := run[cmds.Help](t, ex, "help bt")
	require.Equal(t, "backtrace", one.Command)
	want, err := cmdlang.HelpFor("backtrace")
	require.NoError(t, err)
	require.Equal(t, want, one.Text)
}
