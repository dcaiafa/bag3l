package viewer

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/tuikit/tuikittest"
	"github.com/stretchr/testify/require"
)

// The messages of Bubble Tea that are values of unexported types, which the
// harness tells by their type.
var (
	harnessSetClipboardType = reflect.TypeOf(tea.SetClipboard("")())
	harnessClearScreenType  = reflect.TypeOf(tea.ClearScreen())
)

// harness drives a Viewer on the goroutine of the test, with no terminal and no
// program: it plays the part of the Bubble Tea runtime. It gives the viewer a
// message, runs the command that comes back, and then checks that the frame has
// the size of the screen. It is for one test.
type harness struct {
	// Viewer is the viewer that is driven, for what a test cannot do with keys.
	Viewer *Viewer
	// TB is the test that fails when a step does. A subtest that goes on with a
	// harness of its parent sets it.
	TB testing.TB

	width, height int // The size of the screen.
	clipboard     []string
	quit          bool
}

// newHarness makes a viewer, runs what Init returns, and sends it the size of a
// screen of w by h cells.
func newHarness(t *testing.T, cfg Config, w, h int) *harness {
	t.Helper()
	hn := &harness{Viewer: New(cfg), TB: t}
	hn.run(hn.Viewer.Init())
	hn.Resize(w, h)
	return hn
}

// Send gives the viewer a message, for those that no other method makes, and
// runs the command that it returns.
func (h *harness) Send(msg tea.Msg) {
	h.TB.Helper()
	_, cmd := h.Viewer.Update(msg)
	h.run(cmd)
	h.checkFrame()
}

// Press presses the keys one after the other, named as tuikittest.ParseKey takes
// them: h.Press("j", "ctrl+d", "enter").
func (h *harness) Press(keys ...string) {
	h.TB.Helper()
	for _, name := range keys {
		h.Send(tuikittest.ParseKey(name))
	}
}

// Type types the text, a key for each character.
func (h *harness) Type(text string) {
	h.TB.Helper()
	for _, key := range tuikittest.TypedKeys(text) {
		h.Send(key)
	}
}

// Paste pastes the text, as the paste of the terminal does.
func (h *harness) Paste(text string) {
	h.TB.Helper()
	h.Send(tea.PasteMsg{Content: text})
}

// Click presses the left button of the mouse on the cell (x, y) of the screen.
func (h *harness) Click(x, y int) {
	h.TB.Helper()
	h.Send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// Wheel turns the wheel of the mouse one step, over the first row of the window.
func (h *harness) Wheel(up bool) {
	h.TB.Helper()
	button := tea.MouseWheelDown
	if up {
		button = tea.MouseWheelUp
	}
	h.Send(tea.MouseWheelMsg{X: 0, Y: 1, Button: button})
}

// Resize changes the size of the screen.
func (h *harness) Resize(w, hh int) {
	h.TB.Helper()
	h.width, h.height = w, hh
	h.Send(tea.WindowSizeMsg{Width: w, Height: hh})
}

// Frame returns the screen as plain text: its rows, each as wide as the screen,
// joined with "\n".
func (h *harness) Frame() string {
	return ansi.Strip(h.Raw())
}

// Raw returns the screen as the viewer draws it, with its escape sequences.
func (h *harness) Raw() string {
	return h.Viewer.View().Content
}

// Row returns the row y of Frame, and fails the test when there is none.
func (h *harness) Row(y int) string {
	h.TB.Helper()
	rows := strings.Split(h.Frame(), "\n")
	require.True(h.TB, y >= 0 && y < len(rows), "the screen has no row %d", y)
	return rows[y]
}

// Status returns the status line, the last row of Frame, with its spaces.
func (h *harness) Status() string {
	h.TB.Helper()
	return h.Row(h.height - 1)
}

// Cursor returns where the viewer puts the cursor of the terminal, and false
// when it hides it.
func (h *harness) Cursor() (x, y int, ok bool) {
	c := h.Viewer.View().Cursor
	if c == nil {
		return 0, 0, false
	}
	return c.Position.X, c.Position.Y, true
}

// Clipboard returns the texts that the viewer asked the terminal to copy, in the
// order that it asked.
func (h *harness) Clipboard() []string {
	return slices.Clone(h.clipboard)
}

// Quit reports whether the viewer has asked to end the program.
func (h *harness) Quit() bool {
	return h.quit
}

// FindText returns the cell of the screen where text first is, going by rows,
// and fails the test when it is nowhere. A text that is over two rows is not
// found.
func (h *harness) FindText(text string) (x, y int) {
	h.TB.Helper()
	frame := h.Frame()
	for row, line := range strings.Split(frame, "\n") {
		before, _, found := strings.Cut(line, text)
		if found {
			return ansi.StringWidth(before), row
		}
	}
	h.TB.Fatalf("the screen does not have %q:\n%s", text, frame)
	return 0, 0
}

// run does what the runtime does with a command. A message that the harness does
// not know fails the test.
func (h *harness) run(cmd tea.Cmd) {
	h.TB.Helper()
	if cmd == nil {
		return
	}
	msg := cmd()
	switch msg.(type) {
	case nil:
		return
	case tea.QuitMsg:
		h.quit = true
		return
	case tea.SuspendMsg:
		return
	}
	switch reflect.TypeOf(msg) {
	case harnessSetClipboardType:
		h.clipboard = append(h.clipboard, reflect.ValueOf(msg).String())
	case harnessClearScreenType: // There is no terminal to clear.
	default:
		h.TB.Fatalf("a command returned a message that the harness does not know: %T", msg)
	}
}

// checkFrame fails the test when the frame does not have a row for each of the
// screen, each as wide as it. A screen with no cells has an empty frame.
func (h *harness) checkFrame() {
	h.TB.Helper()
	content := h.Raw()
	if h.width <= 0 || h.height <= 0 {
		require.Empty(h.TB, content, "a screen of %dx%d", h.width, h.height)
		return
	}
	rows := strings.Split(content, "\n")
	require.Len(h.TB, rows, h.height, "the rows of a screen of %dx%d", h.width, h.height)
	for i, row := range rows {
		require.Equal(h.TB, h.width, ansi.StringWidth(row), "the width of row %d: %q", i, row)
	}
}
