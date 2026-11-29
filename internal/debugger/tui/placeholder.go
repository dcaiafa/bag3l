package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// placeholder is the base of the placeholder panes (pane_*.go): a Pane that draws its title in the
// first row of its area, and nothing else, and does nothing with the actions and the messages. It
// is what stands in a pane's place until the task that owns the pane writes the real one, and
// that one does not use it.
type placeholder struct {
	id    PaneID
	title string
	w, h  int
}

func newPlaceholder(id PaneID, title string) placeholder {
	return placeholder{id: id, title: title}
}

func (p *placeholder) ID() PaneID                    { return p.id }
func (p *placeholder) Title() string                 { return p.title }
func (p *placeholder) SetSize(w, h int)              { p.w, p.h = w, h }
func (p *placeholder) SetFocused(bool)               {}
func (p *placeholder) Handle(Action) (bool, tea.Cmd) { return false, nil }
func (p *placeholder) Update(tea.Msg) tea.Cmd        { return nil }

func (p *placeholder) View() string {
	if p.w <= 0 || p.h <= 0 {
		return ""
	}
	blank := strings.Repeat(" ", p.w)
	lines := make([]string, p.h)
	for i := range lines {
		lines[i] = blank
	}
	title := ansi.Truncate(p.title, p.w, "")
	lines[0] = title + strings.Repeat(" ", p.w-ansi.StringWidth(title))
	return strings.Join(lines, "\n")
}
