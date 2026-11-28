package cmds

// Result is the answer of a command that succeeded. It is one of the types of this
// file, as a value and not a pointer, and carries data only: no text that is made to
// be shown, which each front end makes in its own way (line mode prints it, the TUI
// draws it, --json marshals it). A front end tells the types apart with a type
// switch, or with Kind, whose values are stable and are what a program that reads
// the JSON switches on. Every field is exported and has the name it has in JSON; a
// slice is never shared with the session.
type Result interface {
	// Kind names the kind of answer: "stop", "exited", "backtrace" and so on.
	Kind() string
}

// Position is a place: a point of a source file, or an instruction, or both. A field
// that is not known is zero.
type Position struct {
	// File is the path that the compiler recorded for the file, which is what
	// Session.Sources lists it by. Line and Column count from 1. Column is in the unit
	// that the debuggee reports, UTF-16 code units, which is the byte for ASCII.
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Column int    `json:"column,omitempty"`

	// Address is the address of an instruction, in the form of spec 13.3: "0x" and
	// 16 hex digits.
	Address string `json:"address,omitempty"`
}

// Frame is a frame of a call stack.
type Frame struct {
	// Index is the position in its stack: 0 is the innermost frame.
	Index int `json:"index"`

	// ID is the frame's id for the requests about it (scopes), which is valid until
	// the program runs again.
	ID int `json:"id"`

	// Function is the name that the stack shows for the function.
	Function string `json:"function"`

	// Native says that the frame is that of a native function, which has no source.
	Native bool `json:"native,omitempty"`

	// Selected says that the frame is the selected frame of the selected coroutine.
	Selected bool `json:"selected,omitempty"`

	Position
}

// Value is a value as the debuggee renders it.
type Value struct {
	// Name is how the value is written in an expression: "$ret[0]".
	Name  string `json:"name"`
	Value string `json:"value"`
	Type  string `json:"type,omitempty"`
}

// Stop is the answer of the commands that run the program: the program stopped. It is
// also what pause answers, and what the other commands that run the program answer
// when the program stops somewhere else than where they meant (a breakpoint during a
// step).
type Stop struct {
	// Reason is the reason of the stopped event (spec 13.4): "entry", "step",
	// "breakpoint", "function breakpoint", "instruction breakpoint", "data
	// breakpoint", "exception" or "pause". Description and Text are the event's, and
	// say more about a stop for an error.
	Reason      string `json:"reason"`
	Description string `json:"description,omitempty"`
	Text        string `json:"text,omitempty"`

	// Coroutine is the id of the coroutine that the stop is reported for.
	Coroutine int `json:"coroutine"`

	// Breakpoints are the ids (Breakpoint.ID) of the breakpoints that were hit.
	Breakpoints []int `json:"breakpoints,omitempty"`

	// Frame is the frame that the stop selected: the innermost frame of Bag3l code of
	// the coroutine. It is nil if the stack of the stop is not known.
	Frame *Frame `json:"frame,omitempty"`

	// Ret is $ret: the values that the function returned, when the stop is the end of
	// finish and the function returned some. Name is "$ret[0]" and so on.
	Ret []Value `json:"ret,omitempty"`
}

// Exited is the answer of a command that runs the program, when the program ends
// instead of stopping, and of kill.
type Exited struct {
	// ExitCode is 0 for a clean exit and 1 for any error, which ending the program
	// with kill is (spec 5).
	ExitCode int `json:"exitCode"`
}

// Detached is the answer of detach: the debuggee goes on, without breakpoints, and
// the session is disconnected.
type Detached struct{}

// Quit is the answer of quit: the front end is to exit. The executor has done what
// quitting is for the debuggee.
type Quit struct {
	// Detached is set when the debuggee was left running (attach mode), and Killed
	// when it was told to end (launch mode). Neither is set when there was no
	// debuggee to tell, because the program had exited or the connection had ended.
	Detached bool `json:"detached,omitempty"`
	Killed   bool `json:"killed,omitempty"`
}

// ConfirmAction says what a command asks to be confirmed.
type ConfirmAction string

const (
	// ConfirmDeleteAll: delete without ids removes every breakpoint.
	ConfirmDeleteAll ConfirmAction = "delete-all"

	// ConfirmDetachStopped: quit in attach mode, while the program is stopped, leaves
	// the program running.
	ConfirmDetachStopped ConfirmAction = "detach-stopped"
)

// ConfirmationNeeded is the answer of a command that does nothing until the user
// agrees. The executor does not ask: a front end does, in its own way, and runs the
// command again with Executor.ExecuteConfirmed if the answer is yes.
type ConfirmationNeeded struct {
	// Command is the canonical name of the command, such as "delete".
	Command string        `json:"command"`
	Action  ConfirmAction `json:"action"`

	// Count is how many breakpoints ConfirmDeleteAll removes.
	Count int `json:"count,omitempty"`
}

// Breakpoint is an entry of the breakpoint list.
type Breakpoint struct {
	// ID is the id that the commands take.
	ID int `json:"id"`

	// Target is what was asked for.
	Target Target `json:"target"`

	Enabled bool `json:"enabled"`

	// Verified says that the debuggee bound the breakpoint, to Bound; if it did not,
	// Message says why.
	Verified bool     `json:"verified"`
	Message  string   `json:"message,omitempty"`
	Bound    Position `json:"bound"`

	// InFunction is the name of the function that contains the place that the
	// breakpoint is bound to, when it is known.
	InFunction string `json:"inFunction,omitempty"`

	// Hits is the number of stops that the breakpoint caused since the session began.
	Hits int `json:"hits"`
}

// BreakpointAdded is the answer of break.
type BreakpointAdded struct {
	Breakpoint Breakpoint `json:"breakpoint"`
}

// BreakpointList is the answer of breakpoints: the whole list, by id.
type BreakpointList struct {
	Breakpoints []Breakpoint `json:"breakpoints"`
}

// Deleted is the answer of delete and clear.
type Deleted struct {
	IDs []int `json:"ids"`
}

// Toggled is the answer of enable and disable.
type Toggled struct {
	Enabled bool  `json:"enabled"`
	IDs     []int `json:"ids"`
}

// Stack is the call stack of a coroutine.
type Stack struct {
	Coroutine int    `json:"coroutine"`
	Name      string `json:"name,omitempty"`

	// Frames are the innermost first, as many as the command asked for and the session
	// has. Total is how many the stack has.
	Frames []Frame `json:"frames"`
	Total  int     `json:"total"`
}

// Backtrace is the answer of backtrace: the stack of the selected coroutine, or with
// -a the stacks of all the coroutines that are live.
type Backtrace struct {
	All    bool    `json:"all"`
	Stacks []Stack `json:"stacks"`
}

// SelectedFrame is the answer of frame, up and down: the frame that is selected now.
type SelectedFrame struct {
	Frame Frame `json:"frame"`

	// Total is the number of frames of the stack.
	Total int `json:"total"`
}

// Coroutine is a coroutine of the stopped program.
type Coroutine struct {
	ID   int    `json:"id"`
	Name string `json:"name"`

	// State is "running" (the one that stopped), "ready", "blocked" or "exited".
	// BlockedIn is the native function a blocked coroutine is in, and Entry the
	// function the coroutine started with.
	State     string `json:"state"`
	BlockedIn string `json:"blockedIn,omitempty"`
	Entry     string `json:"entry,omitempty"`

	// Function and Position say where the coroutine is: its innermost frame of Bag3l
	// code, which for a blocked coroutine is the call of the native function.
	Function string `json:"function,omitempty"`
	Position

	// Selected says that the commands that need a frame use this coroutine.
	Selected bool `json:"selected,omitempty"`
}

// CoroutineList is the answer of coroutines.
type CoroutineList struct {
	Coroutines []Coroutine `json:"coroutines"`
}

// SelectedCoroutine is the answer of coroutine: the coroutine that is selected now,
// and its selected frame, which is nil if its stack is not known.
type SelectedCoroutine struct {
	Coroutine Coroutine `json:"coroutine"`
	Frame     *Frame    `json:"frame,omitempty"`
}

// Signaled is the answer of signal.
type Signaled struct {
	Signal string `json:"signal"`
}

// StdinSent is the answer of stdin: Bytes is what was sent, with the newline.
type StdinSent struct {
	Bytes int `json:"bytes"`
}

func (Stop) Kind() string               { return "stop" }
func (Exited) Kind() string             { return "exited" }
func (Detached) Kind() string           { return "detached" }
func (Quit) Kind() string               { return "quit" }
func (ConfirmationNeeded) Kind() string { return "confirm" }
func (BreakpointAdded) Kind() string    { return "breakpoint" }
func (BreakpointList) Kind() string     { return "breakpoints" }
func (Deleted) Kind() string            { return "deleted" }
func (Toggled) Kind() string            { return "toggled" }
func (Backtrace) Kind() string          { return "backtrace" }
func (SelectedFrame) Kind() string      { return "frame" }
func (CoroutineList) Kind() string      { return "coroutines" }
func (SelectedCoroutine) Kind() string  { return "coroutine" }
func (Signaled) Kind() string           { return "signaled" }
func (StdinSent) Kind() string          { return "stdin" }
