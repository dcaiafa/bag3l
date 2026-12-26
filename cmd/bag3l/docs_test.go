package main

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/docdata"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// These tests are of the command of --docs (section 11 of specs/docs-tui.md, "The command"): the
// flag, and what runDocs does without taking the terminal. main is run by doc_main_test.go, and
// the viewer at a terminal by docs_linux_test.go.

// The command takes an optional key and nothing else: not --doc-get or --doc-search, which the
// error names first, not another system flag, and not a second argument.
func TestDocsFlagsAreChecked(t *testing.T) {
	tests := []struct {
		name string
		args []string
		err  string // "" when the command line is right.
	}{
		{"alone", []string{"--docs"}, ""},
		{"a key", []string{"--docs", "str.to_upper"}, ""},
		{"an empty key", []string{"--docs", ""}, ""},
		{"two keys", []string{"--docs", "str", "file"},
			`--docs takes one key: unexpected argument "file"`},
		{"three keys", []string{"--docs", "str", "file", "all"},
			`--docs takes one key: unexpected argument "file"`},
		{"get", []string{"--docs", "--doc-get", "print"},
			"--doc-get cannot be used with --docs"},
		{"search before it", []string{"--doc-search", "x", "--docs"},
			"--doc-search cannot be used with --docs"},
		{"get and search", []string{"--docs", "--doc-search", "x", "--doc-get", "print"},
			"--doc-get cannot be used with --docs"},
		{"code", []string{"--docs", "-c", "print(1)"},
			"-c cannot be used with --docs"},
		{"a profile", []string{"-p", "cpu.prof", "--docs"},
			"-p cannot be used with --docs"},
		{"the debugger", []string{"--docs", "--debug"},
			"--debug cannot be used with --docs"},
		{"the flags of a debuggee", []string{"--docs", "--debug-listen=0"},
			"--debug-listen cannot be used with --docs"},
		// The flags end at the first argument, so what follows the key is another argument.
		{"a flag after the key", []string{"--docs", "str", "--debug"},
			`--docs takes one key: unexpected argument "--debug"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			flags, sysFlags, rest := docTestFlags(t, tt.args...)

			require.True(t, flags.Requested())
			require.True(t, flags.Browse())
			err := flags.Validate(sysFlags, rest)
			if tt.err == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tt.err)
		})
	}
}

// --docs is a flag with no value, as --debug is: one that is set to false asks for nothing, and
// the other flags of the documentation do not ask for the viewer.
func TestDocsNotRequested(t *testing.T) {
	flags, _, _ := docTestFlags(t, "--docs=false")
	require.False(t, flags.Requested())
	require.False(t, flags.Browse())

	flags, _, _ = docTestFlags(t, "--doc-get", "print")
	require.False(t, flags.Browse())
}

// The key of runDocs is the argument of the command line, and there is none when there is no
// argument. NO_COLOR takes the colors away when it is set and not empty. Terminal is not checked:
// it is that of wherever the test runs.
func TestDocsViewerConfig(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		noColor string
		key     string
		want    bool // NoColor.
	}{
		{"no key", []string{"--docs"}, "", "", false},
		{"a key", []string{"--docs", "str.to_upper"}, "", "str.to_upper", false},
		{"no color", []string{"--docs"}, "yes", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// An empty NO_COLOR is as none, and Setenv puts the variable back as it was.
			t.Setenv("NO_COLOR", tt.noColor)
			flags, _, rest := docTestFlags(t, tt.args...)

			cfg := flags.ViewerConfig(rest)

			require.Equal(t, tt.key, cfg.Key)
			require.Equal(t, tt.want, cfg.NoColor)
			require.Equal(t, os.Stderr, cfg.Stderr)
			require.NotNil(t, cfg.Load)
		})
	}
}

// Without a terminal there is nothing to show the viewer on: status 2 and the message, before the
// documentation is loaded.
func TestDocsNeedsATerminal(t *testing.T) {
	var stderr bytes.Buffer

	status := runDocs(docsConfig{
		Load: func() (*model.Docs, error) {
			t.Error("the documentation was loaded")
			return nil, docdata.ErrNoDocs
		},
		Stderr: &stderr,
	})

	require.Equal(t, 2, status)
	require.Equal(t, "Error: --docs needs a terminal; use --doc-get or --doc-search\n", stderr.String())
}

// A documentation that cannot be had ends the command with status 2 and the message of runDoc,
// before the terminal is touched.
func TestDocsLoadFails(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		stderr string
	}{
		{"no documentation", docdata.ErrNoDocs,
			"bag3l was built without documentation; build it with \"make build\"\n"},
		{"any other error", errors.New("docs.json.gz: unexpected EOF"),
			"Error: docs.json.gz: unexpected EOF\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer

			status := runDocs(docsConfig{
				Load:     func() (*model.Docs, error) { return nil, tt.err },
				Terminal: true,
				Stderr:   &stderr,
			})

			require.Equal(t, 2, status)
			require.Equal(t, tt.stderr, stderr.String())
		})
	}
}
