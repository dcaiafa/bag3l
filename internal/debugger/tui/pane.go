package tui

import (
	tea "charm.land/bubbletea/v2"
)

// Pane is what the root model needs of every pane. There is one for each PaneID, made by its
// PaneFactory when the App is made and kept for its life, whether it is on the screen or not.
//
//   - The root owns the layout, the borders, the titles, the tabs and the focus highlighting. A
//     pane draws only its content, in the size that SetSize gave it.
//   - A pane never sees a key. The KeyParser of the root turns the keys of the Normal input state
//     into Actions, and Handle is offered the ones that are for the pane. Remapping a key needs no
//     change to a pane, and a pane is tested by sending it Actions.
//   - Update gets every other message: the notifications of the session (the values of package
//     client, with their text sanitized), ResyncMsg, the answers to the pane's own requests
//     (ResponseMsg), and the messages of package tui (CommandMsg, EchoMsg, GotoMsg and the rest of
//     messages.go). Everything that the root does not use itself is delivered to every pane, in
//     the order of the PaneID constants, so a pane ignores what is not its business.
//   - A pane never calls the network on the goroutine of Update, Handle or View, and keeps no
//     goroutine. It asks for data with Env.Async, whose answer is dropped if the program ran
//     meanwhile, and for the effects on the rest of the screen (a prompt, a message, a command, a
//     location) by returning the commands of Env.
//   - The mouse is the root's as well: it focuses the pane that is clicked, and a pane that wants
//     the click on its content, or the wheel, implements MouseHandler.
//
// All the methods are called on the goroutine of the Bubble Tea program.
type Pane interface {
	// ID is the PaneID that the pane was made for.
	ID() PaneID

	// Title is the text of the title of the pane, after its number: "Source  examples/wc.b3".
	// It may have text of the debuggee in it, which the root sanitizes (Screen.Tabs).
	Title() string

	// SetSize gives the size of the content area, in cells. It is called when the size changes
	// (the terminal, the layout, the zoom), also for the panes that are hidden behind a tab, so
	// that none is drawn in a stale size when it comes to the front. It is not called for a pane
	// that the layout leaves out at the size of the terminal: the size it had stays.
	SetSize(w, h int)

	// SetFocused says whether the pane has the focus: it draws its cursor line differently. In the
	// Command input state the console has it and the pane that had it does not.
	SetFocused(focused bool)

	// Handle is offered an action of the focused pane: the navigation, the actions of its own
	// bindings, and the global ones that are about the cursor of a code view (breakpoint.toggle,
	// breakpoint.enable and view.exec_point, which the root offers to the code pane of the mode
	// if the focused pane declines them). A pane that does not want the action returns handled
	// false; if the action is one that may decline (Action.MayDecline: "n" while no search is
	// active) the next binding of the key runs, and if not, nothing does.
	Handle(a Action) (handled bool, cmd tea.Cmd)

	// Update handles every other message, as above.
	Update(msg tea.Msg) tea.Cmd

	// View draws the content: Size.H lines of Size.W cells, joined by "\n". The root pads and cuts
	// what it gets, so a mistake of a pane cannot break the frame.
	View() string
}

// StatusHinter is implemented by a pane that has a short state to show at the right of the status
// bar while it has the focus: the position of the cursor ("Ln 12/5000"), or the active search
// ("/pattern [2/10]").
type StatusHinter interface {
	StatusHint() string
}

// The actions of the console line, which the root offers to the Console pane (LineHandler). They are
// not in the key map: their keys are fixed (Up, Down, Ctrl-r and Tab), and they are only offered in
// the Command state, where the keys edit the line.
const (
	ActLineHistoryPrev   ActionID = "line.history_prev"   // Up: an older entry of the history.
	ActLineHistoryNext   ActionID = "line.history_next"   // Down: a newer entry, and after the newest the line that was typed.
	ActLineHistorySearch ActionID = "line.history_search" // Ctrl-r: search the history backwards.
	ActLineComplete      ActionID = "line.complete"       // Tab: complete the word under the cursor.
)

// LineState is the console line as the root has it when it asks a LineHandler what to do with a key.
type LineState struct {
	// Text is what was typed after the prompt, on one line.
	Text string

	// Cursor is where the cursor is, as a byte offset into Text: 0 is before the first character
	// and len(Text) after the last, as cmdlang.Complete takes it.
	Cursor int
}

// LineEdit is the line that a LineHandler asks for: the text, and where the cursor is in it as a byte
// offset (clamped to the text). The root makes the text safe to show (SanitizeText) and keeps the
// cursor after the same characters.
type LineEdit struct {
	Text   string
	Cursor int
}

// LineHandler is implemented by the Console pane, to supply what the console line has no code for:
// the history (Up and Down, and Ctrl-r to search it) and the completion of the word under the cursor
// (Tab). The line belongs to the root: it draws it, edits it, and keeps the cursor on it. In the
// Command state it asks the pane about these four keys instead of editing the line (and edits it
// itself as before, if the pane does not implement LineHandler); the other keys are the line's. The
// one-shot prompts of the other panes have none of this.
//
// a is the action (ActLineHistoryPrev, ActLineHistoryNext, ActLineHistorySearch or ActLineComplete,
// with Keys the key that was pressed) and line is what is on the line now. The pane answers in
// two ways, which it may combine:
//
//   - edit, if it is not nil, is the new text and cursor of the line, made at once: the entry of
//     the history, the word completed.
//   - cmd is a command to run: the candidates of a completion listed in the scrollback with Env.Echo,
//     or, for a completion that has to ask the debuggee, a command that ends with Env.EditLine, which
//     the root applies only if the line still has the text it was made for.
//
// Both are nil for a key that does nothing (no older entry). The history belongs to the pane: it
// adds a line when it gets a CommandMsg that has Typed, and tells which of its entries it is on from
// what it did last.
type LineHandler interface {
	HandleLine(a Action, line LineState) (edit *LineEdit, cmd tea.Cmd)
}

// WheelLines is how many lines a step of the mouse wheel scrolls: the Delta of a wheel PaneMouse
// is plus or minus this.
const WheelLines = 3

// PaneMouse is a mouse event that the root model offers to a pane that has a HandleMouse (see
// MouseHandler). The root has done the hit test: the event is on the content area of the pane,
// which is the area that SetSize gave the size of, and a click on the title of the pane, on the
// label of a tab, on a border, or while an overlay is open is never offered.
type PaneMouse struct {
	// X and Y are the column and the row of the cell of the event, counted from the top-left
	// cell of the content area: 0 <= X < w and 0 <= Y < h of the last SetSize, whichever the pane
	// draws there (a gutter, a line of text, the arrow of a tree node, a row of a list).
	X, Y int

	// Button is what happened. It is tea.MouseLeft for a click (the press of the left button; its
	// release is not offered), and tea.MouseWheelUp or tea.MouseWheelDown for a step of the wheel.
	// Every other button, the release, the drag and the horizontal wheel are dropped by the root.
	Button tea.MouseButton

	// Delta is how many lines the wheel scrolls: WheelLines down (positive) or up (negative) for a
	// wheel event, and 0 for a click.
	Delta int
}

// MouseHandler is implemented by a pane that wants the mouse (spec 16.3): the placeholders do not,
// and a pane that does not still gets the focus when it is clicked. The root model makes the hit
// test, since it knows the layout, the tab that is in front in each slot and the zoom, so the
// pane only gets what is on its content area, in the coordinates of the area, and reacts:
//
//   - A click is offered after the root has given the pane the focus (and has left the Command
//     state, if the click is outside the console). It is what a pane makes of the cell that
//     decides: the Source and Disassembly panes toggle the breakpoint of the line when the
//     click is in the gutter (a request, with Env.Call) and put the cursor on the line when it is
//     in the text; a tree puts its cursor on the row, and expands or collapses the node when the
//     click is on its arrow; a list selects the row.
//   - A wheel event scrolls the pane by Delta lines, without moving the cursor. The root does not
//     give the pane the focus for it: the wheel scrolls the pane that is under the pointer, and
//     the focus stays where it was.
//
// HandleMouse is called on the goroutine of the program, like the rest of Pane, and returns a
// command, as Handle does. It is not offered an event while the screen is too small, nor while
// the help overlay or a question (the quit confirmation) is open, nor when Config.NoMouse is set.
// The console line, the last row of the content area of the slot of the console, is the root's:
// it is not on the area of the Console and Output panes.
type MouseHandler interface {
	HandleMouse(ev PaneMouse) tea.Cmd
}

// PaneFactory makes a pane. env is what the pane has of the root: keep it. The default factories
// are in DefaultPanes, and Config.Panes replaces them.
type PaneFactory func(env *Env) Pane

// DefaultPanes returns the factories of the panes of the debugger, one for each PaneID. They are
// the placeholders (pane_*.go), which a task replaces by writing the real pane in the same file,
// under the same constructor name: nothing else has to change.
func DefaultPanes() map[PaneID]PaneFactory {
	return map[PaneID]PaneFactory{
		PaneSource:      func(env *Env) Pane { return NewSourcePane(env) },
		PaneDisassembly: func(env *Env) Pane { return NewDisassemblyPane(env) },
		PaneVariables:   func(env *Env) Pane { return NewVariablesPane(env) },
		PaneWatch:       func(env *Env) Pane { return NewWatchPane(env) },
		PaneILStack:     func(env *Env) Pane { return NewILStackPane(env) },
		PaneStack:       func(env *Env) Pane { return NewStackPane(env) },
		PaneCoroutines:  func(env *Env) Pane { return NewCoroutinesPane(env) },
		PaneBreakpoints: func(env *Env) Pane { return NewBreakpointsPane(env) },
		PaneOutput:      func(env *Env) Pane { return NewOutputPane(env) },
		PaneConsole:     func(env *Env) Pane { return NewConsolePane(env) },
	}
}
