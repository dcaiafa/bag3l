package viewer

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// requireGolden requires got to be the content of the golden file testdata/name,
// or writes it there with -update. The file is read before it is committed, as a
// reader at a terminal would read it.
//
// The rows of a frame are as wide as the screen, so most lines of a golden file
// end in spaces. They are what the terminal gets: an editor that removes them
// when it saves a file breaks the test.
func requireGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "run the test with -update to make the golden file")
	require.Equal(t, string(want), got)
}

// framesCursor returns the line of a golden file that says where the cursor of
// the terminal is.
func framesCursor(h *harness) string {
	x, y, ok := h.Cursor()
	if !ok {
		return "cursor: hidden"
	}
	return fmt.Sprintf("cursor: %d,%d", x, y)
}

// framesSGR matches the sequence that sets the attributes of the cells after it.
var framesSGR = regexp.MustCompile("\x1b\\[([0-9;:]*)m")

// requireNoColor requires that no sequence of raw sets a color.
func requireNoColor(t *testing.T, raw string) {
	t.Helper()
	sequences := framesSGR.FindAllStringSubmatch(raw, -1)
	require.NotEmpty(t, sequences, "the attributes are kept without colors")
	for _, m := range sequences {
		for _, param := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ';' || r == ':' }) {
			n, err := strconv.Atoi(param)
			require.NoError(t, err)
			// The colors of the text and of the background, the bright ones, and
			// that of the underline.
			colored := n >= 30 && n <= 49 || n >= 90 && n <= 107 || n == 58
			require.False(t, colored, "%q sets a color", m[0])
		}
	}
}

// TestFrames compares whole frames of the viewer with their golden files, so
// that a change of how it looks is seen in a diff (section 11 of
// specs/docs-tui.md). A frame is kept as plain text, but for those that are
// about the looks, which are kept with their escape sequences.
func TestFrames(t *testing.T) {
	type size struct{ w, h int }
	normal := size{80, 24}
	all := []size{normal, {120, 40}, {40, 12}}

	// On the page of str.replace, the cursor on a type of a signature.
	onType := func(h *harness) { viewerTabTo(h, "Regex") }

	cases := []struct {
		name  string
		key   string
		sizes []size           // With more than one, the size is in the name.
		do    func(h *harness) // What is done after the page is open, or nil.
		raw   bool             // Keep the escape sequences.
		color bool
	}{
		{name: "function", key: "str.replace", sizes: all, do: onType},
		{name: "package", key: "str", sizes: all},
		{name: "topic", key: "guide", sizes: all},
		{name: "section", key: "guide#patterns", sizes: all},
		{name: "home", sizes: all},
		{name: "search", key: "str.replace", sizes: all, do: func(h *harness) {
			h.Press("s")
			h.Type("replace")
		}},
		{name: "outline", key: "guide#patterns", sizes: all, do: func(h *harness) { h.Press("o") }},
		{name: "help", key: "str.replace", sizes: all, do: func(h *harness) { h.Press("?") }},
		{name: "search_suggestions", key: "str.replace", sizes: []size{normal}, do: func(h *harness) {
			h.Press("s")
			h.Type("eecode")
		}},
		{name: "find", key: "str.replace", sizes: []size{normal}, do: func(h *harness) {
			h.Press("/")
			h.Type("replace")
		}},
		{name: "function_color", key: "str.replace", sizes: []size{normal}, do: onType, raw: true, color: true},
		{name: "function_no_color", key: "str.replace", sizes: []size{normal}, do: onType, raw: true},
	}
	for _, c := range cases {
		for _, s := range c.sizes {
			name := c.name
			if len(c.sizes) > 1 {
				name = fmt.Sprintf("%s_%dx%d", c.name, s.w, s.h)
			}
			t.Run(name, func(t *testing.T) {
				h := newHarness(t, Config{Docs: fixtureDocs(), Key: c.key, Colors: c.color}, s.w, s.h)
				if c.do != nil {
					c.do(h)
				}
				frame := h.Frame()
				if c.raw {
					frame = h.Raw()
					if !c.color {
						requireNoColor(t, frame)
					}
				}
				requireGolden(t, name+".golden", frame+"\n"+framesCursor(h)+"\n")
			})
		}
	}
}
