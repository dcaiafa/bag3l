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

// BreakpointsPane is the Breakpoints pane (spec 16.2 "Stack / Coroutines / Breakpoints"): the
// breakpoint list of the session, with the watchpoints, one entry to a row, with its id, kind,
// location, hit count, and what is wrong with it if something is:
//
//	● 1  line   wc.b3:11            hits 2
//	● 2  func   count (wc.b3:10)    hits 0
//	○ 3  line   wc.b3:13:7          hits 1  disabled
//	◌ 4  line   nosuch.b3:4         hits 0  not bound: nosuch.b3 is not a file of the program
//	● 5  watch  n (local of count)  hits 1
//
// The mark is the state, in the glyphs of the gutter of the Source pane: ● an enabled breakpoint, ○ a
// disabled one (its text is dimmed too, and says "disabled"), ◌ one that the debuggee could not bind,
// with its message. The kind is line (a source breakpoint, with its column if it has one), func,
// instr, or watch (a data breakpoint, which the debuggee described: what it watches). The location of a
// breakpoint that is bound is where the debuggee bound it, and of one that is not, what was asked for;
// a function or an instruction breakpoint that is bound also says where.
//
// The pane keeps nothing but the cursor, which stays on its breakpoint (by id) when others come and
// go: the list is the session's (Session.Breakpoints, in memory), read again at every notification that
// can change it, which includes a stop, since the hits are counted then. The keys, which the root
// gives the pane when it has the focus:
//
//   - Enter (item.goto) goes to the location with Env.Goto and gives the focus to the code pane: the
//     Source pane, or the Disassembly pane in IL mode if the breakpoint has an address. A breakpoint that
//     is not bound has no place but the one that was asked for, and a function breakpoint that is not
//     bound, and a watchpoint, have none: the status bar says so.
//   - Space and B (breakpoint.enable) enable the breakpoint if it is disabled, and disable it if not.
//   - d (item.delete) deletes it.
//
// The requests go to the session with Env.Call, which are the breakpoints' own (they are not about a
// stop), and a failure is shown on the status bar. The session tells of the change before it sends it, so
// the row changes at once. The pane declines breakpoint.toggle (b), so that the key works on the code
// cursor of the code pane. A click on a row puts the cursor on it.
type BreakpointsPane struct {
	stackList

	items []breakpointsItem
}

var (
	_ Pane         = (*BreakpointsPane)(nil)
	_ StatusHinter = (*BreakpointsPane)(nil)
	_ MouseHandler = (*BreakpointsPane)(nil)
)

// breakpointsState is how a breakpoint looks: the mark of its row.
type breakpointsState int

const (
	breakpointsEnabled  breakpointsState = iota // Enabled, and bound or not asked yet.
	breakpointsDisabled                         // Not enabled.
	breakpointsUnbound                          // Enabled, and the debuggee could not bind it.
)

// breakpointsItem is a breakpoint made ready to draw: its text is safe, and its columns are as wide as
// those of the widest of the list.
type breakpointsItem struct {
	id    int
	state breakpointsState
	text  string // Without the gutter.
}

// breakpointsRequest is the tag of a request that changes a breakpoint: what it did, and to which.
type breakpointsRequest struct {
	Verb string // "enable", "disable" or "delete".
	ID   int
}

// breakpointsKindWidth is the width of the column of the kind: "instr" and "watch".
const breakpointsKindWidth = 5

// NewBreakpointsPane makes the pane. env is what it has of the root: keep it.
func NewBreakpointsPane(env *Env) *BreakpointsPane {
	p := &BreakpointsPane{}
	p.setup(env, PaneBreakpoints, "Breakpoints", p.row, p.text)
	return p
}

// Handle carries out item.goto, breakpoint.enable and item.delete on the breakpoint that the cursor is
// on, and gives the navigation to the Scroller. It declines the rest, breakpoint.toggle among them.
func (p *BreakpointsPane) Handle(a Action) (bool, tea.Cmd) {
	switch a.ID {
	case ActGoto:
		return true, p.goTo()
	case ActBreakpointEnable:
		return true, p.toggle()
	case ActDelete:
		return true, p.remove()
	}
	return p.sc.Handle(a)
}

// HandleMouse puts the cursor on the row that is clicked; the wheel scrolls.
func (p *BreakpointsPane) HandleMouse(ev PaneMouse) tea.Cmd {
	return p.mouse(ev, nil)
}

// Update reads the list again when a notification says that it may have changed, and takes the
// answers of the requests that change a breakpoint.
func (p *BreakpointsPane) Update(msg tea.Msg) tea.Cmd {
	switch n := msg.(type) {
	case ResyncMsg, client.BreakpointsChanged, client.WatchpointRemoved, client.StateChanged, client.Stopped:
		p.reload()
	case ResponseMsg:
		return p.answered(n)
	}
	return nil
}

// reload makes the rows of what the session has, and keeps the cursor on the breakpoint that it was
// on, if the list still has it.
func (p *BreakpointsPane) reload() {
	keep, row := -1, p.sc.Cursor()
	if row < len(p.items) {
		keep = p.items[row].id
	}
	p.items = breakpointsItems(p.env.Session().Breakpoints())
	p.setRows(len(p.items))
	for i, it := range p.items {
		if it.id == keep {
			p.sc.SetCursor(i)
			break
		}
	}
	p.empty = ""
	if len(p.items) == 0 {
		p.empty = "no breakpoints"
	}
}

// current returns the breakpoint that the cursor is on, as the session has it now.
func (p *BreakpointsPane) current() (client.Breakpoint, bool) {
	row := p.sc.Cursor()
	if row >= len(p.items) {
		return client.Breakpoint{}, false
	}
	id := p.items[row].id
	for _, b := range p.env.Session().Breakpoints() {
		if b.ID == id {
			return b, true
		}
	}
	return client.Breakpoint{}, false
}

// goTo shows the place of the breakpoint in the code panes, and gives the focus to the one that has it.
func (p *BreakpointsPane) goTo() tea.Cmd {
	b, ok := p.current()
	if !ok {
		return nil
	}
	file, line, column, address, ok := breakpointsPlace(b)
	if !ok {
		return p.env.Flash(fmt.Sprintf("breakpoint %d has no place in the code", b.ID))
	}
	code := PaneSource
	if address != "" && p.env.Session().Mode() == client.ModeIL {
		code = PaneDisassembly
	}
	return tea.Batch(p.env.Goto(file, line, column, address), p.env.Focus(code))
}

// toggle enables the breakpoint that the cursor is on if it is disabled, and disables it if it is not.
func (p *BreakpointsPane) toggle() tea.Cmd {
	b, ok := p.current()
	if !ok {
		return nil
	}
	s, id, enable := p.env.Session(), b.ID, !b.Enabled
	verb := "disable"
	if enable {
		verb = "enable"
	}
	return p.env.Call(PaneBreakpoints, breakpointsRequest{Verb: verb, ID: id}, func(ctx context.Context) (any, error) {
		if enable {
			return nil, s.EnableBreakpoints(ctx, id)
		}
		return nil, s.DisableBreakpoints(ctx, id)
	})
}

// remove deletes the breakpoint that the cursor is on.
func (p *BreakpointsPane) remove() tea.Cmd {
	b, ok := p.current()
	if !ok {
		return nil
	}
	s, id := p.env.Session(), b.ID
	return p.env.Call(PaneBreakpoints, breakpointsRequest{Verb: "delete", ID: id}, func(ctx context.Context) (any, error) {
		return nil, s.DeleteBreakpoints(ctx, id)
	})
}

// answered takes the answer of a request that changes a breakpoint. The change is in the list
// already, and the list tells of it, so only a failure is shown. The requests end with the
// application, and then there is nobody to tell.
func (p *BreakpointsPane) answered(m ResponseMsg) tea.Cmd {
	req, ok := m.Tag.(breakpointsRequest)
	if !ok || m.Err == nil || errors.Is(m.Err, context.Canceled) {
		return nil
	}
	return p.env.FlashError(fmt.Sprintf("%s breakpoint %d: %v", req.Verb, req.ID, m.Err))
}

// row draws a row: the mark of the state of the breakpoint, and the breakpoint, dimmed if it is
// disabled.
func (p *BreakpointsPane) row(i, w int) string {
	th := p.env.Theme()
	it := p.items[i]
	switch it.state {
	case breakpointsDisabled:
		return stackMark(th.Dim.Apply("○")) + th.Dim.Apply(it.text)
	case breakpointsUnbound:
		return stackMark(th.Warning.Apply("◌")) + it.text
	}
	return stackMark(th.Accent.Apply("●")) + it.text
}

func (p *BreakpointsPane) text(i int) string { return p.items[i].text }

// breakpointsItems makes the rows of the breakpoints of a list. The text of a breakpoint is the
// debuggee's, or the user's: it is made safe here.
func breakpointsItems(list []client.Breakpoint) []breakpointsItem {
	n := len(list)
	ids, wheres := make([]string, n), make([]string, n)
	for i, b := range list {
		ids[i], wheres[i] = strconv.Itoa(b.ID), breakpointsWhere(b)
	}
	idw, wherew := stackWidest(ids), stackWidest(wheres)
	items := make([]breakpointsItem, n)
	for i, b := range list {
		notes := []string{"hits " + strconv.Itoa(b.Hits)}
		state := breakpointsEnabled
		switch {
		case !b.Enabled:
			state = breakpointsDisabled
			notes = append(notes, "disabled")
		case !b.Verified:
			state = breakpointsUnbound
			note := "not bound"
			if b.Message != "" {
				note += ": " + SanitizeText(b.Message)
			}
			notes = append(notes, note)
		}
		items[i] = breakpointsItem{
			id:    b.ID,
			state: state,
			text: fmt.Sprintf("%*s  %s  %s  %s", idw, ids[i], stackPad(breakpointsKind(b.Kind), breakpointsKindWidth),
				stackPad(wheres[i], wherew), strings.Join(notes, "  ")),
		}
	}
	return items
}

// breakpointsKind is the word for the kind of a breakpoint.
func breakpointsKind(k client.BreakpointKind) string {
	switch k {
	case client.SourceBreakpoint:
		return "line"
	case client.FunctionBreakpoint:
		return "func"
	case client.InstructionBreakpoint:
		return "instr"
	case client.DataBreakpoint:
		return "watch"
	}
	return "?"
}

// breakpointsWhere is the location of a breakpoint, as the list says it.
func breakpointsWhere(b client.Breakpoint) string {
	bound := ""
	if breakpointsBoundInCode(b) {
		bound = breakpointsFileLine(b.Bound.File, b.Bound.Line, b.Bound.Column)
	}
	within := func(what string) string {
		if bound == "" {
			return what
		}
		return what + " (" + bound + ")"
	}
	switch b.Kind {
	case client.SourceBreakpoint:
		if bound != "" {
			return bound
		}
		return breakpointsFileLine(b.File, b.Line, b.Column)
	case client.FunctionBreakpoint:
		return within(SanitizeText(b.Function))
	case client.InstructionBreakpoint:
		return within("*" + SanitizeText(b.Address))
	case client.DataBreakpoint:
		if b.Description != "" {
			return SanitizeText(b.Description)
		}
		return SanitizeText(b.Expr)
	}
	return ""
}

// breakpointsBoundInCode says that the debuggee bound the breakpoint to a place in a file.
func breakpointsBoundInCode(b client.Breakpoint) bool {
	return b.Verified && b.Bound.File != "" && b.Bound.Line > 0
}

// breakpointsFileLine is "file:line", or "file:line:column" if there is a column.
func breakpointsFileLine(file string, line, column int) string {
	s := SanitizeText(file) + ":" + strconv.Itoa(line)
	if column > 0 {
		s += ":" + strconv.Itoa(column)
	}
	return s
}

// breakpointsPlace returns the place of the breakpoint in the code, for Env.Goto, and whether it has
// one: where the debuggee bound it, and else, for a source breakpoint, what was asked for, and, for
// an instruction breakpoint, its address. A function breakpoint that is not bound has none, and a
// data breakpoint never does.
func breakpointsPlace(b client.Breakpoint) (file string, line, column int, address string, ok bool) {
	bound := breakpointsBoundInCode(b)
	switch b.Kind {
	case client.SourceBreakpoint:
		if bound {
			return b.Bound.File, b.Bound.Line, b.Bound.Column, b.Bound.Address, true
		}
		return b.File, b.Line, b.Column, "", true
	case client.FunctionBreakpoint:
		if bound {
			return b.Bound.File, b.Bound.Line, b.Bound.Column, b.Bound.Address, true
		}
	case client.InstructionBreakpoint:
		if bound {
			return b.Bound.File, b.Bound.Line, b.Bound.Column, b.Address, true
		}
		return "", 0, 0, b.Address, true
	}
	return "", 0, 0, "", false
}
