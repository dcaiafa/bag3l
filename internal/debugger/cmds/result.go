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

	// Changes say what changed, for a stop with the reason "data breakpoint": a change for
	// each watchpoint that was hit, in the order of Breakpoints. They are empty if the
	// session could not fetch them (Description and Text have what the debuggee wrote).
	Changes []StopChange `json:"changes,omitempty"`

	// Error says which error the program stopped at, and which filter stopped it, for a
	// stop with the reason "exception". It is nil for every other stop, and for one at an
	// error that the session could not fetch it for.
	Error *StopError `json:"error,omitempty"`
}

// StopError is the error that a stop with the reason "exception" is at (spec 9.4): which
// filter stopped the program, and what the debuggee says of the error. The program is at
// the raise site, before the error has unwound anything, and the frames of the stop are
// its stack.
type StopError struct {
	// Filter is the filter that stopped the program: "runtime", "uncaught" or "throw". When
	// two would have, it is the more specific: uncaught, for an error that no try block
	// will catch, whatever the throw filter says.
	Filter string `json:"filter"`

	// Message is the message of the error, which is text of the debuggee. The debuggee cuts
	// it at a few thousand characters.
	Message string `json:"message"`

	// Catchable says that a try/catch of the program can catch an error of this kind: it
	// is false for a runtime error (the filter runtime), which nothing can.
	Catchable bool `json:"catchable"`

	// WillBeCaught says that a try block of the program will catch this error as it
	// unwinds, which is the debuggee's prediction (spec 9.4: exact for Bag3l frames, best
	// effort across native functions). It is false for a runtime error.
	WillBeCaught bool `json:"willBeCaught"`
}

// DataValue is the value that a watched location had at an instant, as the debuggee renders
// it (spec 10.2).
type DataValue struct {
	// Absent says that the location had no value then: an entry of a map that was not there,
	// or was deleted, and an index past the end of a list.
	Absent bool `json:"absent,omitempty"`

	// Value is the summary of the value, and Type its type name.
	Value string `json:"value,omitempty"`
	Type  string `json:"type,omitempty"`
}

// StopChange is a change that a stop at a data breakpoint is for (spec 9.5): a watched
// location that the program changed, and its value before the instruction that did it and
// after.
type StopChange struct {
	// Breakpoint is the id of the watchpoint in the breakpoint list. It is 0 if the list
	// has no such entry.
	Breakpoint int `json:"breakpoint"`

	// Expr is what the watchpoint watches, as the debuggee names it: "n", "xs[2]".
	Expr string `json:"expr"`

	// Old and New are the values before and after.
	Old DataValue `json:"old"`
	New DataValue `json:"new"`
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

// Reconnected is the answer of reconnect: the session is connected to the debuggee again, and
// what the debuggee is doing is told as it is for any program, by the events that follow (a
// program that was stopped is stopped, and the stop is a notification of the session).
type Reconnected struct{}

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

	// Description is what the debuggee said that a data breakpoint, a watchpoint, watches
	// when it was asked for it: the location and where it is ("n (local of main)"). It is
	// empty for the other kinds. A watchpoint has no Bound: it is bound to a location of
	// the program, and not to a place of the code.
	Description string `json:"description,omitempty"`

	// Hits is the number of stops that the breakpoint caused since the session began.
	Hits int `json:"hits"`
}

// BreakpointAdded is the answer of break.
type BreakpointAdded struct {
	Breakpoint Breakpoint `json:"breakpoint"`
}

// WatchpointAdded is the answer of watch: the new entry of the breakpoint list, a
// Breakpoint with the target of kind "data". Verified says that the debuggee watches the
// location, and the program is slower while one does (spec 9.5); if it did not bind it,
// Message says why.
type WatchpointAdded struct {
	Breakpoint Breakpoint `json:"breakpoint"`
}

// WatchpointRemoved is what a front end is told when the debuggee removes a watchpoint by
// itself, because what it watched is gone: the frame of the variable has exited, or its
// coroutine has ended (spec 9.5). It is not the answer of a command (it has no Kind). The
// entry is not in the list any more: Breakpoint is what it was, with its hits.
type WatchpointRemoved struct {
	Breakpoint Breakpoint `json:"breakpoint"`

	// Reason says why, in the words of the debuggee.
	Reason string `json:"reason"`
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

// Variable is a variable of a scope as the debuggee renders it (spec 10.2). It is not
// expanded: what its children are is for print -d, and for a front end that asks the
// session.
type Variable struct {
	// Name is how the scope calls the variable. It is the name in the program for a
	// local, a parameter, a capture and a global, args[N] for an argument that has no
	// parameter, argN for an argument of a native function, the name of the register
	// ("ip"), and for a slot of the IL stack its index, its role and its name ("1 local
	// n").
	Name  string `json:"name"`
	Value string `json:"value"`

	// Type is the type of the value (spec 10.2). For a slot of the IL stack it begins
	// with the role of the slot: "local Int".
	Type string `json:"type,omitempty"`

	// HasChildren says that the value has parts: the elements of a list, the entries
	// of a map, the captures of a closure.
	HasChildren bool `json:"hasChildren,omitempty"`
}

// VariableList is the answer of locals, args, captures, globals, stack and regs: the
// variables of one scope of the selected frame, in the order the debuggee lists them.
type VariableList struct {
	// Scope is the name that the debuggee gives the scope (spec 10.1): "Locals",
	// "Arguments", "Captures", "Globals", "IL Stack" or "Registers".
	Scope string `json:"scope"`

	// Frame is the frame that the variables are of.
	Frame Frame `json:"frame"`

	Variables []Variable `json:"variables"`

	// Total is how many variables the scope has: more than len(Variables) when the
	// debuggee gave only the first page of them (at most 10,000).
	Total int `json:"total"`
}

// SourceLine is a line of a listing.
type SourceLine struct {
	// Number counts from 1.
	Number int    `json:"number"`
	Text   string `json:"text"`

	// Current says that the selected frame is at this line, which a listing of its file
	// marks as the line that is being run.
	Current bool `json:"current,omitempty"`

	// Breakpoints are the ids of the enabled breakpoints that the line has: the ones
	// bound to it, and the ones asked for it that are not bound.
	Breakpoints []int `json:"breakpoints,omitempty"`
}

// SourceListing is the answer of list: some of the lines of a file. The text is the
// debuggee's, and is not made fit to be shown.
type SourceListing struct {
	// File is the path that the compiler recorded for the file.
	File  string       `json:"file"`
	Lines []SourceLine `json:"lines"`

	// Total is the number of lines that the file has.
	Total int `json:"total"`
}

// Instruction is an instruction of a disassembly.
type Instruction struct {
	// Address is always set. File and Line are where the source says the instruction
	// is, and are set only where the position table has an entry that starts at it.
	// Column is set if that entry is the start of a statement.
	Position

	// Text is the mnemonic and the operands, decoded and explained, as the debuggee
	// writes them.
	Text string `json:"text"`

	// Current says that the selected frame is at this instruction.
	Current bool `json:"current,omitempty"`

	// Breakpoints are the ids of the enabled breakpoints that are bound to it.
	Breakpoints []int `json:"breakpoints,omitempty"`
}

// Disassembly is the answer of disassemble: the instructions of a function.
type Disassembly struct {
	// Function is the qualified name: the package, a dot and the name ("main.add").
	Function string `json:"function"`

	// Position is where the function is declared, when it is known, and the address of
	// its first instruction.
	Position

	Instructions []Instruction `json:"instructions"`

	// Total is the number of instructions that the function has, which is more than
	// len(Instructions) when it has more than 65,536, the most that is listed.
	Total int `json:"total"`
}

// SourceFile is a file that the program was compiled from.
type SourceFile struct {
	// Path is the path that the compiler recorded.
	Path string `json:"path"`

	// Checksum is the SHA-256 of the text, in hex, if the debuggee gave one.
	Checksum string `json:"checksum,omitempty"`
}

// SourceList is the answer of info sources.
type SourceList struct {
	Sources []SourceFile `json:"sources"`
}

// FunctionInfo is a function of Bag3l, in the answer of info functions.
type FunctionInfo struct {
	// Name is qualified: the package, a dot and the name ("main.add", "main.$anon").
	Name string `json:"name"`

	// Kind is "func", "closure", "iterBody", "deferThunk", "pkgMain" or "unknown".
	Kind string `json:"kind"`

	// Position is where the function is declared (not set for a function that the
	// compiler made) and the address of its first instruction.
	Position

	// Instructions is the number of instructions that it has.
	Instructions int `json:"instructions"`
}

// FunctionList is the answer of info functions: the functions whose name matches, in
// the order of the program's packages and then the order the compiler made them in.
type FunctionList struct {
	Functions []FunctionInfo `json:"functions"`
}

// ImportInfo is a package that another imports.
type ImportInfo struct {
	// Name is what the code of the importing package calls it, and Package the name of
	// the package that it is.
	Name    string `json:"name"`
	Package string `json:"package"`

	// File is the file whose import it is. It is empty for an import that every file
	// of the package has.
	File string `json:"file,omitempty"`
}

// GlobalInfo is a named global variable of a package.
type GlobalInfo struct {
	Name string `json:"name"`

	// Position is where it is declared, if that is known.
	Position
}

// PackageInfo is a package of the program.
type PackageInfo struct {
	// Name is the name that a builtin package is registered under, and the path that
	// any other was imported by.
	Name string `json:"name"`

	// Builtin says that the package is part of the standard library, which has no
	// source.
	Builtin bool         `json:"builtin,omitempty"`
	Imports []ImportInfo `json:"imports,omitempty"`
	Globals []GlobalInfo `json:"globals,omitempty"`
}

// PackageList is the answer of info packages, in the order of the program's list of
// packages, which ends with the main package.
type PackageList struct {
	Packages []PackageInfo `json:"packages"`
}

// DebuggeeStatus is what the debuggee says of itself (bag3l/status, spec 13.5).
type DebuggeeStatus struct {
	// State is the debuggee's own: "waiting", "running", "stopped" or "exited".
	State      string `json:"state"`
	StopReason string `json:"stopReason,omitempty"`

	// Program, Args and WorkingDirectory are what the debuggee was started with.
	Program          string   `json:"program"`
	Args             []string `json:"args"`
	WorkingDirectory string   `json:"workingDirectory"`

	VMVersion       string `json:"vmVersion"`
	ProtocolVersion int    `json:"protocolVersion"`
}

// Status is the answer of status: what the session knows of the program, and what the
// debuggee says.
type Status struct {
	// State is the run state of the session: "not started", "running", "stopped",
	// "exited" or "disconnected". Stop, Exited and Error are set for the last three.
	State string `json:"state"`

	// Stop is why the program stopped. It has no Frame: Selected has it.
	Stop *Stop `json:"stop,omitempty"`

	// Exited has the exit code of a program that ended, and Error says why the
	// connection ended, when it did.
	Exited *Exited `json:"exited,omitempty"`
	Error  string  `json:"error,omitempty"`

	// Selected is the coroutine and the frame that the commands that need a frame use.
	// It is set when the program is stopped.
	Selected *SelectedCoroutine `json:"selected,omitempty"`

	// Mode is "source" or "il".
	Mode string `json:"mode"`

	// Debuggee is what the debuggee answered to bag3l/status, or nil, and then
	// DebuggeeError says why: there is no connection to ask on, for one.
	Debuggee      *DebuggeeStatus `json:"debuggee,omitempty"`
	DebuggeeError string          `json:"debuggeeError,omitempty"`
}

// ModeSet is the answer of mode: the mode that is set now.
type ModeSet struct {
	Mode string `json:"mode"`
}

// RunScript is the answer of source: the front end is to read the commands in File and
// run them. The executor does not: the loop, what a failing command does to it and
// how scripts nest are the front end's.
type RunScript struct {
	// File is the name as the user wrote it.
	File string `json:"file"`
}

// Help is the answer of help.
type Help struct {
	// Command is the canonical name of the command that Text is about, or empty for the
	// help of the whole language. It is "topic" in JSON, since "command" is the member of
	// --json that says which command was answered.
	Command string `json:"topic,omitempty"`

	// Text is the help text of cmdlang, in lines that fit in 80 columns.
	Text string `json:"text"`
}

// ValueNode is a value as print shows it: the summary that the debuggee renders for it
// (spec 10.2) and, as far as print went, its parts, each a ValueNode of its own.
type ValueNode struct {
	// Name is what the value is called by the one it is a part of: "[0]" for an element
	// of a list, the key for an entry of a map ("name", `["a b"]`, "[7]"), the name of a
	// capture for a closure. It is empty for the value that print was asked for.
	Name string `json:"name,omitempty"`

	// Value is the summary, which is one line, and Type the type of the value (spec
	// 10.2).
	Value string `json:"value"`
	Type  string `json:"type,omitempty"`

	// Raw says that Value is the whole text of a string, as it is and with no quotes
	// (print -r), and not a summary. Note is then set if the text is not whole: the
	// debuggee gives at most 1,048,576 characters of a string, and says how many it has,
	// as in "… (3000000 chars)".
	Raw  bool   `json:"raw,omitempty"`
	Note string `json:"note,omitempty"`

	// Total is how many parts the value has: the elements of a list, the entries of a
	// map, the captures of a closure, the two fields of an error. A string has none
	// that print shows. Children are the parts that print read, the first of them, and
	// there are fewer than Total when the limit on the parts of one value cut them
	// (PrintChildLimit), or none when the depth that was asked for ran out before it
	// came to this value.
	Total    int         `json:"total,omitempty"`
	Children []ValueNode `json:"children,omitempty"`
}

// Printed is the answer of print: the value of the expression and, down to the depth
// that was asked for, its parts.
type Printed struct {
	// Expr is the expression as it was written.
	Expr  string    `json:"expr"`
	Value ValueNode `json:"value"`
}

// Assigned is the answer of set: the lvalue, as Name, and the value that it has now, as
// the debuggee reads it back. It says that the value is not available if it could not
// be read, and the assignment was made all the same.
type Assigned struct {
	Value Value `json:"value"`
}

// TypeOf is the answer of whatis.
type TypeOf struct {
	// Expr is the expression as it was written.
	Expr string `json:"expr"`

	// TypeName is the type of its value as the language reports it ("Int", "str",
	// "list"): Value.Type of the answer of print. It is TypeName, and "type" is not its
	// name in JSON, because the object that has it is of a type already.
	TypeName string `json:"typeName"`
}

// Display is a display expression (the display command) and what it was at a stop.
type Display struct {
	// ID is the number that undisplay takes. Expr is the expression as it was written.
	ID   int    `json:"id"`
	Expr string `json:"expr"`

	// Value and Type are those of the answer of print, for the value of the expression in
	// the selected frame, evaluated in the watch context (spec 13.3). Error is why it has
	// none: the text of the failure of the evaluation (the first line of it), which a
	// display that fails at a stop shows in place of a value. All three are empty if the
	// expression was not evaluated, which is so for one that display added while the
	// program was not stopped.
	Value string `json:"value,omitempty"`
	Type  string `json:"type,omitempty"`
	Error string `json:"error,omitempty"`
}

// DisplayAdded is the answer of display: the new display expression, and what it is
// now if the program was stopped.
type DisplayAdded struct {
	Display Display `json:"display"`
}

// Undisplayed is the answer of undisplay: the numbers of the display expressions that it
// removed, which are all of them if it was given none, and then there may be none.
type Undisplayed struct {
	IDs []int `json:"ids"`
}

// ErrorFilter is one of the error filters of spec 9.4, and whether it is on.
type ErrorFilter struct {
	// Name is the name that catch takes: "runtime", "uncaught" or "throw".
	Name string `json:"name"`

	// On says that the filter stops the program at the errors that it is for.
	On bool `json:"on"`
}

// ErrorFilterList is the answer of catch: the filters that the command was about, in the
// order runtime, uncaught, throw, as they are now. That is all three for catch with no
// filter, whatever it does (catch, catch on, catch off), and the one that the command
// names otherwise (catch throw, catch throw on).
type ErrorFilterList struct {
	Filters []ErrorFilter `json:"filters"`
}

func (Stop) Kind() string               { return "stop" }
func (Exited) Kind() string             { return "exited" }
func (Detached) Kind() string           { return "detached" }
func (Reconnected) Kind() string        { return "reconnected" }
func (Quit) Kind() string               { return "quit" }
func (ConfirmationNeeded) Kind() string { return "confirm" }
func (BreakpointAdded) Kind() string    { return "breakpoint" }
func (WatchpointAdded) Kind() string    { return "watchpoint" }
func (BreakpointList) Kind() string     { return "breakpoints" }
func (Deleted) Kind() string            { return "deleted" }
func (Toggled) Kind() string            { return "toggled" }
func (Backtrace) Kind() string          { return "backtrace" }
func (SelectedFrame) Kind() string      { return "frame" }
func (CoroutineList) Kind() string      { return "coroutines" }
func (SelectedCoroutine) Kind() string  { return "coroutine" }
func (Signaled) Kind() string           { return "signaled" }
func (StdinSent) Kind() string          { return "stdin" }
func (VariableList) Kind() string       { return "variables" }
func (SourceListing) Kind() string      { return "listing" }
func (Disassembly) Kind() string        { return "disassembly" }
func (SourceList) Kind() string         { return "sources" }
func (FunctionList) Kind() string       { return "functions" }
func (PackageList) Kind() string        { return "packages" }
func (Status) Kind() string             { return "status" }
func (ModeSet) Kind() string            { return "mode" }
func (RunScript) Kind() string          { return "source" }
func (Help) Kind() string               { return "help" }
func (Printed) Kind() string            { return "value" }
func (Assigned) Kind() string           { return "assigned" }
func (TypeOf) Kind() string             { return "type" }
func (DisplayAdded) Kind() string       { return "display" }
func (Undisplayed) Kind() string        { return "undisplayed" }
func (ErrorFilterList) Kind() string    { return "filters" }
