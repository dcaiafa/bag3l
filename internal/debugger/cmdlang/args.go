package cmdlang

import "fmt"

// Args holds the parsed arguments of a Command. It is a closed sum type: its
// dynamic type is always one of the *Args structs below (as values, not
// pointers), and which one is a function of Command.Name. The doc comment of
// each struct lists the commands that produce it. An executor switches on
// Command.Name and type-asserts the arguments, or switches on the type when
// the commands that share a shape are handled alike:
//
//	switch a := cmd.Args.(type) {
//	case cmdlang.BreakArgs:
//	    if a.Loc == nil { /* current line */ }
//	case cmdlang.CountArgs:
//	    for range a.Count { /* … */ }
//	}
//
// Expressions are not parsed by this package. They are carried as text,
// trimmed of blanks, for the debuggee to compile.
type Args interface {
	isArgs()
}

// NoArgs is the arguments of a command that takes none: continue, finish,
// pause, restart, kill, detach, quit, breakpoints, coroutines, locals, args,
// captures, stack, regs and status.
type NoArgs struct{}

// CountArgs is the arguments of next, step, nexts, steps, nexti, stepi, up and
// down: an optional repeat count.
type CountArgs struct {
	// Count is at least 1. It is 1 when the argument is absent.
	Count int
}

// SignalArgs is the arguments of signal.
type SignalArgs struct {
	// Signal is the name of the signal in its canonical form: upper case with
	// the SIG prefix, such as "SIGINT". Which signals can be delivered is for
	// the executor to decide.
	Signal string
}

// BreakArgs is the arguments of break.
type BreakArgs struct {
	// Loc is nil when no location was given: the current line.
	Loc *Location
}

// WatchArgs is the arguments of watch.
type WatchArgs struct {
	// LValue is the text of the expression to watch.
	LValue string
}

// ErrorFilter names an error filter (spec 9.4), for catch.
type ErrorFilter int

const (
	// FilterAll means that no filter was named: every filter.
	FilterAll ErrorFilter = iota
	FilterRuntime
	FilterUncaught
	FilterThrow
)

func (f ErrorFilter) String() string {
	switch f {
	case FilterAll:
		return "all"
	case FilterRuntime:
		return "runtime"
	case FilterUncaught:
		return "uncaught"
	case FilterThrow:
		return "throw"
	default:
		return fmt.Sprintf("ErrorFilter(%d)", int(f))
	}
}

// CatchAction is what catch does with the filters it names.
type CatchAction int

const (
	// CatchShow reports the state of the filters and changes nothing. It is
	// the action when neither "on" nor "off" was given.
	CatchShow CatchAction = iota
	CatchOn
	CatchOff
)

func (a CatchAction) String() string {
	switch a {
	case CatchShow:
		return "show"
	case CatchOn:
		return "on"
	case CatchOff:
		return "off"
	default:
		return fmt.Sprintf("CatchAction(%d)", int(a))
	}
}

// CatchArgs is the arguments of catch.
type CatchArgs struct {
	Filter ErrorFilter
	Action CatchAction
}

// DeleteArgs is the arguments of delete.
type DeleteArgs struct {
	// IDs are the breakpoint ids, each at least 1, in the order written.
	// Empty means all breakpoints.
	IDs []int
}

// ToggleArgs is the arguments of enable and disable.
type ToggleArgs struct {
	// IDs are the breakpoint ids, each at least 1, in the order written. There
	// is at least one.
	IDs []int
}

// ClearArgs is the arguments of clear.
type ClearArgs struct {
	Loc Location
}

// BacktraceArgs is the arguments of backtrace.
type BacktraceArgs struct {
	// All is the -a flag: the stacks of all coroutines.
	All bool

	// Limit is the number of innermost frames to show, at least 1. It is 0
	// when the argument is absent: no limit.
	Limit int
}

// FrameArgs is the arguments of frame.
type FrameArgs struct {
	// Select is true when a frame number was given. Otherwise the selected
	// frame is shown and Index is 0.
	Select bool

	// Index is the frame number to select. Frame 0 is the innermost.
	Index int
}

// CoroutineArgs is the arguments of coroutine.
type CoroutineArgs struct {
	// ID is the coroutine id, at least 1. It is 0 when the argument is absent:
	// show the selected coroutine.
	ID int
}

// PrintArgs is the arguments of print.
type PrintArgs struct {
	// Expr is the text of the expression.
	Expr string

	// Depth is the value of -d: the nesting depth to show, at least 0. It is -1
	// when the flag is absent, which means the client's default.
	Depth int

	// Hex is the -x flag: show integers in hexadecimal.
	Hex bool

	// Raw is the -r flag: show strings without quotes.
	Raw bool
}

// SetArgs is the arguments of set.
type SetArgs struct {
	// LValue is the text of the expression to assign to.
	LValue string

	// Expr is the text of the expression to assign.
	Expr string
}

// ExprArgs is the arguments of whatis and display.
type ExprArgs struct {
	// Expr is the text of the expression.
	Expr string
}

// UndisplayArgs is the arguments of undisplay.
type UndisplayArgs struct {
	// ID is the number of the watch expression to remove, at least 1. It is 0
	// when the argument is absent: all of them.
	ID int
}

// GlobalsArgs is the arguments of globals.
type GlobalsArgs struct {
	// Package is the package as written, such as "str" or "path/filepath". It
	// is empty when the argument is absent: the package of the selected frame.
	Package string
}

// ListArgs is the arguments of list.
type ListArgs struct {
	// Loc is nil when no location was given: continue the previous listing.
	Loc *Location
}

// DisassembleArgs is the arguments of disassemble.
type DisassembleArgs struct {
	// Loc is nil when no location was given: the function of the selected
	// frame. Otherwise the function that Loc names or contains.
	Loc *Location
}

// InfoKind selects what info shows.
type InfoKind int

const (
	InfoSources InfoKind = iota + 1
	InfoFunctions
	InfoPackages
)

func (k InfoKind) String() string {
	switch k {
	case InfoSources:
		return "sources"
	case InfoFunctions:
		return "functions"
	case InfoPackages:
		return "packages"
	default:
		return fmt.Sprintf("InfoKind(%d)", int(k))
	}
}

// InfoArgs is the arguments of info.
type InfoArgs struct {
	Kind InfoKind

	// Pattern is the regular expression of "info functions RE", as written.
	// It is empty for the other kinds and when no pattern was given.
	Pattern string
}

// Mode is the client's mode (spec 14).
type Mode int

const (
	ModeSource Mode = iota + 1
	ModeIL
)

func (m Mode) String() string {
	switch m {
	case ModeSource:
		return "source"
	case ModeIL:
		return "il"
	default:
		return fmt.Sprintf("Mode(%d)", int(m))
	}
}

// ModeArgs is the arguments of mode.
type ModeArgs struct {
	Mode Mode
}

// SourceArgs is the arguments of source.
type SourceArgs struct {
	// File is the rest of the command, taken literally: it may contain blanks,
	// and quotes are part of the name.
	File string
}

// StdinArgs is the arguments of stdin.
type StdinArgs struct {
	// Text is the rest of the line, verbatim: the executor appends the
	// newline.
	Text string
}

// LayoutArgs is the arguments of layout.
type LayoutArgs struct {
	// Name is the layout name as written. The TUI decides which exist.
	Name string
}

// FocusArgs is the arguments of focus.
type FocusArgs struct {
	// Pane is the pane name as written: the rest of the command, so "IL Stack"
	// needs no quotes. The TUI decides which exist.
	Pane string
}

// HelpArgs is the arguments of help.
type HelpArgs struct {
	// Command is the canonical name of the command to describe, with any
	// abbreviation already resolved. It is empty when the argument is absent:
	// list all commands.
	Command string
}

func (NoArgs) isArgs()          {}
func (CountArgs) isArgs()       {}
func (SignalArgs) isArgs()      {}
func (BreakArgs) isArgs()       {}
func (WatchArgs) isArgs()       {}
func (CatchArgs) isArgs()       {}
func (DeleteArgs) isArgs()      {}
func (ToggleArgs) isArgs()      {}
func (ClearArgs) isArgs()       {}
func (BacktraceArgs) isArgs()   {}
func (FrameArgs) isArgs()       {}
func (CoroutineArgs) isArgs()   {}
func (PrintArgs) isArgs()       {}
func (SetArgs) isArgs()         {}
func (ExprArgs) isArgs()        {}
func (UndisplayArgs) isArgs()   {}
func (GlobalsArgs) isArgs()     {}
func (ListArgs) isArgs()        {}
func (DisassembleArgs) isArgs() {}
func (InfoArgs) isArgs()        {}
func (ModeArgs) isArgs()        {}
func (SourceArgs) isArgs()      {}
func (StdinArgs) isArgs()       {}
func (LayoutArgs) isArgs()      {}
func (FocusArgs) isArgs()       {}
func (HelpArgs) isArgs()        {}
