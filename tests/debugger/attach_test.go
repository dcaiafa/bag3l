package debugger_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// attachProgram has a line to stop at, and prints what the debuggee is left to do when the
// debugger has gone.
const attachProgram = "func main() {\n\tvar n = 1\n\tprint(n)\n}\n"

// syncBuffer is what a process writes to, which the test reads while it runs.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// bag3l --debug-attach runs the commands of --exec once it is connected, as bag3l --debug does, and
// when they are done its input, which is empty, has ended: it detaches, and the program
// that it left stopped runs on to its end, without the breakpoint that it set.
func TestAttachExecDetaches(t *testing.T) {
	t.Parallel()
	dir, runtimeDir := shortTempDir(t), shortTempDir(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "prog.b3"), []byte(attachProgram), 0o644))
	tokenFile := filepath.Join(dir, "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte("an-agreed-token\n"), 0o600))
	addr := "unix:" + filepath.Join(dir, "sock")

	// The debuggee waits for the debugger to start its program.
	var stdout, stderr syncBuffer
	debuggee := exec.Command(bag3lBin, "--debug-listen="+addr, "--debug-token-file="+tokenFile, "prog.b3")
	debuggee.Dir = dir
	debuggee.Stdout, debuggee.Stderr = &stdout, &stderr
	require.NoError(t, debuggee.Start())
	var waitErr error
	ended := make(chan struct{})
	go func() {
		waitErr = debuggee.Wait()
		close(ended)
	}()
	t.Cleanup(func() {
		_ = debuggee.Process.Kill()
		<-ended
	})
	require.Eventually(t, func() bool { return strings.Contains(stderr.String(), "debugger listening on") },
		caseTimeout, 10*time.Millisecond, "the debuggee did not listen; it wrote %q", stderr.String())

	r := runCommand(t, dir, runtimeDir, "--debug-attach="+addr, "--token-file="+tokenFile, "-x", "break 3; continue; bt")
	require.Equal(t, 0, r.status, "stderr: %q", r.stderr)
	require.Empty(t, r.stderr)
	requireGolden(t, "testdata/attach.golden", strings.ReplaceAll(r.stdout, dir, "<dir>"))

	// The debuggee ends by itself, and the program ran on from the line it was stopped at.
	select {
	case <-ended:
		require.NoError(t, waitErr, "stderr: %q", stderr.String())
	case <-time.After(caseTimeout):
		t.Fatalf("the debuggee did not end after the debugger detached; it wrote %q", stdout.String())
	}
	require.Equal(t, "1\n", stdout.String())
}
