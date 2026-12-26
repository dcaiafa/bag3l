package viewer

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// viewerTooSmallText is all that a screen that is too small says.
const viewerTooSmallText = "too small"

// View implements tea.Model. The frame is the header, the window with the rows
// of the layer over it, and the status line (section 4 of specs/docs-tui.md).
func (v *Viewer) View() tea.View {
	var content string
	var cursor *tea.Cursor
	if v.tooSmall() {
		content = v.drawTooSmall()
	} else {
		var over layerView
		if v.layer != nil {
			over = v.layer.View()
		}
		header, _ := v.header()
		rows := []string{header}
		rows = append(rows, v.drawWindow(v.layerRows(over))...)
		rows = append(rows, v.drawStatus(over))
		content = strings.Join(rows, "\n")
		cursor = v.screenCursor(over)
	}

	view := tea.NewView(content)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	view.Cursor = cursor
	return view
}

// tooSmall reports whether nothing fits on the screen.
func (v *Viewer) tooSmall() bool {
	return v.w < viewerMinWidth || v.h < viewerMinHeight
}

// layerWidth returns the number of cells of the rows of a layer.
func (v *Viewer) layerWidth() int {
	return min(v.w, viewerMaxLayerWidth)
}

// layerRows returns the rows of a layer that are drawn: those that the window
// has room for.
func (v *Viewer) layerRows(over layerView) []string {
	return over.Rows[:min(len(over.Rows), v.h-2)]
}

// header returns the first row of the screen and the zones of it that a click is
// for.
func (v *Viewer) header() (string, []zone) {
	return v.theme.DrawHeader(headerInfo{
		Crumbs:     crumbsOf(v.index, v.window.Page().ID()),
		CanBack:    v.history.CanBack(),
		CanForward: v.history.CanForward(),
	}, v.w)
}

// drawWindow returns the rows between the header and the status line, with over
// on the first of them. Beside a row of a layer, on a wide screen, the page goes
// on.
func (v *Viewer) drawWindow(over []string) []string {
	p := v.window.Page()
	current := v.currentLink()
	rows := make([]string, v.h-2)
	for i := range rows {
		line := v.window.Top() + i
		options := lineOptions{
			Left:    v.window.Left(),
			Width:   v.w,
			Current: current,
			Matches: v.found.Cells(line),
		}
		covered := ""
		if i < len(over) {
			covered = over[i]
			options.Left += v.layerWidth()
			options.Width -= v.layerWidth()
		}
		rows[i] = covered + v.theme.DrawLine(p.Line(line), options)
	}
	return rows
}

// drawStatus returns the status line (section 4.2 of specs/docs-tui.md). The
// count of the search in the page is at the right when something else has the
// left, but for an overlay, which has the right too.
func (v *Viewer) drawStatus(over layerView) string {
	status := statusInfo{Place: v.window.Place()}
	link := v.currentLink()
	switch {
	case over.Status != "":
		status.Left = over.Status
	case v.message != "":
		status.Left = v.message
	case link != nil:
		status.Left = linkText(v.index, link)
	}
	switch {
	case over.Place != "":
		// Beside it, the count would read as one of the rows of the overlay.
		status.Place = over.Place
	case v.query.IsZero():
	case status.Left == "":
		status.Left = v.searchText()
	default:
		status.Count = v.searchCount()
	}
	return v.theme.DrawStatus(status, v.w)
}

// searchText returns what the left of the status line says of the search in the
// page.
func (v *Viewer) searchText() string {
	text := "/" + v.query.Text() + "  "
	n := v.found.Len()
	i := v.found.At(v.window.Cursor())
	switch {
	case n == 0:
		return text + "no match"
	case i >= 0:
		return fmt.Sprintf("%s%d of %d", text, i+1, n)
	case n == 1:
		return text + "1 match"
	}
	return fmt.Sprintf("%s%d matches", text, n)
}

// searchCount returns the match that the cursor is on and the number of them,
// such as "2/7", with "-" for the first when the cursor is on none.
func (v *Viewer) searchCount() string {
	i := v.found.At(v.window.Cursor())
	if i < 0 {
		return fmt.Sprintf("-/%d", v.found.Len())
	}
	return fmt.Sprintf("%d/%d", i+1, v.found.Len())
}

// screenCursor returns where the cursor of the terminal is, and nil when it is
// hidden. It is that of the layer when there is one.
func (v *Viewer) screenCursor(over layerView) *tea.Cursor {
	if v.layer == nil {
		pos := v.window.Cursor()
		return tea.NewCursor(pos.Col-v.window.Left(), 1+pos.Line-v.window.Top())
	}
	c := over.Cursor
	switch {
	case !c.Shown:
		return nil
	case c.InStatus:
		return tea.NewCursor(c.X, v.h-1)
	case c.Y >= v.h-2:
		// It is on a row that is not drawn.
		return nil
	}
	return tea.NewCursor(c.X, 1+c.Y)
}

// drawTooSmall returns the frame of a screen that is too small: its text in the
// middle, cut when it does not fit, and "" for a screen with no cells.
func (v *Viewer) drawTooSmall() string {
	if v.w <= 0 || v.h <= 0 {
		return ""
	}
	text := chromeCut(viewerTooSmallText, v.w)
	left := (v.w - chromeWidth(text)) / 2
	right := v.w - left - chromeWidth(text)

	rows := make([]string, v.h)
	for i := range rows {
		rows[i] = strings.Repeat(" ", v.w)
	}
	rows[(v.h-1)/2] = strings.Repeat(" ", left) + text + strings.Repeat(" ", right)
	return strings.Join(rows, "\n")
}
