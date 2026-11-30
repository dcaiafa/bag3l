package tui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

// CoroutinesPane is the Coroutines pane (spec 16.2 "Stack / Coroutines / Breakpoints", 12.1): the
// coroutines of the program, one to a row, with their id, name, state and top location:
//
//	▶ 1  main      running           wc.b3:12
//	  2  worker    blocked in sleep  wc.b3:31
//	  3  worker    ready             wc.b3:31
//	  4  <lambda>  exited
//
// The state is running (the coroutine that stopped), ready, blocked, with the native function that it
// is blocked in, or exited, which only the client knows: it is kept from the thread event of the exit
// until the next stop makes the list again (the debuggee lists live coroutines only). The location is
// the innermost frame of Bag3l code, which for a blocked coroutine is the call of the native function.
// While the program runs the states are not known: the rows are dimmed, and say "(running)". The
// selected coroutine, the one whose stack the Stack pane shows, has the mark. The names are those of
// the debuggee without the "co N:" that the id column has already.
//
// Like the Stack pane it keeps nothing but the cursor, which follows the selection (the keys ]c and [c
// of the root change it), and reads the list from the session (Session.Coroutines) at every
// notification that can change it, whether the pane is on the screen or not. Enter (item.select), or
// a click on a row, selects the coroutine that the cursor is on: the debuggee has to give its stack,
// so the request is made with Env.Async, and while it is in flight the row has "…" for its mark. The
// answer is dropped if the program ran meanwhile, and an error is shown on the status bar. Selecting
// the coroutine that is selected, or one that has exited, makes no request.
type CoroutinesPane struct {
	stackList

	items    []coroutinesItem
	selected int // The id of the selected coroutine, 0 if none.
	pending  int // The id of the coroutine that a request in flight selects, 0 if none.

	// What the stop that the program is in has told: see StackPane.
	kind     client.StateKind
	fetched  bool
	fetchErr error
}

var (
	_ Pane         = (*CoroutinesPane)(nil)
	_ StatusHinter = (*CoroutinesPane)(nil)
	_ MouseHandler = (*CoroutinesPane)(nil)
)

// coroutinesItem is a coroutine made ready to draw: its text is safe, and its columns are as wide
// as those of the widest coroutine of the list.
type coroutinesItem struct {
	id     int
	exited bool
	dim    bool   // The state is not known, or the coroutine has exited.
	text   string // Without the gutter.
}

// coroutinesSelect is the tag of the request that selects a coroutine.
type coroutinesSelect struct{ ID int }

// NewCoroutinesPane makes the pane. env is what it has of the root: keep it.
func NewCoroutinesPane(env *Env) *CoroutinesPane {
	p := &CoroutinesPane{}
	p.setup(env, PaneCoroutines, "Coroutines", p.row, p.text)
	return p
}

// Handle carries out item.select, and gives the navigation to the Scroller.
func (p *CoroutinesPane) Handle(a Action) (bool, tea.Cmd) {
	if a.ID == ActSelect {
		return true, p.choose(p.sc.Cursor())
	}
	return p.sc.Handle(a)
}

// HandleMouse puts the cursor on the row that is clicked and selects its coroutine; the wheel scrolls.
func (p *CoroutinesPane) HandleMouse(ev PaneMouse) tea.Cmd {
	return p.mouse(ev, p.choose)
}

// Update reads the list again when a notification says that it may have changed, moves the cursor to
// the selected coroutine when the selection did, and takes the answer of a request that selects one.
func (p *CoroutinesPane) Update(msg tea.Msg) tea.Cmd {
	switch n := msg.(type) {
	case ResyncMsg:
		p.kind, p.fetched, p.fetchErr, p.pending = p.env.Session().State().Kind, true, nil, 0
		p.reload(true)
	case client.StateChanged:
		if n.State.Kind != p.kind {
			p.kind, p.fetched, p.fetchErr, p.pending = n.State.Kind, false, nil, 0
		}
		p.reload(false)
	case client.Stopped:
		p.fetched, p.fetchErr = true, n.Err
		p.reload(true)
	case client.SelectionChanged:
		p.pending = 0 // The epoch moved: the answer of the request, if it is not here yet, is dropped.
		p.reload(true)
	case client.CoroutineStarted, client.CoroutineExited:
		p.reload(false)
	case client.Disconnected:
		p.pending = 0
		p.reload(false) // The session keeps the last list, and it stays readable.
	case ResponseMsg:
		return p.answered(n)
	}
	return nil
}

// reload makes the rows of what the session has. The cursor goes to the selected coroutine if follow
// is set, and otherwise stays on the coroutine that it was on, if the list still has it.
func (p *CoroutinesPane) reload(follow bool) {
	s := p.env.Session()
	keep := p.idAt(p.sc.Cursor())
	st := s.State()
	p.items = coroutinesItems(s.Coroutines(), st.Kind == client.StateRunning)
	p.selected = s.Selection().Coroutine
	p.setRows(len(p.items))
	at := -1
	if follow {
		at = p.indexOf(p.selected)
	}
	if at < 0 {
		at = p.indexOf(keep)
	}
	if at >= 0 {
		p.sc.SetCursor(at)
	}
	p.empty = ""
	if len(p.items) == 0 {
		p.empty = stackEmptyText(st, p.fetched, p.fetchErr, "coroutines")
	}
}

// idAt returns the id of the coroutine of a row, 0 if there is none.
func (p *CoroutinesPane) idAt(row int) int {
	if row < 0 || row >= len(p.items) {
		return 0
	}
	return p.items[row].id
}

// indexOf returns the row of the coroutine with the id, -1 if the list has none.
func (p *CoroutinesPane) indexOf(id int) int {
	for i, it := range p.items {
		if id != 0 && it.id == id {
			return i
		}
	}
	return -1
}

// choose selects the coroutine of a row, with a request that the answer to is taken in Update. A
// coroutine that has exited has no stack to give.
func (p *CoroutinesPane) choose(row int) tea.Cmd {
	if row < 0 || row >= len(p.items) {
		return nil
	}
	it := p.items[row]
	switch {
	case it.exited:
		return p.env.Flash(fmt.Sprintf("coroutine %d has exited", it.id))
	case it.id == p.selected || it.id == p.pending:
		return nil
	}
	s, id := p.env.Session(), it.id
	p.pending = id
	p.env.Executor().ClearView() // The commands go back to the selected frame, as for the keys of the root.
	return p.env.Async(PaneCoroutines, coroutinesSelect{ID: id}, func(ctx context.Context) (any, error) {
		return nil, s.SelectCoroutine(ctx, id)
	})
}

// answered takes the answer of the request that selects a coroutine: success is the notification of
// the new selection, which has moved the mark already or will, so only a failure is shown.
func (p *CoroutinesPane) answered(m ResponseMsg) tea.Cmd {
	req, ok := m.Tag.(coroutinesSelect)
	if !ok {
		return nil
	}
	if p.pending == req.ID {
		p.pending = 0
	}
	switch {
	case m.Err == nil:
		return nil
	case errors.Is(m.Err, context.Canceled):
		return p.env.Flash("cancelled")
	}
	return p.env.FlashError(m.Err.Error())
}

// row draws a row: the mark of the selected coroutine, or of the one that is being selected, and the
// coroutine, dimmed if it has exited or its state is not known.
func (p *CoroutinesPane) row(i, w int) string {
	th := p.env.Theme()
	it := p.items[i]
	mark := stackNoMark
	switch {
	case it.id == p.pending:
		mark = stackMark(th.Dim.Apply("…"))
	case it.id == p.selected:
		mark = stackMark(th.Accent.Apply("▶"))
	}
	if it.dim {
		return mark + th.Dim.Apply(it.text)
	}
	return mark + it.text
}

func (p *CoroutinesPane) text(i int) string { return p.items[i].text }

// coroutinesItems makes the rows of the coroutines of a list. The text of a coroutine is the
// debuggee's: it is made safe here. running says that the program runs, which is why the states are
// not known.
func coroutinesItems(list []client.Coroutine, running bool) []coroutinesItem {
	n := len(list)
	ids, names, states, places := make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	for i, c := range list {
		ids[i], names[i], states[i] = strconv.Itoa(c.ID), coroutinesName(c), coroutinesState(c, running)
		if c.Top != nil && !c.Exited {
			places[i] = stackPlace(c.Top.Source, c.Top.Line)
		}
	}
	idw, namew, statew := stackWidest(ids), stackWidest(names), stackWidest(states)
	items := make([]coroutinesItem, n)
	for i, c := range list {
		items[i] = coroutinesItem{
			id:     c.ID,
			exited: c.Exited,
			dim:    c.Exited || (c.State == "" && c.BlockedIn == ""),
			text: strings.TrimRight(fmt.Sprintf("%*s  %s  %s  %s", idw, ids[i],
				stackPad(names[i], namew), stackPad(states[i], statew), places[i]), " "),
		}
	}
	return items
}

// coroutinesName is the name of a coroutine without its id: the entry function of "co 2: worker".
func coroutinesName(c client.Coroutine) string {
	name := SanitizeText(c.Name)
	rest, ok := strings.CutPrefix(name, "co ")
	if ok {
		_, entry, found := strings.Cut(rest, ": ")
		if found && entry != "" {
			return entry
		}
	}
	if name == "" {
		return "co " + strconv.Itoa(c.ID)
	}
	return name
}

// coroutinesState says what a coroutine is doing, in the words of spec 12.1, with the native function
// that a blocked one is in (BlockedIn is empty unless it is blocked).
func coroutinesState(c client.Coroutine, running bool) string {
	switch {
	case c.Exited:
		return "exited"
	case c.BlockedIn != "":
		return "blocked in " + SanitizeText(c.BlockedIn)
	case c.State != "":
		return SanitizeText(c.State)
	case running:
		return "(running)"
	}
	return "unknown"
}
