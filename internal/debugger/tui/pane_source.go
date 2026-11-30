package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// SourcePane is the Source pane (spec 16.2): a file of the program with line numbers, colored by the
// lexer of the language, and a gutter that says where the breakpoints are and where the program is.
//
// What it shows. The text of the file is the debuggee's (Session.SourceText, asked for with Env.Call,
// since a file is not about a stop). Each line is made safe to show (a tab is four spaces), and the text
// is lexed once, off the goroutine of the program; a text that does not lex has no colors. The gutter of
// a line is a space, its mark, a space, the number and two spaces. The marks are ● for a breakpoint, ○ for
// one that is disabled, ◌ for one that the debuggee could not bind, ▶ for the execution point (the
// innermost frame of Bag3l code of the selected coroutine) and ▷ for the line of the selected frame
// when that is another frame. A line that has a breakpoint and is also where the program is shows both,
// the breakpoint to the left of the arrow. A breakpoint is on the line that it is bound to (a source
// breakpoint that is not bound is on the line that was asked for, and a function or an instruction
// breakpoint is where it was bound, if that is in the file), and one that was set at a column is marked
// inside the line too, before the character that it stops at.
//
// What it follows. At a stop, and when another frame or coroutine is selected, the pane shows the file
// of the selected frame and puts the cursor on its line. Moving the cursor and scrolling do not change
// the frame, and "." (view.exec_point) goes back to it. A frame that has no source (a native function)
// leaves the file that was shown, and says so on the first row. A GotoMsg shows another place: the file,
// found as a breakpoint finds one, and the line (the cursor is a line, so the column is not used). The
// pane reads the session only while it is visible, and when it becomes visible, if something came
// meanwhile.
//
// The keys. The navigation and the search are the Scroller's. breakpoint.toggle ("b") removes the
// breakpoints that are on the cursor line, or adds one if there is none. With a count, the count is a
// column, as the debuggee counts them (from 1, in UTF-16 units of the line as the file has it, in which a
// tab is one), and only the breakpoints at that column are removed, or one is added there.
// breakpoint.enable ("B") disables the breakpoints that are enabled, or enables them if none is.
// value.print ("p") and watch.add_cursor ("w") run print and display on a name of the cursor line: the
// first identifier of it, or with a count the one at that column, or the first after it, taken with the
// identifiers that are joined to it by dots before it (str.fields), as a person would read the
// expression.
//
// Three more keys are in the files source_extras_*.go. source.open_file ("gf") opens a file of the program with a
// fuzzy picker: the one-shot prompt of the console line is where the user types, the pane lists the files
// that match in place of the file while it is open, and Enter opens the first (source_extras_pick.go).
// source.goto_definition ("gd") goes to the place where the function that the cursor line names is declared, found
// among the functions that the debuggee lists, as p and w find the name; a name that is no function of the program,
// and one that is several, are said on the status bar (source_extras_def.go). source.inline_values ("v") shows,
// and hides, the current values of the variables that the lines of the selected frame's function assign, dimmed at
// the end of each line; Config.InlineValues says whether they are shown from the start (source_extras_inline.go).
//
// What the console is told. The pane says to the executor which file it shows and which line the cursor is
// on (Executor.SetView), when either changes, so that what the commands of the console leave to "the file that
// is being viewed" is about it: "break 12" and "list 12" are the lines of that file, "+3" and "-3" and a break
// or a list with no location are relative to the line of the cursor. It is the frame's file and line while the
// pane follows the frame, so nothing changes for the commands then; it is what changes when another file is
// gone to (a breakpoint of the Breakpoints pane), or the cursor moves away from the execution point. The root
// and the executor go back to the selected frame when the program runs or a frame or a coroutine is selected,
// and the pane tells again when it follows the new frame to another place.
//
// The mouse. A click in the gutter toggles the breakpoints of the line, as "b" does, a click on the text
// puts the cursor on its line, and the wheel scrolls.
type SourcePane struct {
	env *Env
	sc  *Scroller

	w, h    int
	visible bool // The pane is drawn (AreaMsg).
	stale   bool // The session moved, or the panes resynchronized, while the pane did not read it: follow when it is visible.

	file    *sourceFile  // The file that is shown, nil if none is.
	marks   *sourceMarks // What the breakpoints say of it: never nil.
	want    sourceWant   // The place that the pane was last asked to show.
	loading map[string]bool
	failed  string // Why the file in want could not be read, if it could not.

	top, sel  sourceSpot // The execution point, and the selected frame when that is another; zero if none.
	noSource  bool       // The selected frame has no source: the first row says so.
	frameName string     // Its name.
	native    bool       // It is a native function.

	told cmds.View // What the executor was last told that the pane shows (tell).

	picker *sourcePicker // The picker of gf, while it is open: it is drawn in place of the file. Nil if none is.
	values sourceValues  // The inline values.
}

var (
	_ Pane         = (*SourcePane)(nil)
	_ StatusHinter = (*SourcePane)(nil)
	_ MouseHandler = (*SourcePane)(nil)
)

// NewSourcePane makes the pane. env is what it has of the root: keep it.
func NewSourcePane(env *Env) *SourcePane {
	p := &SourcePane{env: env, loading: make(map[string]bool)}
	p.marks = newSourceMarks(nil, nil)
	p.sc = NewScroller(ScrollerConfig{Env: env, Row: p.row, Text: p.text})
	p.values.On = env.InlineValues()
	return p
}

// ID returns PaneSource.
func (p *SourcePane) ID() PaneID { return PaneSource }

// Title returns "Source" and the path of the file that is shown.
func (p *SourcePane) Title() string {
	if p.file == nil {
		return "Source"
	}
	return "Source  " + p.file.Title()
}

// SetSize gives the size of the content area.
func (p *SourcePane) SetSize(w, h int) {
	p.w, p.h = max(w, 0), max(h, 0)
	p.layout()
}

// SetFocused says whether the pane has the focus: the cursor line is in reverse video if it has.
func (p *SourcePane) SetFocused(focused bool) { p.sc.SetFocused(focused) }

// StatusHint returns the position of the cursor, or the search that is active (StatusHinter). There is
// nothing to say while no file is shown.
func (p *SourcePane) StatusHint() string {
	if p.file == nil {
		return ""
	}
	return p.sc.StatusHint()
}

// Handle carries out an action of the focused pane, or of the code pane of the source mode.
func (p *SourcePane) Handle(a Action) (bool, tea.Cmd) {
	defer p.tell()
	defer p.layout()
	switch a.ID {
	case ActBreakpointToggle:
		return p.toggleKey(a.Count)
	case ActBreakpointEnable:
		return p.enableKey(a.Count)
	case ActExecPoint:
		return p.execPoint()
	case ActPrint:
		return p.identKey("print", a.Count)
	case ActWatchCursor:
		return p.identKey("display", a.Count)
	case ActOpenFile:
		return true, p.openPicker()
	case ActGotoDefinition:
		return p.gotoDefinition(a.Count)
	case ActInlineValues:
		return true, p.toggleInline()
	}
	return p.sc.Handle(a)
}

// HandleMouse handles a click or a step of the wheel on the content of the pane (MouseHandler).
func (p *SourcePane) HandleMouse(ev PaneMouse) tea.Cmd {
	defer p.tell()
	if p.picker != nil {
		return nil // The files that match are in the place of the lines.
	}
	if ev.Delta != 0 {
		p.sc.ScrollBy(ev.Delta)
		return nil
	}
	row, ok := p.rowAt(ev.Y)
	if ev.Button != tea.MouseLeft || !ok {
		return nil
	}
	if ev.X < p.gutterWidth() {
		return p.toggleAt(row+1, 0)
	}
	p.sc.SetCursor(row)
	return nil
}

// Update handles the messages that are not actions: the notifications of the session, which say when
// to read it, and the answers to the pane's own requests. The inline values and "gd" see them after the
// rest of the pane does (extrasUpdate).
func (p *SourcePane) Update(msg tea.Msg) tea.Cmd {
	return tea.Batch(p.onMessage(msg), p.extrasUpdate(msg))
}

// onMessage is Update for the file that the pane shows, the frame that it follows and the breakpoints.
func (p *SourcePane) onMessage(msg tea.Msg) tea.Cmd {
	defer p.tell()
	defer p.layout()
	switch m := msg.(type) {
	case ResyncMsg:
		p.stale = true
		p.noFrame()
		p.refreshMarks()
		return p.moved()
	case AreaMsg:
		p.visible = m.Visible
		if p.visible && p.stale {
			return p.follow()
		}
	case client.StateChanged:
		if m.State.Kind != client.StateStopped {
			p.noFrame() // The program ran, or is gone: nobody is at a line.
		}
	case client.Disconnected:
		p.noFrame()
	case client.Stopped, client.SelectionChanged:
		return p.moved()
	case client.BreakpointsChanged:
		p.refreshMarks()
	case GotoMsg:
		return p.goTo(m)
	case ResponseMsg:
		switch tag := m.Tag.(type) {
		case sourceLoad:
			return p.loaded(tag, m)
		case sourceEdit:
			return p.edited(m)
		}
	}
	return nil
}

// tell tells the executor what the pane shows, if that is not what it was told last: the file, and the line
// that the cursor is on. A pane that shows no file tells nothing.
func (p *SourcePane) tell() {
	if p.file == nil {
		return
	}
	v := cmds.View{File: p.file.Path(), Line: p.sc.Cursor() + 1}
	if v == p.told {
		return
	}
	p.told = v
	p.env.Executor().SetView(v)
}

// identKey runs the command on the name that the cursor line has, with the count as a column.
func (p *SourcePane) identKey(command string, col int) (bool, tea.Cmd) {
	if p.file == nil {
		return false, nil
	}
	line := p.sc.Cursor()
	name, ok := p.file.Ident(line, col)
	if !ok {
		return true, p.env.Flash(fmt.Sprintf("no identifier on line %d", line+1))
	}
	return true, p.env.Exec(command + " " + name)
}
