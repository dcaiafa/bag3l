package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// DisasmActionBrowse is the action that asks which function the Disassembly pane shows, with a one-shot
// prompt on the console line. Spec 16.3 gives the pane no key for it: the default key map binds "g d" in
// the Disassembly pane, which goes to the definition of a function in the Source pane (ActGotoDefinition)
// and shows a function here, and DefaultBindings returns what to remap it in.
const DisasmActionBrowse ActionID = "disasm.browse"

// DisassemblyPane is the Disassembly pane (spec 16.2 "Disassembly", and the IL mode of 16.1): the
// instructions of a function, one to a row, with the lines of source that they come from interleaved at
// the start of each statement:
//
//	 wc.b3:13  n += len(str.fields(line))
//	 0014  LoadLocal     0        ; n
//	 0015  LoadLiteral   3, 2     ; len
//	 0016  LoadLiteral   7, 4     ; str.fields
//	▶0017  LoadLocal     2        ; line
//	 0018  Call          1, 1
//
// Each instruction has its ip in hex, the mnemonic, the operands as the debuggee decoded them (a jump
// has the ip it goes to, a call its counts) and, after a semicolon, what they stand for (the name of a
// variable, the value of a literal, a function). The title says the function. The gutter has three cells,
// and the mark of the row is in the middle one: ▶ if the selected frame is at the instruction and is the
// innermost frame of Bag3l code (the execution point), ▷ if it is another frame (where its call is), and
// else the mark of the breakpoints that are bound at the instruction: ● if one is on, ○ if all are off, ◌ if
// the debuggee could not bind one. A row that has an execution point and a breakpoint has the mark of the
// breakpoint in the first cell. A source or a function breakpoint is marked at the first instruction of its
// place, as an instruction breakpoint is at its address.
//
// The pane follows the selected frame: when the program stops, or another frame or coroutine is selected,
// it shows the function of the frame with the cursor on the instruction that the frame is at, and it asks
// for the function only if it is not the one that it has, so stepping by instruction within a function asks
// the debuggee for nothing. Scrolling away changes no frame. The pane asks for the whole function (the
// executor's disassemble command) and for the lines of source of its statements (from the session, which
// has each file once; a row says only where it is if the file cannot be read), in one request of
// Env.Async, so that the listing of a stop that the program has left is dropped by the root. It asks only
// while it is visible and when it becomes visible: in the source mode it is on no layout, and a stop costs it
// nothing. A selected frame that runs a native function has no instructions, and the pane says so. While
// the program runs or has exited the pane keeps the function that it has, without the mark of the
// execution point; a debuggee that starts again, which may number its functions another way, makes
// it forget it.
//
// The keys, which the root gives the pane when it has the focus, and when the focused pane declines them
// and the mode is the IL mode:
//
//   - The navigation of spec 16.3 and the search are the Scroller's; the search looks in the text of the
//     rows, the lines of source included.
//   - breakpoint.toggle (b) sets an instruction breakpoint at the address of the cursor, or deletes the
//     instruction breakpoints that are at it; a cursor on the row of a source line is at the first
//     instruction of the statement. breakpoint.enable (B) enables the instruction breakpoints at the cursor
//     if one is off, and disables them if all are on. The requests go to the session with Env.Call, and a
//     failure is shown on the status bar.
//   - view.exec_point (.) goes back to the selected frame: its function, and the cursor on its instruction.
//   - DisasmActionBrowse (g d) asks for a location as disassemble takes it (a function name, or "*0x..." for
//     the function that has an address) and shows that function, with "(browsing)" in the title if it is not
//     the one of the selected frame. A location that is not a function of the program is told on the status
//     bar, and the pane stays as it was. What the user asked for stays until the program stops or another
//     frame is selected, and then the pane follows the frame again.
//
// A GotoMsg that has an address, as the Breakpoints pane sends in the IL mode, shows the function that has
// it, with the cursor on the instruction, like a disassemble command that was run at the console, whose
// answer (cmds.Disassembly) arrives as a CommandResultMsg: the pane asks for the function itself, since its
// listing has the lines of source. What a hidden pane is asked to show is shown when it becomes visible.
//
// The mouse: a click in the gutter puts the cursor on the row and does what b does, a click on the text
// puts the cursor on the row, and the wheel scrolls the rows. All the text of the debuggee (the
// instructions, the names, the files and their lines) is made safe when a listing is made.
//
// Where spec 16 is silent: the instruction breakpoints are what the keys of this pane change, as clear
// *ADDR does in the command language, and the mark of the gutter shows every kind. The mark of the
// breakpoint stays beside the execution point because a stop at a breakpoint is where one often is.
type DisassemblyPane struct {
	env *Env
	sc  *Scroller

	w, h    int
	visible bool

	// What the session says: the kind of the state, whether the stop that the program is in has been read
	// (client.Stopped came), the selected frame, and the breakpoints bound to the addresses. They are read
	// when a notification says that they may have changed, and not when the pane is drawn.
	kind    client.StateKind
	fetched bool
	frame   disasmFrame
	marks   map[uint64]disasmMark

	// The function that is shown. pin is the one that the user asked for, and is nil while the pane follows
	// the selected frame; ask is what they asked for and the pane has not shown yet, because it waits
	// for the answer or is hidden. failed says why the listing of the frame could not be made.
	listing *disasmListing
	pin     *disasmTarget
	ask     *disasmTarget
	failed  string

	// The requests: seq numbers them, and want is the one that waits for an answer in the epoch wantEpoch.
	seq       int
	want      int
	wantEpoch uint64
}

var (
	_ Pane         = (*DisassemblyPane)(nil)
	_ StatusHinter = (*DisassemblyPane)(nil)
	_ MouseHandler = (*DisassemblyPane)(nil)
)

// NewDisassemblyPane makes the pane. env is what it has of the root: keep it.
func NewDisassemblyPane(env *Env) *DisassemblyPane {
	p := &DisassemblyPane{env: env}
	p.sc = NewScroller(ScrollerConfig{Env: env, Row: p.row, Text: p.text})
	p.sc.SetGutter(disasmGutter)
	return p
}

func (p *DisassemblyPane) ID() PaneID { return PaneDisassembly }

// Title is "Disassembly" and the function that the pane shows.
func (p *DisassemblyPane) Title() string {
	if !p.showsRows() {
		return "Disassembly"
	}
	title := "Disassembly  " + p.listing.Short()
	if p.browsing() {
		title += "  (browsing)"
	}
	return title
}

func (p *DisassemblyPane) SetFocused(focused bool) { p.sc.SetFocused(focused) }

func (p *DisassemblyPane) SetSize(w, h int) {
	p.w, p.h = max(w, 0), max(h, 0)
	p.sc.SetSize(w, h)
}

// StatusHint is the position of the cursor in the rows, or the search, while there are rows to show.
func (p *DisassemblyPane) StatusHint() string {
	if !p.showsRows() {
		return ""
	}
	return p.sc.StatusHint()
}

// Handle carries out the keys of the pane, and gives the navigation to the Scroller. It declines
// breakpoint.toggle and breakpoint.enable when the cursor is on no instruction.
func (p *DisassemblyPane) Handle(a Action) (bool, tea.Cmd) {
	switch a.ID {
	case ActBreakpointToggle:
		return p.toggleBreakpoint()
	case ActBreakpointEnable:
		return p.enableBreakpoint()
	case ActExecPoint:
		return true, p.followFrame()
	case DisasmActionBrowse:
		return true, p.browse()
	}
	if !p.showsRows() {
		return false, nil
	}
	return p.sc.Handle(a)
}

// HandleMouse puts the cursor on the row that is clicked and, in the gutter, toggles the instruction
// breakpoint there; the wheel scrolls.
func (p *DisassemblyPane) HandleMouse(ev PaneMouse) tea.Cmd {
	if !p.showsRows() {
		return nil
	}
	switch ev.Button {
	case tea.MouseWheelUp, tea.MouseWheelDown:
		p.sc.ScrollBy(ev.Delta)
	case tea.MouseLeft:
		lo, hi := p.sc.Visible()
		row := lo + ev.Y
		if ev.Y < 0 || row >= hi {
			return nil
		}
		p.sc.SetCursor(row)
		if ev.X < disasmGutter {
			_, cmd := p.toggleBreakpoint()
			return cmd
		}
	}
	return nil
}

// Update follows the session, and takes the answers of the pane's requests: see the documentation of the
// type, and of Pane for when the data of a stop is read.
func (p *DisassemblyPane) Update(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case ResyncMsg:
		p.drop()
		p.kind, p.fetched = p.env.Session().State().Kind, true
		p.syncFrame()
		p.syncMarks()
		return p.refresh()
	case AreaMsg:
		shown := m.Visible && !p.visible
		p.visible = m.Visible
		if shown {
			return p.refresh()
		}
	case client.StateChanged:
		if m.State.Kind != p.kind {
			p.kind, p.fetched = m.State.Kind, false
			if m.State.Kind == client.StateNotStarted {
				p.drop() // Another debuggee, which may number its functions another way.
			}
		}
		p.syncFrame()
	case client.Stopped:
		p.fetched, p.pin, p.ask, p.failed = true, nil, nil, ""
		p.syncFrame()
		return p.refresh()
	case client.SelectionChanged:
		p.syncFrame()
		if p.fetching() {
			return nil // The Stopped that ends the reading of the stop follows.
		}
		p.pin, p.ask, p.failed = nil, nil, ""
		return p.refresh()
	case client.Disconnected:
		p.syncFrame()
	case client.BreakpointsChanged, client.WatchpointRemoved:
		p.syncMarks()
	case GotoMsg:
		addr, ok := disasmParseAddr(m.Address)
		if ok {
			return p.pinTo(disasmTarget{Loc: "*" + disasmFormatAddr(addr), Cursor: addr, HasCursor: true})
		}
	case CommandResultMsg:
		d, ok := m.Result.(cmds.Disassembly)
		addr, parsed := disasmParseAddr(d.Position.Address)
		if m.Err == nil && ok && parsed {
			return p.pinTo(disasmTarget{Loc: "*" + disasmFormatAddr(addr)})
		}
	case ResponseMsg:
		return p.answered(m)
	}
	return nil
}

// fetching reports whether a stop is being read: the program has stopped, and client.Stopped has not come.
func (p *DisassemblyPane) fetching() bool {
	return p.kind == client.StateStopped && !p.fetched
}

// drop forgets the function, and what was asked for, and ignores the answers of the requests that
// were made.
func (p *DisassemblyPane) drop() {
	p.seq++
	p.want, p.pin, p.ask, p.failed = 0, nil, nil, ""
	p.dropListing()
}

func (p *DisassemblyPane) dropListing() {
	p.listing = nil
	p.sc.SetRows(0)
}

// setListing makes the listing what the pane shows.
func (p *DisassemblyPane) setListing(l *disasmListing) {
	p.listing = l
	p.sc.SetRows(l.Len())
}

// showsRows reports whether the pane draws the rows of its listing: it has one, and the selected frame is
// not one that has no instructions (the user's choice of a function is shown whatever the frame is).
func (p *DisassemblyPane) showsRows() bool {
	if p.listing == nil || p.listing.Len() == 0 {
		return false
	}
	return p.pin != nil || !p.frame.Valid || p.frame.Listable()
}

// browsing says that the user asked for a function that is not the one of the selected frame.
func (p *DisassemblyPane) browsing() bool {
	if p.pin == nil || p.listing == nil {
		return false
	}
	_, in := p.listing.RowOf(p.frame.Addr)
	return !(p.frame.Listable() && in)
}

// notice returns the line that stands in the place of the rows while there are none to show, which says why
// ("" while there are rows).
func (p *DisassemblyPane) notice() string {
	f := p.frame
	switch {
	case p.showsRows():
		return ""
	case p.pin == nil && f.Valid && !f.Listable():
		return f.UnlistedText()
	case p.listing != nil && p.listing.Len() == 0:
		return "no instructions"
	case p.failed != "":
		return p.failed
	case p.loading():
		return "reading the function…"
	}
	switch p.kind {
	case client.StateNotStarted:
		return "not started"
	case client.StateRunning:
		return "running"
	case client.StateStopped:
		switch {
		case !p.fetched:
			return "reading the stop…"
		case !p.frame.Valid:
			return "no frame selected"
		}
		return "no disassembly"
	case client.StateExited:
		return "exited"
	}
	return "disconnected"
}

// View draws the rows in view, or the line that says why there are none.
func (p *DisassemblyPane) View() string {
	if p.w <= 0 || p.h <= 0 {
		return ""
	}
	text := p.notice()
	if text == "" {
		return p.sc.View()
	}
	blank := strings.Repeat(" ", p.w)
	lines := make([]string, p.h)
	for i := range lines {
		lines[i] = blank
	}
	text = ansi.Truncate(text, max(p.w-disasmGutter, 0), "…")
	lines[0] = fitLine(strings.Repeat(" ", disasmGutter)+p.env.Theme().Dim.Apply(text), p.w)
	return strings.Join(lines, "\n")
}

// row draws row i of the listing: the place of a statement and its line of source dimmed, and an
// instruction with its marks, its ip dimmed, and the symbols that its operands stand for dimmed.
func (p *DisassemblyPane) row(i, _ int) string {
	r, th := p.listing.Row(i), p.env.Theme()
	if r.Kind != disasmInstr {
		return strings.Repeat(" ", disasmGutter) + th.Dim.Apply(r.Text)
	}
	line := p.gutter(r) + th.Dim.Apply(r.IP) + "  " + r.Mnemonic + " " + r.Operands
	if r.Comment != "" {
		line += " " + th.Dim.Apply("; "+r.Comment)
	}
	return line
}

func (p *DisassemblyPane) text(i int) string { return p.listing.Row(i).Text }
