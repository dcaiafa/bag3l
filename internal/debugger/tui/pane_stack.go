package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/google/go-dap"
)

// StackPane is the Stack pane (spec 16.2 "Stack / Coroutines / Breakpoints"): the frames of the
// selected coroutine, the innermost first, one to a row:
//
//	▶ count     wc.b3:12
//	  <lambda>  wc.b3:21
//	  map       <native>
//	  main      wc.b3:21
//
// The selected frame is the one with the mark. A frame of a native function (the debuggee presents
// it as "subtle") has no source: it is drawn dimmed, with <native> where the location is. A stack
// that the debuggee gave only the first frames of ends with a row that says how many were left out.
//
// The pane keeps nothing of its own but the cursor: the frames and the selection are the session's
// (Session.Stack and Session.Selection, in memory), read again at every notification that can
// change them, whether the pane is on the screen or not. The cursor follows the selection, which
// the keys of the root (K, J, ]c, [c) and the other panes change. Enter (item.select) selects the
// frame that the cursor is on with Session.SelectFrame, as a click on a row does, and the session
// tells every pane with a client.SelectionChanged, which is when the mark moves. The navigation and
// the search are those of the Scroller.
type StackPane struct {
	stackList

	items    []stackItem
	more     int // The frames that the stack has and the session was not given.
	selected int // The row of the selected frame, -1 if there is none.

	// What the stop that the program is in has told: the kind of state that the last StateChanged
	// said, whether the Stopped that ends reading the stop has come, and the error that it had.
	kind     client.StateKind
	fetched  bool
	fetchErr error
}

var (
	_ Pane         = (*StackPane)(nil)
	_ StatusHinter = (*StackPane)(nil)
	_ MouseHandler = (*StackPane)(nil)
)

// stackItem is a frame made ready to draw: its text is safe, and its columns are as wide as those of
// the widest frame of the stack.
type stackItem struct {
	text   string // The name and the location, without the gutter.
	native bool
}

// NewStackPane makes the pane. env is what it has of the root: keep it.
func NewStackPane(env *Env) *StackPane {
	p := &StackPane{selected: -1}
	p.setup(env, PaneStack, "Stack", p.row, p.text)
	return p
}

// Handle carries out item.select, and gives the navigation to the Scroller.
func (p *StackPane) Handle(a Action) (bool, tea.Cmd) {
	if a.ID == ActSelect {
		return true, p.choose(p.sc.Cursor())
	}
	return p.sc.Handle(a)
}

// HandleMouse puts the cursor on the row that is clicked and selects its frame; the wheel scrolls.
func (p *StackPane) HandleMouse(ev PaneMouse) tea.Cmd {
	return p.mouse(ev, p.choose)
}

// Update reads the stack and the selection again when a notification says that they may have
// changed, and moves the cursor to the selected frame when the selection did.
func (p *StackPane) Update(msg tea.Msg) tea.Cmd {
	switch n := msg.(type) {
	case ResyncMsg:
		p.kind, p.fetched, p.fetchErr = p.env.Session().State().Kind, true, nil
		p.reload(true)
	case client.StateChanged:
		if n.State.Kind != p.kind {
			p.kind, p.fetched, p.fetchErr = n.State.Kind, false, nil
		}
		p.reload(false)
	case client.Stopped:
		p.fetched, p.fetchErr = true, n.Err
		p.reload(true)
	case client.SelectionChanged:
		p.reload(true)
	case client.Disconnected:
		p.reload(false) // The session keeps the last stack, and it stays readable.
	}
	return nil
}

// reload makes the rows of what the session has, and puts the cursor on the selected frame if follow
// is set.
func (p *StackPane) reload(follow bool) {
	s := p.env.Session()
	st, sel := s.Stack(), s.Selection()
	p.items = stackItems(st.Frames)
	p.more = max(st.Total-len(st.Frames), 0)
	p.selected = -1
	if sel.Coroutine != 0 && sel.Frame >= 0 && sel.Frame < len(p.items) {
		p.selected = sel.Frame
	}
	n := len(p.items)
	if p.more > 0 {
		n++
	}
	p.setRows(n)
	if follow && p.selected >= 0 {
		p.sc.SetCursor(p.selected)
	}
	p.empty = ""
	if n == 0 {
		p.empty = stackEmptyText(s.State(), p.fetched, p.fetchErr, "frames")
	}
}

// choose selects the frame of a row. The row of the frames that were not loaded says so instead.
func (p *StackPane) choose(row int) tea.Cmd {
	switch {
	case row >= len(p.items):
		if p.more > 0 && row == len(p.items) {
			return p.env.Flash(p.moreText())
		}
		return nil
	case row == p.selected:
		return nil
	}
	err := p.env.Session().SelectFrame(row)
	if err != nil {
		return p.env.FlashError(err.Error())
	}
	p.env.Executor().ClearView() // The commands go back to the selected frame, as for the keys of the root.
	return nil
}

func (p *StackPane) moreText() string {
	return fmt.Sprintf("… %d more frames (not loaded)", p.more)
}

// row draws a row: the mark of the selected frame, and the frame, dimmed if it is native.
func (p *StackPane) row(i, w int) string {
	th := p.env.Theme()
	if i >= len(p.items) {
		return stackNoMark + th.Dim.Apply(p.moreText())
	}
	mark := stackNoMark
	if i == p.selected {
		mark = stackMark(th.Accent.Apply("▶"))
	}
	it := p.items[i]
	if it.native {
		return mark + th.Dim.Apply(it.text)
	}
	return mark + it.text
}

func (p *StackPane) text(i int) string {
	if i >= len(p.items) {
		return p.moreText()
	}
	return p.items[i].text
}

// stackItems makes the rows of the frames of a stack. The text of a frame is the debuggee's: it is
// made safe here.
func stackItems(frames []dap.StackFrame) []stackItem {
	names, places := make([]string, len(frames)), make([]string, len(frames))
	for i, f := range frames {
		names[i] = SanitizeText(f.Name)
		places[i] = stackFramePlace(f)
	}
	width := stackWidest(names)
	items := make([]stackItem, len(frames))
	for i, f := range frames {
		items[i] = stackItem{
			text:   strings.TrimRight(stackPad(names[i], width)+"  "+places[i], " "),
			native: stackNative(f),
		}
	}
	return items
}

// stackNative reports whether a frame is that of a native function, which the debuggee presents as
// subtle (spec 13.3) and gives no source.
func stackNative(f dap.StackFrame) bool {
	return f.PresentationHint == "subtle"
}

// stackFramePlace is where a frame is: its file and line, or <native>.
func stackFramePlace(f dap.StackFrame) string {
	if stackNative(f) {
		return "<native>"
	}
	return stackPlace(f.Source, f.Line)
}
