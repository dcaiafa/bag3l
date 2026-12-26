package viewer

import tea "charm.land/bubbletea/v2"

// mouse acts on a click or a turn of the wheel while no layer is open (section
// 6.3 of specs/docs-tui.md). A click of the left button on a link follows it, on
// other text it puts the cursor there, and in the header it does what the part
// under it says. The wheel scrolls by three lines, and the back and forward
// buttons go back and forward.
func (v *Viewer) mouse(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		switch msg.Button {
		case tea.MouseLeft:
			return v.mouseLeft(msg.X, msg.Y)
		case tea.MouseBackward:
			v.goBack()
		case tea.MouseForward:
			v.goForward()
		}
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			v.window.Scroll(-viewerWheelRows)
		case tea.MouseWheelDown:
			v.window.Scroll(viewerWheelRows)
		}
	}
	return nil
}

// mouseLeft acts on a click of the left button on the cell (x, y) of the screen.
// The status line has nothing to click.
func (v *Viewer) mouseLeft(x, y int) tea.Cmd {
	switch {
	case y == 0:
		v.mouseHeader(x)
	case y < v.h-1:
		return v.mouseWindow(x, y-1)
	}
	return nil
}

// mouseHeader does what the zone of the header at the cell x is for, if there is
// one.
func (v *Viewer) mouseHeader(x int) {
	_, zones := v.header()
	for _, z := range zones {
		if x < z.From || x >= z.To {
			continue
		}
		switch z.Kind {
		case zoneBack:
			v.goBack()
		case zoneForward:
			v.goForward()
		case zonePage:
			v.open(z.ID)
		case zoneHelp:
			v.openHelp()
		}
		return
	}
}

// mouseWindow acts on a click on the cell x of the row of the window.
func (v *Viewer) mouseWindow(x, row int) tea.Cmd {
	p := v.window.Page()
	pos := cellPos{Line: v.window.Top() + row, Col: v.window.Left() + x}
	if pos.Line >= p.Len() {
		return nil
	}
	// Only a click on the link itself follows it, unlike the current link, which
	// the blank before it has too. The cursor does not move first, so that going
	// back finds it where it was.
	i := p.LinkAt(pos)
	if i >= 0 {
		return v.followLink(p.Links()[i].Link)
	}
	v.window.MoveTo(pos)
	return nil
}
