package tui_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// sourceExtrasPicker makes the application with the real Source pane on the five files of the program, the first
// of which is shown.
func sourceExtrasPicker(t *testing.T) *tuitest.Harness {
	t.Helper()
	h := sourceNew(t, 100, 24, sourceText, 8)
	for _, path := range []string{"lib/util.b3", "lib/utils/strutil.b3", "examples/main.b3", "docs/Readme.b3"} {
		h.Session.SetSource(path, "// "+path+"\nvar x = 1\n")
	}
	return h
}

// sourcePickerRows returns the rows of the Source pane that the picker draws, without the spaces at the right: the
// line that counts the files, and then the files.
func sourcePickerRows(t *testing.T, h *tuitest.Harness) []string {
	t.Helper()
	content := sourceContent(t, 100, 24)
	var rows []string
	for y := range content.H {
		line := []rune(h.Line(content.Y + y))
		row := strings.TrimRight(string(line[content.X:content.X+content.W]), " ")
		if row == "" {
			break
		}
		rows = append(rows, row)
	}
	return rows
}

// "gf" opens a prompt on the console line and lists the files of the program in the pane: each character that is typed
// narrows the list to the files that have the characters in that order, the best first, and Enter opens the
// first. Esc leaves things as they were; text that no file matches is said, and the prompt stays.
func TestSourceExtrasPicker(t *testing.T) {
	h := sourceExtrasPicker(t)
	reads := func() int { return len(h.Session.CallsOf("SourceText")) }
	require.Equal(t, 1, reads())

	h.Key("g", "f")
	require.Equal(t, tui.InputPrompt, h.App.Input())
	require.Contains(t, h.Line(24-4), "open file: ")
	require.Equal(t, []string{
		"open a file: 5 files",
		" › examples/wc.b3",
		"   lib/util.b3",
		"   lib/utils/strutil.b3",
		"   examples/main.b3",
		"   docs/Readme.b3",
	}, sourcePickerRows(t, h), "the files, in the order that the session has them")

	// "ut" is in two paths, and in lib/util.b3 it starts the name of the file, which makes it the better.
	h.Type("ut")
	require.Equal(t, []string{
		"open a file: 2 of 5 files match",
		" › lib/util.b3",
		"   lib/utils/strutil.b3",
	}, sourcePickerRows(t, h))
	h.Key("enter")
	require.Equal(t, tui.InputNormal, h.App.Input())
	require.Contains(t, h.Line(0), "Source  lib/util.b3")
	require.Equal(t, 2, reads(), "the file was read")
	require.Equal(t, 1, sourceCursor(t, h))

	// The characters need not be next to each other, and a capital makes the case count.
	h.Key("g", "f")
	h.Type("rdme")
	require.Equal(t, []string{"open a file: 1 of 5 files match", " › docs/Readme.b3"}, sourcePickerRows(t, h))
	h.Type("X")
	require.Equal(t, []string{"open a file: 0 of 5 files match", "   no file matches"}, sourcePickerRows(t, h))
	h.Key("backspace")
	h.Key("enter")
	require.Contains(t, h.Line(0), "Source  docs/Readme.b3")
	h.Key("g", "f")
	h.Type("R")
	require.Len(t, sourcePickerRows(t, h), 2, "only the file that has a capital R")
	h.Key("esc")
	require.Contains(t, h.Line(0), "Source  docs/Readme.b3")

	// Text that matches nothing is said, and the prompt is back with the text; Esc closes it.
	h.Key("g", "f")
	h.Type("zzz")
	h.Key("enter")
	require.Contains(t, h.Status(), "no file matches zzz")
	require.Equal(t, tui.InputPrompt, h.App.Input())
	require.Contains(t, h.Line(24-4), "open file: zzz")
	h.Key("esc")
	require.Equal(t, tui.InputNormal, h.App.Input())
	require.Contains(t, h.Line(0), "Source  docs/Readme.b3")

	// With nothing typed there is nothing to choose, and the file that is shown stays.
	reads0 := reads()
	h.Key("g", "f")
	h.Key("enter")
	require.Equal(t, tui.InputNormal, h.App.Input())
	require.Contains(t, h.Line(0), "Source  docs/Readme.b3")
	require.Equal(t, reads0, reads())

	// A click ends the prompt, as it does for any prompt, and is not taken for a click on the lines that the list
	// covers, where one in the gutter would set a breakpoint. The next click is the pane's again.
	content := sourceContent(t, 100, 24)
	h.Key("g", "f")
	h.Click(content.X+1, content.Y+1)
	require.Equal(t, tui.InputNormal, h.App.Input())
	require.Empty(t, h.Session.CallsOf("AddSourceBreakpoint"))
	require.Contains(t, h.Line(0), "Source  docs/Readme.b3")
	require.NotContains(t, h.Frame(), "open a file")
	h.Click(content.X+1, content.Y+1)
	require.Len(t, h.Session.CallsOf("AddSourceBreakpoint"), 1)

	// The paths are the debuggee's: what is in them does not reach the screen.
	h.Session.SetSource("evil\x1b]0;pwned\x07/a.b3", "var x = 1\n")
	h.Key("g", "f")
	h.Type("evil")
	require.NotContains(t, h.Styled(), "pwned")
	require.Contains(t, sourcePickerRows(t, h)[1], "evil/a.b3")
}
