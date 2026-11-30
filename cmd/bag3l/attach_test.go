package main_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// attachProgram has a line to stop at, and prints what the debuggee is left to do when the
// debugger has gone.
const attachProgram = "func main() {\n\tvar n = 1\n\tprint(n)\n}\n"

// bag3l --debug-attach connects to a debuggee, and debugs it with the commands that are on its
// standard input, in line mode: it sets a breakpoint, runs to it, shows the stack, and
// quits, which lets the program go on, as it was to the debuggee that the debugger
// left. From a pipe there is no prompt, nobody to ask, and the output of the program is
// tagged.
func TestAttach(t *testing.T) {
	t.Parallel()

	program := writeFile(t, "prog.b3", attachProgram, 0o644)
	tokenFile := writeFile(t, "token", "an-agreed-token\n", 0o600)
	debuggee := start(t, "--debug-listen=0", "--debug-token-file="+tokenFile, program)
	addr, _ := debuggee.startup(t)

	attach := startWithInput(t, "break 3\ncontinue\nbt\nquit\n", "--debug-attach="+addr, "--token-file="+tokenFile)
	require.Equal(t, 0, attach.wait(t), "stderr: %q", attach.stderr.String())

	out := attach.stdout.String()
	require.Regexp(t, `(?m)^Entry, main \(\) at \S*prog\.b3:2\n2\t    var n = 1\n`, out)
	require.Regexp(t, `(?m)^Breakpoint 1 at \S*prog\.b3:3 \(main\)\n`, out)
	require.Regexp(t, `(?m)^Breakpoint 1, main \(\) at \S*prog\.b3:3\n3\t    print\(n\)\n`, out)
	require.Regexp(t, `(?m)^#0  main +\S*prog\.b3:3\n#1  <program>\n`, out)
	require.Contains(t, out, "Quit anyway? (y or n) [answered y; input is not a terminal]\n")
	require.NotContains(t, out, "(b3db)")
	require.Empty(t, attach.stderr.String())

	require.Equal(t, 0, debuggee.wait(t))
	require.Equal(t, "1\n", debuggee.stdout.String(), "the program went on when the debugger quit")
}

// A token that the debuggee does not accept ends the command with a message and a status
// that is not 0, without a session.
func TestAttachWrongToken(t *testing.T) {
	t.Parallel()

	program := writeFile(t, "prog.b3", attachProgram, 0o644)
	tokenFile := writeFile(t, "token", "an-agreed-token\n", 0o600)
	debuggee := start(t, "--debug-listen=0", "--debug-token-file="+tokenFile, program)
	addr, _ := debuggee.startup(t)

	attach := startWithInput(t, "bt\n", "--debug-attach="+addr, "--token=not-the-token")
	require.NotEqual(t, 0, attach.wait(t))
	require.Contains(t, attach.stderr.String(), "authentication failed")
	require.Empty(t, attach.stdout.String())
}
