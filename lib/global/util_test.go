package global_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	libio "github.com/dcaiafa/bag3l/lib/io"
)

// runSubO is like btesting.RunSubO but normalizes trailing whitespace per line
// before comparing. This is needed for functions like print_table whose
// tabwriter output includes trailing spaces.
func runSubO(t *testing.T, name string, prog string, expectedOutput string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		t.Helper()
		output := btesting.Run(t, prog)
		expected := normalizeOutput(expectedOutput)
		actual := normalizeOutput(output)
		if actual != expected {
			t.Fatalf("Expected output:\n%v\nActual:\n%v", expected, actual)
		}
	})
}

var trailingSpaceRe = regexp.MustCompile(`(?m)(^\s+)|(\s+$)`)

func normalizeOutput(v string) string {
	return trailingSpaceRe.ReplaceAllString(v, "")
}

// runSubLog is like btesting.RunSubO but compares what the program writes to
// stdout and to stderr together, in the order it writes it. It is for the
// functions that log to stderr, such as probe.
func runSubLog(t *testing.T, name string, prog string, expectedOutput string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		t.Helper()
		out := &strings.Builder{}
		m := vm.NewVM(btesting.CompileSource(t, prog))
		libio.SetStdout(m, out)
		libio.SetStderr(m, out)
		err := m.Run(nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		expected := strings.Trim(expectedOutput, "\r\n\t ")
		actual := strings.Trim(out.String(), "\r\n\t ")
		if actual != expected {
			t.Fatalf("Expected output:\n%v\nActual:\n%v", expected, actual)
		}
	})
}
