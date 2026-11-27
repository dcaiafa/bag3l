package vm_test

import (
	"os/exec"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The interpreter checks for an interrupt before every instruction. That check
// costs one atomic load and one compare only if the compiler inlines it into the
// interpreter loop; as a call it costs about 13 instructions more per VM
// instruction (spike S2). This test runs the compiler and checks that
// processInterrupt, the fast path, is inlinable and is inlined.
func TestProcessInterruptFastPathInlines(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the compiler")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go tool is not available")
	}

	// go test runs the test in the package directory. Instrumentation makes
	// the check too expensive to inline, and what matters is the ordinary
	// build, so it is turned off explicitly: flags given here override a
	// GOFLAGS that asks for it.
	cmd := exec.Command(goTool, "build", "-race=false", "-msan=false", "-asan=false",
		"-gcflags=-m=2", ".")
	out, err := cmd.CombinedOutput()
	output := string(out)
	require.NoError(t, err, "go build failed:\n%s", output)

	var relevant []string
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "processInterrupt") {
			relevant = append(relevant, line)
		}
	}
	diagnostics := strings.Join(relevant, "\n")

	// The trailing space keeps "processInterruptSlow" from satisfying the check.
	require.Contains(t, output, "can inline (*VM).processInterrupt ",
		"processInterrupt is no longer inlinable; compiler output about it:\n%s", diagnostics)

	// \b: "inlining call to (*VM).processInterruptSlow" does not count.
	require.Regexp(t, regexp.MustCompile(`inlining call to \(\*VM\)\.processInterrupt\b`), output,
		"processInterrupt is not inlined into the interpreter loop; compiler output about it:\n%s", diagnostics)
}

// dbg must stay the last field of VM: the interpreter loop reads co and
// interrupt on every instruction, and a field added before them would move them
// (spike S2).
func TestDebuggerIsLastFieldOfVM(t *testing.T) {
	typ := reflect.TypeOf((*vm.VM)(nil)).Elem()
	last := typ.Field(typ.NumField() - 1)
	require.Equal(t, "dbg", last.Name)
}
