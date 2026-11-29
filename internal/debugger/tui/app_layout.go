package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// This file is the part of the root model that is about where things are: the layout placed on the
// terminal, the focus, the tab that is in front in each slot of tabs, and the zoom.

// current returns the screen that is drawn: the zoomed one while the screen is zoomed.
func (a *App) current() *Screen {
	if a.zoomed {
		return a.zscreen
	}
	return a.screen
}

// relayout places the layout on the terminal again, after a resize or a change of layout, keeps
// the focus and the zoom on what is still on the screen, and gives the panes their sizes. A size
// class groups the panes in other slots (Watch is a slot of its own at full size, and a tab of the
// Stack slot when the layout is stacked), so what the user had of the earlier grouping is checked
// against the new one: the focus is on a pane that the layout has, which is in front of its slot,
// and a zoom is kept only if its slot holds the focus.
func (a *App) relayout() {
	scr, err := Arrange(a.layout, a.w, a.h)
	if err != nil {
		return // The name of the layout was checked when it was set.
	}
	a.screen = scr
	if scr.Class() != SizeTooSmall && scr.Number(a.focus) == 0 {
		a.focus = scr.Panes()[0]
	}
	if a.zoomed {
		i, ok := scr.SlotOf(a.zoomPane)
		if ok && scr.Slots()[i].Focusable() && slices.Contains(scr.Slots()[i].Panes, a.focus) {
			a.zscreen = scr.Zoom(i)
		} else {
			a.zoomed = false
		}
	}
	a.showFocus()
	a.pushSizes()
}

// pushSizes gives each pane that is in a slot of the screen the size of the content area of the
// slot, and tells it only when it changed. The panes of the slot of the console have one row less:
// the last is the console line.
func (a *App) pushSizes() {
	for _, slot := range a.current().Slots() {
		if !slot.Focusable() {
			continue
		}
		c := slot.Content()
		h := c.H
		if slices.Contains(slot.Panes, PaneConsole) {
			h--
		}
		size := [2]int{c.W, max(h, 0)}
		for _, id := range slot.Panes {
			if a.sizes[id] != size {
				a.sizes[id] = size
				a.panes[id].SetSize(size[0], size[1])
			}
		}
		if slices.Contains(slot.Panes, PaneConsole) {
			a.consoleW = c.W
			a.fitLine()
		}
	}
}

// fitLine gives the console line the width that is left for the text, after the space before the
// label and the label, which is cut if it takes more than half of the line: a long label (a
// prompt that a pane asked for) must not push the text, and the cursor with it, out of the slot.
func (a *App) fitLine() {
	a.line.fit(a.consoleW - 1)
}

// setLayout changes the layout to the one called name, which must be one of LayoutNames.
func (a *App) setLayout(name string) error {
	_, err := Arrange(name, a.w, a.h)
	if err != nil {
		return err
	}
	a.useLayout(name)
	return nil
}

// useLayout changes the layout to name, which is known to be one of them.
func (a *App) useLayout(name string) {
	a.layout = name
	a.relayout()
}

// frontOf returns the pane that is in front in the slot: the one that was last given the focus,
// or the first. The Command state shows the console, and what it shows is not kept: the slot of the
// console goes back to the pane that was in front when the state ends.
func (a *App) frontOf(slot Slot) PaneID {
	if a.input == InputCommand && slices.Contains(slot.Panes, PaneConsole) {
		return PaneConsole
	}
	front, ok := a.front[slot.Panes[0]]
	if ok && slices.Contains(slot.Panes, front) {
		return front
	}
	return slot.Panes[0]
}

// effectiveFocus returns the pane that is drawn as the one that has the focus: the console in the
// Command state, and the focused pane otherwise.
func (a *App) effectiveFocus() PaneID {
	if a.input == InputCommand {
		return PaneConsole
	}
	return a.focus
}

// syncFocus tells the panes that the focus moved.
func (a *App) syncFocus() {
	focus := a.effectiveFocus()
	if focus == a.pushed {
		return
	}
	if a.pushed != "" {
		a.panes[a.pushed].SetFocused(false)
	}
	a.panes[focus].SetFocused(true)
	a.pushed = focus
}

// sentArea is where a pane is on the screen, as the root last told it with an AreaMsg.
type sentArea struct {
	visible bool
	w, h    int
}

// fronts returns the panes that are drawn: the front of each slot of the screen that is drawn (the
// zoomed one, while the screen is zoomed).
func (a *App) fronts() []PaneID {
	fronts := make([]PaneID, 0, 8)
	for _, slot := range a.current().Slots() {
		if slot.Focusable() {
			fronts = append(fronts, a.frontOf(slot))
		}
	}
	return fronts
}

// isVisible reports whether the pane is drawn now: Env.Visible.
func (a *App) isVisible(id PaneID) bool {
	return a.screen != nil && slices.Contains(a.fronts(), id)
}

// syncAreas tells each pane that became visible or hidden, or is visible and has another size, with
// an AreaMsg, after the messages of the root have been handled: SetSize and SetFocused were called
// already. A pane is visible if it is the front of a slot of the screen that is drawn (the zoomed
// one, while the screen is zoomed). It returns the commands that the panes made of it.
func (a *App) syncAreas() tea.Cmd {
	fronts := a.fronts()
	var cmds []tea.Cmd
	for _, id := range focusablePanes {
		size := a.sizes[id]
		now, last := sentArea{visible: slices.Contains(fronts, id), w: size[0], h: size[1]}, a.areas[id]
		if now.visible == last.visible && (!now.visible || now == last) {
			continue // Nothing that the pane cares about changed: a hidden pane is not told of its size.
		}
		a.areas[id] = now
		cmds = append(cmds, a.panes[id].Update(AreaMsg{Visible: now.visible, W: now.w, H: now.h}))
	}
	return tea.Batch(cmds...)
}

// focusPane gives the focus to a pane, and brings its tab to the front. It leaves the zoom if the
// pane is not in the zoomed slot. It reports false, and does nothing, if the pane is not on the
// screen: the layout leaves it out at this size of the terminal.
func (a *App) focusPane(id PaneID) bool {
	i, ok := a.screen.SlotOf(id)
	if !ok || !a.screen.Slots()[i].Focusable() {
		return false
	}
	a.showSlotOf(id)
	a.focus = id
	a.showFocus()
	return true
}

// showFocus brings the focused pane to the front of its slot, so that the pane that has the keys is
// always the one that is drawn.
func (a *App) showFocus() {
	i, ok := a.screen.SlotOf(a.focus)
	if ok && a.screen.Slots()[i].Focusable() {
		a.front[a.screen.Slots()[i].Panes[0]] = a.focus
	}
}

// showSlotOf makes the slot of the pane visible: it leaves the zoom unless the slot is the
// zoomed one. It reports whether the pane is on the screen.
func (a *App) showSlotOf(id PaneID) bool {
	i, ok := a.screen.SlotOf(id)
	if !ok {
		return false
	}
	if a.zoomed {
		zoomed, _ := a.screen.SlotOf(a.zoomPane)
		if zoomed != i {
			a.zoomed = false
			a.pushSizes()
		}
	}
	return true
}

// toggleZoom zooms the slot of the focused pane, or leaves the zoom.
func (a *App) toggleZoom() {
	if a.zoomed {
		a.zoomed = false
	} else {
		i, ok := a.screen.SlotOf(a.focus)
		if !ok {
			return
		}
		a.zoomed, a.zoomPane = true, a.focus
		a.zscreen = a.screen.Zoom(i)
	}
	a.pushSizes()
}

// moveFocus carries out the actions that move the focus: next and previous pane, a direction, a
// number. It returns the text to flash if the focus could not move.
func (a *App) moveFocus(act Action) string {
	scr := a.screen
	switch act.ID {
	case ActFocusNext, ActFocusPrev:
		delta := 1
		if act.ID == ActFocusPrev {
			delta = -1
		}
		id, ok := scr.Cycle(a.focus, delta)
		if ok {
			a.focusPane(id)
		}
	case ActFocusDir:
		dir, ok := ParseDir(act.Arg)
		slot, found := scr.SlotOf(a.focus)
		if !ok || !found {
			return ""
		}
		next, ok := scr.Neighbor(slot, dir)
		if !ok {
			return "no pane in that direction"
		}
		a.focusPane(a.frontOf(scr.Slots()[next]))
	case ActFocusNumber:
		n, err := strconv.Atoi(act.Arg)
		id, ok := scr.PaneByNumber(n)
		if err != nil || !ok {
			return fmt.Sprintf("no pane %s", act.Arg)
		}
		a.focusPane(id)
	}
	return ""
}

// focusByName gives the focus to the pane that the focus command names: its name, in any case, with
// or without the space of "IL Stack".
func (a *App) focusByName(name string) error {
	key := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(name), " ", ""))
	for _, id := range focusablePanes {
		if string(id) != key {
			continue
		}
		if !a.focusPane(id) {
			return fmt.Errorf("the %s pane is not on the screen at this size", name)
		}
		return nil
	}
	panes := make([]string, len(focusablePanes))
	for i, id := range focusablePanes {
		panes[i] = string(id)
	}
	return fmt.Errorf("unknown pane %q: the panes are %s", name, strings.Join(panes, ", "))
}
