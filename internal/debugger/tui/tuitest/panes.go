package tuitest

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
)

// titles are the titles of the panes, as the placeholders of package tui draw them.
var titles = map[tui.PaneID]string{
	tui.PaneSource: "Source", tui.PaneDisassembly: "Disassembly", tui.PaneVariables: "Variables",
	tui.PaneWatch: "Watch", tui.PaneILStack: "IL Stack", tui.PaneStack: "Stack",
	tui.PaneCoroutines: "Coroutines", tui.PaneBreakpoints: "Breakpoints",
	tui.PaneConsole: "Console", tui.PaneOutput: "Output",
}

// TitlePanes returns the factories of panes that only draw their title and do nothing else, for
// every pane but the ones that are named: Config.Panes of a test that wants the panes around the one
// it tests to be still. The panes that the tasks write ask the session for data, and draw it, so a
// test that looks at the calls that the session got, or at the frame, uses these for the others,
// and the golden frames and the counts do not change when another pane is written.
//
//	cfg := tui.Config{Panes: tuitest.TitlePanes(tui.PaneSource)} // The real Source pane, and still ones around it.
func TitlePanes(real ...tui.PaneID) map[tui.PaneID]tui.PaneFactory {
	panes := make(map[tui.PaneID]tui.PaneFactory)
	for id, title := range titles {
		if !slices.Contains(real, id) {
			panes[id] = func(*tui.Env) tui.Pane { return &titlePane{id: id, title: title} }
		}
	}
	return panes
}

type titlePane struct {
	id    tui.PaneID
	title string
}

func (p *titlePane) ID() tui.PaneID                    { return p.id }
func (p *titlePane) Title() string                     { return p.title }
func (p *titlePane) SetSize(int, int)                  {}
func (p *titlePane) SetFocused(bool)                   {}
func (p *titlePane) Handle(tui.Action) (bool, tea.Cmd) { return false, nil }
func (p *titlePane) Update(tea.Msg) tea.Cmd            { return nil }
func (p *titlePane) View() string                      { return p.title }
