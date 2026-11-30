package main_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// These tests run bag3l --debug and bag3l --debug-attach with a configuration file of their own (spec 14.1),
// which they put where XDG_CONFIG_HOME says. The ones that need a terminal are in
// user_config_linux_test.go.

// writeConfig makes a directory for XDG_CONFIG_HOME that has text as the file debugger.yaml of the
// debugger, and returns it.
func writeConfig(t *testing.T, text string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "bag3l"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bag3l", "debugger.yaml"), []byte(text), 0o600))
	return dir
}

// runWithEnv runs bag3l with args, with the variables of env added to the environment of the test,
// and the text as its standard input, which is not a terminal, until it ends.
func runWithEnv(t *testing.T, env []string, input string, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), waitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bag3lBin, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = strings.NewReader(input)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		status = exit.ExitCode()
	} else {
		require.NoError(t, err)
	}
	return out.String(), errOut.String(), status
}

// A configuration file with mistakes ends debug and attach with status 2 before they start anything,
// and each mistake is said with the line and the keys that lead to it: attach is given an address that
// nobody listens at, and says what is wrong with the file and not that it cannot connect.
func TestInvalidConfigEndsTheCommandWithItsMistakes(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", attachProgram, 0o644)
	env := []string{"XDG_CONFIG_HOME=" + writeConfig(t, "keys:\n  - {group: global, keys: [c]}\nlayout: huge\n")}
	for name, args := range map[string][]string{
		"debug":  {"--debug", "--no-tui", program},
		"attach": {"--debug-attach=127.0.0.1:1", "--token=t"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stdout, stderr, status := runWithEnv(t, env, "", args...)
			require.Equal(t, 2, status, "stderr: %q", stderr)
			require.Empty(t, stdout)
			require.Contains(t, stderr, `debugger.yaml:2: keys[0]: missing field "action"`)
			require.Contains(t, stderr, `debugger.yaml:3: layout: unknown layout "huge"`)
		})
	}
}

// The startup commands of the configuration run first, as those of --init do, once the program is
// stopped at its entry and before the commands that are typed: the breakpoint that the first sets is
// the one that continue stops at, and the expression that the second displays is shown at the stop. A run
// with --exec has none of them, since its results are what its own commands make.
func TestStartupCommandsRun(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", attachProgram, 0o644)
	env := []string{"XDG_CONFIG_HOME=" + writeConfig(t, "startup:\n  - break 3\n  - display n\n"), "XDG_RUNTIME_DIR=" + runtimeDir(t)}

	stdout, stderr, status := runWithEnv(t, env, "continue\nquit\n", "--debug", "--no-tui", program)
	require.Equal(t, 0, status, "stdout: %q\nstderr: %q", stdout, stderr)
	require.Regexp(t, `(?m)^Entry, main \(\) at \S*prog\.b3:2\n2\t    var n = 1\n`, stdout)
	require.Regexp(t, `(?m)^Breakpoint 1 at \S*prog\.b3:3 \(main\)\n`, stdout)
	require.Regexp(t, `(?m)^Breakpoint 1, main \(\) at \S*prog\.b3:3\n3\t    print\(n\)\n1: n = 1\n`, stdout)

	stdout, stderr, status = runWithEnv(t, env, "", "--debug", "-x", "continue", program)
	require.Equal(t, 0, status, "stdout: %q\nstderr: %q", stdout, stderr)
	require.NotContains(t, stdout, "Breakpoint 1")
	require.Contains(t, stdout, "Program exited with code 0")
}
