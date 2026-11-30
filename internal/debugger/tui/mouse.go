package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// This file is the part of the root model that handles the mouse (spec 16.3, "Mouse"). The root
// model makes the hit test, since it knows the layout, the tab that is in front in each slot and
// the zoom; what a pane does with a click on its content, or with the wheel, is the pane's
// (MouseHandler).

// onMouse handles a mouse message. It acts on two: a press of the left button, and a step of the
// wheel up or down; the release, the drag, the other buttons and the horizontal wheel are dropped.
// Nothing is acted on while the mouse is off (Config.NoMouse), while the help overlay or a
// question is open (the overlays have the input, and the mouse is for what is behind them), and
// while the terminal is too small to show anything.
func (a *App) onMouse(msg tea.MouseMsg) tea.Cmd {
	if a.noMouse || a.help != nil || a.confirm != nil {
		return nil
	}
	scr := a.current()
	if scr.Class() == SizeTooSmall {
		return nil
	}
	m := msg.Mouse()
	switch msg.(type) {
	case tea.MouseClickMsg:
		if m.Button == tea.MouseLeft {
			return a.click(scr, m.X, m.Y)
		}
	case tea.MouseWheelMsg:
		if m.Button == tea.MouseWheelUp || m.Button == tea.MouseWheelDown {
			return a.wheel(scr, m.X, m.Y, m.Button)
		}
	}
	return nil
}

// click handles a press of the left button on the cell (x, y) of the screen scr. On the title row
// of a slot it gives the focus to the pane that the title is of, which is the tab whose label is
// under the pointer, or else the tab in front, and brings that tab to the front. On the content of
// a slot it gives the focus to the pane in front and offers the click to it. A click on anything
// else (a border, the status bar) is not a click on a pane, and does nothing.
//
// The title row of a slot is its top row: the row between two slots is the bottom border of the
// one above and the title of the one below, and a click on it is on the title.
func (a *App) click(scr *Screen, x, y int) tea.Cmd {
	for i, slot := range scr.Slots() {
		if !slot.Focusable() {
			continue
		}
		switch {
		case y == slot.Rect.Y && x > slot.Rect.X && x < slot.Rect.X+slot.Rect.W-1:
			return a.clicked(slot, a.titleAt(scr, i, x))
		case slot.Content().Contains(x, y):
			pane := a.frontOf(slot)
			cancelled := a.clicked(slot, pane)
			area := paneArea(slot)
			if !area.Contains(x, y) {
				return cancelled // The console line is the root's: the focus is all that the click was for.
			}
			return tea.Batch(cancelled, a.offer(pane, PaneMouse{X: x - area.X, Y: y - area.Y, Button: tea.MouseLeft}))
		}
	}
	return nil
}

// titleAt returns the pane that the title row of the slot i of the screen has at the column x: the
// tab whose label is there, or else the pane in front, for a click on the line between the labels.
func (a *App) titleAt(scr *Screen, i, x int) PaneID {
	front := a.frontOf(scr.Slots()[i])
	tabs := scr.Tabs(i, front, func(id PaneID) string { return a.panes[id].Title() })
	for _, t := range tabs {
		if x >= t.X && x < t.X+t.W {
			return t.Pane
		}
	}
	return front
}

// clicked gives the focus to the pane that a click was on, in the slot, and brings its tab to the
// front. A click outside the console ends the Command state and the one-shot prompt, as Esc does
// (and the pane that asked for the prompt is told: it returns the command that does), and the part
// of a key sequence that was typed is given up: the focus moves by other means than keys.
func (a *App) clicked(slot Slot, pane PaneID) tea.Cmd {
	var cancelled tea.Cmd
	if a.input != InputNormal && !slices.Contains(slot.Panes, PaneConsole) {
		cancelled = a.cancelLine()
	}
	a.parser.Reset()
	a.focusPane(pane)
	a.syncFocus() // The pane knows that it has the focus when it gets the click.
	return cancelled
}

// wheel handles a step of the wheel on the cell (x, y) of the screen scr: the pane that is under
// the pointer is offered it, and scrolls. The focus does not move, and the Command state does not
// end.
func (a *App) wheel(scr *Screen, x, y int, button tea.MouseButton) tea.Cmd {
	for _, slot := range scr.Slots() {
		if !slot.Focusable() || !slot.Content().Contains(x, y) {
			continue
		}
		area := paneArea(slot)
		if area.Empty() {
			return nil
		}
		delta := WheelLines
		if button == tea.MouseWheelUp {
			delta = -WheelLines
		}
		// The console line, under the pointer, counts as the last row of the scrollback.
		row := min(y-area.Y, area.H-1)
		return a.offer(a.frontOf(slot), PaneMouse{X: x - area.X, Y: row, Button: button, Delta: delta})
	}
	return nil
}

// paneArea returns the cells of the slot that its panes draw in: the content area, less the
// console line, which is the last row of the slot of the console and is the root's (see pushSizes).
func paneArea(slot Slot) Rect {
	area := slot.Content()
	if slices.Contains(slot.Panes, PaneConsole) {
		area.H = max(area.H-1, 0)
	}
	return area
}

// offer gives a mouse event to the pane, if the pane wants it.
func (a *App) offer(pane PaneID, ev PaneMouse) tea.Cmd {
	h, ok := a.panes[pane].(MouseHandler)
	if !ok {
		return nil
	}
	return h.HandleMouse(ev)
}
