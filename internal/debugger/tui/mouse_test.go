package tui_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// mousePane is a pane that wants the mouse: it keeps what the root model offers it.
type mousePane struct {
	*recorder
	events []tui.PaneMouse
}

func (m *mousePane) HandleMouse(ev tui.PaneMouse) tea.Cmd {
	m.events = append(m.events, ev)
	return nil
}

// recordMouse returns the factory of a pane that wants the mouse, and the pane.
func recordMouse(id tui.PaneID) (tui.PaneFactory, *mousePane) {
	m := &mousePane{recorder: &recorder{id: id}}
	return func(env *tui.Env) tui.Pane { m.env = env; return m }, m
}

// column returns the column of the cell where the text starts in the row of the screen.
func column(row, text string) int {
	return utf8.RuneCountInString(row[:strings.Index(row, text)])
}

// The mouse: a click on a pane, or on its title, focuses it; a click on the label of a tab brings
// the tab to the front; the wheel goes to the pane that is under the pointer and leaves the focus
// where it was; and none of it happens while an overlay is open, the terminal is too small to
// show the panes, or the mouse is off. What a pane makes of it is the pane's (MouseHandler).
func TestMouse(t *testing.T) {
	scr, err := tui.Arrange(tui.LayoutDefault, 120, 40)
	require.NoError(t, err)
	slotOf := func(id tui.PaneID) tui.Slot {
		i, ok := scr.SlotOf(id)
		require.True(t, ok)
		return scr.Slots()[i]
	}
	source, variables, stack, console := slotOf(tui.PaneSource), slotOf(tui.PaneVariables), slotOf(tui.PaneStack), slotOf(tui.PaneConsole)

	// The Variables pane is the one that wants the mouse. The Source pane, which has the focus to
	// start with, does not.
	newHarness := func(t *testing.T, cfg tui.Config) (*tuitest.Harness, *mousePane) {
		makeVariables, pane := recordMouse(tui.PaneVariables)
		cfg.Panes = map[tui.PaneID]tui.PaneFactory{tui.PaneVariables: makeVariables}
		return newStopped(t, cfg, 120, 40), pane
	}
	content := variables.Content()

	t.Run("click", func(t *testing.T) {
		h, pane := newHarness(t, tui.Config{})
		require.Equal(t, tui.PaneSource, h.App.Focus())

		// A click on the content focuses the pane and is offered to it, in the cells of its area.
		h.Click(content.X+3, content.Y+2)
		require.Equal(t, tui.PaneVariables, h.App.Focus())
		require.Equal(t, []tui.PaneMouse{{X: 3, Y: 2, Button: tea.MouseLeft}}, pane.events)

		// A click on the title, which is the top border, focuses the pane, and is not offered to it.
		h.Click(source.Rect.X+30, source.Rect.Y)
		require.Equal(t, tui.PaneSource, h.App.Focus())
		h.Click(variables.Rect.X+40, variables.Rect.Y)
		require.Equal(t, tui.PaneVariables, h.App.Focus())
		require.Len(t, pane.events, 1)

		// A click on the content of a pane that does not want the mouse focuses it too.
		h.Click(source.Content().X+5, source.Content().Y+5)
		require.Equal(t, tui.PaneSource, h.App.Focus())

		// The line between two panes is not a pane, and the other buttons, the release and the drag
		// are not clicks.
		h.Click(variables.Rect.X, content.Y+2)
		h.Send(tea.MouseClickMsg{X: content.X, Y: content.Y, Button: tea.MouseRight})
		h.Send(tea.MouseReleaseMsg{X: content.X, Y: content.Y, Button: tea.MouseLeft})
		h.Send(tea.MouseMotionMsg{X: content.X, Y: content.Y, Button: tea.MouseLeft})
		require.Equal(t, tui.PaneSource, h.App.Focus())
		require.Len(t, pane.events, 1)

		// A click ends the Command state, unless it is on the console.
		h.Key(":")
		h.Click(console.Content().X+2, console.Content().Y+1)
		require.Equal(t, tui.InputCommand, h.App.Input())
		h.Click(content.X+1, content.Y+1)
		require.Equal(t, tui.InputNormal, h.App.Input())
		require.Equal(t, tui.PaneVariables, h.App.Focus())
	})

	t.Run("tab", func(t *testing.T) {
		h, _ := newHarness(t, tui.Config{})
		require.Equal(t, tui.PaneStack, h.App.Front(tui.PaneStack))
		title := h.Line(stack.Rect.Y)
		for _, label := range []struct {
			text string
			pane tui.PaneID
		}{{"5 Coroutines", tui.PaneCoroutines}, {"6 Breakpoints", tui.PaneBreakpoints}, {"4 Stack", tui.PaneStack}} {
			h.Click(column(title, label.text)+2, stack.Rect.Y)
			require.Equal(t, label.pane, h.App.Focus(), label.text)
			require.Equal(t, label.pane, h.App.Front(tui.PaneStack), label.text)
			require.Contains(t, h.Line(stack.Content().Y), strings.TrimLeft(label.text, "0123456789 "), "the tab is drawn")
		}

		// The line between the labels, and after them, is the title too: it focuses the tab in front.
		h.Click(column(title, "5 Coroutines")+2, stack.Rect.Y)
		h.Click(content.X, content.Y)
		require.Equal(t, tui.PaneVariables, h.App.Focus())
		h.Click(stack.Rect.X+stack.Rect.W-4, stack.Rect.Y)
		require.Equal(t, tui.PaneCoroutines, h.App.Focus())
	})

	t.Run("wheel", func(t *testing.T) {
		h, pane := newHarness(t, tui.Config{})
		h.WheelDown(content.X+4, content.Y+1)
		h.WheelUp(content.X+5, content.Y+2)
		require.Equal(t, []tui.PaneMouse{
			{X: 4, Y: 1, Button: tea.MouseWheelDown, Delta: tui.WheelLines},
			{X: 5, Y: 2, Button: tea.MouseWheelUp, Delta: -tui.WheelLines},
		}, pane.events)
		require.Equal(t, tui.PaneSource, h.App.Focus(), "the wheel does not move the focus")

		// The pane under the pointer gets it whichever pane has the focus, and the Command state
		// goes on. The horizontal wheel is not offered.
		h.Key(":")
		h.WheelDown(content.X, content.Y)
		h.Send(tea.MouseWheelMsg{X: content.X, Y: content.Y, Button: tea.MouseWheelLeft})
		require.Len(t, pane.events, 3)
		require.Equal(t, tui.InputCommand, h.App.Input())
	})

	// While the help overlay or a question is open, the terminal is too small to show the panes, or
	// the mouse is off, the mouse does nothing: not the click, and not the wheel.
	for _, tt := range []struct {
		name  string
		cfg   tui.Config
		start func(h *tuitest.Harness)
		end   func(h *tuitest.Harness) // Makes the mouse work again, if it can.
	}{
		{"help is open", tui.Config{}, func(h *tuitest.Harness) { h.Key("?") }, func(h *tuitest.Harness) { h.Key("esc") }},
		{"a question is asked", tui.Config{}, func(h *tuitest.Harness) { h.Key("q") }, func(h *tuitest.Harness) { h.Key("n") }},
		{"the screen is too small", tui.Config{}, func(h *tuitest.Harness) { h.Resize(29, 7) }, func(h *tuitest.Harness) { h.Resize(120, 40) }},
		{"the mouse is off", tui.Config{NoMouse: true}, func(h *tuitest.Harness) {}, nil},
	} {
		t.Run("ignored when "+tt.name, func(t *testing.T) {
			h, pane := newHarness(t, tt.cfg)
			tt.start(h)
			h.Click(content.X+3, content.Y+2)
			h.WheelDown(content.X+3, content.Y+2)
			require.Equal(t, tui.PaneSource, h.App.Focus())
			require.Empty(t, pane.events)
			if tt.end == nil {
				require.Equal(t, tea.MouseModeNone, h.App.View().MouseMode, "the terminal is not asked for the mouse")
				return
			}
			tt.end(h)
			h.Click(content.X+3, content.Y+2)
			require.Equal(t, tui.PaneVariables, h.App.Focus(), "and it works again when that is over")
			require.Len(t, pane.events, 1)
			require.Equal(t, tea.MouseModeCellMotion, h.App.View().MouseMode, "the terminal is asked for the mouse")
		})
	}
}
