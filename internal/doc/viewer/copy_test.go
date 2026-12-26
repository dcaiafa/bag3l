package viewer

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCopyExample(t *testing.T) {
	const (
		name   = "var name = \"héllo\"\nprint(len(name))"
		report = "import \"str\"\n\n" +
			"var report = \"the quick brown fox jumps over the lazy dog\\nand keeps on running until dusk\\n\"\n\n" +
			"for line in str.lines(report) {\n  print(line)\n}"
		printed = "the quick brown fox jumps over the lazy dog\nand keeps on running until dusk"
	)

	for _, c := range []struct {
		on      string
		line    int    // Of the page of the guide at 80 columns.
		row     string // The line, without the spaces around it.
		copied  string // "" when there is nothing to copy.
		message string
	}{
		{"the program", 29, `var name = "héllo"`, name, "copied 36 bytes"},
		{"an output of one byte", 34, "6", "6", "copied 1 byte"},
		{"a blank line in the program", 43, "", report, "copied 156 bytes"},
		{"the last line of the program", 48, "}", report, "copied 156 bytes"},
		{"the output", 53, "and keeps on running until dusk", printed, "copied 75 bytes"},
		{"the line Output:", 50, "Output:", "", "no example here"},
		{"the blank line above the example", 41, "", "", "no example here"},
		{"the prose", 38, "A file is often read line by line. The function str.lines gives one line on", "", "no example here"},
		{"a heading", 36, "Lines at a time", "", "no example here"},
	} {
		t.Run(c.on, func(t *testing.T) {
			h := viewerOf(t, "guide", 80, 24)
			for range c.line {
				h.Press("j")
			}
			// Where the cursor is in the line does not matter.
			for _, key := range []string{"0", "$"} {
				h.Press(key)
				_, y, ok := h.Cursor()
				require.True(t, ok)
				require.Equal(t, c.row, strings.TrimSpace(h.Row(y)))

				h.Press("y")
				require.True(t, strings.HasPrefix(h.Status(), c.message+" "), "%q", h.Status())
			}
			if c.copied == "" {
				require.Empty(t, h.Clipboard())
				return
			}
			require.Equal(t, []string{c.copied, c.copied}, h.Clipboard())
		})
	}
}

func TestCopyKey(t *testing.T) {
	for _, c := range []struct{ on, open, key string }{
		{"a function", "str.replace", "str.replace"},
		{"a topic", "guide", "guide"},
		{"a section of a topic", "guide#patterns", "guide"},
		{"a package", "encoding/json", "encoding/json"},
		{"the builtins", "global", "global"},
		{"a type", "Str", "Str"},
	} {
		t.Run(c.on, func(t *testing.T) {
			h := viewerOf(t, c.open, 80, 24)
			h.Press("Y")
			require.Equal(t, []string{c.key}, h.Clipboard())
			require.True(t, strings.HasPrefix(h.Status(), "copied "+c.key+" "), "%q", h.Status())
		})
	}

	t.Run("the home page", func(t *testing.T) {
		h := viewerOf(t, "", 80, 24)
		h.Press("Y")
		require.Empty(t, h.Clipboard())
		require.True(t, strings.HasPrefix(h.Status(), "no key here "), "%q", h.Status())
	})
}
