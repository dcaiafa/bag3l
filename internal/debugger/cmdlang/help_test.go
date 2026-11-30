package cmdlang_test

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// update rewrites the golden files under testdata instead of comparing with
// them. After a deliberate change to the command table or to the help text:
//
//	go test ./internal/debugger/cmdlang -run 'TestHelp' -update
//
// and review the diff of testdata/ before committing it.
var update = flag.Bool("update", false, "rewrite the golden files in testdata instead of comparing")

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "no golden file: run the test with -update to create it")
	assert.Equal(t, string(want), got,
		"%s differs from the output; if the change is intended, run the test with -update", path)
}

func TestHelpTextGolden(t *testing.T) {
	checkGolden(t, "help.golden", cmdlang.HelpText())
}

// TestHelpForGolden freezes the long help of every command, in table order.
func TestHelpForGolden(t *testing.T) {
	var sb strings.Builder
	for i, spec := range cmdlang.Commands() {
		if i > 0 {
			sb.WriteString("\n" + strings.Repeat("-", 72) + "\n\n")
		}
		text, err := cmdlang.HelpFor(spec.Name)
		require.NoError(t, err, spec.Name)
		sb.WriteString(text)
	}
	checkGolden(t, "help_commands.golden", sb.String())
}

func TestHelpTextListsEveryCommand(t *testing.T) {
	text := cmdlang.HelpText()
	lines := strings.Split(text, "\n")

	for _, cat := range cmdlang.Categories() {
		assert.Contains(t, lines, cat.String(), "category heading")
	}
	for _, spec := range cmdlang.Commands() {
		found := false
		for i, line := range lines {
			if !strings.HasPrefix(line, "  "+spec.Usage) {
				continue
			}
			after := line[len("  "+spec.Usage):]
			if after != "" && after[0] != ' ' {
				continue // the usage of another command that starts the same way
			}

			// A usage too wide for its column is alone on its line, and the
			// short form and summary follow on the next.
			row := line
			if after == "" && i+1 < len(lines) {
				row = lines[i+1]
			}
			if !strings.HasSuffix(row, spec.Summary) {
				continue
			}
			found = true
			for _, short := range spec.Short {
				assert.Contains(t, row, "  "+short+" ", spec.Name)
			}
		}
		assert.True(t, found, "no row for %q", spec.Usage)
	}

	// The location forms of spec 15 close the text.
	for _, form := range []string{"N", "+N, -N", "FILE:N, FILE:N:C", "FUNC, PKG.FUNC", "*ADDR"} {
		found := false
		for _, line := range lines {
			if strings.HasPrefix(line, "  "+form+" ") {
				found = true
			}
		}
		assert.True(t, found, "no location form %q", form)
	}
	assert.Contains(t, text, "Locations (for break, clear, list and disassemble)")
}

// TestHelpTextFitsInTerminal checks that no line needs more than 80 columns,
// and that a usage too wide for its column does not push the summary out.
func TestHelpTextFitsInTerminal(t *testing.T) {
	for _, line := range strings.Split(cmdlang.HelpText(), "\n") {
		assert.LessOrEqual(t, len([]rune(line)), 80, "line too wide: %q", line)
	}
	for _, spec := range cmdlang.Commands() {
		assert.LessOrEqual(t, len([]rune(spec.Summary)), 46, "summary of %s", spec.Name)
	}
}

func TestHelpTextHasNoTrailingBlanks(t *testing.T) {
	for _, line := range strings.Split(cmdlang.HelpText(), "\n") {
		assert.Equal(t, strings.TrimRight(line, " "), line)
	}
	assert.True(t, strings.HasSuffix(cmdlang.HelpText(), "\n"))
}

func TestHelpFor(t *testing.T) {
	t.Run("resolves abbreviations", func(t *testing.T) {
		want, err := cmdlang.HelpFor("backtrace")
		require.NoError(t, err)
		for _, word := range []string{"bt", "back", "backtrace"} {
			got, err := cmdlang.HelpFor(word)
			require.NoError(t, err, word)
			assert.Equal(t, want, got, word)
		}
	})

	t.Run("content", func(t *testing.T) {
		text, err := cmdlang.HelpFor("next")
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(text, "usage: next [N]\nshort: n\n\n"))
		assert.Contains(t, text, "Step over a line, N times.")
		assert.Contains(t, text, "Examples:\n  next\n  n 3\n")
		assert.Contains(t, text, "An empty line repeats this command.")
		assert.NotContains(t, text, "Available only")
	})

	t.Run("notes", func(t *testing.T) {
		text, err := cmdlang.HelpFor("restart")
		require.NoError(t, err)
		assert.Contains(t, text, "Available only when the debugger launched the program (bag3l --debug).")

		text, err = cmdlang.HelpFor("reconnect")
		require.NoError(t, err)
		assert.Contains(t, text, "Available only when the debugger attached to the program (bag3l --debug-attach).")

		text, err = cmdlang.HelpFor("focus")
		require.NoError(t, err)
		assert.Contains(t, text, "Available only in the TUI, not in line mode.")
		assert.NotContains(t, text, "short:")

		text, err = cmdlang.HelpFor("pause")
		require.NoError(t, err)
		assert.NotContains(t, text, "An empty line repeats")
	})

	t.Run("typed errors", func(t *testing.T) {
		_, err := cmdlang.HelpFor("frob")
		var unknown *cmdlang.UnknownCommandError
		assert.ErrorAs(t, err, &unknown)

		_, err = cmdlang.HelpFor("ne")
		var ambiguous *cmdlang.AmbiguousCommandError
		require.ErrorAs(t, err, &ambiguous)
		assert.Equal(t, []string{"next", "nexti", "nexts"}, ambiguous.Candidates)
		assert.True(t, errors.Is(err, cmdlang.ErrAmbiguousCommand))
	})

	t.Run("the help command asks for what HelpFor gives", func(t *testing.T) {
		cmd, err := cmdlang.ParseLine("help bt")
		require.NoError(t, err)
		args, ok := cmd.Args.(cmdlang.HelpArgs)
		require.True(t, ok)
		_, err = cmdlang.HelpFor(args.Command)
		assert.NoError(t, err)
	})
}
