//go:build linux

package main_test

import (
	"os"
	"os/exec"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

// These tests run bag3l --docs at a real terminal. The command is the test binary itself (see
// docs_child_linux_test.go), since the binary that TestMain builds has no documentation.

// mouseOff is the sequence that ends the reports of the mouse that the viewer asks for.
const mouseOff = "\x1b[?1002l"

// However the viewer ends, the terminal is given back as it was (V20 of specs/docs-tui.md): the
// mode that it was in, the main screen and no mouse. A signal that ends the viewer is in the
// status, and a SIGQUIT is taken as any Go program takes it once the terminal is back.
func TestDocsGivesTheTerminalBack(t *testing.T) {
	t.Parallel()

	signal := func(sig syscall.Signal) func(p *atATerminal) {
		return func(p *atATerminal) {
			p.t.Helper()
			require.NoError(p.t, p.cmd.Process.Signal(sig))
		}
	}
	keys := func(keys string) func(p *atATerminal) {
		return func(p *atATerminal) {
			p.t.Helper()
			p.type_(keys)
		}
	}
	for _, tc := range []struct {
		name   string
		end    func(p *atATerminal)
		status int  // 0 where the user quit.
		fails  bool // Any status but 0 will do.
	}{
		{name: "q", end: keys("q")},
		{name: "Ctrl-C", end: keys("\x03")},
		{name: "SIGTERM", end: signal(syscall.SIGTERM), status: 128 + int(syscall.SIGTERM)},
		{name: "SIGINT", end: signal(syscall.SIGINT), status: 128 + int(syscall.SIGINT)},
		{name: "SIGHUP", end: signal(syscall.SIGHUP), status: 128 + int(syscall.SIGHUP)},
		{name: "SIGQUIT", end: signal(syscall.SIGQUIT), fails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command(os.Args[0])
			cmd.Env = append(os.Environ(), "BAG3L_DOCS_CHILD=1", "TERM=xterm-256color")
			p := startCmdAtATerminal(t, cmd, ptySize{Rows: 24, Cols: 80})

			p.await("Bag3l documentation")
			require.NotEqual(t, p.before, p.mode(), "raw while the viewer is up")

			tc.end(p)
			status := p.wait()
			if tc.fails {
				require.NotZero(t, status)
			} else {
				require.Equal(t, tc.status, status)
			}
			<-p.drained()
			require.Contains(t, p.out.String(), altScreenOff)
			require.Contains(t, p.out.String(), mouseOff)
			require.Equal(t, p.before, p.mode(), "the terminal is as it was")
			if !tc.fails {
				require.NotContains(t, p.out.String(), "Error:")
			}
		})
	}
}
