//go:build linux

package main_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// These tests run bag3l --debug at a real terminal (see pty_linux_test.go and tui_linux_test.go) with a
// configuration file and a history file of their own (spec 14.1).

// keyUp is the escape sequence that the Up key sends.
const keyUp = "\x1b[A"

// A configuration file with a mistake ends the command before the terminal is touched: the message is
// written to the terminal as it is, with no alternate screen, and the terminal is as it was.
func TestInvalidConfigLeavesTheTerminalAlone(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", ptyProgram, 0o644)
	env := []string{"XDG_CONFIG_HOME=" + writeConfig(t, "colors:\n  accent:\n    fg: pink\n")}
	p, before, dir := startTUI(t, env, "--debug", program)

	p.await(`debugger.yaml:3: colors.accent.fg: unknown color "pink"`)
	require.Equal(t, 2, p.wait())
	require.NotContains(t, p.out.String(), altScreenOn)
	require.Equal(t, before, p.mode(), "the terminal is as it was")
	requireNoLeftovers(t, dir)
}

// The commands that are typed at the line editor of line mode are there in the next run: Up brings the one
// that was typed before, which runs.
func TestHistoryPersistsInTheLineEditor(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir()) // The process that starts has it: the test is not parallel.
	program := writeFile(t, "prog.b3", ptyProgram, 0o644)

	first := startAtATerminal(t, "--debug", "--no-tui", program)
	first.await("(b3db) ")
	first.type_("status\r")
	first.await("State: stopped (entry)")
	first.await("(b3db) ")
	first.type_("\x04")
	require.Equal(t, 0, first.wait())

	second := startAtATerminal(t, "--debug", "--no-tui", program)
	second.await("(b3db) ")
	second.type_(keyUp)
	second.await("status")
	second.type_("\r")
	second.await("State: stopped (entry)")
	second.await("(b3db) ")
	second.type_("\x04")
	require.Equal(t, 0, second.wait())
}

// The commands that are typed at the console of the TUI are there in the next run, which is another process:
// Up twice brings the one that was typed before the last, which runs. The command prints a string that only
// its running shows: the screen is made of changes, and the console is a few rows high.
func TestHistoryPersistsInTheTUI(t *testing.T) {
	t.Parallel()
	env := []string{"XDG_STATE_HOME=" + t.TempDir()}
	program := writeFile(t, "prog.b3", ptyProgram, 0o644)

	first, _, dir := startTUI(t, env, "--debug", program)
	first.await("STOPPED entry")
	first.type_(":")
	first.type_("print \"history-works\"\r")
	first.await("history-works")
	first.type_("quit\r") // In launch mode it asks nothing.
	require.Equal(t, 0, first.wait())
	requireNoLeftovers(t, dir)

	second, _, dir := startTUI(t, env, "--debug", program)
	second.await("STOPPED entry")
	second.type_(":")
	second.type_(keyUp + keyUp + "\r") // quit, and then the print.
	second.await("history-works")
	second.type_("quit\r")
	require.Equal(t, 0, second.wait())
	requireNoLeftovers(t, dir)
}

// The startup commands of the configuration run in the console of the TUI, and then the commands of --init,
// each when the one before has ended: the first sets a breakpoint, which the gutter of the source shows, and
// the second writes the status, of which the last line stays on the screen.
func TestStartupCommandsRunInTheTUI(t *testing.T) {
	t.Parallel()
	env := []string{"XDG_CONFIG_HOME=" + writeConfig(t, "startup:\n  - break 3\n"), "XDG_STATE_HOME=" + t.TempDir()}
	program := writeFile(t, "prog.b3", ptyProgram, 0o644)
	init := writeFile(t, "init.cmds", "status\n", 0o644)
	p, _, dir := startTUI(t, env, "--debug", "--init", init, program)

	p.await("●")
	p.await("Debuggee: bag3l")
	p.type_("q")
	p.type_("y")
	require.Equal(t, 0, p.wait())
	requireNoLeftovers(t, dir)
}
